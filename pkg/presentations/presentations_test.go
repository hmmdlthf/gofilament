package presentations

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

func loadTestdata(t *testing.T) *Library {
	t.Helper()
	lib, err := Load(os.DirFS("testdata/decks"))
	if err != nil {
		t.Fatal(err)
	}
	return lib
}

func TestLoadTakesSlugFromFileName(t *testing.T) {
	lib := loadTestdata(t)
	d, ok := lib.Deck("every-slide")
	if !ok {
		t.Fatalf("deck not found; have %v", lib.Decks())
	}
	if len(d.Slides) != len(SlideTypes) {
		t.Errorf("reference deck has %d slides, want one per type (%d)", len(d.Slides), len(SlideTypes))
	}
	seen := map[string]bool{}
	for _, s := range d.Slides {
		seen[s.Type] = true
	}
	for _, typ := range SlideTypes {
		if !seen[typ] {
			t.Errorf("reference deck does not use slide type %q", typ)
		}
	}
}

func TestParseReportsWhereTheJSONIsWrong(t *testing.T) {
	cases := []struct {
		name, json string
		want       []string
	}{
		{"syntax", "{\n  \"title\": \"x\",\n  \"slides\": [}\n", []string{"bad.json", "line 3"}},
		{"unknown field", `{"title":"x","slides":[{"type":"title","title":"a","subtitel":"b"}]}`, []string{`unknown field "subtitel"`}},
		{"wrong type", `{"title":"x","slides":[{"type":"stats","title":"a","items":[{"title":"n","value":"12"}]}]}`, []string{"value", "float64"}},
		{"empty", ``, []string{"empty"}},
		{"cut off", `{"title":"x","slides":[`, []string{"ends in the middle"}},
		{"two values", `{"title":"x","slides":[{"type":"title","title":"a"}]} {}`, []string{"more than one JSON value"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse("bad.json", []byte(c.json))
			if err == nil {
				t.Fatal("no error")
			}
			for _, w := range c.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not mention %q", err, w)
				}
			}
		})
	}
}

func TestValidateNamesEveryProblem(t *testing.T) {
	d := &Deck{Slug: "Bad Slug", Theme: Theme{Brand: "red;}", Mode: "dim"}, Slides: []Slide{
		{Type: "stats", Title: "x", Items: []Item{{Title: "no value"}}},
		{Type: "steps", Title: "x", Items: []Item{{Title: "only one"}}},
		{Type: "chart"},
		{Type: "cta", Title: "x", Actions: []Action{{Label: "Go", URL: "javascript:alert(1)"}}},
		{Type: "screenshot", Title: "x", Image: &Image{Src: "../secret.png"}},
		{Type: "features", Title: "x", Items: []Item{{Title: "a", Icon: "rocket"}}},
		{Type: "before_after", Title: "x"},
		{Type: "title", Title: "a", ID: "dup"},
		{Type: "title", Title: "b", ID: "dup"},
	}}
	err := d.Validate()
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("got %v, want a ValidationError", err)
	}
	msg := err.Error()
	for _, want := range []string{
		`slug "Bad Slug"`, "title is required", "theme.brand", "theme.mode",
		"slides[0] (stats): items[0].value is required",
		"slides[1] (steps): items: needs 2 to 8, has 1",
		`slides[2] (chart): type "chart" is not one of`,
		"slides[3] (cta): actions[0].url",
		"slides[4] (screenshot): image.src", "slides[4] (screenshot): image.alt is required",
		`items[0].icon "rocket"`,
		"slides[6] (before_after): before is required",
		`slides[8] (title): id "dup" is used by another slide`,
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("missing %q in\n%s", want, msg)
		}
	}
}

func TestLoadJoinsProblemsAndRefusesDuplicateSlugs(t *testing.T) {
	fsys := fstest.MapFS{
		"a.json":   {Data: []byte(`{"slug":"same","title":"A","slides":[{"type":"title","title":"a"}]}`)},
		"b.json":   {Data: []byte(`{"slug":"same","title":"B","slides":[{"type":"title","title":"b"}]}`)},
		"c.json":   {Data: []byte(`{"title":"C","slides":[]}`)},
		"notes.md": {Data: []byte(`not a deck`)},
	}
	_, err := Load(fsys)
	if err == nil {
		t.Fatal("no error")
	}
	for _, want := range []string{`b.json: slug "same" is used by another deck`, "c.json", "at least one slide"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in %v", want, err)
		}
	}
}

func TestRenderDrawsEverySlideAndEscapes(t *testing.T) {
	d := &Deck{Slug: "x", Title: `Deck <b>`, Theme: Theme{Name: `A&B`}, Slides: []Slide{
		{Type: "title", Title: "Hello *world* <script>alert(1)</script>", Notes: "say <hi>"},
		{Type: "stats", Title: "n", Items: []Item{{Title: "t", Value: ptr(1234567.891), Decimals: 2, Prefix: "LKR ", Suffix: "+"}}},
	}}
	page, err := Render(d, RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	out := string(page)
	for _, bad := range []string{"<script>alert", "<b>"} {
		if strings.Contains(out, bad) {
			t.Errorf("rendered %q unescaped", bad)
		}
	}
	for _, want := range []string{
		"Hello <em>world</em>", "&lt;script&gt;", `class="notes">say &lt;hi&gt;`,
		"<small>LKR </small><span data-to=\"1234567.891\" data-dec=\"2\">1,234,567.89</span><small>&#43;</small>", `data-dec="2"`,
		"--brand:#0f9d6b", "mode-dark", "A&amp;B", "1 / 2",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("page is missing %q", want)
		}
	}
	if !strings.Contains(out, "<script>(function") || !strings.Contains(out, ".slide{") {
		t.Error("the page should carry its own script and styles")
	}
	if strings.Contains(out, "src=\"http") || strings.Contains(out, "href=\"http") && strings.Contains(out, "stylesheet") {
		t.Error("the page should load nothing from elsewhere")
	}
}

func TestNotesLinksCanBeCopied(t *testing.T) {
	page, err := Render(&Deck{Slug: "x", Title: "x", Slides: []Slide{{Type: "title", Title: "x", Notes: "Live: /app/students/view?id=1"}}}, RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// deck.js turns the link into a row with a button in the presenter view.
	for _, want := range []string{`class="notes">Live: /app/students/view?id=1`, "Copy link", ".pr-link{", "navigator.clipboard"} {
		if !strings.Contains(string(page), want) {
			t.Errorf("page is missing %q", want)
		}
	}
}

func TestRenderEverySlideType(t *testing.T) {
	d, _ := loadTestdata(t).Deck("every-slide")
	page, err := Render(d, RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	out := string(page)
	for _, typ := range SlideTypes {
		if !strings.Contains(out, `class="slide t-`+typ) {
			t.Errorf("no %s slide in the page", typ)
		}
	}
	for _, want := range []string{
		`class="pains"`, `class="side before`, `class="count"><span data-to="12000"`, `class="steps n3"`, `class="features n4"`,
		`src="assets/screen.png"`, `class="quote r"`, `class="card plan r featured"`, "bg-brand",
		"mailto:sales@example.com", `href="tel:`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("page is missing %q", want)
		}
	}
}

func TestBrandingOverridesTheTheme(t *testing.T) {
	d, _ := loadTestdata(t).Deck("every-slide")
	page, err := Render(d, RenderOptions{Branding: &Branding{Name: "Reseller Ltd", Brand: "#ff0000", Accent: "javascript:x", Contact: &Contact{Name: "Kasun", Email: "kasun@reseller.example"}}})
	if err != nil {
		t.Fatal(err)
	}
	out := string(page)
	for _, want := range []string{"Reseller Ltd", "--brand:#ff0000;--accent:#22d3ee", "kasun@reseller.example"} {
		if !strings.Contains(out, want) {
			t.Errorf("page is missing %q", want)
		}
	}
	if strings.Contains(out, "Example Co") || strings.Contains(out, "sales@example.com\">") {
		t.Error("the deck's own brand and contact should be replaced")
	}
}

func TestRefGoesIntoActionLinks(t *testing.T) {
	cases := map[string]string{
		"https://example.com/demo":          "https://example.com/demo?ref=AFF-7",
		"https://example.com/demo?ref=keep": "https://example.com/demo?ref=keep",
		"/signup?plan=a":                    "/signup?plan=a&ref=AFF-7",
		"mailto:a@b.c?subject=Demo%20{ref}": "mailto:a@b.c?subject=Demo%20AFF-7",
		"tel:+94110000000":                  "tel:+94110000000",
		"#5":                                "#5",
	}
	for in, want := range cases {
		if got := withRef(in, "AFF-7", "ref"); got != want {
			t.Errorf("withRef(%q) = %q, want %q", in, got, want)
		}
	}
	if got := withRef("mailto:a@b.c?subject={ref}", "", "ref"); got != "mailto:a@b.c?subject=" {
		t.Errorf("an empty ref should drop the placeholder, got %q", got)
	}
	if _, err := Render(&Deck{Slug: "x", Title: "x", Slides: []Slide{{Type: "title", Title: "x"}}}, RenderOptions{Ref: `"><script>`}); err == nil {
		t.Error("a ref links cannot carry should be refused")
	}
}

func TestHandler(t *testing.T) {
	lib := loadTestdata(t)
	var branded string
	h := Handler(lib, "/p", Options{Brand: func(r *http.Request, d *Deck) *Branding {
		branded = d.Slug
		return nil
	}})
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w
	}

	w := get("/p/every-slide?ref=AFF-7")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "https://example.com/start?ref=AFF-7") {
		t.Errorf("deck: %d, ref not carried into links", w.Code)
	}
	if branded != "every-slide" {
		t.Error("the Brand hook was not asked")
	}
	if csp := w.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'none'") {
		t.Errorf("CSP = %q", csp)
	}
	if w := get(`/p/every-slide?ref="><x`); w.Code != 200 || strings.Contains(w.Body.String(), `"><x`) {
		t.Error("a bad ref should be ignored, not echoed")
	}
	if w := get("/p/every-slide/assets/screen.png"); w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
		t.Errorf("asset: %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	for _, p := range []string{"/p/missing", "/p/every-slide/assets/../every-slide.json", "/p/every-slide/other", "/p", "/elsewhere"} {
		if w := get(p); w.Code != 404 {
			t.Errorf("%s: %d, want 404", p, w.Code)
		}
	}
	if w := get("/p/every-slide/"); w.Code != 301 || w.Header().Get("Location") != "/p/every-slide" {
		t.Errorf("trailing slash: %d %s", w.Code, w.Header().Get("Location"))
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/p/every-slide", nil))
	if w.Code != 405 {
		t.Errorf("POST: %d", w.Code)
	}

	idx := Handler(lib, "/p", Options{Index: true})
	w = httptest.NewRecorder()
	idx.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/p", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `href="/p/every-slide"`) {
		t.Errorf("index: %d", w.Code)
	}
}

func TestLinks(t *testing.T) {
	links := loadTestdata(t).Links("https://sales.example.com/", "/p/")
	if len(links) != 1 || links[0].URL != "https://sales.example.com/p/every-slide" || links[0].Product != "Example" {
		t.Errorf("links = %+v", links)
	}
}

func ptr(f float64) *float64 { return &f }

func TestHeadCarriesIconCanonicalAndPreview(t *testing.T) {
	lib := loadTestdata(t)
	d, _ := lib.Deck("every-slide")
	d.Image = "preview.png"
	page, err := Render(d, RenderOptions{URL: "https://decks.example/p/every-slide", Robots: "noindex"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<link rel="canonical" href="https://decks.example/p/every-slide">`,
		`<meta property="og:url" content="https://decks.example/p/every-slide">`,
		`<meta property="og:image" content="https://decks.example/p/every-slide/assets/preview.png">`,
		`<meta name="twitter:card" content="summary_large_image">`,
		`<meta name="robots" content="noindex">`,
		`<link rel="icon" type="image/svg+xml" href="data:image/svg&#43;xml,`,
	} {
		if !strings.Contains(string(page), want) {
			t.Errorf("head is missing %s", want)
		}
	}
	// Without an address nothing absolute can be promised.
	page, _ = Render(d, RenderOptions{})
	for _, bad := range []string{"canonical", "og:url", "og:image", `name="robots"`} {
		if strings.Contains(string(page), bad) {
			t.Errorf("head has %s without a URL", bad)
		}
	}
}

func TestHandlerKeepsUnlistedDecksOutOfSearch(t *testing.T) {
	lib := loadTestdata(t)
	get := func(o Options) string {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/p/every-slide", nil)
		r.Host = "decks.example"
		r.Header.Set("X-Forwarded-Proto", "https")
		Handler(lib, "/p", o).ServeHTTP(w, r)
		return w.Body.String()
	}
	body := get(Options{})
	if !strings.Contains(body, `<meta name="robots" content="noindex">`) || !strings.Contains(body, `href="https://decks.example/p/every-slide"`) {
		t.Error("an unlisted deck should be noindex with an https canonical")
	}
	if strings.Contains(get(Options{Index: true}), `name="robots"`) {
		t.Error("a listed deck should not be noindex")
	}
}

// A big figure has to fit its card: the page tells the stylesheet how wide the
// longest one on the slide is, and long ones get the wider layout.
func TestStatsSayHowWideTheirFiguresAre(t *testing.T) {
	render := func(items ...Item) string {
		t.Helper()
		page, err := Render(&Deck{Slug: "x", Title: "x", Slides: []Slide{{Type: "stats", Title: "n", Items: items}}}, RenderOptions{})
		if err != nil {
			t.Fatal(err)
		}
		return string(page)
	}
	item := func(v float64, prefix string) Item { return Item{Title: "t", Value: ptr(v), Prefix: prefix} }

	long := render(item(300000, "LKR "), item(0, "LKR "), item(5814835, "LKR "), item(1, "LKR "))
	if want := fmt.Sprintf(`class="stats n4" style="--w:%.2f"`, figureWidth("LKR ", "5,814,835", "")); !strings.Contains(long, want) {
		t.Errorf("page is missing %q", want)
	}
	if !strings.Contains(long, `class="slide t-stats wide-figures`) {
		t.Error("four long figures should get the wider layout")
	}
	if short := render(item(12, ""), item(3, ""), item(4, ""), item(99, "")); strings.Contains(short, `t-stats wide-figures`) {
		t.Error("short figures should keep the normal layout")
	}
	if two := render(item(5814835, "LKR "), item(1, "LKR ")); strings.Contains(two, `t-stats wide-figures`) {
		t.Error("two cards are wide enough already")
	}
	if a, b := figureWidth("LKR ", "300,000", ""), figureWidth("LKR ", "3,000,000", ""); a >= b {
		t.Errorf("a longer figure should be wider: %v, %v", a, b)
	}
}

func TestPrepareMakesADeckForOneRequest(t *testing.T) {
	lib := NewLibrary().UseAssets(fstest.MapFS{"till.jpg": {Data: []byte("jpeg")}})
	deck := &Deck{Slug: "shops", Title: "{app} for shops", Contact: &Contact{Name: "{app}"},
		Slides: []Slide{{Type: "title", Title: "{app}", Actions: []Action{{Label: "Start", URL: "/start"}}}, {Type: "stats", Title: "n", Items: []Item{{Title: "{app}", Value: ptr(3)}}}}}
	if err := lib.Add(deck); err != nil {
		t.Fatal(err)
	}
	h := Handler(lib, "/p", Options{Prepare: func(r *http.Request, d *Deck) *Deck {
		who := r.URL.Query().Get("who")
		if who == "" {
			return nil
		}
		d = d.Map(func(s string) string { return strings.ReplaceAll(s, "{app}", who) })
		d.Slides = append(d.Slides, Slide{Type: "pricing", Title: "Prices", Plans: []Plan{{Name: "Pro", Price: "Rs. 4,900"}}})
		return d
	}})
	get := func(path string) (int, string) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w.Code, w.Body.String()
	}
	for _, who := range []string{"Kandy Tech", "Galle Soft"} {
		code, body := get("/p/shops?who=" + strings.ReplaceAll(who, " ", "+"))
		if code != 200 || !strings.Contains(body, who) || !strings.Contains(body, "Rs. 4,900") || strings.Contains(body, "{app}") {
			t.Errorf("%s: %d", who, code)
		}
	}
	if code, _ := get("/p/shops"); code != 404 {
		t.Errorf("no deck: %d", code)
	}
	if code, body := get("/p/shops/assets/till.jpg"); code != 200 || body != "jpeg" {
		t.Errorf("picture: %d %q", code, body)
	}
	if deck.Title != "{app} for shops" || deck.Contact.Name != "{app}" || len(deck.Slides) != 2 || *deck.Slides[1].Items[0].Value != 3 {
		t.Errorf("the shared deck changed: %+v", deck)
	}
}
