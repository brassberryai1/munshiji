package main

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
)

// 1.442: Excel me transport ke chhah column - jo Tally ne bheja wo bhara,
// jo nahi bheja wo "no transport details sent" (khaali sheet nahi).
func TestXLSXTransportColumns(t *testing.T) {
	b, err := buildXLSX(xlsxBook{
		Company: "Spice House", Period: "01-Apr-2025 to 31-Mar-2026", Title: "All vouchers",
		Generated: "2026-12-26 14:00", Count: 2, Total: 1500,
		Rows: []searchRow{
			{Date: "16-Dec-25", Type: "Sales", No: "SH/09/26-27", Party: "Shee Laxmi", Amount: 1000},
			{Date: "17-Dec-25", Type: "Receipt", No: "R-1", Party: "Cash", Amount: 500},
		},
		Transport: map[string]map[string]string{
			trKey("Sales", "SH/09/26-27"): {"Transport": "Bombay Roadlines", "L.R no": "LR-77", "E-way bill": "7712", "Vehicle no": "DL01AB1234", "Freight": "2500"},
		},
	})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	var sheet string
	for _, f := range zr.File {
		if f.Name == "xl/worksheets/sheet1.xml" {
			rc, _ := f.Open()
			bb, _ := io.ReadAll(rc)
			rc.Close()
			sheet = string(bb)
		}
	}
	for _, want := range []string{"Transporter ID", "E-way bill", "Vehicle no", "Bombay Roadlines", "LR-77", "DL01AB1234", "no transport details sent"} {
		if !strings.Contains(sheet, want) {
			t.Errorf("sheet me %q nahi mila", want)
		}
	}
}
