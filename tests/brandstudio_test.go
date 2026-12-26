package tests

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/golaravel/gofilament/pkg/brandstudio"
	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/hmmdlthf/golaravel/pkg/brandkit"
	"github.com/hmmdlthf/golaravel/pkg/database"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	_ "github.com/mattn/go-sqlite3"
)

func studioStore(t *testing.T) *brandstudio.SQLStore {
	t.Helper()
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	store, err := brandstudio.NewSQLStore(db, database.SQLite, "app_")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := store.Migrate(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	return store
}

func TestBrandStudio(t *testing.T) {
	shops := map[string]brandkit.Business{
		"clay":  {Name: "Clay & Co", LegalName: "Clay & Co (Pvt) Ltd", CompanyNo: "PV 123", Phone: "011 234 5678", Color: "#9A3412"},
		"other": {Name: "Other"},
	}
	trusted := func(ctx *filament.Context) bool { return ctx.Header("X-Role") != "cashier" }
	studio, err := brandstudio.New(brandstudio.Config{
		Store:   studioStore(t),
		Account: func(ctx *filament.Context) string { return ctx.Header("X-Account") },
		Business: func(_ context.Context, account string) (brandkit.Business, error) {
			b, ok := shops[account]
			if !ok {
				return b, errors.New("no such shop")
			}
			return b, nil
		},
		SaveBusiness: func(_ *filament.Context, account string, b brandkit.Business) error { shops[account] = b; return nil },
		Seals:        brandstudio.Access{CanView: trusted, CanManage: trusted},
		UserName:     func(*filament.Context) string { return "Nimal" },
		Key:          []byte("secret"), FilesURL: "/brand-files",
	})
	if err != nil {
		t.Fatal(err)
	}
	app := golaravel.New()
	filament.NewPanel("admin").Path("/admin").Resources(studio.Seals(), studio.Papers(), studio.Details()).Register(app)

	call := func(method, path string, body any, headers ...string) (int, map[string]any) {
		t.Helper()
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, "/admin/api/resources"+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Account", "clay")
		for i := 0; i+1 < len(headers); i += 2 {
			req.Header.Set(headers[i], headers[i+1])
		}
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		out := map[string]any{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	ok := func(method, path string, body any, headers ...string) map[string]any {
		t.Helper()
		code, out := call(method, path, body, headers...)
		if code >= 300 {
			t.Fatalf("%s %s: %d %v", method, path, code, out)
		}
		return out
	}

	// a new seal needs only its kind: the rest is the usual wording
	id, _ := ok("POST", "/seals", map[string]any{"kind": "company"})["id"].(string)
	list := ok("GET", "/seals", nil)["data"].([]any)
	if len(list) != 1 {
		t.Fatalf("%d seals", len(list))
	}
	row := list[0].(map[string]any)
	if row["number"] != "Reg. No. PV 123" || row["middle"] != "Common Seal" || row["title"] != "Company seal" {
		t.Fatalf("%v", row)
	}
	if p, _ := row["preview"].(string); !strings.HasPrefix(p, "data:image/png;base64,") {
		t.Fatalf("preview %.40q", p)
	}

	// a word stamp is called by its word
	word := ok("GET", "/seals/"+ok("POST", "/seals", map[string]any{"kind": "word", "middle": "PAID"})["id"].(string), nil)
	if raw, _ := json.Marshal(word); !strings.Contains(string(raw), `"title":"PAID"`) {
		t.Errorf("the word stamp: %.300s", raw)
	}

	// problems are shown at their field
	for field, body := range map[string]map[string]any{
		"number": {"number": ""}, "size": {"size": "500"}, "color": {"color": "blue"}, "shape": {"kind": "address"},
	} {
		if code, out := call("PUT", "/seals/"+id, body); code < 400 || out["errors"] == nil || out["errors"].(map[string]any)[field] == nil {
			t.Errorf("%s: %d %v", field, code, out)
		}
	}
	// a shop without a number can't have a company seal, but a stamp
	if code, _ := call("POST", "/seals", map[string]any{"kind": "company"}, "X-Account", "other"); code < 400 {
		t.Error("a company seal without a number")
	}
	ok("POST", "/seals", map[string]any{"kind": "business"}, "X-Account", "other")

	// others: another shop, and a role that may not see seals
	if code, _ := call("GET", "/seals/"+id, nil, "X-Account", "other"); code != 404 {
		t.Errorf("another shop read the seal: %d", code)
	}
	for _, c := range [][2]string{{"GET", "/seals"}, {"GET", "/seals/" + id}, {"POST", "/seals"}, {"PUT", "/seals/" + id}, {"DELETE", "/seals/" + id}} {
		if code, out := call(c[0], c[1], map[string]any{"kind": "company"}, "X-Role", "cashier"); code != 403 && code != 404 {
			t.Errorf("a cashier: %s %s: %d %v", c[0], c[1], code, out)
		}
	}

	// papers and business details
	card, _ := ok("POST", "/business-papers", map[string]any{"kind": "card", "person": "Nimal Perera", "qr": "https://clay.example"})["id"].(string)
	sign, _ := ok("POST", "/business-papers", map[string]any{"kind": "signature", "person": "<b>Nimal"})["id"].(string)
	letter, _ := ok("POST", "/business-papers", map[string]any{"kind": "letterhead"})["id"].(string)
	ok("PUT", "/business-details/clay", map[string]any{"company_no": "PV 999"})
	if shops["clay"].CompanyNo != "PV 999" || shops["clay"].LegalName != "Clay & Co (Pvt) Ltd" {
		t.Errorf("details %+v", shops["clay"])
	}
	if code, _ := call("PUT", "/business-details/other", map[string]any{"company_no": "PV 1"}); code != 404 {
		t.Errorf("changed the details of another shop: %d", code)
	}

	// downloads: the link of a row opens a page with files
	link := func(slug, id string) string {
		t.Helper()
		raw, _ := json.Marshal(ok("GET", "/"+slug, nil))
		var all struct {
			RowMeta map[string]any `json:"row_meta"`
		}
		_ = json.Unmarshal(raw, &all)
		text := strings.ReplaceAll(string(raw), `\u0026`, "&")
		for _, part := range strings.Split(text, `"/brand-files?`)[1:] {
			if q := part[:strings.Index(part, `"`)]; strings.Contains(q, "s="+id) {
				return "/brand-files?" + q
			}
		}
		t.Fatalf("no link for %s in %.300s", id, text)
		return ""
	}
	get := func(url string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		studio.ServeHTTP(rec, httptest.NewRequest("GET", url, nil))
		return rec
	}
	seal := link("seals", id)
	if rec := get(seal); rec.Code != 200 || !strings.Contains(rec.Body.String(), "For the stamp maker") {
		t.Fatalf("page: %d %.300s", rec.Code, rec.Body)
	}
	for f, start := range map[string]string{"svg": "<svg", "pdf": "%PDF-", "png": "\x89PNG"} {
		rec := get(seal + "&f=" + f)
		if rec.Code != 200 || !strings.HasPrefix(rec.Body.String(), start) || !strings.Contains(rec.Header().Get("Content-Disposition"), "Company seal."+f) {
			t.Errorf("%s: %d %v %.20q", f, rec.Code, rec.Header(), rec.Body)
		}
	}
	for f, start := range map[string]string{"print": "%PDF-", "sheet": "%PDF-", "png": "\x89PNG"} {
		if rec := get(link("business-papers", card) + "&f=" + f); !strings.HasPrefix(rec.Body.String(), start) {
			t.Errorf("card %s: %d", f, rec.Code)
		}
	}
	if rec := get(link("business-papers", letter) + "&f=docx"); !strings.HasPrefix(rec.Body.String(), "PK") {
		t.Errorf("letterhead: %d", rec.Code)
	}
	if rec := get(link("business-papers", sign)); rec.Code != 200 || strings.Contains(rec.Body.String(), "<b>Nimal") || !strings.Contains(rec.Body.String(), "&lt;b&gt;Nimal") {
		t.Errorf("signature: %d", rec.Code)
	}
	for _, bad := range []string{strings.Replace(seal, "a=clay", "a=other", 1), strings.Replace(seal, "s="+id, "s="+card, 1), "/brand-files"} {
		if rec := get(bad); rec.Code != http.StatusForbidden {
			t.Errorf("%s: %d", bad, rec.Code)
		}
	}
	if rec := get(seal + "&f=exe"); rec.Code != 404 {
		t.Errorf("unknown file: %d", rec.Code)
	}

	// the history knows the downloads
	raw, _ := json.Marshal(ok("GET", "/seals/"+id+"/history", nil))
	if !strings.Contains(string(raw), "Downloaded: For the stamp maker (SVG)") || !strings.Contains(string(raw), "Nimal") {
		t.Errorf("history %s", raw)
	}

	ok("DELETE", "/seals/"+id, nil)
	if rec := get(seal); rec.Code != 404 {
		t.Errorf("a deleted seal: %d", rec.Code)
	}
}

func TestBrandStudioLinksExpire(t *testing.T) {
	store := studioStore(t)
	studio, err := brandstudio.New(brandstudio.Config{
		Store: store, Account: func(*filament.Context) string { return "clay" }, Key: []byte("k"), FilesURL: "/f", LinkTTL: -time.Minute,
		Business: func(context.Context, string) (brandkit.Business, error) { return brandkit.Business{Name: "Clay"}, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	app := golaravel.New()
	filament.NewPanel("admin").Path("/admin").Resources(studio.Papers()).Register(app)
	d, err := store.Save(context.Background(), brandstudio.Design{Owner: "clay", Group: brandstudio.GroupPaper, Name: "Card", Paper: brandkit.NewPaper(brandkit.Card, brandkit.Business{Name: "Clay"})}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Save(context.Background(), brandstudio.Design{Owner: "clay", Group: brandstudio.GroupPaper, Name: "Two"}, 1); !errors.Is(err, brandstudio.ErrTooMany) {
		t.Errorf("over the limit: %v", err)
	}
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, httptest.NewRequest("GET", "/admin/api/resources/business-papers", nil))
	text := strings.ReplaceAll(rec.Body.String(), `\u0026`, "&")
	_, q, found := strings.Cut(text, `"/f?`)
	if !found || !strings.Contains(q, d.ID) {
		t.Fatalf("no link in %.300s", text)
	}
	rec = httptest.NewRecorder()
	studio.ServeHTTP(rec, httptest.NewRequest("GET", "/f?"+q[:strings.Index(q, `"`)], nil))
	if rec.Code != 403 || !strings.Contains(rec.Body.String(), "expired") {
		t.Errorf("%d %.200s", rec.Code, rec.Body)
	}
}
