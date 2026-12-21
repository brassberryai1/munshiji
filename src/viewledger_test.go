package main

// 1.155: naam se na pata chale to voucher ka kaam dekha jaata hai. Ye test
// usi rule ko seedha chalata hai - fixture ki lines se, haath se banayi hui.

import "testing"

func TestViewOfLedgers(t *testing.T) {
	cash := map[string]bool{"cash": true}
	bank := map[string]bool{"sample bank": true}
	cases := []struct {
		name  string
		lines []string
		want  string
	}{
		{"sale by its lines", []string{"Debtor Two\t89250.00\tD", "Sales Accounts\t85000.00\tC"}, "sales"},
		{"purchase by its lines", []string{"Purchase Accounts\t100000.00\tD", "Creditor One\t100000.00\tC"}, "purchase"},
		{"receipt by its lines", []string{"Sample Bank\t50000.00\tD", "Debtor One\t50000.00\tC"}, "bank_receipt"},
		{"payment by its lines", []string{"Creditor One\t25000.00\tD", "Sample Bank\t25000.00\tC"}, "payment"},
		{"nothing to go on", []string{"Freight Inward\t700.00\tD", "Round Off\t0.30\tC"}, ""},
		{"no lines at all", nil, ""},
	}
	for _, c := range cases {
		if got := viewOfLedgers(c.lines, cash, bank); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
