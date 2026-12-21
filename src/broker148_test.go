package main

import "testing"

// Tally jab TDL load ho: .LIST wrapper ke andar naam ke saath.
func TestBrokerLoadedTDLShape(t *testing.T) {
	blk := `<VOUCHER><DATE>20240510</DATE>` +
		"<UDF:VCHSALESMANNAME.LIST DESC=\"`VCHSalesmanName`\" ISLIST=\"YES\" TYPE=\"String\" INDEX=\"375\">" +
		"<UDF:VCHSALESMANNAME DESC=\"`VCHSalesmanName`\">Ramdev Dalal</UDF:VCHSALESMANNAME></UDF:VCHSALESMANNAME.LIST></VOUCHER>"
	if m := udfLineMap(udfLinesOf(blk)); m["SALESMANNAME"] != "Ramdev Dalal" {
		t.Fatalf("loaded TDL: %v", m)
	}
}

// TDL load na ho: naam sirf _UDF_<n>, INDEX se pehchaan.
func TestBrokerUnloadedTDLShape(t *testing.T) {
	blk := `<VOUCHER><DATE>20240510</DATE>` +
		`<UDF:_UDF_536871287.LIST DESC="" ISLIST="YES" TYPE="String" INDEX="375">` +
		`<UDF:_UDF_536871287 DESC="">Ramdev Dalal</UDF:_UDF_536871287></UDF:_UDF_536871287.LIST>` +
		`<UDF:_UDF_536871278.LIST DESC="" ISLIST="YES" TYPE="Amount" INDEX="366">` +
		`<UDF:_UDF_536871278 DESC="">740.00</UDF:_UDF_536871278></UDF:_UDF_536871278.LIST></VOUCHER>`
	m := udfLineMap(udfLinesOf(blk))
	if m["SALESMANNAME"] != "Ramdev Dalal" || m["DLFREIGHT"] != "740.00" {
		t.Fatalf("unloaded TDL: %v", m)
	}
	// wrapper ke bina bhi
	blk2 := `<VOUCHER><UDF:_UDF_536871287>Shyam</UDF:_UDF_536871287></VOUCHER>`
	if m := udfLineMap(udfLinesOf(blk2)); m["SALESMANNAME"] != "Shyam" {
		t.Fatalf("bare unloaded: %v", m)
	}
}

func TestBrokerMergeIntoDayBook(t *testing.T) {
	resp := `<ENVELOPE><BODY><DATA><COLLECTION>` +
		`<VOUCHER VCHTYPE="GST INVOICE"><DATE>20240510</DATE><VOUCHERNUMBER>12</VOUCHERNUMBER><VOUCHERTYPENAME>GST INVOICE</VOUCHERTYPENAME>` +
		"<UDF:VCHSALESMANNAME.LIST DESC=\"`VCHSalesmanName`\" ISLIST=\"YES\" TYPE=\"String\" INDEX=\"375\"><UDF:VCHSALESMANNAME DESC=\"`VCHSalesmanName`\">Ramdev</UDF:VCHSALESMANNAME></UDF:VCHSALESMANNAME.LIST>" +
		`</VOUCHER></COLLECTION></DATA></BODY></ENVELOPE>`
	names := parseBrokerVouchers(resp)
	rows := []map[string]string{
		{"date": "20240510", "vouchernumber": "12", "vouchertypename": "GST INVOICE", "_udf": "DLFREIGHT\t500"},
		{"date": "20240511", "vouchernumber": "13", "vouchertypename": "GST INVOICE"},
	}
	if n := mergeBrokers(rows, names); n != 1 {
		t.Fatalf("merged %d", n)
	}
	if udfLineMap(rows[0]["_udf"])["SALESMANNAME"] != "Ramdev" || udfLineMap(rows[0]["_udf"])["DLFREIGHT"] != "500" {
		t.Fatalf("row: %q", rows[0]["_udf"])
	}
	if err := validateTallyRequest(brokerFetchRequest()); err != nil {
		t.Fatalf("request must pass the pre-send check: %v", err)
	}
}
