package main

import (
	"strings"
	"testing"
)

// 1.198: list aur detail ek hi read se, aur sign wahi jo poore book par laga.
func TestBankOneReadAndSign(t *testing.T) {
	CASHBANK_OC = map[string][2]float64{"Kotak Mahindra Bank": {2869160, 1734606}}
	// 1.228: opening tab hi dikhta hai jab Tally ne bheja ho.
	CASHBANK_HAS_OP = map[string]bool{"Kotak Mahindra Bank": true}
	// 7:37pm: sync ki read sirf usi range par lagti hai jo sync ne padhi thi.
	// Test usi range par chalta hai.
	oldF, oldT := FROM_DATE, TO_DATE
	FROM_DATE, TO_DATE = "20260401", "20261212"
	defer func() { FROM_DATE, TO_DATE = oldF, oldT }()
	BALANCE_SIGN_FIXED = false
	b := ledgerRangeLookup("Kotak Mahindra Bank", "20260401", "20261212")
	if !b.OK || b.Opening == nil || b.Closing == nil {
		t.Fatalf("one-read did not return both figures: %+v", b)
	}
	if *b.Opening != 2869160 || *b.Closing != 1734606 {
		t.Fatalf("figures changed: %v %v", *b.Opening, *b.Closing)
	}
	// Wahi book, sign ulta aaya tha: dono figure ek saath palte, warna ek hi
	// screen baaki app se ulti taraf baith jati hai.
	BALANCE_SIGN_FIXED = true
	b2 := ledgerRangeLookup("Kotak Mahindra Bank", "20260401", "20261212")
	if *b2.Opening != -2869160 || *b2.Closing != -1734606 {
		t.Fatalf("sign not applied to both: %v %v", *b2.Opening, *b2.Closing)
	}
	BALANCE_SIGN_FIXED = false
	CASHBANK_OC = map[string][2]float64{}
	CASHBANK_HAS_OP = map[string]bool{}
}

// 1.228: jis ledger ka opening Tally ne bheja hi nahi, uske liye opening khaali
// rehta hai - 0 nahi. Closing to bheja tha, wo rehta hai.
func TestBankOpeningNotSentIsNotZero(t *testing.T) {
	CASHBANK_OC = map[string][2]float64{"HDFC Bank": {0, 250000}}
	CASHBANK_HAS_OP = map[string]bool{}
	defer func() {
		CASHBANK_OC = map[string][2]float64{}
		CASHBANK_HAS_OP = map[string]bool{}
	}()
	oldF, oldT := FROM_DATE, TO_DATE
	FROM_DATE, TO_DATE = "20260401", "20261212"
	defer func() { FROM_DATE, TO_DATE = oldF, oldT }()
	BALANCE_SIGN_FIXED = false
	b := ledgerRangeLookup("HDFC Bank", "20260401", "20261212")
	if !b.OK {
		t.Fatalf("no answer at all: %+v", b)
	}
	if b.Opening != nil {
		t.Fatalf("an opening that Tally never sent came back as a figure: %v", *b.Opening)
	}
	if b.Closing == nil || *b.Closing != 250000 {
		t.Fatalf("the closing Tally did send was lost: %+v", b.Closing)
	}
	if !strings.Contains(b.Note, "sent no opening") {
		t.Fatalf("the screen is not told why the opening is blank: %q", b.Note)
	}
}
