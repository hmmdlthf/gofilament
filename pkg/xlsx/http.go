package xlsx

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

var notInName = regexp.MustCompile(`[^A-Za-z0-9]+`)

// Serve sends a workbook to download. name is what to call the file, without
// ".xlsx"; it is made safe.
func Serve(w http.ResponseWriter, name string, sheets ...Sheet) error {
	book, err := Workbook(sheets...)
	if err != nil {
		return err
	}
	name = strings.Trim(strings.ToLower(notInName.ReplaceAllString(name, "-")), "-")
	if name == "" {
		name = "file"
	}
	h := w.Header()
	h.Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	h.Set("Content-Disposition", `attachment; filename="`+name+`.xlsx"`)
	h.Set("Content-Length", strconv.Itoa(len(book)))
	_, _ = w.Write(book)
	return nil
}
