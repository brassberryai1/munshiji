package main

import "testing"

// 1.198: ek hi amount reader - Tally ka apna AMOUNT, warna party line, warna
// dono taraf ka bada jod. Har jawab ke saath ki figure kahan se aaya.
func TestVoucherAmountReader(t *testing.T) {
	// Tally ke apne Sample XML wali shakal: VOUCHER ke neeche AMOUNT nahi,
	// sirf ledger lines - aur debit line ka amount negative.
	doc := `<VOUCHER><DATE>20160401</DATE><VOUCHERTYPENAME>Sales</VOUCHERTYPENAME>
<VOUCHERNUMBER>1</VOUCHERNUMBER>
<LEDGERENTRIES.LIST><LEDGERNAME>ABC Company Limited</LEDGERNAME><ISDEEMEDPOSITIVE>Yes</ISDEEMEDPOSITIVE><ISPARTYLEDGER>Yes</ISPARTYLEDGER><AMOUNT>-215476.00</AMOUNT></LEDGERENTRIES.LIST>
<LEDGERENTRIES.LIST><LEDGERNAME>Sales</LEDGERNAME><ISDEEMEDPOSITIVE>No</ISDEEMEDPOSITIVE><AMOUNT>21546.00</AMOUNT></LEDGERENTRIES.LIST>
</VOUCHER>`
	amt, src := voucherAmountOf(doc)
	if src != "party" || amt != 215476 {
		t.Fatalf("documented shape: got %.2f from %s, want 215476.00 from the party line", amt, src)
	}
	// Party line na ho: dono taraf ka bada jod.
	noParty := `<VOUCHER><LEDGERENTRIES.LIST><LEDGERNAME>Sales</LEDGERNAME><ISDEEMEDPOSITIVE>No</ISDEEMEDPOSITIVE><AMOUNT>5000.00</AMOUNT></LEDGERENTRIES.LIST>
<LEDGERENTRIES.LIST><LEDGERNAME>GST</LEDGERNAME><ISDEEMEDPOSITIVE>No</ISDEEMEDPOSITIVE><AMOUNT>900.00</AMOUNT></LEDGERENTRIES.LIST>
<LEDGERENTRIES.LIST><LEDGERNAME>Bank</LEDGERNAME><ISDEEMEDPOSITIVE>Yes</ISDEEMEDPOSITIVE><AMOUNT>-5900.00</AMOUNT></LEDGERENTRIES.LIST></VOUCHER>`
	if amt, src = voucherAmountOf(noParty); src != "sides" || amt != 5900 {
		t.Fatalf("no party line: got %.2f from %s, want 5900.00 from the sides", amt, src)
	}
	// Tally ka apna AMOUNT ho to wahi jeetta hai.
	own := `<VOUCHER><AMOUNT>120729.00</AMOUNT>
<LEDGERENTRIES.LIST><LEDGERNAME>Party</LEDGERNAME><ISDEEMEDPOSITIVE>Yes</ISDEEMEDPOSITIVE><ISPARTYLEDGER>Yes</ISPARTYLEDGER><AMOUNT>-120729.00</AMOUNT></LEDGERENTRIES.LIST></VOUCHER>`
	if amt, src = voucherAmountOf(own); src != "tally" || amt != 120729 {
		t.Fatalf("own amount: got %.2f from %s, want 120729.00 from tally", amt, src)
	}
	// Kuch bhi nahi: amount khaali, andaza nahi.
	if amt, src = voucherAmountOf(`<VOUCHER><DATE>20260401</DATE></VOUCHER>`); src != "none" || amt != 0 {
		t.Fatalf("empty voucher: got %.2f from %s, want none", amt, src)
	}
}

// 1.199 ka guard: register row me party ka chalta balance ho (har voucher par
// wahi figure), to wo voucher ka amount nahi - party line se liya jaye.
func TestVoucherAmountRejectsRunningBalance(t *testing.T) {
	AMT_SEEN = map[string]int{}
	block := func(party float64) string {
		return `<VOUCHER><AMOUNT>4148525.36</AMOUNT>
<LEDGERENTRIES.LIST><LEDGERNAME>NISARG</LEDGERNAME><ISDEEMEDPOSITIVE>Yes</ISDEEMEDPOSITIVE><ISPARTYLEDGER>Yes</ISPARTYLEDGER><AMOUNT>-308710.00</AMOUNT></LEDGERENTRIES.LIST>
<LEDGERENTRIES.LIST><LEDGERNAME>Sales</LEDGERNAME><ISDEEMEDPOSITIVE>No</ISDEEMEDPOSITIVE><AMOUNT>293260.00</AMOUNT></LEDGERENTRIES.LIST>
</VOUCHER>`
	}
	// Ek hi block: ginti 1 hai, guard 2 lagta hai (line se mel nahi) - party line.
	if amt, src := voucherAmountOf(block(308710)); src != "party" || amt != 308710 {
		t.Fatalf("single voucher: got %.2f from %s, want the party line", amt, src)
	}
	// Wahi figure kai vouchers par: chalta balance, guard 1.
	AMT_SEEN = map[string]int{"4148525.36": 12}
	if amt, src := voucherAmountOf(block(308710)); src != "party" || amt != 308710 {
		t.Fatalf("running balance: got %.2f from %s, want the party line", amt, src)
	}
	// Top-level AMOUNT lines se milta hai: wahi Tally ka apna.
	AMT_SEEN = map[string]int{}
	good := `<VOUCHER><AMOUNT>308710.00</AMOUNT>
<LEDGERENTRIES.LIST><LEDGERNAME>NISARG</LEDGERNAME><ISDEEMEDPOSITIVE>Yes</ISDEEMEDPOSITIVE><ISPARTYLEDGER>Yes</ISPARTYLEDGER><AMOUNT>-308710.00</AMOUNT></LEDGERENTRIES.LIST></VOUCHER>`
	if amt, src := voucherAmountOf(good); src != "tally" || amt != 308710 {
		t.Fatalf("agreeing amount: got %.2f from %s, want tally", amt, src)
	}
	// Kuch check karne ko nahi: Tally ka figure, par unchecked.
	lonely := `<VOUCHER><AMOUNT>5000.00</AMOUNT></VOUCHER>`
	if amt, src := voucherAmountOf(lonely); src != "tally-unchecked" || amt != 5000 {
		t.Fatalf("unchecked: got %.2f from %s, want tally-unchecked", amt, src)
	}
	AMT_SEEN = map[string]int{}
}

// 1.199 regression: paanch asli vouchers jinka amount ek hi hai aur lines bhi
// wahi kehti hain - wo Tally ka apna amount hai, guard se reject nahi hota.
func TestVoucherAmountRepeatsThatAgree(t *testing.T) {
	AMT_SEEN = map[string]int{"5000.00": 5}
	blk := `<VOUCHER><AMOUNT>5000.00</AMOUNT>
<LEDGERENTRIES.LIST><LEDGERNAME>Party</LEDGERNAME><ISDEEMEDPOSITIVE>Yes</ISDEEMEDPOSITIVE><ISPARTYLEDGER>Yes</ISPARTYLEDGER><AMOUNT>-5000.00</AMOUNT></LEDGERENTRIES.LIST></VOUCHER>`
	if amt, src := voucherAmountOf(blk); src != "tally" || amt != 5000 {
		t.Fatalf("five agreeing repeats: got %.2f from %s, want tally 5000.00", amt, src)
	}
	// Wahi paanch, par lines hi nahi: chalta balance ki shakal - amount nahi.
	noLines := `<VOUCHER><AMOUNT>5000.00</AMOUNT></VOUCHER>`
	if amt, src := voucherAmountOf(noLines); src != "none" || amt != 0 {
		t.Fatalf("five repeats, no lines: got %.2f from %s, want none", amt, src)
	}
	// Ek hi voucher, lines nahi: unchecked.
	AMT_SEEN = map[string]int{"5000.00": 1}
	if amt, src := voucherAmountOf(noLines); src != "tally-unchecked" || amt != 5000 {
		t.Fatalf("single, no lines: got %.2f from %s, want tally-unchecked", amt, src)
	}
	AMT_SEEN = map[string]int{}
}

// 1.200: guard poore sync par chalta hai, ek reply par nahi. Paanch din, har
// din ek voucher, sab par wahi figure aur koi ledger line nahi - sabhi ka
// amount hatega, aur kul jod me kuch nahi jayega.
func TestAmountGuardAcrossDays(t *testing.T) {
	AMT_SEEN = map[string]int{}
	rows := []map[string]string{}
	for i := 0; i < 5; i++ {
		blk := `<VOUCHER><DATE>2026040` + string(rune('1'+i)) + `</DATE><AMOUNT>4148525.36</AMOUNT></VOUCHER>`
		lr := looseVouchers(`<ENVELOPE><BODY><DATA><TALLYMESSAGE>` + blk + `</TALLYMESSAGE></DATA></BODY></ENVELOPE>`)
		rows = append(rows, lr.Records...)
	}
	if len(rows) != 5 {
		t.Fatalf("expected 5 rows, got %d", len(rows))
	}
	// Kuch rows pehle hi khaali aa sakti hain (jab us reply tak ginti 5 ho
	// gayi ho), isliye ginti par nahi - har row par amount na hone par jaanch.
	finalizeAmounts(rows)
	var total float64
	for _, r := range rows {
		if r["amount"] != "" {
			t.Fatalf("a row kept an amount: %v", r)
		}
	}
	if total != 0 {
		t.Fatalf("total should be zero, got %v", total)
	}
	AMT_SEEN = map[string]int{}
}
