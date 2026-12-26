package filament

import (
	"log/slog"
	"net/http"

	gcontext "github.com/hmmdlthf/golaravel/pkg/context"
	"github.com/hmmdlthf/golaravel/pkg/paneltheme"
	"github.com/hmmdlthf/golaravel/pkg/router"
)

// Season is a seasonal look as the signed-in user's panel has it now.
type Season struct {
	paneltheme.Season
	// Until is its last day, "2006-01-02".
	Until string `json:"until"`
	// Off: the user's account doesn't want it, so nothing is drawn.
	Off bool `json:"off"`
	// CanTurnOff: this user may turn it off for the whole account.
	CanTurnOff bool `json:"can_turn_off"`
}

// SeasonalLook decorates a panel for some days, on top of its theme.
// pkg/panelthemes keeps such looks (Seasons.WornBy).
type SeasonalLook struct {
	// Current is the look of the user's panel now, nil for none. It runs on
	// every schema request and every few minutes for each open panel.
	Current func(ctx *Context) (*Season, error)
	// TurnOff turns a season off for the user's account, or on again. It
	// must check the right.
	TurnOff func(ctx *Context, season string, off bool) error
}

// SeasonalLook sets where the panel's seasonal look comes from. The Flutter
// admin draws it, tells the user when one arrives while they work, and lets
// them hide it. The web panel doesn't draw it.
func (p *Panel) SeasonalLook(l SeasonalLook) *Panel {
	p.seasonalLook = &l
	return p
}

// season is the look for the request. An error hides it and never breaks
// the panel.
func (p *Panel) season(ctx *Context) *Season {
	if p.seasonalLook == nil || p.seasonalLook.Current == nil || ctx == nil || ctx.User() == nil {
		return nil
	}
	s, err := p.seasonalLook.Current(ctx)
	if err != nil {
		slog.Error("seasonal look", "panel", p.id, "error", err)
		return nil
	}
	return s
}

// registerSeasonRoutes mounts GET api/season, {"season": {...}} or
// {"season": null}, and POST api/season {"season": key, "off": true}, which
// answers the same.
func (p *Panel) registerSeasonRoutes(r *router.Router) {
	if p.seasonalLook == nil {
		return
	}
	path := p.path + "/api/season"
	r.OPTIONS(path, func(c *gcontext.Context) error {
		p.setCorsHeaders(c)
		return c.NoContent(http.StatusNoContent)
	})
	r.GET(path, func(c *gcontext.Context) error {
		ctx, err := p.AuthorizeAccess(c)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"season": p.season(ctx)})
	})
	r.POST(path, func(c *gcontext.Context) error {
		ctx, err := p.AuthorizeAccess(c)
		if err != nil {
			return err
		}
		var in struct {
			Season string `json:"season"`
			Off    bool   `json:"off"`
		}
		if err := c.BindJSON(&in); err != nil || in.Season == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "Say which season"})
		}
		if p.seasonalLook.TurnOff == nil {
			return p.apiError(c, ErrForbidden)
		}
		if err := p.seasonalLook.TurnOff(ctx, in.Season, in.Off); err != nil {
			return p.apiError(c, err)
		}
		return c.JSON(http.StatusOK, map[string]any{"season": p.season(ctx)})
	})
}
