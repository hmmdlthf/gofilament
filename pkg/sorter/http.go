package sorter

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/hmmdlthf/golaravel/pkg/ai"
	"github.com/hmmdlthf/golaravel/pkg/sorting"
)

type panicked struct{ v any }

func (p panicked) Error() string { return fmt.Sprintf("sorter: the proposal panicked: %v", p.v) }

// Limits of what the screen is sent; the counts always cover everything.
const (
	maxNotes   = 500
	maxUnknown = 300
	samples    = 5
)

// LabelChange sums up the items that get one value of a field.
type LabelChange struct {
	Field string   `json:"field"`
	Value string   `json:"value"`
	New   bool     `json:"new"` // the value doesn't exist yet
	Count int      `json:"count"`
	Items []string `json:"items"` // the first few names
}

// Preview is what the rules would do.
type Preview struct {
	// Mark belongs to this result: a run with another one is refused.
	Mark    string          `json:"mark"`
	Counts  sorting.Counts  `json:"counts"`
	Groups  []sorting.Group `json:"groups"`
	Labels  []LabelChange   `json:"labels"`
	Notes   [][2]string     `json:"notes"` // name and why it is left alone
	Unknown []string        `json:"unknown"`
}

// ClientRoutes serves the screen's API under <panel>/api/sorters/<id>.
func (pg *Page) ClientRoutes() []filament.ClientRoute {
	base := "/sorters/" + pg.cfg.ID
	change := func(fn func(ctx *filament.Context) error) func(ctx *filament.Context) error {
		return func(ctx *filament.Context) error {
			if !pg.canRun(ctx) {
				return filament.ErrForbidden
			}
			if pg.cfg.Locked != nil {
				if n := pg.cfg.Locked(ctx); n != nil {
					return ctx.JSON(http.StatusPaymentRequired, map[string]any{"error": n.Text, "locked": n})
				}
			}
			return fn(ctx)
		}
	}
	return []filament.ClientRoute{
		{Method: "GET", Path: base, Handle: pg.state},
		{Method: "POST", Path: base + "/preview", Handle: change(pg.preview)},
		{Method: "POST", Path: base + "/propose", Handle: change(pg.propose)},
		{Method: "GET", Path: base + "/propose", Handle: change(pg.proposed)},
		{Method: "POST", Path: base + "/run", Handle: change(pg.run)},
		{Method: "POST", Path: base + "/undo", Handle: change(pg.undo)},
	}
}

func (pg *Page) canRun(ctx *filament.Context) bool {
	return pg.cfg.CanRun == nil || pg.cfg.CanRun(ctx)
}

func body(ctx *filament.Context, into any) error {
	if ctx.Request.Body == nil {
		return UserError("The request is empty.")
	}
	if err := json.NewDecoder(io.LimitReader(ctx.Request.Body, 4<<20)).Decode(into); err != nil {
		return UserError("The request can't be read.")
	}
	return nil
}

// state is everything the screen starts with.
func (pg *Page) state(ctx *filament.Context) error {
	return pg.reply(ctx, nil)
}

func (pg *Page) reply(ctx *filament.Context, more map[string]any) error {
	cfg := pg.cfg
	fields := []map[string]string{}
	for _, f := range cfg.Sorting.Fields {
		fields = append(fields, map[string]string{"name": f.Name, "within": f.Within, "label": cmp.Or(cfg.FieldLabels[f.Name], f.Name)})
	}
	out := map[string]any{
		"label": cfg.Label, "intro": cfg.Intro, "item": cmp.Or(cfg.Item, "item"), "items": cmp.Or(cfg.Items, "items"),
		"fields": fields, "max_options": cmp.Or(cfg.Sorting.MaxOptions, 3), "can_run": pg.canRun(ctx), "running": false,
	}
	if cfg.Locked != nil {
		if n := cfg.Locked(ctx); n != nil {
			out["locked"] = n
			return ctx.JSON(http.StatusOK, out)
		}
	}
	saved, err := cfg.Store.Rules(ctx)
	if err != nil {
		return err
	}
	out["rules"], out["summary"], out["replace"] = saved.Rules, saved.Summary, saved.Replace
	known, err := cfg.Store.Known(ctx)
	if err != nil {
		return err
	}
	out["known"] = known
	runs, err := cfg.Store.Runs(ctx)
	if err != nil {
		return err
	}
	out["runs"] = append([]Run{}, runs...)
	if cfg.AI != nil {
		m, err := cfg.AI(ctx)
		if err != nil {
			return err
		}
		out["ai"] = map[string]any{"available": m.Provider != nil, "notice": m.Notice}
		if j, ok := pg.jobs.peek(cfg.Scope(ctx)); ok {
			out["running"] = true // or done and not fetched yet
			out["running_since"] = j.started
		}
	}
	maps.Copy(out, more)
	return ctx.JSON(http.StatusOK, out)
}

// look applies the rules to the list as it is now.
func (pg *Page) look(ctx *filament.Context, s Saved) (Preview, sorting.Result, error) {
	if err := pg.cfg.Sorting.Check(s.Rules); err != nil {
		return Preview{}, sorting.Result{}, err
	}
	items, err := pg.cfg.Store.Items(ctx)
	if err != nil {
		return Preview{}, sorting.Result{}, err
	}
	known, err := pg.cfg.Store.Known(ctx)
	if err != nil {
		return Preview{}, sorting.Result{}, err
	}
	res := pg.cfg.Sorting.Apply(s.Rules, items, s.Replace)
	return summarize(pg.cfg.Sorting, res, known), res, nil
}

func summarize(s sorting.Sorter, res sorting.Result, known map[string][]string) Preview {
	out := Preview{Counts: res.Counts(), Groups: res.Groups, Labels: []LabelChange{}, Notes: [][2]string{}, Unknown: []string{}}
	at := map[[2]string]int{}
	h := sha256.New()
	enc := json.NewEncoder(h)
	_ = enc.Encode(res.Groups)
	for _, it := range res.Items {
		if it.Note != "" && len(out.Notes) < maxNotes {
			out.Notes = append(out.Notes, [2]string{it.Name, it.Note})
		}
		if !it.Known && len(out.Unknown) < maxUnknown {
			out.Unknown = append(out.Unknown, it.Name)
		}
		if !it.Changed() {
			continue
		}
		_ = enc.Encode(it)
		for _, f := range s.Fields {
			v := it.Set[f.Name]
			if v == "" {
				continue
			}
			key := [2]string{f.Name, strings.ToLower(v)}
			i, ok := at[key]
			if !ok {
				i = len(out.Labels)
				at[key] = i
				out.Labels = append(out.Labels, LabelChange{Field: f.Name, Value: v,
					New: !slices.ContainsFunc(known[f.Name], func(k string) bool { return strings.EqualFold(k, v) })})
			}
			l := &out.Labels[i]
			l.Count++
			if len(l.Items) < samples {
				l.Items = append(l.Items, it.Name)
			}
		}
	}
	place := func(field string) int {
		return slices.IndexFunc(s.Fields, func(f sorting.Field) bool { return f.Name == field })
	}
	slices.SortStableFunc(out.Labels, func(a, b LabelChange) int {
		return cmp.Or(cmp.Compare(place(a.Field), place(b.Field)), cmp.Compare(b.Count, a.Count), strings.Compare(a.Value, b.Value))
	})
	out.Mark = hex.EncodeToString(h.Sum(nil)[:12])
	return out
}

// problems answers a look that failed: rules that can't be used are listed.
func problems(ctx *filament.Context, err error) error {
	var p sorting.Problems
	if errors.As(err, &p) {
		return ctx.JSON(http.StatusUnprocessableEntity, map[string]any{"error": "The rules can't be used yet.", "problems": p})
	}
	return err
}

// preview saves the rules and shows what they do.
func (pg *Page) preview(ctx *filament.Context) error {
	var in Saved
	if err := body(ctx, &in); err != nil {
		return err
	}
	pv, _, err := pg.look(ctx, in)
	if err != nil {
		return problems(ctx, err)
	}
	if err := pg.cfg.Store.SaveRules(ctx, in); err != nil {
		return err
	}
	return ctx.JSON(http.StatusOK, map[string]any{"preview": pv})
}

// propose has the AI start on the rules; the screen asks for them with GET.
func (pg *Page) propose(ctx *filament.Context) error {
	if pg.cfg.AI == nil {
		return UserError("There is no AI here.")
	}
	var in struct {
		Hint string `json:"hint"`
	}
	if err := body(ctx, &in); err != nil {
		return err
	}
	m, err := pg.cfg.AI(ctx)
	if err != nil {
		return err
	}
	if m.Provider == nil {
		if m.Notice != nil {
			return UserError(m.Notice.Text)
		}
		return UserError("The AI isn't available now.")
	}
	items, err := pg.cfg.Store.Items(ctx)
	if err != nil {
		return err
	}
	if len(items) < 2 {
		return UserError("There is nothing to sort yet.")
	}
	known, err := pg.cfg.Store.Known(ctx)
	if err != nil {
		return err
	}
	p := sorting.Proposer{Sorter: pg.cfg.Sorting, Provider: m.Provider, About: m.About}
	if !pg.jobs.start(pg.cfg.Scope(ctx), pg.cfg.Timeout, func(ctx context.Context) (sorting.Proposal, error) {
		return p.Propose(ctx, items, known, in.Hint)
	}) {
		return UserError("The AI is already working on it.")
	}
	return ctx.JSON(http.StatusAccepted, map[string]any{"running": true})
}

// proposed answers with the AI's rules once it is done, and saves them.
func (pg *Page) proposed(ctx *filament.Context) error {
	if pg.cfg.AI == nil {
		return ctx.JSON(http.StatusOK, map[string]any{"running": false})
	}
	scope := pg.cfg.Scope(ctx)
	j, ok := pg.jobs.peek(scope)
	switch {
	case !ok:
		return ctx.JSON(http.StatusOK, map[string]any{"running": false})
	case !j.done:
		return ctx.JSON(http.StatusOK, map[string]any{"running": true, "running_since": j.started})
	case j.err != nil:
		pg.jobs.drop(scope)
		text := "The AI couldn't be reached. Try again in a few minutes."
		var user UserError
		switch {
		case errors.As(j.err, &user):
			text = user.Error()
		case errors.Is(j.err, ai.ErrOverBudget):
			text = "There aren't enough AI credits left."
		case errors.Is(j.err, sorting.ErrNoRules):
			text = "The AI found no rules for this list. Tell it more about the names, or write the rules yourself."
		default:
			slog.Error("sorter: proposal failed", "page", pg.cfg.ID, "error", j.err)
		}
		return ctx.JSON(http.StatusOK, map[string]any{"running": false, "error": text})
	}
	old, err := pg.cfg.Store.Rules(ctx)
	if err != nil {
		return err
	}
	s := Saved{Rules: j.got.Rules, Summary: j.got.Summary, Replace: old.Replace}
	pv, _, err := pg.look(ctx, s)
	if err != nil {
		return err
	}
	if err := pg.cfg.Store.SaveRules(ctx, s); err != nil {
		return err
	}
	pg.jobs.drop(scope)
	return ctx.JSON(http.StatusOK, map[string]any{"running": false, "rules": s.Rules, "summary": s.Summary, "replace": s.Replace, "preview": pv})
}

// run does what the user saw in the preview, without the groups they
// unticked.
func (pg *Page) run(ctx *filament.Context) error {
	var in struct {
		Saved
		Mark string `json:"mark"`
		Skip []int  `json:"skip"` // places in the preview's groups
	}
	if err := body(ctx, &in); err != nil {
		return err
	}
	pv, res, err := pg.look(ctx, in.Saved)
	if err != nil {
		return problems(ctx, err)
	}
	if pv.Mark != in.Mark {
		return ctx.JSON(http.StatusConflict, map[string]any{"error": "The list has changed since you looked. Check the new preview, then run it.", "preview": pv})
	}
	plan := Plan{Saved: in.Saved}
	for i, g := range res.Groups {
		if !slices.Contains(in.Skip, i) {
			plan.Groups = append(plan.Groups, g)
		}
	}
	for _, it := range res.Items {
		if it.Changed() {
			plan.Items = append(plan.Items, it)
		}
	}
	plan.Counts = sorting.Result{Groups: plan.Groups, Items: res.Items}.Counts()
	if len(plan.Groups) == 0 && len(plan.Items) == 0 {
		return UserError("There is nothing to change.")
	}
	if err := pg.cfg.Store.SaveRules(ctx, in.Saved); err != nil {
		return err
	}
	if err := pg.cfg.Store.Run(ctx, plan); err != nil {
		return err
	}
	return pg.reply(ctx, map[string]any{"done": plan.Counts})
}

func (pg *Page) undo(ctx *filament.Context) error {
	var in struct {
		ID string `json:"id"`
	}
	if err := body(ctx, &in); err != nil {
		return err
	}
	note, err := pg.cfg.Store.Undo(ctx, in.ID)
	if err != nil {
		return err
	}
	return pg.reply(ctx, map[string]any{"undone": true, "note": note})
}
