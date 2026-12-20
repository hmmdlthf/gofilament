package reports

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/golaravel/gofilament/pkg/xlsx"
)

var (
	tagRE    = regexp.MustCompile(`<[^>]*>`)
	figureRE = regexp.MustCompile(`^[−-]?[\d,]+(\.\d+)?$`)
)

// plain is a cell as text: markup removed, entities decoded.
func plain(v any) string {
	switch x := v.(type) {
	case HTML:
		return strings.TrimSpace(html.UnescapeString(tagRE.ReplaceAllString(string(x), "")))
	case string:
		return x
	case nil:
		return ""
	}
	return fmt.Sprint(v)
}

// Records returns the table as plain text: its headings and its rows, the
// totals row last. Only the columns shown are included (see Choose).
// Figures in number columns lose their thousands separators, and a dash for
// "nothing" becomes an empty cell, so that a spreadsheet reads them as
// numbers.
func (t *Table) Records() (headers []string, rows [][]string) {
	for i, c := range t.cols {
		if t.shown(i) {
			headers = append(headers, c.Title)
		}
	}
	conv := func(r Row) []string {
		out := make([]string, 0, len(r.Cells))
		for i, c := range r.Cells {
			if !t.shown(i) {
				continue
			}
			s := plain(c)
			if i < len(t.cols) && t.cols[i].Num {
				switch {
				case s == "–" || s == "-":
					s = ""
				case figureRE.MatchString(s):
					s = strings.ReplaceAll(strings.ReplaceAll(s, ",", ""), "−", "-")
				}
			}
			out = append(out, s)
		}
		return out
	}
	for _, r := range t.rows {
		rows = append(rows, conv(r))
	}
	if t.foot != nil {
		rows = append(rows, conv(*t.foot))
	}
	return headers, rows
}

// CSV returns the table as a CSV file. It starts with a byte-order mark so
// that Excel opens it as UTF-8.
func (t *Table) CSV() []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	w := csv.NewWriter(&buf)
	headers, rows := t.Records()
	_ = w.Write(headers)
	_ = w.WriteAll(rows)
	w.Flush()
	return buf.Bytes()
}

// XLSX returns the table as an Excel workbook with one sheet.
func (t *Table) XLSX(sheet string) ([]byte, error) {
	if len(sheet) > 31 { // Excel's limit for a sheet name
		sheet = sheet[:31]
	}
	headers, rows := t.Records()
	return xlsx.Build(sheet, headers, rows)
}
