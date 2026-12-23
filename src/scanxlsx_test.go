package main

// 1.263: Excel padhne ka test - asli .xlsx jaisa zip banate hain (shared
// strings, date style, numeric cells) aur dekhte hain ki rows theek aayein.

import (
	"archive/zip"
	"bytes"
	"testing"
)

func makeXLSX(t *testing.T, sheet string, shared []string, dateXF int) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, body string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	ss := `<?xml version="1.0"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`
	for _, s := range shared {
		ss += `<si><t>` + s + `</t></si>`
	}
	ss += `</sst>`
	add("xl/sharedStrings.xml", ss)
	add("xl/workbook.xml", `<?xml version="1.0"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Statement" sheetId="1" r:id="rId1"/></sheets></workbook>`)
	add("xl/_rels/workbook.xml.rels", `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`)
	add("xl/styles.xml", `<?xml version="1.0"?><styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><numFmts count="1"><numFmt numFmtId="164" formatCode="dd-mm-yyyy"/></numFmts><cellXfs count="3"><xf numFmtId="0"/><xf numFmtId="164"/><xf numFmtId="4"/></cellXfs></styleSheet>`)
	add("xl/worksheets/sheet1.xml", sheet)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestParseXLSXStatement(t *testing.T) {
	shared := []string{"Date", "Narration", "Debit", "Credit", "Balance",
		"UPI/RAMDEV TRADING", "NEFT/ICICI SALARY", "CHQ 007763 RENT"}
	sheet := `<?xml version="1.0"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>` +
		// header
		`<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c><c r="C1" t="s"><v>2</v></c><c r="D1" t="s"><v>3</v></c><c r="E1" t="s"><v>4</v></c></row>` +
		// 2026-12-01, debit 15000, balance 215000
		`<row r="2"><c r="A2" s="1"><v>46357</v></c><c r="B2" t="s"><v>5</v></c><c r="C2" s="2"><v>15000</v></c><c r="D2" s="2"><v>0</v></c><c r="E2" s="2"><v>215000</v></c></row>` +
		// 2026-12-03, credit 85000, balance 300000
		`<row r="3"><c r="A3" s="1"><v>46359</v></c><c r="B3" t="s"><v>6</v></c><c r="C3" s="2"><v>0</v></c><c r="D3" s="2"><v>85000</v></c><c r="E3" s="2"><v>300000</v></c></row>` +
		// 2026-12-10, debit 25000, balance 275000
		`<row r="4"><c r="A4" s="1"><v>46366</v></c><c r="B4" t="s"><v>7</v></c><c r="C4" s="2"><v>25000</v></c><c r="D4" s="2"><v>0</v></c><c r="E4" s="2"><v>275000</v></c></row>` +
		`</sheetData></worksheet>`
	data := makeXLSX(t, sheet, shared, 1)
	res := parseStatementXLSX(data)
	if len(res.Rows) != 3 {
		t.Fatalf("rows = %d, want 3 (note: %s)", len(res.Rows), res.Note)
	}
	if res.Rows[0].Date != "2026-12-01" {
		t.Fatalf("first date = %q, want 2026-12-01 (Excel serial read as date)", res.Rows[0].Date)
	}
	if res.Rows[0].Debit != 15000 || res.Rows[0].Balance != 215000 {
		t.Fatalf("first row amounts wrong: %+v", res.Rows[0])
	}
	if res.Rows[1].Credit != 85000 {
		t.Fatalf("second row credit wrong: %+v", res.Rows[1])
	}
	if res.TotalDr != 40000 || res.TotalCr != 85000 {
		t.Fatalf("totals wrong: dr=%v cr=%v", res.TotalDr, res.TotalCr)
	}
	if !res.HasClose || res.Closing != 275000 {
		t.Fatalf("closing balance not taken from last row: %+v", res)
	}
}

// Do bilkul ek jaisi lines ek hi statement me: dono bachni chahiye, aur unki
// pehchaan alag honi chahiye (warna ek debit chup-chaap gayab ho jaata hai).
func TestTwoIdenticalRowsSurvive(t *testing.T) {
	csv := "Date,Narration,Debit,Credit,Balance\n" +
		"01-12-2026,UPI/RAMDEV TRADING,15000.00,,215000.00\n" +
		"01-12-2026,UPI/RAMDEV TRADING,15000.00,,215000.00\n"
	res := parseStatementCSV([]byte(csv))
	if len(res.Rows) != 2 {
		t.Fatalf("identical rows: got %d, want 2", len(res.Rows))
	}
	if res.Rows[0].Occ == res.Rows[1].Occ {
		t.Fatalf("both identical rows got occ %d - they would collapse into one voucher", res.Rows[0].Occ)
	}
}
