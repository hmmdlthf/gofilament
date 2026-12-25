// Package merchants is the screens for golaravel's pkg/payment/merchants:
// customers (shops) apply for a payment gateway account of their own, and
// staff open it at the gateway company and put its keys on the shop's
// gateway.
//
//	s, _ := merchants.New(merchants.Config{Merchants: m, Tenant: currentShop, CanSee: shopStaff, CanApply: shopOwner,
//		CanManage: isStaff, TenantNames: shopNames})
//	s.TenantScreens(shopPanel)
//	s.OperatorScreens(platformPanel)
package merchants

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/payment"
	core "github.com/hmmdlthf/golaravel/pkg/payment/merchants"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/payments"
	"github.com/golaravel/gofilament/pkg/tables"
)

// Slugs of the screens.
const (
	SlugAccount      = "payment-account"      // the shop's own applications
	SlugApplications = "payment-applications" // everyone's, for staff
)

// Config configures the screens. Merchants is required.
type Config struct {
	Merchants *core.Merchants
	// Tenant is the customer the signed-in user works for.
	Tenant func(ctx *filament.Context) string
	// CanSee and CanApply are for the customer's panel, CanManage for the
	// operator's. nil: nobody.
	CanSee, CanApply, CanManage func(ctx *filament.Context) bool
	// TenantNames returns the customers' names by id.
	TenantNames func(ctx context.Context) map[string]string
	// Prefill suggests answers a customer needn't type again, by field name.
	Prefill func(ctx *filament.Context) map[string]string
	// OnReveal is told who looked at an application's identity and bank
	// numbers, for an audit log.
	OnReveal func(ctx *filament.Context, a *core.Application)
	// UserName is written on what a user does (nil: their email or id).
	UserName func(ctx *filament.Context) string
	// Location is the time zone dates are shown in (nil: the server's).
	Location *time.Location
	// Group is the navigation group ("Payments" when empty).
	Group string
}

// Screens is the screens of one set of applications.
type Screens struct{ cfg Config }

// New checks the configuration.
func New(cfg Config) (*Screens, error) {
	if cfg.Merchants == nil {
		return nil, errors.New("merchants: Merchants is required")
	}
	if cfg.Location == nil {
		cfg.Location = time.Local
	}
	if cfg.Group == "" {
		cfg.Group = "Payments"
	}
	return &Screens{cfg}, nil
}

// TenantScreens adds the customer's screen. Call it before p.Register.
func (s *Screens) TenantScreens(p *filament.Panel) { p.Resources(s.account()) }

// OperatorScreens adds the staff's screen.
func (s *Screens) OperatorScreens(p *filament.Panel) { p.Resources(s.applications()) }

func (s *Screens) tenant(ctx *filament.Context) string {
	if ctx == nil || s.cfg.Tenant == nil || s.cfg.CanSee == nil || !s.cfg.CanSee(ctx) {
		return ""
	}
	return s.cfg.Tenant(ctx)
}

func (s *Screens) sees(ctx *filament.Context) bool { return s.tenant(ctx) != "" }

func (s *Screens) applies(ctx *filament.Context) bool {
	return s.sees(ctx) && s.cfg.CanApply != nil && s.cfg.CanApply(ctx)
}

func (s *Screens) manages(ctx *filament.Context) bool {
	return ctx != nil && s.cfg.CanManage != nil && s.cfg.CanManage(ctx)
}

func (s *Screens) userName(ctx *filament.Context) string {
	if s.cfg.UserName != nil {
		return s.cfg.UserName(ctx)
	}
	if ctx != nil && ctx.User() != nil {
		if u, ok := ctx.User().(interface{ GetEmail() string }); ok && u.GetEmail() != "" {
			return u.GetEmail()
		}
		return ctx.User().GetAuthIdentifier()
	}
	return "unknown"
}

var statusLabels = map[string]string{"submitted": "Sent to us", "in_review": "With the payment company", "needs_info": "Needs more from you",
	"approved": "Open", "rejected": "Turned down"}

var staffLabels = map[string]string{"submitted": "New", "in_review": "With the payment company", "needs_info": "Waiting for the shop",
	"approved": "Open", "rejected": "Turned down"}

var statusColors = map[string]string{"submitted": "primary", "in_review": "warning", "needs_info": "danger", "approved": "success", "rejected": "gray"}

// Row is an application on a screen. The answers are in Values, which the
// form reads as "a__" + the field's name.
type Row struct {
	ID         string
	Tenant     string
	Driver     string
	DriverName string
	Status     string
	Message    string
	Ref        string
	Answers    string
	History    string
	Date       string
	Business   string

	app    *core.Application
	fields map[string]string
}

const (
	answer = "a__"
	key    = "k__"
)

// MarshalJSON flattens the row for forms, tables and the API.
func (r *Row) MarshalJSON() ([]byte, error) {
	out := map[string]any{"id": r.ID, "tenant": r.Tenant, "driver": r.Driver, "driver_name": r.DriverName, "status": r.Status,
		"message": r.Message, "ref": r.Ref, "answers": r.Answers, "history": r.History, "date": r.Date, "business": r.Business}
	for k, v := range r.fields {
		out[answer+k] = v
	}
	return json.Marshal(out)
}

func (s *Screens) row(a *core.Application, names, labels map[string]string) *Row {
	r := &Row{ID: a.ID, Tenant: payment.Pick(names[a.TenantID], a.TenantID), Driver: a.Driver, DriverName: a.Driver, Status: string(a.Status),
		Message: a.Message, Ref: a.ProviderRef, Date: a.CreatedAt.In(s.cfg.Location).Format("2 Jan 2006"), Business: a.Details["business_name"],
		app: a, fields: a.Details}
	if d, ok := s.cfg.Merchants.Payments().Registry().Driver(a.Driver); ok {
		r.DriverName = d.Label
	}
	r.Answers = s.answers(a)
	var steps []string
	for _, e := range a.History {
		line := e.At.In(s.cfg.Location).Format("2 Jan 2006 15:04") + "  " + labels[string(e.Status)]
		if e.Message != "" {
			line += ": " + e.Message
		}
		if e.By != "" {
			line += " (" + e.By + ")"
		}
		steps = append(steps, line)
	}
	slices.Reverse(steps)
	r.History = strings.Join(steps, "\n")
	return r
}

func (s *Screens) answers(a *core.Application) string {
	var out []string
	for _, f := range s.cfg.Merchants.Fields(a.Driver) {
		v := a.Details[f.Name]
		if v == "" {
			continue
		}
		if o := f.Options[v]; o != "" {
			v = o
		}
		out = append(out, f.Label+": "+v)
	}
	return strings.Join(out, "\n")
}

func resource(s *Screens, slug, one, many, icon string, sort int, sees func(*filament.Context) bool) *filament.BaseResource[*Row] {
	res := filament.NewResource[*Row](slug)
	res.ModelName(one).PluralModelName(many).NavigationGroup(s.cfg.Group).NavigationIcon("heroicon-" + icon).NavigationSort(sort)
	return res.RecordID(func(r *Row) string { return r.ID }).CanViewAny(sees).
		CanView(func(ctx *filament.Context, _ *Row) bool { return sees(ctx) }).
		CanCreate(func(*filament.Context) bool { return false }).
		CanEdit(func(*filament.Context, *Row) bool { return false }).
		CanDelete(func(*filament.Context, *Row) bool { return false }).
		CanDeleteAny(func(*filament.Context) bool { return false }).
		Pagination(25).PerPageOptions(25, 50, 100)
}

func col(name, label string, v func(*Row) string) *tables.TextColumnDef[*Row] {
	return tables.TextColumn[*Row](name).Label(label).Value(func(r *Row) any { return v(r) })
}

func invalid(field, msg string) error {
	return &forms.ValidationError{Errors: map[string]string{field: msg}}
}

func explain(field string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, core.ErrOpen):
		return invalid(field, "There is an application with this payment company already.")
	case errors.Is(err, core.ErrConflict):
		return invalid(field, "Someone else changed it just now. Open it again.")
	}
	msg := err.Error()
	if errors.Is(err, core.ErrInvalid) || errors.Is(err, core.ErrStatus) || strings.HasPrefix(msg, "payment: ") {
		for _, p := range []string{core.ErrInvalid.Error() + ": ", core.ErrStatus.Error() + ": ", "payment: "} {
			msg = strings.TrimPrefix(msg, p)
		}
		return invalid(field, strings.ToUpper(msg[:1])+msg[1:]+".")
	}
	return err
}

func text(v any) string {
	t, _ := v.(string)
	return strings.TrimSpace(t)
}

func list(s *Screens, ctx *filament.Context, q core.Query, n, perPage int, labels, names map[string]string) ([]*Row, int, error) {
	if perPage <= 0 {
		perPage = 25
	}
	q.Limit, q.Offset = perPage, (max(n, 1)-1)*perPage
	apps, total, err := s.cfg.Merchants.List(ctx.GoContext(), q)
	if err != nil {
		return nil, 0, err
	}
	rows := make([]*Row, len(apps))
	for i, a := range apps {
		rows[i] = s.row(a, names, labels)
	}
	return rows, total, nil
}

func (s *Screens) get(ctx *filament.Context, tenant, id string, labels, names map[string]string) (*Row, error) {
	a, err := s.cfg.Merchants.Get(ctx.GoContext(), tenant, id)
	if errors.Is(err, core.ErrNotFound) {
		return nil, filament.ErrRecordNotFound
	}
	if err != nil {
		return nil, err
	}
	return s.row(a, names, labels), nil
}

func details(who string) func(il *infolists.Infolist) *infolists.Infolist {
	return func(il *infolists.Infolist) *infolists.Infolist {
		top := []infolists.Entry{}
		if who != "" {
			top = append(top, infolists.TextEntry("tenant").Label(who))
		}
		top = append(top, infolists.TextEntry("driver_name").Label("Payment company"), infolists.TextEntry("date").Label("Sent on"),
			infolists.TextEntry("message").Label("Message"), infolists.TextEntry("ref").Label("Their reference"))
		return il.Schema(
			infolists.Section("Application").Columns(3).Schema(top...),
			infolists.Section("Answers").Schema(infolists.TextEntry("answers").Label("")),
			infolists.Section("What happened").Schema(infolists.TextEntry("history").Label("")))
	}
}

// ---- the customer's screen ---------------------------------------------------------

func (s *Screens) account() *filament.BaseResource[*Row] {
	m := s.cfg.Merchants
	res := resource(s, SlugAccount, "Payment account", "Payment account", "identification", 5, s.sees)
	res.CanCreate(func(ctx *filament.Context) bool { return s.applies(ctx) && len(m.Drivers()) > 0 }).
		CanEdit(func(ctx *filament.Context, r *Row) bool {
			return s.applies(ctx) && (r.app == nil || r.app.Status == core.NeedsInfo)
		})
	res.Form(func(f *forms.Form) *forms.Form {
		names := map[string]string{}
		var sections []forms.Component
		for _, d := range m.Drivers() {
			names[d.Name] = d.Label
		}
		if len(names) == 0 {
			return f
		}
		// questions every payment company asks once, the rest with their company
		all := map[string][]string{}
		for _, d := range m.Drivers() {
			for _, q := range m.Fields(d.Name) {
				all[q.Name] = append(all[q.Name], d.Name)
			}
		}
		asked := map[string]bool{}
		for _, d := range m.Drivers() {
			var shared, own []payment.Field
			for _, q := range m.Fields(d.Name) {
				switch {
				case asked[q.Name]:
				case len(all[q.Name]) == len(names):
					shared = append(shared, q)
				default:
					own = append(own, q)
				}
				asked[q.Name] = true
			}
			if len(shared) > 0 {
				sections = append(sections, forms.Grid(2).Schema(s.questions(shared)...))
			}
			for _, q := range own {
				sections = append(sections, forms.Section(q.Label).VisibleWhen("driver", all[q.Name]...).Schema(s.questions([]payment.Field{q})...))
			}
		}
		pick := forms.Select("driver").Label("Payment company").Required().Options(names)
		if len(names) == 1 {
			for n := range names {
				pick.Default(n)
			}
		}
		return f.Schema(append([]forms.Component{pick}, sections...)...)
	})
	res.Table(func(t *tables.Table[*Row]) *tables.Table[*Row] {
		return t.Columns(
			col("driver_name", "Payment company", func(r *Row) string { return r.DriverName }).Weight("bold"),
			tables.BadgeColumn[*Row]("status").Label("Status").Colors(statusColors).Labels(statusLabels).Value(func(r *Row) any { return r.Status }),
			col("message", "Message", func(r *Row) string { return r.Message }),
			col("date", "Sent on", func(r *Row) string { return r.Date }),
		).Actions(tables.ViewAction[*Row](), tables.EditAction[*Row]())
	})
	res.Infolist(details(""))
	res.OnList(func(ctx *filament.Context, _, _, _ string, n, perPage int, _ map[string]string) ([]*Row, int, error) {
		t := s.tenant(ctx)
		if t == "" {
			return nil, 0, nil
		}
		return list(s, ctx, core.Query{TenantID: t}, n, perPage, statusLabels, nil)
	})
	res.OnFind(func(ctx *filament.Context, id string) (*Row, error) {
		t := s.tenant(ctx)
		if t == "" {
			return nil, filament.ErrRecordNotFound
		}
		return s.get(ctx, t, id, statusLabels, nil)
	})
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error {
		if !s.applies(ctx) {
			return filament.ErrForbidden
		}
		driver := text(data["driver"])
		_, err := m.Submit(ctx.GoContext(), core.Request{TenantID: s.tenant(ctx), Driver: driver,
			Details: payments.FieldValues(answer, m.Fields(driver), data), By: s.userName(ctx)})
		return explain("driver", err)
	})
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error {
		if !s.applies(ctx) {
			return filament.ErrForbidden
		}
		t := s.tenant(ctx)
		a, err := m.Get(ctx.GoContext(), t, id)
		if err != nil {
			return filament.ErrRecordNotFound
		}
		if d := text(data["driver"]); d != "" && d != a.Driver {
			return invalid("driver", "This application is with another payment company. Send a new one instead.")
		}
		given := a.Details // what isn't sent stays; masked secrets keep their value
		for k, v := range payments.FieldValues(answer, m.Fields(a.Driver), data) {
			given[k] = v
		}
		_, err = m.Resubmit(ctx.GoContext(), t, id, given, s.userName(ctx))
		return explain(answer+m.Fields(a.Driver)[0].Name, err)
	})
	return res
}

// questions are the form fields, with suggested answers.
func (s *Screens) questions(fields []payment.Field) []forms.Component {
	out := payments.Fields(answer, fields, true)
	for i, f := range fields {
		suggest := func(ctx context.Context) any {
			if s.cfg.Prefill == nil {
				return f.Default
			}
			fc := filament.FromContext(ctx)
			if fc == nil {
				return f.Default
			}
			return payment.Pick(s.cfg.Prefill(fc)[f.Name], f.Default)
		}
		if f.Secret() {
			continue
		}
		switch x := out[i].(type) {
		case *forms.TextInputField:
			x.DefaultUsing(suggest)
		case *forms.TextareaField:
			x.DefaultUsing(suggest)
		case *forms.SelectField:
			x.DefaultUsing(suggest)
		}
	}
	return out
}

// ---- the operator's screen ---------------------------------------------------------

func (s *Screens) applications() *filament.BaseResource[*Row] {
	m := s.cfg.Merchants
	res := resource(s, SlugApplications, "Payment account application", "Payment account applications", "identification", 12, s.manages)
	res.CanEdit(func(ctx *filament.Context, r *Row) bool {
		return s.manages(ctx) && (r.app == nil || !r.app.Status.Final())
	})
	names := func(ctx *filament.Context) map[string]string {
		if s.cfg.TenantNames == nil {
			return nil
		}
		return s.cfg.TenantNames(ctx.GoContext())
	}
	res.Form(func(f *forms.Form) *forms.Form {
		outcome := forms.Select("status").Label("How does it stand?").Required().OptionList(
			forms.Option{Value: "in_review", Label: "With the payment company"},
			forms.Option{Value: "needs_info", Label: "We need more from the shop"},
			forms.Option{Value: "approved", Label: "The account is open, here are its keys"},
			forms.Option{Value: "rejected", Label: "Turned down"})
		schema := []forms.Component{
			forms.Hidden("driver"),
			forms.Grid(2).Schema(outcome,
				forms.TextInput("ref").Label("Their reference").MaxLength(120).HelperText("The application or merchant number at the payment company.")),
			forms.Textarea("message").Label("Message to the shop"),
		}
		for _, d := range m.Drivers() {
			fields := payments.Fields(key+d.Name+"__", d.Fields, false)
			if d.Name != "test" {
				mode := forms.Select(key + d.Name + "__mode").Label("These keys are for").Options(map[string]string{"live": "Real payments", "test": "Testing"}).Default("live")
				fields = append([]forms.Component{mode}, fields...)
			}
			schema = append(schema, forms.Section(d.Label+" keys").
				Description("Only needed once the account is open. They go straight onto the shop's own gateway, encrypted, and it starts taking payments.").
				Columns(2).VisibleWhen("driver", d.Name).Schema(fields...))
		}
		return f.Schema(schema...)
	})
	res.Table(func(t *tables.Table[*Row]) *tables.Table[*Row] {
		return t.Columns(
			col("tenant", "Shop", func(r *Row) string { return r.Tenant }).Weight("bold"),
			col("business", "Business", func(r *Row) string { return r.Business }),
			col("driver_name", "Payment company", func(r *Row) string { return r.DriverName }),
			tables.BadgeColumn[*Row]("status").Label("Status").Colors(statusColors).Labels(staffLabels).Value(func(r *Row) any { return r.Status }),
			col("ref", "Their reference", func(r *Row) string { return r.Ref }).Toggleable(),
			col("date", "Sent on", func(r *Row) string { return r.Date }),
		).
			Filters(tables.SelectFilter("status").Label("Status").Options(staffLabels)).
			Actions(tables.ViewAction[*Row](), tables.EditAction[*Row](), s.reveal())
	})
	res.Infolist(details("Shop"))
	res.OnList(func(ctx *filament.Context, _, _, _ string, n, perPage int, filters map[string]string) ([]*Row, int, error) {
		if !s.manages(ctx) {
			return nil, 0, nil
		}
		return list(s, ctx, core.Query{Status: core.Status(filters["status"])}, n, perPage, staffLabels, names(ctx))
	})
	res.OnFind(func(ctx *filament.Context, id string) (*Row, error) {
		if !s.manages(ctx) {
			return nil, filament.ErrRecordNotFound
		}
		return s.get(ctx, "", id, staffLabels, names(ctx))
	})
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error {
		if !s.manages(ctx) {
			return filament.ErrForbidden
		}
		gc, by := ctx.GoContext(), s.userName(ctx)
		if core.Status(text(data["status"])) != core.Approved {
			_, err := m.SetStatus(gc, id, core.Status(text(data["status"])), text(data["ref"]), text(data["message"]), by)
			return explain("message", err)
		}
		a, err := m.Get(gc, "", id)
		if err != nil {
			return filament.ErrRecordNotFound
		}
		d, ok := m.Payments().Registry().Driver(a.Driver)
		if !ok {
			return invalid("status", "That payment company isn't installed any more.")
		}
		prefix := key + a.Driver + "__"
		mode := payment.Mode(text(data[prefix+"mode"]))
		if a.Driver == "test" {
			mode = payment.ModeTest
		}
		_, err = m.Approve(gc, id, core.Approval{Mode: mode, Settings: payments.FieldValues(prefix, d.Fields, data),
			Ref: text(data["ref"]), Message: text(data["message"]), By: by})
		return explain("status", err)
	})
	res.NavigationBadge(func(ctx *filament.Context) string {
		if !s.manages(ctx) {
			return ""
		}
		_, n, err := m.List(ctx.GoContext(), core.Query{Status: core.Submitted, Limit: 1})
		if err != nil || n == 0 {
			return ""
		}
		return "New"
	})
	return res
}

// reveal shows the identity and bank numbers to type into the payment
// company's own form.
func (s *Screens) reveal() *tables.TableAction[*Row] {
	return tables.Action[*Row]("reveal").Label("Show the full numbers").Icon("heroicon-eye").
		Authorize(func(ctx context.Context, r *Row) bool {
			return s.manages(filament.FromContext(ctx)) && r.app != nil && !r.app.Status.Final()
		}).
		RequiresConfirmation().ModalDescription("Shows the identity and bank account numbers, to fill in the payment company's form.").
		Handle(func(ctx context.Context, r *Row, _ map[string]any) error {
			a, err := s.cfg.Merchants.Reveal(ctx, r.ID)
			if err != nil {
				return err
			}
			if s.cfg.OnReveal != nil {
				s.cfg.OnReveal(filament.FromContext(ctx), r.app)
			}
			var out []string
			for _, f := range s.cfg.Merchants.Fields(a.Driver) {
				if f.Secret() && a.Details[f.Name] != "" {
					out = append(out, f.Label+": "+a.Details[f.Name])
				}
			}
			return filament.ActionNotice(strings.Join(out, ". "))
		})
}
