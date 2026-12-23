package desk

import (
	"context"

	"github.com/golaravel/gofilament/pkg/filament"
)

// defaultNavGroup is the desk screens' navigation group when
// Config.NavigationGroup is empty.
const defaultNavGroup = "Desk"

// screens builds the desk's resources for a panel, in navigation order. A
// builder returns ok false when its screen does not apply to this desk (a
// queue screen without Config.Queue, the walks view without Config.Guide);
// the resource is then not registered.
var screens = []func(d *Desk, p *filament.Panel) (res filament.ResourceInterface, ok bool){
	func(d *Desk, p *filament.Panel) (filament.ResourceInterface, bool) { return d.myWork(p), true },
	func(d *Desk, _ *filament.Panel) (filament.ResourceInterface, bool) { return d.team(), true },
	queueScreen((*Desk).approvals),
	queueScreen((*Desk).developer),
	queueScreen((*Desk).boundaries),
	queueScreen((*Desk).refusals),
}

// queueScreen is the builder of a screen over Config.Queue: none without
// one.
func queueScreen[R filament.ResourceInterface](build func(d *Desk) R) func(d *Desk, p *filament.Panel) (filament.ResourceInterface, bool) {
	return func(d *Desk, _ *filament.Panel) (filament.ResourceInterface, bool) {
		if d.cfg.Queue == nil {
			return nil, false
		}
		return build(d), true
	}
}

// Screens registers the desk screens on p, a panel the desk also serves
// besides the one given to Attach: a shop's admin where owners approve
// their staff's requests, say, next to the operator's panel. It neither
// subscribes to events nor starts the sweep; Attach does both, once for the
// whole desk. Call it before p.Register. Each screen shows only to the users
// it is for, as on the first panel: Hook.Me and Config.Approver are asked
// with the panel's own request, and Config.UserID keeps the panels' users
// apart.
func Screens(p *filament.Panel, d *Desk) {
	for _, build := range screens {
		if res, ok := build(d, p); ok {
			p.Resources(res)
		}
	}
}

// Attach puts the desk on a web panel and starts it:
//
//   - it registers the desk screens with p.Resources, in the "Desk"
//     navigation group (My work, slug "desk-work"; Team, slug "desk-team",
//     for leads; and, when Config.Queue is set, Approvals, slug
//     "desk-approvals", for approvers; Developer, slug "desk-developer",
//     for the developer while the queue has no tracker; Boundaries and
//     Refusals, slugs "desk-boundaries" and "desk-refusals", for whoever
//     the queue lets read the boundaries; each screen shows only to the
//     users it is for);
//   - it subscribes the desk to the support service's and, when
//     Config.Queue is set, the queue's events (Desk.Attach);
//   - it starts Desk.Run with ctx, so the desk reconciles on start and
//     every Config.SweepEvery until ctx is done.
//
// Call it once, before p.Register; put the screens on further panels with
// Screens. Guide events are not subscribed here:
// guide.Config.OnEvent is fixed when the app builds its Guide, so the app
// passes Desk.GuideEvent as that func (or calls it from its own).
//
// Attach leaves the panel's support ticket resource alone. To show
// assignment and walks on it, the app builds it with the desk's
// extension: support.NewSupportResource(..., support.WithExtension(d.Extension())).
func Attach(ctx context.Context, p *filament.Panel, d *Desk) {
	Screens(p, d)
	d.Attach()
	go d.Run(ctx)
}
