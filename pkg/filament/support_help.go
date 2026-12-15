package filament

import (
	"context"
	"sync"

	gosupport "github.com/golaravel/golaravel/pkg/support"
)

// EscalateTo names the panel that receives this panel's live support
// escalations. TenantAdminSupport(id) sets the same target.
func (p *Panel) EscalateTo(panelID string) *Panel {
	p.supportEscalationTarget = panelID
	return p
}

// GetEscalationTarget returns the panel escalations go to, or "" when the
// service default applies.
func (p *Panel) GetEscalationTarget() string {
	return p.supportEscalationTarget
}

var (
	supportPanelsMu sync.RWMutex
	supportPanels   = map[string]*Panel{}
)

// registerSupportPanel records a support panel by ID. A later registration of
// the same ID replaces the earlier one.
func registerSupportPanel(p *Panel) {
	supportPanelsMu.Lock()
	supportPanels[p.id] = p
	supportPanelsMu.Unlock()
}

// SupportParent is the support service's parent hook: the escalation target of
// the ticket's own panel, or "" so the service default applies.
func SupportParent(ctx context.Context, t *gosupport.Ticket) string {
	if t == nil || t.PanelID == "" {
		return ""
	}
	supportPanelsMu.RLock()
	p := supportPanels[t.PanelID]
	supportPanelsMu.RUnlock()
	if p == nil {
		return ""
	}
	return p.GetEscalationTarget()
}

// installSupportParent sets SupportParent as the service's parent hook.
func installSupportParent(svc *gosupport.Service) {
	svc.SetParent(SupportParent)
}
