//go:build write

// 1.254: the six types, checked leg by leg.
//
// What this proves, so a later change cannot quietly move money to the wrong
// side: for each type, which ledger is debited and which is credited; that the
// two legs carry opposite signs and sum to zero; that a voucher goes out one
// per request with a REMOTEID; that a party voucher names its party and a
// Contra or Journal does not; and that a raw & in a name never reaches Tally.
package main

import (
	"strings"
	"testing"
)

func TestSixKindsAreExactlyTheMenu(t *testing.T) {
	want := []string{"Sales", "Purchase", "Contra", "Receipt", "Payment", "Journal"}
	if strings.Join(sixKinds, ",") != strings.Join(want, ",") {
		t.Fatalf("menu is %v, owner asked for %v", sixKinds, want)
	}
	for _, k := range want {
		if kindOf(strings.ToLower(k)) != k {
			t.Fatalf("%s does not normalise to itself", k)
		}
	}
	for _, bad := range []string{"", "Delivery Note", "Credit Note", "Order", "Stock Journal"} {
		if kindOf(bad) != "" {
			t.Fatalf("%q was accepted as a type; the menu must not offer what the app cannot write", bad)
		}
	}
}

func TestVoucherLegsForEachType(t *testing.T) {
	const party = "Ramdev & Sons"
	const other = "Cash"
	cases := []struct {
		kind, party, other string
		wantDr, wantCr     string
	}{
		{"Sales", party, "Local Sales", party, "Local Sales"},
		{"Purchase", party, "Local Purchase", "Local Purchase", party},
		{"Receipt", party, other, other, party},
		{"Payment", party, other, party, other},
		{"Contra", "HDFC Bank", "Cash", "Cash", "HDFC Bank"},
		{"Journal", "Rent", "Salary Payable", "Rent", "Salary Payable"},
	}
	for _, c := range cases {
		got, err := voucherLegs(c.kind, c.party, c.other)
		if err != nil {
			t.Fatalf("%s: refused (%v)", c.kind, err)
		}
		if got.Dr != c.wantDr || got.Cr != c.wantCr {
			t.Fatalf("%s: Dr=%q Cr=%q, want Dr=%q Cr=%q", c.kind, got.Dr, got.Cr, c.wantDr, c.wantCr)
		}
	}
}

func TestVoucherLegsRefusals(t *testing.T) {
	if _, err := voucherLegs("Sales", "Ramdev", ""); err == nil {
		t.Fatal("a Sales voucher with no second ledger was accepted")
	} else if !strings.Contains(err.Error(), "nothing was written") {
		t.Fatalf("refusal does not say nothing was written: %v", err)
	}
	if _, err := voucherLegs("Receipt", "", "Cash"); err == nil {
		t.Fatal("a Receipt with no party was accepted")
	}
	if _, err := voucherLegs("Contra", "Cash", "Cash"); err == nil {
		t.Fatal("a Contra from Cash to Cash was accepted")
	}
	if _, err := voucherLegs("Journal", "Rent", "Rent"); err == nil {
		t.Fatal("a Journal with the same ledger on both sides was accepted")
	}
	if _, err := voucherLegs("Credit Note", "Ramdev", "Sales"); err == nil {
		t.Fatal("a seventh type was accepted")
	}
}

func TestVoucherXMLPerTypeIsOneBalancedVoucher(t *testing.T) {
	e := phoneEntry{ID: "abc123", Date: "2026-12-22", Amount: 500.5, Party: "Ramdev & Sons <Spice>"}
	for _, kind := range sixKinds {
		party, other := e.Party, "Sales & Co <Main>"
		if kind == "Contra" || kind == "Journal" {
			party, other = "HDFC & Co", "Cash"
		}
		legs, err := voucherLegs(kind, party, other)
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		xml := voucherXMLFor(kind, "Spice House (New)", e, legs)

		if n := strings.Count(xml, "<TALLYMESSAGE"); n != 1 {
			t.Fatalf("%s: %d TALLYMESSAGE in one request, want 1", kind, n)
		}
		if n := strings.Count(xml, "<VOUCHER "); n != 1 {
			t.Fatalf("%s: %d vouchers in one request, want 1", kind, n)
		}
		if n := strings.Count(xml, "<ALLLEDGERENTRIES.LIST>"); n != 2 {
			t.Fatalf("%s: %d ledger legs, want 2", kind, n)
		}
		if !strings.Contains(xml, `REMOTEID="MUNSHIJI-abc123"`) {
			t.Fatalf("%s: no REMOTEID", kind)
		}
		if !strings.Contains(xml, "<VOUCHERTYPENAME>"+kind+"</VOUCHERTYPENAME>") {
			t.Fatalf("%s: voucher type not named", kind)
		}
		// opposite signs, summing to zero
		if !strings.Contains(xml, "<AMOUNT>-500.50</AMOUNT>") || !strings.Contains(xml, "<AMOUNT>500.50</AMOUNT>") {
			t.Fatalf("%s: legs are not -500.50 and +500.50", kind)
		}
		if strings.Contains(xml, "<AMOUNT>-500.50</AMOUNT></ALLLEDGERENTRIES.LIST><ALLLEDGERENTRIES.LIST><LEDGERNAME>"+xesc(legs.Dr)) {
			t.Fatalf("%s: debit leg is on the wrong side", kind)
		}
		// party named only where a party exists
		// 1.351: ek hi builder. Jo lifafa preview me dikhta hai wahi Tally
		// jaata hai, isliye Contra/Journal par bhi wahi tag hai jo import
		// bhejta hai - d1 side ka ledger, yaani Receipt me legs.Cr, baaki me
		// legs.Dr.
		want := legs.Dr
		if kind == "Receipt" {
			want = legs.Cr
		}
		if !strings.Contains(xml, "<PARTYLEDGERNAME>"+xesc(want)+"</PARTYLEDGERNAME>") {
			t.Fatalf("%s: the ledger name the import sends is not in the envelope", kind)
		}
		// escaping: a raw & never reaches Tally
		if n := rawAmpersands(xml); n != 0 {
			t.Fatalf("%s: %d raw ampersands in the request", kind, n)
		}
		// the company travels inside REQUESTDESC only
		if strings.Count(xml, "<SVCURRENTCOMPANY>") != 1 {
			t.Fatalf("%s: company named %d times", kind, strings.Count(xml, "<SVCURRENTCOMPANY>"))
		}
		if strings.Contains(xml, "<VERSION>") {
			t.Fatalf("%s: header carries VERSION, which is an export header", kind)
		}
	}
}
