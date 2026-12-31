package filament

import (
	"fmt"
	"github.com/golaravel/gofilament/pkg/icons"
	"net/url"
	"strings"
)

// Tenant represents an organization, team, or workspace entity in a multi-tenant application.
type Tenant interface {
	GetTenantKey() string
	GetTenantName() string
	GetTenantAvatar() string
}

// TenantItem is a convenient standard struct implementation of the Tenant interface.
type TenantItem struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Avatar string `json:"avatar,omitempty"`
	Slug   string `json:"slug,omitempty"`
}

func (t TenantItem) GetTenantKey() string {
	if t.Key != "" {
		return t.Key
	}
	return t.Slug
}

func (t TenantItem) GetTenantName() string {
	if t.Name != "" {
		return t.Name
	}
	return t.Key
}

func (t TenantItem) GetTenantAvatar() string {
	return t.Avatar
}

// TenantConfig configures multi-tenant isolation, resolution, and switcher UI for a Panel.
type TenantConfig struct {
	Enabled         bool
	PathScoping     bool
	DomainScoping   string
	CookieName      string
	HeaderName      string
	RegistrationURL string
	ProfileURL      string
	TenantLoader    func(ctx *Context) ([]Tenant, error)
	// CanAccessTenant decides whether the user may use the tenant named by
	// the path, cookie, header or subdomain when there is no TenantLoader.
	// Without either, those keys are ignored: a request cannot pick a
	// tenant the user does not belong to.
	CanAccessTenant func(ctx *Context, key string) bool
	CurrentTenant   func(ctx *Context) (Tenant, error)
	OnTenantSwitch  func(ctx *Context, newTenant Tenant) error
}

// DefaultTenantConfig returns sensible defaults for panel multi-tenancy.
func DefaultTenantConfig() *TenantConfig {
	return &TenantConfig{
		Enabled:    true,
		CookieName: "filament_tenant",
		HeaderName: "X-Tenant-ID",
	}
}

// Tenancy enables multi-tenancy on the panel with optional configuration.
func (p *Panel) Tenancy(config ...*TenantConfig) *Panel {
	if len(config) > 0 && config[0] != nil {
		p.tenantConfig = config[0]
		p.tenantConfig.Enabled = true
		if p.tenantConfig.CookieName == "" {
			p.tenantConfig.CookieName = "filament_tenant"
		}
		if p.tenantConfig.HeaderName == "" {
			p.tenantConfig.HeaderName = "X-Tenant-ID"
		}
	} else {
		p.tenantConfig = DefaultTenantConfig()
	}
	p.hasTenantScoping = true
	return p
}

// TenantLoader configures the callback to load all tenants available to the current user.
func (p *Panel) TenantLoader(fn func(ctx *Context) ([]Tenant, error)) *Panel {
	if p.tenantConfig == nil {
		p.Tenancy()
	}
	p.tenantConfig.TenantLoader = fn
	return p
}

// CurrentTenant sets a custom callback to resolve the active tenant from context.
func (p *Panel) CurrentTenant(fn func(ctx *Context) (Tenant, error)) *Panel {
	if p.tenantConfig == nil {
		p.Tenancy()
	}
	p.tenantConfig.CurrentTenant = fn
	return p
}

// TenantPathScoping enables or disables path-based tenant prefixes in URLs (e.g. /admin/{tenant}/...).
func (p *Panel) TenantPathScoping(enabled ...bool) *Panel {
	if p.tenantConfig == nil {
		p.Tenancy()
	}
	if len(enabled) > 0 {
		p.tenantConfig.PathScoping = enabled[0]
	} else {
		p.tenantConfig.PathScoping = true
	}
	return p
}

// TenantDomainScoping scopes tenancy via subdomains (e.g. {tenant}.domain.com/admin).
func (p *Panel) TenantDomainScoping(baseDomain string) *Panel {
	if p.tenantConfig == nil {
		p.Tenancy()
	}
	p.tenantConfig.DomainScoping = baseDomain
	return p
}

// TenantRegistration sets the URL for creating a new tenant organization.
func (p *Panel) TenantRegistration(url string) *Panel {
	if p.tenantConfig == nil {
		p.Tenancy()
	}
	p.tenantConfig.RegistrationURL = url
	return p
}

// TenantProfile sets the URL for viewing/editing active tenant settings.
func (p *Panel) TenantProfile(url string) *Panel {
	if p.tenantConfig == nil {
		p.Tenancy()
	}
	p.tenantConfig.ProfileURL = url
	return p
}

// GetTenantConfig returns the active TenantConfig for the panel.
func (p *Panel) GetTenantConfig() *TenantConfig {
	return p.tenantConfig
}

// TenantURL generates a tenant-scoped URL if PathScoping is enabled, otherwise standard panel path.
func (p *Panel) TenantURL(ctx *Context, subpath string) string {
	subpath = "/" + strings.TrimPrefix(subpath, "/")
	if p.tenantConfig != nil && p.tenantConfig.Enabled && p.tenantConfig.PathScoping {
		tenantKey := ctx.Tenant()
		if tenantKey != "" {
			return fmt.Sprintf("%s/%s%s", p.path, tenantKey, subpath)
		}
	}
	return fmt.Sprintf("%s%s", p.path, subpath)
}

// ResolveTenant extracts and sets the active tenant for the request context.
func (p *Panel) ResolveTenant(ctx *Context) Tenant {
	if p.tenantConfig == nil || !p.tenantConfig.Enabled {
		return nil
	}
	// What upstream middleware put in the request context is only a
	// candidate, like a cookie: remember it before clearTenant drops it.
	ctx.upstreamTenant()
	ctx.clearTenant() // a guess made before the user was known does not count

	// 1. Explicit resolver callback
	if p.tenantConfig.CurrentTenant != nil {
		if t, err := p.tenantConfig.CurrentTenant(ctx); err == nil && t != nil {
			ctx.setTenantInstance(t)
			return t
		}
	}

	tenantKey := p.requestedTenantKey(ctx)

	// 7. With a TenantLoader only the user's tenants count: the requested
	// one, else the first.
	if p.tenantConfig.TenantLoader != nil {
		tenants, err := p.tenantConfig.TenantLoader(ctx)
		if err == nil && len(tenants) > 0 {
			if tenantKey != "" {
				for _, t := range tenants {
					if t.GetTenantKey() == tenantKey {
						ctx.setTenantInstance(t)
						return t
					}
				}
			}
			first := tenants[0]
			ctx.setTenantInstance(first)
			return first
		}
		return nil
	}

	// 8. Without a loader, a requested key is used only when CanAccessTenant
	// allows it.
	if tenantKey != "" && p.tenantConfig.CanAccessTenant != nil && p.tenantConfig.CanAccessTenant(ctx, tenantKey) {
		item := &TenantItem{Key: tenantKey, Name: tenantKey}
		ctx.setTenantInstance(item)
		return item
	}
	return nil
}

// tenancyEnabled reports whether the panel resolves tenants itself.
func (p *Panel) tenancyEnabled() bool {
	return p != nil && p.tenantConfig != nil && p.tenantConfig.Enabled
}

// requestedTenantKey is the tenant key the request names, unchecked:
// path, then cookie, header, subdomain and upstream middleware.
func (p *Panel) requestedTenantKey(ctx *Context) string {
	var tenantKey string
	// 1. Check route param :tenant
	if p.tenantConfig.PathScoping {
		tenantKey = ctx.Param("tenant")
	}

	// 2. Check Cookie
	if tenantKey == "" && p.tenantConfig.CookieName != "" && ctx.Request != nil {
		if cookie, err := ctx.Request.Cookie(p.tenantConfig.CookieName); err == nil && cookie.Value != "" {
			tenantKey = cookie.Value
		}
	}

	// 3. Check HTTP Header
	if tenantKey == "" && p.tenantConfig.HeaderName != "" && ctx.Request != nil {
		tenantKey = ctx.Header(p.tenantConfig.HeaderName)
	}

	// 4. Check Subdomain
	if tenantKey == "" && p.tenantConfig.DomainScoping != "" && ctx.Request != nil {
		host := ctx.Request.Host
		if idx := strings.IndexByte(host, ':'); idx != -1 {
			host = host[:idx]
		}
		base := strings.ToLower(strings.TrimPrefix(p.tenantConfig.DomainScoping, "."))
		if strings.HasSuffix(strings.ToLower(host), "."+base) {
			sub := strings.TrimSuffix(strings.ToLower(host), "."+base)
			if sub != "" && sub != "www" {
				tenantKey = sub
			}
		}
	}

	// 5. Tenant set upstream in the GoLaravel privacy context
	if tenantKey == "" {
		tenantKey = ctx.upstreamTenant()
	}

	return tenantKey
}

// tenantAllowed returns the tenant key if the user may switch to it.
func (p *Panel) tenantAllowed(ctx *Context, key string) (Tenant, bool) {
	if p.tenantConfig.TenantLoader != nil {
		tenants, _ := p.tenantConfig.TenantLoader(ctx)
		for _, t := range tenants {
			if t.GetTenantKey() == key {
				return t, true
			}
		}
		return nil, false
	}
	if p.tenantConfig.CanAccessTenant != nil && p.tenantConfig.CanAccessTenant(ctx, key) {
		return &TenantItem{Key: key, Name: key}, true
	}
	return nil, false
}

// scopedPath is the panel's path with the tenant in it, where the panel has it
// there (PathScoping).
func (p *Panel) scopedPath(ctx *Context) string {
	if p.tenantConfig != nil && p.tenantConfig.PathScoping && ctx.Tenant() != "" {
		return fmt.Sprintf("%s/%s", p.path, ctx.Tenant())
	}
	return p.path
}

const ctxUserTenants = "filament_user_tenants"

// userTenants are the tenants the user can switch between, loaded once for a
// page: the top bar and the account menu both show them.
func (p *Panel) userTenants(ctx *Context) []Tenant {
	if !p.tenancyEnabled() || p.tenantConfig.TenantLoader == nil {
		return nil
	}
	if v, ok := ctx.Get(ctxUserTenants); ok {
		if list, ok := v.([]Tenant); ok {
			return list
		}
	}
	list, err := p.tenantConfig.TenantLoader(ctx)
	if err != nil {
		return nil
	}
	ctx.Set(ctxUserTenants, list)
	return list
}

// renderTenantSwitcherHTML renders the dropdown UI component for the Topbar.
func (p *Panel) renderTenantSwitcherHTML(ctx *Context) string {
	if p.tenantConfig == nil || !p.tenantConfig.Enabled {
		return ""
	}

	currentTenant := ctx.TenantRecord()
	tenantName := "Select Organization"
	tenantKey := ""
	avatarHTML := `<span style="font-size: 0.75rem; font-weight: 700;">🏢</span>`

	if currentTenant != nil {
		tenantName = currentTenant.GetTenantName()
		tenantKey = currentTenant.GetTenantKey()
		if currentTenant.GetTenantAvatar() != "" {
			avatarHTML = fmt.Sprintf(`<img src="%s" alt="%s" style="width: 1.5rem; height: 1.5rem; border-radius: 0.375rem; object-fit: cover;" />`,
				currentTenant.GetTenantAvatar(), tenantName)
		} else {
			initials := getInitials(tenantName)
			avatarHTML = fmt.Sprintf(`<span style="font-size: 0.6875rem; font-weight: 700; color: #fff;">%s</span>`, initials)
		}
	}

	allTenants := p.userTenants(ctx)

	var sb strings.Builder
	sb.WriteString(`<div class="filament-tenant-switcher" style="position: relative;" x-data="{ open: false }">`)
	sb.WriteString(fmt.Sprintf(`
  <button type="button" @click="open = !open" class="filament-tenant-btn" title="Switch tenant">
    <div style="width: 1.5rem; height: 1.5rem; border-radius: 0.375rem; background-color: var(--primary-600); display: flex; align-items: center; justify-content: center; flex-shrink: 0;">
      %s
    </div>
    <span style="max-width: 9rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 0.8125rem;" data-record="">%s</span>
    <svg style="width: 0.875rem; height: 0.875rem; color: var(--gf-muted); flex-shrink: 0;" fill="none" viewBox="0 0 24 24" stroke="currentColor">
      <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 9l-7 7-7-7" />
    </svg>
  </button>`, avatarHTML, tenantName))

	sb.WriteString(`
  <div x-show="open" @click.outside="open = false" class="filament-menu" style="display: none; width: 15rem;">
    <div class="filament-menu-title">
      <span>Tenants</span>
      <span style="font-weight: 500;">` + fmt.Sprintf("%d", len(allTenants)) + `</span>
    </div>
    <div style="max-height: 14rem; overflow-y: auto;">`)

	for _, t := range allTenants {
		isActive := t.GetTenantKey() == tenantKey
		activeBg := ""
		checkIcon := ""
		if isActive {
			activeBg = "background-color: var(--gf-active);"
			checkIcon = `<span style="color: var(--primary-600); font-weight: 700; font-size: 0.875rem;">✓</span>`
		}

		tInitials := getInitials(t.GetTenantName())
		switchURL := fmt.Sprintf("%s/tenant/switch?tenant=%s", p.path, url.QueryEscape(t.GetTenantKey()))

		sb.WriteString(fmt.Sprintf(`
      <a href="%s" style="display: flex; align-items: center; justify-content: space-between; padding: 0.5rem 0.75rem; text-decoration: none; color: inherit; font-size: 0.8125rem; %s" onmouseover="if(!%t) this.style.backgroundColor='var(--gf-wash)'" onmouseout="if(!%t) this.style.backgroundColor='transparent'">
        <div style="display: flex; align-items: center; gap: 0.5rem; overflow: hidden;">
          <div style="width: 1.375rem; height: 1.375rem; border-radius: 0.25rem; background-color: var(--gf-wash-2); display: flex; align-items: center; justify-content: center; font-size: 0.625rem; font-weight: 700; flex-shrink: 0;">
            %s
          </div>
          <span style="overflow: hidden; text-overflow: ellipsis; white-space: nowrap;" data-record="">%s</span>
        </div>
        %s
      </a>`, switchURL, activeBg, isActive, isActive, tInitials, t.GetTenantName(), checkIcon))
	}

	// Action links (Profile & New Organization)
	hasBottomActions := p.tenantConfig.ProfileURL != "" || p.tenantConfig.RegistrationURL != ""
	if hasBottomActions {
		sb.WriteString(`<div style="border-top: 1px solid var(--gf-line); padding: 0.375rem; background: var(--gf-wash);">`)
		if p.tenantConfig.ProfileURL != "" {
			profileURL := p.tenantConfig.ProfileURL
			if tenantKey != "" {
				profileURL = strings.ReplaceAll(profileURL, "{tenant}", tenantKey)
			}
			sb.WriteString(fmt.Sprintf(`
        <a href="%s" style="display: flex; align-items: center; gap: 0.5rem; padding: 0.375rem 0.5rem; border-radius: 0.375rem; font-size: 0.75rem; color: var(--gf-muted); text-decoration: none;" onmouseover="this.style.backgroundColor='var(--gf-wash-2)'" onmouseout="this.style.backgroundColor='transparent'">
          `+icons.SVG("settings")+`
          <span>Tenant Settings</span>
        </a>`, profileURL))
		}
		if p.tenantConfig.RegistrationURL != "" {
			sb.WriteString(fmt.Sprintf(`
        <a href="%s" style="display: flex; align-items: center; gap: 0.5rem; padding: 0.375rem 0.5rem; border-radius: 0.375rem; font-size: 0.75rem; color: var(--primary-600); font-weight: 600; text-decoration: none;" onmouseover="this.style.backgroundColor='var(--gf-wash-2)'" onmouseout="this.style.backgroundColor='transparent'">
          `+icons.SVG("add")+`
          <span>New Tenant</span>
        </a>`, p.tenantConfig.RegistrationURL))
		}
		sb.WriteString(`</div>`)
	}

	sb.WriteString(`
    </div>
  </div>
</div>`)

	return sb.String()
}

func getInitials(name string) string {
	parts := strings.Fields(name)
	if len(parts) == 0 {
		return "T"
	}
	if len(parts) == 1 {
		runes := []rune(parts[0])
		if len(runes) >= 2 {
			return strings.ToUpper(string(runes[:2]))
		}
		return strings.ToUpper(string(runes[:1]))
	}
	r1 := []rune(parts[0])
	r2 := []rune(parts[1])
	return strings.ToUpper(string(r1[:1]) + string(r2[:1]))
}
