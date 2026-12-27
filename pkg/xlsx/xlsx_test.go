package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"strings"
	"testing"
)

func TestBuild(t *testing.T) {
	book, err := Build("Revenue", []string{"Programme", "Earned"}, [][]string{{"BSc <CS> & Law", "1234.5"}, {"MBA", ""}})
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(book), int64(len(book)))
	if err != nil {
		t.Fatalf("not a zip: %v", err)
	}
	var sheet string
	for _, f := range zr.File {
		if f.Name == "xl/worksheets/sheet1.xml" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			rc.Close()
			sheet = string(b)
		}
	}
	for _, want := range []string{"Programme", "BSc &lt;CS&gt; &amp; Law", "<v>1234.5</v>"} {
		if !strings.Contains(sheet, want) {
			t.Errorf("sheet lacks %q", want)
		}
	}
}

func TestWorkbook(t *testing.T) {
	book, err := Workbook(Sheet{Name: "Tax: 10/2026", Header: []string{"Phone", "Card", "Amount"}, Rows: [][]string{{"0771234567", "199012345678", "-0.50"}}},
		Sheet{Name: "A name that is far too long for a spreadsheet"}, Sheet{Name: "a name that is far too long for a sheet"})
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(book), int64(len(book)))
	if err != nil {
		t.Fatal(err)
	}
	all := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		all[f.Name] = string(b)
		for d := xml.NewDecoder(bytes.NewReader(b)); ; {
			if _, err := d.Token(); err == io.EOF {
				break
			} else if err != nil {
				t.Fatalf("%s: %v", f.Name, err)
			}
		}
	}
	for file, want := range map[string]string{
		"xl/worksheets/sheet1.xml": `>0771234567</t></is></c><c r="B2" t="inlineStr"><is><t xml:space="preserve">199012345678</t></is></c><c r="C2"><v>-0.50</v>`,
		"xl/workbook.xml":          `name="Tax- 10-2026" sheetId="1" r:id="rId1"/><sheet name="A name that is far too long for" sheetId="2" r:id="rId2"/><sheet name="a name that is far too long f 2"`,
		"[Content_Types].xml":      "/xl/worksheets/sheet3.xml",
	} {
		if !strings.Contains(all[file], want) {
			t.Errorf("%s lacks %s: %s", file, want, all[file])
		}
	}
	if _, err := Workbook(); err == nil {
		t.Error("a workbook without sheets")
	}
}
