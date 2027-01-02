package planner

import (
	"cmp"
	"errors"

	"github.com/hmmdlthf/golaravel/pkg/leads"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
)

// LeadKey is the key in Config.Others for the leads to get back to, which
// golaravel's planner.LeadFollowUps puts on the plan.
const LeadKey = "lead"

// Leads lets people finish and move the leads on their plan
// (Config.Others[LeadKey]). owner is whose leads they are, name what is
// written in a lead's log for the signed-in user, and may refuses who can't
// change leads (nil: everybody can).
func Leads(l *leads.Leads, owner, name func(ctx *filament.Context) string, may func(ctx *filament.Context) error) Other {
	allowed := func(ctx *filament.Context) error {
		if may == nil {
			return nil
		}
		return may(ctx)
	}
	explain := func(err error) error {
		var f *leads.FieldError
		switch {
		case errors.As(err, &f):
			field := map[string]string{"text": "result", "next_at": "next"}[f.Field]
			return &forms.ValidationError{Errors: map[string]string{cmp.Or(field, "result"): f.Message}}
		case errors.Is(err, leads.ErrNotFound):
			return filament.ErrRecordNotFound
		}
		return err
	}
	set := func(ctx *filament.Context, id string, fn func(*leads.Lead)) error {
		_, err := l.Update(ctx.GoContext(), owner(ctx), id, name(ctx), func(x *leads.Lead) error { fn(x); return nil })
		return explain(err)
	}
	return Other{Label: "Lead",
		Done: func(ctx *filament.Context, id, text, next string) error {
			if err := allowed(ctx); err != nil {
				return err
			}
			x, err := l.Note(ctx.GoContext(), owner(ctx), id, name(ctx), "", text, next)
			if err != nil || next != "" || x.NextAt == "" {
				return explain(err)
			}
			return set(ctx, id, func(x *leads.Lead) { x.NextAt, x.Next = "", "" }) // it was for a later day
		},
		Move: func(ctx *filament.Context, id, day string) error {
			if err := allowed(ctx); err != nil {
				return err
			}
			return set(ctx, id, func(x *leads.Lead) { x.NextAt = day })
		}}
}
