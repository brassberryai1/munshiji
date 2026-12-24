package main

import "testing"

func TestMatchStatement(t *testing.T) {
	v := []VoucherFull{
		{Type: "Payment", No: "1", DateISO: "2026-11-26", Ledgers: []VLine{{Name: "Kotak", Amount: 100}}},
		{Type: "Receipt", No: "2", DateISO: "2026-11-27", Ledgers: []VLine{{Name: "Kotak", Amount: 100}}},
	}
	rows := []scanMatchRow{{Date: "2026-11-26", Debit: 100}, {Date: "2026-11-26", Debit: 100}, {Date: "2026-11-26", Credit: 100}}
	m := matchStatement("kotak", rows, v)
	if len(m) != 2 {
		t.Fatalf("want 2 matches, got %+v", m)
	}
	if len(matchStatement("HDFC", rows, v)) != 0 {
		t.Fatal("other bank must not match")
	}
}
