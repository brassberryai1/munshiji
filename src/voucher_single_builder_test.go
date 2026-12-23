//go:build write

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// 1.351: jo lifafa preview me dikhta hai wahi Tally ko jaata hai. Pehle do
// builder the - preview ek, import doosra - isliye jo owner ne dekha wo bheja
// nahi jaata tha.
func TestOneBuilderForPreviewAndWrite(t *testing.T) {
	company := "Sample Traders"
	cases := []phoneEntry{
		{ID: "ph-receipt-1", Type: "Receipt", Date: "2026-11-03", Party: "Rupam Provision Stores",
			Amount: 57677, Narration: "UPI", Through: "bank", BankLedger: "Kotak Mahindra Bank",
			Bills: []phoneBill{{Bill: "INV-9", Amount: 57677, Type: "Agst Ref"}}},
		{ID: "ph-payment-1", Type: "Payment", Date: "2026-11-01", Party: "Malabar Spices",
			Amount: 121826, Narration: "UPI", Through: "bank", BankLedger: "Kotak Mahindra Bank",
			From: "scan", Instrument: "UPI", InstrumentRef: "630573686466"},
	}
	for _, e := range cases {
		other := secondLedger(e, pcEnv{CashLedger: "Cash"})
		legs, err := voucherLegs(e.Type, e.Party, other)
		if err != nil {
			t.Fatalf("%s: legs: %v", e.Type, err)
		}
		preview := voucherXMLFor(e.Type, company, e, legs)
		contra, party := legs.Cr, legs.Dr
		if strings.EqualFold(e.Type, "Receipt") {
			contra, party = legs.Dr, legs.Cr
		}
		sent := writeVoucherXML(company, e, e.Type, contra, party)
		if preview != sent {
			t.Fatalf("%s: the envelope shown for approval is not the one that would be sent\npreview: %s\nsent:    %s", e.Type, preview, sent)
		}
		h1 := sha256.Sum256([]byte(preview))
		h2 := sha256.Sum256([]byte(sent))
		if hex.EncodeToString(h1[:]) != hex.EncodeToString(h2[:]) {
			t.Fatalf("%s: hashes differ", e.Type)
		}
		// bill allocation and bank allocation must be inside what he approves
		if strings.Contains(preview, "<BILLALLOCATIONS.LIST>") == false && len(e.Bills) > 0 {
			t.Fatalf("%s: the bill split is missing from the envelope shown for approval", e.Type)
		}
		if e.From == "scan" && !strings.Contains(preview, "<BANKALLOCATIONS.LIST>") {
			t.Fatalf("%s: the bank allocation is missing from the envelope shown for approval", e.Type)
		}
	}
}
