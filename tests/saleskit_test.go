package tests

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	"github.com/hmmdlthf/golaravel/pkg/records"
	kit "github.com/hmmdlthf/golaravel/pkg/saleskit"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/saleskit"
)

func TestSalesKitScreen(t *testing.T) {
	who := func(ctx *filament.Context) (role, org string) {
		role, org, _ = strings.Cut(ctx.User().GetAuthIdentifier(), "@")
		return
	}
	s, err := saleskit.New(saleskit.Config{Kit: kit.New(&records.MemoryStore{}),
		Owner:   func(ctx *filament.Context) string { _, org := who(ctx); return org },
		CanEdit: func(ctx *filament.Context) bool { r, _ := who(ctx); return r == "boss" },
		Ready: func(*filament.Context) ([]saleskit.Item, error) {
			return []saleskit.Item{{ID: "hello", Kind: saleskit.KindMessage, Title: "First hello", Text: "Hello from {name}!\nFrom {price}."},
				{ID: "deck", Kind: "Presentation", Title: "For shops", Text: "Have a look:", Link: "https://example.com/p/shops"},
				{ID: "hello-es", Kind: saleskit.KindMessage, Title: "First hello", Text: "¡Hola! Soy {name}.", Language: "Español"}}, nil
		},
		Languages: []string{"Español"},
		Values: func(ctx *filament.Context) (map[string]string, error) {
			_, org := who(ctx)
			return map[string]string{"name": "Team " + org, "price": ""}, nil
		},
		Placeholders: []saleskit.Placeholder{{Name: "name", Means: "your name"}, {Name: "price", Means: "your lowest price"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	p := filament.NewPanel("admin").Path("/admin").Login().
		TokenValidator(func(_ *filament.Context, token string) (auth.Authenticatable, error) {
			if token == "" {
				return nil, errors.New("bad token")
			}
			return &filament.PanelUser{ID: token, Login: token}, nil
		})
	s.Screens(p)
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	do := func(want int, method, path, user string, body any, words ...string) string {
		t.Helper()
		code, out := relDo(t, app, method, path, user, body)
		got := fmt.Sprint(out)
		if code != want {
			t.Fatalf("%s %s as %s: %d %v", method, path, user, code, got)
		}
		for _, w := range words {
			if !strings.Contains(got, w) {
				t.Fatalf("%s %s as %s: no %q in %v", method, path, user, w, got)
			}
		}
		return got
	}
	const boss, clerk, other = "boss@org1", "clerk@org1", "boss@org2"
	path := booksAPI + saleskit.Slug

	// a line without a value is left out, and the link is in what is shared
	list := do(200, "GET", path, clerk, nil, "Hello from Team org1!", "Have a look:\nhttps://example.com/p/shops",
		"https://wa.me/?text=Hello%20from%20Team%20org1%21")
	if strings.Contains(list, "share:Hello from Team org1!\nFrom") {
		t.Errorf("an empty price is sent: %s", list)
	}
	if out := do(200, "GET", path+"?filter_show=messages", clerk, nil); strings.Contains(out, "For shops") {
		t.Errorf("messages have %s", out)
	}
	if out := do(200, "GET", path+"?filter_show=material", clerk, nil); strings.Contains(out, "First hello") {
		t.Errorf("material has %s", out)
	}

	// another language has a tab of its own
	if strings.Contains(list, "Hola") {
		t.Errorf("the usual tab has another language: %s", list)
	}
	if out := do(200, "GET", path+"?filter_language="+url.QueryEscape("Español"), clerk, nil, "¡Hola! Soy Team org1."); strings.Contains(out, "Hello from") {
		t.Errorf("the tab of a language has %s", out)
	}
	do(200, "POST", path+"/hello-es/actions/copy", boss, map[string]any{})
	do(200, "GET", path, boss, nil, "First hello (Español) (mine)")

	// own messages
	mine := map[string]any{"title": "Price", "text": "Ayubowan, {name} here"}
	if code, _ := relDo(t, app, "POST", path, clerk, mine); code != 403 {
		t.Errorf("a clerk writes: %d", code)
	}
	do(422, "POST", path, boss, map[string]any{"title": "Price", "text": "See {lnik}"}, "{lnik} can't be filled in. You can use: {name} is your name, {price} is your lowest price.")
	out := do(201, "POST", path, boss, mine)
	id := regexp.MustCompile(`own-[a-z0-9]+`).FindString(out + do(200, "GET", path, boss, nil, "Ayubowan, Team org1 here"))
	if id == "" {
		t.Fatal("no id")
	}
	if out := do(200, "GET", path, other, nil); strings.Contains(out, "Ayubowan") {
		t.Error("another owner sees it")
	}
	do(404, "PUT", path+"/"+id, other, mine)
	do(200, "PUT", path+"/"+id, boss, map[string]any{"title": "Price", "text": "Vanakkam, {name}"})
	do(200, "GET", path+"/"+id, clerk, nil, "Vanakkam, Team org1")

	// a ready one is copied, never changed
	if code, _ := relDo(t, app, "PUT", path+"/hello", boss, mine); code < 400 {
		t.Errorf("a ready message was changed: %d", code)
	}
	if code, _ := relDo(t, app, "DELETE", path+"/hello", boss, nil); code < 400 {
		t.Errorf("a ready message was deleted: %d", code)
	}
	do(200, "POST", path+"/hello/actions/copy", boss, map[string]any{})
	do(200, "GET", path, boss, nil, "First hello (mine)")
	if code, _ := relDo(t, app, "POST", path+"/hello/actions/copy", clerk, map[string]any{}); code < 400 {
		t.Errorf("a clerk copies: %d", code)
	}
	if code, _ := relDo(t, app, "DELETE", path+"/"+id, boss, nil); code >= 300 {
		t.Errorf("deleting: %d", code)
	}
	if out := do(200, "GET", path, boss, nil); strings.Contains(out, "Vanakkam") {
		t.Error("still there after deleting")
	}
}
