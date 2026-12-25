package accounting

import (
	"context"
	"fmt"
	"strings"

	"github.com/hmmdlthf/golaravel/pkg/books"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/tables"
)

// StatementRow is a line of the profit and loss or the balance sheet: an
// account with its amount, or a total.
type StatementRow struct {
	ID       string   `json:"id"`
	Section  string   `json:"section"`
	Line     string   `json:"line"`
	Code     string   `json:"code"`
	Amount   *float64 `json:"amount"`
	Total    *float64 `json:"total"`
	Currency string   `json:"currency"`
}

// statement builds the rows of a report.
type statement struct {
	cur  string
	rows []*StatementRow
}

func (s *statement) add(section, line, code string, amount, total *int64) {
	r := &StatementRow{ID: fmt.Sprint(len(s.rows) + 1), Section: section, Line: line, Code: code}
	if amount != nil || total != nil {
		r.Currency = s.cur
	}
	if amount != nil {
		v := units(*amount, s.cur)
		r.Amount = &v
	}
	if total != nil {
		v := units(*total, s.cur)
		r.Total = &v
	}
	s.rows = append(s.rows, r)
}

func (s *statement) accounts(section string, list []books.Row) {
	for _, x := range list {
		s.add(section, x.Name, x.Code, &x.Amount, nil)
	}
}

func (s *statement) total(section, line string, n int64) { s.add(section, line, "", nil, &n) }

func (s *statement) missing(r books.Report) {
	if len(r.Missing) > 0 {
		s.add("Note", notIncluded(r.Missing), "", nil, nil)
	}
}

func (a *Accounting) statementScreen(slug, one, many, icon string, sort int, filter tables.FilterInterface,
	load func(gc context.Context, filters map[string]string, currency string) (*statement, error)) *filament.BaseResource[*StatementRow] {
	res := resource[*StatementRow](a, slug, one, many, icon, sort)
	res.RecordID(func(r *StatementRow) string { return r.ID }).Pagination(500).PerPageOptions(500)
	res.Table(func(t *tables.Table[*StatementRow]) *tables.Table[*StatementRow] {
		return t.Columns(
			tables.TextColumn[*StatementRow]("section").Label("Section"),
			tables.TextColumn[*StatementRow]("line").Label("Line").Weight("bold"),
			tables.TextColumn[*StatementRow]("code").Label("Code").Toggleable(),
			tables.TextColumn[*StatementRow]("amount").Label("Amount").Money(""),
			tables.TextColumn[*StatementRow]("total").Label("Total").Money("").Weight("bold"),
			tables.TextColumn[*StatementRow]("currency").Label("Currency"),
		).Filters(filter, tables.RefinedFilter("currency").Label("Only one currency")).
			BulkActions(tables.ExportBulkAction())
	})
	res.OnList(func(ctx *filament.Context, _, _, _ string, _, _ int, filters map[string]string) ([]*StatementRow, int, error) {
		gc, ok := a.scope(ctx)
		if !ok {
			return nil, 0, nil
		}
		s, err := load(gc, filters, oneCurrency(filters))
		if err != nil {
			return nil, 0, err
		}
		return s.rows, len(s.rows), nil
	})
	res.FacetCounts(a.currencyFacet)
	res.OnFind(func(*filament.Context, string) (*StatementRow, error) { return nil, filament.ErrRecordNotFound })
	return res
}

// oneCurrency is the first currency chosen ("": all, in the base currency).
func oneCurrency(filters map[string]string) string {
	cur, _, _ := strings.Cut(filters["currency"], ",")
	return strings.ToUpper(strings.TrimSpace(cur))
}

func (a *Accounting) currencyFacet(ctx *filament.Context, column, _ string, _ map[string]string) (map[string]int, error) {
	gc, ok := a.scope(ctx)
	if !ok || column != "currency" {
		return nil, nil
	}
	curs, err := a.cfg.Books.Currencies(gc)
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	for _, cur := range curs {
		out[cur] = 1
	}
	return out, nil
}

func (a *Accounting) profit() *filament.BaseResource[*StatementRow] {
	return a.statementScreen(SlugProfit, "Profit and loss line", "Profit and loss", "chart-bar", 4,
		tables.DateRangeFilter("period").Label("Period (default: this month)"),
		func(gc context.Context, filters map[string]string, currency string) (*statement, error) {
			from, to := a.period(filters["period"])
			pl, err := a.cfg.Books.ProfitAndLoss(gc, from, to, currency)
			if err != nil {
				return nil, err
			}
			s := &statement{cur: pl.Currency}
			s.accounts("Income", pl.Income)
			s.total("Income", "Total income", pl.TotalIncome)
			if len(pl.Direct) > 0 {
				s.accounts("Costs of what you sold", pl.Direct)
				s.total("Costs of what you sold", "Left after those costs (gross profit)", pl.GrossProfit)
			}
			s.accounts("Running costs", pl.Expenses)
			s.total("Running costs", "Total running costs", pl.TotalExpenses)
			s.total("Result", "Profit", pl.Profit)
			s.missing(pl.Report)
			return s, nil
		})
}

func (a *Accounting) balanceSheet() *filament.BaseResource[*StatementRow] {
	return a.statementScreen(SlugBalanceSheet, "Balance sheet line", "Balance sheet", "document-text", 5,
		tables.DateRangeFilter("as_of").Label("On (end date; default: today)"),
		func(gc context.Context, filters map[string]string, currency string) (*statement, error) {
			_, to := a.period(filters["as_of"])
			bs, err := a.cfg.Books.BalanceSheet(gc, to, currency)
			if err != nil {
				return nil, err
			}
			s := &statement{cur: bs.Currency}
			s.accounts("What you have", bs.Assets)
			s.total("What you have", "Total", bs.TotalAssets)
			s.accounts("What you owe", bs.Liabilities)
			s.total("What you owe", "Total", bs.TotalLiabilities)
			s.accounts("Yours", bs.Equity)
			if bs.EarlierProfit != 0 {
				s.add("Yours", "Profit of earlier years", "", &bs.EarlierProfit, nil)
			}
			s.add("Yours", "Profit of this year", "", &bs.YearProfit, nil)
			s.total("Yours", "Total", bs.TotalEquity)
			s.missing(bs.Report)
			return s, nil
		})
}

// TrialRow is an account on the trial balance.
type TrialRow struct {
	Code          string  `json:"code"`
	Account       string  `json:"account"`
	Type          string  `json:"type"`
	Opening       float64 `json:"opening"`
	Debit         float64 `json:"debit"`
	Credit        float64 `json:"credit"`
	ClosingDebit  float64 `json:"closing_debit"`
	ClosingCredit float64 `json:"closing_credit"`
	Currency      string  `json:"currency"`
}

func (a *Accounting) trialBalance() *filament.BaseResource[*TrialRow] {
	res := resource[*TrialRow](a, SlugTrialBalance, "Trial balance line", "Trial balance", "scale", 6)
	res.RecordID(func(r *TrialRow) string { return r.Code }).Pagination(500).PerPageOptions(500)
	res.Table(func(t *tables.Table[*TrialRow]) *tables.Table[*TrialRow] {
		return t.Columns(
			tables.TextColumn[*TrialRow]("code").Label("Code"),
			tables.TextColumn[*TrialRow]("account").Label("Account").Weight("bold").Searchable(),
			tables.TextColumn[*TrialRow]("type").Label("Type").Toggleable(),
			tables.TextColumn[*TrialRow]("opening").Label("Opening (debit +)").Money("").Toggleable(),
			tables.TextColumn[*TrialRow]("debit").Label("Debit").Money("").Summarize(tables.Sum),
			tables.TextColumn[*TrialRow]("credit").Label("Credit").Money("").Summarize(tables.Sum),
			tables.TextColumn[*TrialRow]("closing_debit").Label("Closing debit").Money("").Summarize(tables.Sum),
			tables.TextColumn[*TrialRow]("closing_credit").Label("Closing credit").Money("").Summarize(tables.Sum),
			tables.TextColumn[*TrialRow]("currency").Label("Currency"),
		).Filters(
			tables.DateRangeFilter("period").Label("Period (default: this month)"),
			tables.RefinedFilter("currency").Label("Only one currency"),
		).BulkActions(tables.ExportBulkAction())
	})
	load := func(ctx *filament.Context, search string, filters map[string]string) ([]*TrialRow, error) {
		gc, ok := a.scope(ctx)
		if !ok {
			return nil, nil
		}
		from, to := a.period(filters["period"])
		tb, err := a.cfg.Books.TrialBalance(gc, from, to, oneCurrency(filters))
		if err != nil {
			return nil, err
		}
		search = strings.ToLower(strings.TrimSpace(search))
		var out []*TrialRow
		for _, x := range tb.Rows {
			if search != "" && !strings.Contains(strings.ToLower(x.Code+" "+x.Name), search) {
				continue
			}
			r := &TrialRow{Code: x.Code, Account: x.Name, Type: typeNames[string(x.Type)], Opening: units(x.Opening, tb.Currency),
				Debit: units(x.Debits, tb.Currency), Credit: units(x.Credits, tb.Currency), Currency: tb.Currency}
			if x.Closing >= 0 {
				r.ClosingDebit = units(x.Closing, tb.Currency)
			} else {
				r.ClosingCredit = units(-x.Closing, tb.Currency)
			}
			out = append(out, r)
		}
		if len(tb.Missing) > 0 && search == "" {
			out = append(out, &TrialRow{Code: "-", Account: notIncluded(tb.Missing)})
		}
		return out, nil
	}
	res.OnList(func(ctx *filament.Context, search, _, _ string, _, _ int, filters map[string]string) ([]*TrialRow, int, error) {
		rows, err := load(ctx, search, filters)
		return rows, len(rows), err
	})
	res.SummariesUsing(func(ctx *filament.Context, search string, filters map[string]string) (tables.Summaries, error) {
		rows, err := load(ctx, search, filters)
		if err != nil {
			return nil, err
		}
		var dr, cr, cdr, ccr float64
		for _, r := range rows {
			dr, cr, cdr, ccr = dr+r.Debit, cr+r.Credit, cdr+r.ClosingDebit, ccr+r.ClosingCredit
		}
		return tables.Summaries{"debit": {tables.Sum: dr}, "credit": {tables.Sum: cr},
			"closing_debit": {tables.Sum: cdr}, "closing_credit": {tables.Sum: ccr}}, nil
	})
	res.FacetCounts(a.currencyFacet)
	res.OnFind(func(*filament.Context, string) (*TrialRow, error) { return nil, filament.ErrRecordNotFound })
	return res
}

// MonthRow is what one month brought and cost.
type MonthRow struct {
	ID       string  `json:"id"`
	Month    string  `json:"month"`
	Income   float64 `json:"income"`
	Costs    float64 `json:"costs"`
	Profit   float64 `json:"profit"`
	Currency string  `json:"currency"`
}

func (a *Accounting) months() *filament.BaseResource[*MonthRow] {
	res := resource[*MonthRow](a, SlugMonths, "Month", "Month by month", "calendar", 3)
	res.RecordID(func(r *MonthRow) string { return r.ID }).Pagination(24).PerPageOptions(24)
	res.Table(func(t *tables.Table[*MonthRow]) *tables.Table[*MonthRow] {
		return t.Columns(
			tables.TextColumn[*MonthRow]("month").Label("Month").Weight("bold"),
			tables.TextColumn[*MonthRow]("income").Label("Income").Money(""),
			tables.TextColumn[*MonthRow]("costs").Label("Costs").Money(""),
			tables.TextColumn[*MonthRow]("profit").Label("Profit").Money("").Weight("bold"),
			tables.TextColumn[*MonthRow]("currency").Label("Currency"),
		).BulkActions(tables.ExportBulkAction())
	})
	res.OnList(func(ctx *filament.Context, _, _, _ string, _, _ int, _ map[string]string) ([]*MonthRow, int, error) {
		gc, ok := a.scope(ctx)
		if !ok {
			return nil, 0, nil
		}
		list, rep, err := a.cfg.Books.Months(gc, 24)
		if err != nil {
			return nil, 0, err
		}
		var out []*MonthRow
		for i := len(list) - 1; i >= 0; i-- {
			m := list[i]
			// months before the books started say nothing
			if i < len(list)-1 && m.Income == 0 && m.Costs == 0 && quietBefore(list[:i]) {
				break
			}
			out = append(out, &MonthRow{ID: m.Start.Format("2006-01"), Month: m.Start.Format("January 2006"), Currency: rep.Currency,
				Income: units(m.Income, rep.Currency), Costs: units(m.Costs, rep.Currency), Profit: units(m.Profit, rep.Currency)})
		}
		if len(rep.Missing) > 0 {
			out = append(out, &MonthRow{ID: "note", Month: notIncluded(rep.Missing)})
		}
		return out, len(out), nil
	})
	res.OnFind(func(*filament.Context, string) (*MonthRow, error) { return nil, filament.ErrRecordNotFound })
	return res
}

func quietBefore(list []books.Period) bool {
	for _, m := range list {
		if m.Income != 0 || m.Costs != 0 {
			return false
		}
	}
	return true
}
