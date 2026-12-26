package tests

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/auth"
	links "github.com/hmmdlthf/golaravel/pkg/campaigns"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	talks "github.com/hmmdlthf/golaravel/pkg/leads"
	"github.com/hmmdlthf/golaravel/pkg/records"

	"github.com/golaravel/gofilament/pkg/campaigns"
	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/leads"
)

func orgPanel(t *testing.T, add func(p *filament.Panel)) func(want int, method, path, user string, body any, words ...string) string {
	t.Helper()
	p := filament.NewPanel("admin").Path("/admin").Login().
		TokenValidator(func(_ *filament.Context, token string) (auth.Authenticatable, error) {
			if token == "" {
				return nil, errors.New("bad token")
			}
			return &filament.PanelUser{ID: token, Login: token}, nil
		})
	add(p)
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	return func(want int, method, path, user string, body any, words ...string) string {
		t.Helper()
		code, out := relDo(t, app, method, path, user, body)
		if code != want && !(want == 400 && code > 400) { // 400: refused
			t.Fatalf("%s %s as %s: %d %v", method, path, user, code, out)
		}
		for _, w := range words {
			if !strings.Contains(fmt.Sprint(out), w) {
				t.Fatalf("%s %s as %s: no %q in %v", method, path, user, w, out)
			}
		}
		return fmt.Sprint(out)
	}
}

func orgOf(ctx *filament.Context) (role, org string) {
	role, org, _ = strings.Cut(ctx.User().GetAuthIdentifier(), "@")
	return
}

func TestCampaignScreens(t *testing.T) {
	c := links.New(&records.MemoryStore{})
	var id string
	s, err := campaigns.New(campaigns.Config{Campaigns: c,
		Owner:   func(ctx *filament.Context) string { _, org := orgOf(ctx); return org },
		CanEdit: func(ctx *filament.Context) bool { r, _ := orgOf(ctx); return r == "boss" },
		Link: func(ctx *filament.Context, code string) (string, error) {
			_, org := orgOf(ctx)
			return strings.TrimSuffix("https://"+org+".example.com/start/"+code, "/"), nil
		},
		Topics: func(*filament.Context) ([]campaigns.Topic, error) {
			return []campaigns.Topic{{ID: "shops", Name: "For shops"}}, nil
		},
		Currency: func(*filament.Context) string { return "LKR" },
		Results: func(*filament.Context) (map[string]campaigns.Result, error) {
			return map[string]campaigns.Result{id: {Leads: 4, Customers: 1}}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	do := orgPanel(t, s.Screens)
	const boss, clerk, other = "boss@org1", "clerk@org1", "boss@org2"
	path, page := booksAPI+campaigns.Slug, booksAPI+campaigns.SlugPage

	do(422, "POST", path, boss, map[string]any{"name": "", "where": "Facebook", "topic": "shops"})
	do(422, "POST", path, boss, map[string]any{"name": "A", "where": "Facebook", "topic": "banks"})
	do(400, "POST", path, clerk, map[string]any{"name": "A", "where": "Facebook", "topic": "shops"})
	do(201, "POST", path, boss, map[string]any{"name": "Christmas post", "where": "Facebook", "topic": "shops", "cost": 6000})
	list, _ := c.List(context.Background(), "org1")
	id = list[0].ID
	for range 3 {
		if err := c.Count(context.Background(), "org1", id, links.Opened); err != nil {
			t.Fatal(err)
		}
	}
	do(200, "GET", path, clerk, nil, "https://org1.example.com/start/christmas-post", "opened:3", "leads:4", "customers:1", "LKR 6,000.00", "each:LKR 1,500.00")
	do(200, "GET", path, other, nil, "total:0")
	do(200, "GET", path+"/"+id, clerk, nil, "data:image/png;base64", "For shops")
	do(400, "GET", path+"/"+id, other, nil)
	do(400, "POST", path+"/"+id+"/actions/end", clerk, map[string]any{})
	do(200, "POST", path+"/"+id+"/actions/end", boss, map[string]any{})
	do(200, "GET", path, boss, nil, "state:Ended")
	do(200, "PUT", path+"/"+id, boss, map[string]any{"name": "New year post"})
	do(200, "GET", path, boss, nil, "New year post", "/christmas-post", "LKR 6,000.00")

	do(200, "GET", page, clerk, nil, "state:On", "https://org1.example.com/start ") // on with the first campaign
	do(400, "PUT", page+"/page", clerk, map[string]any{"on": true})
	do(422, "PUT", page+"/page", boss, map[string]any{"on": true, "topic": "banks"})
	do(200, "PUT", page+"/page", boss, map[string]any{"on": true, "topic": "shops", "headline": "Tills in Kandy", "prices": false})
	do(200, "GET", page+"/page", boss, nil, "state:On", "Tills in Kandy", "prices:false")
	do(200, "GET", page, other, nil, "state:Off")
	do(400, "DELETE", path+"/"+id, clerk, nil)
	do(200, "DELETE", path+"/"+id, boss, nil)
}

func TestLeadMessages(t *testing.T) {
	now := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	l, err := talks.New(talks.Options{Store: &talks.MemoryStore{}, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	s, err := leads.New(leads.Config{Leads: l, CountryCode: "94",
		Owner:   func(ctx *filament.Context) string { _, org := orgOf(ctx); return org },
		SeesAll: func(ctx *filament.Context) bool { r, _ := orgOf(ctx); return r == "boss" },
		CanEdit: func(ctx *filament.Context) bool { r, _ := orgOf(ctx); return r != "clerk" },
		Messages: &leads.MessagesConfig{Ready: func(*filament.Context) ([]leads.Text, error) {
			return []leads.Text{{Title: "First hello", Text: "Hello {customer}!"}}, nil
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	do := orgPanel(t, s.Screens)
	ctx := context.Background()
	add := func(x talks.Lead) {
		t.Helper()
		if _, err := l.Add(ctx, "org1", x, ""); err != nil {
			t.Fatal(err)
		}
	}
	add(talks.Lead{Name: "Lanka Hardware", Contact: "Mr Silva", Phone: "077 123 4567", Business: "Hardware", UserID: "nimal@org1"})
	add(talks.Lead{Name: "Green Pharmacy", Email: "green@example.com"})
	add(talks.Lead{Name: "Cafe", Email: "cafe@example.com", Stage: "contacted"})
	const boss, clerk, nimal, other = "boss@org1", "clerk@org1", "nimal@org1", "boss@org2"
	path := booksAPI + leads.MessagesSlug

	hello := map[string]any{"subject": "Hello", "text": "Hello {customer}!", "stages": []string{"new"}}
	do(400, "POST", path, clerk, hello)
	do(422, "POST", path, other, hello)
	do(422, "POST", path, boss, map[string]any{"subject": "Hello", "text": "Hi", "stages": []string{}})
	do(201, "POST", path, boss, hello)
	do(200, "GET", path, boss, nil, "total:2", "Goes out soon", "https://wa.me/94771234567?text=Hello%20Mr%20Silva%21")
	do(200, "GET", path, nimal, nil, "total:1", "Lanka Hardware") // only the leads they look after
	do(200, "GET", path, other, nil, "total:0")

	id := regexp.MustCompile(`\bid:([^\s\]]+)`)
	row := func(q string) string {
		t.Helper()
		return path + "/" + id.FindStringSubmatch(do(200, "GET", path+"?search="+q, boss, nil, "total:1"))[1]
	}
	do(400, "POST", row("lanka")+"/actions/stop", nimal, map[string]any{})
	do(400, "POST", row("green")+"/actions/withhold", nimal, map[string]any{})
	do(400, "POST", row("lanka")+"/actions/handed", other, map[string]any{})
	do(200, "POST", row("lanka")+"/actions/handed", nimal, map[string]any{})
	do(200, "GET", path+"?filter_show=sent", boss, nil, "total:1", "Lanka Hardware")
	do(200, "POST", row("green")+"/actions/stop", boss, map[string]any{})
	do(200, "GET", row("green"), boss, nil, "Not sent")
	now = now.Add(time.Hour)
	if n, err := l.Deliver(ctx, "org1", 10, func(context.Context, *talks.Mailing, *talks.Lead) error { return nil }); n != 0 || err != nil {
		t.Fatalf("stopped, but %d went out: %v", n, err)
	}
}
