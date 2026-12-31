package contracts

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/hmmdlthf/golaravel/pkg/contracts"
	"github.com/hmmdlthf/golaravel/pkg/payment"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/gofilament/pkg/widgets"
)

// ---- stages -----------------------------------------------------------------------------

// StageRow is a stage of a project.
type StageRow struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Amount   float64 `json:"amount"`
	Day      string  `json:"day"`
	State    string  `json:"state"`
	Done     string  `json:"done"`
	Paper    string  `json:"paper"`
	Who      string  `json:"who,omitempty"`
	Contract string  `json:"contract,omitempty"`

	paidIn
	x *contracts.Contract
	g contracts.Stage
}

const waiting, late, ready, invoiced = "To do", "Late", "Done, to invoice", "Invoiced"

var stageColors = map[string]string{waiting: "gray", late: "danger", ready: "warning", invoiced: "success"}

func stageRow(x *contracts.Contract, i int, today, cur string) StageRow {
	g := x.Stages[i]
	r := StageRow{paidIn: paidIn(cur), ID: g.ID, Name: g.Name, Amount: units(g.Amount, cur), Day: g.Day, Done: g.Done, Paper: g.Paper, State: waiting, x: x, g: g}
	switch {
	case g.Paper != "":
		r.State = invoiced
	case g.Done != "":
		r.State = ready
	case g.Day != "" && g.Day < today:
		r.State = late
	}
	return r
}

func (s *Screens) stages() *filament.BaseResource[*StageRow] {
	no := func(*filament.Context, *StageRow) bool { return false }
	res := resource[*StageRow](s, SlugStages, "Stage", "Stages", "flag", 2)
	res.RecordID(func(r *StageRow) string { return r.ID }).CanCreate(func(*filament.Context) bool { return false }).CanEdit(no).CanDelete(no).
		Tabs(tab("open", "Not invoiced"), tab("ready", "Done, to invoice"), tab("late", "Late"), tab("invoiced", "Invoiced"))
	res.Table(func(t *tables.Table[*StageRow]) *tables.Table[*StageRow] {
		return t.Columns(
			column("name", "Stage", func(r *StageRow) any { return r.Name }).Weight("bold").Searchable(),
			column("who", "Customer", func(r *StageRow) any { return r.Who }).Searchable(),
			column("contract", "Contract", func(r *StageRow) any { return r.Contract }).Searchable(),
			badge("state", "Status", stageColors, func(r *StageRow) any { return r.State }),
			column("amount", "Price", func(r *StageRow) any { return r.Amount }).Money(""),
			column("day", "Planned for", func(r *StageRow) any { return r.Day }),
			column("done", "Done on", func(r *StageRow) any { return r.Done }).Toggleable(),
			column("paper", "Invoice", func(r *StageRow) any { return r.Paper }).Toggleable(),
		).Actions(
			s.stageDone("done", "Done", "check-circle", true, "It can be invoiced after this.").Color("success"),
			s.stageDone("undone", "Not done after all", "arrow-uturn-left", false, "It isn't invoiced until it is done."),
			tables.ViewAction[*StageRow](),
		).BulkActions(tables.ExportBulkAction())
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		state := infolists.BadgeEntry("state").Colors(stageColors)
		state.Label("Status")
		return il.Schema(infolists.Section("Stage").Columns(3).Schema(
			infolists.TextEntry("name").Label("Stage").Weight("bold"), infolists.TextEntry("who").Label("Customer").Weight("bold"), state,
			infolists.TextEntry("contract").Label("Contract"), infolists.TextEntry("amount").Label("Price").MoneyIn(inCurrency), infolists.TextEntry("day").Label("Planned for"),
			infolists.TextEntry("done").Label("Done on"), infolists.TextEntry("paper").Label("Invoice")))
	})
	rows := func(ctx *filament.Context) ([]*StageRow, error) {
		if !s.sees(ctx) {
			return nil, filament.ErrForbidden
		}
		list, err := s.cfg.Contracts.List(ctx.GoContext(), s.owner(ctx))
		if err != nil {
			return nil, err
		}
		today, cur := s.today(ctx), s.currency(ctx)
		var out []*StageRow
		for _, x := range list {
			for i := range x.Stages {
				if x.Stopped != "" && x.Stages[i].Done == "" {
					continue // it won't happen
				}
				r := stageRow(x, i, today, cur)
				r.Who, r.Contract = x.Customer.Name, x.Number+" "+x.Name
				out = append(out, &r)
			}
		}
		slices.SortStableFunc(out, func(a, b *StageRow) int { return strings.Compare(cmp.Or(a.Day, "9"), cmp.Or(b.Day, "9")) })
		return out, nil
	}
	res.OnList(func(ctx *filament.Context, search, _, _ string, n, perPage int, filters map[string]string) ([]*StageRow, int, error) {
		list, err := rows(ctx)
		if err != nil {
			return nil, 0, err
		}
		search = strings.ToLower(strings.TrimSpace(search))
		want := map[string]string{"ready": ready, "late": late, "invoiced": invoiced}[filters["show"]]
		return page(slices.DeleteFunc(list, func(r *StageRow) bool {
			return want != "" && r.State != want || want == "" && r.State == invoiced || !strings.Contains(strings.ToLower(r.Name+" "+r.Who+" "+r.Contract), search)
		}), n, perPage)
	})
	res.OnFind(func(ctx *filament.Context, id string) (*StageRow, error) {
		list, err := rows(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range list {
			if r.ID == id {
				return r, nil
			}
		}
		return nil, filament.ErrRecordNotFound
	})
	return res
}

func (s *Screens) stageDone(name, label, icon string, done bool, words string) *tables.TableAction[*StageRow] {
	return action(s, name, label, icon, func(r *StageRow) bool { return r.g.Paper == "" && (r.g.Done == "") == done },
		func(ctx context.Context, fc *filament.Context, owner string, r *StageRow, _ map[string]any) error {
			_, err := s.cfg.Contracts.StageDone(ctx, owner, r.x.ID, r.g.ID, s.name(fc), done)
			return s.explain(err)
		}).RequiresConfirmation().ModalDescription(words).SuccessMessage("Written down")
}

// ---- licences -----------------------------------------------------------------------------

// LicenceRow is a licence on the screen, and in its form.
type LicenceRow struct {
	ID       string  `json:"id"`
	Kind     string  `json:"kind"`
	Name     string  `json:"name"`
	Customer string  `json:"customer"`
	Who      string  `json:"who"`
	Key      string  `json:"key"`
	Seats    int     `json:"seats"`
	Start    string  `json:"start"`
	End      string  `json:"end"`
	State    string  `json:"state"`
	Contract string  `json:"contract"`
	Paid     string  `json:"paid"`
	Note     string  `json:"note"`
	Reason   string  `json:"reason"`
	Log      []event `json:"log"`

	l     *contracts.Licence
	today string
}

const valid, notYet, expired, blocked, held, soon = "Valid", "Not started", "Expired", "Blocked", "On hold", "Ends soon"

var licenceColors = map[string]string{valid: "success", soon: "warning", notYet: "gray", expired: "danger", blocked: "danger", held: "warning"}

// contractsOf are the owner's contracts by ID.
func (s *Screens) contractsOf(ctx *filament.Context) (map[string]*contracts.Contract, error) {
	list, err := s.cfg.Contracts.List(ctx.GoContext(), s.owner(ctx))
	out := make(map[string]*contracts.Contract, len(list))
	for _, x := range list {
		out[x.ID] = x
	}
	return out, err
}

func licenceRow(l *contracts.Licence, with *contracts.Contract, today string) *LicenceRow {
	r := &LicenceRow{ID: l.ID, Kind: l.Kind, Name: l.Name, Customer: l.Customer.ID, Who: l.Customer.Name, Key: l.Key, Seats: l.Seats, Start: l.Start, End: l.End,
		Contract: l.ContractID, Note: l.Note, Reason: l.Reason, l: l, today: today}
	state := l.State(today, with)
	if r.State = map[contracts.LicenceState]string{contracts.Valid: valid, contracts.NotYet: notYet, contracts.Expired: expired, contracts.Blocked: blocked, contracts.Held: held}[state]; state == contracts.Valid && l.EndsSoon(today) {
		r.State = soon
	}
	if with != nil {
		r.Paid = with.Number + " " + with.Name
	}
	return r
}

func (s *Screens) licences() *filament.BaseResource[*LicenceRow] {
	c := s.cfg.Contracts
	res := resource[*LicenceRow](s, SlugLicences, "Licence", "Licences and renewals", "key", 3)
	edit := func(ctx *filament.Context, _ *LicenceRow) bool { return s.edits(ctx) }
	res.RecordID(func(r *LicenceRow) string { return r.ID }).CanEdit(edit).CanDelete(edit).
		Tabs(&filament.ResourceTab{Key: "all", Label: "All"}, tab("soon", "Ends soon"), tab("expired", "Expired"), tab("off", "Blocked or on hold"))
	is := func(want ...string) func(*LicenceRow) bool {
		return func(r *LicenceRow) bool { return slices.Contains(want, r.State) }
	}
	res.Table(func(t *tables.Table[*LicenceRow]) *tables.Table[*LicenceRow] {
		return t.Columns(
			column("name", "Name", func(r *LicenceRow) any { return r.Name }).Weight("bold").Searchable(),
			column("kind", "What it is", func(r *LicenceRow) any { return r.Kind }),
			column("who", "Customer", func(r *LicenceRow) any { return r.Who }).Searchable(),
			badge("state", "Status", licenceColors, func(r *LicenceRow) any { return r.State }),
			column("end", "Last day", func(r *LicenceRow) any { return cmp.Or(r.End, "Never ends") }),
			column("key", "Key", func(r *LicenceRow) any { return r.Key }).Copyable().Toggleable(),
			column("paid", "Paid with", func(r *LicenceRow) any { return r.Paid }).Toggleable(),
		).Actions(
			action(s, "renew", "Renew", "arrow-path", func(r *LicenceRow) bool { return r.End != "" }, func(ctx context.Context, fc *filament.Context, owner string, r *LicenceRow, data map[string]any) error {
				n, err := whole("months", data["months"])
				if err != nil {
					return err
				}
				l, err := c.Renew(ctx, owner, r.ID, s.name(fc), n)
				if err != nil {
					return s.explain(err, "months")
				}
				return filament.ActionNotice("Renewed until " + l.End + ".")
			}).Color("success").ModalDescription("The time is added after its last day, or from today when that is over.").
				Form(fields(forms.Select("months").Label("For how long").Required().Default("12").OptionList(pick("A month", 1), pick("3 months", 3), pick("6 months", 6),
					pick("A year", 12), pick("2 years", 24), pick("3 years", 36), pick("5 years", 60)))).SuccessMessage("Renewed"),
			tables.ViewAction[*LicenceRow](),
			tables.EditAction[*LicenceRow]().Label("Change"),
			action(s, "block", "Block", "lock-closed", func(r *LicenceRow) bool { return !r.l.Blocked }, func(ctx context.Context, fc *filament.Context, owner string, r *LicenceRow, data map[string]any) error {
				_, err := c.Block(ctx, owner, r.ID, s.name(fc), true, text(data["why"]))
				return s.explain(err)
			}).Color("danger").Form(fields(forms.TextInput("why").Label("Why").Required().MaxLength(500))).SuccessMessage("Blocked"),
			action(s, "allow", "Allow again", "lock-open", is(blocked), func(ctx context.Context, fc *filament.Context, owner string, r *LicenceRow, _ map[string]any) error {
				_, err := c.Block(ctx, owner, r.ID, s.name(fc), false, "")
				return s.explain(err)
			}).RequiresConfirmation().SuccessMessage("Allowed again"),
		).BulkActions(tables.ExportBulkAction())
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		state := infolists.BadgeEntry("state").Colors(licenceColors)
		state.Label("Status")
		return il.Schema(infolists.Section("Licence").Columns(3).Schema(
			infolists.TextEntry("name").Label("Name").Weight("bold"), infolists.TextEntry("kind").Label("What it is"), state,
			infolists.TextEntry("who").Label("Customer").Weight("bold"), infolists.TextEntry("start").Label("First day"), infolists.TextEntry("end").Label("Last day"),
			infolists.TextEntry("key").Label("Key").Copyable(), infolists.TextEntry("seats").Label("How many may use it"), infolists.TextEntry("paid").Label("Paid with"),
			infolists.TextEntry("reason").Label("Why it is blocked"), infolists.TextEntry("note").Label("Note")), happened())
	})
	res.Form(s.licenceForm)
	rows := func(ctx *filament.Context) ([]*LicenceRow, error) {
		if !s.sees(ctx) {
			return nil, filament.ErrForbidden
		}
		list, err := c.Licences(ctx.GoContext(), s.owner(ctx))
		if err != nil {
			return nil, err
		}
		with, err := s.contractsOf(ctx)
		today := s.today(ctx)
		out := make([]*LicenceRow, len(list))
		for i, l := range list {
			out[i] = licenceRow(l, with[l.ContractID], today)
		}
		return out, err
	}
	res.OnList(func(ctx *filament.Context, search, _, _ string, n, perPage int, filters map[string]string) ([]*LicenceRow, int, error) {
		list, err := rows(ctx)
		if err != nil {
			return nil, 0, err
		}
		search = strings.ToLower(strings.TrimSpace(search))
		shows := map[string]func(*LicenceRow) bool{"soon": func(r *LicenceRow) bool { return r.l.EndsSoon(r.today) }, "expired": is(expired), "off": is(blocked, held)}[filters["show"]]
		return page(slices.DeleteFunc(list, func(r *LicenceRow) bool {
			return shows != nil && !shows(r) || !strings.Contains(strings.ToLower(strings.Join([]string{r.Name, r.Kind, r.Who, r.Key, r.Note, r.Paid}, " ")), search)
		}), n, perPage)
	})
	one := func(ctx *filament.Context, id string) (*contracts.Licence, error) {
		if !s.sees(ctx) {
			return nil, filament.ErrForbidden
		}
		l, err := c.Licence(ctx.GoContext(), s.owner(ctx), id)
		return l, s.explain(err)
	}
	res.OnFind(func(ctx *filament.Context, id string) (*LicenceRow, error) {
		l, err := one(ctx, id)
		if err != nil {
			return nil, err
		}
		var with *contracts.Contract
		if l.ContractID != "" {
			with, err = c.Contract(ctx.GoContext(), s.owner(ctx), l.ContractID)
			log(ctx.GoContext(), "contract of a licence", err)
		}
		r := licenceRow(l, with, s.today(ctx))
		r.Log = events(l.Log)
		return r, nil
	})
	save := func(ctx *filament.Context, id string, data map[string]any) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		l := &contracts.Licence{}
		var err error
		if id != "" {
			if l, err = one(ctx, id); err != nil {
				return err
			}
		}
		for k, to := range map[string]*string{"kind": &l.Kind, "name": &l.Name, "key": &l.Key, "note": &l.Note, "contract": &l.ContractID} {
			if v, ok := data[k]; ok {
				*to = text(v)
			}
		}
		for k, to := range map[string]*string{"start": &l.Start, "end": &l.End} {
			if v, ok := data[k]; ok {
				*to = day(v)
			}
		}
		if v, ok := data["seats"]; ok {
			if l.Seats, err = whole("seats", v); err != nil {
				return err
			}
		}
		if v, ok := data["customer"]; ok && (l.Customer.ID == "" || text(v) != l.Customer.ID) {
			if l.Customer, err = s.customer(ctx, v); err != nil {
				return err
			}
		}
		if truthy(data["new_key"]) && l.Key == "" {
			l.Key = contracts.NewKey()
		}
		out, err := c.SaveLicence(ctx.GoContext(), s.owner(ctx), *l, s.name(ctx))
		if err != nil {
			return s.explainForm(err, "kind", "name", "customer", "key", "seats", "start", "end", "contract", "note")
		}
		if id == "" {
			filament.SetCreatedID(ctx, out.ID)
		}
		return nil
	}
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error { return save(ctx, "", data) })
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error { return save(ctx, id, data) })
	res.OnDelete(func(ctx *filament.Context, id string) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		return s.explain(c.DeleteLicence(ctx.GoContext(), s.owner(ctx), id))
	})
	return res
}

func (s *Screens) licenceForm(f *forms.Form) *forms.Form {
	kinds := make([]forms.Option, len(s.cfg.Kinds))
	for i, k := range s.cfg.Kinds {
		kinds[i] = pick(k, k)
	}
	paid := forms.Select("contract").Label("Paid with the contract").Searchable().OptionsUsing(func(ctx context.Context) []forms.Option {
		fc := filament.FromContext(ctx)
		if !s.edits(fc) {
			return nil
		}
		list, err := s.cfg.Contracts.List(ctx, s.owner(fc))
		log(ctx, "contracts to choose", err)
		var out []forms.Option
		for _, x := range list {
			out = append(out, pick(x.Customer.Name+", "+x.Number+" "+x.Name, x.ID))
		}
		return out
	})
	return f.Schema(
		forms.Section("Licence").Columns(2).Schema(
			forms.Select("kind").Label("What it is").Required().OptionList(kinds...),
			forms.TextInput("name").Label("Name").Required().MaxLength(200).Placeholder("example.com"),
			s.customerField(),
			help(paid, "While that contract is paused or has ended, this is on hold"),
		),
		forms.Section("How long").Columns(2).Schema(
			forms.DatePicker("start").Label("First day").DefaultUsing(func(ctx context.Context) any { return s.today(filament.FromContext(ctx)) }),
			help(forms.DatePicker("end").Label("Last day"), "Empty: it never ends"),
		),
		forms.Section("Key").Columns(2).Schema(
			forms.TextInput("key").Label("Key").MaxLength(500),
			help(forms.Toggle("new_key").Label("Make a new key for me"), "Only while the key is empty"),
			help(forms.TextInput("seats").Label("How many may use it").Numeric(), "0: not counted"),
			forms.Textarea("note").Label("Note").Rows(2).ColumnSpan(2),
		),
	)
}

// ---- dashboard --------------------------------------------------------------------------

// Income shows on the dashboard what the contracts bring in a month. It is
// hidden while there are none.
func (s *Screens) Income() *widgets.StatsOverviewWidget {
	sum := func(ctx *filament.Context) contracts.Summary {
		if !s.sees(ctx) {
			return contracts.Summary{}
		}
		list, err := s.cfg.Contracts.List(ctx.GoContext(), s.owner(ctx))
		log(ctx.GoContext(), "income", err)
		return contracts.Sum(list, s.today(ctx))
	}
	w := widgets.NewStatsOverviewWidget(func(ctx *filament.Context) []widgets.Stat {
		n, cur := sum(ctx), s.currency(ctx)
		list := s.link(ctx, SlugContracts, "")
		return []widgets.Stat{
			*widgets.NewStat("Contracts bring in a month", payment.FormatMoney(n.Monthly, cur)).Description("From contracts that repeat").Color("success").URL(list),
			*widgets.NewStat("New this month", payment.FormatMoney(n.New, cur)).Description("A month").Color("info").URL(list),
			*widgets.NewStat("Lost this month", payment.FormatMoney(n.Lost, cur)).Description("A month").Color("danger").URL(list + "?show=ended"),
			*widgets.NewStat("Stages still to invoice", payment.FormatMoney(n.Open, cur)).Description("Of projects that run").Color("warning").URL(s.link(ctx, SlugStages, "")),
		}
	})
	w.Key("contracts-income").VisibleWhen(func(ctx *filament.Context) bool { return sum(ctx) != contracts.Summary{} })
	return w
}

// ending are the contracts and licences that end soon, the first first.
func (s *Screens) ending(ctx *filament.Context) []map[string]any {
	if !s.sees(ctx) {
		return nil
	}
	today := s.today(ctx)
	var out []map[string]any
	add := func(who, what, day, then, slug, id string) {
		out = append(out, map[string]any{"who": who, "what": what, "day": day, "then": then, widgets.RowURL: s.link(ctx, slug, id)})
	}
	list, err := s.cfg.Contracts.List(ctx.GoContext(), s.owner(ctx))
	log(ctx.GoContext(), "ending contracts", err)
	for _, x := range list {
		if x.EndsSoon(today) {
			then := "Ends"
			if x.Term > 0 {
				then = "Goes on"
			}
			add(x.Customer.Name, x.Number+" "+x.Name, x.End, then, SlugContracts, x.ID)
		}
	}
	keys, err := s.cfg.Contracts.Licences(ctx.GoContext(), s.owner(ctx))
	log(ctx.GoContext(), "ending licences", err)
	for _, l := range keys {
		if l.EndsSoon(today) {
			add(l.Customer.Name, l.Name, l.End, "Ends", SlugLicences, l.ID)
		}
	}
	slices.SortStableFunc(out, func(a, b map[string]any) int { return strings.Compare(a["day"].(string), b["day"].(string)) })
	return out
}

// Ending shows on the dashboard which contracts and licences end soon.
func (s *Screens) Ending() *widgets.TableWidget {
	w := widgets.NewTableWidget("Contracts and licences that end soon").
		Columns(widgets.TableWidgetColumn{Name: "who", Label: "Customer"}, widgets.TableWidgetColumn{Name: "what", Label: "What"},
			widgets.TableWidgetColumn{Name: "day", Label: "Last day"}, widgets.TableWidgetColumn{Name: "then", Label: "Then"}).
		Rows(func(ctx *filament.Context) []map[string]any {
			list := s.ending(ctx)
			return list[:min(len(list), 8)]
		})
	w.Span(3).Key("contracts-ending").VisibleWhen(func(ctx *filament.Context) bool { return len(s.ending(ctx)) > 0 })
	return w
}
