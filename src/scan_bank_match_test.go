//go:build write

package main

import "testing"

// 1.347: statement ka bank Tally ke ledger se - ek match to seedha, do to poochho.
func TestResolveStatementBank(t *testing.T) {
	led := []string{"Kotak Mahindra Bank", "HDFC Bank", "Cash", "Sample Bank"}
	if got, _ := resolveStatementBank("KOTAK MAHINDRA BANK A/c XX1234", led); got != "Kotak Mahindra Bank" {
		t.Fatalf("one match expected, got %q", got)
	}
	got, cands := resolveStatementBank("Kotak Mahindra Bank", []string{"Kotak Mahindra Bank", "Kotak Bank OD", "Cash"})
	if got != "" || len(cands) != 2 {
		t.Fatalf("two matches must ask, got %q with %d candidates", got, len(cands))
	}
	if got, cands := resolveStatementBank("Some Other Bank", led); got != "" || len(cands) != 0 {
		t.Fatalf("no match must ask with no candidates, got %q / %d", got, len(cands))
	}
	if got, _ := resolveStatementBank("", led); got != "" {
		t.Fatalf("empty hint must not match anything, got %q", got)
	}
}
