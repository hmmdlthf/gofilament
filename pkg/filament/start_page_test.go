package filament

import (
	"net/http/httptest"
	"testing"

	gcontext "github.com/hmmdlthf/golaravel/pkg/context"
)

func TestStartPageSchema(t *testing.T) {
	schemaOf := func(p *Panel) map[string]any {
		schema := map[string]any{}
		p.decorateSchema(NewContext(&gcontext.Context{Request: httptest.NewRequest("GET", "/", nil)}, p), schema)
		return schema
	}
	if _, ok := schemaOf(NewPanel("a"))["start_page"]; ok {
		t.Fatal("a panel without a start page names one")
	}
	if got := schemaOf(NewPanel("a").StartPage("jobs"))["start_page"]; got != "jobs" {
		t.Fatalf("start_page = %v", got)
	}
}
