package accounting

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/books"
	"github.com/hmmdlthf/golaravel/pkg/ledger"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
)

// EntryRow is a journal entry.
type EntryRow struct {
	ID          string `json:"id"`
	Date        string `json:"date"`
	Description string `json:"description"`
	Party       string `json:"party"`
	From        string `json:"from"` // accounts credited
	To          string `json:"to"`   // accounts debited
	Amount      string `json:"amount"`
	MadeBy      string `json:"made_by"`
	Status      string `json:"status"`
	Reference   string `json:"reference"`
	Note        string `json:"note"`
	Recorded    string `json:"recorded"`

	entry *books.JournalEntry
}

const (
	statusUndone = "Undone"
	statusUndo   = "Undoes another"
	byApp        = "The app"
)

func (a *Accounting) entryRow(e *books.JournalEntry) *EntryRow {
	r := &EntryRow{ID: e.ID, Date: e.Date.Format(day), Description: e.Description, Party: e.Party, MadeBy: e.By,
		Reference: e.Reference, Note: e.Note, Recorded: e.RecordedAt.In(a.cfg.Books.Location()).Format("2006-01-02 15:04"), entry: e}
	if e.Auto {
		r.MadeBy = byApp
	}
	if e.Moved != "" {
		r.Note = strings.TrimSpace(r.Note + " Belongs to " + e.Moved + ", which was closed.")
	}
	switch {
	case e.ReversedBy != "":
		r.Status = statusUndone
	case e.ReversalOf != "":
		r.Status = statusUndo
	}
	total := map[string]int64{}
	var from, to []string
	for _, ln := range e.Lines {
		total[ln.Currency] += ln.Debit
		if ln.Account == books.Exchange && len(e.Lines) > 2 {
			continue // only the link between two currencies
		}
		if ln.Debit > 0 {
			to = append(to, ln.Name)
		} else {
			from = append(from, ln.Name)
		}
	}
	r.From, r.To, r.Amount = strings.Join(from, ", "), strings.Join(to, ", "), moneys(total)
	return r
}

func (a *Accounting) journal() *filament.BaseResource[*EntryRow] {
	res := resource[*EntryRow](a, SlugJournal, "Journal entry", "Journal", "book-open", 1)
	res.RecordID(func(r *EntryRow) string { return r.ID }).
		Pagination(50).PerPageOptions(25, 50, 100, 200)
	col := func(name, label string, v func(*EntryRow) string) *tables.TextColumnDef[*EntryRow] {
		return tables.TextColumn[*EntryRow](name).Label(label).Value(func(r *EntryRow) any { return v(r) })
	}
	res.Table(func(t *tables.Table[*EntryRow]) *tables.Table[*EntryRow] {
		return t.Columns(
			col("date", "Date", func(r *EntryRow) string { return r.Date }),
			col("description", "What", func(r *EntryRow) string { return r.Description }).Weight("bold").Searchable(),
			col("party", "Who", func(r *EntryRow) string { return r.Party }).Toggleable(),
			col("from", "From (credit)", func(r *EntryRow) string { return r.From }),
			col("to", "To (debit)", func(r *EntryRow) string { return r.To }),
			col("amount", "Amount", func(r *EntryRow) string { return r.Amount }),
			tables.BadgeColumn[*EntryRow]("status").Label("Status").
				Colors(map[string]string{statusUndone: "gray", statusUndo: "gray"}).
				Value(func(r *EntryRow) any { return r.Status }),
			col("made_by", "Recorded by", func(r *EntryRow) string { return r.MadeBy }).Toggleable(),
		).
			Filters(
				tables.DateRangeFilter("period").Label("Date"),
				tables.RefinedFilter("account").Label("Account"),
			).
			HeaderActions(a.moneyOut(), a.moneyIn(), a.bill(), a.transfer(), a.manual()).
			Actions(tables.ViewAction[*EntryRow](), a.undo()).
			BulkActions(tables.ExportBulkAction())
	})
	res.OnList(func(ctx *filament.Context, search, _, _ string, n, perPage int, filters map[string]string) ([]*EntryRow, int, error) {
		gc, ok := a.scope(ctx)
		if !ok {
			return nil, 0, nil
		}
		if perPage <= 0 {
			perPage = 50
		}
		q := books.JournalQuery{Search: strings.TrimSpace(search), Limit: perPage, Offset: (max(n, 1) - 1) * perPage}
		if v := filters["period"]; strings.Trim(v, ", ") != "" {
			q.From, q.To = a.period(v)
		}
		// one account at a time: the first chosen
		if v, _, _ := strings.Cut(filters["account"], ","); v != "" {
			q.Account, _, _ = strings.Cut(strings.TrimSpace(v), " ")
		}
		list, total, err := a.cfg.Books.Entries(gc, q)
		if err != nil {
			return nil, 0, err
		}
		rows := make([]*EntryRow, len(list))
		for i, e := range list {
			rows[i] = a.entryRow(e)
		}
		return rows, total, nil
	})
	res.FacetCounts(func(ctx *filament.Context, _, _ string, _ map[string]string) (map[string]int, error) {
		gc, ok := a.scope(ctx)
		if !ok {
			return nil, nil
		}
		list, err := a.cfg.Books.Accounts(gc)
		if err != nil {
			return nil, err
		}
		out := map[string]int{}
		for _, x := range list {
			_, n, err := a.cfg.Books.Entries(gc, books.JournalQuery{Account: x.Code, Limit: 1})
			if err != nil {
				return nil, err
			}
			if n > 0 {
				out[x.Code+" "+strings.ReplaceAll(x.Name, ",", "")] = n
			}
		}
		return out, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*EntryRow, error) {
		gc, ok := a.scope(ctx)
		if !ok {
			return nil, filament.ErrRecordNotFound
		}
		e, err := a.cfg.Books.Entry(gc, id)
		if errors.Is(err, books.ErrNotFound) {
			return nil, filament.ErrRecordNotFound
		}
		if err != nil {
			return nil, err
		}
		return a.entryRow(e), nil
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		return il.Schema(infolists.Section("Entry").Columns(3).Schema(
			infolists.TextEntry("description").Label("What"), infolists.TextEntry("date").Label("Date"),
			infolists.TextEntry("amount").Label("Amount"), infolists.TextEntry("party").Label("Who"),
			infolists.TextEntry("reference").Label("Reference"), infolists.TextEntry("status").Label("Status"),
			infolists.TextEntry("made_by").Label("Recorded by"), infolists.TextEntry("recorded").Label("Recorded on"),
			infolists.TextEntry("note").Label("Note"),
		))
	})
	res.Relations(a.entryLines())
	return res
}

// LineRow is a line of a journal entry.
type LineRow struct {
	ID      string `json:"id"`
	Account string `json:"account"`
	Debit   string `json:"debit"`
	Credit  string `json:"credit"`
	Memo    string `json:"memo"`
}

func (a *Accounting) entryLines() filament.RelationManager {
	rm := filament.NewRelationManager[*LineRow]("lines", "Accounts")
	rm.Icon("list-bullet").RecordID(func(r *LineRow) string { return r.ID })
	rm.Table(func(t *tables.Table[*LineRow]) *tables.Table[*LineRow] {
		return t.Columns(
			tables.TextColumn[*LineRow]("account").Label("Account").Weight("bold"),
			tables.TextColumn[*LineRow]("debit").Label("Debit"),
			tables.TextColumn[*LineRow]("credit").Label("Credit"),
			tables.TextColumn[*LineRow]("memo").Label("Note"),
		)
	})
	rm.OnList(func(ctx *filament.Context, parentID string, _, _, _ string, _, _ int) ([]*LineRow, int, error) {
		gc, ok := a.scope(ctx)
		if !ok {
			return nil, 0, nil
		}
		e, err := a.cfg.Books.Entry(gc, parentID)
		if errors.Is(err, books.ErrNotFound) {
			return nil, 0, filament.ErrRecordNotFound
		}
		if err != nil {
			return nil, 0, err
		}
		var out []*LineRow
		for i, ln := range e.Lines {
			r := &LineRow{ID: fmt.Sprint(i + 1), Account: ln.Account + " " + ln.Name, Memo: ln.Memo}
			if ln.Debit > 0 {
				r.Debit = money(ln.Debit, ln.Currency)
			} else {
				r.Credit = money(ln.Credit, ln.Currency)
			}
			out = append(out, r)
		}
		return out, len(out), nil
	})
	return rm
}

// action is a header action of the journal for people who may edit.
func (a *Accounting) action(name, label, icon string) *tables.TableAction[*EntryRow] {
	return tables.Action[*EntryRow](name).Label(label).Icon("heroicon-" + icon).ModalHeading(label).
		Authorize(func(ctx context.Context, _ *EntryRow) bool { return a.edits(filament.FromContext(ctx)) })
}

func (a *Accounting) dateField() forms.Component {
	return forms.DatePicker("date").Label("Date").Required().DefaultUsing(a.today)
}

func (a *Accounting) currencyField(name, label string) *forms.SelectField {
	return forms.Select(name).Label(label).OptionsUsing(a.currencyOptions)
}

func (a *Accounting) amountFields() []forms.Component {
	return []forms.Component{
		forms.TextInput("amount").Label("Amount").Numeric().Required(),
		a.currencyField("currency", "Currency").Required().DefaultUsing(a.base),
	}
}

func noteFields() []forms.Component {
	return []forms.Component{
		forms.TextInput("reference").Label("Reference").MaxLength(100).Placeholder("Receipt or bank reference"),
		forms.TextInput("note").Label("Note").MaxLength(500),
	}
}

// otherCurrency asks what moved in the bank when the amount was in another
// currency.
func (a *Accounting) otherCurrency(amount, currency, label string) forms.Component {
	return forms.Section("Different currency?").
		Description("Fill this in only when " + label + " in another currency than the amount above.").
		Schema(forms.Grid(2).Schema(
			forms.TextInput(amount).Label("Amount in that currency").Numeric(),
			a.currencyField(currency, "That currency"),
		))
}

func (a *Accounting) movementForm(forLabel string, options forms.OptionsFunc, party, moneyLabel, other string) func(*forms.Form) *forms.Form {
	return func(f *forms.Form) *forms.Form {
		fields := append([]forms.Component{
			a.dateField(),
			forms.Select("for").Label(forLabel).Required().Searchable().OptionsUsing(options),
			forms.TextInput("party").Label(party).MaxLength(120),
		}, a.amountFields()...)
		if moneyLabel != "" {
			fields = append(fields, forms.Select("money").Label(moneyLabel).Required().Default(books.Bank).OptionsUsing(a.accountOptions(isMoney)))
		}
		out := []forms.Component{forms.Grid(2).Schema(append(fields, noteFields()...)...)}
		if moneyLabel != "" {
			out = append(out, a.otherCurrency("money_amount", "money_currency", other))
		}
		return f.Schema(out...)
	}
}

func (a *Accounting) movement(ctx *filament.Context, data map[string]any) (m books.Movement, err error) {
	m = books.Movement{For: text(data["for"]), Money: text(data["money"]), Currency: strings.ToUpper(text(data["currency"])),
		MoneyCurrency: strings.ToUpper(text(data["money_currency"])), Party: text(data["party"]), Reference: text(data["reference"]),
		Note: text(data["note"]), By: a.userName(ctx)}
	if m.Date, err = a.date("date", data["date"]); err != nil {
		return m, err
	}
	if m.Amount, err = minor("amount", data["amount"], m.Currency); err != nil {
		return m, err
	}
	m.MoneyAmount, err = minor("money_amount", data["money_amount"], m.MoneyCurrency)
	if err == nil && m.MoneyAmount > 0 && m.MoneyCurrency == "" {
		err = invalid("money_currency", "Choose the currency.")
	}
	return m, err
}

type record func(ctx context.Context, m books.Movement) (*ledger.Transaction, error)

func (a *Accounting) handleMovement(fn record, done string) tables.ActionHandler[*EntryRow] {
	return func(ctx context.Context, _ *EntryRow, data map[string]any) error {
		fc := filament.FromContext(ctx)
		gc, err := a.editScope(fc)
		if err != nil {
			return err
		}
		m, err := a.movement(fc, data)
		if err != nil {
			return err
		}
		if _, err := fn(gc, m); err != nil {
			return explain("amount", err)
		}
		return filament.ActionNotice(money(m.Amount, m.Currency) + " " + done)
	}
}

func (a *Accounting) moneyOut() *tables.TableAction[*EntryRow] {
	return a.action("money_out", "Money out", "arrow-up-tray").Color("primary").
		ModalDescription("Something you paid: a cost, a bill you had recorded, or money you took out.").
		Form(a.movementForm("What for", a.accountOptions(func(x books.Account) bool {
			return !x.Auto && !x.Money && x.Type != ledger.Revenue && x.Code != books.OwnerIn
		}), "Paid to", "Paid from", "the money left")).
		Handle(a.handleMovement(a.cfg.Books.MoneyOut, "recorded as paid"))
}

func (a *Accounting) moneyIn() *tables.TableAction[*EntryRow] {
	return a.action("money_in", "Money in", "arrow-down-tray").
		ModalDescription("Money that didn't come through an invoice. Payments of invoices are recorded by themselves.").
		Form(a.movementForm("Where from", a.accountOptions(func(x books.Account) bool {
			return !x.Auto && !x.Money && x.Code != books.OwnerOut
		}), "Received from", "Received in", "the money arrived")).
		Handle(a.handleMovement(a.cfg.Books.MoneyIn, "recorded as received"))
}

func (a *Accounting) bill() *tables.TableAction[*EntryRow] {
	return a.action("bill", "Bill to pay later", "document-text").
		ModalDescription("Counts as a cost now. When you pay it, record money out for \"Bills to pay\".").
		Form(a.movementForm("What for", a.accountOptions(func(x books.Account) bool {
			return !x.Auto && !x.Money && (x.Type == ledger.Expense || x.Type == ledger.Asset)
		}), "Owed to", "", "")).
		Handle(a.handleMovement(a.cfg.Books.Bill, "added to the bills to pay"))
}

func (a *Accounting) transfer() *tables.TableAction[*EntryRow] {
	return a.action("transfer", "Move money", "arrows-right-left").
		ModalDescription("Between your own accounts, such as card payments that arrived in the bank.").
		Form(func(f *forms.Form) *forms.Form {
			fields := []forms.Component{
				a.dateField(),
				forms.Select("from").Label("From").Required().Default(books.Gateways).OptionsUsing(a.accountOptions(isMoney)),
				forms.Select("to").Label("To").Required().Default(books.Bank).OptionsUsing(a.accountOptions(isMoney)),
			}
			fields = append(fields, a.amountFields()...)
			fields = append(fields, forms.TextInput("fee").Label("Fee").Numeric().HelperText("Taken on top of the amount, in the same currency."))
			return f.Schema(forms.Grid(2).Schema(append(fields, noteFields()...)...),
				a.otherCurrency("received", "received_currency", "it arrived"))
		}).
		Handle(func(ctx context.Context, _ *EntryRow, data map[string]any) error {
			fc := filament.FromContext(ctx)
			gc, err := a.editScope(fc)
			if err != nil {
				return err
			}
			t := books.Transfer{From: text(data["from"]), To: text(data["to"]), Currency: strings.ToUpper(text(data["currency"])),
				ReceivedCurrency: strings.ToUpper(text(data["received_currency"])), Reference: text(data["reference"]),
				Note: text(data["note"]), By: a.userName(fc)}
			if t.Date, err = a.date("date", data["date"]); err != nil {
				return err
			}
			if t.Amount, err = minor("amount", data["amount"], t.Currency); err != nil {
				return err
			}
			if t.Fee, err = minor("fee", data["fee"], t.Currency); err != nil {
				return err
			}
			if t.Received, err = minor("received", data["received"], t.ReceivedCurrency); err != nil {
				return err
			}
			if t.Received > 0 && t.ReceivedCurrency == "" {
				return invalid("received_currency", "Choose the currency.")
			}
			if _, err := a.cfg.Books.Transfer(gc, t); err != nil {
				return explain("amount", err)
			}
			return filament.ActionNotice(money(t.Amount, t.Currency) + " moved")
		})
}

func (a *Accounting) manual() *tables.TableAction[*EntryRow] {
	return a.action("journal_entry", "Journal entry", "pencil-square").
		ModalDescription("For corrections and opening balances. The debits must equal the credits.").
		Form(func(f *forms.Form) *forms.Form {
			return f.Schema(
				forms.Grid(2).Schema(a.dateField(), a.currencyField("currency", "Currency").Required().DefaultUsing(a.base)),
				forms.TextInput("description").Label("What is it for").Required().MaxLength(200),
				forms.Repeater("lines").Label("Lines").MinItems(2).AddActionLabel("Add a line").Grid(4).Schema(
					forms.Select("account").Label("Account").Required().Searchable().
						OptionsUsing(a.accountOptions(func(books.Account) bool { return true })),
					forms.TextInput("debit").Label("Debit").Numeric(),
					forms.TextInput("credit").Label("Credit").Numeric(),
					forms.TextInput("memo").Label("Note").MaxLength(200),
				),
				forms.TextInput("note").Label("Note").MaxLength(500),
			)
		}).
		Handle(func(ctx context.Context, _ *EntryRow, data map[string]any) error {
			fc := filament.FromContext(ctx)
			gc, err := a.editScope(fc)
			if err != nil {
				return err
			}
			e := books.Entry{Description: text(data["description"]), Note: text(data["note"]), By: a.userName(fc)}
			if e.Date, err = a.date("date", data["date"]); err != nil {
				return err
			}
			cur := strings.ToUpper(text(data["currency"]))
			items, _ := data["lines"].([]any)
			for _, it := range items {
				m, _ := it.(map[string]any)
				ln := books.Line{Account: text(m["account"]), Currency: cur, Memo: text(m["memo"])}
				if ln.Debit, err = minor("lines", m["debit"], cur); err != nil {
					return err
				}
				if ln.Credit, err = minor("lines", m["credit"], cur); err != nil {
					return err
				}
				if ln.Debit > 0 && ln.Credit > 0 {
					return invalid("lines", "A line has a debit or a credit, not both.")
				}
				e.Lines = append(e.Lines, ln)
			}
			if _, err := a.cfg.Books.Journal(gc, e); err != nil {
				return explain("lines", err)
			}
			return filament.ActionNotice("Entry recorded")
		})
}

func (a *Accounting) undo() *tables.TableAction[*EntryRow] {
	return tables.Action[*EntryRow]("undo").Label("Undo").Icon("heroicon-arrow-uturn-left").Color("danger").
		ModalHeading("Undo this entry").
		ModalDescription("Adds the opposite entry, so both stay visible in the journal.").
		Visible(func(r *EntryRow) bool { return r.entry != nil && !r.entry.Auto && r.Status == "" }).
		Authorize(func(ctx context.Context, _ *EntryRow) bool { return a.edits(filament.FromContext(ctx)) }).
		Form(func(f *forms.Form) *forms.Form {
			return f.Schema(forms.TextInput("reason").Label("Why").Required().MaxLength(200))
		}).
		Handle(func(ctx context.Context, r *EntryRow, data map[string]any) error {
			fc := filament.FromContext(ctx)
			gc, err := a.editScope(fc)
			if err != nil {
				return err
			}
			if _, err := a.cfg.Books.Reverse(gc, r.ID, text(data["reason"]), a.userName(fc)); err != nil {
				return explain("reason", err)
			}
			return filament.ActionNotice("Entry undone")
		})
}

// ActivityRow is a line on an account's own page.
type ActivityRow struct {
	ID      string `json:"id"`
	Date    string `json:"date"`
	What    string `json:"what"`
	Amount  string `json:"amount"`
	Balance string `json:"balance"`
}

// maxActivity is how many lines per currency an account's page looks at.
const maxActivity = 5000

func (a *Accounting) activity() filament.RelationManager {
	rm := filament.NewRelationManager[*ActivityRow]("activity", "Activity")
	rm.Icon("list-bullet").RecordID(func(r *ActivityRow) string { return r.ID })
	rm.Table(func(t *tables.Table[*ActivityRow]) *tables.Table[*ActivityRow] {
		return t.Columns(
			tables.TextColumn[*ActivityRow]("date").Label("Date"),
			tables.TextColumn[*ActivityRow]("what").Label("What").Weight("bold").Searchable(),
			tables.TextColumn[*ActivityRow]("amount").Label("Amount"),
			tables.TextColumn[*ActivityRow]("balance").Label("Balance after"),
		)
	})
	rm.OnList(func(ctx *filament.Context, code string, search, _, _ string, n, perPage int) ([]*ActivityRow, int, error) {
		gc, ok := a.scope(ctx)
		if !ok {
			return nil, 0, nil
		}
		curs, err := a.cfg.Books.Currencies(gc)
		if err != nil {
			return nil, 0, err
		}
		type line struct {
			at  time.Time
			row *ActivityRow
		}
		var all []line
		search = strings.ToLower(strings.TrimSpace(search))
		for _, cur := range curs {
			st, err := a.cfg.Books.AccountLines(gc, code, cur, time.Time{}, time.Time{})
			if err != nil {
				return nil, 0, err
			}
			for i, ln := range st.Lines[max(0, len(st.Lines)-maxActivity):] {
				if search != "" && !strings.Contains(strings.ToLower(ln.Description), search) {
					continue
				}
				all = append(all, line{ln.PostedAt, &ActivityRow{ID: fmt.Sprintf("%s-%s-%d", ln.TxID, cur, i),
					Date: ln.PostedAt.In(a.cfg.Books.Location()).Format(day), What: ln.Description,
					Amount: money(ln.Amount, cur), Balance: money(ln.Balance, cur)}})
			}
		}
		// newest first; at the same moment, the last recorded one first
		slices.Reverse(all)
		slices.SortStableFunc(all, func(x, y line) int { return y.at.Compare(x.at) })
		rows := make([]*ActivityRow, len(all))
		for i, ln := range all {
			rows[i] = ln.row
		}
		return page(rows, n, perPage), len(rows), nil
	})
	return rm
}
