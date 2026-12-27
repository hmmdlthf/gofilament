package tests

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/auth"
	things "github.com/hmmdlthf/golaravel/pkg/devices"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"

	"github.com/golaravel/gofilament/pkg/devices"
	"github.com/golaravel/gofilament/pkg/filament"
)

// The boss writes devices, the clerk only looks, and the helper sees the
// stock and what Kade Mart has.
func TestDevicesScreens(t *testing.T) {
	now := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	engine, err := things.New(things.Options{Store: &things.MemoryStore{}, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	who := func(ctx *filament.Context) (role, org string) {
		role, org, _ = strings.Cut(ctx.User().GetAuthIdentifier(), "@")
		return
	}
	s, err := devices.New(devices.Config{Devices: engine,
		Owner:   func(ctx *filament.Context) string { _, org := who(ctx); return org },
		CanSee:  func(ctx *filament.Context) bool { r, _ := who(ctx); return r != "nobody" },
		CanEdit: func(ctx *filament.Context) bool { r, _ := who(ctx); return r == "boss" },
		Customers: func(*filament.Context) ([]things.Holder, error) {
			return []things.Holder{{ID: "7", Name: "Kade Mart"}, {ID: "8", Name: "City Books"}}, nil
		},
		Shows: func(ctx *filament.Context) func(*things.Device) bool {
			r, _ := who(ctx)
			return func(x *things.Device) bool { return r != "helper" || x.Holder == nil || x.Holder.ID == "7" }
		}})
	if err != nil {
		t.Fatal(err)
	}
	p := filament.NewPanel("admin").Path("/admin").Login().TokenValidator(func(_ *filament.Context, token string) (auth.Authenticatable, error) {
		if token == "" {
			return nil, errors.New("bad token")
		}
		return &filament.PanelUser{ID: token, Login: token}, nil
	})
	s.Screens(p)
	p.Widgets(s.Widget())
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	var h http.Handler = app
	do := func(want int, method, path, user string, body any) string {
		t.Helper()
		code, out := relDo(t, h, method, path, user, body)
		if code != want {
			t.Fatalf("%s %s as %s: %d %v", method, path, user, code, out)
		}
		return fmt.Sprint(out)
	}
	has := func(body string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(body, w) {
				t.Fatalf("no %q in %s", w, body)
			}
		}
	}
	const boss, clerk, helper = "boss@org1", "clerk@org1", "helper@org1"
	list, models := booksAPI+devices.SlugDevices, booksAPI+devices.SlugModels
	id := regexp.MustCompile(`\bid:([^\s\]]+)`)
	find := func(search string) string {
		t.Helper()
		m := id.FindStringSubmatch(do(200, "GET", list+"?search="+search, boss, nil))
		if m == nil {
			t.Fatal("no device ", search)
		}
		return list + "/" + m[1]
	}

	printers := map[string]any{"kind": "Receipt printer", "model": "Epson TM-T82", "serials": "X1\nX2\r\nX3\n", "supplier": "Printer House", "bought": "2026-12-01"}
	do(403, "POST", list, clerk, printers)
	do(201, "POST", list, boss, printers)
	has(do(422, "POST", list, boss, printers), "serials", "X1 is on your list")
	has(do(422, "POST", list, boss, map[string]any{"kind": "Till", "model": "Sunmi", "count": "1.5"}), "count")
	do(201, "POST", list, boss, map[string]any{"kind": "Till", "model": "Sunmi", "count": 2})
	has(do(200, "GET", models, clerk, nil), "model:Epson TM-T82", "stock:3", "stock:2")

	// sold, with a warranty
	x1, x2, x3 := find("X1"), find("X2"), find("X3")
	do(422, "POST", x1+"/actions/give", clerk, map[string]any{"holder": "Me", "deal": "sold", "day": "2026-12-28"})
	form := do(200, "GET", x1+"/actions/give/form", boss, nil)
	has(form, "Kade Mart", "default:12", "2026-12-28")
	has(do(422, "POST", x1+"/actions/give", boss, map[string]any{"deal": "sold", "day": "2026-12-28"}), "holder")
	has(do(422, "POST", x1+"/actions/give", boss, map[string]any{"customer": "7", "holder": "Me", "deal": "sold", "day": "2026-12-28"}), "not both")
	has(do(200, "POST", x1+"/actions/give", boss, map[string]any{"customer": "7", "deal": "sold", "months": 1, "day": "2026-12-28"}), "until 2027-01-27")
	do(200, "POST", x2+"/actions/give", boss, map[string]any{"customer": "8", "deal": "lent", "months": 12, "day": "2026-12-28"})
	has(do(200, "GET", x2, boss, nil), "state:Lent", "Lent to City Books")
	do(422, "POST", x1+"/actions/give", boss, map[string]any{"customer": "8", "deal": "sold", "day": "2026-12-28"})
	has(do(409, "DELETE", x1, boss, nil), "Take it back first")

	// each sees theirs
	do(404, "GET", x2, helper, nil)
	if out := do(200, "GET", list, helper, nil); strings.Contains(out, "City Books") || !strings.Contains(out, "Kade Mart") {
		t.Error("the helper sees", out)
	}
	do(404, "GET", x1, "boss@org2", nil)
	do(403, "GET", list, "nobody@org1", nil)

	// repaired and back at its customer
	do(200, "POST", x1+"/actions/repair", boss, map[string]any{"day": "2026-12-28", "note": "Paper jams"})
	has(do(200, "GET", list+"?filter_show=repair", boss, nil), "X1", "total:1")
	do(200, "POST", x1+"/actions/repaired", boss, map[string]any{"day": "2026-12-28"})
	has(do(200, "GET", list+"?filter_show=ending", boss, nil), "X1", "total:1")
	has(do(200, "GET", "/admin/api/widgets", boss, nil), "Warranties that end soon", "Kade Mart")
	if out := do(200, "GET", "/admin/api/widgets", "boss@org2", nil); strings.Contains(out, "Warranties") {
		t.Error("org2 has no warranties", out)
	}
	do(200, "POST", x1+"/actions/warranty", boss, map[string]any{"warranty": "2027-12-27"})
	has(do(200, "GET", x1, boss, nil), "Until 2027-12-27", "Paper jams", "Repaired, back at Kade Mart")

	do(200, "PUT", x3, boss, map[string]any{"kind": "Receipt printer", "model": "Epson TM-T82", "serials": "X9"})
	has(do(422, "PUT", x3, boss, map[string]any{"kind": "Receipt printer", "model": "Epson TM-T82", "serials": "X9\nX8"}), "one serial number")
	has(do(200, "GET", x3, boss, nil), "X9", "Printer House")
	do(200, "POST", x3+"/actions/gone", boss, map[string]any{"day": "2026-12-28", "note": "Stolen"})
	has(do(200, "GET", list+"?filter_show=gone", boss, nil), "X9", "total:1")
	if out := do(200, "GET", list, boss, nil); strings.Contains(out, "X9") {
		t.Error("what is gone is still on the list")
	}
	do(200, "POST", x2+"/actions/take_back", boss, map[string]any{"day": "2026-12-28"})
	do(200, "DELETE", x2, boss, nil)
}
