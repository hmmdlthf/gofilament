package leads

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/leads"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
)

// MessagesSlug is the slug of the screen of Config.Messages.
const MessagesSlug = "lead-messages"

// MessagesConfig adds a screen to write one message to many leads. Leads with
// an email address get it by email: call leads.Leads.Deliver every few
// minutes. For the others the user opens WhatsApp, one after the other.
type MessagesConfig struct {
	// Ready are messages to start from.
	Ready func(ctx *filament.Context) ([]Text, error)
	// Wait is how long before the first email goes out, so that a mistake
	// can be taken back (default 10 minutes).
	Wait time.Duration
	// HandURL is an address that marks a message to one lead as sent (see
	// leads.Leads.Handed) and goes on to WhatsAppURL. nil: the user says so
	// with a button.
	HandURL func(ctx context.Context, owner, message, lead string) string
	// Help is shown above the message, such as how many go out in a day.
	Help string
	// CanSee decides who has the screen, besides changing leads. nil: everyone
	// who changes leads.
	CanSee func(ctx *filament.Context) bool

	// Slug, Icon and Sort are how the panel shows it.
	Slug, Icon string
	Sort       int
}

// Text is a message that is written already.
type Text struct{ Title, Text string }

// MessageRow is one message to one lead.
type MessageRow struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Subject string `json:"subject"`
	Text    string `json:"text"`
	How     string `json:"how"`
	State   string `json:"state"`
	When    string `json:"when"`
	By      string `json:"by"`
	state   string
	link    string
	waits   bool
}

// WhatsAppURL opens WhatsApp with a message to a lead. "" when it has no phone
// number that WhatsApp understands.
func WhatsAppURL(m *leads.Mailing, l *leads.Lead, country string) string {
	n := WhatsApp(l.Phone, country)
	if n == "" {
		return ""
	}
	return "https://wa.me/" + n + "?text=" + strings.ReplaceAll(url.QueryEscape(m.TextFor(l)), "+", "%20")
}

func (s *Screens) seesMessages(ctx *filament.Context) bool {
	return s.edits(ctx) && (s.cfg.Messages.CanSee == nil || s.cfg.Messages.CanSee(ctx))
}

// messageRows are what the user's leads get, newest message first, and in it
// what somebody still has to do.
func (s *Screens) messageRows(ctx *filament.Context) ([]*MessageRow, error) {
	if !s.seesMessages(ctx) {
		return nil, nil
	}
	list, err := s.cfg.Leads.Mailings(ctx.GoContext(), s.owner(ctx))
	if err != nil {
		return nil, err
	}
	all, err := s.cfg.Leads.List(ctx.GoContext(), s.owner(ctx))
	if err != nil {
		return nil, err
	}
	byID := map[string]*leads.Lead{}
	for _, l := range all {
		byID[l.ID] = l
	}
	var out []*MessageRow
	for _, m := range list {
		if m.Kind != s.cfg.Kind {
			continue
		}
		var rows []*MessageRow
		for _, a := range m.To {
			l := byID[a.LeadID]
			if l == nil && !s.seesAll(ctx) || l != nil && !s.mine(ctx, l) {
				continue
			}
			rows = append(rows, s.messageRow(ctx, m, a, l))
		}
		slices.SortStableFunc(rows, func(a, b *MessageRow) int { return order[a.state] - order[b.state] })
		out = append(out, rows...)
	}
	return out, nil
}

var order = map[string]int{leads.ToHand: 0, leads.Failed: 1, leads.ToMail: 2, leads.Sent: 3, leads.NotWanted: 4}

func (s *Screens) messageRow(ctx *filament.Context, m *leads.Mailing, a *leads.Addressee, l *leads.Lead) *MessageRow {
	r := &MessageRow{ID: m.ID + "." + a.LeadID, Name: "A deleted lead", Subject: m.Subject, Text: m.Text, By: m.By, When: m.CreatedAt.Format("2006-01-02"), state: a.State}
	if l != nil {
		r.Name, r.Text = l.Name, m.TextFor(l)
		r.How = "WhatsApp"
		if l.Email != "" {
			r.How = "Email"
		}
	}
	if !a.At.IsZero() {
		r.When = a.At.Format("2006-01-02")
	}
	switch a.State {
	case leads.ToHand:
		r.State, r.waits = "To send", true
		if l == nil {
			break
		}
		if !l.Reachable() {
			r.State = "No longer wanted"
			break
		}
		if r.link = WhatsAppURL(m, l, s.cfg.CountryCode); r.link != "" && s.cfg.Messages.HandURL != nil {
			r.link = s.cfg.Messages.HandURL(ctx.GoContext(), s.owner(ctx), m.ID, l.ID)
		}
	case leads.ToMail:
		r.State, r.waits = "Goes out soon", true
	case leads.Failed:
		r.State = "Not delivered"
	case leads.NotWanted:
		r.State = "Not sent"
	default:
		r.State = "Sent"
	}
	return r
}

func (s *Screens) messages() *filament.BaseResource[*MessageRow] {
	cfg := s.cfg.Messages
	res := filament.NewResource[*MessageRow](cfg.Slug)
	never := func(*filament.Context, *MessageRow) bool { return false }
	res.ModelName("Message").PluralModelName("Messages to "+strings.ToLower(s.cfg.Plural)).NavigationGroup(s.cfg.Group).NavigationIcon(cfg.Icon).
		NavigationSort(cfg.Sort).Pagination(50).
		RecordID(func(r *MessageRow) string { return r.ID }).
		CanViewAny(s.seesMessages).CanView(func(ctx *filament.Context, _ *MessageRow) bool { return s.seesMessages(ctx) }).
		CanCreate(s.seesMessages).CanEdit(never).CanDelete(never).CanDeleteAny(func(*filament.Context) bool { return false }).
		Tabs(&filament.ResourceTab{Key: "all", Label: "All"},
			&filament.ResourceTab{Key: "hand", Label: "To send with WhatsApp", Query: map[string]string{"show": leads.ToHand}},
			&filament.ResourceTab{Key: "mail", Label: "Emails that go out", Query: map[string]string{"show": leads.ToMail}},
			&filament.ResourceTab{Key: "sent", Label: "Sent", Query: map[string]string{"show": leads.Sent}})
	colors := map[string]string{"To send": "warning", "Goes out soon": "info", "Sent": "success", "Not delivered": "danger", "Not sent": "gray", "No longer wanted": "gray"}
	res.Table(func(t *tables.Table[*MessageRow]) *tables.Table[*MessageRow] {
		return t.Columns(
			tables.TextColumn[*MessageRow]("name").Label("To").Weight("bold").Searchable(),
			tables.TextColumn[*MessageRow]("subject").Label("Message"),
			tables.TextColumn[*MessageRow]("how").Label("By"),
			tables.BadgeColumn[*MessageRow]("state").Label("Where it is").Colors(colors),
			tables.TextColumn[*MessageRow]("when").Label("Day").Toggleable(),
			tables.TextColumn[*MessageRow]("by").Label("Written by").Toggleable().ToggledHiddenByDefault(),
		).Actions(s.messageActions()...)
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		state := infolists.BadgeEntry("state").Colors(colors)
		state.Label("Where it is")
		return il.Schema(infolists.Section("Message").Columns(2).Schema(
			infolists.TextEntry("name").Label("To").Weight("bold"), state,
			infolists.TextEntry("how").Label("By"), infolists.TextEntry("when").Label("Day"),
			infolists.TextEntry("subject").Label("Subject"), infolists.TextEntry("by").Label("Written by"),
			infolists.TextEntry("text").Label("Message").Copyable()))
	})
	res.Form(s.messageForm)
	res.OnList(func(ctx *filament.Context, search, _, _ string, page, perPage int, filters map[string]string) ([]*MessageRow, int, error) {
		list, err := s.messageRows(ctx)
		if err != nil {
			return nil, 0, err
		}
		q := strings.ToLower(strings.TrimSpace(search))
		list = slices.DeleteFunc(list, func(r *MessageRow) bool {
			return filters["show"] != "" && r.state != filters["show"] || !strings.Contains(strings.ToLower(r.Name+" "+r.Subject), q)
		})
		total := len(list)
		if perPage > 0 {
			from := min((max(page, 1)-1)*perPage, total)
			list = list[from:min(from+perPage, total)]
		}
		return list, total, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*MessageRow, error) {
		if !s.seesMessages(ctx) {
			return nil, filament.ErrForbidden
		}
		list, err := s.messageRows(ctx)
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
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error {
		var stages []string
		switch v := data["stages"].(type) {
		case []string:
			stages = v
		case []any:
			for _, x := range v {
				stages = append(stages, text(x))
			}
		}
		m, err := s.Message(ctx, text(data["subject"]), text(data["text"]), stages, text(data["business"]))
		if err != nil {
			return err
		}
		filament.SetCreatedID(ctx, m.ID+"."+m.To[0].LeadID)
		return nil
	})
	return res
}

// receivers are the user's leads in these stages (nil: every open one) and of
// this kind of business ("": any) that a message can go to.
func (s *Screens) receivers(ctx *filament.Context, stages []string, business string) ([]*leads.Lead, error) {
	list, err := s.List(ctx)
	return slices.DeleteFunc(list, func(l *leads.Lead) bool {
		return !l.Reachable() || len(stages) > 0 && !slices.Contains(stages, l.Stage) || business != "" && !strings.EqualFold(l.Business, business)
	}), err
}

// Message writes one message to many leads as the signed-in user, for apps
// with another way in than the screen: to those in the stages given and of a
// kind of business ("": any).
func (s *Screens) Message(ctx *filament.Context, subject, body string, stages []string, business string) (*leads.Mailing, error) {
	if s.cfg.Messages == nil || !s.seesMessages(ctx) {
		return nil, filament.ErrForbidden
	}
	if len(stages) == 0 {
		return nil, &forms.ValidationError{Errors: map[string]string{"stages": "Choose who gets it."}}
	}
	list, err := s.receivers(ctx, stages, business)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, &forms.ValidationError{Errors: map[string]string{"stages": "Nobody there can get a message. They need an email address or a phone number."}}
	}
	m, err := s.cfg.Leads.Mail(ctx.GoContext(), s.owner(ctx), leads.Mailing{Subject: subject, Text: body, Kind: s.cfg.Kind,
		UserID: ctx.User().GetAuthIdentifier(), By: s.userName(ctx)}, list, s.cfg.Messages.Wait)
	var f *leads.FieldError
	if errors.As(err, &f) && f.Field == "to" {
		return nil, &forms.ValidationError{Errors: map[string]string{"stages": strings.ToUpper(f.Message[:1]) + f.Message[1:] + "."}}
	}
	return m, explain(err, "subject", "text")
}

func (s *Screens) messageForm(f *forms.Form) *forms.Form {
	cfg := s.cfg.Messages
	mine := func(ctx context.Context) (*filament.Context, []*leads.Lead) {
		fc := filament.FromContext(ctx)
		if fc == nil || fc.User() == nil {
			return nil, nil
		}
		list, _ := s.receivers(fc, nil, "")
		return fc, list
	}
	message := []forms.Component{}
	if cfg.Ready != nil {
		// the option is the text itself: picking one puts it in the field
		ready := forms.Select("ready").Label("Start from one of your messages").OptionsUsing(func(ctx context.Context) []forms.Option {
			fc, _ := mine(ctx)
			if fc == nil {
				return nil
			}
			list, _ := cfg.Ready(fc)
			out := make([]forms.Option, len(list))
			for i, t := range list {
				out[i] = forms.Option{Value: t.Text, Label: t.Title}
			}
			return out
		}).Live()
		ready.AfterStateUpdated(func(v any, f *forms.Form) {
			if t := text(v); t != "" {
				f.SetState("text", t)
			}
		})
		message = append(message, ready)
	}
	body := forms.Textarea("text").Label("Message").Required().Rows(9)
	body.HelperText("{customer} becomes the name of each one. A few sentences are enough.")
	message = append(message, forms.TextInput("subject").Label("Subject").Required().MaxLength(150).Placeholder("A till for your shop"), body)
	stages := forms.CheckboxList("stages").Label("Leads who are").OptionsUsing(func(ctx context.Context) []forms.Option {
		_, list := mine(ctx)
		var out []forms.Option
		for _, x := range s.cfg.Leads.Stages() {
			n := 0
			for _, l := range list {
				if l.Stage == x.Key {
					n++
				}
			}
			if n > 0 {
				out = append(out, forms.Option{Value: x.Key, Label: fmt.Sprintf("%s (%d)", x.Label, n)})
			}
		}
		return out
	})
	stages.HelperText("Open leads with a phone number or email address. Who asked for no more messages is left out.").Required()
	who := []forms.Component{stages,
		forms.Select("business").Label("Only this kind of business").OptionsUsing(func(ctx context.Context) []forms.Option {
			_, list := mine(ctx)
			var out []forms.Option
			for _, l := range list {
				if l.Business != "" && !slices.ContainsFunc(out, func(o forms.Option) bool { return strings.EqualFold(text(o.Value), l.Business) }) {
					out = append(out, forms.Option{Value: l.Business, Label: l.Business})
				}
			}
			slices.SortFunc(out, func(a, b forms.Option) int { return strings.Compare(a.Label, b.Label) })
			return out
		})}
	what := strings.TrimSpace(fmt.Sprintf("Who has an email address gets it by email, about %d minutes after you send it. The others are on your list, and one tap opens WhatsApp with the message. %s", int(cfg.Wait.Minutes()), cfg.Help))
	return f.Schema(forms.Section("Who gets it").Schema(who...), forms.Section("What you write").Description(what).Schema(message...))
}

func (s *Screens) messageActions() []*tables.TableAction[*MessageRow] {
	may := func(ctx context.Context, _ *MessageRow) bool { return s.seesMessages(filament.FromContext(ctx)) }
	// for one of the user's own rows
	do := func(fn func(ctx context.Context, fc *filament.Context, message, lead string) error) func(context.Context, *MessageRow, map[string]any) error {
		return func(ctx context.Context, r *MessageRow, _ map[string]any) error {
			fc := filament.FromContext(ctx)
			message, lead, _ := strings.Cut(r.ID, ".")
			if _, err := s.lead(fc, lead); err != nil {
				return err
			}
			return explain(fn(ctx, fc, message, lead))
		}
	}
	whatsapp := tables.Action[*MessageRow]("whatsapp").Label("WhatsApp").Icon("heroicon-chat-bubble-left-right").Color("success").
		Visible(func(r *MessageRow) bool { return r.link != "" }).URL(func(r *MessageRow) string { return r.link }).RefreshOnReturn()
	out := []*tables.TableAction[*MessageRow]{whatsapp}
	if s.cfg.Messages.HandURL == nil {
		out = append(out, tables.Action[*MessageRow]("handed").Label("I sent it").Icon("heroicon-check-circle").
			Visible(func(r *MessageRow) bool { return r.state == leads.ToHand }).Authorize(may).
			Handle(do(func(ctx context.Context, fc *filament.Context, message, lead string) error {
				return s.cfg.Leads.Handed(ctx, s.owner(fc), message, lead, s.userName(fc))
			})).SuccessMessage("Written down"))
	}
	return append(out, tables.ViewAction[*MessageRow]().Label("Read"),
		tables.Action[*MessageRow]("withhold").Label("Not to them").Icon("heroicon-x-circle").
			Visible(func(r *MessageRow) bool { return r.waits }).Authorize(may).
			Handle(do(func(ctx context.Context, fc *filament.Context, message, lead string) error {
				return s.cfg.Leads.Withhold(ctx, s.owner(fc), message, lead)
			})).SuccessMessage("They don't get it"),
		tables.Action[*MessageRow]("stop").Label("Stop this message").Icon("heroicon-x-mark").Color("danger").
			Visible(func(r *MessageRow) bool { return r.waits }).
			Authorize(func(ctx context.Context, r *MessageRow) bool {
				fc := filament.FromContext(ctx)
				return may(ctx, r) && s.seesAll(fc)
			}).RequiresConfirmation().ModalDescription("Nobody else gets it. What is sent already can't be taken back.").
			Handle(do(func(ctx context.Context, fc *filament.Context, message, _ string) error {
				return s.cfg.Leads.Stop(ctx, s.owner(fc), message)
			})).SuccessMessage("Stopped"))
}
