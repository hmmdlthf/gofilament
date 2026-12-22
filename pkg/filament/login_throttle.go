package filament

import (
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	gcontext "github.com/golaravel/golaravel/pkg/context"
	"github.com/golaravel/golaravel/pkg/ratelimit"
)

// loginThrottle limits failed sign-in attempts. Counters live in golaravel's
// rate limit store (in memory by default; use ratelimit.SetStore with a Redis
// store when the panel runs on several processes). Failures that store does
// not take are counted in the process instead (loginFallback), so an outage
// of it neither lifts the limit nor stops people signing in.
type loginThrottle struct {
	maxAttempts int           // per client IP and identifier
	window      time.Duration // how long failures are remembered
	disabled    bool
}

// loginFallback counts the failures the rate limit store could not record.
type loginFallback struct {
	mu    sync.Mutex
	store *ratelimit.MemoryStore // made on the first failure
}

func (f *loginFallback) get() *ratelimit.MemoryStore {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.store
}

func (f *loginFallback) hit(key string, max int, window time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.store == nil {
		f.store = ratelimit.NewMemoryStore()
	}
	_, _ = f.store.Hit(key, max, window) // a memory store does not fail
}

func (p *Panel) throttle() loginThrottle {
	if p.loginLimit == nil {
		return loginThrottle{maxAttempts: 5, window: time.Minute}
	}
	return *p.loginLimit
}

// LoginThrottle sets how many failed sign-ins a client may make for one
// login name within window (default 5 per minute) before it is answered 429.
// A client is also limited to 4x that many failures across all names, so
// trying many accounts is slowed down as well. maxAttempts <= 0 disables it.
// Applies to POST <panel>/api/login and the web engine login form.
func (p *Panel) LoginThrottle(maxAttempts int, window time.Duration) *Panel {
	p.loginLimit = &loginThrottle{maxAttempts: maxAttempts, window: window, disabled: maxAttempts <= 0}
	return p
}

func (p *Panel) loginKeys(c *gcontext.Context, identifier string) (perName, perIP string) {
	ip := c.ClientIP()
	base := "gofilament:login:" + p.id + ":" + ip
	return base + ":" + strings.ToLower(strings.TrimSpace(identifier)), base
}

// loginBlocked reports whether the client must wait, and for how long.
func (p *Panel) loginBlocked(c *gcontext.Context, identifier string) (bool, time.Duration) {
	t := p.throttle()
	if t.disabled {
		return false, 0
	}
	perName, perIP := p.loginKeys(c, identifier)
	for _, k := range []struct {
		key string
		max int
	}{{perName, t.maxAttempts}, {perIP, t.maxAttempts * 4}} {
		if res, err := ratelimit.Status(k.key, k.max, t.window); err == nil && !res.Allowed {
			return true, res.RetryAfter
		}
		if local := p.loginLocal.get(); local != nil {
			if res, err := local.Status(k.key, k.max, t.window); err == nil && !res.Allowed {
				return true, res.RetryAfter
			}
		}
	}
	return false, 0
}

// loginFailed records a failed attempt.
func (p *Panel) loginFailed(c *gcontext.Context, identifier string) {
	t := p.throttle()
	if t.disabled {
		return
	}
	perName, perIP := p.loginKeys(c, identifier)
	for _, k := range []struct {
		key string
		max int
	}{{perName, t.maxAttempts}, {perIP, t.maxAttempts * 4}} {
		if _, err := ratelimit.Hit(k.key, k.max, t.window); err != nil {
			slog.Error("filament: the rate limit store failed; counting failed sign-ins in this process", "error", err)
			p.loginLocal.hit(k.key, k.max, t.window)
		}
	}
}

// loginSucceeded forgets the failures for this login name.
func (p *Panel) loginSucceeded(c *gcontext.Context, identifier string) {
	if p.throttle().disabled {
		return
	}
	perName, _ := p.loginKeys(c, identifier)
	_ = ratelimit.Reset(perName)
	if local := p.loginLocal.get(); local != nil {
		_ = local.Reset(perName)
	}
}

func throttleMessage(wait time.Duration) string {
	secs := int(math.Ceil(wait.Seconds()))
	if secs < 1 {
		secs = 1
	}
	return fmt.Sprintf("Too many sign-in attempts. Please try again in %d seconds.", secs)
}

func setRetryAfter(c *gcontext.Context, wait time.Duration) {
	secs := int(math.Ceil(wait.Seconds()))
	if secs < 1 {
		secs = 1
	}
	c.SetHeader("Retry-After", fmt.Sprint(secs))
}

const statusTooManyRequests = http.StatusTooManyRequests
