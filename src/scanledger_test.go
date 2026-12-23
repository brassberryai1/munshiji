//go:build write

package main

import (
	"strings"
	"testing"
)

func TestScanLedgerSideAndXML(t *testing.T) {
	g := map[string]string{"Sundry Debtors": "Current Assets", "Local Debtors": "Sundry Debtors"}
	if scanSideOf("Local Debtors", g) != "debtor" || scanSideOf("Indirect Expenses", g) != "" {
		t.Fatal("side")
	}
	x := ledgerMasterXML("A & B", "M/s <X> & Co", "Sundry Creditors", true)
	if _, err := parseXML([]byte(x)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(x, "<ISBILLWISEON>Yes") || rawAmpersands(x) != 0 {
		t.Fatal(x)
	}
	b := billAllocXML([]phoneBill{{Bill: "R1", Amount: 500, Type: "New Ref"}}, 500, 1)
	if !strings.Contains(b, "<NAME>R1</NAME><BILLTYPE>New Ref") || strings.Contains(b, "On Account") {
		t.Fatal(b)
	}
}

func TestScanBankAllocInVoucher(t *testing.T) {
	e := phoneEntry{ID: "scan-1", From: "scan", Date: "2026-11-01", Amount: 100, Instrument: "NEFT", InstrumentRef: "0005"}
	x := writeVoucherXML("Co", e, "Payment", "Kotak", "Malabar")
	if _, err := parseXML([]byte(x)); err != nil {
		t.Fatal(err)
	}
	i := strings.Index(x, "<LEDGERNAME>Kotak</LEDGERNAME>")
	if strings.Index(x, "<BANKALLOCATIONS.LIST>") < i || !strings.Contains(x, "<INSTRUMENTNUMBER>0005") || !strings.Contains(x, "<AMOUNT>100.00</AMOUNT></BANKALLOCATIONS.LIST>") {
		t.Fatal(x)
	}
}
