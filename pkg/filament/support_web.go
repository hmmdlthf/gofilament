package filament

import (
	"net/http"

	gcontext "github.com/golaravel/golaravel/pkg/context"
	"github.com/golaravel/golaravel/pkg/guide"
	"github.com/golaravel/golaravel/pkg/router"
	gosupport "github.com/golaravel/golaravel/pkg/support"
)

// webHelpGuard protects the web panel's help chat and guide, which sign in
// with the session cookie: a request that changes state must come from this
// origin and carry the panel's CSRF token (widget.js and guide.js send it as
// X-XSRF-TOKEN from the page's csrf-token meta tag).
func (p *Panel) webHelpGuard(c *gcontext.Context) error {
	switch c.Request.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return nil
	}
	if !p.checkCrossOrigin(c) || !p.VerifyCSRF(c) {
		_ = c.JSON(http.StatusForbidden, map[string]string{"error": "csrf"})
		return ErrAccessDenied
	}
	return nil
}

// mountWebHelp serves the help chat at <panel path>/help, and the guide at
// <panel path>/help/guide when the panel has one, for the web panel's own
// pages. The user is the same as under <panel>/api/help (helpIdentity reads
// the session cookie outside <panel>/api), so a ticket started in one admin
// continues in the other. No CORS headers: only the panel's own pages call
// it. The API mount is always the first mount of the service, so this one
// never broadcasts.
func (p *Panel) mountWebHelp(r *router.Router, svc *gosupport.Service) {
	p.helpWebURL = p.path + "/help"
	web := r.Group("", p.webHelpGuard)
	gosupport.Mount(web, p.helpWebURL, svc, gosupport.Options{User: p.helpIdentity, SkipBroadcast: true})
	if p.supportGuide != nil {
		p.helpWebGuideURL = p.helpWebURL + "/guide"
		guide.Mount(web, p.helpWebGuideURL, p.supportGuide, guide.Options{User: p.helpIdentity})
	}
}
