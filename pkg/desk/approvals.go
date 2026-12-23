package desk

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/hmmdlthf/golaravel/pkg/requests"
	"github.com/hmmdlthf/golaravel/pkg/support"
)

// ApprovalRow is one record of the Approvals and developer screens: a
// request-queue item as the signed-in user's Approver sees it (Item and
// View come from Queue.Open, cut by the queue to what that approver may
// see) and the desk's open assignment for it, if any.
//
// On the developer screen's Failed sends tab a row is a parked outbox
// entry instead: Job is set, and Item and View, when set, are the item the
// entry belongs to.
type ApprovalRow struct {
	Item       *requests.Item
	View       *requests.ItemView
	Assignment *Assignment
	Job        *requests.Job

	above *int64 // the price that waits at the user's stage (Queue.PriceFor), nil when none does
}

// The Approvals tabs; Waiting is the default. Price is there only when the
// queue prices features.
const (
	tabDecided = "decided"
	tabPrice   = "price"
)

// decidedIt is the notice shown to an approver whose stage already decided.
const decidedIt = "Someone else already decided this."

// belowFloor is the pass_on price field's error for a price under the one
// from above.
const belowFloor = "Can't be lower than the price from above."

// approvals builds the Approvals screen (slug "desk-approvals") over
// Config.Queue, for users with an Approver: the items waiting at their
// stage, the ones it decided and, when pricing is on, the quoted ones whose
// price waits at their stage. Every read and action goes through the queue
// with the user's own Approver, so the queue's checks decide what they may
// see and do; the desk grants nothing. An item the user may not open is
// not found, the same as an unknown ID.
//
// The view page shows the item's summary, how many asked, who the desk
// assigned it to, its history and each requester's original words with
// their recording, when the user's stage may hear it.
//
// Row actions, each shown only when the item's state allows it for the
// user: approve, reject (a reason), merge (into another item waiting at
// the stage), quote (the developer: an amount, or free), pass_on (a price
// not below the one from above), pay and decline. A submit is always
// passed to the queue, which decides: one that comes after the stage
// decided shows the notice "Someone else already decided this."
func (d *Desk) approvals() *filament.BaseResource[*ApprovalRow] {
	res := filament.NewResource[*ApprovalRow]("desk-approvals")
	tabs := []*filament.ResourceTab{
		filament.Tab("Waiting").KeyName(tabWaiting).QueryParam("tab", tabWaiting),
		filament.Tab("Decided").KeyName(tabDecided).QueryParam("tab", tabDecided),
	}
	if d.pricingOn() {
		tabs = append(tabs, filament.Tab("Price").KeyName(tabPrice).QueryParam("tab", tabPrice))
	}
	res.ModelName("Request").PluralModelName("Approvals").
		NavigationGroup(d.cfg.NavigationGroup).
		NavigationIcon("heroicon-check-badge").
		RecordID(func(r *ApprovalRow) string { return r.Item.ID }).
		Tabs(tabs...).
		CanViewAny(func(ctx *filament.Context) bool { return d.approver(ctx) != nil }).
		CanCreate(func(*filament.Context) bool { return false }).
		CanEdit(func(*filament.Context, *ApprovalRow) bool { return false }).
		CanDelete(func(*filament.Context, *ApprovalRow) bool { return false }).
		CanDeleteAny(func(*filament.Context) bool { return false })

	res.Table(func(t *tables.Table[*ApprovalRow]) *tables.Table[*ApprovalRow] {
		return t.
			Columns(
				tables.TextColumn[*ApprovalRow]("summary").Label("Summary").Weight("bold").
					Value(func(r *ApprovalRow) any { return r.Item.Summary }),
				tables.BadgeColumn[*ApprovalRow]("kind").Label("Kind").
					Value(func(r *ApprovalRow) any { return intakeKindLabel(r.Item.Kind) }),
				tables.TextColumn[*ApprovalRow]("state").Label("State").
					Value(func(r *ApprovalRow) any { return itemStateLabel(r.Item) }),
				tables.TextColumn[*ApprovalRow]("askers").Label("Askers").
					Value(func(r *ApprovalRow) any { return r.View.Count }),
				tables.TextColumn[*ApprovalRow]("assigned_to").Label("Assigned to").
					Value(func(r *ApprovalRow) any { return d.assigneeLabel(r.Assignment) }),
			).
			Actions(d.approvalActions()...)
	})

	res.Infolist(d.itemInfolist)

	res.OnList(func(ctx *filament.Context, _, _, _ string, page, perPage int, filters map[string]string) ([]*ApprovalRow, int, error) {
		a := d.approver(ctx)
		if a == nil {
			return nil, 0, nil
		}
		c := ctx.GoContext()
		var items []*requests.Item
		var err error
		switch filters["tab"] {
		case tabDecided:
			items, err = d.cfg.Queue.Decided(c, a)
		case tabPrice:
			items, err = d.cfg.Queue.AwaitingPrice(c, a)
			if errors.Is(err, requests.ErrPricingOff) {
				items, err = nil, nil
			}
		default:
			items, err = d.cfg.Queue.Waiting(c, a)
		}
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
		a := d.approver(ctx)
		if a == nil || id == "" {
			return nil, filament.ErrRecordNotFound
		}
		return d.approvalRow(ctx.GoContext(), a, id)
	})
	return res
}

// itemInfolist is the view page of an item, on Approvals and on the
// developer screen: its summary, how many asked, who the desk assigned it
// to, its history and each requester's original words with their
// recording.
func (d *Desk) itemInfolist(il *infolists.Infolist) *infolists.Infolist {
	return il.Schema(
		rowText("summary", "Summary", func(r *ApprovalRow) string { return r.Item.Summary }),
		rowText("details", "Details", func(r *ApprovalRow) string { return r.Item.Details }),
		rowText("kind", "Kind", func(r *ApprovalRow) string { return intakeKindLabel(r.Item.Kind) }),
		rowText("state", "State", func(r *ApprovalRow) string { return itemStateLabel(r.Item) }),
		rowText("askers", "Askers", func(r *ApprovalRow) string { return strconv.Itoa(r.View.Count) }),
		rowText("assigned_to", "Assigned to", func(r *ApprovalRow) string { return d.assigneeLabel(r.Assignment) }),
		infolists.TimelineEntry("history").Label("History").Items(d.historyItems),
		renderedEntry{name: "sources", render: d.renderSources, api: d.apiSources, audio: d.sourceAudio},
	)
}

// actionShown is a row action's visibility check for the table and the
// action pages: fn decides there, while a submit always reaches the queue
// (see running).
func actionShown(fn func(ctx context.Context, r *ApprovalRow) bool) func(context.Context, *ApprovalRow) bool {
	return func(ctx context.Context, r *ApprovalRow) bool {
		return r != nil && (running(ctx) || fn(ctx, r))
	}
}

// approvalActions are the Approvals row actions.
func (d *Desk) approvalActions() []*tables.TableAction[*ApprovalRow] {
	canAct := actionShown(func(_ context.Context, r *ApprovalRow) bool { return r.View.CanAct })
	priceWaits := actionShown(func(_ context.Context, r *ApprovalRow) bool { return r.above != nil })

	return []*tables.TableAction[*ApprovalRow]{
		tables.Action[*ApprovalRow]("approve").Label("Approve").Color("success").
			RequiresConfirmation().
			ModalDescription("Pass this request on to the next stage.").
			SuccessMessage("Approved").
			VisibleUsing(canAct).
			Handle(func(ctx context.Context, r *ApprovalRow, _ map[string]any) error {
				return d.queueRun(ctx, func(a *requests.Approver) error { return d.cfg.Queue.Approve(ctx, a, r.Item.ID) }, "")
			}),
		tables.Action[*ApprovalRow]("reject").Label("Reject").Color("danger").
			ModalDescription("End this request here. The requester sees the reason.").
			SuccessMessage("Rejected").
			VisibleUsing(canAct).
			Form(func(f *forms.Form) *forms.Form {
				return f.Schema(forms.Textarea("reason").Label("Reason").Required().Rows(3))
			}).
			Handle(func(ctx context.Context, r *ApprovalRow, data map[string]any) error {
				return d.queueRun(ctx, func(a *requests.Approver) error {
					return d.cfg.Queue.Reject(ctx, a, r.Item.ID, text(data["reason"]))
				}, "reason")
			}),
		tables.Action[*ApprovalRow]("merge").Label("Merge").Color("warning").
			ModalDescription("Fold this request into another one waiting at your stage; its requesters join that one.").
			SuccessMessage("Merged").
			VisibleUsing(canAct).
			Form(func(f *forms.Form) *forms.Form {
				return f.Schema(forms.Select("into").Label("Into").Required().OptionsUsing(d.mergeTargets))
			}).
			Handle(func(ctx context.Context, r *ApprovalRow, data map[string]any) error {
				return d.queueRun(ctx, func(a *requests.Approver) error {
					return d.cfg.Queue.Merge(ctx, a, r.Item.ID, text(data["into"]))
				}, "into")
			}),
		d.quoteAction(d.mayQuote),
		tables.Action[*ApprovalRow]("pass_on").Label("Pass on").
			ModalDescription("Pass the price on to the stage below, or to the requester.").
			SuccessMessage("Passed on").
			VisibleUsing(priceWaits).
			Form(func(f *forms.Form) *forms.Form {
				return f.Schema(
					aboveNote{d: d},
					forms.TextInput("price").Label("Price").Required().
						DefaultUsing(func(ctx context.Context) any {
							if above, ok := d.routePrice(ctx); ok {
								return formatMinor(above)
							}
							return ""
						}),
				)
			}).
			Handle(func(ctx context.Context, r *ApprovalRow, data map[string]any) error {
				price, err := parseMinor(data["price"])
				if err != nil {
					return &forms.ValidationError{Errors: map[string]string{"price": err.Error()}}
				}
				return d.decidePrice(ctx, r, "pass", price)
			}),
		tables.Action[*ApprovalRow]("pay").Label("Pay").Color("success").
			RequiresConfirmation().
			ModalDescription("Pay the price at your stage; the requesters below you are covered.").
			SuccessMessage("Paid").
			VisibleUsing(priceWaits).
			Handle(func(ctx context.Context, r *ApprovalRow, _ map[string]any) error {
				return d.decidePrice(ctx, r, "pay", 0)
			}),
		tables.Action[*ApprovalRow]("decline").Label("Decline").Color("danger").
			RequiresConfirmation().
			ModalDescription("Decline the price; the requesters below you drop out.").
			SuccessMessage("Declined").
			VisibleUsing(priceWaits).
			Handle(func(ctx context.Context, r *ApprovalRow, _ map[string]any) error {
				return d.decidePrice(ctx, r, "decline", 0)
			}),
	}
}

// mayQuote is the quote action's visibility: the developer, with pricing
// on, on a feature that may be quoted now.
func (d *Desk) mayQuote(ctx context.Context, r *ApprovalRow) bool {
	return actionShown(func(ctx context.Context, r *ApprovalRow) bool {
		a := d.approver(filament.FromContext(ctx))
		return r.Item != nil && a != nil && a.Developer && d.pricingOn() && r.Item.Kind == support.IntakeFeature &&
			requests.CanMove(r.Item.Kind, r.Item.State, requests.StateQuoted, true)
	})(ctx, r)
}

// quoteAction is the quote row action (Approvals and the developer
// screen): an amount, or free.
func (d *Desk) quoteAction(visible func(context.Context, *ApprovalRow) bool) *tables.TableAction[*ApprovalRow] {
	return tables.Action[*ApprovalRow]("quote").Label("Quote").
		ModalDescription("Set the price of this feature, or make it free.").
		SuccessMessage("Quoted").
		VisibleUsing(visible).
		Form(func(f *forms.Form) *forms.Form {
			return f.Schema(
				forms.TextInput("amount").Label("Amount").Placeholder("500.00").
					HelperText("Turn on Free for a free feature."),
				forms.Toggle("free").Label("Free"),
			)
		}).
		Handle(func(ctx context.Context, r *ApprovalRow, data map[string]any) error {
			return d.quote(ctx, r, data)
		})
}

// running reports whether the request runs an action (a submit) rather
// than drawing the table or an action's page. Actions show only while the
// item's state allows them, but a submit always goes to the queue: an
// approver who opened the action before a colleague decided then gets the
// queue's answer (the conflict notice), not an error page.
func running(ctx context.Context) bool {
	fc := filament.FromContext(ctx)
	return fc != nil && fc.Request != nil && fc.Request.Method == http.MethodPost
}

// approver is the signed-in user's Approver, or nil.
func (d *Desk) approver(ctx *filament.Context) *requests.Approver {
	if ctx == nil || d.cfg.Approver == nil || d.userID(ctx) == "" {
		return nil
	}
	return d.cfg.Approver(ctx)
}

// pricingOn reports whether the queue prices features. AwaitingPrice
// answers ErrPricingOff before it looks at the approver.
func (d *Desk) pricingOn() bool {
	_, err := d.cfg.Queue.AwaitingPrice(context.Background(), nil)
	return !errors.Is(err, requests.ErrPricingOff)
}

// approvalRow is item id as a sees it (Queue.Open), with its open
// assignment and the price waiting at a's stage.
func (d *Desk) approvalRow(ctx context.Context, a *requests.Approver, id string) (*ApprovalRow, error) {
	v, err := d.cfg.Queue.Open(ctx, a, id)
	if errors.Is(err, requests.ErrNotFound) {
		return nil, filament.ErrRecordNotFound
	}
	if err != nil {
		return nil, err
	}
	r := &ApprovalRow{Item: v.Item, View: v}
	if as, err := d.cfg.Store.OpenFor(ctx, WorkItem, id); err == nil {
		r.Assignment = as
	} else if !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	if v.Item.State == requests.StateQuoted && a.Stage != "" {
		if above, err := d.cfg.Queue.PriceFor(ctx, a, id); err == nil {
			r.above = &above
		}
	}
	return r, nil
}

// queueRun runs a queue call with the signed-in user's Approver and turns
// its error into what the user sees; field names the form field an
// ErrInvalid belongs to ("" for an action without a form).
func (d *Desk) queueRun(ctx context.Context, call func(a *requests.Approver) error, field string) error {
	a := d.approver(filament.FromContext(ctx))
	if a == nil {
		return filament.ErrRecordNotFound
	}
	return queueError(call(a), field)
}

// queueError turns a queue error into what the user sees.
func queueError(err error, field string) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, requests.ErrConflict), errors.Is(err, requests.ErrInvalidMove):
		return filament.ActionConflict(decidedIt)
	case errors.Is(err, requests.ErrNotFound):
		return filament.ErrRecordNotFound
	case errors.Is(err, requests.ErrBelowFloor):
		return &forms.ValidationError{Errors: map[string]string{"price": belowFloor}}
	case errors.Is(err, requests.ErrPricingOff), errors.Is(err, requests.ErrTrackerDecides):
		return filament.ErrActionUnavailable
	case errors.Is(err, requests.ErrInvalid):
		if field == "" {
			field = "_"
		}
		return &forms.ValidationError{Errors: map[string]string{field: invalidMessage(err)}}
	}
	return err
}

// invalidMessage is an ErrInvalid's reason as a sentence: "requests:
// invalid input: a reason is required" reads "A reason is required."
func invalidMessage(err error) string {
	msg := strings.TrimPrefix(err.Error(), requests.ErrInvalid.Error())
	msg = strings.TrimSpace(strings.TrimPrefix(msg, ":"))
	if msg == "" {
		return "This is not valid."
	}
	return strings.ToUpper(msg[:1]) + msg[1:] + "."
}

// quote runs the quote action: free (the Free toggle on, the amount left
// empty), or an amount in major units.
func (d *Desk) quote(ctx context.Context, r *ApprovalRow, data map[string]any) error {
	free := truthy(data["free"])
	var amount int64
	if free && strings.TrimSpace(fmt.Sprint(valueOr(data["amount"]))) != "" {
		return &forms.ValidationError{Errors: map[string]string{"amount": "Leave the amount empty for a free feature."}}
	}
	if !free {
		var err error
		if amount, err = parseMinor(data["amount"]); err != nil {
			return &forms.ValidationError{Errors: map[string]string{"amount": err.Error()}}
		}
	}
	err := d.queueRun(ctx, func(a *requests.Approver) error {
		return d.cfg.Queue.SetQuote(ctx, a, r.Item.ID, amount, free)
	}, "amount")
	if err == nil {
		d.reconcileMe(ctx)
	}
	return err
}

// valueOr is v, or "" when v is nil.
func valueOr(v any) any {
	if v == nil {
		return ""
	}
	return v
}

// decidePrice runs pass_on, pay or decline at the user's stage.
func (d *Desk) decidePrice(ctx context.Context, r *ApprovalRow, choice string, price int64) error {
	err := d.queueRun(ctx, func(a *requests.Approver) error {
		return d.cfg.Queue.DecidePrice(ctx, a, r.Item.ID, choice, price)
	}, "price")
	if err == nil {
		d.reconcileMe(ctx)
	}
	return err
}

// reconcileMe brings the signed-in user's assignments in step after a
// price decision, a quote or a developer move: some of them fire no queue
// event, so the desk's work would otherwise wait for the next sweep.
func (d *Desk) reconcileMe(ctx context.Context) {
	me := d.userID(filament.FromContext(ctx))
	if me == "" {
		return
	}
	if err := d.Reconcile(ctx, []string{me}); err != nil {
		log.Printf("desk: reconcile for %s after an action: %v", me, err)
	}
}

// routeItem is the route's item ID and the signed-in user's Approver. An
// action's form runs on that record's routes, after the resource found the
// record and the action was allowed for it.
func (d *Desk) routeItem(ctx context.Context) (string, *requests.Approver) {
	fc := filament.FromContext(ctx)
	if fc == nil || fc.Context == nil {
		return "", nil
	}
	return fc.Param("id"), d.approver(fc)
}

// routePrice is the price waiting at the user's stage on the route's item.
func (d *Desk) routePrice(ctx context.Context) (int64, bool) {
	id, a := d.routeItem(ctx)
	if id == "" || a == nil {
		return 0, false
	}
	above, err := d.cfg.Queue.PriceFor(ctx, a, id)
	return above, err == nil
}

// mergeTargets lists, for merge, the other items waiting at the user's
// stage, by summary.
func (d *Desk) mergeTargets(ctx context.Context) []forms.Option {
	id, a := d.routeItem(ctx)
	if a == nil {
		return nil
	}
	items, err := d.cfg.Queue.Waiting(ctx, a)
	if err != nil {
		log.Printf("desk: merge targets for %s: %v", id, err)
		return nil
	}
	out := make([]forms.Option, 0, len(items))
	for _, it := range items {
		if it.ID == id {
			continue
		}
		label := it.Summary
		if label == "" {
			label = it.ID
		}
		out = append(out, forms.Option{Value: it.ID, Label: label})
	}
	return out
}

// aboveNote is the pass_on form's line "Price from above: 50.00", for the
// route's item.
type aboveNote struct{ d *Desk }

func (aboveNote) GetName() string { return "price_from_above" }

func (n aboveNote) Render(ctx context.Context, _ map[string]any, _ map[string]string) string {
	above, ok := n.d.routePrice(ctx)
	if !ok {
		return ""
	}
	return `<p class="filament-helper">` + html.EscapeString("Price from above: "+formatMinor(above)) + `</p>`
}

// rowText is a text entry of the view page whose value fn reads off the
// row.
func rowText(name, label string, fn func(r *ApprovalRow) string) renderedEntry {
	return renderedEntry{name: name, render: func(record any) string {
		r, _ := record.(*ApprovalRow)
		if r == nil || r.Item == nil || r.View == nil {
			return ""
		}
		return infolists.TextEntry(name).Label(label).Render(map[string]any{name: fn(r)})
	}}
}

// assigneeLabel is who holds the item's open desk work: the agent,
// "Waiting" while nobody does, "—" when the desk has none.
func (d *Desk) assigneeLabel(a *Assignment) string {
	switch {
	case a == nil:
		return "—"
	case a.AgentID == "":
		return "Waiting"
	}
	return d.names(context.Background(), []string{a.AgentID})[a.AgentID]
}

// historyItems is the item's history as the queue cut it for the user.
func (d *Desk) historyItems(record any) []infolists.TimelineItem {
	r, _ := record.(*ApprovalRow)
	if r == nil || r.View == nil {
		return nil
	}
	var ids []string
	for _, h := range r.View.History {
		ids = append(ids, h.By)
	}
	names := d.names(context.Background(), ids)
	items := make([]infolists.TimelineItem, 0, len(r.View.History))
	for _, h := range r.View.History {
		it := itemHistoryItem(h)
		if h.By != "" {
			by := "by " + names[h.By]
			if it.Body != "" {
				by = it.Body + "\n" + by
			}
			it.Body = by
		}
		items = append(items, it)
	}
	return items
}

// itemHistoryItem is one state change of an item as a timeline item. Rows
// of other stages come bare (no stage, no one, no reason).
func itemHistoryItem(h *requests.History) infolists.TimelineItem {
	it := infolists.TimelineItem{At: h.At, Color: "info"}
	at := ""
	if h.Stage.Name != "" {
		at = " at " + h.Stage.Name
	}
	switch {
	case h.From == requests.StateQuoted && h.To == requests.StateQuoted && h.Stage.Name != "" && h.Stage.Name != requests.StageDeveloper:
		switch choice, amount, _ := strings.Cut(h.Reason, " "); choice {
		case "pass":
			it.Title = "Price passed on" + at
			if n, err := strconv.ParseInt(amount, 10, 64); err == nil {
				it.Title += " at " + formatMinor(n)
			}
		case "pay":
			it.Title, it.Color = "Price paid"+at, "success"
		case "decline":
			it.Title, it.Color = "Price declined"+at, "danger"
		default:
			it.Title = "Price decided" + at
		}
	case h.To == requests.StateRejected:
		it.Title, it.Body, it.Color = "Rejected"+at, h.Reason, "danger"
	case h.To == requests.StateMerged:
		it.Title, it.Body, it.Color = "Merged", h.Reason, "gray"
	case h.From == requests.StatePending && (h.To == requests.StatePending || h.To == requests.StateWithDeveloper):
		it.Title, it.Color = "Approved"+at, "success"
		if at == "" {
			it.Title = "Approved at a stage"
		}
	case h.From == "":
		it.Title, it.Color = "Arrived", "gray"
	default:
		it.Title = stateLabel(h.From) + " → " + stateLabel(h.To)
		it.Body = h.Reason
	}
	return it
}

// approvalSource is one requester on the view page.
type approvalSource struct {
	ItemID, ID, Original string
	HasRecording         bool
}

// approvalSources are the requesters of an approval row, or nil.
func approvalSources(record any) []*approvalSource {
	r, _ := record.(*ApprovalRow)
	if r == nil || r.View == nil || len(r.View.Sources) == 0 {
		return nil
	}
	list := make([]*approvalSource, len(r.View.Sources))
	for i, s := range r.View.Sources {
		list[i] = &approvalSource{ItemID: r.Item.ID, ID: s.ID, Original: s.Original, HasRecording: s.HasRecording}
	}
	return list
}

// renderSources draws each requester's original words, with their
// recording when the user's stage may hear it.
func (d *Desk) renderSources(record any) string {
	list := approvalSources(record)
	if len(list) == 0 {
		return ""
	}
	entry := infolists.RepeatableEntry("sources").Schema(
		infolists.TextEntry("original").Label("Original words"),
		infolists.AudioEntry("recording").Label("Recording").Source(d.recordingSource),
	)
	entry.Label("Requesters") // BaseEntry.Label: RepeatableEntry has no chainable one
	return entry.Render(map[string]any{"sources": list})
}

// recordingSource is a requester's recording as a data: URI, or "" when
// there is none to play. Only a source the queue showed with a recording
// (its stage may hear it) is looked up: its recording ID through the
// queue's store (Config.QueueStore), the audio through the support
// store's RecordingStore (Support.OpenRecording), which must hold it for
// the source's own ticket. Only audio types play.
func (d *Desk) recordingSource(record any) (src, mime string) {
	return d.openRecording(context.Background(), record)
}

// sourceAudio is the recording of requester index, for the audio endpoint.
func (d *Desk) sourceAudio(ctx context.Context, record any, index int) (src, mime string) {
	list := approvalSources(record)
	if index < 0 || index >= len(list) {
		return "", ""
	}
	return d.openRecording(ctx, list[index])
}

// apiSources sends each requester's original words, with the recording's
// audio URL when the user's stage may hear it. The recording is not opened
// here: HasRecording decides, and the audio endpoint opens it on demand.
func (d *Desk) apiSources(ac infolists.APIContext, record any) (map[string]any, bool) {
	list := approvalSources(record)
	if len(list) == 0 {
		return nil, false
	}
	items := make([]map[string]any, len(list))
	for i, s := range list {
		item := map[string]any{"words": s.Original}
		if s.HasRecording && ac.AudioURL != nil {
			item["audio_url"] = ac.AudioURL("sources", i)
		}
		items[i] = item
	}
	return map[string]any{"name": "sources", "type": "sources", "label": "Requesters", "items": items}, true
}

// openRecording is recordingSource under ctx.
func (d *Desk) openRecording(ctx context.Context, record any) (src, mime string) {
	s, _ := record.(*approvalSource)
	if s == nil || !s.HasRecording || d.cfg.QueueStore == nil {
		return "", ""
	}
	if _, ok := d.cfg.Support.Store().(support.RecordingStore); !ok {
		return "", ""
	}
	sources, err := d.cfg.QueueStore.Sources(ctx, s.ItemID)
	if err != nil {
		log.Printf("desk: sources of item %s: %v", s.ItemID, err)
		return "", ""
	}
	var found *requests.Source
	for _, x := range sources {
		if x.ID == s.ID && x.ItemID == s.ItemID {
			found = x
		}
	}
	if found == nil || found.RecordingID == "" {
		return "", ""
	}
	ticketID, rec, audio, err := d.cfg.Support.OpenRecording(ctx, found.RecordingID)
	if err != nil || ticketID != found.TicketID || len(audio) == 0 {
		if err != nil {
			log.Printf("desk: recording %s: %v", found.RecordingID, err)
		}
		return "", ""
	}
	mime = strings.ToLower(strings.TrimSpace(rec.MimeType))
	if !strings.HasPrefix(mime, "audio/") {
		return "", ""
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(audio), mime
}

// maxMinor is the largest amount, in minor units: the queue's largest
// quote (1,000,000,000 major units).
const maxMinor = 1_000_000_000 * 100

// parseMinor reads an amount in major units with at most two decimals
// ("500", "12.5", "12.50") as minor units.
func parseMinor(v any) (int64, error) {
	var s string
	switch x := v.(type) {
	case string:
		s = x
	case float64:
		s = strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		s = strconv.Itoa(x)
	case int64:
		s = strconv.FormatInt(x, 10)
	}
	s = strings.TrimSpace(s)
	bad := errors.New("Enter an amount above zero, like 500 or 12.50.")
	if s == "" {
		return 0, bad
	}
	whole, frac, hasFrac := strings.Cut(s, ".")
	if whole == "" || len(frac) > 2 || (hasFrac && frac == "") || !digits(whole) || !digits(frac) {
		return 0, bad
	}
	for len(frac) < 2 {
		frac += "0"
	}
	if len(whole) > 10 {
		return 0, bad
	}
	w, _ := strconv.ParseInt(whole, 10, 64)
	f, _ := strconv.ParseInt(frac, 10, 64)
	n := w*100 + f
	if n <= 0 || n > maxMinor {
		return 0, bad
	}
	return n, nil
}

func digits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// formatMinor writes minor units as major units with two decimals.
func formatMinor(n int64) string { return fmt.Sprintf("%d.%02d", n/100, n%100) }

func intakeKindLabel(kind string) string {
	switch kind {
	case support.IntakeBug:
		return "Bug"
	case support.IntakeFeature:
		return "Feature"
	}
	return kind
}

// itemStateLabel is the item's state, with the stage it waits at while
// pending.
func itemStateLabel(it *requests.Item) string {
	if it.State == requests.StatePending {
		return "Waiting at " + it.Stage().Name
	}
	return stateLabel(it.State)
}

func stateLabel(s requests.State) string {
	switch s {
	case requests.StatePending:
		return "Waiting"
	case requests.StateWithDeveloper:
		return "With the developer"
	case requests.StateAccepted:
		return "Accepted"
	case requests.StateQuoted:
		return "Quoted"
	case requests.StateAgreed:
		return "Agreed"
	case requests.StateInProgress:
		return "In progress"
	case requests.StateDone:
		return "Done"
	case requests.StateRejected:
		return "Rejected"
	case requests.StateMerged:
		return "Merged"
	case "":
		return "New"
	}
	return string(s)
}
