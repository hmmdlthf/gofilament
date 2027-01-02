// Package leads is the screens for leads kept with golaravel's pkg/leads:
// businesses that may become customers, as a list and a board, with what was
// said and when to get back to them.
//
//	s, err := leads.New(leads.Config{Leads: l, Owner: tenantOf, CountryCode: "94"})
//	s.Screens(panel)
//	panel.Widgets(s.Widget())
//
// Everyone who CanSee sees all of the owner's leads, unless SeesAll says
// they work only with their own (Lead.UserID).
package leads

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
	"time"

	"github.com/hmmdlthf/golaravel/pkg/leads"
	"github.com/hmmdlthf/golaravel/pkg/payment"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/gofilament/pkg/widgets"
)

// Slug is the slug of the screen when Config.Slug is empty.
const Slug = "leads"

// Config configures the screens. Leads and Owner are required.
type Config struct {
	Leads *leads.Leads
	// Owner is whose leads the signed-in user works with ("": nobody's).
	Owner func(ctx *filament.Context) string
	// CanSee decides who sees leads, CanEdit who adds and changes them.
	// nil: everyone with an Owner.
	CanSee, CanEdit func(ctx *filament.Context) bool
	// SeesAll says whether a user sees everyone's leads; otherwise only the
	// ones they look after. nil: everyone does.
	SeesAll func(ctx *filament.Context) bool
	// Users are who can look after a lead. nil: nobody is asked.
	Users func(ctx *filament.Context) ([]User, error)
	// UserName is written on what a user does (nil: the user's ID).
	UserName func(ctx *filament.Context) string
	// Receivers are who a lead can be passed on to, by owner. nil: nobody.
	Receivers func(ctx *filament.Context) ([]User, error)
	// OnPass runs after a lead was passed on, with who has it now, such as to
	// tell them.
	OnPass func(ctx *filament.Context, to string, l *leads.Lead)
	// Offers are what a lead can be offered, such as plans at the owner's
	// prices. nil: offers are written in the notes.
	Offers func(ctx *filament.Context) ([]Offer, error)
	// Currency is what a lead's worth is typed in ("": it isn't asked).
	Currency func(ctx *filament.Context) string
	// Kind is the kind of leads this screen has (Lead.Kind), for apps with
	// a screen for each.
	Kind string
	// CountryCode ("94") turns a local number into the one WhatsApp needs.
	CountryCode string
	// Message is the text a WhatsApp message to a lead starts with.
	Message func(ctx context.Context, l *leads.Lead) string
	// Messages adds a screen for one message to many leads. nil: no such
	// screen.
	Messages *MessagesConfig
	// Actions are more things to do with a lead, after the built-in ones, for
	// who may change it.
	Actions []Action

	// Slug, Name, Plural, Group, Icon and Sort are how the panel shows it.
	Slug, Name, Plural, Group, Icon string
	Sort                            int
}

// User is someone who can sign in to the panel, or an owner to pass a lead
// on to.
type User struct{ ID, Name string }

// Action is something an app lets people do with an open lead.
type Action struct {
	// Name is its key in the API ("register"); Help is asked before it runs,
	// and Done is said after.
	Name, Label, Icon, Help, Done string
	// For decides which open leads have it (nil: all).
	For func(ctx *filament.Context, leadID string) bool
	// Do runs it. The user sees what its error says.
	Do func(ctx *filament.Context, l *leads.Lead) error
}

// Offer is something a lead can be offered: Label says what and for how much.
type Offer struct {
	ID, Label string
	Amount    int64 // minor units of Currency
	Currency  string
}

// Screens are the screens of one Leads.
type Screens struct{ cfg Config }

// New checks the configuration.
func New(cfg Config) (*Screens, error) {
	if cfg.Leads == nil || cfg.Owner == nil {
		return nil, errors.New("leads: Leads and Owner are required")
	}
	cfg.Slug, cfg.Name, cfg.Plural = cmp.Or(cfg.Slug, Slug), cmp.Or(cfg.Name, "Lead"), cmp.Or(cfg.Plural, "Leads")
	cfg.Icon = cmp.Or(cfg.Icon, "heroicon-phone")
	if cfg.Messages != nil {
		m := *cfg.Messages
		m.Slug, m.Icon = cmp.Or(m.Slug, MessagesSlug), cmp.Or(m.Icon, "heroicon-envelope")
		if m.Wait <= 0 {
			m.Wait = 10 * time.Minute
		}
		cfg.Messages = &m
	}
	return &Screens{cfg}, nil
}

// Row is a lead on the screen.
type Row struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Contact  string  `json:"contact"`
	Phone    string  `json:"phone"`
	Email    string  `json:"email"`
	Place    string  `json:"place"`
	Business string  `json:"business"`
	Source   string  `json:"source"`
	Stage    string  `json:"stage"`
	State    string  `json:"state"`
	Value    float64 `json:"value,omitempty"`
	Worth    string  `json:"worth"`
	NextAt   string  `json:"next_at"`
	Next     string  `json:"next"`
	Why      string  `json:"why"`
	UserID   string  `json:"user_id"`
	User     string  `json:"user"`
	Reason   string  `json:"reason"`
	Offer    string  `json:"offer"`
	Passed   string  `json:"passed"`
	Added    string  `json:"added"`
	Log      []Entry `json:"log"`
	open     bool
	whatsapp string
}

// Entry is a line of what happened.
type Entry struct {
	When string `json:"when"`
	What string `json:"what"`
	Text string `json:"text"`
	By   string `json:"by"`
}

func (s *Screens) owner(ctx *filament.Context) string {
	if ctx == nil || ctx.User() == nil {
		return ""
	}
	return s.cfg.Owner(ctx)
}

func (s *Screens) sees(ctx *filament.Context) bool {
	return s.owner(ctx) != "" && (s.cfg.CanSee == nil || s.cfg.CanSee(ctx))
}

func (s *Screens) edits(ctx *filament.Context) bool {
	return s.sees(ctx) && (s.cfg.CanEdit == nil || s.cfg.CanEdit(ctx))
}

func (s *Screens) seesAll(ctx *filament.Context) bool {
	return s.cfg.SeesAll == nil || s.cfg.SeesAll(ctx)
}

// mine reports whether the user may work with the lead.
func (s *Screens) mine(ctx *filament.Context, l *leads.Lead) bool {
	return l.Kind == s.cfg.Kind && (s.seesAll(ctx) || l.UserID == ctx.User().GetAuthIdentifier())
}

func (s *Screens) userName(ctx *filament.Context) string {
	if s.cfg.UserName != nil {
		return s.cfg.UserName(ctx)
	}
	return ctx.User().GetAuthIdentifier()
}

func (s *Screens) currency(ctx *filament.Context) string {
	if s.cfg.Currency == nil || ctx == nil || ctx.User() == nil {
		return ""
	}
	return s.cfg.Currency(ctx)
}

// List are the leads the signed-in user works with.
func (s *Screens) List(ctx *filament.Context) ([]*leads.Lead, error) {
	if !s.sees(ctx) {
		return nil, nil
	}
	list, err := s.cfg.Leads.List(ctx.GoContext(), s.owner(ctx))
	return slices.DeleteFunc(list, func(l *leads.Lead) bool { return !s.mine(ctx, l) }), err
}

// Add writes down a lead as the signed-in user, for apps with another way in
// than the screen.
func (s *Screens) Add(ctx *filament.Context, l leads.Lead) (*leads.Lead, error) {
	if !s.edits(ctx) {
		return nil, filament.ErrForbidden
	}
	l.Kind = s.cfg.Kind
	if !s.seesAll(ctx) {
		l.UserID = ctx.User().GetAuthIdentifier()
	}
	if err := s.twice(ctx, l); err != nil {
		return nil, err
	}
	return s.cfg.Leads.Add(ctx.GoContext(), s.owner(ctx), l, s.userName(ctx))
}

// Note writes down what happened as the signed-in user (leads.Leads.Note),
// and moves the lead to stage ("": it stays where it is).
func (s *Screens) Note(ctx *filament.Context, id, what, text, next, stage, reason string) (*leads.Lead, error) {
	if !s.edits(ctx) {
		return nil, filament.ErrForbidden
	}
	l, err := s.lead(ctx, id)
	if err != nil {
		return nil, err
	}
	if text != "" || what != "" {
		if l, err = s.cfg.Leads.Note(ctx.GoContext(), s.owner(ctx), id, s.userName(ctx), what, text, next); err != nil {
			return nil, err
		}
		next = ""
	}
	if next == "" && stage == "" {
		return l, nil
	}
	return s.cfg.Leads.Update(ctx.GoContext(), s.owner(ctx), id, s.userName(ctx), func(l *leads.Lead) error {
		l.NextAt = cmp.Or(next, l.NextAt)
		if stage != "" {
			l.Stage, l.Reason = stage, reason
		}
		return nil
	})
}

// lead is one the signed-in user may work with.
func (s *Screens) lead(ctx *filament.Context, id string) (*leads.Lead, error) {
	if !s.sees(ctx) {
		return nil, filament.ErrForbidden
	}
	l, err := s.cfg.Leads.Lead(ctx.GoContext(), s.owner(ctx), id)
	if err != nil {
		return nil, explain(err)
	}
	if !s.mine(ctx, l) {
		return nil, filament.ErrRecordNotFound
	}
	return l, nil
}

func names(ctx *filament.Context, of func(*filament.Context) ([]User, error)) []User {
	if of == nil || ctx == nil || ctx.User() == nil {
		return nil
	}
	list, err := of(ctx)
	if err != nil {
		slog.ErrorContext(ctx.GoContext(), "leads: names", "error", err)
	}
	return list
}

func name(list []User, id, gone string) string {
	if id == "" {
		return ""
	}
	for _, u := range list {
		if u.ID == id {
			return u.Name
		}
	}
	return gone
}

func (s *Screens) stage(key string) string {
	for _, x := range s.cfg.Leads.Stages() {
		if x.Key == key {
			return x.Label
		}
	}
	return ""
}

// rows fills in names once for all leads.
func (s *Screens) rows(ctx *filament.Context, list []*leads.Lead) ([]*Row, error) {
	users := names(ctx, s.cfg.Users)
	var receivers []User
	if slices.ContainsFunc(list, func(l *leads.Lead) bool { return l.PassedTo != "" }) {
		receivers = names(ctx, s.cfg.Receivers)
	}
	out := make([]*Row, len(list))
	for i, l := range list {
		r := &Row{ID: l.ID, Name: l.Name, Contact: l.Contact, Phone: l.Phone, Email: l.Email, Place: l.Place, Business: l.Business, Source: l.Source,
			Stage: l.Stage, State: s.stage(l.Stage), NextAt: l.NextAt, Next: l.Next, Why: s.cfg.Leads.Due(l), UserID: l.UserID,
			User: name(users, l.UserID, "Someone who left"), Reason: l.Reason, Offer: l.Offer, Added: l.CreatedAt.Format("2006-01-02"), open: l.Open()}
		if l.Value > 0 && l.Currency != "" {
			r.Value = float64(l.Value) / math.Pow10(payment.Exponent(l.Currency))
			r.Worth = payment.FormatMoney(l.Value, l.Currency)
		}
		if l.PassedTo != "" {
			there, err := s.cfg.Leads.Passed(ctx.GoContext(), l)
			if err != nil {
				return nil, err
			}
			r.Passed = name(receivers, l.PassedTo, "Someone else") + ": " + cmp.Or(s.stage(there), "taken off their list")
		}
		for _, e := range l.Log {
			r.Log = append(r.Log, Entry{e.At.Format("2006-01-02"), e.What, e.Text, e.By})
		}
		if n := WhatsApp(l.Phone, s.cfg.CountryCode); n != "" {
			r.whatsapp = "https://wa.me/" + n
			if s.cfg.Message != nil {
				if m := s.cfg.Message(ctx.GoContext(), l); m != "" {
					r.whatsapp += "?text=" + url.QueryEscape(m)
				}
			}
		}
		out[i] = r
	}
	return out, nil
}

// WhatsApp is a phone number as wa.me wants it: digits with the country
// code. "" when it isn't known which country a local number is in.
func WhatsApp(phone, country string) string {
	p := strings.TrimSpace(phone)
	d := onlyDigits(p)
	switch {
	case len(d) < 7:
		return ""
	case strings.HasPrefix(p, "+"):
		return d
	case strings.HasPrefix(d, "00"):
		return d[2:]
	case country != "" && strings.HasPrefix(d, "0"):
		return country + d[1:]
	case country != "" && strings.HasPrefix(d, country) && len(d) > 9:
		return d
	case country != "" && len(d) <= 9:
		return country + d
	}
	return ""
}

// boardText is the second line of a card on the board.
func (r *Row) boardText() string {
	parts := []string{}
	for _, p := range []string{r.Worth, r.User, r.Passed} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	if r.Why != "" {
		parts = append(parts, r.Why)
	} else if r.NextAt != "" {
		parts = append(parts, "Follow up "+r.NextAt)
	}
	return strings.Join(parts, " · ")
}

// Screens adds the screen to a panel. Call it before p.Register.
func (s *Screens) Screens(p *filament.Panel) {
	p.Resources(s.resource())
	if s.cfg.Messages != nil {
		p.Resources(s.messages())
	}
}

func (s *Screens) resource() *filament.BaseResource[*Row] {
	res := filament.NewResource[*Row](s.cfg.Slug)
	edit := func(ctx *filament.Context, _ *Row) bool { return s.edits(ctx) }
	res.ModelName(s.cfg.Name).PluralModelName(s.cfg.Plural).NavigationGroup(s.cfg.Group).NavigationIcon(s.cfg.Icon).
		NavigationSort(s.cfg.Sort).Pagination(50).
		RecordID(func(r *Row) string { return r.ID }).
		CanViewAny(s.sees).CanView(func(ctx *filament.Context, _ *Row) bool { return s.sees(ctx) }).
		CanCreate(s.edits).CanEdit(edit).CanDelete(edit).CanDeleteAny(s.edits).
		Tabs(&filament.ResourceTab{Key: "open", Label: "Open", Query: map[string]string{"show": "open"}},
			&filament.ResourceTab{Key: "due", Label: "To do now", Query: map[string]string{"show": "due"}},
			&filament.ResourceTab{Key: "won", Label: "Won", Query: map[string]string{"show": "won"}},
			&filament.ResourceTab{Key: "lost", Label: "Lost", Query: map[string]string{"show": "lost"}},
			&filament.ResourceTab{Key: "all", Label: "All"}).
		NavigationBadge(func(ctx *filament.Context) string {
			list, _ := s.List(ctx)
			n := 0
			for _, l := range list {
				if s.cfg.Leads.Due(l) != "" {
					n++
				}
			}
			if n == 0 {
				return ""
			}
			return strconv.Itoa(n)
		})
	colors := map[string]string{}
	for _, x := range s.cfg.Leads.Stages() {
		switch x.Key {
		case leads.StageWon:
			colors[x.Label] = "success"
		case leads.StageLost:
			colors[x.Label] = "gray"
		case leads.StageNew:
			colors[x.Label] = "warning"
		default:
			colors[x.Label] = "info"
		}
	}
	res.Table(func(t *tables.Table[*Row]) *tables.Table[*Row] {
		cols := []tables.ColumnRenderer[*Row]{
			tables.TextColumn[*Row]("name").Label("Name").Weight("bold").Searchable(),
			tables.TextColumn[*Row]("contact").Label("Ask for").Toggleable(),
			tables.TextColumn[*Row]("phone").Label("Phone"),
			tables.BadgeColumn[*Row]("state").Label("Stage").Colors(colors),
			tables.TextColumn[*Row]("why").Label("To do"),
			tables.TextColumn[*Row]("next_at").Label("Follow up on"),
			tables.TextColumn[*Row]("next").Label("What for").Toggleable(),
		}
		if s.cfg.Currency != nil {
			cols = append(cols, tables.TextColumn[*Row]("worth").Label("Worth").Toggleable())
		}
		if s.cfg.Users != nil {
			cols = append(cols, tables.TextColumn[*Row]("user").Label("In charge").Toggleable())
		}
		if s.cfg.Receivers != nil {
			cols = append(cols, tables.TextColumn[*Row]("passed").Label("Passed on to").Toggleable())
		}
		cols = append(cols,
			tables.TextColumn[*Row]("place").Label("Place").Toggleable().ToggledHiddenByDefault(),
			tables.TextColumn[*Row]("business").Label("Business").Toggleable().ToggledHiddenByDefault(),
			tables.TextColumn[*Row]("source").Label("From").Toggleable().ToggledHiddenByDefault(),
			tables.TextColumn[*Row]("added").Label("Added").Toggleable().ToggledHiddenByDefault())
		return t.Columns(cols...).Actions(s.actions()...).HeaderActions(tables.ImportAction[*Row]())
	})
	res.Form(s.form)
	res.ImportHeadings(headings).OnImport(s.importing).ImportHelp("Choose an Excel or CSV file with a heading above each column, such as Name, Phone and Place. " +
		"You see every line before anything is added, and who is on your list already is left out. Only bring in people who may expect to hear from you.")
	res.Infolist(s.infolist(colors))
	s.board(res)

	res.OnList(func(ctx *filament.Context, search, _, _ string, page, perPage int, filters map[string]string) ([]*Row, int, error) {
		list, err := s.List(ctx)
		if err != nil {
			return nil, 0, err
		}
		q := strings.ToLower(strings.TrimSpace(search))
		list = slices.DeleteFunc(list, func(l *leads.Lead) bool {
			if st := filters["stage"]; st != "" && l.Stage != st {
				return true
			}
			switch filters["show"] {
			case "open":
				if !l.Open() {
					return true
				}
			case "due":
				if s.cfg.Leads.Due(l) == "" {
					return true
				}
			case "won", "lost":
				if l.Stage != filters["show"] {
					return true
				}
			}
			return !strings.Contains(strings.ToLower(strings.Join([]string{l.Name, l.Contact, l.Phone, l.Email, l.Place, l.Business, l.Source}, " ")), q)
		})
		total := len(list)
		if perPage > 0 {
			from := min((max(page, 1)-1)*perPage, total)
			list = list[from:min(from+perPage, total)]
		}
		rows, err := s.rows(ctx, list)
		return rows, total, err
	})
	res.OnFind(func(ctx *filament.Context, id string) (*Row, error) {
		l, err := s.lead(ctx, id)
		if err != nil {
			return nil, err
		}
		rows, err := s.rows(ctx, []*leads.Lead{l})
		if err != nil {
			return nil, err
		}
		return rows[0], nil
	})
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		l := leads.Lead{Kind: s.cfg.Kind}
		if err := s.fill(ctx, &l, data); err != nil {
			return err
		}
		l.Log = []leads.Entry{{Text: text(data["note"])}}
		out, err := s.Add(ctx, l)
		if err != nil {
			return explain(err, formFields...)
		}
		filament.SetCreatedID(ctx, out.ID)
		return nil
	})
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error {
		return s.change(ctx, id, func(l *leads.Lead) error { return s.fill(ctx, l, data) }, formFields...)
	})
	res.OnDelete(func(ctx *filament.Context, id string) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		if _, err := s.lead(ctx, id); err != nil {
			return err
		}
		return explain(s.cfg.Leads.Delete(ctx.GoContext(), s.owner(ctx), id))
	})
	return res
}

// twice refuses a lead whose phone or email is on the list already.
func (s *Screens) twice(ctx *filament.Context, l leads.Lead) error {
	old, err := s.cfg.Leads.Same(ctx.GoContext(), s.owner(ctx), l.Phone, l.Email)
	if err != nil || old == nil || old.Kind != s.cfg.Kind {
		return err
	}
	return s.known(ctx, old, l.Phone)
}

// known says that old is who somebody wants to add, with phone or by email.
func (s *Screens) known(ctx *filament.Context, old *leads.Lead, phone string) error {
	field := "email"
	if leads.Match([]*leads.Lead{old}, phone, "") != nil {
		field = "phone"
	}
	msg := "Someone in your team is already talking to them."
	if s.mine(ctx, old) {
		msg = old.Name + " is on your list with this " + field + "."
	}
	return &forms.ValidationError{Errors: map[string]string{field: msg}}
}

// headings are what people call the columns of their lists.
var headings = map[string][]string{
	"name":    {"Name", "Business", "Business name", "Shop", "Shop name", "Company", "Company name", "Customer", "Customer name", "Store"},
	"contact": {"Contact", "Contact person", "Contact name", "Owner", "Owner name", "Person", "Manager"},
	"phone": {"Phone no", "Phone number", "Telephone", "Telephone no", "Tel", "Tel no", "Mobile", "Mobile no", "Mobile number",
		"Contact no", "Contact number", "WhatsApp", "WhatsApp no", "WhatsApp number"},
	"email":    {"Email address", "E-mail", "E-mail address", "Mail"},
	"place":    {"Address", "City", "Town", "Area", "Location", "District"},
	"business": {"Type", "Business type", "Type of business", "Category", "Industry"},
	"source":   {"Source", "From", "Found by"},
	"next_at":  {"Follow up", "Follow up date", "Next date"},
	"note":     {"Note", "Notes", "Remark", "Remarks", "Comment", "Comments"},
	"user_id":  {"Assigned to", "Salesperson", "Sales person"},
}

// importing readies a list of leads from a file: it fills in what lists
// leave out, and refuses who is on the owner's list or in the file already.
func (s *Screens) importing(ctx *filament.Context) (func(data map[string]any) error, error) {
	if !s.edits(ctx) {
		return nil, filament.ErrForbidden
	}
	list, err := s.cfg.Leads.List(ctx.GoContext(), s.owner(ctx))
	if err != nil {
		return nil, err
	}
	list = slices.DeleteFunc(list, func(l *leads.Lead) bool { return l.Kind != s.cfg.Kind })
	var file []*leads.Lead
	set := func(data map[string]any, k, v string) {
		if text(data[k]) == "" && v != "" {
			data[k] = v
		}
	}
	return func(data map[string]any) error {
		set(data, "name", text(data["contact"]))
		set(data, "stage", leads.StageNew)
		set(data, "source", "From a list")
		phone, email := text(data["phone"]), text(data["email"])
		// a spreadsheet takes the 0 off a phone number
		if d := onlyDigits(phone); d == phone && len(d) == 9 && s.cfg.CountryCode != "" && d[0] != '0' {
			phone = "0" + d
			data["phone"] = phone
		}
		if old := leads.Match(list, phone, email); old != nil {
			return s.known(ctx, old, phone)
		}
		if leads.Match(file, phone, email) != nil {
			return &forms.ValidationError{Errors: map[string]string{"": "They are in this file already, further up."}}
		}
		file = append(file, &leads.Lead{Phone: phone, Email: email})
		return nil
	}, nil
}

func onlyDigits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

func (s *Screens) change(ctx *filament.Context, id string, fn func(l *leads.Lead) error, fields ...string) error {
	if !s.edits(ctx) {
		return filament.ErrForbidden
	}
	_, err := s.cfg.Leads.Update(ctx.GoContext(), s.owner(ctx), id, s.userName(ctx), func(l *leads.Lead) error {
		if !s.mine(ctx, l) {
			return leads.ErrNotFound
		}
		return fn(l)
	})
	return explain(err, fields...)
}

var formFields = []string{"name", "contact", "phone", "email", "place", "business", "source", "stage", "reason", "value", "next_at", "next", "user_id", "note"}

func (s *Screens) fill(ctx *filament.Context, l *leads.Lead, data map[string]any) error {
	for k, to := range map[string]*string{"name": &l.Name, "contact": &l.Contact, "phone": &l.Phone, "email": &l.Email, "place": &l.Place,
		"business": &l.Business, "source": &l.Source, "stage": &l.Stage, "next": &l.Next, "reason": &l.Reason} {
		if v, ok := data[k]; ok {
			*to = text(v)
		}
	}
	if v, ok := data["next_at"]; ok {
		l.NextAt = day(v)
	}
	if v, ok := data["value"]; ok {
		cur := cmp.Or(l.Currency, s.currency(ctx))
		n, err := strconv.ParseFloat(cmp.Or(strings.ReplaceAll(text(v), ",", ""), "0"), 64)
		if err != nil || math.IsNaN(n) || n < 0 || n > 1e12 {
			return &forms.ValidationError{Errors: map[string]string{"value": "Enter an amount."}}
		}
		l.Value, l.Currency = int64(math.Round(n*math.Pow10(payment.Exponent(cur)))), cur
	}
	if v, ok := data["user_id"]; ok && s.seesAll(ctx) {
		id := text(v)
		if id != "" && id != l.UserID && name(names(ctx, s.cfg.Users), id, "") == "" {
			return &forms.ValidationError{Errors: map[string]string{"user_id": "Choose someone of your team."}}
		}
		l.UserID = id
	}
	if !s.seesAll(ctx) {
		l.UserID = ctx.User().GetAuthIdentifier()
	}
	return nil
}

func (s *Screens) form(f *forms.Form) *forms.Form {
	var stages []forms.Option
	for _, x := range s.cfg.Leads.Stages() {
		stages = append(stages, forms.Option{Value: x.Key, Label: x.Label})
	}
	follow := []forms.Component{
		forms.Select("stage").Label("Stage").Required().OptionList(stages...).Default(leads.StageNew),
		help(forms.DatePicker("next_at").Label("Follow up on"), "It is on your to-do list that day"),
		forms.TextInput("next").Label("What for").MaxLength(200).Placeholder("Show the demo"),
	}
	if s.cfg.Currency != nil {
		follow = append(follow, forms.TextInput("value").Label("Worth").Numeric().HelperText("What it is worth to you when they say yes"))
	}
	if s.cfg.Users != nil {
		follow = append(follow, forms.Select("user_id").Label("In charge").OptionsUsing(options(s.cfg.Users)).Searchable().RequiresFeature(func(ctx context.Context) bool {
			fc := filament.FromContext(ctx)
			return fc != nil && fc.User() != nil && s.seesAll(fc)
		}))
	}
	return f.Schema(
		forms.Section("Who").Columns(2).Schema(
			forms.TextInput("name").Label("Business or person").Required().MaxLength(200),
			forms.TextInput("contact").Label("Ask for").MaxLength(200).Placeholder("The owner's name"),
			forms.TextInput("phone").Label("Phone").MaxLength(40),
			forms.TextInput("email").Label("Email").MaxLength(200),
			forms.TextInput("place").Label("Place").MaxLength(200),
			forms.TextInput("business").Label("Kind of business").MaxLength(100).Placeholder("Grocery"),
			forms.TextInput("source").Label("How you found them").MaxLength(100).Placeholder("Visit, Facebook, a friend"),
		),
		forms.Section("Follow-up").Columns(2).Schema(follow...),
		forms.Section("What you know about them").HiddenOnEdit().Schema(
			forms.Textarea("note").Label("Note").Rows(3),
		),
	)
}

// options are choices read from the app.
func options(of func(*filament.Context) ([]User, error)) func(context.Context) []forms.Option {
	return func(ctx context.Context) []forms.Option {
		list := names(filament.FromContext(ctx), of)
		out := make([]forms.Option, len(list))
		for i, u := range list {
			out[i] = forms.Option{Value: u.ID, Label: u.Name}
		}
		return out
	}
}

func (s *Screens) infolist(colors map[string]string) func(*infolists.Infolist) *infolists.Infolist {
	return func(il *infolists.Infolist) *infolists.Infolist {
		stage := infolists.BadgeEntry("state").Colors(colors)
		stage.Label("Stage")
		follow := []infolists.Entry{
			stage, infolists.TextEntry("why").Label("To do"),
			infolists.TextEntry("next_at").Label("Follow up on"), infolists.TextEntry("next").Label("What for"),
		}
		if s.cfg.Currency != nil {
			follow = append(follow, infolists.TextEntry("worth").Label("Worth"))
		}
		if s.cfg.Users != nil {
			follow = append(follow, infolists.TextEntry("user").Label("In charge"))
		}
		if s.cfg.Offers != nil {
			follow = append(follow, infolists.TextEntry("offer").Label("Offered"))
		}
		if s.cfg.Receivers != nil {
			follow = append(follow, infolists.TextEntry("passed").Label("Passed on to"))
		}
		return il.Schema(
			infolists.Section(s.cfg.Name).Columns(3).Schema(
				infolists.TextEntry("name").Label("Name").Weight("bold"), infolists.TextEntry("contact").Label("Ask for"),
				infolists.TextEntry("phone").Label("Phone").Copyable(), infolists.TextEntry("email").Label("Email").Copyable(),
				infolists.TextEntry("place").Label("Place"), infolists.TextEntry("business").Label("Kind of business"),
				infolists.TextEntry("source").Label("How you found them"), infolists.TextEntry("added").Label("Added"),
			),
			infolists.Section("Follow-up").Columns(3).Schema(follow...),
			infolists.Section("What happened").Schema(infolists.RepeatableEntry("log").Columns(4).Schema(
				infolists.TextEntry("when").Label("Day"), infolists.TextEntry("what").Label("What"),
				infolists.TextEntry("text").Label("Notes"), infolists.TextEntry("by").Label("By"),
			)),
		)
	}
}

// act is an action that changes a lead.
func (s *Screens) act(name, label, icon string) *tables.TableAction[*Row] {
	return tables.Action[*Row](name).Label(label).Icon("heroicon-" + icon).ModalHeading(label).
		Authorize(func(ctx context.Context, _ *Row) bool { return s.edits(filament.FromContext(ctx)) })
}

func (s *Screens) actions() []*tables.TableAction[*Row] {
	open := func(r *Row) bool { return r.open }
	out := []*tables.TableAction[*Row]{
		s.act("note", "Write down", "pencil-square").Color("primary").
			ModalDescription("What you talked about, and when to get back to them.").
			Form(func(f *forms.Form) *forms.Form {
				return f.Schema(
					forms.Select("what").Label("What").Required().Default("Call").OptionList(forms.Option{Value: "Call", Label: "Call"},
						forms.Option{Value: "Visit", Label: "Visit"}, forms.Option{Value: "Message", Label: "Message"}, forms.Option{Value: "Note", Label: "Just a note"}),
					forms.Textarea("text").Label("Notes").Rows(4),
					forms.DatePicker("next_at").Label("Follow up on"))
			}).
			Handle(func(ctx context.Context, r *Row, data map[string]any) error {
				fc := filament.FromContext(ctx)
				if _, err := s.lead(fc, r.ID); err != nil {
					return err
				}
				_, err := s.cfg.Leads.Note(ctx, s.owner(fc), r.ID, s.userName(fc), text(data["what"]), text(data["text"]), day(data["next_at"]))
				return explain(err, "text", "next_at")
			}).SuccessMessage("Written down"),
		tables.Action[*Row]("whatsapp").Label("WhatsApp").Icon("heroicon-chat-bubble-left-right").Color("success").
			Visible(func(r *Row) bool { return r.whatsapp != "" }).
			URL(func(r *Row) string { return r.whatsapp }),
		tables.ViewAction[*Row](),
		tables.EditAction[*Row]().Label("Change"),
		s.act("won", "They said yes", "check-circle").Visible(open).RequiresConfirmation().
			ModalDescription("This closes the lead. You can open it again later.").
			Handle(func(ctx context.Context, r *Row, _ map[string]any) error {
				return s.change(filament.FromContext(ctx), r.ID, func(l *leads.Lead) error { l.Stage = leads.StageWon; return nil })
			}).SuccessMessage("Well done!"),
		s.act("lost", "They said no", "x-circle").Color("danger").Visible(open).
			ModalDescription("This closes the lead. You can open it again later.").
			Form(func(f *forms.Form) *forms.Form {
				return f.Schema(forms.TextInput("reason").Label("Why").MaxLength(500).Placeholder("Too expensive"))
			}).
			Handle(func(ctx context.Context, r *Row, data map[string]any) error {
				return s.change(filament.FromContext(ctx), r.ID, func(l *leads.Lead) error {
					l.Stage, l.Reason = leads.StageLost, text(data["reason"])
					return nil
				}, "reason")
			}).SuccessMessage("Closed"),
		s.act("reopen", "Open again", "arrow-uturn-left").Visible(func(r *Row) bool { return !r.open }).
			Handle(func(ctx context.Context, r *Row, _ map[string]any) error {
				return s.change(filament.FromContext(ctx), r.ID, func(l *leads.Lead) error { l.Stage = leads.StageNew; return nil })
			}).SuccessMessage("Open again"),
	}
	if s.cfg.Offers != nil {
		out = append(out, s.act("offer", "Make an offer", "tag").Visible(open).
			ModalDescription("It is written down, and WhatsApp opens with it as your message.").
			Form(func(f *forms.Form) *forms.Form {
				return f.Schema(
					forms.Select("offer").Label("What you offer").Required().OptionsUsing(func(ctx context.Context) []forms.Option {
						var out []forms.Option
						for _, o := range s.offers(filament.FromContext(ctx)) {
							out = append(out, forms.Option{Value: o.ID, Label: o.Label})
						}
						return out
					}).Searchable(),
					help(forms.DatePicker("next_at").Label("Follow up on"), "When you ask what they think"))
			}).
			Handle(func(ctx context.Context, r *Row, data map[string]any) error {
				fc := filament.FromContext(ctx)
				if _, err := s.lead(fc, r.ID); err != nil {
					return err
				}
				list := s.offers(fc)
				i := slices.IndexFunc(list, func(o Offer) bool { return o.ID == text(data["offer"]) })
				if i < 0 {
					return &forms.ValidationError{Errors: map[string]string{"offer": "Choose what you offer."}}
				}
				if next := day(data["next_at"]); next != "" {
					if err := s.change(fc, r.ID, func(l *leads.Lead) error { l.NextAt = next; return nil }, "next_at"); err != nil {
						return err
					}
				}
				_, err := s.cfg.Leads.Offer(ctx, s.owner(fc), r.ID, s.userName(fc), list[i].Label, list[i].Amount, list[i].Currency)
				return explain(err, "offer")
			}).SuccessMessage("Written down. Send it with WhatsApp."))
	}
	if s.cfg.Receivers != nil {
		out = append(out, s.act("pass", "Pass on", "arrow-right-circle").Visible(func(r *Row) bool { return r.open && r.Passed == "" }).
			ModalDescription("They get who it is and how to reach them, not your notes. You see how far they get.").
			Form(func(f *forms.Form) *forms.Form {
				return f.Schema(forms.Select("to").Label("To").Required().OptionsUsing(options(s.cfg.Receivers)).Searchable())
			}).
			Handle(func(ctx context.Context, r *Row, data map[string]any) error {
				fc := filament.FromContext(ctx)
				if _, err := s.lead(fc, r.ID); err != nil {
					return err
				}
				to := text(data["to"])
				if name(names(fc, s.cfg.Receivers), to, "") == "" {
					return &forms.ValidationError{Errors: map[string]string{"to": "Choose who gets the lead."}}
				}
				l, err := s.cfg.Leads.Pass(ctx, s.owner(fc), r.ID, to, s.userName(fc))
				if err != nil {
					return explain(err, "to")
				}
				if s.cfg.OnPass != nil {
					s.cfg.OnPass(fc, to, l)
				}
				return nil
			}).SuccessMessage("Passed on"))
	}
	for _, a := range s.cfg.Actions {
		out = append(out, tables.Action[*Row](a.Name).Label(a.Label).Icon("heroicon-"+a.Icon).Visible(open).
			Authorize(func(ctx context.Context, r *Row) bool {
				fc := filament.FromContext(ctx)
				return s.edits(fc) && (a.For == nil || r == nil || a.For(fc, r.ID))
			}).
			RequiresConfirmation().ModalHeading(a.Label).ModalDescription(a.Help).
			Handle(func(ctx context.Context, r *Row, _ map[string]any) error {
				fc := filament.FromContext(ctx)
				l, err := s.lead(fc, r.ID)
				if err != nil {
					return err
				}
				if err := a.Do(fc, l); err != nil {
					return filament.ActionConflict(err.Error())
				}
				return nil
			}).SuccessMessage(cmp.Or(a.Done, "Done")))
	}
	return out
}

func (s *Screens) offers(ctx *filament.Context) []Offer {
	if ctx == nil || ctx.User() == nil {
		return nil
	}
	list, err := s.cfg.Offers(ctx)
	if err != nil {
		slog.ErrorContext(ctx.GoContext(), "leads: offers", "error", err)
	}
	return list
}

func (s *Screens) board(res *filament.BaseResource[*Row]) {
	var cols []filament.KanbanColumn
	for _, x := range s.cfg.Leads.Stages() {
		color := "info"
		switch x.Key {
		case leads.StageWon:
			color = "success"
		case leads.StageLost:
			color = "gray"
		case leads.StageNew:
			color = "warning"
		}
		cols = append(cols, filament.KanbanColumn{Value: x.Key, Label: x.Label, Color: color})
	}
	res.Kanban(filament.KanbanConfig[*Row]{Field: "stage", Columns: cols,
		Title:       func(r *Row) string { return r.Name },
		Description: func(r *Row) string { return r.boardText() }})
}

// Widget shows on the dashboard who to get back to now.
func (s *Screens) Widget() *widgets.TableWidget {
	due := func(ctx *filament.Context) []*leads.Lead {
		list, _ := s.List(ctx)
		return slices.DeleteFunc(list, func(l *leads.Lead) bool { return s.cfg.Leads.Due(l) == "" })
	}
	w := widgets.NewTableWidget(s.cfg.Plural+": who to get back to").
		Columns(widgets.TableWidgetColumn{Name: "name", Label: "Name"}, widgets.TableWidgetColumn{Name: "phone", Label: "Phone"},
			widgets.TableWidgetColumn{Name: "why", Label: "Why now"}, widgets.TableWidgetColumn{Name: "next", Label: "What for"}).
		Rows(func(ctx *filament.Context) []map[string]any {
			var out []map[string]any
			for _, l := range due(ctx) {
				if len(out) < 5 {
					out = append(out, map[string]any{"name": l.Name, "phone": l.Phone, "why": s.cfg.Leads.Due(l), "next": l.Next,
						widgets.RowURL: strings.TrimRight(ctx.Panel().GetPath(), "/") + "/resources/" + s.cfg.Slug + "/" + url.PathEscape(l.ID)})
				}
			}
			return out
		})
	w.Span(3).Key(s.cfg.Slug + "-due").VisibleWhen(func(ctx *filament.Context) bool { return len(due(ctx)) > 0 })
	return w
}

// Pipeline shows on the dashboard how many leads are at each stage, and opens
// them on the list. Lost ones are left out, and it is hidden without leads.
func (s *Screens) Pipeline() *widgets.BreakdownWidget {
	items := func(ctx *filament.Context) []widgets.BreakdownItem {
		list, _ := s.List(ctx)
		at := map[string]int{}
		for _, l := range list {
			at[l.Stage]++
		}
		var out []widgets.BreakdownItem
		for i, x := range s.cfg.Leads.Stages() {
			if n := at[x.Key]; n > 0 && x.Key != leads.StageLost {
				color := []string{"#f59e0b", "#0284c7", "#8b5cf6", "#ec4899"}[i%4]
				if x.Key == leads.StageWon {
					color = "#10b981"
				}
				out = append(out, widgets.BreakdownItem{Label: x.Label, Value: float64(n), Color: color,
					URL: strings.TrimRight(ctx.Panel().GetPath(), "/") + "/resources/" + s.cfg.Slug})
			}
		}
		return out
	}
	return widgets.NewBreakdownWidget(s.cfg.Plural + " by stage").Description("Who may still become a customer, and who did.").Items(items).
		Span(1).Key(s.cfg.Slug + "-pipeline").Visible(func(ctx *filament.Context) bool { return len(items(ctx)) > 0 })
}

// explain says a mistake on the field of the form it belongs to.
func explain(err error, fields ...string) error {
	var f *leads.FieldError
	switch {
	case errors.As(err, &f):
		msg := strings.ToUpper(f.Message[:1]) + f.Message[1:] + "."
		if slices.Contains(fields, f.Field) {
			return &forms.ValidationError{Errors: map[string]string{f.Field: msg}}
		}
		return filament.ActionConflict(msg)
	case errors.Is(err, leads.ErrConflict):
		return filament.ActionConflict("Someone else changed this at the same time. Please try again.")
	case errors.Is(err, leads.ErrNotFound):
		return filament.ErrRecordNotFound
	}
	return err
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

// day is a date as a form sends it, without a time.
func day(v any) string {
	t := text(v)
	return t[:min(len(t), 10)]
}

// help adds words under a field. HelperText alone returns only its base.
func help[F interface {
	forms.Component
	HelperText(string) *forms.BaseField
}](f F, words string) forms.Component {
	f.HelperText(words)
	return f
}
