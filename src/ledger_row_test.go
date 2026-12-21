package main

import "testing"

// His Tally: "List of Accounts" ke jawab me ledger ke andar uske UDF ki rows
// bhi aati hain. Unka name field ka label hota hai aur parent ledger ka group.
// Screen par wo "Primary Mobile No. - Rs 0" ki chhah rows bana rahi thin.
func TestUdfRowsAreNotLedgers(t *testing.T) {
	rows := []map[string]string{
		{"name": "Sales - Black Pepper 09041130 (Local)", "parent": "Sales Accounts", "closing": "-1400000"},
		{"name": "Primary Mobile No.", "parent": "Sales Accounts"},
		{"name": "Primary Mobile No.", "parent": "Sales Accounts"},
		{"name": "GSTIN", "parent": "Sales Accounts"},
	}
	bal := 0
	for _, r := range rows {
		if rowHasBalance(r) {
			bal++
		}
	}
	if bal != 1 {
		t.Fatalf("expected 1 row with a balance, got %d", bal)
	}
	kept := 0
	for _, r := range rows {
		if isLedgerRow(r, bal) {
			kept++
		}
	}
	if kept != 1 {
		t.Fatalf("only the real ledger should survive, kept %d", kept)
	}
	// 1.129: balance hi na ho to bhi asli ledger nahi chhutna chahiye - usko
	// vouchers me aana chahiye. Par field label, jo kisi voucher me nahi aata,
	// ledger nahi banna chahiye.
	VCH_LEDGER_NAMES = map[string]bool{"sales - black pepper 09041130 (local)": true}
	if !isLedgerRow(rows[0], 0) {
		t.Fatal("a real ledger with no balance must not be dropped")
	}
	if isLedgerRow(rows[1], 0) {
		t.Fatal("a field label must not become a ledger when there are no balances")
	}
	VCH_LEDGER_NAMES = map[string]bool{}
}
