//go:build write

package main

import "testing"

// 1.258: bhejne se pehle aakhri nazar - jo entry padhi thi aur jo ab hai.
func TestEntryChangedSince(t *testing.T) {
	base := phoneEntry{ID: "ph-1", Party: "Debtor One", Date: "2026-12-19", Amount: 15000, Through: "bank", BankLedger: "Sample Bank", EditedAt: "t1"}

	if why := entryChangedSince(base, base); why != "" {
		t.Fatalf("an unchanged entry was refused: %q", why)
	}
	removed := base
	removed.RemovedOnPC = true
	if why := entryChangedSince(base, removed); why == "" {
		t.Fatal("an entry deleted while being written was not stopped")
	}
	edited := base
	edited.EditedAt = "t2"
	if why := entryChangedSince(base, edited); why == "" {
		t.Fatal("an entry edited while being written was not stopped")
	}
	money := base
	money.Amount = 12000
	if why := entryChangedSince(base, money); why == "" {
		t.Fatal("an entry whose amount changed was not stopped")
	}
	party := base
	party.Party = "Debtor Two"
	if why := entryChangedSince(base, party); why == "" {
		t.Fatal("an entry whose party changed was not stopped")
	}
}
