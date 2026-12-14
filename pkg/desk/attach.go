package desk

import (
	"context"

	"github.com/golaravel/gofilament/pkg/filament"
)

// navGroup is the navigation group of every desk screen.
const navGroup = "Desk"

// screens builds the desk's resources for a panel, in navigation order. A
// builder returns an untyped nil when its screen does not apply to this
// desk (a queue screen without Config.Queue, the walks view without
// Config.Guide).
var screens = []func(d *Desk, p *filament.Panel) filament.ResourceInterface{
	func(d *Desk, p *filament.Panel) filament.ResourceInterface { return d.myWork(p) },
}

// Attach puts the desk on a web panel and starts it:
//
//   - it registers the desk screens with p.Resources, in the "Desk"
//     navigation group (My work, slug "desk-work"; each screen shows only to
//     the users it is for);
//   - it subscribes the desk to the support service's and, when
//     Config.Queue is set, the queue's events (Desk.Attach);
//   - it starts Desk.Run with ctx, so the desk reconciles on start and
//     every Config.SweepEvery until ctx is done.
//
// Call it once, before p.Register. Guide events are not subscribed here:
// guide.Config.OnEvent is fixed when the app builds its Guide, so the app
// passes Desk.GuideEvent as that func (or calls it from its own).
//
// Attach leaves the panel's support ticket resource alone. To show
// assignment and walks on it, the app builds it with the desk's
// extension: support.NewSupportResource(..., support.WithExtension(d.Extension())).
func Attach(ctx context.Context, p *filament.Panel, d *Desk) {
	for _, build := range screens {
		if res := build(d, p); res != nil {
			p.Resources(res)
		}
	}
	d.Attach()
	go d.Run(ctx)
}
