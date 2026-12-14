package desk

import (
	"errors"
	"strings"
	"time"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/golaravel/pkg/requests"
)

// BoundariesRow is the one record of the Boundaries screen: what the app
// accepts as requests, for the signed-in user's level (Level: the stage
// name, "developer" for the developer). Allowed and Refused hold one rule
// per line.
type BoundariesRow struct {
	Level            string
	Allowed, Refused string
	Notes            string
}

// boundaries builds the Boundaries screen (slug "desk-boundaries"): one
// record, the caller's level, whose edit form saves the boundaries with
// Queue.SetBoundaries. It shows only to users Queue.GetBoundaries does not
// refuse (in v1.43.0, the developer); for anyone else, and for any other
// record ID, the record is not found.
func (d *Desk) boundaries() *filament.BaseResource[*BoundariesRow] {
	res := filament.NewResource[*BoundariesRow]("desk-boundaries")
	may := func(ctx *filament.Context) bool { return d.boundariesApprover(ctx) != nil }
	res.ModelName("Boundaries").PluralModelName("Boundaries").
		NavigationGroup(navGroup).
		NavigationIcon("heroicon-shield-check").
		RecordID(func(r *BoundariesRow) string { return r.Level }).
		CanViewAny(may).
		CanEdit(func(ctx *filament.Context, _ *BoundariesRow) bool { return may(ctx) }).
		CanCreate(func(*filament.Context) bool { return false }).
		CanDelete(func(*filament.Context, *BoundariesRow) bool { return false }).
		CanDeleteAny(func(*filament.Context) bool { return false })

	res.Form(func(f *forms.Form) *forms.Form {
		allowed := forms.Textarea("allowed").Label("Allowed").Rows(5)
		allowed.HelperText("What the app takes as requests, one rule per line.") // BaseField.HelperText: not chainable here
		refused := forms.Textarea("refused").Label("Refused").Rows(5)
		refused.HelperText("What the app turns away, one rule per line.")
		return f.Schema(allowed, refused, forms.Textarea("notes").Label("Notes").Rows(3))
	})
	res.Table(func(t *tables.Table[*BoundariesRow]) *tables.Table[*BoundariesRow] {
		return t.Columns(
			tables.TextColumn[*BoundariesRow]("level").Label("Level").Weight("bold").
				Value(func(r *BoundariesRow) any { return levelLabel(r.Level) }),
			tables.TextColumn[*BoundariesRow]("allowed").Label("Allowed").
				Value(func(r *BoundariesRow) any { return r.Allowed }),
			tables.TextColumn[*BoundariesRow]("refused").Label("Refused").
				Value(func(r *BoundariesRow) any { return r.Refused }),
			tables.TextColumn[*BoundariesRow]("notes").Label("Notes").
				Value(func(r *BoundariesRow) any { return r.Notes }),
		)
	})

	res.OnList(func(ctx *filament.Context, _, _, _ string, _, _ int, _ map[string]string) ([]*BoundariesRow, int, error) {
		r, err := d.boundariesRow(ctx, "")
		if errors.Is(err, filament.ErrRecordNotFound) {
			return nil, 0, nil
		}
		if err != nil {
			return nil, 0, err
		}
		return []*BoundariesRow{r}, 1, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*BoundariesRow, error) {
		if id == "" {
			return nil, filament.ErrRecordNotFound
		}
		return d.boundariesRow(ctx, id)
	})
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error {
		a := d.boundariesApprover(ctx)
		if a == nil || id != approverLevel(a) {
			return filament.ErrRecordNotFound
		}
		b := &requests.Boundaries{Allowed: lines(data["allowed"]), Refused: lines(data["refused"]), Notes: text(data["notes"])}
		return queueError(d.cfg.Queue.SetBoundaries(ctx.GoContext(), a, b), "allowed")
	})
	return res
}

// refusals builds the Refusals screen (slug "desk-refusals"): what the
// boundaries turned away, newest first, read a page at a time with
// Queue.Refusals(limit, offset). It shows to the same users as Boundaries.
// The queue gives no count, so the total is what was read so far plus one
// more page when there is one.
func (d *Desk) refusals() *filament.BaseResource[*requests.Refusal] {
	res := filament.NewResource[*requests.Refusal]("desk-refusals")
	res.ModelName("Refusal").PluralModelName("Refusals").
		NavigationGroup(navGroup).
		NavigationIcon("heroicon-no-symbol").
		RecordID(func(r *requests.Refusal) string { return r.IntakeID }).
		CanViewAny(func(ctx *filament.Context) bool { return d.boundariesApprover(ctx) != nil }).
		CanView(func(*filament.Context, *requests.Refusal) bool { return false }).
		CanCreate(func(*filament.Context) bool { return false }).
		CanEdit(func(*filament.Context, *requests.Refusal) bool { return false }).
		CanDelete(func(*filament.Context, *requests.Refusal) bool { return false }).
		CanDeleteAny(func(*filament.Context) bool { return false })

	res.Table(func(t *tables.Table[*requests.Refusal]) *tables.Table[*requests.Refusal] {
		return t.Columns(
			tables.TextColumn[*requests.Refusal]("summary").Label("Summary").Weight("bold").
				Value(func(r *requests.Refusal) any { return r.Summary }),
			tables.TextColumn[*requests.Refusal]("reason").Label("Reason").
				Value(func(r *requests.Refusal) any { return r.Reason }),
			tables.TextColumn[*requests.Refusal]("tenant").Label("Tenant").
				Value(func(r *requests.Refusal) any { return r.TenantID }),
			tables.TextColumn[*requests.Refusal]("created_at").Label("Refused at").
				Value(func(r *requests.Refusal) any { return r.CreatedAt.Format(time.DateTime) }),
		)
	})

	res.OnList(func(ctx *filament.Context, _, _, _ string, page, perPage int, _ map[string]string) ([]*requests.Refusal, int, error) {
		a := d.boundariesApprover(ctx)
		if a == nil {
			return nil, 0, nil
		}
		c := ctx.GoContext()
		if perPage <= 0 {
			list, err := d.cfg.Queue.Refusals(c, a, 0, 0)
			return list, len(list), err
		}
		offset := (max(page, 1) - 1) * perPage
		list, err := d.cfg.Queue.Refusals(c, a, perPage+1, offset)
		if err != nil {
			return nil, 0, err
		}
		total := offset + len(list)
		if len(list) > perPage {
			list = list[:perPage]
		}
		return list, total, nil
	})
	return res
}

// boundariesApprover is the signed-in user's Approver when the queue lets
// it read the boundaries, or nil.
func (d *Desk) boundariesApprover(ctx *filament.Context) *requests.Approver {
	a := d.approver(ctx)
	if a == nil {
		return nil
	}
	if _, err := d.cfg.Queue.GetBoundaries(ctx.GoContext(), a); err != nil {
		return nil
	}
	return a
}

// boundariesRow is the saved boundaries as the record of the user's level;
// id "" means that level, any other ID must name it.
func (d *Desk) boundariesRow(ctx *filament.Context, id string) (*BoundariesRow, error) {
	a := d.approver(ctx)
	if a == nil || (id != "" && id != approverLevel(a)) {
		return nil, filament.ErrRecordNotFound
	}
	b, err := d.cfg.Queue.GetBoundaries(ctx.GoContext(), a)
	if errors.Is(err, requests.ErrNotFound) {
		return nil, filament.ErrRecordNotFound
	}
	if err != nil {
		return nil, err
	}
	return &BoundariesRow{
		Level:   approverLevel(a),
		Allowed: strings.Join(b.Allowed, "\n"),
		Refused: strings.Join(b.Refused, "\n"),
		Notes:   b.Notes,
	}, nil
}

// approverLevel is the level an Approver decides at: its stage, or
// "developer".
func approverLevel(a *requests.Approver) string {
	if a.Developer {
		return requests.StageDeveloper
	}
	return a.Stage
}

func levelLabel(level string) string {
	if level == requests.StageDeveloper {
		return "Developer"
	}
	return level
}

// lines reads a submitted text value as one rule per line; blank lines
// are dropped.
func lines(v any) []string {
	var out []string
	for _, l := range strings.Split(text(v), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}
