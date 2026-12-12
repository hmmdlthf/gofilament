package filament

import "github.com/golaravel/gofilament/pkg/xlsx"

// buildXLSX writes a single-sheet .xlsx workbook: a bold header row, then
// the rows (numbers as numbers, everything else as text).
func buildXLSX(sheetName string, headers []string, rows [][]string) ([]byte, error) {
	return xlsx.Build(sheetName, headers, rows)
}
