package filament

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/golaravel/golaravel/pkg/ratelimit"
)

// exportThrottle limits how often each user may start a server-side export
// (CSV, TSV, JSON, XLSX) and how many may run at once, so large exports
// can't overload the server.
type exportThrottle struct {
	max        int           // exports per window, per user
	window     time.Duration //
	concurrent int           // running at once, per user (0: no limit)
}

// defaultExportThrottle: 10 exports a minute, 2 at a time, per user.
var defaultExportThrottle = exportThrottle{max: 10, window: time.Minute, concurrent: 2}

// ExportThrottle sets how many server-side exports (the export endpoints of
// the API and the web engine, bulk exports included) one user may start
// within window, and how many may run at once (default 10 per minute, 2 at
// a time). Over either limit the export is answered 429 with Retry-After.
// max <= 0 removes the rate limit and concurrent <= 0 the concurrency limit.
// Users are told apart by their id, or by client IP when signed out.
//
// The rate counters live in golaravel's rate limit store (in memory unless
// ratelimit.SetStore sets a shared one, e.g. Redis, for several processes);
// running exports are counted per process.
func (p *Panel) ExportThrottle(max int, window time.Duration, concurrent int) *Panel {
	p.exportLimit = &exportThrottle{max: max, window: window, concurrent: concurrent}
	return p
}

func (p *Panel) exportThrottle() exportThrottle {
	if p.exportLimit == nil {
		return defaultExportThrottle
	}
	return *p.exportLimit
}

// exportRunning counts each user's running exports.
type exportRunning struct {
	mu sync.Mutex
	n  map[string]int
}

func (p *Panel) exportKey(ctx *Context) string {
	if u := ctx.User(); u != nil && u.GetAuthIdentifier() != "" {
		return "user:" + u.GetAuthIdentifier()
	}
	return "ip:" + ctx.ClientIP()
}

// ErrExportThrottled is returned when a user starts exports too often or
// has too many running.
type ErrExportThrottled struct {
	RetryAfter time.Duration
	Running    bool
}

func (e *ErrExportThrottled) Error() string {
	if e.Running {
		return "Too many exports are running. Wait for one to finish, then try again."
	}
	return fmt.Sprintf("Too many exports. Try again in %d seconds.", int(math.Ceil(e.RetryAfter.Seconds())))
}

// startExport admits an export for the request's user: it returns a func
// that marks the export finished, or *ErrExportThrottled.
func (p *Panel) startExport(ctx *Context) (func(), error) {
	t := p.exportThrottle()
	key := p.exportKey(ctx)
	if t.concurrent > 0 {
		p.exportRun.mu.Lock()
		running := p.exportRun.n[key]
		p.exportRun.mu.Unlock()
		if running >= t.concurrent {
			return nil, &ErrExportThrottled{RetryAfter: 5 * time.Second, Running: true}
		}
	}
	if t.max > 0 && t.window > 0 {
		res, err := ratelimit.Hit("gofilament:export:"+p.id+":"+key, t.max, t.window)
		if err == nil && !res.Allowed {
			return nil, &ErrExportThrottled{RetryAfter: res.RetryAfter}
		}
	}
	if t.concurrent <= 0 {
		return func() {}, nil
	}
	p.exportRun.mu.Lock()
	if p.exportRun.n == nil {
		p.exportRun.n = map[string]int{}
	}
	if p.exportRun.n[key] >= t.concurrent { // raced
		p.exportRun.mu.Unlock()
		return nil, &ErrExportThrottled{RetryAfter: 5 * time.Second, Running: true}
	}
	p.exportRun.n[key]++
	p.exportRun.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			p.exportRun.mu.Lock()
			if p.exportRun.n[key]--; p.exportRun.n[key] <= 0 {
				delete(p.exportRun.n, key)
			}
			p.exportRun.mu.Unlock()
		})
	}, nil
}

// exportThrottled answers a throttled export: 429 with Retry-After, as JSON
// for API clients or as text for the web engine.
func exportThrottled(ctx *Context, err *ErrExportThrottled, asJSON bool) error {
	secs := int(math.Ceil(err.RetryAfter.Seconds()))
	if secs < 1 {
		secs = 1
	}
	ctx.SetHeader("Retry-After", strconv.Itoa(secs))
	if asJSON {
		return ctx.JSON(http.StatusTooManyRequests, map[string]any{"error": err.Error(), "retry_after": secs})
	}
	return ctx.String(http.StatusTooManyRequests, "429: %s", err.Error())
}
