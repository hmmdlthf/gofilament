package support

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
)

// WebsiteChatsSlug is the slug of the screen NewWebsiteChats makes.
const WebsiteChatsSlug = "website-chats"

// WebsiteChatsConfig is the screen for what visitors of a public website asked
// the assistant (golaravel's support.MountVisitors): who wants to be contacted,
// every conversation, and a reply that takes over from the assistant.
type WebsiteChatsConfig struct {
	Service *Service // required, made with golaravel's support.NewVisitorService
	// Site is the ID of the website whose conversations the signed-in user
	// sees, as in golaravel's VisitorSite.ID; "" for none (required).
	Site func(ctx *filament.Context) string
	// Show, when set, decides whether the user has the screen at all.
	Show func(ctx *filament.Context) bool

	// Group, Sort, Name and Plural are the screen's place in the menu and its
	// name (default Website chat, Website chats).
	Group, Name, Plural string
	Sort                int
}

// WebsiteChat is a visitor's conversation on the screen.
type WebsiteChat struct {
	ID      string `json:"id"`
	Visitor string `json:"visitor"`
	Contact string `json:"contact"`
	Subject string `json:"subject"`
	State   string `json:"state"`
	When    string `json:"when"`

	ticket *Ticket
}

// The states of a website chat.
const (
	ChatWantsContact = "Wants to be contacted"
	ChatWithYou      = "You answer"
	ChatWithAI       = "Assistant answers"
	ChatDone         = "Done"
)

// maxWebsiteChats is how many conversations a tab reads, the newest first.
const maxWebsiteChats = 500

var websiteChatColors = map[string]string{ChatWantsContact: "warning", ChatWithYou: "info", ChatWithAI: "gray", ChatDone: "success"}

// NewWebsiteChats builds the screen.
func NewWebsiteChats(cfg WebsiteChatsConfig) (*filament.BaseResource[*WebsiteChat], error) {
	if cfg.Service == nil || cfg.Site == nil {
		return nil, errors.New("support: WebsiteChatsConfig needs Service and Site")
	}
	if !cfg.Service.ForVisitors() {
		return nil, errors.New("support: WebsiteChatsConfig needs a service for visitors, so no other conversation shows here")
	}
	if cfg.Name == "" {
		cfg.Name, cfg.Plural = "Website chat", "Website chats"
	}
	svc := cfg.Service
	// site is the website the user may see, asked again for every read and action.
	site := func(ctx *filament.Context) string {
		if ctx == nil || cfg.Show != nil && !cfg.Show(ctx) {
			return ""
		}
		return cfg.Site(ctx)
	}
	find := func(c context.Context, ctx *filament.Context, id string) (*Ticket, error) {
		own := site(ctx)
		if own == "" {
			return nil, filament.ErrRecordNotFound
		}
		t, err := svc.Store().GetTicket(c, id)
		if err != nil || t == nil || t.TenantID != own {
			return nil, filament.ErrRecordNotFound
		}
		return t, nil
	}
	list := func(ctx *filament.Context, filters ...TicketFilter) ([]*WebsiteChat, error) {
		own := site(ctx)
		if own == "" {
			return nil, nil
		}
		var out []*WebsiteChat
		for _, f := range filters {
			f.TenantID, f.Limit = own, maxWebsiteChats
			tickets, err := svc.Store().ListTickets(ctx.GoContext(), f)
			if err != nil {
				return nil, err
			}
			for _, t := range tickets {
				if t.TenantID == own {
					out = append(out, websiteChat(t))
				}
			}
		}
		return out, nil
	}
	// What waits for a person: details that were left, and an answer to them.
	waiting := []TicketFilter{{Status: StatusEscalated}, {Status: StatusOpen, Mode: ModeLive}}

	act := func(fn func(ctx context.Context, fc *filament.Context, t *Ticket, data map[string]any) error) tables.ActionHandler[*WebsiteChat] {
		return func(ctx context.Context, w *WebsiteChat, data map[string]any) error {
			fc := filament.FromContext(ctx)
			if fc == nil || fc.User() == nil || w == nil {
				return filament.ErrForbidden
			}
			t, err := find(ctx, fc, w.ID)
			if err != nil {
				return err
			}
			return fn(ctx, fc, t, data)
		}
	}
	open := func(w *WebsiteChat) bool { return w != nil && w.State != ChatDone }
	no := func(*filament.Context, *WebsiteChat) bool { return false }
	never := func(*filament.Context) bool { return false }

	res := filament.NewResource[*WebsiteChat](WebsiteChatsSlug).
		ModelName(cfg.Name).PluralModelName(cfg.Plural).
		NavigationGroup(cfg.Group).NavigationIcon("heroicon-chat-bubble-left-right").NavigationSort(cfg.Sort).
		RecordID(func(w *WebsiteChat) string { return w.ID }).
		CanCreate(never).CanEdit(no).CanDelete(no).CanDeleteAny(never).
		Tabs(&filament.ResourceTab{Key: "waiting", Label: "Waiting for you", Query: map[string]string{"state": "waiting"}},
			&filament.ResourceTab{Key: "all", Label: "All chats", Query: map[string]string{"state": "all"}}).
		NavigationBadge(func(ctx *filament.Context) string {
			if rows, err := list(ctx, waiting...); err == nil && len(rows) > 0 {
				return strconv.Itoa(len(rows))
			}
			return ""
		})
	if cfg.Show != nil {
		res.CanViewAny(cfg.Show)
	}
	res.Table(func(t *tables.Table[*WebsiteChat]) *tables.Table[*WebsiteChat] {
		return t.Poll("30s").Columns(
			tables.TextColumn[*WebsiteChat]("visitor").Label("Visitor").Weight("bold"),
			tables.BadgeColumn[*WebsiteChat]("state").Label("Status").Colors(websiteChatColors),
			tables.TextColumn[*WebsiteChat]("contact").Label("Contact details"),
			tables.TextColumn[*WebsiteChat]("subject").Label("About"),
			tables.TextColumn[*WebsiteChat]("when").Label("Last message"),
		).Actions(
			tables.ViewAction[*WebsiteChat]().Label("Read"),
			tables.Action[*WebsiteChat]("reply").Label("Reply").Icon("heroicon-chat-bubble-left-right").Color("primary").
				ModalHeading("Reply").
				ModalDescription("The visitor reads it in the chat on your website, if they come back. The assistant stops answering them until you press Done.").
				Visible(open).
				Form(func(f *forms.Form) *forms.Form {
					return f.Schema(forms.Textarea("message").Label("Message").Required().Rows(5))
				}).
				Handle(act(func(ctx context.Context, fc *filament.Context, t *Ticket, data map[string]any) error {
					text, _ := data["message"].(string)
					if text = strings.TrimSpace(text); text == "" {
						return errors.New("Write a reply first.")
					}
					u := fc.User()
					_, err := svc.SendAgentMessage(ctx, t.ID, u.GetAuthIdentifier(), agentName(u), agentRole(""), text)
					return err
				})).SuccessMessage("Reply sent"),
			tables.Action[*WebsiteChat]("done").Label("Done").Icon("heroicon-check-circle").Color("success").
				RequiresConfirmation().ModalHeading("Is it done?").
				ModalDescription("If the visitor writes again, the assistant answers.").Visible(open).
				Handle(act(func(ctx context.Context, _ *filament.Context, t *Ticket, _ map[string]any) error {
					return svc.ResolveTicket(ctx, t.ID, "")
				})).SuccessMessage("Done"),
		)
	})
	talk := conversationEntry(svc, func(record any) *Ticket {
		if w, _ := record.(*WebsiteChat); w != nil {
			return w.ticket
		}
		return nil
	})
	state := infolists.BadgeEntry("state").Colors(websiteChatColors)
	state.Label("Status")
	res.Infolist(func(i *infolists.Infolist) *infolists.Infolist {
		return i.Poll("10s").Schema(
			infolists.Section("Visitor").Columns(3).Schema(
				infolists.TextEntry("visitor").Label("Visitor").Weight("bold"),
				infolists.TextEntry("contact").Label("Contact details"),
				state,
			),
			talk,
		)
	})
	res.OnList(func(ctx *filament.Context, search, _, _ string, page, perPage int, filters map[string]string) ([]*WebsiteChat, int, error) {
		read := []TicketFilter{{}}
		if filters["state"] == "waiting" {
			read = waiting
		}
		rows, err := list(ctx, read...)
		if err != nil {
			return nil, 0, err
		}
		slices.SortStableFunc(rows, func(a, b *WebsiteChat) int { return b.ticket.UpdatedAt.Compare(a.ticket.UpdatedAt) })
		if q := strings.ToLower(strings.TrimSpace(search)); q != "" {
			rows = slices.DeleteFunc(rows, func(w *WebsiteChat) bool {
				return !strings.Contains(strings.ToLower(w.Visitor+" "+w.Contact+" "+w.Subject), q)
			})
		}
		total := len(rows)
		if perPage > 0 {
			from := min(max(page-1, 0)*perPage, total)
			rows = rows[from:min(from+perPage, total)]
		}
		return rows, total, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*WebsiteChat, error) {
		if ctx == nil {
			return nil, filament.ErrRecordNotFound
		}
		t, err := find(ctx.GoContext(), ctx, id)
		if err != nil {
			return nil, err
		}
		return websiteChat(t), nil
	})
	return res, nil
}

func websiteChat(t *Ticket) *WebsiteChat {
	w := &WebsiteChat{ID: t.ID, Visitor: t.UserName, Subject: t.Subject, State: ChatWithAI, When: ago(t.UpdatedAt), ticket: t}
	if t.EscalatedBy == "visitor" { // golaravel's Service.LeaveContact
		w.Contact = strings.TrimPrefix(t.EscalatedReason, "Wants to be contacted: ")
	}
	switch {
	case t.Status == StatusResolved || t.Status == StatusClosed:
		w.State = ChatDone
	case t.Mode == ModeLive:
		w.State = ChatWithYou
	case t.Status == StatusEscalated:
		w.State = ChatWantsContact
	}
	return w
}

// DeleteOldWebsiteChats deletes the conversations nobody wrote in for keep, when
// the service's store can (golaravel's SQLStore), and returns how many. Run it
// once a day, with the time your privacy page names.
func DeleteOldWebsiteChats(ctx context.Context, svc *Service, keep time.Duration) (int, error) {
	if svc == nil || !svc.ForVisitors() || keep <= 0 {
		return 0, errors.New("support: DeleteOldWebsiteChats needs a service for visitors and a time to keep")
	}
	s, ok := svc.Store().(interface {
		DeleteBefore(ctx context.Context, before time.Time) (int, error)
	})
	if !ok {
		return 0, nil
	}
	return s.DeleteBefore(ctx, time.Now().Add(-keep))
}
