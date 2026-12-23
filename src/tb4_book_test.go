package main

// tb4_book_test.go - 1.233: Rajiv ke apne Trial Balance se, ledger-wise, poore saal ka.
// Source: his printout "Trial Balance 1-Apr-26 to 31-Mar-27", ledger-wise, two pages
// (trial ledger wise-309d7600.pdf). 82 ledger, har line uske niyam se guzarti hai, aur
// debit/credit ka jod uske Grand Total 2,83,19,606.47 se bilkul milta hai.
//
// Carried Over / Brought Forward ki line jaan-boojh kar nahi li gayi: wo pichhle page ka
// jod dobara likhti hai, aur use jod me ginna har total ko doguna kar deta.
import (
	"strings"
	"testing"
)

type hisRow struct {
	name      string
	open      float64
	openSide  string
	dr, cr    float64
	close     float64
	closeSide string
}

func hisBook() []hisRow {
	return []hisRow{
		{"Opening Stock", 6224951.55, "Dr", 0.00, 0.00, 6224951.55, "Dr"},
		{"Aditya Enterprise , Ahmedabad", 0.00, "", 62304.00, 37104.00, 25200.00, "Dr"},
		{"Afzal Usman, Jamnagar", 0.00, "", 43349.00, 0.00, 43349.00, "Dr"},
		{"Air Conditoner - Mitsubishi", 0.00, "", 36864.41, 0.00, 36864.41, "Dr"},
		{"Amit Kumar Mahendra Kumar", 0.00, "", 60844.00, 10250.00, 50594.00, "Dr"},
		{"Bharat Traders, Madhavpura", 42180.00, "Dr", 111736.00, 42190.00, 111726.00, "Dr"},
		{"BHASKAR SALES CORPORATION", 105478.00, "Cr", 154654.00, 49176.00, 0.00, ""},
		{"Cash", 466652.00, "Dr", 0.00, 0.00, 466652.00, "Dr"},
		{"CGST", 0.00, "", 14129.20, 253394.09, 239264.89, "Cr"},
		{"Chandrakant Dahyabhai", 0.00, "", 25429.00, 25429.00, 0.00, ""},
		{"Dadaji Dryfruit", 0.00, "", 56207.00, 56207.00, 0.00, ""},
		{"Dalali (Brokerage)", 0.00, "", 0.00, 250.00, 250.00, "Cr"},
		{"Devon Foods Ltd. Cochin", 0.00, "", 251000.00, 1408575.00, 1157575.00, "Cr"},
		{"Dhanshri Wovenpack", 0.00, "", 0.00, 37342.00, 37342.00, "Cr"},
		{"D` Nine Incorporation, Madhavpura", 0.00, "", 105672.00, 105672.00, 0.00, ""},
		{"Freight (IGST)", 0.00, "", 211478.00, 0.00, 211478.00, "Dr"},
		{"Furniture", 35000.00, "Dr", 0.00, 0.00, 35000.00, "Dr"},
		{"Gayatri Traders", 1385.00, "Dr", 0.00, 0.00, 1385.00, "Dr"},
		{"GREEN SPICES COMPANY", 0.00, "", 1350090.00, 3013290.00, 1663200.00, "Cr"},
		{"GST Payable Account", 96788.38, "Dr", 0.00, 0.00, 96788.38, "Dr"},
		{"GST Payable (Spice House Prop - VSD)", 96530.00, "Cr", 0.00, 0.00, 96530.00, "Cr"},
		{"Gst Payment Account", 192920.00, "Dr", 0.00, 0.00, 192920.00, "Dr"},
		{"Hanif Noor Mohammad, Jamnagar", 0.00, "", 52059.00, 52059.00, 0.00, ""},
		{"IGST", 0.00, "", 414041.00, 0.00, 414041.00, "Dr"},
		{"Income Tax Advance", 10000.00, "Dr", 0.00, 0.00, 10000.00, "Dr"},
		{"Indra Devi Dugar", 458019.00, "Cr", 0.00, 0.00, 458019.00, "Cr"},
		{"Jai Ambe Papad , Madhavpura", 0.00, "", 58809.00, 0.00, 58809.00, "Dr"},
		{"Kotak Mahindra Bank", 600051.58, "Dr", 4744980.36, 3610426.00, 1734605.94, "Dr"},
		{"Krima Agency, Rajkot", 0.00, "", 16067.00, 0.00, 16067.00, "Dr"},
		{"Kumar Refrigeration", 0.00, "", 43500.00, 43500.00, 0.00, ""},
		{"Labour Charges", 0.00, "", 102.50, 3647.00, 3544.50, "Cr"},
		{"Madhogharia Company, Kochin", 0.00, "", 174636.00, 468216.00, 293580.00, "Cr"},
		{"Malabar Spices", 0.00, "", 179407.00, 1144263.00, 964856.00, "Cr"},
		{"MANIBHADRA TRADING CO", 0.00, "", 0.00, 285281.00, 285281.00, "Cr"},
		{"Mapara Rita Papad", 0.00, "", 15152.00, 0.00, 15152.00, "Dr"},
		{"Meera Agency, Rajkot", 0.00, "", 83680.00, 83680.00, 0.00, ""},
		{"Mobile S22 Samsung", 38300.00, "Dr", 0.00, 0.00, 38300.00, "Dr"},
		{"Moolchand Dugar & Others", 300000.00, "Cr", 0.00, 0.00, 300000.00, "Cr"},
		{"Murli Manhor Trading Co., Madhavpura", 58365.00, "Dr", 112991.00, 57105.00, 114251.00, "Dr"},
		{"Muthiah Spices, Cochin", 0.00, "", 236540.00, 248220.00, 11680.00, "Cr"},
		{"M. U. TRADERS, Madhavpura", 208394.00, "Dr", 87010.00, 246345.00, 49059.00, "Dr"},
		{"Naranji Peraj Transport Co.", 0.00, "", 0.00, 197440.00, 197440.00, "Cr"},
		{"Navkar Industries", 0.00, "", 343941.00, 346941.00, 3000.00, "Cr"},
		{"New Air Condition", 53500.00, "Dr", 0.00, 0.00, 53500.00, "Dr"},
		{"NISARG, Ahmedabad", 250000.00, "Dr", 1845848.00, 740399.00, 1355449.00, "Dr"},
		{"N. V. Enterprise., Junagadh", 0.00, "", 110674.00, 58916.00, 51758.00, "Dr"},
		{"Office Expenses", 0.00, "", 0.00, 450.00, 450.00, "Cr"},
		{"Packing Bags", 0.00, "", 31646.00, 0.00, 31646.00, "Dr"},
		{"Packing Charges", 0.00, "", 1740.00, 8845.00, 7105.00, "Cr"},
		{"Parul Papad", 0.00, "", 43843.00, 0.00, 43843.00, "Dr"},
		{"Patel Nanjibhai Devshibhai, Jamjodhpur", 0.00, "", 56175.00, 55613.00, 562.00, "Dr"},
		{"Pavan Traders", 0.00, "", 158760.00, 344137.50, 185377.50, "Cr"},
		{"Priya Dugar", 88238.00, "Cr", 0.00, 0.00, 88238.00, "Cr"},
		{"Profit & Loss A/c", 2489036.63, "Cr", 0.00, 0.00, 2489036.63, "Cr"},
		{"Purchase - Black Pepper 09041130 (IGST)", 0.00, "", 3407285.00, 0.00, 3407285.00, "Dr"},
		{"Purchase - Black Pepper(PH) 09041160 (IGST)", 0.00, "", 733025.00, 0.00, 733025.00, "Dr"},
		{"Purchase - Pepper Pinhead 090411", 0.00, "", 318327.90, 0.00, 318327.90, "Dr"},
		{"Purchase - Pepper Pinhead 090411 (IGST)", 0.00, "", 3799750.00, 0.00, 3799750.00, "Dr"},
		{"Purchase - White Pepper Whole 090411 IGST", 0.00, "", 339120.00, 0.00, 339120.00, "Dr"},
		{"Rajiv Dugar", 549987.00, "Dr", 15000.00, 0.00, 564987.00, "Dr"},
		{"Rajiv Dugar HUF", 378401.00, "Cr", 170000.00, 0.00, 208401.00, "Cr"},
		{"Ramdev Trading Co., Madhavpura", 740534.00, "Dr", 2880070.00, 780579.00, 2840025.00, "Dr"},
		{"R. C. Papad Products, Rajkot", 0.00, "", 33150.00, 33150.00, 0.00, ""},
		{"Rhythm Dugar", 276140.12, "Dr", 4000.00, 0.00, 280140.12, "Dr"},
		{"Round Off", 0.00, "", 8.90, 16.88, 7.98, "Cr"},
		{"Rupam Provision Stores, Tharad", 0.00, "", 85938.00, 28261.00, 57677.00, "Dr"},
		{"Sales - Black Pepper 09041130 (Local)", 0.00, "", 0.00, 3865756.76, 3865756.76, "Cr"},
		{"Sales - Black Pepper (Pinhead) 090411", 0.00, "", 0.00, 6257258.79, 6257258.79, "Cr"},
		{"Samriddhi Dugar", 274556.00, "Dr", 0.00, 0.00, 274556.00, "Dr"},
		{"SGST", 0.00, "", 14129.20, 253394.09, 239264.89, "Cr"},
		{"Shah Dungarshi Dharamshi and Co", 0.00, "", 278728.00, 894196.00, 615468.00, "Cr"},
		{"Shree Ganesh Gruh Udyog", 0.00, "", 386000.00, 110950.00, 275050.00, "Dr"},
		{"Shreeji Commodities, Kochi", 0.00, "", 0.00, 241500.00, 241500.00, "Cr"},
		{"Shree Laxmi Cardmom Co.", 0.00, "", 4064184.00, 1521206.00, 2542978.00, "Dr"},
		{"Shree Rajesh Masala Bhandar, Bharuch", 0.00, "", 120729.00, 120729.00, 0.00, ""},
		{"Travelling Expenses", 0.00, "", 2453.00, 1995.36, 457.64, "Dr"},
		{"Trust Enterprise", 52058.00, "Dr", 124633.00, 176691.00, 0.00, ""},
		{"T V H MULKHAND ENTERPRISES, SIRSI", 0.00, "", 246664.00, 585522.00, 338858.00, "Cr"},
		{"Vikrant Transport Co.", 0.00, "", 1053.00, 6488.00, 5435.00, "Cr"},
		{"Vimal Singh Dugar", 50000.00, "Dr", 0.00, 0.00, 50000.00, "Dr"},
		{"Vimal Singh Dugar HUF", 321343.00, "Cr", 0.00, 400000.00, 721343.00, "Cr"},
		{"VRL LOGISTICS LTD", 0.00, "", 0.00, 7550.00, 7550.00, "Cr"},
	}
}

// hisLedgers: uske printout ki har line Tally ki ledger list ke roop me -
// opening aur closing jaisa wo chhapta hai (zero par khaali), aur baaki sab
// uske hi figure.
func hisLedgers() []map[string]string {
	var out []map[string]string
	for _, r := range hisBook() {
		row := map[string]string{"name": r.name}
		if r.open != 0 || r.openSide != "" {
			row["openingbalance"] = inrText(r.open) + " " + r.openSide
		}
		if r.close != 0 || r.closeSide != "" {
			row["closingbalance"] = inrText(r.close) + " " + r.closeSide
		}
		out = append(out, row)
	}
	return out
}

// hisVouchers: is period ke vouchers, sirf itne ki har ledger ka debit aur
// credit wahi bane jo uske printout me hai.
func hisVouchers() []VoucherFull {
	var out []VoucherFull
	for _, r := range hisBook() {
		v := VoucherFull{Type: "Journal", No: r.name}
		if r.dr > 0 {
			v.Ledgers = append(v.Ledgers, VLine{Name: r.name, Amount: r.dr, Dr: true})
		}
		if r.cr > 0 {
			v.Ledgers = append(v.Ledgers, VLine{Name: r.name, Amount: r.cr, Dr: false})
		}
		if len(v.Ledgers) > 0 {
			out = append(out, v)
		}
	}
	return out
}

func hisTB4() TB4 {
	var kids []TallyLine
	for _, r := range hisBook() {
		kids = append(kids, TallyLine{Name: r.name})
	}
	groups := []TallyLine{{Name: "All ledgers", Children: kids}}
	return buildTB4(groups, hisLedgers(), hisVouchers())
}

func TestTB4EveryLineOfHisBookReconciles(t *testing.T) {
	tb := hisTB4()
	if len(tb.Lines) != 1 || len(tb.Lines[0].Children) != len(hisBook()) {
		t.Fatalf("structure: %d groups, %d ledgers", len(tb.Lines), len(tb.Lines[0].Children))
	}
	for i, ch := range tb.Lines[0].Children {
		want := hisBook()[i]
		if ch.Name != want.name {
			t.Fatalf("row %d is %q, expected %q", i, ch.Name, want.name)
		}
		if round2(deref(ch.Dr)) != want.dr || round2(deref(ch.Cr)) != want.cr {
			t.Fatalf("%s: debit/credit %v/%v, his %.2f/%.2f", want.name, deref(ch.Dr), deref(ch.Cr), want.dr, want.cr)
		}
		wantClose := want.close
		if want.closeSide == "Cr" {
			wantClose = -want.close
		}
		if round2(deref(ch.Closing)) != wantClose {
			t.Fatalf("%s: closing %v, his %.2f %s", want.name, deref(ch.Closing), want.close, want.closeSide)
		}
		if ch.Check != "" {
			t.Fatalf("%s passes his rule on his own paper but the app flagged it: %s", want.name, ch.Check)
		}
	}
}

func TestTB4HisGrandTotalIsTheAppsGrandTotal(t *testing.T) {
	tb := hisTB4()
	// Uske Grand Total me sirf do column hain: 2,83,19,606.47 aur 2,83,19,606.47.
	if round2(deref(tb.DrTotal)) != 28319606.47 || round2(deref(tb.CrTotal)) != 28319606.47 {
		t.Fatalf("grand total debit/credit %v/%v, his 28319606.47/28319606.47", deref(tb.DrTotal), deref(tb.CrTotal))
	}
	if tb.GrandCheck != "" {
		t.Fatalf("the grand total was flagged: %s", tb.GrandCheck)
	}
}

func TestTB4BlankClosingIsATrueZero(t *testing.T) {
	tb := hisTB4()
	want := map[string][3]float64{
		// opening signed (Dr plus), debit, credit -> closing must be zero
		"BHASKAR SALES CORPORATION": {-105478, 154654, 49176},
		"Trust Enterprise":          {52058, 124633, 176691},
	}
	seen := 0
	for _, ch := range tb.Lines[0].Children {
		w, ok := want[ch.Name]
		if !ok {
			continue
		}
		seen++
		if round2(deref(ch.Opening)) != w[0] || round2(deref(ch.Dr)) != w[1] || round2(deref(ch.Cr)) != w[2] {
			t.Fatalf("%s: %v %v %v, expected %v", ch.Name, deref(ch.Opening), deref(ch.Dr), deref(ch.Cr), w)
		}
		if round2(deref(ch.Closing)) != 0 || ch.ClosingSide != "" {
			t.Fatalf("%s closes at zero on his paper but the app shows %v %q", ch.Name, deref(ch.Closing), ch.ClosingSide)
		}
		if ch.Check != "" {
			t.Fatalf("%s: a zero closing was flagged: %s", ch.Name, ch.Check)
		}
	}
	if seen != 2 {
		t.Fatalf("only %d of the two zero-closing rows were found", seen)
	}
}

func TestTB4SmallFiguresAreNotRoundedAway(t *testing.T) {
	tb := hisTB4()
	for _, ch := range tb.Lines[0].Children {
		if ch.Name != "Round Off" {
			continue
		}
		if round2(deref(ch.Dr)) != 8.90 || round2(deref(ch.Cr)) != 16.88 || round2(deref(ch.Closing)) != -7.98 {
			t.Fatalf("Round Off: %v %v %v, his 8.90 / 16.88 / 7.98 Cr", deref(ch.Dr), deref(ch.Cr), deref(ch.Closing))
		}
		if ch.ClosingSide != "Cr" {
			t.Fatalf("Round Off side is %q", ch.ClosingSide)
		}
		return
	}
	t.Fatalf("Round Off is missing from the book")
}

func TestTB4TwoLedgersWithTheSameNumbersBothAppear(t *testing.T) {
	tb := hisTB4()
	var got []string
	for _, ch := range tb.Lines[0].Children {
		if ch.Name == "CGST" || ch.Name == "SGST" {
			if round2(deref(ch.Dr)) != 14129.20 || round2(deref(ch.Cr)) != 253394.09 || round2(deref(ch.Closing)) != -239264.89 {
				t.Fatalf("%s: %v %v %v", ch.Name, deref(ch.Dr), deref(ch.Cr), deref(ch.Closing))
			}
			got = append(got, ch.Name)
		}
	}
	if len(got) != 2 {
		t.Fatalf("CGST and SGST are identical on his paper and both must appear; got %v", got)
	}
}

func TestTB4TaxLedgerOnTheOtherSideIsLeftAsItIs(t *testing.T) {
	tb := hisTB4()
	for _, ch := range tb.Lines[0].Children {
		if ch.Name != "IGST" {
			continue
		}
		if round2(deref(ch.Dr)) != 414041 || round2(deref(ch.Closing)) != 414041 || ch.ClosingSide != "Dr" {
			t.Fatalf("IGST: %v / %v %q", deref(ch.Dr), deref(ch.Closing), ch.ClosingSide)
		}
		return
	}
	t.Fatalf("IGST is missing")
}

func TestTB4CarriedOverRowsAreNotCounted(t *testing.T) {
	// Agar Carried Over / Brought Forward jod me chali jaye to debit aur credit
	// doguna ho jate hain. Uska jod 1,10,03,194.47 hai - ek hi baar gina jaye.
	tb := hisTB4()
	if strings.Contains(inrText(deref(tb.DrTotal)), "3,93,22,800") {
		t.Fatalf("the carried-over line was added to the total: %s", inrText(deref(tb.DrTotal)))
	}
	if round2(deref(tb.DrTotal)) != 28319606.47 {
		t.Fatalf("debit total is %v, his 28319606.47 - a carry row or a double count", deref(tb.DrTotal))
	}
}
