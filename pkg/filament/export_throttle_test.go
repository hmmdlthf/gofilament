package filament

import (
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	gcontext "github.com/golaravel/golaravel/pkg/context"
)

// Running exports count against the concurrency limit until they finish.
func TestExportConcurrencyLimit(t *testing.T) {
	p := NewPanel("expconc" + time.Now().Format("150405.000000000")).ExportThrottle(0, 0, 2)
	ctx := NewContext(&gcontext.Context{Request: httptest.NewRequest("GET", "/", nil)}, p)
	d1, err := p.startExport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	d2, err := p.startExport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var th *ErrExportThrottled
	if _, err := p.startExport(ctx); !errors.As(err, &th) || !th.Running {
		t.Fatalf("third running export: %v", err)
	}
	d1()
	d1() // finishing twice counts once
	d3, err := p.startExport(ctx)
	if err != nil {
		t.Fatalf("after one finished: %v", err)
	}
	if _, err := p.startExport(ctx); err == nil {
		t.Fatal("limit not kept after a double finish")
	}
	d2()
	d3()
	if len(p.exportRun.n) != 0 {
		t.Fatalf("counters left: %v", p.exportRun.n)
	}
}
