package support

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/gofilament/pkg/widgets"
)

// InboxSlug is the slug of the Inbox screen.
const InboxSlug = "customer-questions"

// InboxConfig is a small screen for someone who answers customers' questions
// before the platform's own support does, such as a partner company: the
// conversations handed to them, a reply, and a button that passes one on. The
// full screen with every conversation is NewSupportResource.
//
// The app hands a conversation to them with Service.SetParent, under a panel
// name of its own for each ("partner:42"), and says so with
// Service.SetAnswerer.
type InboxConfig struct {
	Service *Service // required
	// Target is the panel name of the signed-in user's own conversations,
	// "" for none (required).
	Target func(ctx *filament.Context) string
	// Allow, when set, is asked for each conversation too, such as whether the
	// customer is still theirs.
	Allow func(ctx context.Context, target string, t *Ticket) bool
	// Sees, when set, is asked for each conversation too, for what one of the
	// users with this Target may not see, such as someone else's customers.
	Sees func(ctx *filament.Context, t *Ticket) bool
	// Customer names the workspace a question comes from.
	Customer func(ctx context.Context, tenantID string) string
	// PassTo is the panel that gets what they can't solve (required), and
	// PassName what it is called on the button.
	PassTo, PassName string

	// Group, Sort, Name and Plural are the screen's place in the menu and its
	// name (default Question, Customer questions).
	Group, Name, Plural string
	Sort                int
}

// Inbox is the screen of an InboxConfig.
type Inbox struct {
	cfg      InboxConfig
	Resource *filament.BaseResource[*Question]
}

// Question is a conversation in an Inbox.
type Question struct {
	ID       string `json:"id"`
	Customer string `json:"customer"`
	From     string `json:"from"`
	Subject  string `json:"subject"`
	Last     string `json:"last"`
	State    string `json:"state"`
	Since    string `json:"since"`

	ticket *Ticket
}

// The states of a question.
const (
	QuestionWaiting  = "Waiting for you"
	QuestionAnswered = "Answered"
	QuestionSolved   = "Solved"
)

// WaitingSince is when the customer of a conversation a person has began to
// wait for an answer; zero when they don't.
func WaitingSince(t *Ticket) time.Time {
	if t == nil || t.Mode != ModeLive || t.Status == StatusResolved || t.Status == StatusClosed {
		return time.Time{}
	}
	var asked time.Time
	for i := len(t.Messages) - 1; i >= 0; i-- {
		switch m := t.Messages[i]; m.SenderType {
		case "agent":
			if t.EscalatedAt == nil || !m.CreatedAt.Before(*t.EscalatedAt) {
				return asked
			}
		case "user":
			asked = m.CreatedAt
		}
		if t.EscalatedAt != nil && t.Messages[i].CreatedAt.Before(*t.EscalatedAt) {
			return *t.EscalatedAt // what came before the hand-off isn't theirs to answer late
		}
	}
	if t.EscalatedAt != nil {
		return *t.EscalatedAt
	}
	return asked
}

// NewInbox builds the screen.
func NewInbox(cfg InboxConfig) (*Inbox, error) {
	if cfg.Service == nil || cfg.Target == nil || cfg.PassTo == "" {
		return nil, errors.New("support: InboxConfig needs Service, Target and PassTo")
	}
	if cfg.Name == "" {
		cfg.Name, cfg.Plural = "Question", "Customer questions"
	}
	if cfg.PassName == "" {
		cfg.PassName = "support"
	}
	b := &Inbox{cfg: cfg}
	b.Resource = b.resource()
	return b, nil
}

// mine reports whether t is the target's and the user may see it: every read and every action asks.
func (b *Inbox) mine(ctx context.Context, fc *filament.Context, target string, t *Ticket) bool {
	return target != "" && t != nil && t.TargetPanel == target && (t.Mode == ModeLive || t.Status == StatusResolved || t.Status == StatusClosed) &&
		(b.cfg.Allow == nil || b.cfg.Allow(ctx, target, t)) && (b.cfg.Sees == nil || b.cfg.Sees(fc, t))
}

// Questions are the signed-in user's conversations: the ones that wait
// longest first, then the newest.
func (b *Inbox) Questions(ctx *filament.Context) ([]*Question, error) {
	target := b.cfg.Target(ctx)
	if target == "" {
		return nil, nil
	}
	c := ctx.GoContext()
	list, err := b.cfg.Service.Store().ListTickets(c, TicketFilter{TargetPanel: target})
	if err != nil {
		return nil, err
	}
	var out []*Question
	for _, t := range list {
		if b.mine(c, ctx, target, t) {
			out = append(out, b.question(c, t))
		}
	}
	slices.SortStableFunc(out, func(x, y *Question) int {
		a, z := WaitingSince(x.ticket), WaitingSince(y.ticket)
		switch {
		case a.IsZero() && z.IsZero():
			return y.ticket.UpdatedAt.Compare(x.ticket.UpdatedAt)
		case a.IsZero():
			return 1
		case z.IsZero():
			return -1
		}
		return a.Compare(z)
	})
	return out, nil
}

func (b *Inbox) question(ctx context.Context, t *Ticket) *Question {
	q := &Question{ID: t.ID, From: t.UserName, Subject: t.Subject, State: QuestionAnswered, ticket: t}
	if b.cfg.Customer != nil {
		q.Customer = b.cfg.Customer(ctx, t.TenantID)
	}
	for i := len(t.Messages) - 1; i >= 0; i-- {
		if m := t.Messages[i]; m.SenderType != "system" {
			q.Last = strings.Join(strings.Fields(m.Content), " ")
			if r := []rune(q.Last); len(r) > 90 {
				q.Last = string(r[:89]) + "…"
			}
			break
		}
	}
	switch at := WaitingSince(t); {
	case t.Status == StatusResolved || t.Status == StatusClosed:
		q.State = QuestionSolved
	case !at.IsZero():
		q.State, q.Since = QuestionWaiting, ago(at)
	}
	return q
}

func ago(at time.Time) string {
	count := func(n int, word string) string {
		if n != 1 {
			word += "s"
		}
		return strconv.Itoa(n) + " " + word
	}
	switch d := time.Since(at); {
	case d < time.Minute:
		return "Just now"
	case d < time.Hour:
		return count(int(d.Minutes()), "minute")
	case d < 48*time.Hour:
		return count(int(d.Hours()), "hour")
	default:
		return count(int(d.Hours()/24), "day")
	}
}

func (b *Inbox) resource() *filament.BaseResource[*Question] {
	svc := b.cfg.Service
	no := func(*filament.Context, *Question) bool { return false }
	never := func(*filament.Context) bool { return false }
	// act runs fn on a conversation that is still theirs at that moment
	act := func(fn func(ctx context.Context, fc *filament.Context, t *Ticket, data map[string]any) error) tables.ActionHandler[*Question] {
		return func(ctx context.Context, q *Question, data map[string]any) error {
			fc := filament.FromContext(ctx)
			if fc == nil || fc.User() == nil || q == nil {
				return filament.ErrForbidden
			}
			t, err := svc.Store().GetTicket(ctx, q.ID)
			if err != nil {
				return err
			}
			if !b.mine(ctx, fc, b.cfg.Target(fc), t) {
				return filament.ErrRecordNotFound
			}
			return fn(ctx, fc, t, data)
		}
	}
	open := func(q *Question) bool { return q != nil && q.State != QuestionSolved }

	res := filament.NewResource[*Question](InboxSlug).
		ModelName(b.cfg.Name).PluralModelName(b.cfg.Plural).
		NavigationGroup(b.cfg.Group).NavigationIcon("heroicon-chat-bubble-left-right").NavigationSort(b.cfg.Sort).
		RecordID(func(q *Question) string { return q.ID }).
		CanCreate(never).CanEdit(no).CanDelete(no).CanDeleteAny(never).
		Tabs(&filament.ResourceTab{Key: "open", Label: "Open", Query: map[string]string{"state": "open"}},
			&filament.ResourceTab{Key: "solved", Label: QuestionSolved, Query: map[string]string{"state": "solved"}}).
		NavigationBadge(func(ctx *filament.Context) string {
			if n := b.waiting(ctx); n > 0 {
				return strconv.Itoa(n)
			}
			return ""
		})
	res.Table(func(t *tables.Table[*Question]) *tables.Table[*Question] {
		return t.Poll("15s").Columns(
			tables.TextColumn[*Question]("customer").Label("Customer").Weight("bold"),
			tables.BadgeColumn[*Question]("state").Label("Status").Colors(questionColors),
			tables.TextColumn[*Question]("since").Label("Waiting for"),
			tables.TextColumn[*Question]("subject").Label("About"),
			tables.TextColumn[*Question]("last").Label("Last message"),
			tables.TextColumn[*Question]("from").Label("Who asks").Toggleable().ToggledHiddenByDefault(),
		).Actions(
			tables.ViewAction[*Question]().Label("Read"),
			tables.Action[*Question]("reply").Label("Reply").Icon("heroicon-chat-bubble-left-right").Color("primary").
				ModalHeading("Reply").ModalDescription("Your customer reads it in the help chat, with your name.").Visible(open).
				Form(func(f *forms.Form) *forms.Form {
					return f.Schema(forms.Textarea("message").Label("Message").Required().Rows(5))
				}).
				Handle(act(func(ctx context.Context, fc *filament.Context, t *Ticket, data map[string]any) error {
					text, _ := data["message"].(string)
					if text = strings.TrimSpace(text); text == "" {
						return errors.New("Write a reply first.")
					}
					u := fc.User()
					_, err := svc.SendAgentMessage(ctx, t.ID, u.GetAuthIdentifier(), agentName(u), "partner", text)
					return err
				})).SuccessMessage("Reply sent"),
			tables.Action[*Question]("pass").Label("Pass to "+b.cfg.PassName).Icon("heroicon-arrow-up-circle").Color("warning").
				ModalHeading("Pass it to "+b.cfg.PassName+"?").
				ModalDescription("They read the conversation and answer your customer from here on. It leaves your list.").Visible(open).
				Form(func(f *forms.Form) *forms.Form {
					note := forms.Textarea("note").Label("What did you try already?").Rows(3)
					note.HelperText("Only " + b.cfg.PassName + " reads this.")
					return f.Schema(note)
				}).
				Handle(act(func(ctx context.Context, fc *filament.Context, t *Ticket, data map[string]any) error {
					note, _ := data["note"].(string)
					reason := agentName(fc.User()) + " passed it on."
					if note = strings.TrimSpace(note); note != "" {
						reason = agentName(fc.User()) + ": " + note
					}
					_, err := svc.PassOn(ctx, t.ID, b.cfg.PassTo, reason)
					return err
				})).SuccessMessage("Passed to "+b.cfg.PassName),
			tables.Action[*Question]("solved").Label("Solved").Icon("heroicon-check-circle").Color("success").
				RequiresConfirmation().ModalHeading("Is it solved?").
				ModalDescription("Your customer can write again at any time.").Visible(open).
				Handle(act(func(ctx context.Context, _ *filament.Context, t *Ticket, _ map[string]any) error {
					return svc.ResolveTicket(ctx, t.ID, "")
				})).SuccessMessage("Solved"),
		)
	})
	talk := conversationEntry(svc, func(record any) *Ticket {
		if q, _ := record.(*Question); q != nil {
			return q.ticket
		}
		return nil
	})
	state := infolists.BadgeEntry("state").Colors(questionColors)
	state.Label("Status")
	res.Infolist(func(i *infolists.Infolist) *infolists.Infolist {
		return i.Poll("5s").Schema(
			infolists.Section("Question").Columns(3).Schema(
				infolists.TextEntry("customer").Label("Customer").Weight("bold"),
				infolists.TextEntry("from").Label("Who asks"),
				state,
			),
			talk,
		)
	})
	res.OnList(func(ctx *filament.Context, search, _, _ string, page, perPage int, filters map[string]string) ([]*Question, int, error) {
		list, err := b.Questions(ctx)
		if err != nil {
			return nil, 0, err
		}
		find := strings.ToLower(strings.TrimSpace(search))
		list = slices.DeleteFunc(list, func(q *Question) bool {
			solved := q.State == QuestionSolved
			return filters["state"] == "open" && solved || filters["state"] == "solved" && !solved ||
				!strings.Contains(strings.ToLower(q.Customer+" "+q.From+" "+q.Subject+" "+q.Last), find)
		})
		total := len(list)
		if perPage > 0 {
			from := min(max(page-1, 0)*perPage, total)
			list = list[from:min(from+perPage, total)]
		}
		for _, q := range list {
			if q.State != QuestionSolved {
				markSeen(ctx.GoContext(), svc, q.ticket, false)
			}
		}
		return list, total, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*Question, error) {
		c := ctx.GoContext()
		t, err := svc.Store().GetTicket(c, id)
		if err != nil || !b.mine(c, ctx, b.cfg.Target(ctx), t) {
			return nil, filament.ErrRecordNotFound
		}
		return b.question(c, t), nil
	})
	return res
}

var questionColors = map[string]string{QuestionWaiting: "warning", QuestionAnswered: "info", QuestionSolved: "success"}

const ctxInbox = "support.inbox"

// HasWaiting reports whether a question waits for the signed-in user.
func (b *Inbox) HasWaiting(ctx *filament.Context) bool { return b.waiting(ctx) > 0 }

// waiting counts the questions that wait, once per request.
func (b *Inbox) waiting(ctx *filament.Context) int { return len(b.waitingList(ctx)) }

func (b *Inbox) waitingList(ctx *filament.Context) []*Question {
	if ctx == nil || ctx.Context == nil {
		return nil
	}
	if v, ok := ctx.Get(ctxInbox); ok {
		if list, ok := v.([]*Question); ok {
			return list
		}
	}
	list, _ := b.Questions(ctx)
	list = slices.DeleteFunc(list, func(q *Question) bool { return q.State != QuestionWaiting })
	ctx.Set(ctxInbox, list)
	return list
}

// Widget lists the questions that wait on a dashboard; hidden when none do.
func (b *Inbox) Widget() *widgets.TableWidget {
	w := widgets.NewTableWidget("Customers waiting for your answer").
		Columns(widgets.TableWidgetColumn{Name: "customer", Label: "Customer"}, widgets.TableWidgetColumn{Name: "subject", Label: "About"},
			widgets.TableWidgetColumn{Name: "since", Label: "Waiting for"}).
		Rows(func(ctx *filament.Context) []map[string]any {
			var out []map[string]any
			for _, q := range b.waitingList(ctx) {
				if len(out) < 5 {
					out = append(out, map[string]any{"customer": q.Customer, "subject": q.Subject, "since": q.Since,
						widgets.RowURL: strings.TrimRight(ctx.Panel().GetPath(), "/") + "/resources/" + InboxSlug + "/" + url.PathEscape(q.ID)})
				}
			}
			return out
		})
	w.Key(InboxSlug)
	w.VisibleWhen(b.HasWaiting)
	return w
}
