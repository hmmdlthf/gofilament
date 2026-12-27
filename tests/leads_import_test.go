package tests

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	talks "github.com/hmmdlthf/golaravel/pkg/leads"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/leads"
)

// A list from a spreadsheet becomes leads, but nobody twice.
func TestLeadsImport(t *testing.T) {
	l, err := talks.New(talks.Options{Store: &talks.MemoryStore{}})
	if err != nil {
		t.Fatal(err)
	}
	user := "boss"
	s, err := leads.New(leads.Config{Leads: l, CountryCode: "94", Owner: func(*filament.Context) string { return "org" },
		CanEdit: func(ctx *filament.Context) bool { return user != "clerk" },
		SeesAll: func(ctx *filament.Context) bool { return user != "nimal" },
		Users:   func(*filament.Context) ([]leads.User, error) { return []leads.User{{ID: "nimal", Name: "Nimal"}}, nil }})
	if err != nil {
		t.Fatal(err)
	}
	p := filament.NewPanel("admin").Path("/admin").
		TokenValidator(func(*filament.Context, string) (auth.Authenticatable, error) {
			return &filament.PanelUser{ID: user, Login: user}, nil
		})
	s.Screens(p)
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := l.Add(ctx, "org", talks.Lead{Name: "Old Shop", Phone: "077 123 4567"}, ""); err != nil {
		t.Fatal(err)
	}
	const file = `Shop Name,Contact Person,Mobile No,Town,Type of business,Remarks,Assigned to,Stage
Kandy Mart,Mr Perera,712345678,Kandy,Grocery,Closed on Mondays,Nimal,contacted
,Ms Silva,0711111111,Galle,,,,
Old Shop again,,+94 77 123 4567,,,,,
Kandy Mart 2,,0712345678,,,,,
,,,Matara,,,,
`
	load := func(fields map[string]string) (int, string) {
		body, ct := multipartFile("l.csv", []byte(file), fields)
		out := send(app, "POST", "/admin/api/resources/leads/import", ct, body)
		return out.Code, out.Body.String()
	}
	code, out := load(map[string]string{"dry_run": "1"})
	var pv filament.ImportPreview
	_ = json.Unmarshal([]byte(out), &pv)
	if code != 200 || pv.Valid != 2 || pv.Invalid != 3 || !strings.Contains(out, "Old Shop is on your list with this phone") || !strings.Contains(out, "in this file already") {
		t.Fatalf("preview: %d %s", code, out)
	}
	if list, _ := l.List(ctx, "org"); len(list) != 1 {
		t.Fatal("the preview saved")
	}
	if code, out = load(nil); code != 200 || !strings.Contains(out, `"imported":2`) {
		t.Fatalf("import: %d %s", code, out)
	}
	list, _ := l.List(ctx, "org")
	got := map[string]*talks.Lead{}
	for _, x := range list {
		got[x.Name] = x
	}
	m := got["Kandy Mart"]
	if len(list) != 3 || m == nil || m.Phone != "0712345678" || m.Contact != "Mr Perera" || m.Place != "Kandy" || m.Business != "Grocery" ||
		m.UserID != "nimal" || m.Stage != "contacted" || m.Source != "From a list" || m.Log[len(m.Log)-2].Text != "Closed on Mondays" {
		t.Fatalf("lead: %+v", m)
	}
	if got["Ms Silva"] == nil || got["Ms Silva"].Stage != talks.StageNew {
		t.Fatalf("someone with only a contact: %+v", got)
	}
	// again: everyone is there already
	if _, out = load(nil); !strings.Contains(out, `"imported":0`) {
		t.Fatalf("again: %s", out)
	}
	if user = "clerk"; true {
		if code, out = load(nil); code != 403 {
			t.Fatalf("clerk: %d %s", code, out)
		}
	}
}
