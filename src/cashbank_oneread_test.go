package main

import "testing"

// 1.198: list aur detail ek hi read se, aur sign wahi jo poore book par laga.
func TestBankOneReadAndSign(t *testing.T) {
	CASHBANK_OC = map[string][2]float64{"Kotak Mahindra Bank": {2869160, 1734606}}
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
}
