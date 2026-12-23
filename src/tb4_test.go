package main

// 1.233: chaar column wala Trial Balance - group apne ledger ke saath, har
// figure ke saath uska source, Rajiv ka niyam har line par, aur jo total nahi
// milta wo bola jaata hai.
//
// Sabse zaroori test wahi hai jo Rajiv ke apne printout se aaya: Sundry
// Debtors, 1-Apr-26 se 31-Mar-27, 26 party. Har line uske niyam se guzarti
// hai, aur chaaron column uske group header tak jodte hain.

import (
	"strings"
	"testing"
)

// sundryDebtors: Rajiv ke printout ki 26 line - opening, debit, credit,
// closing. Jahan usne kuch nahi chhapa wahan 0.
func sundryDebtors() []struct {
	name                 string
	open, dr, cr, close_ float64
	openSide             string
} {
	type row = struct {
		name                 string
		open, dr, cr, close_ float64
		openSide             string
	}
	return []row{
		{"Aditya Enterprise, Ahmedabad", 0, 62304, 37104, 25200, ""},
		{"Aziz Usman, Jamnagar", 0, 43349, 0, 43349, ""},
		{"Amit Kumar Mahendra Kumar", 0, 60844, 10250, 50594, ""},
		{"Bharat Traders, Madhavpura", 42180, 111736, 42190, 111726, "Dr"},
		{"Chandrakant Dahyabhai", 0, 25429, 25429, 0, ""},
		{"Dadaji Dryfruit", 0, 56207, 56207, 0, ""},
		{"D Nine Incorporation, Madhavpura", 0, 105672, 105672, 0, ""},
		{"Gayatrin Traders", 1385, 0, 0, 1385, "Dr"},
		{"Hanif Noor Mohammad, Jamnagar", 0, 52059, 52059, 0, ""},
		{"Jam Ambe Papad, Madhavpura", 0, 58809, 0, 58809, ""},
		{"Krima Agency, Rajkot", 0, 16067, 0, 16067, ""},
		{"Mapara Rita Papad", 0, 15152, 0, 15152, ""},
		{"Meera Agency, Rajkot", 0, 83680, 83680, 0, ""},
		{"Muli Manhor Trading Co., Madhavpura", 58365, 112991, 57105, 114251, "Dr"},
		{"M. U. TRADERS, Madhavpura", 208394, 87010, 246345, 49059, "Dr"},
		{"NISARG, Ahmedabad", 250000, 1845848, 740399, 1355449, "Dr"},
		{"N. V. Enterprise, Junagadh", 0, 110674, 58916, 51758, ""},
		{"Parul Papad", 0, 43843, 0, 43843, ""},
		{"Patel Nanybhai Devshibhai, Jamjodhpur", 0, 56175, 55613, 562, ""},
		{"Ramdev Trading Co., Madhavpura", 740534, 2880070, 780579, 2840025, "Dr"},
		{"R. C. Papad Products, Rajkot", 0, 33150, 33150, 0, ""},
		{"Rupam Provision Stores, Tharad", 0, 85938, 28261, 57677, ""},
		{"Shree Ganesh Gruh Udyog", 0, 386000, 110950, 275050, ""},
		{"Shree Laxmi Cardmon Co.", 0, 4064184, 1521206, 2542978, ""},
		{"Shree Rajesh Masala Bhandar, Bharuch", 0, 120729, 120729, 0, ""},
		{"Trust Enterprise", 52058, 124633, 176691, 0, "Dr"},
	}
}

func tb4AmtClose(v float64) string {
	return inrText(v) + " Dr"
}

func tb4Amt(v float64, side string) string {
	if v == 0 {
		return ""
	}
	s := trimNum(v)
	if side != "" {
		s += " " + side
	}
	return s
}

func TestTB4MatchesRajivsSundryDebtorsPrintout(t *testing.T) {
	rows := sundryDebtors()
	var kids []TallyLine
	var ledgers []map[string]string
	var vouchers []VoucherFull
	for _, r := range rows {
		// Tally ka Trial Balance export: closing Dr/Cr column.
		k := TallyLine{Name: r.name}
		if r.close_ >= 0 {
			k.Dr = r.close_
		} else {
			k.Cr = -r.close_
		}
		kids = append(kids, k)
		// Tally ki ledger list: opening aur closing, side ke saath.
		lr := map[string]string{"name": r.name, "parent": "Sundry Debtors",
			"closingbalance": tb4AmtClose(r.close_)}
		if o := tb4Amt(r.open, r.openSide); o != "" {
			lr["openingbalance"] = o
		}
		ledgers = append(ledgers, lr)
		// Is period ke vouchers - gross debit aur credit.
		v := VoucherFull{Type: "Sales", No: r.name, DateISO: "2026-05-11"}
		if r.dr > 0 {
			v.Ledgers = append(v.Ledgers, VLine{Name: r.name, Amount: r.dr, Dr: true})
		}
		if r.cr > 0 {
			v.Ledgers = append(v.Ledgers, VLine{Name: r.name, Amount: r.cr, Dr: false})
		}
		if len(v.Ledgers) > 0 {
			vouchers = append(vouchers, v)
		}
	}
	groups := []TallyLine{{Name: "Sundry Debtors", Dr: 7652934, Children: kids}}
	tb := buildTB4(groups, ledgers, vouchers)

	if len(tb.Lines) != 1 || len(tb.Lines[0].Children) != 26 {
		t.Fatalf("structure: %d groups, %d ledgers", len(tb.Lines), len(tb.Lines[0].Children))
	}
	g := tb.Lines[0]
	for i, ch := range g.Children {
		want := rows[i]
		if ch.Name != want.name {
			t.Fatalf("row %d is %q, expected %q - Tally's order must be kept", i, ch.Name, want.name)
		}
		if ch.Dr == nil || round2(*ch.Dr) != want.dr || ch.Cr == nil || round2(*ch.Cr) != want.cr {
			t.Fatalf("%s: debit/credit %v/%v, expected %.2f/%.2f", want.name, deref(ch.Dr), deref(ch.Cr), want.dr, want.cr)
		}
		if ch.Closing == nil || round2(*ch.Closing) != want.close_ {
			t.Fatalf("%s: closing %v, expected %.2f", want.name, deref(ch.Closing), want.close_)
		}
		if ch.Check != "" {
			t.Fatalf("%s reconciles on his paper but the app flagged it: %s", want.name, ch.Check)
		}
	}
	// Chaaron column uske group header tak: 13,52,916.00 Dr | 1,06,42,553.00 |
	// 43,42,535.00 | 76,52,934.00 Dr
	if round2(deref(g.Opening)) != 1352916 || round2(deref(g.Dr)) != 10642553 ||
		round2(deref(g.Cr)) != 4342535 || round2(deref(g.Closing)) != 7652934 {
		t.Fatalf("group totals %v %v %v %v, expected 1352916 / 10642553 / 4342535 / 7652934",
			deref(g.Opening), deref(g.Dr), deref(g.Cr), deref(g.Closing))
	}
	if g.Note != "" {
		t.Fatalf("the group agrees with Tally but the app printed a note: %s", g.Note)
	}
	if g.Check != "" {
		t.Fatalf("a group that is a sum of its ledgers must not claim to reconcile: %s", g.Check)
	}
	// Zero par taraf nahi chhapti - jaisa Tally chhapta hai.
	for _, ch := range g.Children {
		if deref(ch.Closing) == 0 && ch.ClosingSide != "" {
			t.Fatalf("%s closes at zero but carries a side %q", ch.Name, ch.ClosingSide)
		}
	}
}

func TestTB4MUTradersKeepsHisRuleOverTheBiggestColumn(t *testing.T) {
	// M. U. TRADERS: credit (2,46,345) opening se bhi bada aur debit se bhi,
	// par closing Dr hai. Jo sabse bada column dekhta hai wo ise galat karta
	// hai; uske niyam se 2,08,394 + 87,010 - 2,46,345 = 49,059, yani Dr.
	groups := []TallyLine{{Name: "Sundry Debtors", Dr: 49059, Children: []TallyLine{{Name: "M. U. TRADERS", Dr: 49059}}}}
	ledgers := []map[string]string{{"name": "M. U. TRADERS", "openingbalance": "208394.00 Dr", "closingbalance": "49059.00 Dr"}}
	vouchers := []VoucherFull{
		{Type: "Sales", No: "1", Ledgers: []VLine{{Name: "M. U. TRADERS", Amount: 87010, Dr: true}}},
		{Type: "Receipt", No: "2", Ledgers: []VLine{{Name: "M. U. TRADERS", Amount: 246345, Dr: false}}},
	}
	tb := buildTB4(groups, ledgers, vouchers)
	ch := tb.Lines[0].Children[0]
	if ch.Check != "" {
		t.Fatalf("his rule passes this row but the app flagged it: %s", ch.Check)
	}
	if ch.ClosingSide != "Dr" {
		t.Fatalf("closing side is %q, expected Dr", ch.ClosingSide)
	}
	if round2(deref(ch.Closing)) != 49059 {
		t.Fatalf("closing is %v, expected 49059", deref(ch.Closing))
	}
}

func TestTB4FlagsALineAndChangesNothing(t *testing.T) {
	// closing Tally ne 28,40,025 Cr bheja jabki uske niyam se 28,40,025 Dr
	// aata hai. Line par likhna chahiye, aur figure wahi rehna chahiye.
	groups := []TallyLine{{Name: "Sundry Debtors", Cr: 2840025, Children: []TallyLine{{Name: "Ramdev Trading Co."}}}}
	ledgers := []map[string]string{{"name": "Ramdev Trading Co.", "openingbalance": "740534.00 Dr", "closingbalance": "2840025.00 Cr"}}
	vouchers := []VoucherFull{
		{Type: "Sales", No: "1", Ledgers: []VLine{{Name: "Ramdev Trading Co.", Amount: 2880070, Dr: true}}},
		{Type: "Receipt", No: "2", Ledgers: []VLine{{Name: "Ramdev Trading Co.", Amount: 780579, Dr: false}}},
	}
	tb := buildTB4(groups, ledgers, vouchers)
	ch := tb.Lines[0].Children[0]
	if ch.Check == "" {
		t.Fatalf("a line whose closing is on the other side was not flagged")
	}
	for _, want := range []string{"7,40,534.00", "28,80,070.00", "7,80,579.00", "28,40,025.00", "Dr", "Cr"} {
		if !strings.Contains(ch.Check, want) {
			t.Fatalf("the flag does not carry his numbers (%q missing): %s", want, ch.Check)
		}
	}
	if round2(deref(ch.Closing)) != -2840025 {
		t.Fatalf("the closing was changed: %v", deref(ch.Closing))
	}
	if ch.ClosingSide != "Cr" {
		t.Fatalf("the side Tally sent was changed: %q", ch.ClosingSide)
	}
}

func TestTB4MarksAnOpeningTallyDidNotSend(t *testing.T) {
	groups := []TallyLine{{Name: "Sundry Debtors", Children: []TallyLine{{Name: "Bharat Traders"}}}}
	ledgers := []map[string]string{{"name": "Bharat Traders", "closingbalance": "111726.00 Dr"}}
	vouchers := []VoucherFull{{Type: "Sales", No: "1", Ledgers: []VLine{{Name: "Bharat Traders", Amount: 111736, Dr: true}}}}
	tb := buildTB4(groups, ledgers, vouchers)
	ch := tb.Lines[0].Children[0]
	if !ch.OpeningNotSent {
		t.Fatalf("Tally sent no opening, but the app did not mark it")
	}
	if ch.Src["opening"] != "Tally sent no opening" {
		t.Fatalf("the opening's source is %q", ch.Src["opening"])
	}
}

func TestTB4LeavesMovementBlankWhenVouchersCameWithoutLines(t *testing.T) {
	groups := []TallyLine{{Name: "Sundry Debtors", Children: []TallyLine{{Name: "Bharat Traders"}}}}
	ledgers := []map[string]string{{"name": "Bharat Traders", "openingbalance": "42180.00 Dr", "closingbalance": "111726.00 Dr"}}
	vouchers := []VoucherFull{{Type: "Sales", No: "1"}, {Type: "Receipt", No: "2"}}
	tb := buildTB4(groups, ledgers, vouchers)
	ch := tb.Lines[0].Children[0]
	if ch.Dr != nil || ch.Cr != nil {
		t.Fatalf("a short voucher set was still used to claim debit %v and credit %v", deref(ch.Dr), deref(ch.Cr))
	}
	if ch.Check != "" {
		t.Fatalf("a verdict was given without the middle two figures: %s", ch.Check)
	}
	if !strings.Contains(tb.Basis, "left blank") {
		t.Fatalf("the screen is not told why the columns are blank: %q", tb.Basis)
	}
}

func TestTB4GroupSaysWhenTallysOwnClosingDiffersFromItsLedgers(t *testing.T) {
	groups := []TallyLine{{Name: "Sundry Debtors", Dr: 7652934, Children: []TallyLine{{Name: "Bharat Traders"}}}}
	ledgers := []map[string]string{{"name": "Bharat Traders", "openingbalance": "42180.00 Dr", "closingbalance": "111726.00 Dr"}}
	tb := buildTB4(groups, ledgers, nil)
	g := tb.Lines[0]
	if g.Note == "" {
		t.Fatalf("Tally's group closing and its ledgers differ, and nothing was said")
	}
	if !strings.Contains(g.Note, "76,52,934") || !strings.Contains(g.Note, "1,11,726") {
		t.Fatalf("the note does not carry both figures: %s", g.Note)
	}
	if round2(deref(g.TallyClosing)) != 7652934 {
		t.Fatalf("Tally's own group closing was not kept: %v", deref(g.TallyClosing))
	}
}

func TestTB4UsesTallysOwnFourColumnsWhenTheExportCarriesThem(t *testing.T) {
	TB_EXPORT_COLS = map[string]tbCols{
		"sundry debtors": {open: f64(1352916), dr: f64(10642553), cr: f64(4342535), close: f64(7652934)},
	}
	defer func() { TB_EXPORT_COLS = map[string]tbCols{} }()
	groups := []TallyLine{{Name: "Sundry Debtors", Children: []TallyLine{{Name: "Bharat Traders"}}}}
	ledgers := []map[string]string{{"name": "Bharat Traders", "closingbalance": "111726.00 Dr"}}
	tb := buildTB4(groups, ledgers, nil)
	g := tb.Lines[0]
	if g.Src["dr"] != "Tally's Trial Balance export" {
		t.Fatalf("the export carried the four columns but they were not used: %v", g.Src)
	}
	if g.Check != "" {
		t.Fatalf("Tally's own four columns reconcile but were flagged: %s", g.Check)
	}
}

func TestTB4UngroupedLedgersAreShownNotDropped(t *testing.T) {
	groups := []TallyLine{{Name: "Sundry Debtors", Children: []TallyLine{{Name: "Bharat Traders"}}}}
	ledgers := []map[string]string{
		{"name": "Bharat Traders", "closingbalance": "111726.00 Dr"},
		{"name": "Suspense A/c", "closingbalance": "500.00 Cr"},
	}
	tb := buildTB4(groups, ledgers, nil)
	if tb.Ungrouped != 1 {
		t.Fatalf("an ungrouped ledger was dropped: %d", tb.Ungrouped)
	}
	if tb.Lines[len(tb.Lines)-1].Name != "Ledgers Tally did not put under a group" {
		t.Fatalf("the ungrouped ledgers are not shown at the end")
	}
}

func TestOpeningRowsCarryTheSameCheck(t *testing.T) {
	groups := []TallyLine{{Name: "Sundry Debtors", Dr: 2840025, Children: []TallyLine{{Name: "Ramdev Trading Co."}, {Name: "Bharat Traders"}}}}
	ledgers := []map[string]string{
		{"name": "Ramdev Trading Co.", "openingbalance": "740534.00 Dr", "closingbalance": "2840025.00 Dr"},
		{"name": "Bharat Traders", "openingbalance": "42180.00 Dr", "closingbalance": "111726.00 Dr"},
	}
	vouchers := []VoucherFull{
		{Type: "Sales", No: "1", Ledgers: []VLine{{Name: "Ramdev Trading Co.", Amount: 2880070, Dr: true}}},
		{Type: "Receipt", No: "2", Ledgers: []VLine{{Name: "Ramdev Trading Co.", Amount: 780579, Dr: false}}},
		{Type: "Sales", No: "3", Ledgers: []VLine{{Name: "Bharat Traders", Amount: 111736, Dr: true}}},
	}
	tb := buildTB4(groups, ledgers, vouchers)
	rows := []OpeningRow{
		{Name: "Ramdev Trading Co.", Opening: 740534, Side: "Dr", Found: true},
		{Name: "Bharat Traders", Opening: 42180, Side: "Dr", Found: true},
		{Name: "A Ledger The Trial Balance Does Not Have", Opening: 10, Side: "Dr", Found: true},
	}
	attachOpeningChecks(rows, tb)
	if rows[0].Check != "" {
		t.Fatalf("a line his rule passes was flagged: %s", rows[0].Check)
	}
	if rows[1].Check == "" {
		t.Fatalf("a line his rule fails was not flagged on the openings screen")
	}
	if rows[1].ClosingSide != "Dr" {
		t.Fatalf("the closing side is %q", rows[1].ClosingSide)
	}
	if rows[2].Check != "" || rows[2].Closing != nil {
		t.Fatalf("a row with no figure in the Trial Balance was given a verdict")
	}
}

func TestTB4OpeningCountSaysWhichReadFailed(t *testing.T) {
	ledgers := []map[string]string{
		{"name": "Cash", "closingbalance": "53000.00"},
		{"name": "Sales", "closingbalance": "-185000.00"},
	}
	sent, total, note := tb4OpeningCount(ledgers, []string{"the dated read answered with nothing", "the no-date master read did not answer (timeout)"})
	if sent != 0 || total != 2 {
		t.Fatalf("count %d/%d, expected 0/2", sent, total)
	}
	for _, want := range []string{"no opening for any of the 2 ledgers", "dated read answered with nothing", "no-date master read did not answer"} {
		if !strings.Contains(note, want) {
			t.Fatalf("the note does not name the failed read (%q missing): %s", want, note)
		}
	}
	// Ek ledger ka opening aaya - to ginti likhi jaati hai, "koi nahi" nahi.
	ledgers[0]["openingbalance"] = "25000.00 Dr"
	sent, _, note = tb4OpeningCount(ledgers, nil)
	if sent != 1 || !strings.Contains(note, "1 of the 2") {
		t.Fatalf("partial openings: sent=%d note=%q", sent, note)
	}
	// Sab ka aaya - kuch nahi likha jaata.
	ledgers[1]["openingbalance"] = "0.00"
	if _, _, note = tb4OpeningCount(ledgers, nil); note != "" {
		t.Fatalf("every ledger has an opening but the app still printed: %q", note)
	}
}

func TestTB4LedgerOpeningComesFromTallysExportWhenItCarriesIt(t *testing.T) {
	// 1.235: uski machine par Trial Balance report Opening/transacted/Closing
	// par chhapti hai. Jab export me ledger ke chaar column aate hain to
	// opening wahan se - ek hi read, Tally ka apna figure - aur opening wali
	// alag read par nirbhar nahi.
	TB_EXPORT_COLS = map[string]tbCols{
		"bharat traders": {open: f64(42180), dr: f64(111736), cr: f64(42190), close: f64(111726)},
	}
	defer func() { TB_EXPORT_COLS = map[string]tbCols{} }()
	groups := []TallyLine{{Name: "Sundry Debtors", Children: []TallyLine{{Name: "Bharat Traders"}}}}
	ledgers := []map[string]string{{"name": "Bharat Traders", "closingbalance": "111726.00 Dr"}}
	tb := buildTB4(groups, ledgers, nil)
	ch := tb.Lines[0].Children[0]
	if ch.Opening == nil || round2(*ch.Opening) != 42180 || ch.OpeningSide != "Dr" {
		t.Fatalf("opening %v %q, expected 42180 Dr from the export", deref(ch.Opening), ch.OpeningSide)
	}
	if ch.Src["opening"] != "Tally's Trial Balance export" {
		t.Fatalf("the opening's source is %q", ch.Src["opening"])
	}
	if ch.OpeningNotSent {
		t.Fatalf("an opening Tally sent was marked as not sent")
	}
	if ch.Check != "" {
		t.Fatalf("his rule holds on these figures but the line was flagged: %s", ch.Check)
	}
}
