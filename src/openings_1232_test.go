package main

// 1.232: opening ka side. Tally ne khud Dr/Cr likha ho to wahi rehta hai.
// Sirf number ka nishan ho to wo usi convention me hai jisme poora jawab -
// aur credit-positive book me wo side palatni chahiye, warna Sundry Debtor ka
// debit opening "Cr" dikhta hai.

import "testing"

func openingRowsFor(t *testing.T, raw string, flipped bool) OpeningRow {
	t.Helper()
	old := BALANCE_SIGN_FIXED
	BALANCE_SIGN_FIXED = flipped
	defer func() { BALANCE_SIGN_FIXED = old }()
	rows := []map[string]string{{"name": "Ramdev Trading Co.", "parent": "Sundry Debtors", "openingbalance": raw}}
	or := openingRowsForDisplay(rows)
	if len(or) != 1 {
		t.Fatalf("expected one opening row, got %d", len(or))
	}
	return or[0]
}

// Asli Tally suffix bhi usi convention me likhta hai jisme poora jawab: credit-
// positive book me debtor ka opening "740534.00 Cr" aata hai, aur uska matlab
// debit hota hai. Isliye suffix bhi closing ke saath hi palat ta hai.
func TestOpeningSuffixFollowsTheBookLikeTheClosing(t *testing.T) {
	o := openingRowsFor(t, "740534.00 Cr", true)
	if o.Side != "Dr" {
		t.Fatalf("a debtor's opening in a credit-positive book shows %q", o.Side)
	}
	if o.SideFrom != "tally+book" {
		t.Fatalf("the row does not say the side came from Tally and was corrected with the book: %q", o.SideFrom)
	}
}

func TestOpeningSuffixIsKeptWhenTheBookIsDebitPositive(t *testing.T) {
	o := openingRowsFor(t, "740534.00 Dr", false)
	if o.Side != "Dr" || o.SideFrom != "tally" {
		t.Fatalf("a plain Dr opening came out as %q (%q)", o.Side, o.SideFrom)
	}
}

// Zero ka koi side nahi hota.
func TestZeroOpeningShowsNoSide(t *testing.T) {
	o := openingRowsFor(t, "0.00 Dr", false)
	if o.Side != "" {
		t.Fatalf("a zero opening carries the side %q", o.Side)
	}
}

func TestOpeningSideFromTheSignFollowsTheBook(t *testing.T) {
	// Credit-positive book: Tally's -740534 means a DEBIT balance for a debtor.
	o := openingRowsFor(t, "-740534.00", true)
	if o.Side != "Dr" {
		t.Fatalf("a debtor's opening shows %q in a credit-positive book", o.Side)
	}
	if o.SideFrom != "sign+book" {
		t.Fatalf("the row does not say the side was corrected with the book: %q", o.SideFrom)
	}
	if o.Opening != 740534 {
		t.Fatalf("the figure changed: %v", o.Opening)
	}
}

func TestOpeningSideFromTheSignStaysWhenTheBookIsDebitPositive(t *testing.T) {
	o := openingRowsFor(t, "740534.00", false)
	if o.Side != "Dr" || o.SideFrom != "sign" {
		t.Fatalf("a plain positive opening came out as %q (%q)", o.Side, o.SideFrom)
	}
}
