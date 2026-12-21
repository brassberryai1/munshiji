package main

import "testing"

// 1.172: tarteeb - chain pata ho to sirf chain, warna naam. "Bank Charges"
// Indirect Expenses ke neeche expense hi rehta hai, chahe naam me Bank ho.
func TestCashBankVerdictOrder(t *testing.T) {
	GROUP_PARENTS["Indirect Expenses"] = "Profit & Loss A/c"
	GROUP_PARENTS["Bank Accounts"] = "Current Assets"
	GROUP_PARENTS["Kotak Sub"] = "Bank Accounts"
	cases := []struct {
		name, parent string
		want         bool
	}{
		{"Bank Charges", "Indirect Expenses", false},
		{"Bank Interest", "Indirect Expenses", false},
		{"Kotak Mahindra Bank", "Bank Accounts", true},
		{"Kotak Mahindra Bank", "Kotak Sub", true},
		{"HDFC Current", "Bank Accounts", true},
		{"Kotak Mahindra Bank", "Unlisted Group", true}, // chain hi nahi pata: naam se
		{"Cash", "Unlisted Group", true},
		{"Sundry Debtor", "Unlisted Group", false},
	}
	for _, c := range cases {
		got, route := cashBankVerdict(c.name, c.parent)
		if got != c.want {
			t.Fatalf("%s under %q: got %v (%s), want %v", c.name, c.parent, got, route, c.want)
		}
	}
}
