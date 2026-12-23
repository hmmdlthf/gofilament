package tests

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/golaravel/gofilament/pkg/desk"
	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	"github.com/hmmdlthf/golaravel/pkg/requests"
	"github.com/hmmdlthf/golaravel/pkg/support"
)

// panelsHook answers for two user tables: shop's 1 owns t1, hq's 1 works
// the super admin stage and is the developer too.
type panelsHook struct{}

var panelsUsers = map[string]*requests.Approver{
	"shop:1": {ID: "shop:1", Name: "Owen", Stage: "owner", TenantID: "t1"},
	"hq:1":   {ID: "hq:1", Name: "Hana", Stage: "super_admin", Developer: true},
}

func (panelsHook) Me(*filament.Context) desk.Membership { return desk.Membership{} }

func (panelsHook) Members(_ context.Context, p desk.Pool) ([]desk.Member, error) {
	var out []desk.Member
	for id, a := range panelsUsers {
		if p.Kind == desk.PoolStage && (p.Stage == a.Stage && p.TenantID == a.TenantID || a.Developer && p.Stage == requests.StageDeveloper) {
			out = append(out, desk.Member{UserID: id, Name: a.Name})
		}
	}
	return out, nil
}

// TestDeskOnTwoPanels: one desk on two panels whose users have the same IDs.
// The work follows the ladder from one panel to the other, and nobody is
// taken for the other panel's user of the same ID.
func TestDeskOnTwoPanels(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	chat, store := support.NewMemorySupportStore(), desk.NewMemoryStore()
	svc := support.NewService(chat)
	qs := requests.NewMemoryStore()
	q, err := requests.New(requests.Config{Store: qs, Support: svc,
		Ladder: func(context.Context, *support.Ticket) []requests.Stage { return []requests.Stage{apprOwner, apprSuper} }})
	if err != nil {
		t.Fatal(err)
	}
	id := func(c *filament.Context) string { return c.Panel().ID() + ":" + c.User().GetAuthIdentifier() }
	d, err := desk.New(desk.Config{Store: store, Hook: panelsHook{}, Support: svc, Queue: q, QueueStore: qs,
		NavigationGroup: "Support", UserID: id,
		Approver: func(c *filament.Context) *requests.Approver { return panelsUsers[id(c)] }})
	if err != nil {
		t.Fatal(err)
	}
	for uid := range panelsUsers {
		if err := store.SaveAgent(ctx, &desk.Agent{UserID: uid, Available: true}); err != nil {
			t.Fatal(err)
		}
	}
	app := golaravel.New()
	panel := func(pid string) *filament.Panel {
		return filament.NewPanel(pid).Path("/" + pid).Login().
			TokenValidator(func(_ *filament.Context, token string) (auth.Authenticatable, error) {
				if token == "tok" {
					return &filament.PanelUser{ID: "1", Login: "1"}, nil
				}
				return nil, errors.New("bad token")
			})
	}
	hq, shop := panel("hq"), panel("shop")
	desk.Attach(ctx, hq, d)
	desk.Screens(shop, d)
	for _, p := range []*filament.Panel{hq, shop} {
		if err := p.Register(app); err != nil {
			t.Fatal(err)
		}
	}

	tk := &support.Ticket{ID: "T1", TenantID: "t1", PanelID: "shop", UserKey: "shop:9", Subject: "help", Language: "en",
		Mode: support.ModeAI, Status: support.StatusOpen}
	if err := chat.CreateTicket(ctx, tk); err != nil {
		t.Fatal(err)
	}
	if err := q.Ingest(ctx, tk, &support.Intake{ID: "IN1", TicketID: "T1", TenantID: "t1", Kind: support.IntakeFeature, Summary: "Dark receipts", Level: "small"}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Work(ctx); err != nil {
		t.Fatal(err)
	}
	items, err := qs.Items(ctx, requests.ItemFilter{})
	if err != nil || len(items) != 1 {
		t.Fatalf("items: %v %v", items, err)
	}
	item := items[0].ID

	count := func(p, slug, query string) int {
		t.Helper()
		code, out := relDo(t, app, "GET", "/"+p+"/api/resources/"+slug+query, "tok", nil)
		if code != http.StatusOK {
			t.Fatalf("%s %s: %d %v", p, slug, code, out)
		}
		rows, _ := out["data"].([]any)
		return len(rows)
	}
	holder := func() string {
		t.Helper()
		a, err := store.OpenFor(ctx, desk.WorkItem, item)
		if err != nil {
			t.Fatal(err)
		}
		return a.AgentID
	}
	approve := func(p string) int {
		code, _ := relDo(t, app, "POST", "/"+p+"/api/resources/desk-approvals/"+item+"/actions/approve", "tok", map[string]any{})
		if _, err := q.Work(ctx); err != nil {
			t.Fatal(err)
		}
		return code
	}

	if h := holder(); h != "shop:1" {
		t.Fatalf("at the owner stage the work is with %q", h)
	}
	if s, h := count("shop", "desk-work", ""), count("hq", "desk-work", ""); s != 1 || h != 0 {
		t.Fatalf("My work: shop %d, hq %d", s, h)
	}
	if code := approve("hq"); code == http.StatusOK {
		t.Fatal("hq approved at the owner stage")
	}
	if code := approve("shop"); code != http.StatusOK {
		t.Fatalf("owner approve: %d", code)
	}
	if h := holder(); h != "hq:1" {
		t.Fatalf("at the super admin stage the work is with %q", h)
	}
	if s, h := count("shop", "desk-approvals", ""), count("hq", "desk-approvals", ""); s != 0 || h != 1 {
		t.Fatalf("Approvals: shop %d, hq %d", s, h)
	}
	// Let go of it: someone at both a stage and the developer's sees the
	// stage's waiting work too.
	a, err := store.OpenFor(ctx, desk.WorkItem, item)
	if err != nil {
		t.Fatal(err)
	}
	a.AgentID = ""
	if err := store.UpdateAssignment(ctx, a, a.Rev); err != nil {
		t.Fatal(err)
	}
	if n := count("hq", "desk-work", "?filter_tab=waiting"); n != 1 {
		t.Fatalf("hq sees %d waiting", n)
	}
	if code := approve("hq"); code != http.StatusOK {
		t.Fatalf("super admin approve: %d", code)
	}
	if n := count("hq", "desk-developer", ""); n != 1 {
		t.Fatalf("Developer lists %d", n)
	}
}
