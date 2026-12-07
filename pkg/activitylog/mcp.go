package activitylog

import (
	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/golaravel/pkg/mcp"
)

// MCPAudit logs every AI tool call of a panel's connector as the user,
// "via <app> (AI)": use it as filament.MCPOptions.Audit. Arguments are
// summarised (long values cut), never stored whole.
//
//	panel.MCP(filament.MCPOptions{..., Audit: activitylog.MCPAudit()})
func MCPAudit(store ...Store) func(ctx *filament.Context, c *mcp.Caller, rec mcp.CallRecord) {
	return func(ctx *filament.Context, c *mcp.Caller, rec mcp.CallRecord) {
		desc := rec.Tool + " via " + appName(c) + " (AI)"
		if rec.Summary != "" {
			desc = rec.Summary + " via " + appName(c) + " (AI)"
		}
		b := Log(desc).LogName("ai").Event("ai_tool").
			Property("tool", rec.Tool).
			Property("app", appName(c)).
			Property("outcome", string(rec.Outcome)).
			Property("arguments", mcp.SummarizeArgs(rec.Arguments, 80)).
			Property("duration_ms", rec.Duration.Milliseconds()).
			Property("connection", c.TokenID)
		if rec.Confirm != mcp.ConfirmDefault {
			b.Property("confirm", rec.Confirm.String())
		}
		if rec.ApprovalID != "" {
			b.Property("approval", rec.ApprovalID)
		}
		if rec.Error != "" && rec.Outcome != mcp.OutcomeOK {
			e := rec.Error
			if r := []rune(e); len(r) > 300 {
				e = string(r[:300]) + "…"
			}
			b.Property("error", e)
		}
		if len(store) > 0 && store[0] != nil {
			b.Store(store[0])
		}
		populateCauserFromContext(b, ctx)
		_, _ = b.Save(toStdContext(ctx))
	}
}

func appName(c *mcp.Caller) string {
	if c != nil && c.ClientName != "" {
		return c.ClientName
	}
	return "an AI app"
}
