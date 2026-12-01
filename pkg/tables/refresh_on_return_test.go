package tables

import (
	"strings"
	"testing"
)

type rrow struct{ URL string }

func TestRefreshOnReturn(t *testing.T) {
	a := Action[rrow]("onboard").Label("Finish").URL(func(r rrow) string { return r.URL }).RefreshOnReturn()
	if d := a.ToDTO(); !d.Link || !d.RefreshOnReturn {
		t.Fatalf("dto: %+v", d)
	}
	h := a.Render(rrow{URL: "https://gw.example/onboard"}, "1", "/admin/x")
	for _, want := range []string{`target="_blank"`, `rel="noopener"`, "location.reload()", `href="https://gw.example/onboard"`} {
		if !strings.Contains(h, want) {
			t.Fatalf("render lacks %q: %s", want, h)
		}
	}
	plain := Action[rrow]("open").URL(func(r rrow) string { return r.URL })
	if plain.ToDTO().RefreshOnReturn || strings.Contains(plain.Render(rrow{URL: "/x"}, "1", "/a"), "_blank") {
		t.Fatal("plain link refreshes")
	}
	// Only link actions refresh.
	if Action[rrow]("run").RefreshOnReturn().ToDTO().RefreshOnReturn {
		t.Fatal("non-link action")
	}
}
