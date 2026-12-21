package main

// 1.143: DSP jawab me taraf kabhi shabd se aati hai, kabhi sirf nishaan se.
// Pehle sirf shabd dekha jaata tha, isliye -1600000.00 (credit) "Dr" ban gaya
// aur creditor Balance Sheet par asset dikha. Fixture: bada book, jahan
// Trial Balance khaali aata hai aur Group Summary jawab deta hai.

import "testing"

func TestSideFromWordOrSign(t *testing.T) {
	cases := []struct {
		raw  string
		v    float64
		want bool // true = Dr
	}{
		{"1600000.00 Dr", 1600000, true},
		{"1600000.00 Cr", 1600000, false},
		{"-1600000.00", -1600000, false}, // credit, nishaan se
		{"1600000.00", 1600000, true},    // debit
		{"-0.00", 0, true},
	}
	for _, c := range cases {
		if got := sideOfAmount(c.raw, c.v); got != c.want {
			t.Errorf("sideOfAmount(%q) = %v, want %v", c.raw, got, c.want)
		}
	}
}

func TestDSPReplyPutsCreditorsOnTheCreditSide(t *testing.T) {
	reply := `<ENVELOPE><BODY><DATA>` +
		`<DSPACCINFO><DSPACCNAME><DSPDISPNAME>Creditor One</DSPDISPNAME></DSPACCNAME>` +
		`<DSPCLAMTA><DSPCLAMT>-1600000.00</DSPCLAMT></DSPCLAMTA></DSPACCINFO>` +
		`<DSPACCINFO><DSPACCNAME><DSPDISPNAME>Debtor One</DSPDISPNAME></DSPACCNAME>` +
		`<DSPCLAMTA><DSPCLAMT>439000.00</DSPCLAMT></DSPCLAMTA></DSPACCINFO>` +
		`</DATA></BODY></ENVELOPE>`
	rows := parseLedgerBalances(reply)
	if len(rows) != 2 {
		t.Fatalf("want 2 ledgers, got %d", len(rows))
	}
	byName := map[string]ledgerBal{}
	for _, r := range rows {
		byName[r.Name] = r
	}
	if byName["Creditor One"].Dr {
		t.Error("a credit balance must not be marked Dr just because it carries no Cr word")
	}
	if !byName["Debtor One"].Dr {
		t.Error("a debit balance must stay Dr")
	}
}
