package filament

import (
	"context"
	"testing"

	gosupport "github.com/golaravel/golaravel/pkg/support"
)

func TestEscalateToTarget(t *testing.T) {
	registerSupportPanel(NewPanel("shop").EnableSupport().EscalateTo("owner"))
	registerSupportPanel(NewPanel("owner").TenantAdminSupport("super"))
	registerSupportPanel(NewPanel("plain").EnableSupport())
	ctx := context.Background()

	cases := map[string]string{"shop": "owner", "owner": "super", "plain": "", "ghost": ""}
	for panel, want := range cases {
		got := SupportParent(ctx, &gosupport.Ticket{PanelID: panel, TenantID: "t1"})
		if got != want {
			t.Errorf("SupportParent(%q) = %q, want %q", panel, got, want)
		}
	}
	if got := NewPanel("x").EscalateTo("y").GetEscalationTarget(); got != "y" {
		t.Errorf("GetEscalationTarget = %q", got)
	}
	if got := NewPanel("x").TenantAdminSupport("z").GetSupportSuperAdminPanelID(); got != "z" {
		t.Errorf("GetSupportSuperAdminPanelID = %q", got)
	}
}

func newEscalationService(t *testing.T) (*gosupport.Service, gosupport.Store) {
	t.Helper()
	store := gosupport.NewMemorySupportStore()
	svc := gosupport.NewService(store)
	svc.SetDefaultPanel("super")
	installSupportParent(svc)
	return svc, store
}

func TestEscalationReachesOwnerOfThatShop(t *testing.T) {
	registerSupportPanel(NewPanel("shop").EnableSupport().EscalateTo("owner"))
	registerSupportPanel(NewPanel("plain").EnableSupport())
	svc, store := newEscalationService(t)
	ctx := context.Background()

	for panel, want := range map[string]string{"shop": "owner", "plain": "super"} {
		tk := &gosupport.Ticket{PanelID: panel, TenantID: "t1", UserKey: "u1", Subject: "help"}
		if err := store.CreateTicket(ctx, tk); err != nil {
			t.Fatal(err)
		}
		if err := svc.EscalateToLive(ctx, tk.ID, "needs a human"); err != nil {
			t.Fatal(err)
		}
		got, err := store.GetTicket(ctx, tk.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.TargetPanel != want || got.TenantID != "t1" {
			t.Errorf("%s: target=%q tenant=%q, want %q/t1", panel, got.TargetPanel, got.TenantID, want)
		}
	}
}

func TestAppParentHookWins(t *testing.T) {
	registerSupportPanel(NewPanel("shop").EnableSupport().EscalateTo("owner"))
	svc, store := newEscalationService(t)
	svc.SetParent(func(ctx context.Context, t *gosupport.Ticket) string { return "custom" })
	ctx := context.Background()

	tk := &gosupport.Ticket{PanelID: "shop", TenantID: "t1", UserKey: "u1", Subject: "help"}
	if err := store.CreateTicket(ctx, tk); err != nil {
		t.Fatal(err)
	}
	if err := svc.EscalateToLive(ctx, tk.ID, "x"); err != nil {
		t.Fatal(err)
	}
	got, _ := store.GetTicket(ctx, tk.ID)
	if got.TargetPanel != "custom" {
		t.Errorf("target = %q, want custom", got.TargetPanel)
	}
}
