package filament

import (
	"fmt"
	"html"
	"net/http"
	"regexp"
	"strings"

	"github.com/golaravel/gofilament/pkg/icons"
	"github.com/hmmdlthf/golaravel/pkg/auth"
	gcontext "github.com/hmmdlthf/golaravel/pkg/context"
	"github.com/hmmdlthf/golaravel/pkg/session"
)

// The account area of the web panel, the same as the Flutter admin's
// (flutter/gofilament_admin/lib/src: account_hub.dart, account.dart and
// settings.dart): the menu behind the avatar, and the pages Your account and
// Settings, which open beside the panel's menu.

// settingsPath is the page of this device's choices, under the panel's path.
const settingsPath = "/profile/settings"

// themeLocked reports that the brand allows only light or only dark.
func (p *Panel) themeLocked(ctx *Context) bool {
	m := p.BrandFor(ctx).ThemeMode
	return m == "light" || m == "dark"
}

// appWord is a text of the Flutter app with something put in it, such as
// "Sign out of {name}?", in the page's language. The result is not HTML, and
// goes in an element with translate="no".
func (p *Panel) appWord(ctx *Context, english, name, value string) string {
	text := english
	if t, ok := p.allWords().Lookup(ctx.Locale(), english); ok {
		text = t
	} else if t := p.GetUITranslations(ctx.Locale())[english]; t != "" {
		text = t
	}
	return strings.ReplaceAll(text, "{"+name+"}", value)
}

// ------------------------------------------------------- the account menu

// accountIdentity is who is signed in, as the account menu says it.
func (p *Panel) accountIdentity(ctx *Context) (name, email, role string) {
	name = "Administrator"
	u := ctx.User()
	if u == nil {
		return name, "", ""
	}
	name = u.GetAuthIdentifier()
	if n, e := UserLabel(u); n != "" || e != "" {
		name, email = firstSet(n, name), e // the user's own, when it has GetName and GetEmail
	}
	if p.accounts != nil && p.accounts.Profile != nil {
		if n, e, err := p.accounts.Profile(ctx, u); err == nil {
			name, email = firstSet(n, name), firstSet(e, email)
		}
	}
	if d := DelegationOf(ctx); d != nil {
		return name, email, humanizeRole(d.Role)
	}
	if p.roles != nil {
		p.userPermissions(ctx) // looks the roles up, once for a page
		if v, ok := ctx.Get(ctxRoleLabel); ok {
			role, _ = v.(string)
		}
	}
	if m, ok := u.(interface{ ToMap() map[string]any }); ok && role == "" {
		of := m.ToMap()
		if list, _ := of["roles"].([]string); len(list) > 0 {
			role = list[0]
		} else {
			role, _ = of["role"].(string)
		}
	}
	return name, email, humanizeRole(role)
}

var roleJoinRe = regexp.MustCompile(`[_-]+`)

// humanizeRole turns "store_manager" into "Store manager".
func humanizeRole(role string) string {
	r := []rune(strings.TrimSpace(roleJoinRe.ReplaceAllString(role, " ")))
	if len(r) == 0 {
		return ""
	}
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

// userDisplayName is the signed-in user's own name, else their identifier.
func (p *Panel) userDisplayName(ctx *Context) string {
	name, _, _ := p.accountIdentity(ctx)
	return name
}

// hubColors are the colours an icon of the account menu can have.
var hubColors = set("primary", "info", "success", "accent", "warning", "danger")

// hubCard is an entry of the account menu that opens a page.
func hubCard(href, icon, color, title, subtitle string) string {
	if !hubColors[color] {
		color = "accent"
	}
	if subtitle != "" {
		subtitle = `<small>` + html.EscapeString(subtitle) + `</small>`
	}
	return fmt.Sprintf(`<a class="gf-hub-card" href="%s"><span class="gf-hub-icon gf-tint-%s">%s</span><span class="gf-hub-text"><b>%s</b>%s</span>%s</a>`,
		html.EscapeString(href), color, icons.SVG(icon), html.EscapeString(title), subtitle, icons.SVG("chevron_right", "gf-flip"))
}

// segment is one choice of segmentsHTML.
type segment struct{ value, icon, label string }

// segmentsHTML is a row of choices kept by this device. what is "theme" or
// "sidebar" (Filament.choices marks the present one), name the radio group's.
func segmentsHTML(what, name, label string, of []segment) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<div class="gf-choice" role="radiogroup" aria-label="%s" data-choose="%s">`, html.EscapeString(label), what)
	for _, s := range of {
		fmt.Fprintf(&b, `<label><input type="radio" name="%s" value="%s"><span>%s%s</span></label>`, name, s.value, icons.SVG(s.icon), html.EscapeString(s.label))
	}
	b.WriteString(`</div>`)
	return b.String()
}

func themeSegments(name string) string {
	return segmentsHTML("theme", name, "Appearance", []segment{
		{"system", "brightness_auto", "System"}, {"light", "light_mode", "Light"}, {"dark", "dark_mode", "Dark"},
	})
}

// localeLinks are the panel's languages, with mark (HTML) for each.
func (p *Panel) localeLinks(ctx *Context, mark func(locale string, current bool) string) string {
	var b strings.Builder
	for _, loc := range p.locales {
		now := loc == ctx.Locale()
		current := ""
		if now {
			current = ` aria-current="true"`
		}
		fmt.Fprintf(&b, `<a href="%s/locale/switch?lang=%s"%s>%s</a>`, p.path, urlQueryEscape(loc), current, mark(loc, now))
	}
	return b.String()
}

// renderUserMenuHTML renders the signed-in user's avatar with the account
// menu: who is signed in, the account pages and the items of Panel.UserMenu,
// workspace, appearance and language, and signing out.
func (p *Panel) renderUserMenuHTML(ctx *Context) string {
	esc := html.EscapeString
	name, email, role := p.accountIdentity(ctx)
	delegate := DelegationOf(ctx) != nil
	var b strings.Builder
	fmt.Fprintf(&b, `<div class="filament-user-menu"><button type="button" class="filament-avatar" data-dialog="gf-account" aria-haspopup="dialog" title="%s" aria-label="Account menu, %s"><span data-record="">%s</span></button>
<dialog class="gf-dialog gf-hub" id="gf-account" aria-labelledby="gf-account-title">
<header class="gf-dialog-head"><button type="button" class="filament-icon-btn" data-dialog-close aria-label="Close">%s</button><h2 id="gf-account-title">Account</h2></header>
<div class="gf-dialog-body">`, esc(name), esc(name), esc(firstLetter(name)), icons.SVG("close"))

	fmt.Fprintf(&b, `<div class="gf-hub-who"><span class="gf-hub-avatar" data-record="" aria-hidden="true">%s</span><div><p class="gf-hub-name" data-record="">%s</p>`, esc(firstLetter(name)), esc(name))
	if email != "" && email != name {
		fmt.Fprintf(&b, `<p class="gf-hub-email" data-record="">%s</p>`, esc(email))
	}
	if role != "" {
		fmt.Fprintf(&b, `<span class="gf-hub-role">%s</span>`, esc(role))
	}
	b.WriteString(`</div></div><nav class="gf-hub-cards" aria-label="Account">`)

	if p.profileAvailable() && !delegate {
		b.WriteString(hubCard(p.path+"/profile", "manage_accounts", "primary", "Your account", "Profile, password and two-factor sign-in"))
	}
	b.WriteString(hubCard(p.path+settingsPath, "settings", "info", "Settings", "Appearance, language and sidebar"))
	var own []string
	for _, it := range p.userMenu.Items() {
		href := it.URL
		if strings.HasPrefix(href, "/") && href != p.path && !strings.HasPrefix(href, p.path+"/") {
			href = p.path + href
		}
		switch href {
		case p.path + "/profile", p.path + "/logout": // have their place here
		case p.path + "/ai-apps":
			if ctx.User() != nil && !delegate && ImpersonatorID(ctx) == "" {
				b.WriteString(hubCard(href, "smart_toy", "success", "AI apps", "Use this from Claude, ChatGPT, Gemini and more"))
			}
		default:
			icon := it.Icon
			if !icons.Has(icon) {
				icon = "chevron_right"
			}
			own = append(own, hubCard(href, icon, it.Color, it.Label, ""))
		}
	}
	b.WriteString(strings.Join(own, ""))
	if p.canManageRoles(ctx) {
		b.WriteString(hubCard(p.path+"/roles", "admin_panel_settings", "accent", "Roles", "Who can see and change what"))
	}
	if p.canManageTenantSettings(ctx) && ctx.Tenant() != "" {
		b.WriteString(hubCard(p.scopedPath(ctx)+"/"+p.tenantSettings.slug(), "tune", "warning", orDefault(p.tenantSettings.Label, "Tenant settings"), "Change how this workspace works"))
	}
	if p.canManageTenantFeatures(ctx) {
		b.WriteString(hubCard(p.path+"/"+p.featuresAdmin.slug(), "toggle_on", "danger", orDefault(p.featuresAdmin.Label, "Tenant features"), "Change any tenant's features"))
	}
	b.WriteString(`</nav>`)

	heading := func(text string) { fmt.Fprintf(&b, `<h3 class="gf-hub-heading">%s</h3>`, text) }
	if tenants := p.userTenants(ctx); len(tenants) > 1 {
		heading("Workspace")
		b.WriteString(`<div class="gf-hub-list">`)
		for _, t := range tenants {
			current, check := "", ""
			if t.GetTenantKey() == ctx.Tenant() {
				current, check = ` aria-current="true"`, icons.SVG("check")
			}
			fmt.Fprintf(&b, `<a href="%s/tenant/switch?tenant=%s"%s>%s<span data-record="">%s</span>%s</a>`,
				p.path, urlQueryEscape(t.GetTenantKey()), current, icons.SVG("apartment"), esc(t.GetTenantName()), check)
		}
		b.WriteString(`</div>`)
	}
	if !p.themeLocked(ctx) {
		heading("Appearance")
		b.WriteString(themeSegments("gf-hub-theme"))
	}
	if len(p.locales) > 1 {
		heading("Language")
		fmt.Fprintf(&b, `<details class="gf-hub-list"><summary>%s<span data-record="">%s</span>%s</summary>%s</details>`,
			icons.SVG("translate"), esc(p.GetLocaleLabel(ctx.Locale())), icons.SVG("expand_more"),
			p.localeLinks(ctx, func(loc string, now bool) string {
				check := ""
				if now {
					check = icons.SVG("check")
				}
				return `<span data-record="">` + esc(p.GetLocaleLabel(loc)) + `</span>` + check
			}))
	}

	confirm := ""
	switch {
	case delegate:
		fmt.Fprintf(&b, `<form method="POST" action="%s/delegate-leave" data-no-boost>%s<button type="submit" class="btn gf-hub-out">%sEnd session</button></form>`,
			p.path, p.csrfHiddenInput(ctx.Context, ""), icons.SVG("logout", "gf-flip"))
	case p.hasLogin:
		fmt.Fprintf(&b, `<button type="button" class="btn gf-hub-out" data-dialog="gf-sign-out" aria-haspopup="dialog">%sSign out</button>`, icons.SVG("logout", "gf-flip"))
		confirm = fmt.Sprintf(`<dialog class="gf-dialog gf-dialog-small" id="gf-sign-out" aria-labelledby="gf-sign-out-title"><div class="gf-dialog-body"><h2 id="gf-sign-out-title">Sign out</h2><p translate="no">%s</p>
<div class="gf-dialog-buttons"><button type="button" class="btn btn-secondary" data-dialog-close>Cancel</button><a class="btn btn-danger" href="%s/logout">Sign out</a></div></div></dialog>`,
			esc(p.appWord(ctx, "Sign out of {name}?", "name", p.BrandFor(ctx).Name)), p.path)
	}
	b.WriteString(`</div></dialog>` + confirm + `</div>`)
	return b.String()
}

// -------------------------------------------------------------- the pages

// renderAccountPage answers with a page of the account area in the panel's
// layout: a column of cards.
func (p *Panel) renderAccountPage(ctx *Context, status int, title, subtitle, body string) error {
	if subtitle != "" {
		subtitle = `<p class="filament-description">` + html.EscapeString(subtitle) + `</p>`
	}
	ctx.SetHeader("Cache-Control", "private, no-store")
	return p.renderPanelPage(ctx, status, title, fmt.Sprintf(`<div class="gf-account"><div class="filament-header"><div><h1 class="filament-title">%s</h1>%s</div></div>%s</div>`,
		html.EscapeString(title), subtitle, body))
}

// accountCard is a card of such a page. note may be empty.
func accountCard(title, note, body string) string {
	if note != "" {
		note = `<p class="gf-account-note">` + html.EscapeString(note) + `</p>`
	}
	return fmt.Sprintf(`<section class="filament-card"><h2>%s</h2>%s%s</section>`, html.EscapeString(title), note, body)
}

// accountField is a form field whose id is its own: the page has several
// fields named current_password.
func accountField(form, name, label, typ, value, extra string) string {
	id := "account-" + form + "-" + name
	return fmt.Sprintf(`<div class="form-group"><label class="form-label" for="%s">%s</label><input type="%s" id="%s" name="%s" value="%s" class="form-control" %s /></div>`,
		id, html.EscapeString(label), typ, id, name, html.EscapeString(value), extra)
}

// askFirst is a button for a change that needs the current password, which it
// asks for in a dialog. fields is what the dialog asks for (HTML); without
// any the button does it at once.
func (p *Panel) askFirst(ctx *Context, id, action, button, class, title, fields string) string {
	esc := html.EscapeString
	csrf := p.csrfHiddenInput(ctx.Context, "")
	if fields == "" {
		return fmt.Sprintf(`<form method="POST" action="%s%s">%s<button type="submit" class="btn %s">%s</button></form>`, p.path, action, csrf, class, esc(button))
	}
	return fmt.Sprintf(`<button type="button" class="btn %s" data-dialog="%s" aria-haspopup="dialog">%s</button>
<dialog class="gf-dialog gf-dialog-small" id="%s" aria-labelledby="%s-title"><form method="POST" action="%s%s" class="gf-dialog-body">%s<h2 id="%s-title">%s</h2>%s
<div class="gf-dialog-buttons"><button type="button" class="btn btn-secondary" data-dialog-close>Cancel</button><button type="submit" class="btn btn-primary">Continue</button></div></form></dialog>`,
		class, id, esc(button), id, id, p.path, action, csrf, id, esc(title), fields)
}

func (p *Panel) renderProfile(ctx *Context, user auth.Authenticatable, status int, okMsg, errMsg string, old map[string]string) error {
	csrf := p.csrfHiddenInput(ctx.Context, "")
	var b strings.Builder
	b.WriteString(alertHTML("ok", okMsg))
	b.WriteString(alertHTML("err", errMsg))

	if p.accounts.Profile != nil {
		name, email, _ := p.accounts.Profile(ctx, user)
		if old != nil {
			name, email = old["name"], old["email"]
		}
		if p.accounts.UpdateProfile != nil {
			b.WriteString(accountCard("Profile", "", fmt.Sprintf(`<form method="POST" action="%s/profile">%s%s%s<button type="submit" class="btn btn-primary">Save profile</button></form>`,
				p.path, csrf, accountField("profile", "name", "Name", "text", name, `required autocomplete="name"`),
				accountField("profile", "email", "Email address", "email", email, `required autocomplete="email"`))))
		} else {
			b.WriteString(accountCard("Profile", "", accountField("profile", "name", "Name", "text", name, "readonly")+
				accountField("profile", "email", "Email address", "email", email, "readonly")))
		}
	}
	if p.canChangePassword() {
		b.WriteString(accountCard("Change password", "", fmt.Sprintf(`<form method="POST" action="%s/profile/password">%s%s%s%s<button type="submit" class="btn btn-primary">Change password</button></form>`,
			p.path, csrf,
			accountField("password", "current_password", "Current password", "password", "", `required autocomplete="current-password"`),
			accountField("password", "password", "New password", "password", "", `required minlength="8" autocomplete="new-password"`),
			accountField("password", "password_confirmation", "Confirm new password", "password", "", `required autocomplete="new-password"`))))
	}
	if p.twoFactorAvailable() {
		b.WriteString(p.twoFactorCard(ctx, user))
	}
	return p.renderAccountPage(ctx, status, "Your account", "", b.String())
}

// twoFactorCard is the two-factor part of Your account.
func (p *Panel) twoFactorCard(ctx *Context, user auth.Authenticatable) string {
	esc := html.EscapeString
	card := func(note, body string) string { return accountCard("Two-factor sign-in", note, body) }
	password := func(form string) string {
		if p.accounts.PasswordHash == nil {
			return ""
		}
		return accountField(form, "current_password", "Current password", "password", "", `required autofocus autocomplete="current-password"`)
	}
	sess := session.FromContext(ctx.Context)
	pending := ""
	if sess != nil {
		pending = sess.GetString(sessTwoFactorSetup)
	}
	secret, err := p.userTwoFactorSecret(ctx, user)
	switch {
	case err != nil:
		return card(twoFactorUnknown, "")
	case secret != "":
		off := password("two-factor-off")
		if off == "" { // the app keeps no passwords: a code instead
			off = accountField("two-factor-off", "code", "Code", "text", "", `required autofocus inputmode="numeric" maxlength="6" autocomplete="one-time-code"`)
		}
		body, buttons := "", ""
		if p.recoveryCodesAvailable() {
			body = p.recoveryCodesHTML(ctx, user)
			buttons = p.askFirst(ctx, "account-new-codes", "/profile/two-factor/recovery-codes", "Make new recovery codes", "btn-secondary", "Make new recovery codes", password("new-codes"))
		}
		buttons += p.askFirst(ctx, "account-two-factor-off", "/profile/two-factor/disable", "Turn off", "btn-secondary gf-btn-warn", "Turn off two-factor sign-in", off)
		return card("Two-factor sign-in is on.", body+`<div class="gf-account-buttons">`+buttons+`</div>`)
	case pending != "" && sess != nil:
		uri := p.totp.ProvisioningURI(p.totpAccountName(ctx, user), pending)
		return card("Add this key to your authenticator app, then enter the code it shows.", fmt.Sprintf(`<p class="gf-account-key" translate="no" data-otpauth="%s">%s</p>
<div class="gf-account-buttons"><button type="button" class="btn btn-secondary btn-sm" data-copy="%s">%sCopy key</button><a class="btn btn-secondary btn-sm" href="%s">Open in authenticator app</a></div>
<form method="POST" action="%s/profile/two-factor/confirm">%s%s<button type="submit" class="btn btn-primary">Turn on</button></form>`,
			esc(uri), esc(pending), esc(pending), icons.SVG("content_copy"), esc(uri), p.path, p.csrfHiddenInput(ctx.Context, ""),
			accountField("two-factor", "code", "Code", "text", "", `required inputmode="numeric" maxlength="6" autocomplete="one-time-code"`)))
	case p.sessionManager == nil:
		return card("Two-factor sign-in needs the panel to run on golaravel sessions (Panel.Sessions).", "")
	}
	return card("Ask for a code from an authenticator app when you sign in.",
		p.askFirst(ctx, "account-two-factor-on", "/profile/two-factor/enable", "Set up", "btn-primary", "Set up two-factor sign-in", password("two-factor-on")))
}

// recoveryCodesHTML is the user's recovery codes: new ones, shown once, and
// how many are left.
func (p *Panel) recoveryCodesHTML(ctx *Context, user auth.Authenticatable) string {
	var b strings.Builder
	if sess := session.FromContext(ctx.Context); sess != nil {
		if fresh := sess.GetString(sessRecoveryCodes); fresh != "" {
			sess.Forget(sessRecoveryCodes)
			codes := strings.Fields(fresh)
			b.WriteString(`<div class="gf-account-codes" data-recovery-codes><p>Save these recovery codes. Each one signs you in once if you lose your phone. They will not be shown again.</p><ul translate="no">`)
			for _, code := range codes {
				fmt.Fprintf(&b, `<li>%s</li>`, html.EscapeString(code))
			}
			fmt.Fprintf(&b, `</ul><button type="button" class="btn btn-secondary btn-sm" data-copy="%s">%sCopy codes</button></div>`,
				html.EscapeString(strings.Join(codes, "\n")), icons.SVG("content_copy"))
		}
	}
	left := 0
	if hashes, err := p.accounts.RecoveryCodes(ctx, user); err == nil {
		left = len(hashes)
	}
	fmt.Fprintf(&b, `<p class="gf-account-note">Recovery codes left: <strong>%d</strong></p>`, left)
	return b.String()
}

// handleSettings is the page of what this device remembers: appearance,
// language and the sidebar.
func (p *Panel) handleSettings(c *gcontext.Context) error {
	ctx, err := p.AuthorizeAccess(c)
	if err != nil {
		return err
	}
	var b strings.Builder
	if !p.themeLocked(ctx) {
		b.WriteString(accountCard("Appearance", "Light, dark, or follow this device.", themeSegments("gf-settings-theme")))
	}
	if len(p.locales) > 1 {
		b.WriteString(accountCard("Language", "", `<div class="gf-account-list">`+p.localeLinks(ctx, func(loc string, now bool) string {
			dot := "radio_button_unchecked"
			if now {
				dot = "radio_button_checked"
			}
			flag := ""
			if f := p.GetLocaleFlag(loc); f != "" {
				flag = `<i aria-hidden="true">` + f + `</i>`
			}
			return icons.SVG(dot) + `<span data-record="">` + html.EscapeString(p.GetLocaleLabel(loc)) + `</span>` + flag
		})+`</div>`))
	}
	if modes := p.SidebarModes(); len(modes) > 1 {
		of := make([]segment, 0, len(modes))
		for _, m := range modes {
			switch m {
			case SidebarIcons:
				of = append(of, segment{string(m), "view_sidebar", "Icons only"})
			case SidebarHidden:
				of = append(of, segment{string(m), "fullscreen", "Hidden"})
			default:
				of = append(of, segment{string(m), "menu_open", "Full"})
			}
		}
		b.WriteString(accountCard("Sidebar", "How the menu shows on wide screens.", segmentsHTML("sidebar", "gf-settings-sidebar", "Sidebar", of)))
	}
	if p.profileAvailable() && ctx.User() != nil && DelegationOf(ctx) == nil {
		b.WriteString(accountCard("Account", "", fmt.Sprintf(`<div class="gf-account-list"><a href="%s/profile">%s<span>Your account<small>Profile, password and two-factor sign-in</small></span>%s</a></div>`,
			p.path, icons.SVG("manage_accounts"), icons.SVG("chevron_right", "gf-flip"))))
	}
	if b.Len() == 0 {
		b.WriteString(`<p class="filament-description">Nothing to set up here.</p>`)
	}
	// marked before it is painted
	b.WriteString(`<script>if(window.Filament&&Filament.choices)Filament.choices.show()</script>`)
	return p.renderAccountPage(ctx, http.StatusOK, "Settings", "", b.String())
}
