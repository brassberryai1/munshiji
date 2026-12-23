//go:build write

package main

import (
	"strings"
	"testing"
)

// 1.303: the bill-wise split the owner chose on the phone now goes to Tally.
// These tests pin the four things that can go wrong: more allocated than the
// voucher, a remainder that should become On Account, no bills at all, and the
// sign of a Receipt against the sign of a payment.

func TestBillAllocNoBillsSendsNothing(t *testing.T) {
	if got := billAllocXML(nil, 1000, 1); got != "" {
		t.Fatalf("no bills must send no block, got %q", got)
	}
	if got := billAllocXML([]phoneBill{}, 1000, -1); got != "" {
		t.Fatalf("empty bills must send no block, got %q", got)
	}
}

func TestBillAllocSplitAcrossTwoBills(t *testing.T) {
	got := billAllocXML([]phoneBill{
		{Bill: "INV-11", Amount: 400, Type: "Agst Ref"},
		{Bill: "INV-12", Amount: 600, Type: "Agst Ref"},
	}, 1000, 1)
	if strings.Count(got, "<BILLALLOCATIONS.LIST>") != 2 {
		t.Fatalf("want two bill lines, got %q", got)
	}
	for _, want := range []string{
		"<NAME>INV-11</NAME><BILLTYPE>Agst Ref</BILLTYPE><AMOUNT>400.00</AMOUNT>",
		"<NAME>INV-12</NAME><BILLTYPE>Agst Ref</BILLTYPE><AMOUNT>600.00</AMOUNT>",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %s in %q", want, got)
		}
	}
	if strings.Contains(got, "On Account") {
		t.Fatalf("nothing is left over, so there must be no On Account line: %q", got)
	}
}

// A split bigger than the voucher is capped at the voucher, never over it.
func TestBillAllocCannotExceedTheVoucher(t *testing.T) {
	got := billAllocXML([]phoneBill{
		{Bill: "INV-11", Amount: 5000, Type: "Agst Ref"},
		{Bill: "INV-12", Amount: 5000, Type: "Agst Ref"},
	}, 3000, -1)
	if strings.Contains(got, "INV-12") {
		t.Fatalf("the second bill must get nothing once the voucher is used up: %q", got)
	}
	if !strings.Contains(got, "<NAME>INV-11</NAME><BILLTYPE>Agst Ref</BILLTYPE><AMOUNT>-3000.00</AMOUNT>") {
		t.Fatalf("the first bill must take exactly the voucher, with the payment's minus sign: %q", got)
	}
	if strings.Contains(got, "On Account") {
		t.Fatalf("nothing is left over: %q", got)
	}
}

// What is left after the bills becomes On Account, so the party line still adds
// up to the voucher.
func TestBillAllocRemainderGoesOnAccount(t *testing.T) {
	got := billAllocXML([]phoneBill{{Bill: "INV-11", Amount: 400, Type: "Agst Ref"}}, 1000, 1)
	if !strings.Contains(got, "<BILLTYPE>On Account</BILLTYPE><AMOUNT>600.00</AMOUNT>") {
		t.Fatalf("remainder must be On Account for 600: %q", got)
	}
	if strings.Contains(got, "<NAME></NAME>") {
		t.Fatalf("On Account carries no bill name: %q", got)
	}
}

// Receipt is plus, payment is minus - the two signs Tally expects on the party
// line, tested on their own.
func TestBillAllocSigns(t *testing.T) {
	rec := billAllocXML([]phoneBill{{Bill: "INV-11", Amount: 250, Type: "Agst Ref"}}, 250, 1)
	if !strings.Contains(rec, "<AMOUNT>250.00</AMOUNT>") {
		t.Fatalf("receipt must be positive: %q", rec)
	}
	pay := billAllocXML([]phoneBill{{Bill: "INV-11", Amount: 250, Type: "Agst Ref"}}, 250, -1)
	if !strings.Contains(pay, "<AMOUNT>-250.00</AMOUNT>") {
		t.Fatalf("payment must be negative: %q", pay)
	}
}

// A bill with no type is sent as Agst Ref, the kind Tally has always used.
func TestBillAllocDefaultsToAgstRef(t *testing.T) {
	got := billAllocXML([]phoneBill{{Bill: "INV-11", Amount: 100}}, 100, 1)
	if !strings.Contains(got, "<BILLTYPE>Agst Ref</BILLTYPE>") {
		t.Fatalf("an untyped bill must default to Agst Ref: %q", got)
	}
}

// The whole voucher: a Receipt envelope must carry the split inside the party's
// own ledger entry, and the amounts must never add up to more than the voucher.
func TestEnvelopeCarriesAllocationOnThePartyLine(t *testing.T) {
	e := phoneEntry{ID: "abc123", Date: "28-Nov-2026", Amount: 1000, Narration: "NEFT",
		Party: "Agarwal & Sons",
		Bills: []phoneBill{{Bill: "INV-11", Amount: 400, Type: "Agst Ref"},
			{Bill: "INV-12", Amount: 900, Type: "Agst Ref"}}}
	xml := writeVoucherXML("Test Co", e, "Receipt", "HDFC Bank", "Agarwal & Sons")
	at := strings.Index(xml, "<LEDGERNAME>Agarwal &amp; Sons</LEDGERNAME>")
	if at < 0 {
		t.Fatalf("party line not found in %s", xml)
	}
	end := strings.Index(xml[at:], "</ALLLEDGERENTRIES.LIST>")
	if end < 0 {
		t.Fatalf("party entry not closed in %s", xml)
	}
	partyEntry := xml[at : at+end]
	if !strings.Contains(partyEntry, "BILLALLOCATIONS.LIST") {
		t.Fatalf("the party line carries no allocation: %s", partyEntry)
	}
	// 400 to INV-11, then INV-12 takes what is left, 600, so the split adds up
	// to the voucher exactly and nothing goes to On Account.
	if !strings.Contains(partyEntry, "<NAME>INV-11</NAME><BILLTYPE>Agst Ref</BILLTYPE><AMOUNT>400.00</AMOUNT>") {
		t.Fatalf("first bill wrong: %s", partyEntry)
	}
	if !strings.Contains(partyEntry, "<NAME>INV-12</NAME><BILLTYPE>Agst Ref</BILLTYPE><AMOUNT>600.00</AMOUNT>") {
		t.Fatalf("the second bill must be capped at what is left, 600: %s", partyEntry)
	}
	if strings.Contains(partyEntry, "On Account") {
		t.Fatalf("the split adds up to the voucher, so nothing is On Account: %s", partyEntry)
	}
	if strings.Contains(partyEntry, ">900.00<") {
		t.Fatalf("nothing may be allocated above the voucher: %s", partyEntry)
	}
	// And a voucher with no bills posts exactly as before.
	plain := writeVoucherXML("Test Co", phoneEntry{ID: "abc124", Date: "28-Nov-2026", Amount: 1000, Party: "Agarwal & Sons"}, "Receipt", "HDFC Bank", "Agarwal & Sons")
	if strings.Contains(plain, "BILLALLOCATIONS.LIST") {
		t.Fatalf("no bills must mean no allocation block: %s", plain)
	}
}
