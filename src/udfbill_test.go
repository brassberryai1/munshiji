package main

// 1.141: jo field hum naye padh rahe hain, wo bill tak pahunchte hain ya
// nahi - yahi asli sawaal hai. Fixture: wahi jawab jo Tally bhejta hai.

import (
	"strings"
	"testing"
)

func TestInvoiceCarriesBrokerAndTransportFromTheVoucherFields(t *testing.T) {
	udf := udfLinesOf(`<VOUCHER><UDF:VCHSalesmanName>Ramesh Dalal</UDF:VCHSalesmanName>` +
		`<UDF:TDLFREIGHT>740.00</UDF:TDLFREIGHT></VOUCHER>`)
	fields := voucherFieldsOf(`<VOUCHER><BASICSHIPPEDBY>Bombay Transport</BASICSHIPPEDBY>` +
		`<BASICFINALDESTINATION>Surat</BASICFINALDESTINATION></VOUCHER>`)
	um, fm := map[string]interface{}{}, map[string]interface{}{}
	for _, ln := range strings.Split(udf, "\n") {
		if p := strings.SplitN(ln, "\t", 2); len(p) == 2 {
			um[p[0]] = p[1]
		}
	}
	for _, ln := range strings.Split(fields, "\n") {
		if p := strings.SplitN(ln, "\t", 2); len(p) == 2 {
			fm[p[0]] = p[1]
		}
	}
	v := spiceVoucherFrom(map[string]interface{}{
		"no": "INV/001", "date": "20-Apr-2026", "type": "GST INVOICE",
		"party": "Debtor One", "udf": um, "fields": fm,
	})
	if v.Broker != "Ramesh Dalal" {
		t.Fatalf("the broker must reach the invoice from VCHSalesmanName, got %q", v.Broker)
	}
	if v.Transport != "Bombay Transport" {
		t.Fatalf("transport must come from BasicShippedBy, got %q", v.Transport)
	}
	if v.Dest != "Surat" {
		t.Fatalf("destination must come from BasicFinalDestination, got %q", v.Dest)
	}
	// Aur jo bill chhapta hai usme wahi dikhna chahiye.
	h := spiceInvoiceHTML(v)
	for _, want := range []string{"Ramesh Dalal", "Bombay Transport", "Surat"} {
		if !strings.Contains(h, want) {
			t.Errorf("the printed invoice does not carry %q", want)
		}
	}
}
