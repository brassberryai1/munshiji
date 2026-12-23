//go:build write

package main

import (
	"strings"
	"testing"
)

// 1.252: import envelope ka shape aur escaping - wahi cheezein jo asli Tally
// "Unknown Request" bol kar chhod deta hai.
func TestImportEnvelopeShapeAndEscaping(t *testing.T) {
	e := phoneEntry{ID: "pe-1", Date: "20261222", Party: "Ramdev & Sons <Spice>", Amount: 1,
		Narration: "sale & return", Through: "cash"}
	body := writeVoucherXML("Spice House (New)", e, "Receipt", "Cash", "Ramdev & Sons <Spice>")
	if strings.Contains(body, "<VERSION>") {
		t.Fatalf("import envelope must not carry VERSION: %s", body)
	}
	if !strings.Contains(body, `TALLYREQUEST>Import Data<`) {
		t.Fatal("missing TALLYREQUEST=Import Data")
	}
	if !strings.Contains(body, `OBJVIEW="Accounting Voucher View"`) {
		t.Fatal("missing OBJVIEW on the voucher")
	}
	if !strings.Contains(body, `REMOTEID="MUNSHIJI-pe-1"`) {
		t.Fatal("missing or wrong REMOTEID")
	}
	if !strings.Contains(body, "<EFFECTIVEDATE>20261222</EFFECTIVEDATE>") {
		t.Fatal("missing EFFECTIVEDATE")
	}
	if n := rawAmpersands(body); n != 0 {
		t.Fatalf("%d raw ampersands left in the request - Tally answers Unknown Request to that", n)
	}
	if !strings.Contains(body, "Ramdev &amp; Sons &lt;Spice&gt;") {
		t.Fatalf("names were not XML-escaped: %s", body)
	}
	if !strings.Contains(body, "<SVCURRENTCOMPANY>Spice House (New)</SVCURRENTCOMPANY>") {
		t.Fatal("company missing from STATICVARIABLES")
	}
}
