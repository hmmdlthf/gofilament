package filament

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"

	gcontext "github.com/hmmdlthf/golaravel/pkg/context"
	gosupport "github.com/hmmdlthf/golaravel/pkg/support"
)

// newSupportTicketID returns a ticket ID with 128 bits of randomness. It must
// not be guessable; clients never choose it.
func newSupportTicketID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return "TKT-" + hex.EncodeToString(b)
}

// SupportStaff decides which signed-in users act as support staff (may
// read, answer and escalate every ticket in their scope) on the panel's
// deprecated /api/support routes. Without it nobody does: everyone reaches
// only their own tickets.
func (p *Panel) SupportStaff(fn func(ctx *Context) bool) *Panel {
	p.supportStaff = fn
	return p
}

type supportCaller struct {
	ctx   *Context
	key   string // the user's key in the help chat
	staff bool
}

// supportCallerFor is the signed-in user of a /api/support route, by the same
// rules as the help chat. With no user, or access refused, it has answered
// and the error is for the route to return.
func (p *Panel) supportCallerFor(c *gcontext.Context) (supportCaller, error) {
	ctx, err := p.AuthorizeAccess(c)
	if err != nil {
		return supportCaller{}, err
	}
	id, err := p.helpIdentity(c)
	if err != nil {
		return supportCaller{}, denied(c.JSON(http.StatusUnauthorized, map[string]string{"error": "Sign in to use support"}))
	}
	return supportCaller{ctx: ctx, key: id.UserKey, staff: p.supportStaff != nil && p.supportStaff(ctx)}, nil
}

// supportCanSee: staff within their tenant scope, or the ticket's owner.
func (p *Panel) supportCanSee(sc supportCaller, t *gosupport.Ticket) bool {
	if t == nil {
		return false
	}
	if sc.staff {
		if (p.GetSupportScope() == "tenant_admin" || p.hasTenantScoping) && t.TenantID != "" {
			return t.TenantID == sc.ctx.Tenant()
		}
		return true
	}
	return t.UserKey == sc.key
}

// loadSupportTicket loads a ticket the caller may see, answering 404
// otherwise (the same answer for "missing" and "not yours", so IDs cannot
// be probed).
func (p *Panel) loadSupportTicket(c *gcontext.Context, sc supportCaller, id string) (*gosupport.Ticket, bool) {
	if id == "" {
		_ = c.JSON(http.StatusBadRequest, map[string]string{"error": "Ticket ID is required"})
		return nil, false
	}
	t, err := gosupport.GetDefaultStore().GetTicket(c.Request.Context(), id)
	if err != nil || !p.supportCanSee(sc, t) {
		_ = c.JSON(http.StatusNotFound, map[string]string{"error": "Ticket not found"})
		return nil, false
	}
	return t, true
}
