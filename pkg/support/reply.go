package support

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/golaravel/pkg/auth"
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

// agentName is the name a reply is signed with: the user's GetName, or
// the "name" of its ToMap (as filament.PanelUser has), else its identifier.
func agentName(u auth.Authenticatable) string {
	if n, ok := u.(interface{ GetName() string }); ok && n.GetName() != "" {
		return n.GetName()
	}
	if m, ok := u.(interface{ ToMap() map[string]any }); ok {
		if n, _ := m.ToMap()["name"].(string); n != "" {
			return n
		}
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

// conversationEntry shows the ticket's messages on its view page.
func conversationEntry() *infolists.TimelineEntryDef {
	return infolists.TimelineEntry("messages").Label("Conversation").
		Items(func(record any) []infolists.TimelineItem {
			t, _ := record.(*Ticket)
			if t == nil {
				return nil
			}
			items := make([]infolists.TimelineItem, 0, len(t.Messages))
			for _, m := range t.Messages {
				items = append(items, infolists.TimelineItem{
					At: m.CreatedAt, Title: senderTitle(m), Body: m.Content, Color: senderColors[m.SenderType],
				})
			}
			return items
		})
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
