package support_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/support"
	"github.com/golaravel/golaravel/pkg/auth"
	"github.com/golaravel/golaravel/pkg/golaravel"
)

// replyApp is a signed-in web panel at path with the support resource on
// store; Ana ("good" session) is the agent.
type replyApp struct {
	t     *testing.T
	app   *golaravel.Engine
	panel *filament.Panel
	store support.Store
}

func newReplyApp(t *testing.T, path string, tickets ...*support.Ticket) *replyApp {
	t.Helper()
	store := support.NewMemorySupportStore()
	for _, tk := range tickets {
		if err := store.CreateTicket(context.Background(), tk); err != nil {
			t.Fatal(err)
		}
	}
	svc := support.NewService(store)
	p := filament.NewPanel("admin").Path(path).Login().
		TokenValidator(func(_ *filament.Context, token string) (auth.Authenticatable, error) {
			if token == "good" {
				return &filament.PanelUser{ID: "ana", Login: "ana", Name: "Ana"}, nil
			}
			return nil, errors.New("bad token")
		}).
		Resource(support.NewSupportResource(support.WithStore(store), support.WithService(svc), support.WithScope(support.ScopeSuperAdmin)))
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	return &replyApp{t: t, app: app, panel: p, store: store}
}

func (a *replyApp) cookie() string {
	csrf := strings.TrimSuffix(a.panel.SessionCookieName(), "_session") + "_csrf"
	return a.panel.SessionCookieName() + "=good; " + csrf + "=tok"
}

func (a *replyApp) do(method, path string, form url.Values) *httptest.ResponseRecorder {
	a.t.Helper()
	var req *http.Request
	if form != nil {
		req = httptest.NewRequest(method, "http://example.com"+path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("X-CSRF-TOKEN", "tok")
	} else {
		req = httptest.NewRequest(method, "http://example.com"+path, nil)
	}
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("Cookie", a.cookie())
	rec := httptest.NewRecorder()
	a.app.ServeHTTP(rec, req)
	return rec
}

func (a *replyApp) ticket(id string) *support.Ticket {
	a.t.Helper()
	tk, err := a.store.GetTicket(context.Background(), id)
	if err != nil {
		a.t.Fatal(err)
	}
	return tk
}

func liveTicket(id string) *support.Ticket {
	return &support.Ticket{ID: id, Subject: "Order", Mode: support.ModeLive, Status: support.StatusEscalated,
		UserName: "Cara", Messages: []support.SupportMessage{
			{SenderType: "user", SenderName: "Cara", Content: "Where is my order?", CreatedAt: time.Now().Add(-time.Minute)},
			{SenderType: "system", SenderName: "System", Content: "An agent will join shortly.", CreatedAt: time.Now()},
		}}
}

func TestSupportResource_ConversationOnTheViewPage(t *testing.T) {
	tk := liveTicket("TKT-1")
	tk.Messages = append(tk.Messages, support.SupportMessage{SenderType: "agent", SenderName: "Bo", Content: "<b>On it</b>", CreatedAt: time.Now()})
	a := newReplyApp(t, "/admin", tk)
	rec := a.do("GET", "/admin/support-tickets/TKT-1", nil)
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("view: %d", rec.Code)
	}
	for _, want := range []string{"Conversation", "Where is my order?", "An agent will join shortly.", "Cara · Customer", "Bo · Agent", "&lt;b&gt;On it&lt;/b&gt;"} {
		if !strings.Contains(body, want) {
			t.Errorf("view page lacks %q", want)
		}
	}
	if strings.Contains(body, "<b>On it</b>") {
		t.Error("message text is not escaped")
	}
}

func TestSupportResource_ReplyFromTheTicketPage(t *testing.T) {
	a := newReplyApp(t, "/admin", liveTicket("TKT-1"))
	view := a.do("GET", "/admin/support-tickets/TKT-1", nil).Body.String()
	link := `href="/admin/support-tickets/TKT-1/actions/reply?from=view"`
	if !strings.Contains(view, link) || !strings.Contains(view, `data-guide="view.support-tickets.reply"`) {
		t.Fatalf("view page lacks the Reply action link %s", link)
	}

	page := a.do("GET", "/admin/support-tickets/TKT-1/actions/reply?from=view", nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `name="message"`) ||
		!strings.Contains(page.Body.String(), `action="/admin/support-tickets/TKT-1/actions/reply?from=view"`) ||
		!strings.Contains(page.Body.String(), `href="/admin/support-tickets/TKT-1" class="btn btn-secondary" data-guide="action.support-tickets.reply.cancel">Cancel`) {
		t.Fatalf("reply page = %d, want the message box posting back with from=view and Cancel to the ticket", page.Code)
	}

	rec := a.do("POST", "/admin/support-tickets/TKT-1/actions/reply?from=view", url.Values{"message": {"It ships today."}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/admin/support-tickets/TKT-1" {
		t.Fatalf("reply POST = %d to %q, want 303 back to the ticket", rec.Code, rec.Header().Get("Location"))
	}
	tk := a.ticket("TKT-1")
	last := tk.Messages[len(tk.Messages)-1]
	if last.SenderType != "agent" || last.SenderName != "Ana" || last.Content != "It ships today." || last.SenderRole != "super_admin" {
		t.Errorf("last message = %+v, want Ana's agent reply", last)
	}
	if tk.Status != support.StatusPending {
		t.Errorf("status = %q, want pending (waiting on the customer)", tk.Status)
	}
}

func TestSupportResource_ReplyFromTheListGoesBackToTheList(t *testing.T) {
	a := newReplyApp(t, "/admin", liveTicket("TKT-1"))
	rec := a.do("POST", "/admin/support-tickets/TKT-1/actions/reply", url.Values{"message": {"Hello"}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/admin/support-tickets" {
		t.Fatalf("reply POST = %d to %q, want 303 to the list", rec.Code, rec.Header().Get("Location"))
	}
}

func TestSupportResource_ReplyNeedsAMessage(t *testing.T) {
	a := newReplyApp(t, "/admin", liveTicket("TKT-1"))
	before := len(a.ticket("TKT-1").Messages)
	rec := a.do("POST", "/admin/support-tickets/TKT-1/actions/reply?from=view", url.Values{"message": {"   "}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("empty reply = %d, want 422", rec.Code)
	}
	if after := len(a.ticket("TKT-1").Messages); after != before {
		t.Errorf("messages %d → %d after an empty reply", before, after)
	}
}

func TestSupportResource_ReplyOnlyOnLiveOpenTickets(t *testing.T) {
	ai := liveTicket("TKT-AI")
	ai.Mode = support.ModeAI
	done := liveTicket("TKT-DONE")
	done.Status = support.StatusResolved
	a := newReplyApp(t, "/admin", ai, done)
	for _, id := range []string{"TKT-AI", "TKT-DONE"} {
		if view := a.do("GET", "/admin/support-tickets/"+id, nil).Body.String(); strings.Contains(view, "/actions/reply") {
			t.Errorf("%s: view page offers Reply", id)
		}
		if rec := a.do("POST", "/admin/support-tickets/"+id+"/actions/reply", url.Values{"message": {"x"}}); rec.Code == http.StatusSeeOther {
			t.Errorf("%s: reply accepted", id)
		}
	}
}

// The row link to the ticket follows the panel's path, not "/admin".
func TestSupportResource_ViewLinkFollowsThePanelPath(t *testing.T) {
	a := newReplyApp(t, "/desk", liveTicket("TKT-1"))
	list := a.do("GET", "/desk/support-tickets", nil).Body.String()
	if strings.Contains(list, `href="/admin/support-tickets/TKT-1"`) {
		t.Error("list links to /admin on a panel at /desk")
	}
	if !strings.Contains(list, `data-guide="list.support-tickets.row.view" href="/desk/support-tickets/TKT-1"`) {
		t.Fatal("list has no View link to /desk/support-tickets/TKT-1")
	}
	if rec := a.do("GET", "/desk/support-tickets/TKT-1", nil); rec.Code != http.StatusOK {
		t.Errorf("GET the ticket = %d", rec.Code)
	}
}
