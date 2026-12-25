package panelthemes

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/paneltheme"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
)

// SlugSeasons is the slug of the seasonal looks screen.
const SlugSeasons = "seasonal-looks"

// SeasonActions are the screen's actions, for MCPActions.
var SeasonActions = []string{"decorate", "undecorate"}

// SeasonConfig configures the screen to decorate accounts. All but the
// optional ones are required.
type SeasonConfig struct {
	Seasons *Seasons
	// Owner is the account the signed-in user decorates others as ("":
	// none). An operator above all accounts uses a name of its own.
	Owner func(ctx *filament.Context) string
	// Accounts are the ones the user may decorate.
	Accounts *Customers
	// Above are the accounts that may decorate an account, nearest first,
	// as in Wearer.
	Above func(ctx context.Context, account string) []string
	// Now is the current time where an account is (nil: the server's).
	Now func(ctx context.Context, account string) time.Time

	// CanView decides who sees the screen, CanManage who changes things
	// (nil: everyone with an account).
	CanView, CanManage func(ctx *filament.Context) bool
	// Group is the menu group ("Settings" when empty).
	Group string
}

// SeasonRow is an account with the seasonal look it was given.
type SeasonRow struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Look   string `json:"look"`
	From   string `json:"from"`
	Until  string `json:"until"`
	Status string `json:"status"`
}

// What SeasonRow.Status says.
const (
	SeasonShowing = "Showing"
	SeasonPlanned = "Planned"
	SeasonEnded   = "Ended"
	SeasonOff     = "Turned off by them"
	SeasonOther   = "Another look shows"
)

// SeasonScreen is the screen to put a seasonal look on single accounts. Add
// .MCP(…) to let AI apps use it, with SeasonActions.
func SeasonScreen(cfg SeasonConfig) (*filament.BaseResource[*SeasonRow], error) {
	if cfg.Seasons == nil || cfg.Owner == nil || cfg.Above == nil ||
		cfg.Accounts == nil || cfg.Accounts.List == nil || cfg.Accounts.Find == nil {
		return nil, errors.New("panelthemes: SeasonConfig needs Seasons, Owner, Accounts and Above")
	}
	c := cfg.Accounts
	sees := func(ctx *filament.Context) bool {
		return ctx != nil && cfg.Owner(ctx) != "" && (cfg.CanView == nil || cfg.CanView(ctx))
	}
	manages := func(ctx context.Context, _ *SeasonRow) bool {
		fctx := filament.FromContext(ctx)
		return sees(fctx) && (cfg.CanManage == nil || cfg.CanManage(fctx))
	}
	now := func(ctx context.Context, account string) time.Time {
		if cfg.Now != nil {
			return cfg.Now(ctx, account)
		}
		return time.Now()
	}
	row := func(ctx *filament.Context, one Customer) (*SeasonRow, error) {
		r := &SeasonRow{ID: one.ID, Name: one.Name}
		goctx := ctx.GoContext()
		d, ok, err := cfg.Seasons.Given(goctx, cfg.Owner(ctx), one.ID)
		if err != nil || !ok {
			return r, err
		}
		r.Look, r.From, r.Until = d.Name, d.From, d.Until
		at := now(goctx, one.ID)
		switch day := at.Format(time.DateOnly); {
		case day < d.From:
			r.Status = SeasonPlanned
		case day > d.Until:
			r.Status = SeasonEnded
		default:
			off, err := cfg.Seasons.Off(goctx, one.ID, d.Key)
			if err != nil {
				return nil, err
			}
			shown, _, err := cfg.Seasons.Showing(goctx, one.ID, at, cfg.Above(goctx, one.ID)...)
			if err != nil {
				return nil, err
			}
			r.Status = SeasonShowing
			if shown.By != d.By {
				r.Status = SeasonOther
			} else if off {
				r.Status = SeasonOff
			}
		}
		return r, nil
	}

	one := cmp.Or(c.One, "Customer")
	no := func(*filament.Context, *SeasonRow) bool { return false }
	res := filament.NewResource[*SeasonRow](SlugSeasons)
	res.ModelName("Seasonal look").PluralModelName("Seasonal looks").
		NavigationGroup(cmp.Or(cfg.Group, "Settings")).NavigationIcon("heroicon-sparkles").
		RecordID(func(r *SeasonRow) string { return r.ID }).
		CanViewAny(sees).CanView(func(ctx *filament.Context, _ *SeasonRow) bool { return sees(ctx) }).
		CanCreate(func(*filament.Context) bool { return false }).CanEdit(no).CanDelete(no).
		CanDeleteAny(func(*filament.Context) bool { return false })
	res.Table(func(t *tables.Table[*SeasonRow]) *tables.Table[*SeasonRow] {
		column := func(name, label string, v func(*SeasonRow) string) *tables.TextColumnDef[*SeasonRow] {
			return tables.TextColumn[*SeasonRow](name).Label(label).Value(func(r *SeasonRow) any { return v(r) })
		}
		return t.Columns(
			column("name", one, func(r *SeasonRow) string { return r.Name }).Weight("bold").Searchable(),
			column("look", "Seasonal look", func(r *SeasonRow) string { return r.Look }),
			column("from", "First day", func(r *SeasonRow) string { return longDay(r.From) }),
			column("until", "Last day", func(r *SeasonRow) string { return longDay(r.Until) }),
			tables.BadgeColumn[*SeasonRow]("status").Label("Status").
				Colors(map[string]string{SeasonShowing: "success", SeasonPlanned: "info", SeasonOff: "warning"}).
				Value(func(r *SeasonRow) any { return r.Status }),
		).Actions(
			tables.Action[*SeasonRow]("decorate").Label("Choose seasonal look").Icon("sparkles").
				ModalDescription("It goes on top of their theme and ends by itself. They can turn it off.").
				Form(seasonForm).Authorize(manages).
				Handle(func(ctx context.Context, r *SeasonRow, data map[string]any) error {
					fctx := filament.FromContext(ctx)
					if fctx == nil || r == nil {
						return filament.ErrForbidden
					}
					d, err := cfg.Seasons.Put(ctx, cfg.Owner(fctx), r.ID, text(data["season"]), dayOf(data["from"]), dayOf(data["until"]), now(ctx, r.ID))
					if err != nil {
						return err
					}
					return filament.ActionNotice(r.Name + " has the " + d.Name + " look from " + longDay(d.From) + " to " + longDay(d.Until))
				}),
			tables.Action[*SeasonRow]("undecorate").Label("Take off").Icon("x-circle").Authorize(manages).
				Visible(func(r *SeasonRow) bool { return r.Look != "" }).
				Handle(func(ctx context.Context, r *SeasonRow, _ map[string]any) error {
					fctx := filament.FromContext(ctx)
					if fctx == nil || r == nil {
						return filament.ErrForbidden
					}
					return cfg.Seasons.Remove(ctx, cfg.Owner(fctx), r.ID)
				}).SuccessMessage("Seasonal look taken off"),
		)
	})
	res.OnList(func(ctx *filament.Context, search, _, _ string, page, perPage int, _ map[string]string) ([]*SeasonRow, int, error) {
		if !sees(ctx) {
			return nil, 0, nil
		}
		list, total, err := c.List(ctx, strings.TrimSpace(search), max(page, 1), perPage)
		if err != nil {
			return nil, 0, err
		}
		rows := make([]*SeasonRow, len(list))
		for i := range list {
			if rows[i], err = row(ctx, list[i]); err != nil {
				return nil, 0, err
			}
		}
		return rows, total, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*SeasonRow, error) {
		if !sees(ctx) {
			return nil, filament.ErrForbidden
		}
		found, err := c.Find(ctx, id)
		if err != nil {
			return nil, err
		}
		return row(ctx, found)
	})
	return res, nil
}

// longDay writes a day as "1 December 2026".
func longDay(day string) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return t.Format("2 January 2006")
}

// dayOf is the day of a date field, which may come with a time.
func dayOf(v any) string {
	s := text(v)
	if len(s) > len(time.DateOnly) && (s[len(time.DateOnly)] == 'T' || s[len(time.DateOnly)] == ' ') {
		s = s[:len(time.DateOnly)]
	}
	return s
}

func seasonForm(f *forms.Form) *forms.Form {
	var looks []forms.Option
	for _, s := range paneltheme.Seasons() {
		about := s.Description
		if from, until, ok := s.Usual(time.Now()); ok {
			about += ". Usually " + from.Format("2 January") + " to " + until.Format("2 January")
		}
		looks = append(looks, forms.Option{Value: s.Key, Label: s.Name, Description: about})
	}
	pick := forms.Select("season").Label("Seasonal look").Required().OptionList(looks...)
	from, until := forms.DatePicker("from").Label("First day"), forms.DatePicker("until").Label("Last day")
	from.HelperText("Leave empty for the usual day, or today")
	until.HelperText("Leave empty for the usual day. Ramadan and Eid, Vesak and Deepavali need one")
	return f.Schema(pick, forms.Grid(2).Schema(from, until))
}
