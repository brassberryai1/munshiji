package main

// 1.145: Tally UDF ke naam ke saath suffix jod deta hai. Rajiv ke vouchers par
// VCHSALESMANNAME aa raha tha par naam "VCHSALESMANNAME.DESC" bankar, isliye
// screen "no broker" dikhati thi. Fixture: wahi shakal.

import "testing"

func TestUDFNameStripsTallySuffixes(t *testing.T) {
	cases := map[string]string{
		"VCHSALESMANNAME.DESC":     "VCHSALESMANNAME",
		"VMETER.LIST":              "VMETER",
		"VCHSALESMANNAME DESC":     "VCHSALESMANNAME",
		"TDLFREIGHT.DESC":          "TDLFREIGHT",
		"SHGRANDTOTAL":             "SHGRANDTOTAL",
		"UDF:VCHSALESMANNAME.DESC": "UDF:VCHSALESMANNAME",
	}
	for in, want := range cases {
		if got := udfName(in); got != want {
			t.Errorf("udfName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBrokerIsReadFromADescElement(t *testing.T) {
	// Yahi shakal uske reply me thi: value maujood, naam ke aage .DESC.
	block := `<VOUCHER>` +
		`<UDF:VCHSALESMANNAME.DESC>Ramesh Dalal</UDF:VCHSALESMANNAME.DESC>` +
		`<UDF:TDLFREIGHT.DESC>740.00</UDF:TDLFREIGHT.DESC>` +
		`</VOUCHER>`
	m := udfMap(udfLinesOf(block))
	if m["SALESMANNAME"] != "Ramesh Dalal" {
		t.Fatalf("the broker must be read from the .DESC element, got %v", m)
	}
	if m["DLFREIGHT"] != "740.00" {
		t.Fatalf("freight must be read from the .DESC element, got %v", m)
	}
	if _, bad := m["VCHSALESMANNAME.DESC"]; bad {
		t.Error("the raw suffixed name must not be the key any more")
	}
}

func TestNestedListStillGivesTheValue(t *testing.T) {
	block := `<VOUCHER><UDF:VMETER.LIST DESC="` + "`Vmeter`" + `">` +
		`<UDF:VMETER>50.00</UDF:VMETER></UDF:VMETER.LIST></VOUCHER>`
	if m := udfMap(udfLinesOf(block)); m["VMETER"] != "50.00" {
		t.Fatalf("the value inside a UDF list must be read, got %v", m)
	}
}
