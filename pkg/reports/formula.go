package reports

import (
	"fmt"
	"strings"
)

// Term is one figure of a Formula.
type Term struct {
	// Op stands before the term: "+", "−", "×" or "÷". The first term
	// needs none.
	Op    string
	Label string
	// Value is the figure as people read it: a string, or HTML.
	Value any
	// Ref names where the figure stands on the page: the column of a cell in
	// the same row (Col.Key, or the name of a list's column), or the label of
	// a Tile with Info. While the working is open that place takes the
	// term's colour, as a spreadsheet colours the cells of a formula. A
	// figure that isn't on the page is only listed.
	Ref string
}

// Formula says how a figure was worked out: from which others, and with what
// amounts. HTML lays it out for Info, Working or a page of its own.
type Formula struct {
	Intro string // a sentence above it, if any
	Label string // what is worked out
	Value any    // the result, as people read it: a string, or HTML
	Terms []Term
	Note  string // a sentence under it, if any
}

// refColours is how many colours the terms take in turn (.rp-ref-1 …).
const refColours = 6

// HTML is the formula in words, then the same with its amounts.
func (f Formula) HTML() HTML { return Formulas(f) }

// Formulas lays out several formulas for one panel, one under the other. A
// place on the page (Term.Ref) has the same colour in all of them.
func Formulas(fs ...Formula) HTML {
	var b strings.Builder
	colours := map[string]int{}
	for _, f := range fs {
		f.write(&b, colours)
	}
	return HTML(b.String())
}

// write adds the formula to b. Its amounts are no table: in a cell of a list
// they would take the list's look, and its cards on a phone.
func (f Formula) write(b *strings.Builder, colours map[string]int) {
	if len(f.Terms) == 0 {
		return
	}
	var words, rows strings.Builder
	for i, t := range f.Terms {
		op := t.Op
		if op == "" && i > 0 {
			op = "+"
		}
		attrs := ` class="rp-term"`
		if t.Ref != "" {
			if colours[t.Ref] == 0 {
				colours[t.Ref] = len(colours)%refColours + 1
			}
			attrs = fmt.Sprintf(` class="rp-term rp-ref-%d" data-rp-ref="%s"`, colours[t.Ref], esc(t.Ref))
		}
		if op != "" {
			fmt.Fprintf(&words, ` <i>%s</i> `, esc(op))
		}
		fmt.Fprintf(&words, `<span%s>%s</span>`, attrs, esc(t.Label))
		fmt.Fprintf(&rows, `<div><span><i>%s</i>%s</span><span>%s</span></div>`, esc(op), esc(t.Label), cell(t.Value))
	}
	b.WriteString(`<div class="rp-formula">`)
	if f.Intro != "" {
		fmt.Fprintf(b, `<p>%s</p>`, esc(f.Intro))
	}
	fmt.Fprintf(b, `<p class="rp-formula-words"><b>%s</b> <i>=</i> %s</p><div class="rp-sum">%s<div class="rp-strong"><span><i>=</i>%s</span><span>%s</span></div></div>`,
		esc(f.Label), words.String(), rows.String(), esc(f.Label), cell(f.Value))
	if f.Note != "" {
		fmt.Fprintf(b, `<p>%s</p>`, esc(f.Note))
	}
	b.WriteString(`</div>`)
}

// Working is a figure that opens how it was worked out when it is clicked or
// tapped, or on Enter. Unlike Popover it stays shut while the mouse only
// passes over, so a table can have one in every cell. In a row that is a
// link, the figure opens its working and the rest of the row follows the link.
// The figure is a string, or HTML with no link or button in it.
func Working(figure any, title string, body HTML) HTML {
	id := popID()
	return HTML(fmt.Sprintf(`<button type="button" class="rp-calc" title="How this is worked out" aria-expanded="false" aria-controls="%s" data-rp-pop="%s">%s</button>`, id, id, cell(figure)) +
		popPanel(id, title, body))
}
