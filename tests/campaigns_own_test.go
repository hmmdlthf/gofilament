package tests

import (
	"context"
	"regexp"
	"strings"
	"testing"

	links "github.com/hmmdlthf/golaravel/pkg/campaigns"
	"github.com/hmmdlthf/golaravel/pkg/landing"
	"github.com/hmmdlthf/golaravel/pkg/records"

	"github.com/golaravel/gofilament/pkg/campaigns"
	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
)

// An owner chooses a look, makes a page with its own AI and publishes it; the
// people who run the app take it down.
func TestOwnPages(t *testing.T) {
	ctx := context.Background()
	c := links.New(&records.MemoryStore{})
	owner := func(ctx *filament.Context) string { _, org := orgOf(ctx); return org }
	boss := func(ctx *filament.Context) bool { r, _ := orgOf(ctx); return r == "boss" }
	s, err := campaigns.New(campaigns.Config{Campaigns: c, Owner: owner, CanEdit: boss,
		Link: func(ctx *filament.Context, code string) (string, error) { return "https://x.example.com/start", nil },
		Topics: func(*filament.Context) ([]campaigns.Topic, error) {
			return []campaigns.Topic{{ID: "shops", Name: "For shops"}}, nil
		},
		Themes:       func(*filament.Context) []landing.Theme { return landing.Themes() },
		ThemePicture: func(_ *filament.Context, id string) string { return "https://x.example.com/" + id + ".jpg" },
		Languages:    []forms.Option{{Value: "en", Label: "English"}, {Value: "si", Label: "Sinhala"}},
		PhotoDisk:    "public", PhotoDirectory: "pages",
		Front: func(ctx *filament.Context) string { return map[string]string{"org1": "www.one.example"}[owner(ctx)] },
		Look:  func(ctx *filament.Context, id string) (string, error) { return "https://x.example.com/look/" + id, nil },
		Own: &campaigns.OwnConfig{Languages: []forms.Option{{Value: "en", Label: "English"}, {Value: "ta", Label: "Tamil"}},
			Brief: func(_ *filament.Context, topic string) (landing.Brief, error) {
				return landing.Brief{Name: "Kandy Tech", What: "tills " + topic, Pictures: []landing.Picture{{Name: "till", About: "A till"}}}, nil
			}},
	})
	if err != nil {
		t.Fatal(err)
	}
	do := orgPanel(t, func(p *filament.Panel) {
		s.Screens(p)
		p.Resources(campaigns.Review(campaigns.ReviewConfig{Campaigns: c,
			Name: func(_ context.Context, owner string) string { return "Partner " + owner },
			Look: func(_ context.Context, owner, id string) (string, error) {
				return "https://x.example.com/staff/" + id, nil
			},
			CanSee: func(ctx *filament.Context) bool { r, _ := orgOf(ctx); return r == "staff" }, CanEdit: func(*filament.Context) bool { return true }}))
	})
	const me, clerk, other, staff = "boss@org1", "clerk@org1", "boss@org2", "staff@us"
	page, own, review := booksAPI+campaigns.SlugPage, booksAPI+campaigns.SlugOwn, booksAPI+campaigns.SlugReview

	// the look
	do(200, "GET", page+"/form?id=page", me, nil, "https://x.example.com/night.jpg", "Questions and answers", "front")
	if out := do(200, "GET", page+"/form?id=page", other, nil); strings.Contains(out, "front of my own website") {
		t.Error("a front page without a website")
	}
	part := func(names ...string) (out []map[string]any) {
		for _, n := range names {
			out = append(out, map[string]any{"part": n})
		}
		return
	}
	clean := part(landing.Parts()...)
	do(200, "GET", page+"/page", me, nil, "theme:clean", "lang:en", "shows:Clean")
	do(200, "PUT", page+"/page", me, map[string]any{"theme": "poster", "parts": clean, "lang": "si", "about_us": "Since 1998", "front": true,
		"points": []map[string]any{{"title": "Near you", "text": "In Kandy"}}})
	p, _ := c.Page(ctx, "org1")
	if p.Theme != "poster" || p.Parts != nil || p.Lang != "si" || p.About != "Since 1998" || !p.Front || len(p.Points) != 1 {
		t.Fatalf("saved: %+v", p)
	}
	do(200, "PUT", page+"/page", me, map[string]any{"parts": part("prices", "form", "prices")})
	if p, _ = c.Page(ctx, "org1"); strings.Join(p.Parts, " ") != "prices form" || p.Theme != "poster" || len(p.Points) != 1 {
		t.Fatalf("parts: %+v", p)
	}
	do(200, "PUT", page+"/page", other, map[string]any{"front": true})
	if p, _ = c.Page(ctx, "org2"); p.Front {
		t.Error("at the front of nothing")
	}
	do(422, "PUT", page+"/page", me, map[string]any{"theme": "x"})
	do(422, "PUT", page+"/page", me, map[string]any{"photos": []string{"pages/org2/a.jpg"}})
	do(422, "PUT", page+"/page", me, map[string]any{"photos": []string{"pages/org1/../org2/a.jpg"}})

	// the prompts and the check
	action := func(user, name string, state map[string]any, want int, words ...string) string {
		t.Helper()
		field := map[string]string{"prompts": "wish", "check": "html"}[name]
		return do(want, "POST", own+"/form/field-action?field="+field+"&action="+name, user, state, words...)
	}
	action(me, "prompts", map[string]any{"topic": "shops", "style": "Calm", "lang": "ta", "wish": "blue sky"}, 200, "Kandy Tech", "tills shops", "Tamil", "blue sky", "{{picture:till}}", "Like the ready-made page")
	action(clerk, "prompts", nil, 400)
	const good = "<!DOCTYPE html><html><head><title>T</title></head><body><h1>Hello</h1><div>{{form}}</div></body></html>"
	action(me, "check", map[string]any{"html": strings.Replace(good, "<h1>", "<script>x</script><h1>", 1)}, 200, "Please put this right", "JavaScript")
	action(me, "check", map[string]any{"html": good}, 200, "It can be used")

	do(422, "POST", own, me, map[string]any{"name": "Bad", "html": "<h1>Hi</h1><form></form>"}, "form")
	do(400, "POST", own, clerk, map[string]any{"name": "Mine", "html": good})
	do(201, "POST", own, me, map[string]any{"name": "Christmas page", "html": good})
	id := regexp.MustCompile(`\bid:([a-z0-9]{10,})`).FindStringSubmatch(do(200, "GET", own, me, nil, "total:1", "Not published", "/look/"))[1]
	if out := do(200, "GET", own+"/"+id, me, nil, "Christmas page"); strings.Contains(out, "<h1>") {
		t.Error("the whole code is on the screen")
	}
	do(400, "GET", own+"/"+id, other, nil)
	do(400, "PUT", own+"/"+id, me, map[string]any{"name": "x"})
	action(me, "prompts", nil, 200, "Change the page you have", "<h1>Hello</h1>")
	do(400, "POST", own+"/"+id+"/actions/publish", clerk, map[string]any{})
	do(400, "POST", own+"/"+id+"/actions/publish", other, map[string]any{})
	do(200, "POST", own+"/"+id+"/actions/publish", me, map[string]any{})
	do(200, "GET", own, clerk, nil, "Visitors see it")
	do(200, "GET", page, me, nil, "shows:Christmas page", "state:On")
	do(400, "DELETE", own+"/"+id, me, nil)
	do(200, "POST", page+"/page/actions/ready", me, map[string]any{})
	do(200, "GET", page, me, nil, "shows:Poster")
	do(200, "POST", own+"/"+id+"/actions/publish", me, map[string]any{})

	// the people who run the app
	do(400, "GET", review, me, nil)
	do(200, "GET", review, staff, nil, "Partner org1", "Christmas page", "Visitors see it", "/staff/"+id)
	key := review + "/org1:" + id
	do(400, "POST", key+"/actions/take_down", me, map[string]any{"reason": "x"})
	do(422, "POST", key+"/actions/take_down", staff, map[string]any{"reason": ""})
	do(200, "POST", key+"/actions/take_down", staff, map[string]any{"reason": "Not true", "stop": true})
	do(200, "GET", own+"/"+id, me, nil, "Taken down", "Not true")
	do(200, "GET", page, me, nil, "shows:Poster", "no_own:Not true")
	do(400, "POST", own+"/"+id+"/actions/publish", me, map[string]any{})
	do(200, "POST", key+"/actions/allow", staff, map[string]any{})
	do(200, "DELETE", own+"/"+id, me, nil)
}
