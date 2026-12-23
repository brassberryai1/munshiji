package main

// 1.228: strict (XML) raasta bhi wahi voucher deta hai jo dheela reader deta
// hai - apni ledger lines aur apna asli amount. Pehle is raaste se aaya har
// voucher bina lines ke aage jaata tha (Bank book khaali, running balance
// gayab), aur amount block ka aakhri <AMOUNT> leaf ban jaata tha.

import "testing"

func strictRowsForTest(xml string) []map[string]string {
	c2, _ := sanitizeXML(xml)
	root, perr := parseXML([]byte(c2))
	if perr != nil {
		return nil
	}
	vrows := extractTaggedRows(root, "VOUCHER")
	attachEntryLines(vrows, c2)
	return vrows
}

func TestStrictPathKeepsLinesAndRealAmount(t *testing.T) {
	rows := strictRowsForTest(realVoucherXML)
	if len(rows) != 1 {
		t.Fatalf("strict reader gave %d voucher rows", len(rows))
	}
	r := rows[0]
	if r["_ledgers"] == "" {
		t.Fatal("strict path still loses the voucher's ledger lines")
	}
	if n := len(splitLines(r["_ledgers"])); n != 6 {
		t.Fatalf("expected 6 ledger lines, got %d", n)
	}
	if r["_items"] == "" {
		t.Fatal("strict path loses the inventory lines")
	}
	// Round Off ka 0.02 voucher ka amount nahi hai.
	if got := num(r["amount"]); got < 308709.99 || got > 308710.01 {
		t.Fatalf("voucher amount is not the voucher's own: %v (src %q)", got, r["_amount_src"])
	}
	vs, withLines, _ := buildVouchers(rows)
	if len(vs) != 1 || withLines != 1 {
		t.Fatalf("built %d vouchers, %d with lines", len(vs), withLines)
	}
	if len(vs[0].Ledgers) != 6 {
		t.Fatalf("voucher reached the screens with %d ledger lines", len(vs[0].Ledgers))
	}
}

func TestStrictPathAttachesLinesToTheRightVoucher(t *testing.T) {
	// Do voucher, ek hi number - lines apne-apne voucher par jani chahiye.
	xml := `<ENVELOPE><BODY><DATA><TALLYMESSAGE>
<VOUCHER><DATE>20260401</DATE><VOUCHERTYPENAME>Receipt</VOUCHERTYPENAME><VOUCHERNUMBER>1</VOUCHERNUMBER>
<LEDGERENTRIES.LIST><LEDGERNAME>Kotak Mahindra Bank</LEDGERNAME><ISDEEMEDPOSITIVE>Yes</ISDEEMEDPOSITIVE><AMOUNT>-1000.00</AMOUNT></LEDGERENTRIES.LIST>
<LEDGERENTRIES.LIST><LEDGERNAME>Ramdev Trading Co.</LEDGERNAME><AMOUNT>1000.00</AMOUNT></LEDGERENTRIES.LIST>
</VOUCHER>
<VOUCHER><DATE>20260402</DATE><VOUCHERTYPENAME>Receipt</VOUCHERTYPENAME><VOUCHERNUMBER>1</VOUCHERNUMBER>
<LEDGERENTRIES.LIST><LEDGERNAME>Kotak Mahindra Bank</LEDGERNAME><ISDEEMEDPOSITIVE>Yes</ISDEEMEDPOSITIVE><AMOUNT>-2000.00</AMOUNT></LEDGERENTRIES.LIST>
<LEDGERENTRIES.LIST><LEDGERNAME>Shree Laxmi Cardmom Co.</LEDGERNAME><AMOUNT>2000.00</AMOUNT></LEDGERENTRIES.LIST>
</VOUCHER>
</TALLYMESSAGE></DATA></BODY></ENVELOPE>`
	rows := strictRowsForTest(xml)
	if len(rows) != 2 {
		t.Fatalf("strict reader gave %d rows", len(rows))
	}
	if rows[0]["_ledgers"] == "" || rows[1]["_ledgers"] == "" {
		t.Fatal("a voucher with a repeated number lost its lines")
	}
	if got := num(rows[0]["amount"]); got != 1000 {
		t.Fatalf("first voucher got amount %v", got)
	}
	if got := num(rows[1]["amount"]); got != 2000 {
		t.Fatalf("second voucher got amount %v", got)
	}
}
