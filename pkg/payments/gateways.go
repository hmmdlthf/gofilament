package payments

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/golaravel/pkg/payment"
)

// settingSep joins a driver and a setting name into a form field name, so
// two drivers can both have a "secret_key".
const settingSep = "__"

// SettingField is the form field holding a driver setting of the mode the
// gateway runs in. API clients may keep sending it; forms use the per-mode
// fields of ModeSettingField.
func SettingField(driver, setting string) string { return driver + settingSep + setting }

// ModeSettingField is the form field holding a driver setting of one key
// set: "stripe__test__secret_key", "stripe__live__secret_key".
func ModeSettingField(driver string, mode payment.Mode, setting string) string {
	return driver + settingSep + string(mode) + settingSep + setting
}

var modes = []payment.Mode{payment.ModeTest, payment.ModeLive}

// GatewayRow is a configured gateway as the panel shows it. Its settings are
// flattened into "<driver>__<setting>" keys; secrets are never included.
type GatewayRow struct {
	ID          string
	Name        string
	Driver      string
	DriverLabel string
	Mode        payment.Mode
	Enabled     bool
	AutoCapture bool
	WebhookURL  string
	Features    string
	Settings    map[string]string
	// ModeSettings are the non-secret settings of each key set.
	ModeSettings map[payment.Mode]map[string]string
	// TenantID owns the gateway (empty: the platform).
	TenantID string
}

// MarshalJSON flattens the row for forms, tables and the API.
func (g *GatewayRow) MarshalJSON() ([]byte, error) {
	m := map[string]any{
		"id": g.ID, "name": g.Name, "driver": g.Driver, "driver_label": g.DriverLabel, "mode": string(g.Mode),
		"enabled": g.Enabled, "auto_capture": g.AutoCapture, "webhook_url": g.WebhookURL, "features": g.Features,
		"tenant_id": g.TenantID,
	}
	for k, v := range g.Settings {
		m[SettingField(g.Driver, k)] = v
	}
	for mode, set := range g.ModeSettings {
		for k, v := range set {
			m[ModeSettingField(g.Driver, mode, k)] = v
		}
	}
	return json.Marshal(m)
}

func featureList(d *payment.Driver) string {
	var out []string
	f := d.Features
	add := func(on bool, s string) {
		if on {
			out = append(out, s)
		}
	}
	add(f.Installments, "Pay later")
	add(f.Refunds, "Refunds")
	add(f.Capture, "Capture")
	add(f.Preapproval && f.Charging, "Saved cards")
	add(f.Subscriptions, "Subscriptions")
	add(f.StatusLookup, "Status sync")
	return strings.Join(out, ", ")
}

func gatewayRow(ctx context.Context, m *payment.Manager, g *payment.GatewayConfig) *GatewayRow {
	row := &GatewayRow{ID: g.ID, Name: g.Name, Driver: g.Driver, DriverLabel: g.Driver, Mode: g.Mode,
		Enabled: g.Enabled, AutoCapture: g.AutoCapture, WebhookURL: m.URLFor(ctx, g.TenantID, "webhooks/"+g.ID),
		TenantID: g.TenantID, Settings: map[string]string{}, ModeSettings: map[payment.Mode]map[string]string{}}
	d, ok := m.Registry().Driver(g.Driver)
	if ok {
		row.DriverLabel, row.Features = d.Label, featureList(d)
	}
	public := func(set map[string]string) map[string]string {
		out := map[string]string{}
		for k, v := range set {
			if ok {
				if f, found := d.Field(k); found && f.Secret() {
					continue // write-only
				}
			}
			out[k] = v
		}
		return out
	}
	row.Settings = public(g.Settings)
	for mode, set := range g.ModeSettings {
		row.ModeSettings[mode] = public(set)
	}
	return row
}

// sandboxHelp is the text shown on a driver's sandbox key section.
func sandboxHelp(d *payment.Driver) string {
	sb := d.Sandbox
	if sb == nil {
		return "Keys for " + d.Label + "'s sandbox: no real money moves."
	}
	parts := []string{"Keys for " + d.Label + "'s sandbox: no real money moves."}
	if sb.KeysURL != "" {
		parts = append(parts, "Get them at "+sb.KeysURL+".")
	}
	parts = append(parts, sb.Notes...)
	if len(sb.Cards) > 0 {
		var cards []string
		for _, c := range sb.Cards {
			cards = append(cards, c.Number+": "+c.Result)
		}
		parts = append(parts, "Test cards: "+strings.Join(cards, "; ")+".")
	}
	if sb.Webhooks != "" {
		parts = append(parts, "Webhooks while testing: "+sb.Webhooks)
	}
	if sb.DocsURL != "" {
		parts = append(parts, "Testing guide: "+sb.DocsURL)
	}
	return strings.Join(parts, " ")
}

// driverSettingsForm builds one section per installed driver, shown only
// while that driver is selected.
func driverSections(m *payment.Manager) []forms.Component {
	var out []forms.Component
	for _, d := range m.Drivers() {
		for _, mode := range modes {
			if mode == payment.ModeLive && d.Name == "test" {
				continue // the test gateway never runs live
			}
			out = append(out, driverSection(d, mode))
		}
	}
	return out
}

// driverSection is one key set of a driver. Required settings are checked
// when saving: the set the gateway runs in must be complete, the other one
// may be filled in later.
func driverSection(d *payment.Driver, mode payment.Mode) forms.Component {
	{
		var fields []forms.Component
		for _, f := range d.Fields {
			name := ModeSettingField(d.Name, mode, f.Name)
			help := f.Help
			switch f.Type {
			case payment.FieldSecret:
				in := forms.TextInput(name).Label(f.Label).Password().Placeholder(f.Placeholder)
				if help != "" {
					help += " "
				}
				in.HelperText(help + "Leave blank to keep the saved value.")
				fields = append(fields, in)
			case payment.FieldSelect:
				sel := forms.Select(name).Label(f.Label).Options(f.Options)
				if f.Default != "" {
					sel.Default(f.Default)
				}
				sel.HelperText(help)
				fields = append(fields, sel)
			case payment.FieldToggle:
				tg := forms.Toggle(name).Label(f.Label).Default(f.Default == "true").HelperText(help)
				fields = append(fields, tg)
			case payment.FieldTextarea:
				ta := forms.Textarea(name).Label(f.Label).Placeholder(f.Placeholder)
				ta.HelperText(help)
				fields = append(fields, ta)
			default:
				in := forms.TextInput(name).Label(f.Label).Placeholder(f.Placeholder).HelperText(help)
				if f.Default != "" {
					in.Default(f.Default)
				}
				fields = append(fields, in)
			}
		}
		if mode == payment.ModeTest {
			// "<driver>__<setting>" (the set the gateway runs in) stays accepted
			// from API clients written before key sets
			for _, f := range d.Fields {
				fields = append(fields, forms.Hidden(SettingField(d.Name, f.Name)))
			}
		}
		title, desc := d.Label+" sandbox keys", sandboxHelp(d)
		if mode == payment.ModeLive {
			title = d.Label + " live keys"
			desc = "Used once the gateway is switched to live, after the go-live checklist passes. " +
				"Fill them in while you test; they are checked against the provider then."
			if d.Website != "" {
				desc += " " + d.Website
			}
		}
		return forms.Section(title).Description(desc).Columns(2).VisibleWhen("driver", d.Name).Schema(fields...)
	}
}

func boolOf(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return x == "1" || x == "true" || x == "on"
	}
	return false
}

func strOf(v any) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

// configFromData turns submitted form data into a gateway config.
func configFromData(m *payment.Manager, id string, data map[string]any) (*payment.GatewayConfig, error) {
	g := &payment.GatewayConfig{
		ID: id, Driver: strOf(data["driver"]), Name: strOf(data["name"]),
		Enabled: boolOf(data["enabled"]), AutoCapture: boolOf(data["auto_capture"]),
		Mode: payment.Mode(strOf(data["mode"])), Settings: map[string]string{},
	}
	d, ok := m.Registry().Driver(g.Driver)
	if !ok {
		return nil, fmt.Errorf("choose a payment driver")
	}
	value := func(f payment.Field, v any) string {
		if f.Type == payment.FieldToggle {
			return fmt.Sprint(boolOf(v))
		}
		return strOf(v)
	}
	set := func(mode payment.Mode, name, v string) {
		if g.ModeSettings == nil {
			g.ModeSettings = map[payment.Mode]map[string]string{}
		}
		if g.ModeSettings[mode] == nil {
			g.ModeSettings[mode] = map[string]string{}
		}
		g.ModeSettings[mode][name] = v
	}
	for _, f := range d.Fields {
		for _, mode := range modes {
			if v, ok := data[ModeSettingField(d.Name, mode, f.Name)]; ok {
				set(mode, f.Name, value(f, v))
			}
		}
	}
	// a "<driver>__<setting>" value is for the mode the gateway is saved in;
	// blank ones (hidden form fields, a kept secret) change nothing
	mode := g.Mode
	if mode == "" {
		mode = payment.ModeTest
	}
	for _, f := range d.Fields {
		if v, ok := data[SettingField(d.Name, f.Name)]; ok {
			if val := value(f, v); val != "" && !(f.Type == payment.FieldToggle && !boolOf(v) && g.ModeSettings[mode][f.Name] != "") {
				set(mode, f.Name, val)
			}
		}
	}
	g.Settings = nil // the per-mode sets say it all
	return g, nil
}

// fieldError reports a save problem against a form field.
func fieldError(field string, err error) error {
	return &forms.ValidationError{Errors: map[string]string{field: strings.TrimPrefix(err.Error(), "payment: ")}}
}

// GatewaysResource is the "Payment Gateways" resource.
func GatewaysResource(m *payment.Manager, opts ...Option) *filament.BaseResource[*GatewayRow] {
	o := newOptions(opts)
	res := filament.NewResource[*GatewayRow]("payment-gateways").
		ModelName("Payment Gateway").
		PluralModelName("Payment Gateways").
		NavigationGroup(Group).
		NavigationIcon("heroicon-credit-card").
		NavigationSort(90).
		RecordID(func(g *GatewayRow) string { return g.ID })
	if o.all {
		res.CanCreate(func(*filament.Context) bool { return false }).
			CanEdit(func(*filament.Context, *GatewayRow) bool { return false }).
			CanDelete(func(*filament.Context, *GatewayRow) bool { return false }).
			CanDeleteAny(func(*filament.Context) bool { return false })
	}

	driverOptions := func() map[string]string {
		opts := map[string]string{}
		for _, d := range m.Drivers() {
			opts[d.Name] = d.Label
		}
		return opts
	}
	// save changes the gateway's mode and keeps everything else
	setMode := func(ctx context.Context, g *GatewayRow, mode payment.Mode) error {
		cur, err := m.GatewayConfig(ctx, g.ID)
		if err != nil {
			return err
		}
		err = m.SaveGateway(ctx, &payment.GatewayConfig{ID: cur.ID, Driver: cur.Driver, Name: cur.Name,
			Enabled: cur.Enabled, AutoCapture: cur.AutoCapture, Sort: cur.Sort, Mode: mode})
		return trimErr(err)
	}
	inTest := func(g *GatewayRow) bool { return g.Mode != payment.ModeLive && !o.all }

	res.Table(func(t *tables.Table[*GatewayRow]) *tables.Table[*GatewayRow] {
		cols := []tables.ColumnRenderer[*GatewayRow]{
			tables.TextColumn[*GatewayRow]("name").Label("Name").Weight("bold").Searchable(),
			tables.TextColumn[*GatewayRow]("driver_label").Label("Gateway"),
			tables.BadgeColumn[*GatewayRow]("mode").Label("Mode").
				Colors(map[string]string{"live": "success", "test": "warning"}).
				Labels(map[string]string{"live": "Live", "test": "Test"}),
			tables.BadgeColumn[*GatewayRow]("enabled").Label("Status").
				Value(func(g *GatewayRow) any {
					if g.Enabled {
						return "enabled"
					}
					return "disabled"
				}).
				Colors(map[string]string{"enabled": "success", "disabled": "gray"}).
				Labels(map[string]string{"enabled": "Enabled", "disabled": "Disabled"}),
			tables.TextColumn[*GatewayRow]("features").Label("Supports").ToggledHiddenByDefault(true),
			tables.TextColumn[*GatewayRow]("webhook_url").Label("Webhook URL").Copyable().ToggledHiddenByDefault(true),
		}
		if o.all {
			cols = append([]tables.ColumnRenderer[*GatewayRow]{tables.TextColumn[*GatewayRow]("tenant_id").Label("Tenant").
				Value(func(g *GatewayRow) any { return payment.Pick(g.TenantID, "Platform") })}, cols...)
		}
		return t.Columns(cols...).Actions(
			tables.EditAction[*GatewayRow](),
			tables.Action[*GatewayRow]("test").Label("Test connection").Icon("heroicon-signal").
				Handle(func(ctx context.Context, g *GatewayRow, _ map[string]any) error {
					err := m.TestGateway(o.ctx(ctx), g.ID)
					if errors.Is(err, payment.ErrNotSupported) {
						return fmt.Errorf("%s has no connection test; make a test payment instead", g.DriverLabel)
					}
					if err != nil {
						return fmt.Errorf("connection failed: %s", strings.TrimPrefix(err.Error(), "payment: "))
					}
					return nil
				}).
				SuccessMessage("Connected"),
			tables.Action[*GatewayRow]("go_live_checklist").Label("Go-live checklist").Icon("heroicon-clipboard-document-check").
				Visible(inTest).
				Handle(func(ctx context.Context, g *GatewayRow, _ map[string]any) error {
					cl, err := m.ReadyForLive(o.ctx(ctx), g.ID)
					if err != nil {
						return trimErr(err)
					}
					if !cl.Ready {
						return fmt.Errorf("not ready for live yet: %s", strings.Join(cl.Missing(), "; "))
					}
					return nil
				}).
				SuccessMessage("Every check passed: the gateway can switch to live"),
			tables.Action[*GatewayRow]("switch_live").Label("Switch to live").Icon("heroicon-bolt").Color("success").
				Visible(func(g *GatewayRow) bool { return inTest(g) && g.Driver != "test" }).
				RequiresConfirmation().
				ModalDescription("Customers will pay with real money through the live keys. The go-live checklist must pass first.").
				Handle(func(ctx context.Context, g *GatewayRow, _ map[string]any) error {
					return setMode(o.ctx(ctx), g, payment.ModeLive)
				}).
				SuccessMessage("The gateway is live"),
			tables.Action[*GatewayRow]("switch_test").Label("Back to sandbox").Icon("heroicon-beaker").Color("warning").
				Visible(func(g *GatewayRow) bool { return g.Mode == payment.ModeLive && !o.all }).
				RequiresConfirmation().
				ModalDescription("Checkout switches to the sandbox keys: customers can no longer really pay through this gateway.").
				Handle(func(ctx context.Context, g *GatewayRow, _ map[string]any) error {
					return setMode(o.ctx(ctx), g, payment.ModeTest)
				}).
				SuccessMessage("The gateway uses its sandbox keys"),
			tables.Action[*GatewayRow]("skip_check").Label("Skip a check").Icon("heroicon-forward").
				Visible(func(g *GatewayRow) bool { return inTest(g) && g.Driver != "test" }).
				ModalHeading("Skip a go-live check").
				ModalDescription("Mark a check done by hand. Your name and the reason are recorded.").
				Form(func(f *forms.Form) *forms.Form {
					return f.Schema(
						forms.Select("check").Label("Check").Required().Options(map[string]string{
							payment.CheckLiveConnection: "Live keys accepted", payment.CheckWebhook: "Webhook received",
							payment.CheckSandboxPayment: "Sandbox payment", payment.CheckSandboxRefund: "Sandbox refund",
							payment.CheckSandboxRecurring: "Sandbox recurring charge", payment.CheckHTTPS: "HTTPS"}),
						forms.Textarea("reason").Label("Why").Required(),
					)
				}).
				Handle(func(ctx context.Context, g *GatewayRow, data map[string]any) error {
					by := "unknown"
					if fc := filament.FromContext(ctx); fc != nil && fc.User() != nil {
						by = fc.User().GetAuthIdentifier()
						if u, ok := fc.User().(interface{ GetEmail() string }); ok && u.GetEmail() != "" {
							by = u.GetEmail()
						}
					}
					return trimErr(m.OverrideCheck(o.ctx(ctx), g.ID, strOf(data["check"]), by, strOf(data["reason"])))
				}).
				SuccessMessage("Check skipped"),
			tables.Action[*GatewayRow]("clear_test_data").Label("Clear test data").Icon("heroicon-trash").Color("danger").
				Visible(inTest).
				RequiresConfirmation().
				ModalDescription("Deletes every test-mode payment, saved card and subscription of this account, through any gateway. Live records are kept.").
				Handle(func(ctx context.Context, _ *GatewayRow, _ map[string]any) error {
					_, err := m.ClearTestData(o.ctx(ctx))
					return trimErr(err)
				}).
				SuccessMessage("Test data cleared"),
			tables.DeleteAction[*GatewayRow](),
		)
	})

	res.Form(func(f *forms.Form) *forms.Form {
		keyHelp := "Lowercase letters, digits, - and _. Used in the webhook URL: " + m.URL("webhooks/<key>") + ". It cannot change later."
		if m.Tenancy() {
			keyHelp = "Leave blank: a key is generated, and the webhook URL is shown once the gateway is saved."
		}
		key := forms.TextInput("id").Label("Key").Placeholder("stripe").HelperText(keyHelp)
		if !m.Tenancy() {
			key.Required()
		}
		mode := forms.Select("mode").Label("Mode").Options(map[string]string{"test": "Test (sandbox keys)", "live": "Live (live keys)"}).
			Default("test").Required()
		mode.HelperText("New gateways start in the sandbox. Switching to live needs the go-live checklist to pass.")
		schema := []forms.Component{
			forms.Section("Gateway").Columns(2).Schema(
				forms.Select("driver").Label("Payment gateway").Options(driverOptions()).Required(),
				key,
				forms.TextInput("name").Label("Name at checkout").Placeholder("Card payment"),
				mode,
				forms.Toggle("enabled").Label("Enabled").HelperText("Offer it to customers at checkout."),
				forms.Toggle("auto_capture").Label("Capture automatically").
					HelperText("For gateways that authorize first (Tabby, Tamara, manual-capture Stripe)."),
			),
		}
		return f.Schema(append(schema, driverSections(m)...)...)
	})

	res.OnList(func(ctx *filament.Context, search, sortCol, sortDir string, page, perPage int, _ map[string]string) ([]*GatewayRow, int, error) {
		gctx := o.ctx(ctx.GoContext())
		gs, err := m.GatewayConfigs(gctx)
		if err != nil {
			return nil, 0, err
		}
		q := strings.ToLower(strings.TrimSpace(search))
		var rows []*GatewayRow
		for _, g := range gs {
			row := gatewayRow(gctx, m, g)
			if q != "" && !strings.Contains(strings.ToLower(row.Name+" "+row.ID+" "+row.DriverLabel+" "+row.TenantID), q) {
				continue
			}
			rows = append(rows, row)
		}
		if sortCol == "name" {
			sort.SliceStable(rows, func(i, j int) bool { return (rows[i].Name < rows[j].Name) != (sortDir == "desc") })
		}
		return pageOf(rows, page, perPage), len(rows), nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*GatewayRow, error) {
		gctx := o.ctx(ctx.GoContext())
		g, err := m.GatewayConfig(gctx, id)
		if err != nil {
			return nil, err
		}
		return gatewayRow(gctx, m, g), nil
	})
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error {
		gctx := o.ctx(ctx.GoContext())
		id := strOf(data["id"])
		if id != "" && !m.Tenancy() {
			if _, err := m.GatewayConfig(gctx, id); err == nil {
				return fieldError("id", fmt.Errorf("a gateway with the key %q already exists", id))
			}
		}
		if m.Tenancy() {
			id = "" // generated: a tenant's gateway ids must not be guessable
		}
		g, err := configFromData(m, id, data)
		if err != nil {
			return fieldError("driver", err)
		}
		if err := m.SaveGateway(gctx, g); err != nil {
			field := "id"
			if m.Tenancy() || errors.Is(err, payment.ErrNotReadyForLive) || errors.Is(err, payment.ErrLiveNotAllowed) {
				field = "mode"
			}
			return fieldError(field, err)
		}
		return nil
	})
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error {
		gctx := o.ctx(ctx.GoContext())
		cur, err := m.GatewayConfig(gctx, id)
		if err != nil {
			return err
		}
		if nid := strOf(data["id"]); nid != "" && nid != id {
			return fieldError("id", errors.New("the key cannot change: gateways call back on it. Create a new gateway instead"))
		}
		// a partial update (the API, an inline edit) keeps what it leaves out
		full := map[string]any{"driver": cur.Driver, "name": cur.Name, "mode": string(cur.Mode),
			"enabled": cur.Enabled, "auto_capture": cur.AutoCapture}
		for mode, set := range cur.ModeSettings {
			for k, v := range set {
				full[ModeSettingField(cur.Driver, mode, k)] = v
			}
		}
		for k, v := range data {
			full[k] = v
		}
		g, err := configFromData(m, id, full)
		if err != nil {
			return fieldError("driver", err)
		}
		g.Sort = cur.Sort
		if err := m.SaveGateway(gctx, g); err != nil {
			field := "driver"
			if errors.Is(err, payment.ErrNotReadyForLive) || errors.Is(err, payment.ErrLiveNotAllowed) {
				field = "mode"
			}
			return fieldError(field, err)
		}
		return nil
	})
	res.OnDelete(func(ctx *filament.Context, id string) error {
		return m.DeleteGateway(o.ctx(ctx.GoContext()), id)
	})
	res.NavigationBadge(func(ctx *filament.Context) string {
		if on, err := m.InTestMode(o.ctx(ctx.GoContext())); err == nil && on && !o.all {
			return "Test"
		}
		return ""
	})
	return res
}

func pageOf[T any](rows []T, page, perPage int) []T {
	if perPage <= 0 {
		return rows
	}
	if page < 1 {
		page = 1
	}
	start := (page - 1) * perPage
	if start >= len(rows) {
		return nil
	}
	end := min(start+perPage, len(rows))
	return rows[start:end]
}
