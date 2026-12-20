// Command desk is a small web panel with the agent desk: support
// conversations handed off to staff, and request-queue work waiting at a
// stage, are assigned to the agents of a pool. State is kept in SQLite
// (desk.db) through sqlstore and GoLaravel's requests SQL store.
//
//	go run ./examples/desk     # http://localhost:8098/admin
//
// Sign in as <user>@desk.test with the password "secret":
//
//	ana, bo  agents of the admin panel's conversations (My work)
//	lee      lead of those conversations (My work, Team)
//	fin      approver at the finance stage (Approvals)
//	dev      the developer (Developer, Boundaries, Refusals)
//	cara     a customer of the shop panel (http://localhost:8098/shop,
//	         bearer token tok-cara); her help chat escalates to the desk
//
// The chat has no AI provider here, so every message is handed to a
// person and lands on the desk. Set one with support.WithProvider.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"github.com/golaravel/gofilament/pkg/desk"
	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/sqlstore"
	"github.com/golaravel/gofilament/pkg/support"
	"github.com/golaravel/golaravel/pkg/auth"
	gcontext "github.com/golaravel/golaravel/pkg/context"
	"github.com/golaravel/golaravel/pkg/database"
	"github.com/golaravel/golaravel/pkg/golaravel"
	"github.com/golaravel/golaravel/pkg/guide"
	"github.com/golaravel/golaravel/pkg/requests"
)

// panelID is the panel conversations are handed to.
const panelID = "admin"

// shopID is the customer panel, whose help chat escalates to panelID.
const shopID = "shop"

var (
	// conversations is the pool of the conversations handed to the panel,
	// for every tenant ("" = all tenants: this app has none).
	conversations = desk.Pool{Kind: desk.PoolConversation, Panel: panelID}
	finance       = requests.Stage{Name: "finance"}
)

// user is a staff member of the example. Works and Leads are the pools
// they work and lead; Approver is who they are to the request queue.
type user struct {
	ID, Name     string
	Works, Leads []desk.Pool
	Approver     *requests.Approver
}

var users = map[string]*user{
	"ana": {ID: "ana", Name: "Ana", Works: []desk.Pool{conversations}},
	"bo":  {ID: "bo", Name: "Bo", Works: []desk.Pool{conversations}},
	"lee": {ID: "lee", Name: "Lee", Works: []desk.Pool{conversations}, Leads: []desk.Pool{conversations}},
	"fin": {ID: "fin", Name: "Fin", Approver: &requests.Approver{ID: "fin", Name: "Fin", Stage: finance.Name}},
	"dev": {ID: "dev", Name: "Dev", Approver: &requests.Approver{ID: "dev", Name: "Dev", Developer: true}},
}

// shopUsers are the shop panel's customers.
var shopUsers = map[string]*user{
	"cara": {ID: "cara", Name: "Cara"},
}

// hook answers the desk's "who is who" from users.
type hook struct{}

func (hook) Me(ctx *filament.Context) desk.Membership {
	u := signedIn(ctx)
	if u == nil {
		return desk.Membership{}
	}
	return desk.Membership{Pools: slices.Clone(u.Works), Leads: slices.Clone(u.Leads)}
}

// Members lists a pool's users. A stage pool lists exactly the users whose
// Approver names that stage (the developer for the developer stage), so
// queue work goes only to people the queue lets act on it.
func (hook) Members(_ context.Context, p desk.Pool) ([]desk.Member, error) {
	var out []desk.Member
	for _, id := range slices.Sorted(maps.Keys(users)) {
		u := users[id]
		in := slices.Contains(u.Works, p)
		if a := u.Approver; a != nil && p.Kind == desk.PoolStage {
			if a.Developer {
				in = p.Stage == requests.StageDeveloper
			} else {
				in = p.Stage == a.Stage && (a.TenantID == "" || a.TenantID == p.TenantID)
			}
		}
		if in {
			out = append(out, desk.Member{UserID: u.ID, Name: u.Name})
		}
	}
	return out, nil
}

func signedIn(ctx *filament.Context) *user {
	if ctx == nil || ctx.User() == nil {
		return nil
	}
	return users[ctx.User().GetAuthIdentifier()]
}

func approver(ctx *filament.Context) *requests.Approver {
	if u := signedIn(ctx); u != nil {
		return u.Approver
	}
	return nil
}

// exampleApp is the wired example: the HTTP app and what the test pokes.
type exampleApp struct {
	app     *golaravel.Engine
	support *support.Service
	tickets support.Store
	queue   *requests.Queue
}

// newApp builds the example on db (SQLite) and attaches the desk; the
// desk's sweep runs until ctx is done.
func newApp(ctx context.Context, db *sql.DB) (*exampleApp, error) {
	// sqlstore keeps the tickets (with their intakes and recordings) and the
	// desk; the request queue has GoLaravel's own SQL store.
	s := sqlstore.New(db, sqlstore.SQLite)
	if err := s.Migrate(ctx); err != nil {
		return nil, err
	}
	qstore, err := requests.NewSQLStore(db, database.SQLite)
	if err != nil {
		return nil, err
	}
	if err := qstore.Migrate(ctx); err != nil {
		return nil, err
	}

	// One support service: the panel's chat routes use the default one, so
	// the desk must listen to that same service.
	tickets := s.Tickets()
	support.SetDefaultStore(tickets)
	svc := support.NewService(tickets)
	svc.SetDefaultPanel(panelID)
	support.SetDefaultService(svc)

	queue, err := requests.New(requests.Config{
		Store: qstore, Support: svc,
		Ladder: func(context.Context, *support.Ticket) []requests.Stage { return []requests.Stage{finance} },
	})
	if err != nil {
		return nil, err
	}

	walks := guide.NewMemoryStore()
	d, err := desk.New(desk.Config{
		Store:      s.Desk(),
		Hook:       hook{},
		Support:    svc,
		Queue:      queue,
		QueueStore: qstore, // the queue's own store, or recordings don't play on Approvals
		Guide:      walks,
		Approver:   approver,
		// LanguageWait (2m) and SweepEvery (3m) keep their defaults.
	})
	if err != nil {
		return nil, err
	}

	// Ana starts available (English, up to 5 at once). The others set
	// "My status" on My work, or a lead sets it on Team.
	if _, err := s.Desk().Agent(ctx, "ana"); errors.Is(err, desk.ErrNotFound) {
		if err := d.SetStatus(ctx, "ana", true, []string{"en"}, 5); err != nil {
			return nil, err
		}
	}

	p := filament.NewPanel(panelID).Path("/admin").BrandName("Agent desk").Login().
		EnableSupport(). // the help chat: /admin/help for the web pages, /admin/api/help for the Flutter admin
		AuthValidator(func(_ *filament.Context, email, password string) (auth.Authenticatable, string, error) {
			id, ok := strings.CutSuffix(email, "@desk.test")
			if u := users[id]; ok && u != nil && password == "secret" {
				return panelUser(u), "tok-" + u.ID, nil
			}
			return nil, "", errors.New("bad credentials")
		}).
		TokenValidator(func(_ *filament.Context, token string) (auth.Authenticatable, error) {
			id, _ := strings.CutPrefix(token, "tok-")
			if u := users[id]; u != nil {
				return panelUser(u), nil
			}
			return nil, errors.New("bad token")
		})

	// The support screen gets "Assigned to", the assignment history, walks
	// and the Hand over / Reassign actions.
	p.Resource(support.NewSupportResource(
		support.WithStore(tickets),
		support.WithService(svc), // its escalate buttons fire on the service the desk listens to
		support.WithExtension(d.Extension()),
	))
	// The desk screens, the support and queue subscriptions, the sweep.
	desk.Attach(ctx, p, d)

	// The shop panel is the customer side: its help chat escalates to the
	// agent desk. Cara signs in with a token (tok-cara), as the Flutter admin
	// does.
	shop := filament.NewPanel(shopID).Path("/shop").BrandName("Shop").Login().
		EnableSupport().
		EscalateTo(panelID).
		AuthValidator(func(_ *filament.Context, email, password string) (auth.Authenticatable, string, error) {
			id, ok := strings.CutSuffix(email, "@desk.test")
			if u := shopUsers[id]; ok && u != nil && password == "secret" {
				return panelUser(u), "tok-" + u.ID, nil
			}
			return nil, "", errors.New("bad credentials")
		}).
		TokenValidator(func(_ *filament.Context, token string) (auth.Authenticatable, error) {
			id, _ := strings.CutPrefix(token, "tok-")
			if u := shopUsers[id]; u != nil {
				return panelUser(u), nil
			}
			return nil, errors.New("bad token")
		})

	// One guide for both panels: it needs their screens, so it is built
	// after them. The guide has no way to add a listener later: pass the
	// desk's GuideEvent as its OnEvent so the walks show on the conversation.
	g, err := guide.New(guide.Config{
		Store:   walks,
		Support: svc,
		Screens: filament.GuideScreens(p, shop),
		CanOpen: filament.GuideCanOpen,
		OnEvent: d.GuideEvent,
	})
	if err != nil {
		return nil, err
	}
	svc.SetGuide(g)
	p.SupportGuide(g)
	shop.SupportGuide(g)

	app := golaravel.New()
	for _, panel := range []*filament.Panel{p, shop} {
		if err := panel.Register(app); err != nil {
			return nil, err
		}
	}
	app.GET("/", func(c *gcontext.Context) error { return c.Redirect(http.StatusFound, "/admin") })
	return &exampleApp{app: app, support: svc, tickets: tickets, queue: queue}, nil
}

func panelUser(u *user) *filament.PanelUser {
	return &filament.PanelUser{ID: u.ID, Login: u.ID, Name: u.Name, Email: u.ID + "@desk.test"}
}

func main() {
	db, err := sql.Open("sqlite3", "desk.db")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	a, err := newApp(ctx, db)
	if err != nil {
		log.Fatal(err)
	}
	go a.queue.Run(ctx, time.Minute) // ingest chat intakes, run the queue's jobs
	port := os.Getenv("PORT")
	if port == "" {
		port = "8098"
	}
	fmt.Println("http://localhost:" + port + "/admin  (ana@desk.test / secret)")
	log.Fatal(http.ListenAndServe(":"+port, a.app))
}
