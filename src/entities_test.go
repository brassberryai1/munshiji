package main

// 1.142: Tally jo entities aur control characters bhejta hai. Fixture
// TallyHub ke test_offline.py se liya gaya roop hai, code nahi.

import "testing"

func TestNumericEntitiesAreDecoded(t *testing.T) {
	cases := map[string]string{
		"Ungrouped&#39;s A":    "Ungrouped's A",
		"Ungrouped&#x27;s A":   "Ungrouped's A",
		"Ahmedabad&#4;":        "Ahmedabad",
		"A &amp; B":            "A & B",
		"O&#39;Brien &amp; Co": "O'Brien & Co",
		"&amp;#39; stays text": "&#39; stays text",
		"plain":                "plain",
		"tab&#9;stays":         "tab\tstays",
	}
	for in, want := range cases {
		if got := unescapeXML(in); got != want {
			t.Errorf("unescapeXML(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestControlCharactersAreDropped(t *testing.T) {
	if got := unescapeXML("Debtor\u0001 One\u007f"); got != "Debtor One" {
		t.Fatalf("control characters must go, got %q", got)
	}
}

func TestNameWithAnEntitySurvivesAReply(t *testing.T) {
	reply := `<ENVELOPE><BODY><DATA><COLLECTION>` +
		`<LEDGER NAME="Ungrouped&#39;s A&#4;"><PARENT>Sundry Debtors</PARENT>` +
		`<CLOSINGBALANCE>100.00 Dr</CLOSINGBALANCE></LEDGER>` +
		`</COLLECTION></DATA></BODY></ENVELOPE>`
	rows := parseLedgerFetchReply(reply)
	if rows["ungrouped's a"] != "Sundry Debtors" {
		t.Fatalf("the ledger must be keyed by its clean name, got %v", rows)
	}
}
