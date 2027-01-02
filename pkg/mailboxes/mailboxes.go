// Package mailboxes is the screen where an account sets up the email account
// its emails are sent from (golaravel's pkg/mailboxes).
package mailboxes

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/mail"
	"github.com/hmmdlthf/golaravel/pkg/mailboxes"
	"github.com/hmmdlthf/golaravel/pkg/records"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/gofilament/pkg/widgets"
)

// Slug of the screen.
const Slug = "email-account"

// recordID is the one record of the screen.
const recordID = "email"

// What a Row's Status can be.
const (
	StatusNone   = "Not set up"
	StatusWorks  = "Works"
	StatusOff    = "Off"
	StatusBroken = "Doesn't work"
)

var statusColors = map[string]string{StatusWorks: "success", StatusBroken: "danger", StatusOff: "warning", StatusNone: "gray"}

// Config configures the screen. Boxes and Owner are required.
type Config struct {
	Boxes *mailboxes.Boxes
	// Owner is the account the signed-in user belongs to ("": none).
	Owner func(ctx *filament.Context) string
	// CanManage decides who sees the screen and changes it. nil: everyone
	// with an account.
	CanManage func(ctx *filament.Context) bool
	// AppName is whose address sends the emails of accounts without one.
	AppName string
	// UserEmail is where a test email goes unless the user types another
	// address. Optional.
	UserEmail func(ctx *filament.Context) string
	// Group is the menu group ("Settings" when empty).
	Group string
}

// Row is the email account on the screen.
type Row struct {
	ID          string     `json:"id"`
	Provider    string     `json:"provider"`
	Host        string     `json:"host"`
	Port        string     `json:"port"`
	Username    string     `json:"username"`
	FromName    string     `json:"from_name"`
	FromAddress string     `json:"from_address"`
	ReplyTo     string     `json:"reply_to"`
	Sender      string     `json:"sender"`
	Status      string     `json:"status"`
	Note        string     `json:"note"`
	FailedAt    *time.Time `json:"failed_at"`
}

// Screens is the settings screen and its dashboard notice.
type Screens struct {
	cfg Config
	res *filament.BaseResource[*Row]
}

// New builds the screens. The screen has no tools for AI apps: a password
// must not pass through a chat.
func New(cfg Config) (*Screens, error) {
	if cfg.Boxes == nil || cfg.Owner == nil {
		return nil, errors.New("mailboxes: Config.Boxes and Config.Owner are required")
	}
	s := &Screens{cfg: cfg}
	s.res = s.build()
	return s, nil
}

// Resource is the settings screen.
func (s *Screens) Resource() *filament.BaseResource[*Row] { return s.res }

func (s *Screens) owner(ctx *filament.Context) string {
	if ctx == nil {
		return ""
	}
	return s.cfg.Owner(ctx)
}

func (s *Screens) manages(ctx *filament.Context) bool {
	return s.owner(ctx) != "" && (s.cfg.CanManage == nil || s.cfg.CanManage(ctx))
}

func (s *Screens) row(ctx *filament.Context) (*Row, error) {
	x, err := s.cfg.Boxes.Get(ctx.GoContext(), s.owner(ctx))
	if errors.Is(err, mailboxes.ErrNone) {
		return &Row{ID: recordID, Provider: mailboxes.OtherProvider, Port: "465", Status: StatusNone, Sender: s.cfg.AppName,
			Note: "Your emails go out from our address, in your name. Set up your own email account so that they come from you."}, nil
	}
	if err != nil {
		return nil, err
	}
	r := &Row{ID: recordID, Provider: x.Provider, Host: x.Host, Port: strconv.Itoa(x.Port), Username: x.Username,
		FromName: x.FromName, FromAddress: x.FromAddress, ReplyTo: x.ReplyTo, Sender: x.FromAddress,
		Status: StatusWorks, Note: "Your emails go out from this account."}
	switch {
	case x.Off:
		r.Status, r.Note = StatusOff, "Your emails go out from our address until you turn your account on."
	case x.Problem != "":
		r.Status, r.Note, r.FailedAt = StatusBroken, x.Problem, &x.FailedAt
	}
	return r, nil
}

func (s *Screens) build() *filament.BaseResource[*Row] {
	res := filament.NewResource[*Row](Slug)
	res.ModelName("Email account").PluralModelName("Email account").
		NavigationGroup(cmp.Or(s.cfg.Group, "Settings")).NavigationIcon("envelope").
		NavigationBadge(func(ctx *filament.Context) string {
			if s.broken(ctx) != nil {
				return "!"
			}
			return ""
		}).
		RecordID(func(r *Row) string { return r.ID }).
		CanViewAny(s.manages).
		CanView(func(ctx *filament.Context, _ *Row) bool { return s.manages(ctx) }).
		CanCreate(func(*filament.Context) bool { return false }).
		CanEdit(func(ctx *filament.Context, _ *Row) bool { return s.manages(ctx) }).
		CanDelete(func(*filament.Context, *Row) bool { return false }).
		CanDeleteAny(func(*filament.Context) bool { return false })
	res.Form(s.form)
	// the list cuts long texts, and what is wrong can be long
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		status := infolists.BadgeEntry("status").Colors(statusColors)
		status.Label("Status")
		return il.Schema(infolists.Section("Email account").Columns(2).Schema(
			infolists.TextEntry("sender").Label("Emails come from").Weight("bold"), status,
			infolists.TextEntry("note").Label("Good to know"), infolists.TextEntry("failed_at").Label("Since").DateTime()))
	})
	res.Table(func(t *tables.Table[*Row]) *tables.Table[*Row] {
		return t.Columns(
			tables.TextColumn[*Row]("sender").Label("Emails come from").Weight("bold"),
			tables.BadgeColumn[*Row]("status").Label("Status").Colors(statusColors),
			tables.TextColumn[*Row]("note").Label("Good to know"),
			tables.TextColumn[*Row]("failed_at").Label("Since").DateTime(),
		).Actions(s.actions()...)
	})
	res.OnList(func(ctx *filament.Context, _, _, _ string, _, _ int, _ map[string]string) ([]*Row, int, error) {
		if !s.manages(ctx) {
			return nil, 0, nil
		}
		r, err := s.row(ctx)
		if err != nil {
			return nil, 0, err
		}
		return []*Row{r}, 1, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*Row, error) {
		if !s.manages(ctx) {
			return nil, filament.ErrForbidden
		}
		if id != recordID {
			return nil, filament.ErrRecordNotFound
		}
		return s.row(ctx)
	})
	res.OnUpdate(s.save)
	return res
}

func (s *Screens) form(f *forms.Form) *forms.Form {
	var providers []forms.Option
	for _, p := range mailboxes.Providers {
		providers = append(providers, forms.Option{Value: p.Key, Label: p.Label, Description: p.Help})
	}
	components := []forms.Component{
		forms.Select("provider").Label("Where is your email account?").OptionList(providers...).Default(mailboxes.OtherProvider).Required(),
		forms.Section("Outgoing mail server").Description("Your email or hosting company gives you these, often under \"SMTP\". The port is mostly 465 or 587, and the connection is always encrypted.").Schema(
			forms.Grid(2).Schema(
				forms.TextInput("host").Label("Server").Placeholder("mail.example.com").MaxLength(253),
				forms.Select("port").Label("Port").OptionList(ports()...).Default("465"),
			),
		).VisibleWhen("provider", mailboxes.OtherProvider),
	}
	for _, p := range mailboxes.Providers {
		if p.Key != mailboxes.OtherProvider {
			components = append(components, forms.Section("What you need").Description(p.Help).VisibleWhen("provider", p.Key))
		}
	}
	return f.Schema(append(components,
		forms.Section("Sign in").Schema(forms.Grid(2).Schema(
			forms.TextInput("username").Label("Username").Required().MaxLength(254).Placeholder("hello@example.com").
				HelperText("Most often the whole email address"),
			forms.TextInput("password").Label("Password").Password().MaxLength(500).
				HelperText("Kept encrypted and never shown again. Leave it empty to keep the saved one."),
		)),
		forms.Section("What people see").Schema(forms.Grid(2).Schema(
			forms.TextInput("from_name").Label("Sender's name").MaxLength(100).HelperText("Empty: your business name"),
			forms.TextInput("from_address").Label("Sender's address").Email().
				HelperText("Empty: the username. Another address works only if your email company lets the account use it."),
			forms.TextInput("reply_to").Label("Replies go to").Email().HelperText("Empty: the sender's address"),
		)),
	)...)
}

func ports() []forms.Option {
	out := make([]forms.Option, len(mailboxes.Ports))
	for i, p := range mailboxes.Ports {
		v := strconv.Itoa(p)
		out[i] = forms.Option{Value: v, Label: v}
	}
	return out
}

func (s *Screens) save(ctx *filament.Context, id string, data map[string]any) error {
	if !s.manages(ctx) {
		return filament.ErrForbidden
	}
	if id != recordID {
		return filament.ErrRecordNotFound
	}
	// what the request leaves out stays
	old, err := s.row(ctx)
	if err != nil {
		return err
	}
	value := func(key, was string) string {
		v, ok := data[key]
		if !ok {
			return was
		}
		if v == nil {
			return ""
		}
		return strings.TrimSpace(fmt.Sprint(v))
	}
	x := mailboxes.Box{Provider: value("provider", old.Provider), Host: value("host", old.Host), Username: value("username", old.Username),
		FromName: value("from_name", old.FromName), FromAddress: value("from_address", old.FromAddress), ReplyTo: value("reply_to", old.ReplyTo),
		Off: old.Status == StatusOff}
	x.Port, _ = strconv.Atoi(value("port", old.Port))
	if p, ok := data["password"].(string); ok {
		x.Password = p
	}
	// the sender followed the username, so it still does
	if old.FromAddress == old.Username && x.FromAddress == old.FromAddress {
		x.FromAddress = ""
	}
	return explain(s.cfg.Boxes.Save(ctx.GoContext(), s.owner(ctx), x))
}

// formFields are the fields of the form that a problem can be shown at.
var formFields = []string{"provider", "host", "port", "username", "password", "from_address", "reply_to"}

// explain shows what is wrong next to its field.
func explain(err error) error {
	var p *mailboxes.Problem
	if errors.As(err, &p) {
		field := p.Field
		if !slices.Contains(formFields, field) {
			field = "username"
		}
		return &forms.ValidationError{Errors: map[string]string{field: p.Text}}
	}
	if errors.Is(err, records.ErrConflict) {
		return &forms.ValidationError{Errors: map[string]string{"username": "Someone else changed this just now. Open it again."}}
	}
	return err
}

func (s *Screens) actions() []*tables.TableAction[*Row] {
	isSet := func(r *Row) bool { return r.Status != StatusNone }
	turn := func(name, label, icon string, on bool, done string) *tables.TableAction[*Row] {
		return tables.Action[*Row](name).Label(label).Icon(icon).RequiresConfirmation().SuccessMessage(done).
			Visible(func(r *Row) bool { return isSet(r) && (r.Status == StatusOff) == on }).
			Handle(s.do(func(ctx context.Context, owner string, _ map[string]any) error {
				return s.cfg.Boxes.Turn(ctx, owner, on)
			}))
	}
	return []*tables.TableAction[*Row]{
		tables.ViewAction[*Row](),
		tables.EditAction[*Row]().Label("Set up or change"),
		tables.Action[*Row]("test").Label("Send a test email").Icon("paper-airplane").Visible(isSet).
			ModalDescription("The email goes out from your own account, so you see whether it arrives and who it is from.").
			Form(func(f *forms.Form) *forms.Form {
				return f.Schema(forms.TextInput("to").Label("Send it to").Email().Required().DefaultUsing(func(ctx context.Context) any {
					if fc := filament.FromContext(ctx); fc != nil && s.cfg.UserEmail != nil {
						return s.cfg.UserEmail(fc)
					}
					return nil
				}))
			}).
			SuccessMessage("Sent. Look in the inbox, and in spam too.").
			Handle(s.do(func(ctx context.Context, owner string, data map[string]any) error {
				to, _ := data["to"].(string)
				msg := mail.NewMessage().To(to).Subject("Your email account works").
					Text("This is a test email. Your emails now go out from this account.").For(owner)
				err := s.cfg.Boxes.Test(ctx, owner, msg)
				var p *mailboxes.Problem
				if errors.As(err, &p) {
					return &forms.ValidationError{Errors: map[string]string{"to": p.Text}}
				}
				return err
			})),
		turn("on", "Turn on", "check-circle", true, "Your emails go out from your own account again."),
		turn("off", "Turn off", "x-circle", false, "Your emails go out from our address now."),
		tables.Action[*Row]("remove").Label("Remove").Icon("trash").Color("danger").Visible(isSet).RequiresConfirmation().
			ModalDescription("The settings and the password are deleted. Your emails then go out from our address.").
			SuccessMessage("Removed.").
			Handle(s.do(func(ctx context.Context, owner string, _ map[string]any) error { return s.cfg.Boxes.Delete(ctx, owner) })),
	}
}

func (s *Screens) do(fn func(ctx context.Context, owner string, data map[string]any) error) tables.ActionHandler[*Row] {
	return func(ctx context.Context, _ *Row, data map[string]any) error {
		fc := filament.FromContext(ctx)
		if !s.manages(fc) {
			return filament.ErrForbidden
		}
		return fn(ctx, s.owner(fc), data)
	}
}

// broken is the account when it stopped working, for who can repair it.
func (s *Screens) broken(ctx *filament.Context) *Row {
	if !s.manages(ctx) {
		return nil
	}
	r, err := s.row(ctx)
	if err != nil || r.Status != StatusBroken {
		return nil
	}
	return r
}

// Notice is a dashboard widget that is only there while the account doesn't
// work. Emails still go out then, from the app's address, so nobody would
// notice otherwise.
func (s *Screens) Notice() *widgets.TableWidget {
	w := widgets.NewTableWidget("Your email account doesn't work").
		Columns(widgets.TableWidgetColumn{Name: "sender", Label: "Email account"}, widgets.TableWidgetColumn{Name: "note", Label: "What is wrong"},
			widgets.TableWidgetColumn{Name: "then", Label: "Until it works"}).
		Rows(func(ctx *filament.Context) []map[string]any {
			r := s.broken(ctx)
			if r == nil {
				return nil
			}
			return []map[string]any{{"sender": r.Sender, "note": r.Note, "then": "Your emails go out from our address. Repair it in Settings, Email account."}}
		})
	w.Span(3).Key("email-account-notice").VisibleWhen(func(ctx *filament.Context) bool { return s.broken(ctx) != nil })
	return w
}
