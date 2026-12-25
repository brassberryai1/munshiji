package main

import (
	"os"
	"testing"
)

// 1.262: statement padhna - CSV aur PDF, dono par asli shakl.
func TestParseStatementCSV(t *testing.T) {
	csv := "Date,Narration,Debit,Credit,Balance\n" +
		"01-12-2026,UPI/RAMDEV TRADING,15000.00,,215000.00\n" +
		"03-12-2026,NEFT/ICICI SALARY,,85000.00,300000.00\n" +
		"10-12-2026,CHQ 007763 RENT,25000.00,,275000.00\n"
	res := parseStatementCSV([]byte(csv))
	if len(res.Rows) != 3 {
		t.Fatalf("%d rows, want 3 (%s)", len(res.Rows), res.Note)
	}
	r := res.Rows[0]
	if r.Date != "2026-12-01" || r.Debit != 15000 || r.Credit != 0 || r.Balance != 215000 {
		t.Fatalf("first row read as %+v", r)
	}
	if res.Rows[1].Credit != 85000 || res.Rows[1].Debit != 0 {
		t.Fatalf("credit side wrong: %+v", res.Rows[1])
	}
	if res.Rows[2].Date != "2026-12-10" || res.Rows[2].Debit != 25000 {
		t.Fatalf("third row wrong: %+v", res.Rows[2])
	}
	// a row with no date and no money is not a row
	if len(parseStatementCSV([]byte("Date,Narration,Debit\nopening balance\n")).Rows) != 0 {
		t.Fatal("a line with nothing in it was taken as a row")
	}
}

func TestParseDateWords(t *testing.T) {
	cases := map[string]string{
		"01-12-2026":  "2026-12-01",
		"1/12/26":     "2026-12-01",
		"19 Dec 2026": "2026-12-19",
		"19-Dec-26":   "2026-12-19",
		"opening":     "",
		"":            "",
	}
	for in, want := range cases {
		if got := parseDateWords(in); got != want {
			t.Fatalf("%q read as %q, want %q", in, got, want)
		}
	}
}

func TestParseAmount(t *testing.T) {
	cases := map[string]float64{"1,23,456.78": 123456.78, "15000.00": 15000, "0.00": 0, "1,000.50 Cr": 1000.5}
	for in, want := range cases {
		got, ok := parseAmount(in)
		if !ok || got != want {
			t.Fatalf("%q read as %v (%v), want %v", in, got, ok, want)
		}
	}
	if _, ok := parseAmount("-"); ok {
		t.Fatal("a dash was read as an amount")
	}
}

func TestParseStatementPDF(t *testing.T) {
	// 1.383: sample PDF har machine par nahi hota - na ho to test skip,
	// fail nahi.
	if _, err := os.Stat("/tmp/kotak-sample.pdf"); err != nil {
		t.Skip("sample statement PDF is not on this machine: " + err.Error())
	}
	res := parseStatementPDF("/tmp/kotak-sample.pdf")
	if len(res.Rows) < 4 {
		t.Fatalf("read %d rows from the sample PDF: %s", len(res.Rows), res.Note)
	}
	if res.Rows[0].Date == "" {
		t.Fatalf("no date on the first row: %+v", res.Rows[0])
	}
	// first money row: debit 15,000, balance 2,15,000
	r := res.Rows[0]
	if r.Debit != 15000 && r.Credit != 15000 {
		t.Fatalf("amount not read: %+v", r)
	}
}
