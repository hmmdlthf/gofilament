package desk

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
)

// TeamRow is one record of the Team screen: a member of the lead's pools
// with their desk record, the lead's pools they are in and their open work
// (in every pool). Agent.Name is the member's name as the pools give it.
type TeamRow struct {
	Agent *Agent
	Pools []Pool
	Open  int
}

// team builds the Team screen (slug "desk-team") for leads: the members
// of the pools they lead (Hook.Me(ctx).Leads), with edit_status to set a
// member's status and reassign_all to move all of a member's open work in
// those pools to a colleague. Users who lead nothing don't see it; a
// member of no pool they lead is not found, the same as an unknown ID.
func (d *Desk) team() *filament.BaseResource[*TeamRow] {
	res := filament.NewResource[*TeamRow]("desk-team")
	res.ModelName("Team member").PluralModelName("Team").
		NavigationGroup(d.cfg.NavigationGroup).
		NavigationIcon("heroicon-user-group").
		RecordID(func(r *TeamRow) string { return r.Agent.UserID }).
		CanViewAny(func(ctx *filament.Context) bool { return len(d.myLeads(ctx)) > 0 }).
		CanCreate(func(*filament.Context) bool { return false }).
		CanEdit(func(*filament.Context, *TeamRow) bool { return false }).
		CanDelete(func(*filament.Context, *TeamRow) bool { return false }).
		CanDeleteAny(func(*filament.Context) bool { return false })

	leads := func(ctx context.Context, r *TeamRow) bool {
		return r != nil && len(d.myLeads(filament.FromContext(ctx))) > 0
	}
	res.Table(func(t *tables.Table[*TeamRow]) *tables.Table[*TeamRow] {
		return t.
			Columns(
				tables.TextColumn[*TeamRow]("name").Label("Name").Weight("bold").
					Value(func(r *TeamRow) any { return r.Agent.Name }),
				tables.BadgeColumn[*TeamRow]("available").Label("Available").
					Colors(map[string]string{"Available": "success", "Away": "gray"}).
					Value(func(r *TeamRow) any {
						if r.Agent.Available {
							return "Available"
						}
						return "Away"
					}),
				tables.TextColumn[*TeamRow]("load").Label("Open / cap").
					Value(func(r *TeamRow) any { return loadLabel(r.Open, r.Agent.Cap) }),
				tables.TextColumn[*TeamRow]("languages").Label("Languages").
					Value(func(r *TeamRow) any { return languagesLabel(r.Agent.Languages) }),
				tables.TextColumn[*TeamRow]("pools").Label("Pools").
					Value(func(r *TeamRow) any { return poolsLabel(r.Pools) }),
			).
			Actions(
				tables.Action[*TeamRow]("edit_status").Label("Edit status").
					ModalHeading("Edit status").SuccessMessage("Status saved").
					Authorize(leads).
					Form(func(f *forms.Form) *forms.Form { return f.Schema(d.statusFields(d.routeMember)...) }).
					Handle(func(ctx context.Context, r *TeamRow, data map[string]any) error {
						return d.saveStatus(ctx, r.Agent.UserID, data)
					}),
				tables.Action[*TeamRow]("reassign_all").Label("Reassign all").Color("warning").
					ModalHeading("Reassign all").
					ModalDescription("Move all of this member's open work in your pools to a colleague.").
					SuccessMessage("Moved all open work").
					Authorize(leads).
					Form(func(f *forms.Form) *forms.Form {
						return f.Schema(forms.Select("to").Label("Colleague").Required().OptionsUsing(d.teamColleagues))
					}).
					Handle(func(ctx context.Context, r *TeamRow, data map[string]any) error {
						return d.reassignAll(ctx, r, text(data["to"]))
					}),
			)
	})

	res.OnList(func(ctx *filament.Context, _, _, _ string, page, perPage int, _ map[string]string) ([]*TeamRow, int, error) {
		rows, err := d.teamRows(ctx, nil)
		if err != nil {
			return nil, 0, err
		}
		return pageOf(rows, page, perPage), len(rows), nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*TeamRow, error) {
		return d.teamRow(ctx, id)
	})
	return res
}

// myLeads is the pools the signed-in user leads.
func (d *Desk) myLeads(ctx *filament.Context) []Pool {
	if ctx == nil || d.userID(ctx) == "" {
		return nil
	}
	return d.cfg.Hook.Me(ctx).Leads
}

// teamRows are the members of the signed-in user's led pools, by name;
// only, when set, keeps just the user IDs it accepts.
func (d *Desk) teamRows(ctx *filament.Context, only func(userID string) bool) ([]*TeamRow, error) {
	leads := d.myLeads(ctx)
	if len(leads) == 0 {
		return nil, nil
	}
	members, err := d.poolMembers(ctx.GoContext(), leads, only)
	if err != nil {
		return nil, err
	}
	rows := make([]*TeamRow, len(members))
	for i, m := range members {
		m.Agent.Name = m.Name
		rows[i] = &TeamRow{Agent: m.Agent, Pools: m.Pools, Open: m.Open}
	}
	slices.SortStableFunc(rows, func(a, b *TeamRow) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Agent.Name), strings.ToLower(b.Agent.Name)), cmp.Compare(a.Agent.UserID, b.Agent.UserID))
	})
	return rows, nil
}

// teamRow is the Team record of userID, or filament.ErrRecordNotFound
// when they are in no pool the signed-in user leads.
func (d *Desk) teamRow(ctx *filament.Context, id string) (*TeamRow, error) {
	if id == "" {
		return nil, filament.ErrRecordNotFound
	}
	rows, err := d.teamRows(ctx, func(userID string) bool { return userID == id })
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, filament.ErrRecordNotFound
	}
	return rows[0], nil
}

// routeRow is the Team record of the route's :id. A row action's form runs
// on that record's routes, after the resource found the record and the
// action was allowed for it; nil when there is none.
func (d *Desk) routeRow(ctx context.Context) *TeamRow {
	fc := filament.FromContext(ctx)
	if fc == nil || fc.Context == nil {
		return nil
	}
	r, err := d.teamRow(fc, fc.Param("id"))
	if err != nil {
		if !errors.Is(err, filament.ErrRecordNotFound) {
			log.Printf("desk: team member %s: %v", fc.Param("id"), err)
		}
		return nil
	}
	return r
}

// routeMember is the user ID of the route's Team record, or "".
func (d *Desk) routeMember(ctx context.Context) string {
	if r := d.routeRow(ctx); r != nil {
		return r.Agent.UserID
	}
	return ""
}

// teamColleagues lists, for reassign_all, the members of the lead's pools
// the route's member is in, but that member (colleagueOptions).
func (d *Desk) teamColleagues(ctx context.Context) []forms.Option {
	r := d.routeRow(ctx)
	if r == nil {
		return nil
	}
	return d.colleagueOptions(ctx, r.Pools, r.Agent.UserID)
}

// reassignAll moves every open assignment r's agent holds in the signed-in
// lead's pools to toUserID, one Reassign each (logged with the lead as
// By). Work toUserID can't take (not a member of its pool) or that moved
// on meanwhile stays; when any stays, the lead is told how many moved
// ("Moved 2 of 3; 1 couldn't move."), and "Nothing to move." when there
// was nothing (filament.ActionNotice: the moves made are kept).
func (d *Desk) reassignAll(ctx context.Context, r *TeamRow, toUserID string) error {
	fc := filament.FromContext(ctx)
	lead, leads := d.userID(fc), d.myLeads(fc)
	if r == nil || lead == "" || len(leads) == 0 {
		return filament.ErrRecordNotFound
	}
	from := r.Agent.UserID
	if toUserID == "" || toUserID == from {
		return &forms.ValidationError{Errors: map[string]string{"to": "Choose a colleague."}}
	}
	held, err := d.cfg.Store.Assignments(ctx, AssignmentFilter{AgentID: from, OpenOnly: true})
	if err != nil {
		return err
	}
	var list []*Assignment
	for _, a := range held {
		if coversAny(leads, a.Pool) {
			list = append(list, a)
		}
	}
	moved := 0
	for _, a := range list {
		err := d.reassignFrom(ctx, lead, a.ID, from, toUserID, "")
		switch {
		case err == nil:
			moved++
		case errors.Is(err, ErrNotMember), errors.Is(err, ErrConflict), errors.Is(err, ErrNotFound):
			// stays where it is; counted below
		default:
			return err
		}
	}
	switch stuck := len(list) - moved; {
	case len(list) == 0:
		return filament.ActionNotice("Nothing to move.")
	case stuck > 0:
		return filament.ActionNotice(fmt.Sprintf("Moved %d of %d; %d couldn't move.", moved, len(list), stuck))
	}
	return nil
}

// languagesLabel names an agent's languages, "—" for none.
func languagesLabel(codes []string) string {
	if len(codes) == 0 {
		return "—"
	}
	names := make([]string, len(codes))
	for i, c := range codes {
		names[i] = languageLabel(c)
	}
	return strings.Join(names, ", ")
}

// poolsLabel names pools as "admin (t1), finance (t2)": the panel or
// stage, and the tenant when there is one.
func poolsLabel(pools []Pool) string {
	names := make([]string, len(pools))
	for i, p := range pools {
		names[i] = poolLabel(p)
		if p.TenantID != "" {
			names[i] += " (" + p.TenantID + ")"
		}
	}
	return strings.Join(names, ", ")
}
