// Package access is the screen where the people who run an app decide which
// accounts get a feature that isn't for everybody. golaravel's pkg/access
// keeps the requests; a button with a lock (forms.ActionLock) sends them.
package access

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/access"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
)

// Slug is the screen's address.
const Slug = "access-requests"

// Config sets the screen up. Store, Features, Names and CanManage are
// required.
type Config struct {
	Store *access.Store
	// Features are the names of the features by key. Requests for others are
	// left out.
	Features map[string]string
	// Names are the accounts' names by ID.
	Names func(ctx context.Context, ids []string) (map[string]string, error)
	// Accounts are the accounts access can be given to without a request.
	// nil: only those that asked.
	Accounts func(ctx context.Context) []forms.Option
	// CanManage reports who sees the screen and decides.
	CanManage func(ctx *filament.Context) bool
	// UserName is kept as the one who decided. Optional.
	UserName func(ctx *filament.Context) string
	// Decided hears of every decision, such as to email the account. Optional.
	Decided func(ctx context.Context, r access.Request)
	Group   string // menu group
	// Note is shown before access is given, such as what it costs. Optional.
	Note string
}

// Row is one request.
type Row struct {
	ID      string     `json:"id"`
	Account string     `json:"account"`
	Feature string     `json:"feature"`
	Status  string     `json:"status"`
	By      string     `json:"asked_by"`
	Asked   *time.Time `json:"asked"`
	Decider string     `json:"decided_by"`
	Decided *time.Time `json:"decided"`

	request access.Request
}

// What a request's status is called.
const (
	waiting = "Waiting"
	allowed = "Allowed"
	refused = "Not allowed"
)

var statuses = map[access.State]string{access.Asked: waiting, access.Granted: allowed, access.Refused: refused}

// Screen is the list of requests, with buttons to allow and refuse them.
func Screen(cfg Config) (*filament.BaseResource[*Row], error) {
	if cfg.Store == nil || len(cfg.Features) == 0 || cfg.Names == nil || cfg.CanManage == nil {
		return nil, errors.New("access: Config needs Store, Features, Names and CanManage")
	}
	may := func(ctx *filament.Context) bool { return ctx != nil && cfg.CanManage(ctx) }
	rows := func(ctx context.Context) ([]*Row, error) {
		list, _, err := cfg.Store.List(ctx, access.Query{})
		if err != nil {
			return nil, err
		}
		list = slices.DeleteFunc(list, func(r access.Request) bool { return cfg.Features[r.Feature] == "" })
		ids := make([]string, len(list))
		for i, r := range list {
			ids[i] = r.Account
		}
		names, err := cfg.Names(ctx, ids)
		if err != nil {
			return nil, err
		}
		out := make([]*Row, len(list))
		for i, r := range list {
			out[i] = &Row{ID: r.Feature + ":" + r.Account, Account: cmp.Or(names[r.Account], r.Account), Feature: cfg.Features[r.Feature],
				Status: statuses[r.State], By: r.AskedBy, Asked: at(r.AskedAt), Decider: r.DecidedBy, Decided: at(r.DecidedAt), request: r}
		}
		return out, nil
	}
	decide := func(ctx context.Context, account, feature string, to access.State) error {
		fc := filament.FromContext(ctx)
		if !may(fc) {
			return filament.ErrForbidden
		}
		by := ""
		if cfg.UserName != nil {
			by = cfg.UserName(fc)
		}
		if err := cfg.Store.Decide(ctx, account, feature, to, by); err != nil {
			return err
		}
		if cfg.Decided != nil {
			r, err := cfg.Store.Get(ctx, account, feature)
			if err != nil {
				return err
			}
			cfg.Decided(ctx, r)
		}
		return nil
	}
	action := func(name, label, icon string, to access.State) *tables.TableAction[*Row] {
		return tables.Action[*Row](name).Label(label).Icon("heroicon-" + icon).RequiresConfirmation().ModalHeading(label).
			Authorize(func(ctx context.Context, _ *Row) bool { return may(filament.FromContext(ctx)) }).
			Handle(func(ctx context.Context, r *Row, _ map[string]any) error {
				return decide(ctx, r.request.Account, r.request.Feature, to)
			})
	}

	res := filament.NewResource[*Row](Slug)
	res.ModelName("Access request").PluralModelName("Access requests").
		NavigationGroup(cfg.Group).NavigationIcon("lock-open").
		RecordID(func(r *Row) string { return r.ID }).
		CanViewAny(may).CanView(func(ctx *filament.Context, _ *Row) bool { return may(ctx) }).
		CanCreate(func(ctx *filament.Context) bool { return cfg.Accounts != nil && may(ctx) }).
		CanEdit(func(*filament.Context, *Row) bool { return false }).
		CanDelete(func(*filament.Context, *Row) bool { return false }).
		CanDeleteAny(func(*filament.Context) bool { return false }).
		NavigationBadge(func(ctx *filament.Context) string {
			if !may(ctx) {
				return ""
			}
			list, err := rows(ctx.GoContext())
			if err != nil {
				slog.ErrorContext(ctx.GoContext(), "access: requests", "error", err)
			}
			n := 0
			for _, r := range list {
				if r.request.State == access.Asked {
					n++
				}
			}
			if n == 0 {
				return ""
			}
			return strconv.Itoa(n)
		}).
		Tabs(&filament.ResourceTab{Key: "all", Label: "All"},
			&filament.ResourceTab{Key: "waiting", Label: waiting, Query: map[string]string{"show": string(access.Asked)}},
			&filament.ResourceTab{Key: "allowed", Label: allowed, Query: map[string]string{"show": string(access.Granted)}})
	res.Table(func(t *tables.Table[*Row]) *tables.Table[*Row] {
		allow := action("allow", "Allow", "check-circle", access.Granted).Color("success").SuccessMessage("Allowed").
			Visible(func(r *Row) bool { return r.request.State != access.Granted })
		if cfg.Note != "" {
			allow.ModalDescription(cfg.Note)
		}
		return t.Columns(
			tables.TextColumn[*Row]("account").Label("Customer").Weight("bold").Searchable(),
			tables.TextColumn[*Row]("feature").Label("Feature"),
			tables.BadgeColumn[*Row]("status").Label("Status").Colors(map[string]string{waiting: "warning", allowed: "success", refused: "gray"}),
			tables.TextColumn[*Row]("asked_by").Label("Asked by"),
			tables.TextColumn[*Row]("asked").Label("Asked").DateTime(),
			tables.TextColumn[*Row]("decided_by").Label("Decided by").Toggleable(),
			tables.TextColumn[*Row]("decided").Label("Decided").DateTime().Toggleable(),
		).Actions(
			allow,
			action("refuse", "Refuse", "x-circle", access.Refused).Color("danger").SuccessMessage("Refused").
				Visible(func(r *Row) bool { return r.request.State == access.Asked }),
			action("take-back", "Take access back", "lock-closed", access.Refused).Color("danger").SuccessMessage("Access taken back").
				Visible(func(r *Row) bool { return r.request.State == access.Granted }),
		)
	})
	res.Form(func(f *forms.Form) *forms.Form {
		var features []forms.Option
		for k, label := range cfg.Features {
			features = append(features, forms.Option{Value: k, Label: label})
		}
		slices.SortFunc(features, func(a, b forms.Option) int { return strings.Compare(a.Label, b.Label) })
		feature := forms.Select("feature").Label("Feature").OptionList(features...).Required()
		if len(features) == 1 {
			feature.Default(features[0].Value)
		}
		return f.Schema(forms.Section("Give access").Description("For a customer who didn't ask in the app.").Schema(
			forms.Select("account").Label("Customer").Required().Searchable().OptionsUsing(cfg.accounts), feature))
	})
	res.OnList(func(ctx *filament.Context, search, _, _ string, page, perPage int, filters map[string]string) ([]*Row, int, error) {
		if !may(ctx) {
			return nil, 0, nil
		}
		list, err := rows(ctx.GoContext())
		if err != nil {
			return nil, 0, err
		}
		search = strings.ToLower(strings.TrimSpace(search))
		list = slices.DeleteFunc(list, func(r *Row) bool {
			return filters["show"] != "" && filters["show"] != string(r.request.State) ||
				!strings.Contains(strings.ToLower(r.Account+" "+r.Feature+" "+r.By), search)
		})
		total := len(list)
		if perPage > 0 {
			from := min((max(page, 1)-1)*perPage, total)
			list = list[from:min(from+perPage, total)]
		}
		return list, total, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*Row, error) {
		if !may(ctx) {
			return nil, filament.ErrForbidden
		}
		list, err := rows(ctx.GoContext())
		if err != nil {
			return nil, err
		}
		for _, r := range list {
			if r.ID == id {
				return r, nil
			}
		}
		return nil, filament.ErrRecordNotFound
	})
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error {
		account, _ := data["account"].(string)
		feature, _ := data["feature"].(string)
		if !slices.ContainsFunc(cfg.accounts(ctx.GoContext()), func(o forms.Option) bool { return o.Value == account }) {
			return &forms.ValidationError{Errors: map[string]string{"account": "Choose a customer."}}
		}
		if cfg.Features[feature] == "" {
			return &forms.ValidationError{Errors: map[string]string{"feature": "Choose a feature."}}
		}
		if err := decide(ctx.GoContext(), account, feature, access.Granted); err != nil {
			return err
		}
		filament.SetCreatedID(ctx, feature+":"+account)
		return nil
	})
	return res, nil
}

func (c Config) accounts(ctx context.Context) []forms.Option {
	if c.Accounts == nil {
		return nil
	}
	return c.Accounts(ctx)
}

func at(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}
