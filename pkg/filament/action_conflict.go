package filament

import (
	"encoding/base64"
	"fmt"
	"html"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	gcontext "github.com/golaravel/golaravel/pkg/context"
)

// ActionConflictError is returned by an action's Handle when the record
// was changed by someone else first, for example another agent took the
// work. It is not a failure of the user's input: the web panel goes back
// to the list and shows Message as a notice; the client API answers 409
// with {"message": Message}.
type ActionConflictError struct {
	Message string
}

func (e *ActionConflictError) Error() string { return e.Message }

// StatusCode is 409 Conflict.
func (e *ActionConflictError) StatusCode() int { return http.StatusConflict }

// ActionConflict returns the error an action's Handle returns when it lost
// a race, with the message to show the user ("Someone else already took
// this."). It may be wrapped.
func ActionConflict(message string) error {
	return &ActionConflictError{Message: message}
}

// maxNoticeBytes keeps the notice cookie well under browser limits.
const maxNoticeBytes = 1024

func (p *Panel) noticeCookieName() string { return p.cookiePrefix() + "_notice" }

// Notice kinds: a warning (an action lost a race) or info (an action's
// message for its run).
const (
	noticeWarning = "w"
	noticeInfo    = "i"
)

// flashNotice keeps a notice of kind for the next panel page this browser
// opens (after a redirect). The text is shown escaped.
func (p *Panel) flashNotice(c *gcontext.Context, kind, message string) {
	if len(message) > maxNoticeBytes {
		message = message[:maxNoticeBytes]
		for !utf8.ValidString(message) {
			message = message[:len(message)-1]
		}
	}
	p.setPanelCookie(c, p.noticeCookieName(), kind+"."+base64.RawURLEncoding.EncodeToString([]byte(message)), time.Minute)
}

// pollHeader marks the background fetches of a polling table (filament.js).
const pollHeader = "X-Filament-Poll"

// takeNoticeHTML returns the notice kept by flashNotice, once, as an alert
// ("" when there is none). A polling fetch neither shows nor uses it up:
// only its table is kept, so the user would never see it.
func (p *Panel) takeNoticeHTML(ctx *Context) string {
	if ctx.Request != nil && ctx.Request.Header.Get(pollHeader) != "" {
		return ""
	}
	raw := cookieValue(ctx.Context, p.noticeCookieName())
	if raw == "" {
		return ""
	}
	p.setPanelCookie(ctx.Context, p.noticeCookieName(), "", -1)
	kind, encoded, _ := strings.Cut(raw, ".")
	msg, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || len(msg) == 0 || !utf8.Valid(msg) {
		return ""
	}
	if kind == noticeInfo {
		return fmt.Sprintf(`<div class="filament-alert filament-alert-info" role="status" style="margin-bottom: 1rem; padding: 0.75rem; border-radius: 0.5rem; background: #eff6ff; color: #1e40af; font-size: 0.875rem;">%s</div>`,
			html.EscapeString(string(msg)))
	}
	return fmt.Sprintf(`<div class="filament-alert filament-alert-warning" role="status" style="margin-bottom: 1rem; padding: 0.75rem; border-radius: 0.5rem; background: #fffbeb; color: #92400e; font-size: 0.875rem;">%s</div>`,
		html.EscapeString(string(msg)))
}
