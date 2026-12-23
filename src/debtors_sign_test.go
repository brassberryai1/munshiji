package main

import "testing"

// 1.320: credit par baithi party receivables se ghatni chahiye.
func TestDebtorsFallbackKeepsTheSign(t *testing.T) {
	rows := []Party{
		debtorsFallbackParty("Debtor One", 8400000),
		debtorsFallbackParty("Debtor Two", 1600000),
		debtorsFallbackParty("Advance Party", -2500000),
	}
	total := 0
	for _, p := range rows {
		total += p.Total
	}
	if total != 7500000 {
		t.Fatalf("signed total = %d, want 7500000 (8.4m + 1.6m - 2.5m)", total)
	}
	if rows[2].Dr {
		t.Fatalf("a party in credit must not be marked as a debit")
	}
	// jo purana vyavhaar tha - absolute value - wo 11.5m deta, aur wahi galti thi
	abs := 0
	for _, p := range rows {
		if p.Total < 0 {
			abs += -p.Total
		} else {
			abs += p.Total
		}
	}
	if abs != 12500000 {
		t.Fatalf("absolute-value check = %d, want 12500000", abs)
	}
}
