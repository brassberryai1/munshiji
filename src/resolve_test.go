//go:build write

package main

// resolve_test.go - ledger ka naam Tally me bilkul wahi hona chahiye.
//
// Guide ka "golden rule of masters": Tally naam se milata hai - spacing, case
// aur punctuation samet. Isliye:
//   - exact (case chhod kar)      -> chalta hai
//   - spacing/& ka farq           -> Tally ka apna naam use hota hai (chalta hai)
//   - sirf shuruaat milti hai     -> nahi chalta, poochha jaata hai
//   - do naam milte hain          -> kuch nahi chunte

import "testing"

func TestResolveLedgerKinds(t *testing.T) {
	names := map[string]string{
		"agarwal & sons": "Agarwal & Sons",
		"cash":           "Cash",
		"sharma traders": "Sharma Traders",
	}
	if real, _, kind := resolveLedgerKind(names, "Agarwal & Sons"); real != "Agarwal & Sons" || kind != "exact" {
		t.Fatalf("exact: got %q %q", real, kind)
	}
	if real, _, kind := resolveLedgerKind(names, "agarwal&sons"); real != "Agarwal & Sons" || kind != "norm" {
		t.Fatalf("spacing: got %q %q", real, kind)
	}
	// ek hi shuruaat-se-milta naam: ab chupchaap sweekar nahi
	real, near, kind := resolveLedgerKind(names, "Sharma")
	if kind != "prefix" || real != "Sharma Traders" || len(near) == 0 {
		t.Fatalf("prefix: got %q %v %q", real, near, kind)
	}
	if real, _, kind := resolveLedgerKind(names, "Nobody"); real != "" || kind != "" {
		t.Fatalf("missing: got %q %q", real, kind)
	}
	// do naam ek hi shuruaat se: koi nahi chuna jaata
	two := map[string]string{"ram stores": "Ram Stores", "ram traders": "Ram Traders"}
	if real, near, kind := resolveLedgerKind(two, "Ram"); real != "" || kind != "" || len(near) != 2 {
		t.Fatalf("ambiguous: got %q %v %q", real, near, kind)
	}
}

// Jahan Tally ka naam alag hai, wahan Tally ka hi naam likha jaata hai - apna nahi.
func TestResolveLedgerUsesTallySpelling(t *testing.T) {
	names := map[string]string{"agarwal & sons": "Agarwal & Sons"}
	// "and" ko "&" nahi maana jaata (wo anumaan hoga, normalise nahi) - par
	// spacing ka farq Tally ke apne naam par le aata hai.
	real, _, _ := resolveLedgerKind(names, " AGARWAL&Sons ")
	if real != "Agarwal & Sons" {
		t.Fatalf("the voucher would carry a name Tally does not have: %q", real)
	}
}
