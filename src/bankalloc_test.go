package main

import "testing"

// 1.417: bank line ki BANKALLOCATIONS se mode aur instrument no. voucher tak.
func TestBankLinesOfReadsTallyMode(t *testing.T) {
	blk := `<VOUCHER><VOUCHERTYPENAME>Receipt</VOUCHERTYPENAME>
<ALLLEDGERENTRIES.LIST><LEDGERNAME>Shree Laxmi Co.</LEDGERNAME><AMOUNT>5000.00</AMOUNT></ALLLEDGERENTRIES.LIST>
<ALLLEDGERENTRIES.LIST><LEDGERNAME>HDFC Bank</LEDGERNAME><ISDEEMEDPOSITIVE>Yes</ISDEEMEDPOSITIVE><AMOUNT>-5000.00</AMOUNT>
<BANKALLOCATIONS.LIST><DATE>20260402</DATE><INSTRUMENTDATE>20260402</INSTRUMENTDATE><TRANSACTIONTYPE>e-Fund Transfer</TRANSACTIONTYPE><TRANSFERMODE>RTGS</TRANSFERMODE><INSTRUMENTNUMBER>UTR123</INSTRUMENTNUMBER><AMOUNT>-5000.00</AMOUNT></BANKALLOCATIONS.LIST>
</ALLLEDGERENTRIES.LIST></VOUCHER>`
	got := bankLinesOf(blk)
	want := "HDFC Bank\te-Fund Transfer\tRTGS\tUTR123\t20260402"
	if got != want {
		t.Fatalf("bankLinesOf = %q, want %q", got, want)
	}
	b := vBankOf(map[string]string{"_bank": got})
	if len(b) != 1 || b[0].Ledger != "HDFC Bank" || b[0].Mode != "RTGS" || b[0].No != "UTR123" {
		t.Fatalf("vBankOf = %+v", b)
	}
}

// Failure path: bina bank allocation ke voucher par kuch nahi banta.
func TestBankLinesOfEmptyWithoutAllocation(t *testing.T) {
	blk := `<VOUCHER><ALLLEDGERENTRIES.LIST><LEDGERNAME>Cash</LEDGERNAME><AMOUNT>-100.00</AMOUNT></ALLLEDGERENTRIES.LIST></VOUCHER>`
	if got := bankLinesOf(blk); got != "" {
		t.Fatalf("want empty, got %q", got)
	}
	if b := vBankOf(map[string]string{"_bank": "bad line"}); len(b) != 0 {
		t.Fatalf("bad line should be skipped, got %+v", b)
	}
}
