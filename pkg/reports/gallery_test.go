package reports

import (
	"os"
	"testing"
	"time"
)

// TestGallery writes every component to the file named by REPORTS_GALLERY,
// for looking at in a browser.
func TestGallery(t *testing.T) {
	out := os.Getenv("REPORTS_GALLERY")
	if out == "" {
		t.Skip("set REPORTS_GALLERY to a file path to write the gallery")
	}
	css, _ := os.ReadFile("../assets/dist/filament.css")
	js, _ := os.ReadFile("../assets/dist/filament.js")
	months := []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
	money := func(v float64) string { return "LKR " + Compact(v) }
	body := Tiles(
		Tile{Label: "Earned in November", Value: "LKR 260.5M", Delta: "+4.2%", DeltaGood: 1, Caption: "vs October", Spark: []float64{3, 4, 4, 5, 4, 6, 7, 6, 8}},
		Tile{Label: "Collected", Value: "LKR 207.1M", Delta: "-8.1%", DeltaGood: -1, Caption: "vs October"},
		Tile{Label: "Receivables", Value: "LKR 260.3M", Caption: "165M over 90 days", URL: "#"},
		Tile{Label: "Paid ahead", Value: "LKR 199.2M", Caption: "not yet earned"},
		Tile{Label: "Collection rate", Value: "95.2%", Caption: "of 12 months' billing, paid", URL: "#",
			Info: HTML(`<p>Money received in the last twelve months as a share of what was invoiced in them.</p><table><tr><td>Money received</td><td>231,412,560</td></tr><tr><td>less refunds</td><td>−2,104,000</td></tr><tr><td>÷ invoices raised</td><td>240,901,330</td></tr><tr class="rp-strong"><td>Collection rate</td><td>95.2%</td></tr></table>`)},
		Tile{Label: "Students", Value: "748", Info: HTML(`<p>Students earning tuition this month.</p>`)},
	) +
		NewTable(Col{Title: "Code"}, Col{Title: "Account"}, Col{Title: "At the end", Num: true}).
			AddRow("1000", Popover(HTML(`<a href="#">Bank and cash</a>`), "Bank and cash", HTML(`<p>Two receipts.</p>`)), Popover("+300,000", "Bank and cash", HTML(`<table><tr><td>RC-1</td><td>150,000</td></tr><tr><td>RC-2</td><td>150,000</td></tr><tr class="rp-strong"><td>Total</td><td>300,000</td></tr></table>`))).
			AddRow("2100", "Fees received in advance", PopoverURL("−50,000", "Fees received in advance", "/no-such-snippet")).
			AddRow("1000", "Bank and cash (a year)", Popover("+6,778,875,781", "Bank and cash: at the end of May 2026", HTML(`<p>How the balance moved over the year. Debit balances are positive.</p><table><tr><td></td><td>Debits</td><td>Credits</td><td></td></tr><tr><td>Dec 25</td><td>1,209,057,181.25</td><td>1,235,433.00</td><td>6,778,875,781.41</td></tr><tr><td>Jan 26</td><td>1,209,057,181.25</td><td>1,235,433.00</td><td>6,778,875,781.41</td></tr><tr><td>Feb</td><td>1,209,057,181.25</td><td>1,235,433.00</td><td>6,778,875,781.41</td></tr><tr><td>Mar</td><td>1,209,057,181.25</td><td>1,235,433.00</td><td>6,778,875,781.41</td></tr><tr><td>Apr</td><td>1,209,057,181.25</td><td>1,235,433.00</td><td>6,778,875,781.41</td></tr><tr><td>May</td><td>1,209,057,181.25</td><td>1,235,433.00</td><td>6,778,875,781.41</td></tr><tr class="rp-strong"><td>At the end of May 2026</td><td></td><td></td><td>6,778,875,781.41</td></tr></table>`))).Render() +
		NewFilters("/x").Select("period", "Period", "2026-11", Option{"2026-11", "November 2026"}, Option{"2026-10", "October 2026"}).
			Select("campus", "Campus", "", Option{"", "All campuses"}, Option{"1", "Colombo"}).Extra(`<a class="btn btn-secondary btn-sm">Export</a>`).Render() +
		Grid(2,
			NewBarChart("Billed, collected and earned").Subtitle("LKR, by month, 2026").Labels(months...).Format(money).
				Add(Series{Name: "Billed", Values: []float64{17e6, 127e6, 12e6, 219e6, 12e6, 1523e6, 15e6, 133e6, 106e6, 132e6, 9e6, 0.5e6}},
					Series{Name: "Collected", Values: []float64{1181e6, 162e6, 161e6, 158e6, 158e6, 61e6, 1235e6, 178e6, 163e6, 169e6, 162e6, 19e6}},
					Series{Name: "Earned", Values: []float64{373e6, 272e6, 270e6, 267e6, 358e6, 261e6, 389e6, 288e6, 284e6, 378e6, 279e6, 276e6}, Line: true, Slot: 3}).Render(),
			NewBarChart("Receivables by age").Subtitle("LKR at month end").Labels(months...).Stacked().Format(money).
				Add(Series{Name: "Not due", Values: []float64{24, 4, 6, 8, 11, 0, 25, 4, 6, 8, 11, 11}},
					Series{Name: "0–30", Values: []float64{75, 15, 18, 1, 19, 14, 132, 17, 32, 30, 31, 37}},
					Series{Name: "31–90", Values: []float64{12, 49, 48, 24, 19, 23, 14, 131, 141, 59, 61, 55}},
					Series{Name: "Over 90", Values: []float64{49, 50, 50, 69, 89, 78, 72, 73, 74, 159, 172, 177}}).Render(),
			NewLineChart("Revenue against budget").Subtitle("LKR, by month").Labels(months...).Format(money).MarkLabel(10, "today").
				Add(Series{Name: "Earned", Values: []float64{373e6, 272e6, 270e6, 267e6, 358e6, 261e6, 389e6, 288e6, 284e6, 378e6, 279e6, 276e6}},
					Series{Name: "Budget", Values: []float64{360e6, 280e6, 280e6, 280e6, 350e6, 280e6, 400e6, 300e6, 300e6, 380e6, 300e6, 300e6}, Dashed: true, Muted: true}).Render(),
			Waterfall("From billed to earned", "November 2026, LKR", money,
				Step{Label: "Billed", Value: 9.4e6, Total: true}, Step{Label: "Billed earlier, earned now", Value: 265e6},
				Step{Label: "Billed now, earned later", Value: -6e6}, Step{Label: "Paused (sick leave)", Value: -7.3e6},
				Step{Label: "Kept from students who left", Value: 2.1e6}, Step{Label: "Earned", Value: 263.2e6, Total: true}),
			Card("Revenue by programme", "Earned in 2026, LKR", BarList(money,
				BarRow{Label: "BSc Computer Science", Value: 420e6, Href: "#"}, BarRow{Label: "BBA", Value: 381e6, Note: "2,378 students"},
				BarRow{Label: "BSc Nursing", Value: 319e6}, BarRow{Label: "Diploma in IT", Value: 59e6})),
			Card("Admissions funnel", "2026 July intake", Funnel(
				Stage{Name: "Leads", Count: 9120}, Stage{Name: "Applied", Count: 5010}, Stage{Name: "Offered", Count: 3560},
				Stage{Name: "Deposit", Count: 2200}, Stage{Name: "Enrolled", Count: 1987})),
			Card("Receivables", "LKR 260.3M at 30 November", Segmented(money,
				Part{Name: "Not due", Value: 11e6, Tone: "muted"}, Part{Name: "0–30 days", Value: 27e6, Tone: "good"},
				Part{Name: "31–90 days", Value: 57e6, Tone: "warn"}, Part{Name: "91–180 days", Value: 93e6, Tone: "serious"}, Part{Name: "Over 180 days", Value: 72e6, Tone: "bad"})),
			Card("Students", "", NewTable(Col{Title: "Student"}, Col{Title: "Programme"}, Col{Title: "Status"}, Col{Title: "Seats"}, Col{Title: "Owed", Num: true}).
				Add(Row{Cells: []any{"Fathima Rizvi", "BBA → BSc CS", Badge("Active", "good"), Meter(0.58, "warn"), "LKR 0"}, Href: "#"},
					Row{Cells: []any{"Kasun Perera", "Diploma in IT", Badge("Stopped attending", "warn"), Meter(0.9, ""), "LKR 24,000"}, Tone: "warn"}).
				Total("2 students", "", "", "", "LKR 24,000").Render()),
		) +
		Card("Fathima Rizvi", "What happened, on one line", NewStrip(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)).
			Lane("Programme", Span{From: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC), Label: "BBA"},
				Span{From: time.Date(2026, 1, 11, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), Label: "BSc Computer Science", Tone: "slot3"}).
			Lane("Leave", Span{From: time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 4, 2, 0, 0, 0, 0, time.UTC), Label: "Sick", Tone: "warn"}).
			Lane("Money").Mark(2, time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC), "Paid LKR 120,000", "good").Mark(2, time.Date(2026, 7, 9, 0, 0, 0, 0, time.UTC), "Paid LKR 144,000", "good").
			Today(time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)).Render()) +
		Callout("warn", "Attending but not billed", "12 students in the July 2026 intake have attendance and no tuition invoice.") +
		Tabs(1, Tab{"Overview", "#"}, Tab{"Ledger", "#"}, Tab{"What if", "#"}) +
		KeyValue(Pair{"Programme", "BSc Computer Science"}, Pair{"Intake", "2026 January"}, Pair{"Status", Badge("Active", "good")})
	theme := os.Getenv("REPORTS_THEME")
	page := `<!doctype html><html class="` + theme + `"><head><meta charset="utf-8"><style>` + string(css) + `</style></head><body><div class="filament-content">` + body + `</div><script>` + string(js) + `</script></body></html>`
	if err := os.WriteFile(out, []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
}
