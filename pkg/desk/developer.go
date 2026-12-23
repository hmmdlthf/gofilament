package desk

import (
	"context"
	"errors"
	"fmt"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/hmmdlthf/golaravel/pkg/requests"
)

// The developer screen's tabs: one per state an item can have at the
// developer (With the developer is the default), and Failed sends, the
// queue's outbox entries that kept failing.
const tabFailed = "failed"

// developerTabs are the state tabs, in order.
var developerTabs = []struct {
	label string
	state requests.State
}{
	{"With the developer", requests.StateWithDeveloper},
	{"Accepted", requests.StateAccepted},
	{"Quoted", requests.StateQuoted},
	{"In progress", requests.StateInProgress},
	{"Done", requests.StateDone},
	{"Rejected", requests.StateRejected},
}

// developer builds the developer screen (slug "desk-developer") over
// Config.Queue: the items that reached the developer, by state, for the
// user whose Approver is the developer, while the queue has no tracker
// (with one, the tracker decides the developer step and the screen is not
// shown). Reads and actions go through the queue with the user's own
// Approver, like Approvals; an item the user may not open is not found.
//
// Row actions, each shown only when the item's state allows it: accept,
// quote (with pricing on: an amount, or free), start, done, reject (a reason) and
// reopen (a finished or developer-rejected item). A submit always goes to the queue; one that comes after the item
// moved shows the notice "Someone else already decided this." After a
// move the user's assignments are reconciled, so the developer-stage work
// follows the item.
//
// The Failed sends tab lists the outbox entries the queue parked after
// they kept failing (Queue.Parked), one row each, with the item they
// belong to when the developer may open it; retry puts one back in the
// queue (Queue.RetryParked). Such a row has Job set; its view page shows
// that item.
func (d *Desk) developer() *filament.BaseResource[*ApprovalRow] {
	res := filament.NewResource[*ApprovalRow]("desk-developer")
	tabs := make([]*filament.ResourceTab, 0, len(developerTabs)+1)
	for _, t := range developerTabs {
		key := string(t.state)
		tabs = append(tabs, filament.Tab(t.label).KeyName(key).QueryParam("tab", key))
	}
	tabs = append(tabs, filament.Tab("Failed sends").KeyName(tabFailed).QueryParam("tab", tabFailed))
	tracked := d.trackerDecides()

	res.ModelName("Request").PluralModelName("Developer").
		NavigationGroup(d.cfg.NavigationGroup).
		NavigationIcon("heroicon-wrench-screwdriver").
		RecordID(func(r *ApprovalRow) string {
			if r.Job != nil {
				return r.Job.ID
			}
			return r.Item.ID
		}).
		Tabs(tabs...).
		CanViewAny(func(ctx *filament.Context) bool { return !tracked && d.developerApprover(ctx) != nil }).
		CanCreate(func(*filament.Context) bool { return false }).
		CanEdit(func(*filament.Context, *ApprovalRow) bool { return false }).
		CanDelete(func(*filament.Context, *ApprovalRow) bool { return false }).
		CanDeleteAny(func(*filament.Context) bool { return false })

	res.Table(func(t *tables.Table[*ApprovalRow]) *tables.Table[*ApprovalRow] {
		return t.
			Columns(
				tables.TextColumn[*ApprovalRow]("summary").Label("Summary").Weight("bold").
					Value(func(r *ApprovalRow) any {
						if r.Item == nil {
							return "Request " + r.Job.ItemID
						}
						return r.Item.Summary
					}),
				tables.BadgeColumn[*ApprovalRow]("kind").Label("Kind").
					Value(func(r *ApprovalRow) any {
						if r.Item == nil {
							return ""
						}
						return intakeKindLabel(r.Item.Kind)
					}),
				tables.TextColumn[*ApprovalRow]("state").Label("State").
					Value(func(r *ApprovalRow) any {
						if r.Job != nil {
							return "Failed send"
						}
						return itemStateLabel(r.Item)
					}),
				tables.TextColumn[*ApprovalRow]("failure").Label("Failure").
					Value(func(r *ApprovalRow) any { return failureLabel(r.Job) }),
				tables.TextColumn[*ApprovalRow]("assigned_to").Label("Assigned to").
					Value(func(r *ApprovalRow) any {
						if r.Job != nil {
							return ""
						}
						return d.assigneeLabel(r.Assignment)
					}),
			).
			Actions(d.developerActions()...)
	})
	res.Infolist(d.itemInfolist)

	res.OnList(func(ctx *filament.Context, _, _, _ string, page, perPage int, filters map[string]string) ([]*ApprovalRow, int, error) {
		a := d.developerApprover(ctx)
		if tracked || a == nil {
			return nil, 0, nil
		}
		c := ctx.GoContext()
		if filters["tab"] == tabFailed {
			jobs, err := d.cfg.Queue.Parked(c, a)
			if err != nil {
				return nil, 0, err
			}
			total := len(jobs)
			jobs = pageOf(jobs, page, perPage)
			rows := make([]*ApprovalRow, 0, len(jobs))
			for _, j := range jobs {
				r, err := d.failedSendRow(c, a, j)
				if err != nil {
					return nil, 0, err
				}
				rows = append(rows, r)
			}
			return rows, total, nil
		}
		state := requests.StateWithDeveloper
		for _, t := range developerTabs {
			if filters["tab"] == string(t.state) {
				state = t.state
			}
		}
		items, err := d.cfg.Queue.DeveloperItems(c, a, []requests.State{state})
		if err != nil {
			return nil, 0, err
		}
		total := len(items)
		items = pageOf(items, page, perPage)
		rows := make([]*ApprovalRow, 0, len(items))
		for _, it := range items {
			r, err := d.approvalRow(c, a, it.ID)
			if errors.Is(err, filament.ErrRecordNotFound) {
				continue // changed since it was listed
			}
			if err != nil {
				return nil, 0, err
			}
			rows = append(rows, r)
		}
		return rows, total, nil
	})

	res.OnFind(func(ctx *filament.Context, id string) (*ApprovalRow, error) {
		a := d.developerApprover(ctx)
		if tracked || a == nil || id == "" {
			return nil, filament.ErrRecordNotFound
		}
		c := ctx.GoContext()
		r, err := d.approvalRow(c, a, id)
		if !errors.Is(err, filament.ErrRecordNotFound) {
			return r, err
		}
		jobs, err := d.cfg.Queue.Parked(c, a)
		if err != nil {
			return nil, err
		}
		for _, j := range jobs {
			if j.ID == id {
				return d.failedSendRow(c, a, j)
			}
		}
		return nil, filament.ErrRecordNotFound
	})
	return res
}

// developerActions are the developer screen's row actions.
func (d *Desk) developerActions() []*tables.TableAction[*ApprovalRow] {
	// An item action never applies to a Failed sends row, not even on a
	// submit: that row's Item is only the item the send belongs to.
	itemMay := func(fn func(r *ApprovalRow) bool) func(context.Context, *ApprovalRow) bool {
		shown := actionShown(func(_ context.Context, r *ApprovalRow) bool { return fn(r) })
		return func(ctx context.Context, r *ApprovalRow) bool {
			return r != nil && r.Job == nil && r.Item != nil && shown(ctx, r)
		}
	}
	mayMove := func(to requests.State) func(context.Context, *ApprovalRow) bool {
		return itemMay(func(r *ApprovalRow) bool {
			return requests.CanMove(r.Item.Kind, r.Item.State, to, d.pricingOn())
		})
	}
	// Quote needs pricing on; the queue then also lets the developer quote
	// from Approvals, but their Approvals tabs are always empty.
	mayQuote := func(ctx context.Context, r *ApprovalRow) bool {
		return r != nil && r.Job == nil && r.Item != nil && d.mayQuote(ctx, r)
	}
	mayReopen := itemMay(func(r *ApprovalRow) bool {
		return r.Item.State == requests.StateDone ||
			(r.Item.State == requests.StateRejected && r.Item.RejectedBy == requests.StageDeveloper)
	})
	move := func(ctx context.Context, call func(a *requests.Approver) error, field string) error {
		err := d.queueRun(ctx, call, field)
		if err == nil {
			d.reconcileMe(ctx)
		}
		return err
	}

	return []*tables.TableAction[*ApprovalRow]{
		tables.Action[*ApprovalRow]("accept").Label("Accept").Color("success").
			RequiresConfirmation().
			ModalDescription("Plan to do this request; the requesters are told.").
			SuccessMessage("Accepted").
			VisibleUsing(mayMove(requests.StateAccepted)).
			Handle(func(ctx context.Context, r *ApprovalRow, _ map[string]any) error {
				return move(ctx, func(a *requests.Approver) error { return d.cfg.Queue.Accept(ctx, a, r.Item.ID) }, "")
			}),
		d.quoteAction(mayQuote),
		tables.Action[*ApprovalRow]("start").Label("Start").
			RequiresConfirmation().
			ModalDescription("Say that work on this request has begun; the requesters are told.").
			SuccessMessage("Started").
			VisibleUsing(mayMove(requests.StateInProgress)).
			Handle(func(ctx context.Context, r *ApprovalRow, _ map[string]any) error {
				return move(ctx, func(a *requests.Approver) error { return d.cfg.Queue.Start(ctx, a, r.Item.ID) }, "")
			}),
		tables.Action[*ApprovalRow]("done").Label("Done").Color("success").
			RequiresConfirmation().
			ModalDescription("Mark this request finished; the requesters are told.").
			SuccessMessage("Done").
			VisibleUsing(mayMove(requests.StateDone)).
			Handle(func(ctx context.Context, r *ApprovalRow, _ map[string]any) error {
				return move(ctx, func(a *requests.Approver) error { return d.cfg.Queue.Done(ctx, a, r.Item.ID) }, "")
			}),
		tables.Action[*ApprovalRow]("reject").Label("Reject").Color("danger").
			ModalDescription("End this request here. The requesters see the reason.").
			SuccessMessage("Rejected").
			VisibleUsing(mayMove(requests.StateRejected)).
			Form(func(f *forms.Form) *forms.Form {
				return f.Schema(forms.Textarea("reason").Label("Reason").Required().Rows(3))
			}).
			Handle(func(ctx context.Context, r *ApprovalRow, data map[string]any) error {
				return move(ctx, func(a *requests.Approver) error {
					return d.cfg.Queue.DeveloperReject(ctx, a, r.Item.ID, text(data["reason"]))
				}, "reason")
			}),
		tables.Action[*ApprovalRow]("reopen").Label("Reopen").Color("warning").
			RequiresConfirmation().
			ModalDescription("Put this request back with the developer.").
			SuccessMessage("Reopened").
			VisibleUsing(mayReopen).
			Handle(func(ctx context.Context, r *ApprovalRow, _ map[string]any) error {
				return move(ctx, func(a *requests.Approver) error { return d.cfg.Queue.Reopen(ctx, a, r.Item.ID) }, "")
			}),
		tables.Action[*ApprovalRow]("retry").Label("Retry").
			RequiresConfirmation().
			ModalDescription("Put this send back in the queue to try again.").
			SuccessMessage("Queued again").
			VisibleUsing(func(_ context.Context, r *ApprovalRow) bool { return r != nil && r.Job != nil }).
			Handle(func(ctx context.Context, r *ApprovalRow, _ map[string]any) error {
				return d.queueRun(ctx, func(a *requests.Approver) error {
					return d.cfg.Queue.RetryParked(ctx, a, r.Job.ID)
				}, "")
			}),
	}
}

// developerApprover is the signed-in user's Approver when it is the
// developer's, or nil.
func (d *Desk) developerApprover(ctx *filament.Context) *requests.Approver {
	if a := d.approver(ctx); a != nil && a.Developer {
		return a
	}
	return nil
}

// trackerDecides reports whether the queue has a tracker, which then
// decides the developer step. SetQuote answers ErrTrackerDecides for the
// developer before it reads the store or looks at the item; without a
// tracker it answers ErrPricingOff or, for the zero amount, ErrInvalid.
func (d *Desk) trackerDecides() bool {
	err := d.cfg.Queue.SetQuote(context.Background(), deskDeveloper, "", 0, false)
	return errors.Is(err, requests.ErrTrackerDecides)
}

// failedSendRow is a parked outbox entry as a row, with the item it
// belongs to when a may open it.
func (d *Desk) failedSendRow(ctx context.Context, a *requests.Approver, j *requests.Job) (*ApprovalRow, error) {
	r := &ApprovalRow{Job: j}
	v, err := d.cfg.Queue.Open(ctx, a, j.ItemID)
	switch {
	case err == nil:
		r.Item, r.View = v.Item, v
	case !errors.Is(err, requests.ErrNotFound):
		return nil, err
	}
	return r, nil
}

// failureLabel is what went wrong with a failed send: "notify, 5 tries:
// ticket store down"; "" for an item row.
func failureLabel(j *requests.Job) string {
	if j == nil {
		return ""
	}
	tries := "1 try"
	if j.Tries != 1 {
		tries = fmt.Sprintf("%d tries", j.Tries)
	}
	if j.LastError == "" {
		return j.Kind + ", " + tries
	}
	return j.Kind + ", " + tries + ": " + j.LastError
}
