package support

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/hmmdlthf/golaravel/pkg/auth"
	gsupport "github.com/hmmdlthf/golaravel/pkg/support"
)

// replyAction is the reply row action: a message from the signed-in agent,
// on a live ticket that is still open.
func replyAction(service *Service, scope string) *tables.TableAction[*Ticket] {
	return tables.Action[*Ticket]("reply").Label("Reply").Icon("chat").Color("primary").
		ModalHeading("Reply").
		ModalDescription("Your reply goes to the customer's chat.").
		SuccessMessage("Reply sent").
		Visible(func(t *Ticket) bool {
			return t != nil && t.Mode == ModeLive && t.Status != StatusResolved && t.Status != StatusClosed
		}).
		Form(func(f *forms.Form) *forms.Form {
			return f.Schema(forms.Textarea("message").Label("Message").Required().Rows(5))
		}).
		Handle(func(ctx context.Context, t *Ticket, data map[string]any) error {
			msg := strings.TrimSpace(fmt.Sprint(data["message"]))
			if data["message"] == nil || msg == "" {
				return errors.New("Write a reply first.")
			}
			fc := filament.FromContext(ctx)
			if fc == nil || fc.User() == nil {
				return filament.ErrForbidden
			}
			u := fc.User()
			_, err := service.SendAgentMessage(ctx, t.ID, u.GetAuthIdentifier(), agentName(u), agentRole(scope), msg)
			return err
		})
}

// agentName is the name a reply is signed with: filament.UserLabel's
// name, else the user's identifier.
func agentName(u auth.Authenticatable) string {
	if name, _ := filament.UserLabel(u); name != "" {
		return name
	}
	return u.GetAuthIdentifier()
}

// agentRole is the sender role of a reply from a panel of scope.
func agentRole(scope string) string {
	switch scope {
	case ScopeSuperAdmin:
		return "super_admin"
	case ScopeTenantAdmin:
		return "tenant_admin"
	}
	return "support_agent"
}

// senderLabels names the kinds of sender in the conversation.
var senderLabels = map[string]string{"user": "Customer", "ai": "Assistant", "agent": "Agent", "system": "System"}

var senderColors = map[string]string{"user": "info", "ai": "primary", "agent": "success", "system": "gray"}

// conversation is the ticket's messages on its view page. Showing them marks
// the customer's messages as seen.
type conversation struct {
	*infolists.TimelineEntryDef
	service *Service
	about   func(record any) *Ticket
}

func (e conversation) Render(record any) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	e.seen(ctx, record)
	return e.TimelineEntryDef.Render(record)
}

func (e conversation) APIData(ac infolists.APIContext, record any) (map[string]any, bool) {
	ctx := ac.Ctx
	if ctx == nil {
		ctx = context.Background()
	}
	e.seen(ctx, record)
	return e.TimelineEntryDef.APIData(ac, record)
}

// seen ticks the customer's messages blue in their chat, once a person has
// the conversation: reading along with the assistant tells them nothing.
func (e conversation) seen(ctx context.Context, record any) {
	t := e.about(record)
	if t == nil || t.Mode != ModeLive && t.EscalatedAt == nil {
		return
	}
	markSeen(ctx, e.service, t, true)
}

// markSeen records that staff received, or with read saw, the messages of t.
// A failure costs only the ticks, so it is logged.
func markSeen(ctx context.Context, service *Service, t *Ticket, read bool) {
	if err := service.MarkSeen(ctx, t, gsupport.SideStaff, read, time.Time{}); err != nil {
		log.Printf("support: ticks of ticket %s: %v", t.ID, err)
	}
}

// conversationEntry shows the ticket's messages on its view page, with ticks
// on the replies when the service's store keeps them.
func conversationEntry(service *Service, about func(record any) *Ticket) infolists.Entry {
	return conversation{service: service, about: about, TimelineEntryDef: infolists.TimelineEntry("messages").Label("Conversation").
		Items(func(record any) []infolists.TimelineItem {
			t := about(record)
			if t == nil {
				return nil
			}
			items := make([]infolists.TimelineItem, 0, len(t.Messages))
			ticks := service.ReceiptsKept()
			for i := range t.Messages {
				m := &t.Messages[i]
				state := ""
				if ticks && m.SenderType == "agent" {
					state = string(t.MessageState(m))
				}
				items = append(items, infolists.TimelineItem{
					At: m.CreatedAt, Title: senderTitle(*m), Body: m.Content, Color: senderColors[m.SenderType], State: state,
					Formatted: m.SenderType == "ai",
				})
			}
			return items
		})}
}

// senderTitle is "<name> · <kind>", or the kind alone when the name adds
// nothing.
func senderTitle(m SupportMessage) string {
	label := senderLabels[m.SenderType]
	if label == "" {
		label = m.SenderType
	}
	if m.SenderName == "" || strings.EqualFold(m.SenderName, label) {
		return label
	}
	return m.SenderName + " · " + label
}
