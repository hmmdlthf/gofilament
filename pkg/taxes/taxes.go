// Package taxes is the screens for golaravel's pkg/taxes: the sales tax or
// VAT a small business owes, tax it kept back from people it paid, tax its
// customers kept back, and files for its accountant.
//
//	s, err := taxes.New(taxes.Config{Taxes: engine, Books: b, Owner: tenantOf, CanSee: isOwner, CanEdit: isOwner,
//		Key: []byte(secret), FilesURL: "/tax-files"})
//	s.Screens(panel)
//	mux.Handle("GET /tax-files", s) // the spreadsheets
package taxes

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/auth/signed"
	"github.com/hmmdlthf/golaravel/pkg/books"
	"github.com/hmmdlthf/golaravel/pkg/payment"
	"github.com/hmmdlthf/golaravel/pkg/taxes"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/gofilament/pkg/xlsx"
)

// Slugs of the screens.
const (
	SlugPapers     = "tax-papers"
	SlugAccountant = "accountant-files"
)

// Slugs are the screens in the order of a menu.
func Slugs() []string { return []string{SlugPapers, SlugAccountant} }

// Config configures the screens. Taxes, Books, Owner, Key and FilesURL are
// required.
type Config struct {
	Taxes *taxes.Taxes
	// Books are the ones Taxes reads, for the accounts to pay from.
	Books      *books.Books
	BooksScope func(ctx context.Context, owner string) context.Context // default books.ForTenant
	// Owner is whose taxes the signed-in user works with ("": nobody's).
	Owner func(ctx *filament.Context) string
	// CanSee decides who sees them, CanEdit who records payments. nil:
	// nobody.
	CanSee, CanEdit func(ctx *filament.Context) bool
	// Key signs the links to files, which work for LinkTTL (an hour when 0).
	// FilesURL is where the app serves the Screens as an http.Handler.
	Key      []byte
	FilesURL string
	LinkTTL  time.Duration
	// UserName is written on what a user pays (nil: the user's ID).
	UserName func(ctx *filament.Context) string
	// Group is the navigation group ("Accounting" when empty).
	Group string
	Sort  int
}

// Screens are the screens of one Taxes.
type Screens struct {
	cfg  Config
	sign *signed.Signer
}

const (
	purpose    = "tax-file"
	filePeriod = "period"
	fileSpan   = "accountant"
)

// New checks the configuration.
func New(cfg Config) (*Screens, error) {
	if cfg.Taxes == nil || cfg.Books == nil || cfg.Owner == nil || len(cfg.Key) == 0 || cfg.FilesURL == "" {
		return nil, errors.New("taxes: Taxes, Books, Owner, Key and FilesURL are required")
	}
	cfg.Group, cfg.LinkTTL = cmp.Or(cfg.Group, "Accounting"), cmp.Or(cfg.LinkTTL, time.Hour)
	if cfg.BooksScope == nil {
		cfg.BooksScope = books.ForTenant
	}
	return &Screens{cfg: cfg, sign: signed.New(cfg.Key)}, nil
}

// Screens adds the screens to a panel. Call it before p.Register.
func (s *Screens) Screens(p *filament.Panel) { p.Resources(s.papers(), s.files()) }

func (s *Screens) owner(ctx *filament.Context) string {
	if ctx == nil || ctx.User() == nil {
		return ""
	}
	return s.cfg.Owner(ctx)
}

func (s *Screens) sees(ctx *filament.Context) bool {
	return s.owner(ctx) != "" && s.cfg.CanSee != nil && s.cfg.CanSee(ctx)
}

func (s *Screens) edits(ctx *filament.Context) bool {
	return s.sees(ctx) && s.cfg.CanEdit != nil && s.cfg.CanEdit(ctx)
}

func (s *Screens) userName(ctx *filament.Context) string {
	if s.cfg.UserName != nil {
		return s.cfg.UserName(ctx)
	}
	return ctx.User().GetAuthIdentifier()
}

func (s *Screens) link(owner, kind, id string) string {
	return s.sign.URL(s.cfg.FilesURL, purpose, id, s.cfg.LinkTTL, url.Values{"o": {owner}, "k": {kind}})
}

// resource only shows rows made by rows.
func resource[T any](s *Screens, slug, one, many, icon string, sort int, rows func(*filament.Context) ([]T, error), id, words func(T) string) *filament.BaseResource[T] {
	res := filament.NewResource[T](slug)
	res.ModelName(one).PluralModelName(many).NavigationGroup(s.cfg.Group).NavigationIcon("heroicon-" + icon).NavigationSort(s.cfg.Sort + sort).Pagination(50)
	never := func(*filament.Context, T) bool { return false }
	res.CanViewAny(s.sees).CanView(func(ctx *filament.Context, _ T) bool { return s.sees(ctx) }).
		CanCreate(func(*filament.Context) bool { return false }).CanEdit(never).CanDelete(never).
		CanDeleteAny(func(*filament.Context) bool { return false })
	res.RecordID(id)
	res.OnList(func(ctx *filament.Context, search, _, _ string, page, perPage int, _ map[string]string) ([]T, int, error) {
		if !s.sees(ctx) {
			return nil, 0, nil
		}
		all, err := rows(ctx)
		if err != nil {
			return nil, 0, err
		}
		search = strings.ToLower(strings.TrimSpace(search))
		all = slices.DeleteFunc(all, func(r T) bool { return !strings.Contains(strings.ToLower(words(r)), search) })
		total := len(all)
		if perPage > 0 {
			from := min((max(page, 1)-1)*perPage, total)
			all = all[from:min(from+perPage, total)]
		}
		return all, total, nil
	})
	res.OnFind(func(ctx *filament.Context, want string) (none T, err error) {
		if !s.sees(ctx) {
			return none, filament.ErrForbidden
		}
		all, err := rows(ctx)
		if err != nil {
			return none, err
		}
		for _, r := range all {
			if id(r) == want {
				return r, nil
			}
		}
		return none, filament.ErrRecordNotFound
	})
	return res
}

func column[T any](name, label string, v func(T) string) *tables.TextColumnDef[T] {
	return tables.TextColumn[T](name).Label(label).Value(func(r T) any { return v(r) })
}

func money(n int64, currency string) string { return payment.FormatMoney(n, currency) }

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

// explain says a mistake on the field of the form it belongs to.
func explain(err error, fields ...string) error {
	var f *taxes.FieldError
	switch {
	case errors.As(err, &f):
		msg := strings.ToUpper(f.Message[:1]) + f.Message[1:] + "."
		if slices.Contains(fields, f.Field) {
			return &forms.ValidationError{Errors: map[string]string{f.Field: msg}}
		}
		return filament.ActionConflict(msg)
	case errors.Is(err, taxes.ErrNotFound):
		return filament.ErrRecordNotFound
	}
	return err
}

// ---- what to pay ----------------------------------------------------------------

// PeriodRow is one tax for a month, a quarter or a year.
type PeriodRow struct {
	ID      string `json:"id"`
	Tax     string `json:"tax"`
	For     string `json:"for"`
	Charged string `json:"charged"`
	Claimed string `json:"claimed"`
	Before  string `json:"before"`
	ToPay   string `json:"to_pay"`
	Paid    string `json:"paid"`
	By      string `json:"by"`
	State   string `json:"state"`
	Help    string `json:"help"`

	p    *taxes.Period
	file string
}

const (
	stateRuns  = "Still running"
	stateOpen  = "To pay"
	stateLate  = "Late"
	statePaid  = "Paid"
	stateOver  = "Paid too much"
	stateClaim = "Left to claim"
	stateNone  = "Nothing to pay"
	stateYours = "Yours to claim"
)

func (s *Screens) row(owner string, r taxes.Rules, p *taxes.Period) *PeriodRow {
	cur := p.Currency
	out := &PeriodRow{ID: p.ID, For: p.Name(), Charged: money(p.Charged, cur), By: p.By, p: p, file: s.link(owner, filePeriod, p.ID)}
	today := s.cfg.Books.Today().Format(time.DateOnly)
	switch p.Kind {
	case taxes.Held:
		out.Tax, out.State = "Tax customers kept back", stateYours
		out.Help = "Your customers paid this to the tax office for you. Ask each for the certificate, and take it off your income tax."
		return out
	case taxes.Kept:
		out.Tax = "Tax you kept back"
		out.Help = "You kept this back from people you paid. Pay it to the tax office, and give each of them a certificate."
	default:
		out.Tax, out.Claimed = r.VATName, money(p.Claimed, cur)
		if p.Before != 0 {
			out.Before = money(p.Before, cur)
		}
		out.Help = "What you charged your customers, less what you paid on your own costs. Only for a business that is registered for it. Your accountant knows what else goes into the return."
	}
	out.ToPay = money(max(p.Amount, 0), cur)
	if p.Paid != 0 {
		out.Paid = money(p.Paid, cur)
	}
	switch left := p.Left(); {
	case left < 0:
		out.State = stateOver
	case p.To >= today && left > 0:
		out.State = stateRuns
	case left > 0 && p.By != "" && p.By < today:
		out.State = stateLate
	case left > 0:
		out.State = stateOpen
	case p.Paid > 0:
		out.State = statePaid
	case p.Amount < 0:
		out.State = stateClaim
	default:
		out.State = stateNone
	}
	return out
}

func (s *Screens) papers() *filament.BaseResource[*PeriodRow] {
	rows := func(ctx *filament.Context) ([]*PeriodRow, error) {
		owner := s.owner(ctx)
		list, err := s.cfg.Taxes.Periods(ctx.GoContext(), owner)
		rules, out := s.cfg.Taxes.Rules(ctx.GoContext(), owner), make([]*PeriodRow, len(list))
		for i, p := range list {
			out[i] = s.row(owner, rules, p)
		}
		return out, err
	}
	res := resource(s, SlugPapers, "Tax", "Tax to pay", "building-library", 20, rows, func(r *PeriodRow) string { return r.ID }, func(r *PeriodRow) string { return r.Tax + " " + r.For })
	res.Table(func(t *tables.Table[*PeriodRow]) *tables.Table[*PeriodRow] {
		return t.Columns(
			column("tax", "Tax", func(r *PeriodRow) string { return r.Tax }).Weight("bold").Searchable(),
			column("for", "For", func(r *PeriodRow) string { return r.For }),
			column("charged", "Charged or kept back", func(r *PeriodRow) string { return r.Charged }).Toggleable(),
			column("claimed", "Claim back", func(r *PeriodRow) string { return r.Claimed }).Toggleable(),
			column("to_pay", "To pay", func(r *PeriodRow) string { return r.ToPay }).Weight("bold"),
			column("by", "Pay by", func(r *PeriodRow) string { return r.By }),
			tables.BadgeColumn[*PeriodRow]("state").Label("Status").Colors(map[string]string{stateRuns: "gray", stateOpen: "warning", stateLate: "danger",
				statePaid: "success", stateOver: "info", stateClaim: "info", stateNone: "gray", stateYours: "info"}).
				Value(func(r *PeriodRow) any { return r.State }),
		).Actions(
			tables.Action[*PeriodRow]("file").Label("Get the list").Icon("heroicon-arrow-down-tray").ReadOnly().URL(func(r *PeriodRow) string { return r.file }),
			action(s, "pay", "Record payment", "banknotes").Color("success").Visible(func(r *PeriodRow) bool { return r.p.Kind != taxes.Held && r.p.Left() > 0 }).
				ModalDescription("Pay it as you always do, then record it here. It goes into your accounting. No money is sent from here.").
				Form(func(f *forms.Form) *forms.Form {
					return f.Schema(
						forms.TextInput("amount").Label("Amount").Numeric().HelperText("Empty: all that is still to pay"),
						forms.DatePicker("date").Label("Paid on").Required().DefaultUsing(func(context.Context) any { return s.cfg.Books.Today().Format(time.DateOnly) }),
						forms.Select("money").Label("Paid from").Required().OptionsUsing(s.moneyAccounts).DefaultUsing(func(ctx context.Context) any {
							if list := s.moneyAccounts(ctx); len(list) > 0 {
								return list[0].Value
							}
							return ""
						}),
						forms.TextInput("reference").Label("Reference").MaxLength(100).Placeholder("Bank reference or receipt number"),
					)
				}).
				Handle(func(ctx context.Context, r *PeriodRow, data map[string]any) error {
					fc := filament.FromContext(ctx)
					if !s.edits(fc) {
						return filament.ErrForbidden
					}
					p := taxes.Payment{Money: text(data["money"]), Reference: text(data["reference"]), By: s.userName(fc)}
					p.Date = text(data["date"])
					p.Date = p.Date[:min(len(p.Date), 10)]
					if t := strings.ReplaceAll(text(data["amount"]), ",", ""); t != "" {
						n, err := strconv.ParseFloat(t, 64)
						if err != nil || !(n > 0 && n < 1e12) {
							return &forms.ValidationError{Errors: map[string]string{"amount": "Type how much was paid."}}
						}
						p.Amount = int64(math.Round(n * math.Pow10(payment.Exponent(r.p.Currency))))
					}
					if err := s.cfg.Taxes.Pay(ctx, s.owner(fc), r.ID, p); err != nil {
						return explain(err, "amount", "date", "money", "reference")
					}
					return filament.ActionNotice(r.Tax + " for " + r.For + " recorded")
				}),
			tables.ViewAction[*PeriodRow](),
			action(s, "undo", "Undo payment", "arrow-uturn-left").Color("danger").Visible(func(r *PeriodRow) bool { return r.p.Paid > 0 }).RequiresConfirmation().
				ModalDescription("Takes back the last payment. Your accounting gets the opposite entry.").
				Handle(func(ctx context.Context, r *PeriodRow, _ map[string]any) error {
					fc := filament.FromContext(ctx)
					if !s.edits(fc) {
						return filament.ErrForbidden
					}
					return explain(s.cfg.Taxes.Undo(ctx, s.owner(fc), r.ID, s.userName(fc)))
				}).SuccessMessage("Payment undone"),
		)
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		return il.Schema(infolists.Section("Tax").Columns(3).Schema(
			infolists.TextEntry("tax").Label("Tax"), infolists.TextEntry("for").Label("For"), infolists.TextEntry("state").Label("Status"),
			infolists.TextEntry("charged").Label("Charged or kept back"), infolists.TextEntry("claimed").Label("Claim back, on your costs"),
			infolists.TextEntry("before").Label("Left to claim from before"), infolists.TextEntry("to_pay").Label("To pay"),
			infolists.TextEntry("paid").Label("Paid"), infolists.TextEntry("by").Label("Pay by")),
			infolists.Section("What this is").Schema(infolists.TextEntry("help").Label("")))
	})
	return res
}

func action(s *Screens, name, label, icon string) *tables.TableAction[*PeriodRow] {
	return tables.Action[*PeriodRow](name).Label(label).Icon("heroicon-" + icon).ModalHeading(label).
		Authorize(func(ctx context.Context, _ *PeriodRow) bool { return s.edits(filament.FromContext(ctx)) })
}

func (s *Screens) moneyAccounts(ctx context.Context) []forms.Option {
	fc := filament.FromContext(ctx)
	if !s.sees(fc) {
		return nil
	}
	list, err := s.cfg.Books.Accounts(s.cfg.BooksScope(fc.GoContext(), s.owner(fc)))
	if err != nil {
		slog.ErrorContext(ctx, "taxes: accounts", "error", err)
		return nil
	}
	var out []forms.Option
	for _, a := range list {
		if a.Money && !a.Hidden {
			out = append(out, forms.Option{Value: a.Code, Label: a.Name})
		}
	}
	return out
}

// ---- for the accountant ------------------------------------------------------------

// FileRow is a file with everything about some days.
type FileRow struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	From string `json:"from"`
	To   string `json:"to"`

	file string
}

func (s *Screens) files() *filament.BaseResource[*FileRow] {
	rows := func(ctx *filament.Context) ([]*FileRow, error) {
		list, err := s.cfg.Taxes.Spans(ctx.GoContext(), s.owner(ctx))
		out := make([]*FileRow, len(list))
		for i, x := range list {
			out[i] = &FileRow{ID: x.ID, Name: x.Name, From: x.From.Format(time.DateOnly), To: x.To.Format(time.DateOnly), file: s.link(s.owner(ctx), fileSpan, x.ID)}
		}
		return out, err
	}
	res := resource(s, SlugAccountant, "File", "For your accountant", "document-arrow-down", 21, rows, func(r *FileRow) string { return r.ID }, func(r *FileRow) string { return r.Name })
	res.Table(func(t *tables.Table[*FileRow]) *tables.Table[*FileRow] {
		return t.Columns(
			column("name", "File", func(r *FileRow) string { return r.Name }).Weight("bold").Searchable(),
			column("from", "From", func(r *FileRow) string { return r.From }),
			column("to", "To", func(r *FileRow) string { return r.To }),
		).Actions(tables.Action[*FileRow]("file").Label("Get the file").Icon("heroicon-arrow-down-tray").ReadOnly().URL(func(r *FileRow) string { return r.file }))
	})
	return res
}

// ServeHTTP serves the spreadsheets. Their links are signed and name the
// owner, so they need no signed-in user.
func (s *Screens) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "private, no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Robots-Tag", "noindex")
	h.Set("X-Content-Type-Options", "nosniff")
	claims, err := s.sign.Verify(r.URL.RawQuery, purpose)
	if err != nil {
		msg := "This link is not valid."
		if errors.Is(err, signed.ErrExpired) {
			msg = "This link has expired. Go back and open it again."
		}
		http.Error(w, msg, http.StatusForbidden)
		return
	}
	owner, id := claims.Params.Get("o"), claims.Subject
	var list []taxes.Sheet
	name := id
	if claims.Params.Get("k") == fileSpan {
		span, ok := taxes.SpanOf(id)
		if !ok {
			http.Error(w, "This link is not valid.", http.StatusForbidden)
			return
		}
		name = "accounts " + span.Name
		list, err = s.cfg.Taxes.ForAccountant(r.Context(), owner, span.From, span.To)
	} else {
		list, err = s.cfg.Taxes.Sheets(r.Context(), owner, id)
	}
	if errors.Is(err, taxes.ErrNotFound) {
		http.Error(w, "There is nothing on this list any more.", http.StatusNotFound)
		return
	}
	if err == nil {
		sheets := make([]xlsx.Sheet, len(list))
		for i, x := range list {
			sheets[i] = xlsx.Sheet(x)
		}
		err = xlsx.Serve(w, name, sheets...)
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "taxes: file", "file", id, "error", err)
		http.Error(w, "This didn't work. Please try again.", http.StatusInternalServerError)
	}
}
