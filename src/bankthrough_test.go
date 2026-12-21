//go:build write

package main

import "testing"

// 1.186: bank wale receipt ka doosra side Tally ka wahi ledger hona chahiye.
func TestExactLedgerNameForBank(t *testing.T) {
	names := map[string]string{
		"kotakmahindrabank": "Kotak Mahindra Bank",
		"icicibank":         "ICICI Bank",
		"cash":              "Cash",
	}
	cases := []struct {
		want string
		got  string
		ok   bool
	}{
		{"Kotak Mahindra Bank", "Kotak Mahindra Bank", true},
		{"kotak mahindra bank", "Kotak Mahindra Bank", true},
		{"KOTAK MAHINDRA BANK", "Kotak Mahindra Bank", true},
		{"ICICI", "", false},     // aadha naam kabhi nahi
		{"HDFC Bank", "", false}, // Tally me nahi hai to nahi
		{"", "", false},          // khaali
	}
	for _, c := range cases {
		got, ok := exactLedgerName(names, c.want)
		if ok != c.ok || got != c.got {
			t.Fatalf("exactLedgerName(%q) = %q,%v; want %q,%v", c.want, got, ok, c.got, c.ok)
		}
	}
}
