package brandstudio

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image/jpeg"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/artwork"
	"github.com/hmmdlthf/golaravel/pkg/brandkit"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
)

// Slugs of the screens.
const (
	SlugSeals     = "seals"
	SlugPapers    = "business-papers"
	SlugMarketing = "marketing"
	SlugDetails   = "business-details"
)

// HiddenFields are fields an AI app has no use for (MCPHidden).
var HiddenFields = []string{"preview"}

// SealRow is a seal on the screen. The fields of Seal are its own; Title
// names the design in the list.
type SealRow struct {
	ID        string    `json:"id"`
	Preview   string    `json:"preview"` // a picture, as a data URI
	Title     string    `json:"title"`
	KindLabel string    `json:"kind_label"`
	UpdatedAt time.Time `json:"updated_at"`
	brandkit.Seal

	link string
}

// PaperRow is a business paper on the screen.
type PaperRow struct {
	ID        string    `json:"id"`
	Preview   string    `json:"preview"`
	Title     string    `json:"title"`
	KindLabel string    `json:"kind_label"`
	UpdatedAt time.Time `json:"updated_at"`
	brandkit.Paper

	link string
}

func label(list []brandkit.Choice, v string) string {
	for _, c := range list {
		if c.Value == v {
			return c.Label
		}
	}
	return v
}

func options(list []brandkit.Choice) []forms.Option {
	out := make([]forms.Option, len(list))
	for i, c := range list {
		out[i] = forms.Option{Value: c.Value, Label: c.Label}
	}
	return out
}

// maxPreviews is how many pictures are kept, at 15 to 70 KB each.
const maxPreviews = 200

// preview is the picture of a design. Lists show a dozen at a time, so the
// latest are kept, by everything that is drawn.
func (s *Studio) preview(d Design, b brandkit.Business, side int) string {
	d.Advert.Shown = "" // isn't drawn
	key := sha256.New()
	if err := json.NewEncoder(key).Encode([]any{side, d.Group, d.Seal, d.Paper, d.Advert, b, sha256.Sum256(b.Logo),
		d.item.Name, d.item.Price, d.item.OldPrice, d.item.Link, d.item.Code, d.item.Terms, d.item.Text, sha256.Sum256(d.item.Photo), sha256.Sum256(d.finished)}); err != nil {
		return preview(d, b, side)
	}
	k := [sha256.Size]byte(key.Sum(nil))
	s.mu.Lock()
	pic, ok := s.previews[k]
	s.mu.Unlock()
	if ok {
		return pic
	}
	pic = preview(d, b, side)
	s.mu.Lock()
	defer s.mu.Unlock()
	if pic == "" {
		return ""
	}
	if s.previews == nil || len(s.previews) >= maxPreviews {
		s.previews = map[[sha256.Size]byte]string{}
	}
	s.previews[k] = pic
	return pic
}

// preview is a picture of the design with room around it. "" when it can't
// be drawn any more, such as after the business details changed.
func preview(d Design, b brandkit.Business, side int) string {
	if d.Group == GroupPaper && d.Paper.Kind == brandkit.Signature {
		return signaturePreview(d.Paper, b, side)
	}
	drawn, err := pages(d, b)
	if err != nil {
		return ""
	}
	return framed(drawn[0], side, d.Group == GroupMarketing)
}

// framed puts a page in the middle of a 4:3 picture, as the cards show it.
// With a photo it is a JPEG, a fifth of the size.
func framed(p *artwork.Page, side int, photo bool) string {
	const pad = 1.12
	w := max(p.W, p.H*4/3) * pad
	h := w * 3 / 4
	out := artwork.New(w, h)
	out.Fill(artwork.Rect(0, 0, w, h), "#F1F5F9")
	out.Fill(artwork.Rect((w-p.W)/2, (h-p.H)/2, p.W, p.H), "#FFFFFF")
	out.PlaceCut(p, (w-p.W)/2, (h-p.H)/2)
	if photo {
		var b bytes.Buffer
		img, err := out.Raster(float64(side) * 25.4 / w)
		if err != nil || jpeg.Encode(&b, img, &jpeg.Options{Quality: 85}) != nil {
			return ""
		}
		return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
	}
	png, err := out.PreviewPNG(side)
	if err != nil {
		return ""
	}
	return dataURI(png)
}

// signaturePreview is a sketch: the real one is HTML.
func signaturePreview(p brandkit.Paper, b brandkit.Business, side int) string {
	page := artwork.New(100, 34)
	x := 6.0
	if len(b.Logo) > 0 && !p.HideLogo {
		page.Image(b.Logo, x, 7, 20, 20, artwork.Contain)
		x += 24
	}
	page.Fill(artwork.Rect(x, 6, 0.8, 22), p.Color)
	x += 4
	page.Text(p.Person, x, 12, artwork.Style{Size: 12, Bold: true, Serif: p.Serif, Color: "#1F2937"}.Fit(p.Person, 96-x))
	y := 17.5
	for _, l := range []string{strings.Trim(p.Role+", "+cmp.Or(b.Name, b.LegalName), ", "), cmp.Or(p.Phone, b.Phone), cmp.Or(p.Email, b.Email)} {
		if l != "" {
			page.Text(l, x, y, artwork.Style{Size: 8, Serif: p.Serif, Color: "#1F2937"}.Fit(l, 96-x))
			y += 4.4
		}
	}
	if page.Err() != nil {
		return ""
	}
	return framed(page, side, false)
}

func (s *Studio) sealRow(d Design, b brandkit.Business, user string, side int) *SealRow {
	return &SealRow{ID: d.ID, Preview: s.preview(d, b, side), Title: d.Name, KindLabel: label(brandkit.SealKinds, d.Seal.Kind),
		UpdatedAt: d.UpdatedAt, Seal: d.Seal, link: s.link(d, user)}
}

func (s *Studio) paperRow(d Design, b brandkit.Business, user string, side int) *PaperRow {
	return &PaperRow{ID: d.ID, Preview: s.preview(d, b, side), Title: d.Name, KindLabel: label(brandkit.PaperKinds, d.Paper.Kind),
		UpdatedAt: d.UpdatedAt, Paper: d.Paper, link: s.link(d, user)}
}

// The sides of pictures in pixels: on a card and on the page of a design.
const cardSide, pageSide = 480, 960

// screen is what the screens of designs share.
type screen[T any] struct {
	slug, group string
	access      Access
	id          func(T) string
	link        func(T) string
	title       func(T) string
	kind        func(T) string
	row         func(d Design, b brandkit.Business, user string, side int) T
	notice      func(T) string // optional
	tips        bool           // T has them
	form        func(f *forms.Form) *forms.Form
	fill        func(d *Design, b brandkit.Business, data map[string]any) error

	limit   int // most designs (0: MaxDesigns)
	perPage int // 0: 24
}

func resource[T any](s *Studio, c screen[T]) *filament.BaseResource[T] {
	sees, manages := s.sees(c.access), s.manages(c.access)
	res := filament.NewResource[T](c.slug)
	res.NavigationGroup(s.cfg.Group).RecordID(c.id).ContentGrid(240).PerPage(cmp.Or(c.perPage, 24)).
		CanViewAny(sees).CanView(func(ctx *filament.Context, _ T) bool { return sees(ctx) }).
		CanCreate(manages).CanEdit(func(ctx *filament.Context, _ T) bool { return manages(ctx) }).
		CanDelete(func(ctx *filament.Context, _ T) bool { return manages(ctx) }).
		CanDeleteAny(func(*filament.Context) bool { return false }).
		ViewAfterCreate()

	download := tables.Action[T]("download").Label("Download").Icon("arrow-down-tray").Color("primary").URL(c.link)
	res.Table(func(t *tables.Table[T]) *tables.Table[T] {
		cols := []tables.ColumnRenderer[T]{
			tables.ImageColumn[T]("preview").Label("Preview"),
			tables.TextColumn[T]("title").Label("Name").Weight("bold").Searchable().Value(func(r T) any { return c.title(r) }),
			tables.TextColumn[T]("kind_label").Label("Kind").Value(func(r T) any { return c.kind(r) }),
		}
		if c.notice != nil {
			cols = append(cols, tables.TextColumn[T]("notice").Label("Notice").Weight("bold").Value(func(r T) any { return c.notice(r) }))
		}
		return t.Columns(cols...).Actions(download)
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		entries := []infolists.Entry{infolists.ImageEntry("preview").Large(), infolists.TextEntry("kind_label").Label("Kind")}
		if c.notice != nil {
			entries = append(entries, infolists.TextEntry("notice").Label("Notice"))
		}
		if c.tips {
			entries = append(entries, infolists.TextEntry("tips").Label("Tips"))
		}
		return il.Schema(infolists.Section("Design").Columns(1).Schema(append(entries,
			infolists.TextEntry("updated_at").Label("Last changed").DateTime())...))
	})
	res.OnList(func(ctx *filament.Context, search, _, _ string, page, perPage int, _ map[string]string) ([]T, int, error) {
		if !sees(ctx) {
			return nil, 0, nil
		}
		account := s.account(ctx)
		all, err := s.cfg.Store.List(ctx.GoContext(), account, c.group)
		if err != nil {
			return nil, 0, err
		}
		search = strings.ToLower(strings.TrimSpace(search))
		found := all[:0]
		for _, d := range all {
			if strings.Contains(strings.ToLower(d.Name+" "+d.Seal.Middle+" "+d.Paper.Person+" "+d.Advert.Headline), search) {
				found = append(found, d)
			}
		}
		total := len(found)
		if perPage > 0 {
			from := min((max(page, 1)-1)*perPage, total)
			found = found[from:min(from+perPage, total)]
		}
		if len(found) == 0 {
			return nil, total, nil
		}
		b, err := s.cfg.Business(ctx.GoContext(), account)
		if err != nil {
			return nil, 0, err
		}
		user := s.userName(ctx)
		rows := make([]T, len(found))
		for i, d := range found {
			if err := s.load(ctx.GoContext(), &d); err != nil && !errors.Is(err, ErrNoItem) {
				slog.ErrorContext(ctx.GoContext(), "brand studio", "design", d.ID, "error", err) // shown without its picture
			}
			rows[i] = c.row(d, b, user, cardSide)
		}
		return rows, total, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (T, error) {
		var none T
		if !sees(ctx) {
			return none, filament.ErrForbidden
		}
		d, err := s.cfg.Store.Find(ctx.GoContext(), s.account(ctx), c.group, id)
		if err != nil {
			return none, err
		}
		b, err := s.cfg.Business(ctx.GoContext(), d.Owner)
		if err != nil {
			return none, err
		}
		if err := s.load(ctx.GoContext(), &d); err != nil && !errors.Is(err, ErrNoItem) {
			slog.ErrorContext(ctx.GoContext(), "brand studio", "design", d.ID, "error", err)
		}
		return c.row(d, b, s.userName(ctx), pageSide), nil
	})

	save := func(ctx *filament.Context, d Design, data map[string]any, action string) (Design, error) {
		b, err := s.cfg.Business(ctx.GoContext(), d.Owner)
		if err != nil {
			return d, err
		}
		uploaded := d.Advert.Upload
		if err := c.fill(&d, b, data); err != nil {
			return d, err
		}
		if err := s.load(ctx.GoContext(), &d); err != nil {
			return d, err
		}
		if err := check(&d, b); err != nil {
			return d, formError(err)
		}
		saved(&d)
		d.UpdatedAt = time.Time{}
		if v, ok := data["title"]; ok {
			d.Name = strings.Join(strings.Fields(text(v)), " ")
		}
		if d.Name == "" {
			d.Name = label(brandkit.SealKinds, d.Seal.Kind)
			if d.Seal.Kind == brandkit.WordStamp && d.Seal.Middle != "" {
				d.Name = d.Seal.Middle
			}
			if d.Group == GroupPaper {
				d.Name = strings.Trim(label(brandkit.PaperKinds, d.Paper.Kind)+" "+d.Paper.Person, " ")
			}
			if d.Group == GroupMarketing {
				d.Name = strings.Trim(d.item.Name+", "+label(brandkit.AdSizes, d.Advert.Size), " ,")
			}
		}
		if r := []rune(d.Name); len(r) > 100 {
			d.Name = string(r[:100])
		}
		if d, err = s.cfg.Store.Save(ctx.GoContext(), d, cmp.Or(c.limit, MaxDesigns)); err != nil {
			return d, err
		}
		if _, sent := data["upload"]; uploaded != "" && d.Advert.Upload == "" && !sent {
			s.drop(ctx.GoContext(), Design{Advert: Advert{Upload: uploaded}}) // drawn here from now on
		}
		return d, s.record(ctx, d, action)
	}
	res.Form(c.form)
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error {
		d, err := save(ctx, Design{Owner: s.account(ctx), Group: c.group}, data, Created)
		if err == nil {
			filament.SetCreatedID(ctx, d.ID)
		}
		return err
	})
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error {
		d, err := s.cfg.Store.Find(ctx.GoContext(), s.account(ctx), c.group, id)
		if err != nil {
			return err
		}
		_, err = save(ctx, d, data, Changed)
		return err
	})
	res.OnDelete(func(ctx *filament.Context, id string) error {
		d, err := s.cfg.Store.Find(ctx.GoContext(), s.account(ctx), c.group, id)
		if err != nil {
			return err
		}
		if err := s.cfg.Store.Delete(ctx.GoContext(), d.Owner, c.group, id); err != nil {
			return err
		}
		s.drop(ctx.GoContext(), d)
		return s.record(ctx, d, Deleted)
	})
	return res.History(func(ctx *filament.Context, id string, limit int) ([]filament.HistoryEntry, error) {
		events, err := s.cfg.Store.Events(ctx.GoContext(), s.account(ctx), c.group, id, limit)
		out := make([]filament.HistoryEntry, len(events))
		for i, e := range events {
			about := map[string]string{Created: "Created", Changed: "Changed", Deleted: "Deleted", Downloaded: "Downloaded"}[e.Action]
			if e.Detail != "" {
				about += ": " + e.Detail
			}
			out[i] = filament.HistoryEntry{ID: strconv.Itoa(i), Event: e.Action, Description: about, CauserName: e.By, At: e.At}
		}
		return out, err
	})
}

func (s *Studio) record(ctx *filament.Context, d Design, action string) error {
	return s.cfg.Store.Record(ctx.GoContext(), Event{Owner: d.Owner, Group: d.Group, DesignID: d.ID, Name: d.Name, Action: action, By: s.userName(ctx)})
}

func text(v any) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func on(v any) bool {
	b, err := strconv.ParseBool(text(v))
	return err == nil && b
}

func formError(err error) error {
	var bad *brandkit.FieldError
	if !errors.As(err, &bad) {
		return err
	}
	field := bad.Field
	if field == "logo" {
		field = "title" // the logo isn't on these forms
	}
	return &forms.ValidationError{Errors: map[string]string{field: bad.Problem}}
}

// fill writes the values of a form that are in data.
func fill(data map[string]any, texts map[string]*string, toggles map[string]*bool) {
	for name, field := range texts {
		if v, ok := data[name]; ok {
			*field = text(v)
		}
	}
	for name, field := range toggles {
		if v, ok := data[name]; ok {
			*field = on(v)
		}
	}
}

// business is the signed-in account's for the defaults of a form.
func (s *Studio) business(ctx context.Context) brandkit.Business {
	fctx := filament.FromContext(ctx)
	account := s.account(fctx)
	if account == "" {
		return brandkit.Business{}
	}
	b, err := s.cfg.Business(ctx, account)
	if err != nil {
		return brandkit.Business{}
	}
	return b
}

// Seals is the screen of seals and stamps.
func (s *Studio) Seals() *filament.BaseResource[*SealRow] {
	res := resource(s, screen[*SealRow]{
		slug: SlugSeals, group: GroupSeal, access: s.cfg.Seals, row: s.sealRow, form: s.sealForm, fill: fillSeal,
		id: func(r *SealRow) string { return r.ID }, link: func(r *SealRow) string { return r.link },
		title: func(r *SealRow) string { return r.Title }, kind: func(r *SealRow) string { return r.KindLabel },
	})
	return res.ModelName("Seal").PluralModelName("Seals & stamps").NavigationIcon("heroicon-check-badge")
}

func fillSeal(d *Design, b brandkit.Business, data map[string]any) error {
	start := d.ID == ""
	if start {
		d.Seal.Kind = text(data["kind"])
	}
	size := strconv.Itoa(d.Seal.Size)
	seal := &d.Seal
	fill(data, map[string]*string{"kind": &seal.Kind, "shape": &seal.Shape, "color": &seal.Color, "size": &size, "name": &seal.Name,
		"number": &seal.Number, "middle": &seal.Middle, "person": &seal.Person, "note": &seal.Note, "date": &seal.Date},
		map[string]*bool{"serif": &seal.Serif, "logo": &seal.Logo})
	seal.Date, _, _ = strings.Cut(seal.Date, "T")
	n, err := strconv.ParseFloat(cmp.Or(size, "0"), 64)
	if err != nil {
		return &forms.ValidationError{Errors: map[string]string{"size": "Give the width in millimetres"}}
	}
	seal.Size = int(n)
	if start { // what was left empty gets the usual wording of its kind
		usual := brandkit.NewSeal(seal.Kind, b)
		seal.Shape, seal.Color, seal.Size = cmp.Or(seal.Shape, usual.Shape), cmp.Or(seal.Color, usual.Color), cmp.Or(seal.Size, usual.Size)
		seal.Number, seal.Middle, seal.Note = cmp.Or(seal.Number, usual.Number), cmp.Or(seal.Middle, usual.Middle), cmp.Or(seal.Note, usual.Note)
	}
	return nil
}

func (s *Studio) sealForm(f *forms.Form) *forms.Form {
	kind := forms.Select("kind").Label("Kind").Required().OptionList(options(brandkit.SealKinds)...).Default(brandkit.CompanySeal)
	kind.HelperText("A company seal shows the registered name and number. Without a registered company, choose the business stamp")
	shape := forms.Select("shape").Label("Shape").OptionList(options(brandkit.SealShapes)...)
	shape.HelperText("Left empty, the usual shape of its kind")
	date := forms.DatePicker("date")
	date.Label("Date").HelperText("Only for one day. Left empty, a Paid stamp has a line to write it on")
	size := forms.TextInput("size").Label("Width").Numeric().Suffix("mm")
	size.HelperText(fmt.Sprintf("%d to %d. Left empty, the usual size", brandkit.MinSealSize, brandkit.MaxSealSize))
	return f.Schema(
		forms.Section("Seal").Columns(2).Schema(
			kind,
			forms.TextInput("title").Label("Name in your list").MaxLength(100).Placeholder("Company seal"),
			shape, size,
			forms.ColorPicker("color").Label("Ink colour").DefaultUsing(func(context.Context) any { return "" }),
			forms.Toggle("logo").Label("Logo in the middle").HelperText("In the colour of the ink. Use a simple logo"),
			forms.Toggle("serif").Label("Classic letters").HelperText("Letters with small feet, as on older seals"),
		),
		forms.Section("What it says").Description("Left empty, a new seal gets the usual wording of its kind.").Columns(2).Schema(
			forms.TextInput("name").Label("Business name").MaxLength(120).HelperText("Left empty, the registered name from your business details"),
			forms.TextInput("number").Label("Registration number").MaxLength(60).Placeholder("Reg. No. PV 00123456").
				HelperText("With its label. For a secretary, their own registration number"),
			forms.TextInput("middle").Label("Main words").MaxLength(60).Placeholder("Common Seal, Company Secretary, Paid"),
			forms.TextInput("person").Label("Person").MaxLength(80).HelperText("Who signs, such as the secretary"),
			forms.Textarea("note").Label("Extra lines").Rows(3).Placeholder("An address, or For and on behalf of"),
			date,
		),
	)
}

// Papers is the screen of business cards, letterheads, envelopes and email
// signatures.
func (s *Studio) Papers() *filament.BaseResource[*PaperRow] {
	res := resource(s, screen[*PaperRow]{
		slug: SlugPapers, group: GroupPaper, access: s.cfg.Papers, row: s.paperRow, form: s.paperForm, fill: fillPaper,
		id: func(r *PaperRow) string { return r.ID }, link: func(r *PaperRow) string { return r.link },
		title: func(r *PaperRow) string { return r.Title }, kind: func(r *PaperRow) string { return r.KindLabel },
	})
	return res.ModelName("Business paper").PluralModelName("Business papers").NavigationIcon("heroicon-identification")
}

func fillPaper(d *Design, _ brandkit.Business, data map[string]any) error {
	p := &d.Paper
	fill(data, map[string]*string{"kind": &p.Kind, "style": &p.Style, "color": &p.Color, "size": &p.Size, "person": &p.Person, "role": &p.Role,
		"phone": &p.Phone, "email": &p.Email, "website": &p.Website, "address": &p.Address, "tagline": &p.Tagline, "qr": &p.QR},
		map[string]*bool{"serif": &p.Serif, "hide_logo": &p.HideLogo})
	return nil
}

func (s *Studio) paperForm(f *forms.Form) *forms.Form {
	personal := []string{brandkit.Card, brandkit.Signature}
	return f.Schema(
		forms.Section("Design").Columns(2).Schema(
			forms.Select("kind").Label("Kind").Required().OptionList(options(brandkit.PaperKinds)...).Default(brandkit.Card),
			forms.TextInput("title").Label("Name in your list").MaxLength(100),
			forms.Select("style").Label("Look").OptionList(options(brandkit.PaperStyles)...).Default(brandkit.Classic),
			forms.Select("size").Label("Size").OptionList(options(brandkit.CardSizes)...).Default(brandkit.Card90).VisibleWhen("kind", brandkit.Card),
			forms.ColorPicker("color").Label("Colour").DefaultUsing(func(ctx context.Context) any {
				return brandkit.NewPaper(brandkit.Card, s.business(ctx)).Color
			}),
			forms.TextInput("tagline").Label("Short line under the name").MaxLength(120),
			forms.Toggle("serif").Label("Classic letters"),
			forms.Toggle("hide_logo").Label("Leave the logo out"),
		),
		forms.Section("Person").Columns(2).VisibleWhen("kind", personal...).Schema(
			forms.TextInput("person").Label("Name").MaxLength(80).HelperText("Left empty, a card shows the business"),
			forms.TextInput("role").Label("Role").MaxLength(80).Placeholder("Owner"),
			forms.TextInput("qr").Label("QR code opens").MaxLength(300).VisibleWhen("kind", brandkit.Card).
				Placeholder("https://").HelperText("A link, such as your shop. Left empty, there is no QR code"),
		),
		forms.Section("Contact").Description("Left empty, these come from your business details and stay up to date.").Columns(2).Schema(
			forms.TextInput("phone").Label("Phone").MaxLength(80),
			forms.TextInput("email").Label("Email").MaxLength(120),
			forms.TextInput("website").Label("Website").MaxLength(120),
			forms.Textarea("address").Label("Address").Rows(3),
		),
	)
}

// DetailsRow is an account's business details on the screen.
type DetailsRow struct {
	ID string `json:"id"`
	brandkit.Business
}

// Details is the screen of the business details that seals and papers use.
// It needs Config.SaveBusiness.
func (s *Studio) Details() *filament.BaseResource[*DetailsRow] {
	if s.cfg.SaveBusiness == nil {
		panic("brandstudio: Details needs Config.SaveBusiness")
	}
	sees, manages := s.sees(s.cfg.BusinessDetails), s.manages(s.cfg.BusinessDetails)
	res := filament.NewResource[*DetailsRow](SlugDetails)
	res.ModelName("Business details").PluralModelName("Business details").NavigationGroup(s.cfg.Group).NavigationIcon("heroicon-building-office").
		RecordID(func(r *DetailsRow) string { return r.ID }).
		CanViewAny(sees).CanView(func(ctx *filament.Context, _ *DetailsRow) bool { return sees(ctx) }).
		CanCreate(func(*filament.Context) bool { return false }).
		CanEdit(func(ctx *filament.Context, _ *DetailsRow) bool { return manages(ctx) }).
		CanDelete(func(*filament.Context, *DetailsRow) bool { return false }).
		CanDeleteAny(func(*filament.Context) bool { return false })
	res.Table(func(t *tables.Table[*DetailsRow]) *tables.Table[*DetailsRow] {
		col := func(name, label string, v func(*DetailsRow) string) tables.ColumnRenderer[*DetailsRow] {
			return tables.TextColumn[*DetailsRow](name).Label(label).Value(func(r *DetailsRow) any { return v(r) })
		}
		return t.Columns(
			col("legal_name", "Registered name", func(r *DetailsRow) string { return r.Legal() }),
			col("company_no", "Registration number", func(r *DetailsRow) string { return r.CompanyNo }),
			col("tax_no", "Tax number", func(r *DetailsRow) string { return r.TaxNo }),
			col("phone", "Phone", func(r *DetailsRow) string { return r.Phone }),
		).Actions(tables.EditAction[*DetailsRow]())
	})
	res.Form(func(f *forms.Form) *forms.Form {
		return f.Schema(
			forms.Section("Registration").Description("As on your registration certificate. Seals and letterheads use these.").Columns(2).Schema(
				forms.TextInput("legal_name").Label("Registered name").MaxLength(120).Placeholder("Clay & Co (Pvt) Ltd"),
				forms.TextInput("company_no").Label("Registration number").MaxLength(50).Placeholder("PV 00123456").
					HelperText("Of the company, or of the business name"),
				forms.TextInput("tax_no").Label("Tax number").MaxLength(50),
			),
			forms.Section("Contact").Columns(2).Schema(
				forms.TextInput("phone").Label("Phone").MaxLength(30),
				forms.TextInput("email").Label("Email").Email().MaxLength(120),
				forms.TextInput("website").Label("Website").MaxLength(120),
				forms.Textarea("address").Label("Address").Rows(3),
			),
		)
	})
	find := func(ctx *filament.Context) (*DetailsRow, error) {
		b, err := s.cfg.Business(ctx.GoContext(), s.account(ctx))
		return &DetailsRow{s.account(ctx), b}, err
	}
	res.OnList(func(ctx *filament.Context, _, _, _ string, _, _ int, _ map[string]string) ([]*DetailsRow, int, error) {
		if !sees(ctx) {
			return nil, 0, nil
		}
		r, err := find(ctx)
		return []*DetailsRow{r}, 1, err
	})
	res.OnFind(func(ctx *filament.Context, id string) (*DetailsRow, error) {
		if !sees(ctx) || id != s.account(ctx) {
			return nil, filament.ErrForbidden
		}
		return find(ctx)
	})
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error {
		if id != s.account(ctx) {
			return filament.ErrForbidden
		}
		b, err := s.cfg.Business(ctx.GoContext(), id)
		if err != nil {
			return err
		}
		fill(data, map[string]*string{"legal_name": &b.LegalName, "company_no": &b.CompanyNo, "tax_no": &b.TaxNo, "address": &b.Address,
			"phone": &b.Phone, "email": &b.Email, "website": &b.Website}, nil)
		for name, v := range map[string]string{"legal_name": b.LegalName, "address": b.Address} {
			if !artwork.Drawable(v) {
				return &forms.ValidationError{Errors: map[string]string{name: "This has a letter or sign that can't be printed, such as an emoji"}}
			}
		}
		return s.cfg.SaveBusiness(ctx, id, b)
	})
	return res
}
