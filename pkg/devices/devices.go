// Package devices is the screens for golaravel's pkg/devices: the printers,
// scanners and tills a small business sells or lends, which customer has
// which, and until when the warranty runs.
//
//	s, err := devices.New(devices.Config{Devices: engine, Owner: tenantOf, CanSee: isStaff, CanEdit: isStaff})
//	s.Screens(panel)
//	panel.Widgets(s.Widget())
package devices

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/hmmdlthf/golaravel/pkg/devices"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/gofilament/pkg/widgets"
)

// Slugs of the screens.
const (
	SlugDevices = "devices"
	SlugModels  = "device-models"
)

// Slugs are the screens in the order of a menu.
func Slugs() []string { return []string{SlugDevices, SlugModels} }

// Kinds are what a device can be when Config.Kinds is empty.
var Kinds = []string{"Receipt printer", "Label printer", "Barcode scanner", "Till", "Tablet", "Cash drawer", "Customer display", "Card machine", "Scale", "Router", "Other"}

// SoonDays is how long before its end a warranty shows as ending.
const SoonDays = 30

// Config configures the screens. Devices and Owner are required.
type Config struct {
	Devices *devices.Devices
	// Owner is whose devices the signed-in user works with ("": nobody's).
	Owner func(ctx *filament.Context) string
	// CanSee decides who sees the devices, CanEdit who changes them. nil:
	// nobody.
	CanSee, CanEdit func(ctx *filament.Context) bool
	// Customers can be chosen when a device is given to someone. A name can
	// always be typed too.
	Customers func(ctx *filament.Context) ([]devices.Holder, error)
	// Shows leaves devices out for the signed-in user, such as those at
	// customers of someone else. nil: they see all.
	Shows func(ctx *filament.Context) func(*devices.Device) bool
	// Kinds are what a device can be (nil: Kinds).
	Kinds []string
	// Months of warranty filled in when a device is sold (0: 12).
	Months int
	// UserName is written on what a user writes (nil: the user's ID).
	UserName func(ctx *filament.Context) string
	// Group is the navigation group ("Devices" when empty).
	Group string
	Sort  int
}

// Screens are the screens of one Devices.
type Screens struct{ cfg Config }

// New checks the configuration.
func New(cfg Config) (*Screens, error) {
	if cfg.Devices == nil || cfg.Owner == nil {
		return nil, errors.New("devices: Devices and Owner are required")
	}
	cfg.Group, cfg.Months = cmp.Or(cfg.Group, "Devices"), cmp.Or(cfg.Months, 12)
	if cfg.Kinds == nil {
		cfg.Kinds = Kinds
	}
	return &Screens{cfg}, nil
}

// Screens adds the screens to a panel. Call it before p.Register.
func (s *Screens) Screens(p *filament.Panel) { p.Resources(s.devices(), s.models()) }

func (s *Screens) owner(ctx *filament.Context) string {
	if ctx == nil || ctx.User() == nil {
		return ""
	}
	return s.cfg.Owner(ctx)
}

func (s *Screens) may(ctx *filament.Context, fn func(*filament.Context) bool) bool {
	return fn != nil && s.owner(ctx) != "" && fn(ctx)
}

func (s *Screens) sees(ctx *filament.Context) bool  { return s.may(ctx, s.cfg.CanSee) }
func (s *Screens) edits(ctx *filament.Context) bool { return s.sees(ctx) && s.may(ctx, s.cfg.CanEdit) }

func (s *Screens) name(ctx *filament.Context) string {
	id := ctx.User().GetAuthIdentifier()
	if s.cfg.UserName != nil {
		return cmp.Or(s.cfg.UserName(ctx), id)
	}
	return id
}

// all are the devices the signed-in user sees.
func (s *Screens) all(ctx *filament.Context) ([]*devices.Device, error) {
	if !s.sees(ctx) {
		return nil, filament.ErrForbidden
	}
	list, err := s.cfg.Devices.List(ctx.GoContext(), s.owner(ctx))
	if err == nil && s.cfg.Shows != nil {
		shows := s.cfg.Shows(ctx)
		list = slices.DeleteFunc(list, func(x *devices.Device) bool { return !shows(x) })
	}
	return list, err
}

// one is a device the signed-in user sees.
func (s *Screens) one(ctx *filament.Context, id string) (*devices.Device, error) {
	if !s.sees(ctx) {
		return nil, filament.ErrForbidden
	}
	x, err := s.cfg.Devices.Device(ctx.GoContext(), s.owner(ctx), id)
	if err != nil {
		return nil, explain(err)
	}
	if s.cfg.Shows != nil && !s.cfg.Shows(ctx)(x) {
		return nil, filament.ErrRecordNotFound
	}
	return x, nil
}

// explain says a mistake on the field of the form it belongs to. In an
// action without that field it is a notice.
func explain(err error, fields ...string) error {
	var f *devices.FieldError
	switch {
	case errors.As(err, &f):
		msg := strings.ToUpper(f.Message[:1]) + f.Message[1:] + "."
		field := f.Field
		if field == "serial" {
			field = "serials"
		}
		if slices.Contains(fields, field) {
			return wrong(field, msg)
		}
		return filament.ActionConflict(msg)
	case errors.Is(err, devices.ErrConflict):
		return filament.ActionConflict("Someone else changed this at the same time. Please try again.")
	case errors.Is(err, devices.ErrNotFound):
		return filament.ErrRecordNotFound
	}
	return err
}

func wrong(field, msg string) error {
	return &forms.ValidationError{Errors: map[string]string{field: msg}}
}

func text(v any) string {
	switch v := v.(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int:
		return strconv.Itoa(v)
	}
	return ""
}

func whole(field string, v any) (int, error) {
	t := text(v)
	if t == "" {
		return 0, nil
	}
	n, err := strconv.ParseFloat(t, 64)
	if err != nil || n != math.Trunc(n) || n < 0 || n > 1e6 {
		return 0, wrong(field, "Enter a whole number.")
	}
	return int(n), nil
}

// day is a date as a form sends it, without a time.
func day(v any) string {
	t := text(v)
	return t[:min(len(t), 10)]
}

func help[F interface {
	forms.Component
	HelperText(string) *forms.BaseField
}](f F, words string) forms.Component {
	f.HelperText(words)
	return f
}

// ---- devices -----------------------------------------------------------------------

// Row is a device on the screen.
type Row struct {
	ID       string `json:"id"`
	Model    string `json:"model"`
	Kind     string `json:"kind"`
	Serials  string `json:"serials"`
	State    string `json:"state"`
	At       string `json:"at"`
	Since    string `json:"since"`
	Warranty string `json:"warranty"`
	Supplier string `json:"supplier"`
	Bought   string `json:"bought"`
	Covered  string `json:"covered"`
	Note     string `json:"note"`
	Log      []line `json:"log"`

	x *devices.Device
}

type line struct {
	Day  string `json:"day"`
	Text string `json:"text"`
	By   string `json:"by"`
}

const (
	stock, sold, lent, repair, gone = "In stock", "Sold", "Lent", "In repair", "Gone"
)

var colors = map[string]string{stock: "success", sold: "info", lent: "warning", repair: "danger", gone: "gray"}

func (s *Screens) row(x *devices.Device) *Row {
	r := &Row{ID: x.ID, Model: x.Model, Kind: x.Kind, Serials: x.Serial, Supplier: x.Supplier, Bought: x.Bought, Covered: x.Covered, Note: x.Note, Since: x.Since, x: x}
	switch x.Status {
	case devices.Out:
		if r.State = sold; x.Lent {
			r.State = lent
		}
	case devices.Repair:
		r.State = repair
	case devices.Gone:
		r.State = gone
	default:
		r.State = stock
	}
	if x.Holder != nil {
		r.At = x.Holder.Name
	}
	switch {
	case x.Warranty == "":
	case s.cfg.Devices.WarrantyOver(x):
		r.Warranty = "Ended " + x.Warranty
	default:
		r.Warranty = "Until " + x.Warranty
	}
	for _, e := range slices.Backward(x.Log) {
		r.Log = append(r.Log, line{e.Day, e.Text, e.By})
	}
	return r
}

func (s *Screens) shown(r *Row, tab string) bool {
	x := r.x
	switch tab {
	case "stock":
		return x.Status == devices.Stock
	case "out":
		return x.Holder != nil
	case "repair":
		return x.Status == devices.Repair
	case "ending":
		return s.cfg.Devices.Ending(x, SoonDays)
	case "gone":
		return x.Status == devices.Gone
	}
	return x.Status != devices.Gone
}

type gate = func(*filament.Context) bool

func resource[T any](s *Screens, edits gate, slug, one, many, icon string, sort int) *filament.BaseResource[T] {
	res := filament.NewResource[T](slug)
	res.ModelName(one).PluralModelName(many).NavigationGroup(s.cfg.Group).NavigationIcon("heroicon-" + icon).NavigationSort(s.cfg.Sort + sort).Pagination(50)
	return res.CanViewAny(s.sees).CanView(func(ctx *filament.Context, _ T) bool { return s.sees(ctx) }).
		CanCreate(edits).CanDeleteAny(func(*filament.Context) bool { return false })
}

func page[T any](rows []T, page, perPage int) ([]T, int, error) {
	total := len(rows)
	if perPage > 0 {
		from := min((max(page, 1)-1)*perPage, total)
		rows = rows[from:min(from+perPage, total)]
	}
	return rows, total, nil
}

func column[T any](name, label string, v func(T) any) *tables.TextColumnDef[T] {
	return tables.TextColumn[T](name).Label(label).Value(v)
}

func (s *Screens) devices() *filament.BaseResource[*Row] {
	res := resource[*Row](s, s.edits, SlugDevices, "Device", "Devices", "printer", 1)
	edit := func(ctx *filament.Context, _ *Row) bool { return s.edits(ctx) }
	tab := func(key, label string) *filament.ResourceTab {
		return &filament.ResourceTab{Key: key, Label: label, Query: map[string]string{"show": key}}
	}
	res.RecordID(func(r *Row) string { return r.ID }).CanEdit(edit).CanDelete(edit).
		Tabs(&filament.ResourceTab{Key: "all", Label: "All"}, tab("stock", "In stock"), tab("out", "At customers"), tab("repair", "In repair"),
			tab("ending", "Warranty ends soon"), tab("gone", "Gone"))
	res.Table(func(t *tables.Table[*Row]) *tables.Table[*Row] {
		return t.Columns(
			column("model", "Make and model", func(r *Row) any { return r.Model }).Weight("bold").Searchable(),
			tables.BadgeColumn[*Row]("state").Label("Where").Colors(colors).Value(func(r *Row) any { return r.State }),
			column("at", "Customer", func(r *Row) any { return r.At }),
			column("serials", "Serial number", func(r *Row) any { return r.Serials }).Copyable(),
			column("warranty", "Warranty", func(r *Row) any { return r.Warranty }),
			column("kind", "What it is", func(r *Row) any { return r.Kind }).Toggleable(),
			column("since", "Since", func(r *Row) any { return r.Since }).Toggleable(),
			column("supplier", "Bought from", func(r *Row) any { return r.Supplier }).Toggleable().ToggledHiddenByDefault(),
			column("covered", "Supplier's warranty until", func(r *Row) any { return r.Covered }).Toggleable().ToggledHiddenByDefault(),
		).Actions(s.actions()...).BulkActions(tables.ExportBulkAction())
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		state := infolists.BadgeEntry("state").Colors(colors)
		state.Label("Where")
		return il.Schema(
			infolists.Section("Device").Columns(3).Schema(
				infolists.TextEntry("model").Label("Make and model").Weight("bold"), infolists.TextEntry("kind").Label("What it is"),
				infolists.TextEntry("serials").Label("Serial number").Copyable(), state, infolists.TextEntry("at").Label("Customer").Weight("bold"),
				infolists.TextEntry("since").Label("Since"), infolists.TextEntry("warranty").Label("Customer's warranty")),
			infolists.Section("Where you bought it").Columns(3).Schema(
				infolists.TextEntry("supplier").Label("Bought from"), infolists.TextEntry("bought").Label("Bought on"),
				infolists.TextEntry("covered").Label("Supplier's warranty until"), infolists.TextEntry("note").Label("Note")),
			infolists.Section("What happened").Schema(infolists.RepeatableEntry("log").Schema(
				infolists.TextEntry("day").Label("Day"), infolists.TextEntry("text").Label("What"), infolists.TextEntry("by").Label("Written by"))))
	})
	res.Form(s.form)
	res.OnList(func(ctx *filament.Context, search, _, _ string, n, perPage int, filters map[string]string) ([]*Row, int, error) {
		list, err := s.all(ctx)
		if err != nil {
			return nil, 0, err
		}
		search = strings.ToLower(strings.TrimSpace(search))
		var rows []*Row
		for _, x := range list {
			r := s.row(x)
			if s.shown(r, filters["show"]) && strings.Contains(strings.ToLower(strings.Join([]string{r.Model, r.Kind, r.Serials, r.At, r.Supplier, r.Note}, " ")), search) {
				rows = append(rows, r)
			}
		}
		return page(rows, n, perPage)
	})
	res.OnFind(func(ctx *filament.Context, id string) (*Row, error) {
		x, err := s.one(ctx, id)
		if err != nil {
			return nil, err
		}
		return s.row(x), nil
	})
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		var x devices.Device
		take(&x, data)
		n, err := whole("count", data["count"])
		if err != nil {
			return err
		}
		made, err := s.cfg.Devices.Add(ctx.GoContext(), s.owner(ctx), x, strings.Split(text(data["serials"]), "\n"), n)
		if err != nil {
			return s.explainForm(err)
		}
		filament.SetCreatedID(ctx, made[0].ID)
		return nil
	})
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		x, err := s.one(ctx, id)
		if err != nil {
			return err
		}
		take(x, data)
		if v, ok := data["serials"]; ok {
			if x.Serial = text(v); strings.Contains(x.Serial, "\n") {
				return wrong("serials", "One device has one serial number.")
			}
		}
		_, err = s.cfg.Devices.Change(ctx.GoContext(), s.owner(ctx), *x)
		return s.explainForm(err)
	})
	res.OnDelete(func(ctx *filament.Context, id string) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		if _, err := s.one(ctx, id); err != nil {
			return err
		}
		return explain(s.cfg.Devices.Delete(ctx.GoContext(), s.owner(ctx), id))
	})
	return res
}

// explainForm is explain for a form that saves a record: there a mistake
// needs a field to be shown.
func (s *Screens) explainForm(err error) error {
	err = explain(err, "kind", "model", "serials", "count", "supplier", "bought", "covered", "note")
	var c *filament.ActionConflictError
	if errors.As(err, &c) {
		return wrong("model", c.Message)
	}
	return err
}

func take(x *devices.Device, data map[string]any) {
	for k, p := range map[string]*string{"kind": &x.Kind, "model": &x.Model, "supplier": &x.Supplier, "note": &x.Note} {
		if v, ok := data[k]; ok {
			*p = text(v)
		}
	}
	for k, p := range map[string]*string{"bought": &x.Bought, "covered": &x.Covered} {
		if v, ok := data[k]; ok {
			*p = day(v)
		}
	}
}

func (s *Screens) form(f *forms.Form) *forms.Form {
	kinds := make([]forms.Option, len(s.cfg.Kinds))
	for i, k := range s.cfg.Kinds {
		kinds[i] = forms.Option{Value: k, Label: k}
	}
	serials := forms.Textarea("serials").Label("Serial number").Rows(3).ColumnSpan(2)
	serials.HelperText("Several of the same model? Type one number on each line")
	return f.Schema(
		forms.Section("The device").Columns(2).Schema(
			forms.Select("kind").Label("What it is").Required().OptionList(kinds...).Searchable(),
			forms.TextInput("model").Label("Make and model").Required().MaxLength(120).Placeholder("Epson TM-T82"),
			serials,
			forms.TextInput("count").Label("How many").Numeric().HiddenOnEdit().HelperText("Only when you don't type serial numbers"),
		),
		forms.Section("Where you bought it").Columns(2).Schema(
			forms.TextInput("supplier").Label("Bought from").MaxLength(200),
			forms.DatePicker("bought").Label("Bought on"),
			help(forms.DatePicker("covered").Label("Supplier's warranty until"), "Until then they repair or replace it for you"),
			forms.Textarea("note").Label("Note").Rows(2).ColumnSpan(2),
		),
	)
}

func (s *Screens) customerOptions(ctx context.Context) []forms.Option {
	fc := filament.FromContext(ctx)
	if s.cfg.Customers == nil || !s.edits(fc) {
		return nil
	}
	list, err := s.cfg.Customers(fc)
	if err != nil {
		slog.ErrorContext(ctx, "devices: customers", "error", err)
	}
	out := make([]forms.Option, len(list))
	for i, h := range list {
		out[i] = forms.Option{Value: h.ID, Label: h.Name}
	}
	return out
}

// to reads who gets a device: chosen, or typed.
func (s *Screens) to(ctx *filament.Context, data map[string]any) (devices.Holder, error) {
	id, name := text(data["customer"]), text(data["holder"])
	switch {
	case id != "" && name != "":
		return devices.Holder{}, wrong("holder", "Choose a customer or type a name, not both.")
	case id == "" || s.cfg.Customers == nil:
		return devices.Holder{Name: name}, nil
	}
	list, err := s.cfg.Customers(ctx)
	if err != nil {
		return devices.Holder{}, err
	}
	for _, h := range list {
		if h.ID == id {
			return h, nil
		}
	}
	return devices.Holder{}, wrong("customer", "Choose a customer from the list.")
}

func (s *Screens) action(name, label, icon string, shown func(x *devices.Device) bool, does func(ctx context.Context, fc *filament.Context, owner string, x *devices.Device, data map[string]any) error) *tables.TableAction[*Row] {
	return tables.Action[*Row](name).Label(label).Icon("heroicon-" + icon).ModalHeading(label).
		Visible(func(r *Row) bool { return shown(r.x) }).
		Authorize(func(ctx context.Context, _ *Row) bool { return s.edits(filament.FromContext(ctx)) }).
		Handle(func(ctx context.Context, r *Row, data map[string]any) error {
			fc := filament.FromContext(ctx)
			if !s.edits(fc) {
				return filament.ErrForbidden
			}
			if _, err := s.one(fc, r.ID); err != nil {
				return err
			}
			return does(fc.GoContext(), fc, s.owner(fc), r.x, data)
		})
}

func (s *Screens) when(label string) forms.Component {
	return forms.DatePicker("day").Label(label).Required().DefaultUsing(func(context.Context) any { return s.cfg.Devices.Today() })
}

func (s *Screens) actions() []*tables.TableAction[*Row] {
	is := func(want ...devices.Status) func(*devices.Device) bool {
		return func(x *devices.Device) bool { return slices.Contains(want, x.Status) }
	}
	fields := []string{"customer", "holder", "months", "day", "note"}
	form := func(list ...forms.Component) func(f *forms.Form) *forms.Form {
		return func(f *forms.Form) *forms.Form { return f.Schema(list...) }
	}
	// a step that only asks for the day and a note
	step := func(do func(ctx context.Context, owner, id, by, day, note string) (*devices.Device, error)) func(context.Context, *filament.Context, string, *devices.Device, map[string]any) error {
		return func(ctx context.Context, fc *filament.Context, owner string, x *devices.Device, data map[string]any) error {
			_, err := do(ctx, owner, x.ID, s.name(fc), day(data["day"]), text(data["note"]))
			return explain(err, fields...)
		}
	}
	note := func(label, example string) *forms.TextInputField {
		return forms.TextInput("note").Label(label).MaxLength(500).Placeholder(example)
	}
	give := []forms.Component{}
	typed := forms.TextInput("holder").Label("Customer").MaxLength(200)
	if s.cfg.Customers != nil {
		give = append(give, forms.Select("customer").Label("Customer").OptionsUsing(s.customerOptions).Searchable())
		typed.Label("Or type a name")
	}
	give = append(give, typed,
		forms.Select("deal").Label("Sold or lent").Required().OptionList(forms.Option{Value: "sold", Label: "Sold: it is theirs"}, forms.Option{Value: "lent", Label: "Lent: it stays yours"}).Default("sold"),
		forms.TextInput("months").Label("Your warranty, in months").Numeric().Default(s.cfg.Months).HelperText("0 when you give none").VisibleWhen("deal", "sold"),
		s.when("They got it on"), note("Note", "Installed at the front till"))
	return []*tables.TableAction[*Row]{
		s.action("give", "Give to a customer", "user-plus", is(devices.Stock), func(ctx context.Context, fc *filament.Context, owner string, x *devices.Device, data map[string]any) error {
			to, err := s.to(fc, data)
			if err != nil {
				return err
			}
			g := devices.Gift{To: to, Day: day(data["day"]), Lent: text(data["deal"]) == "lent", Note: text(data["note"]), By: s.name(fc), UserID: fc.User().GetAuthIdentifier()}
			if g.Months, err = whole("months", data["months"]); err != nil && !g.Lent {
				return err
			}
			if g.Lent {
				g.Months = 0
			}
			if x, err = s.cfg.Devices.Give(ctx, owner, x.ID, g); err != nil {
				return explain(err, fields...)
			}
			if x.Warranty != "" {
				return filament.ActionNotice(to.Name + " has a warranty until " + x.Warranty + ".")
			}
			return nil
		}).Color("success").Form(form(give...)).SuccessMessage("Written down"),
		s.action("repaired", "Back from repair", "check-circle", is(devices.Repair), step(s.cfg.Devices.Repaired)).Color("success").
			ModalDescription("It goes back to the customer who has it, or in stock when nobody has.").
			Form(form(s.when("Back on"), note("What was done", "New roller"))).SuccessMessage("Written down"),
		s.action("repair", "Send to repair", "wrench-screwdriver", is(devices.Stock, devices.Out), step(s.cfg.Devices.Repair)).
			Form(form(s.when("Sent on"), note("What is wrong", "Paper jams"))).SuccessMessage("Written down"),
		s.action("take_back", "Take back", "arrow-uturn-left", is(devices.Out), step(s.cfg.Devices.TakeBack)).
			ModalDescription("The customer gave it back. It is in stock again, and their warranty ends.").
			Form(form(s.when("Back on"), note("Why", "They closed the shop"))).SuccessMessage("Back in stock"),
		tables.ViewAction[*Row](),
		tables.EditAction[*Row]().Label("Change"),
		s.action("warranty", "Change the warranty", "calendar-days", func(x *devices.Device) bool { return x.Holder != nil && !x.Lent }, func(ctx context.Context, _ *filament.Context, owner string, x *devices.Device, data map[string]any) error {
			n := *x
			n.Warranty = day(data["warranty"])
			_, err := s.cfg.Devices.Change(ctx, owner, n)
			return explain(err, "warranty")
		}).Form(form(forms.DatePicker("warranty").Label("Last day").Required())).SuccessMessage("Warranty changed"),
		s.action("gone", "Broken or lost", "x-circle", is(devices.Stock, devices.Out, devices.Repair), step(s.cfg.Devices.Remove)).Color("danger").
			ModalDescription("It leaves your stock. You find it under Gone.").
			Form(form(note("What happened", "Fell in water").Required(), s.when("When"))).SuccessMessage("Off your stock"),
		s.action("restore", "Put back in stock", "arrow-path", is(devices.Gone), func(ctx context.Context, fc *filament.Context, owner string, x *devices.Device, _ map[string]any) error {
			_, err := s.cfg.Devices.Restore(ctx, owner, x.ID, s.name(fc))
			return explain(err)
		}).RequiresConfirmation().SuccessMessage("Back in stock"),
	}
}

// ---- how many of each ----------------------------------------------------------------

// ModelRow is how many of a model there are.
type ModelRow struct {
	devices.Count
	ID string `json:"id"`
}

func (s *Screens) models() *filament.BaseResource[*ModelRow] {
	never := func(*filament.Context) bool { return false }
	res := resource[*ModelRow](s, never, SlugModels, "Model", "How many I have", "cube", 2)
	res.RecordID(func(r *ModelRow) string { return r.ID }).CanEdit(func(*filament.Context, *ModelRow) bool { return false }).
		CanDelete(func(*filament.Context, *ModelRow) bool { return false })
	res.Table(func(t *tables.Table[*ModelRow]) *tables.Table[*ModelRow] {
		return t.Columns(
			column("model", "Make and model", func(r *ModelRow) any { return r.Model }).Weight("bold").Searchable(),
			column("kind", "What it is", func(r *ModelRow) any { return r.Kind }),
			column("stock", "In stock", func(r *ModelRow) any { return r.Stock }).Weight("bold"),
			column("out", "At customers", func(r *ModelRow) any { return r.Out }),
			column("lent", "Of these, lent", func(r *ModelRow) any { return r.Lent }),
			column("repair", "In repair", func(r *ModelRow) any { return r.Repair }),
			column("total", "All", func(r *ModelRow) any { return r.Total }),
		).BulkActions(tables.ExportBulkAction())
	})
	rows := func(ctx *filament.Context) ([]*ModelRow, error) {
		list, err := s.all(ctx)
		if err != nil {
			return nil, err
		}
		var out []*ModelRow
		for _, c := range devices.Counts(list) {
			out = append(out, &ModelRow{*c, url.PathEscape(c.Kind + "~" + c.Model)})
		}
		return out, nil
	}
	res.OnList(func(ctx *filament.Context, search, _, _ string, n, perPage int, _ map[string]string) ([]*ModelRow, int, error) {
		list, err := rows(ctx)
		if err != nil {
			return nil, 0, err
		}
		search = strings.ToLower(strings.TrimSpace(search))
		return page(slices.DeleteFunc(list, func(r *ModelRow) bool { return !strings.Contains(strings.ToLower(r.Model+" "+r.Kind), search) }), n, perPage)
	})
	res.OnFind(func(ctx *filament.Context, id string) (*ModelRow, error) {
		list, err := rows(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range list {
			if r.ID == id {
				return r, nil
			}
		}
		return nil, filament.ErrRecordNotFound
	})
	return res
}

// ---- dashboard -------------------------------------------------------------------------

// ending are the customers' devices whose warranty ends soon, the first first.
func (s *Screens) ending(ctx *filament.Context) []*devices.Device {
	if !s.sees(ctx) {
		return nil
	}
	list, err := s.all(ctx)
	if err != nil {
		slog.ErrorContext(ctx.GoContext(), "devices: warranties", "error", err)
		return nil
	}
	list = slices.DeleteFunc(list, func(x *devices.Device) bool { return !s.cfg.Devices.Ending(x, SoonDays) })
	slices.SortStableFunc(list, func(a, b *devices.Device) int { return strings.Compare(a.Warranty, b.Warranty) })
	return list
}

// Widget shows on the dashboard which customers' warranties end soon: a
// reason to call them.
func (s *Screens) Widget() *widgets.TableWidget {
	w := widgets.NewTableWidget("Warranties that end soon").
		Columns(widgets.TableWidgetColumn{Name: "at", Label: "Customer"}, widgets.TableWidgetColumn{Name: "model", Label: "Device"},
			widgets.TableWidgetColumn{Name: "until", Label: "Until"}).
		Rows(func(ctx *filament.Context) []map[string]any {
			list := s.ending(ctx)
			var out []map[string]any
			for _, x := range list[:min(len(list), 5)] {
				out = append(out, map[string]any{"at": x.Holder.Name, "model": x.Model, "until": x.Warranty,
					widgets.RowURL: strings.TrimRight(ctx.Panel().GetPath(), "/") + "/resources/" + SlugDevices + "/" + url.PathEscape(x.ID)})
			}
			return out
		})
	w.Span(3).Key("warranties-ending").VisibleWhen(func(ctx *filament.Context) bool { return len(s.ending(ctx)) > 0 })
	return w
}
