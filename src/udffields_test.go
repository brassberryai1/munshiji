package main

// 1.141: Rajiv ke apne TDL ke field naam. Har naam Salesman1.txt,
// spicehouse.txt aur "for Dalali.txt" ke [System: UDF] se, andaza nahi.

import (
	"strings"
	"testing"
)

func udfMap(lines string) map[string]string {
	out := map[string]string{}
	for _, ln := range strings.Split(lines, "\n") {
		p := strings.SplitN(ln, "\t", 2)
		if len(p) == 2 {
			out[p[0]] = p[1]
		}
	}
	return out
}

func TestBrokerComesFromTheVoucherField(t *testing.T) {
	// VCHSalesmanName voucher par type kiya hua broker hai.
	block := `<VOUCHER><UDF:VCHSalesmanName>Ramesh Dalal</UDF:VCHSalesmanName></VOUCHER>`
	m := udfMap(udfLinesOf(block))
	if m["SALESMANNAME"] != "Ramesh Dalal" {
		t.Fatalf("the broker must come from VCHSalesmanName, got %v", m)
	}
}

func TestBrokerFallsBackToTheRegisterCopy(t *testing.T) {
	block := `<VOUCHER><UDF:MSVCHSalesman>Suresh</UDF:MSVCHSalesman></VOUCHER>`
	if m := udfMap(udfLinesOf(block)); m["SALESMANNAME"] != "Suresh" {
		t.Fatalf("MSVCHSalesman is the second source, got %v", m)
	}
}

func TestSysNameIsNotABrokerName(t *testing.T) {
	// UDF set na ho to Tally field ka apna system naam bhej deta hai.
	block := `<VOUCHER><UDF:VCHSalesmanName>VCHSalesmanName</UDF:VCHSalesmanName></VOUCHER>`
	if m := udfMap(udfLinesOf(block)); m["SALESMANNAME"] != "" {
		t.Fatalf("a field's own system name is not a value, got %v", m)
	}
	block2 := `<VOUCHER><VCHSALESMANNAME>VCHSALESMANNAME</VCHSALESMANNAME></VOUCHER>`
	if m := udfMap(udfLinesOf(block2)); m["SALESMANNAME"] != "" {
		t.Fatalf("the sysname must be refused in the plain-tag form too, got %v", m)
	}
}

func TestFreightUsesTheNameInHisTDL(t *testing.T) {
	block := `<VOUCHER><TDLFREIGHT>740.00</TDLFREIGHT></VOUCHER>`
	if m := udfMap(udfLinesOf(block)); m["DLFREIGHT"] != "740.00" {
		t.Fatalf("the field in his TDL is TDLFREIGHT, got %v", m)
	}
}

func TestTransportAndDestinationFromTheVoucherFields(t *testing.T) {
	block := `<VOUCHER><BASICSHIPPEDBY>Bombay Transport</BASICSHIPPEDBY>` +
		`<BASICFINALDESTINATION>Surat</BASICFINALDESTINATION></VOUCHER>`
	m := udfMap(voucherFieldsOf(block))
	if m["Transport"] != "Bombay Transport" {
		t.Fatalf("transport must come from BasicShippedBy, got %v", m)
	}
	if m["Destination"] != "Surat" {
		t.Fatalf("destination must come from BasicFinalDestination, got %v", m)
	}
}
