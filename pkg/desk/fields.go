package desk

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/golaravel/pkg/support"
)

// This file holds the form pieces the desk screens share: the status form
// (My work's status, Team's edit_status) and the colleague choices
// (hand_over, reassign, Team's reassign_all).

// statusFields is the status form, filled with the current status of the
// user whose returns (a default status when they have no desk record).
func (d *Desk) statusFields(whose func(ctx context.Context) string) []forms.Component {
	agent := func(ctx context.Context) *Agent {
		if id := whose(ctx); id != "" {
			if a, err := d.cfg.Store.Agent(ctx, id); err == nil {
				return a
			}
		}
		return &Agent{}
	}
	return []forms.Component{
		forms.Toggle("available").Label("Available").
			HelperText("Get new work as it arrives.").
			DefaultUsing(func(ctx context.Context) any { return agent(ctx).Available }),
		forms.CheckboxList("languages").Label("Languages").
			Options(support.SupportedLanguages).
			DefaultUsing(func(ctx context.Context) any { return slices.Clone(agent(ctx).Languages) }),
		forms.TextInput("cap").Label("Cap").Numeric().Required().
			HelperText("The most open work held at once; 0 means no cap.").
			DefaultUsing(func(ctx context.Context) any { return agent(ctx).Cap }),
	}
}

// saveStatus saves the status form's data for userID (SetStatus).
func (d *Desk) saveStatus(ctx context.Context, userID string, data map[string]any) error {
	if userID == "" {
		return filament.ErrRecordNotFound
	}
	cap, err := capOf(data["cap"])
	if err != nil {
		return &forms.ValidationError{Errors: map[string]string{"cap": err.Error()}}
	}
	return d.SetStatus(ctx, userID, truthy(data["available"]), stringsOf(data["languages"]), cap)
}

// memberLoad is a pool member with their desk record (a default one,
// available with no cap, when they have none yet), open work and which of
// the asked pools they are in. Name is the member's name, else the desk
// record's, else the user ID.
type memberLoad struct {
	Name  string
	Agent *Agent
	Open  int
	Pools []Pool
}

// poolMembers lists the members of pools, merged by user ID, in the order
// the pools and then Hook.Members name them. only, when set, keeps just the
// user IDs it accepts.
func (d *Desk) poolMembers(ctx context.Context, pools []Pool, only func(userID string) bool) ([]*memberLoad, error) {
	var ids []string
	byID := map[string]*memberLoad{}
	for _, p := range pools {
		members, err := d.cfg.Hook.Members(ctx, p)
		if err != nil {
			return nil, fmt.Errorf("members of %s: %w", p.Key(), err)
		}
		for _, m := range members {
			if m.UserID == "" || (only != nil && !only(m.UserID)) {
				continue
			}
			ml := byID[m.UserID]
			if ml == nil {
				ml = &memberLoad{Name: m.Name}
				byID[m.UserID] = ml
				ids = append(ids, m.UserID)
			}
			if !slices.Contains(ml.Pools, p) {
				ml.Pools = append(ml.Pools, p)
			}
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	known, err := d.cfg.Store.Agents(ctx, ids)
	if err != nil {
		return nil, err
	}
	agents := make(map[string]*Agent, len(known))
	for _, a := range known {
		agents[a.UserID] = a
	}
	counts, err := d.cfg.Store.OpenCounts(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]*memberLoad, 0, len(ids))
	for _, id := range ids {
		ml := byID[id]
		ml.Agent = agents[id]
		if ml.Agent == nil {
			ml.Agent = &Agent{UserID: id, Available: true}
		}
		if ml.Name == "" {
			ml.Name = ml.Agent.Name
		}
		if ml.Name == "" {
			ml.Name = id
		}
		ml.Open = counts[id]
		out = append(out, ml)
	}
	return out, nil
}

// colleagueOptions lists the members of pools but exclude as
// "Dana — available — 3/8" (open work against cap; "3 open, no cap"
// without one).
func (d *Desk) colleagueOptions(ctx context.Context, pools []Pool, exclude string) []forms.Option {
	members, err := d.poolMembers(ctx, pools, func(id string) bool { return id != exclude })
	if err != nil {
		log.Printf("desk: colleagues in %d pools: %v", len(pools), err)
		return nil
	}
	out := make([]forms.Option, 0, len(members))
	for _, m := range members {
		out = append(out, forms.Option{Value: m.Agent.UserID, Label: m.Name + " — " + availabilityLabel(m.Agent) + " — " + loadLabel(m.Open, m.Agent.Cap)})
	}
	return out
}

// availabilityLabel is "available" or "away".
func availabilityLabel(a *Agent) string {
	if a.Available {
		return "available"
	}
	return "away"
}

// loadLabel is open work against cap: "3/8", or "3 open, no cap".
func loadLabel(open, cap int) string {
	if cap > 0 {
		return fmt.Sprintf("%d/%d", open, cap)
	}
	return fmt.Sprintf("%d open, no cap", open)
}

// truthy reads a toggle's submitted value: a JSON bool, or "1", "on",
// "true" or "yes" from a web form.
func truthy(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		switch strings.ToLower(strings.TrimSpace(x)) {
		case "1", "on", "true", "yes":
			return true
		}
	}
	return false
}

// stringsOf reads a multi-select's submitted value.
func stringsOf(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case string:
		if x != "" {
			return []string{x}
		}
	}
	return nil
}

// capOf reads the cap field: a whole number, 0 or more.
func capOf(v any) (int, error) {
	var f float64
	switch x := v.(type) {
	case float64:
		f = x
	case int:
		f = float64(x)
	case string:
		var err error
		if f, err = strconv.ParseFloat(strings.TrimSpace(x), 64); err != nil {
			return 0, errors.New("Cap must be a number.")
		}
	default:
		return 0, errors.New("Cap must be a number.")
	}
	if f < 0 || f != math.Trunc(f) || f > math.MaxInt32 {
		return 0, errors.New("Cap must be a whole number, 0 or more.")
	}
	return int(f), nil
}
