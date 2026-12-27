package filament

import (
	"archive/zip"
	"bytes"
	"testing"
)

// Excel writes long phone numbers as 9.4771234567E10.
func TestImportLongNumbers(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w, _ := z.Create("xl/worksheets/sheet1.xml")
	_, _ = w.Write([]byte(`<worksheet><sheetData><row><c r="A1"><v>9.4771234567E10</v></c><c r="B1"><v>12.5</v></c><c r="C1" t="str"><v>1E3 shop</v></c></row></sheetData></worksheet>`))
	_ = z.Close()
	rows, err := readImportTable(&buf)
	if err != nil || rows[0][0] != "94771234567" || rows[0][1] != "12.5" || rows[0][2] != "1E3 shop" {
		t.Fatalf("%v %v", rows, err)
	}
}
