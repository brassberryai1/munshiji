package main

// 1.149: Rajiv ke 18 Dec 2026 ke Tally screenshots (Spice House (New),
// 1-Apr-26 to 12-Dec-26) ke figure. Fixture Tally ke export ki shakal me haath
// se likha hai - debit minus ke saath, jaise Tally bhejta hai. Ye shakal aur
// hisaab test karta hai; Rajiv ka Tally bilkul yahi bhejta hai ye uski machine
// par hi pakka hoga.

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

func tbXML(lines [][3]interface{}) string {
	var b strings.Builder
	b.WriteString("<ENVELOPE>")
	for _, l := range lines {
		dr, cr := "", ""
		if v := l[1].(float64); v != 0 {
			dr = fmt.Sprintf("-%.2f", v)
		}
		if v := l[2].(float64); v != 0 {
			cr = fmt.Sprintf("%.2f", v)
		}
		b.WriteString("<DSPACCNAME><DSPDISPNAME>" + xesc(l[0].(string)) + "</DSPDISPNAME></DSPACCNAME>")
		b.WriteString("<DSPACCINFO><DSPCLDRAMT><DSPCLDRAMTA>" + dr + "</DSPCLDRAMTA></DSPCLDRAMT><DSPCLCRAMT><DSPCLCRAMTA>" + cr + "</DSPCLCRAMTA></DSPCLCRAMT></DSPACCINFO>")
	}
	b.WriteString("</ENVELOPE>")
	return b.String()
}

var rajivTB = [][3]interface{}{
	{"Capital Account", 564987.00, 0.0},
	{"Loans (Liability)", 340140.12, 0.0},
	{"Current Liabilities", 703749.38, 12229061.28},
	{"Fixed Assets", 163664.41, 0.0},
	{"Investments", 0.0, 929744.00},
	{"Current Assets", 16352314.49, 1185115.00},
	{"Sales Accounts", 0.0, 10123015.55},
	{"Purchase Accounts", 8597507.90, 0.0},
	{"Direct Expenses", 243124.00, 0.0},
	{"Indirect Expenses", 0.0, 10899.84},
	{"Profit & Loss A/c", 0.0, 2487651.63},
}

func rajivDetailed() string {
	var all [][3]interface{}
	for _, g := range rajivTB {
		all = append(all, g)
		switch g[0] {
		case "Capital Account":
			all = append(all, [3]interface{}{"Rajiv Dugar", 564987.00, 0.0})
		case "Current Liabilities":
			all = append(all,
				[3]interface{}{"Duties & Taxes", 414041.00, 478529.78},
				[3]interface{}{"Sundry Creditors", 0.0, 10321889.50},
				[3]interface{}{"GST Payable Account", 96788.38, 0.0},
				[3]interface{}{"GST Payable (Spice House Prop - VSD)", 0.0, 96530.00},
				[3]interface{}{"Gst Payment Account", 192920.00, 0.0},
				[3]interface{}{"Spice House (Vimal Singh Dugar)", 0.0, 1332112.00})
		case "Current Assets":
			all = append(all,
				[3]interface{}{"Opening Stock", 6224951.55, 0.0},
				[3]interface{}{"Loans & Advances (Asset)", 274556.00, 846257.00},
				[3]interface{}{"Sundry Debtors", 7830445.00, 338858.00},
				[3]interface{}{"Cash-in-Hand", 466652.00, 0.0},
				[3]interface{}{"Bank Accounts", 1555709.94, 0.0})
		}
	}
	return tbXML(all)
}

const rajivPL = `<ENVELOPE>
<DSPACCNAME><DSPDISPNAME>Opening Stock</DSPDISPNAME></DSPACCNAME><PLAMT><PLSUBAMT></PLSUBAMT><BSMAINAMT>-6224951.55</BSMAINAMT></PLAMT>
<DSPACCNAME><DSPDISPNAME>Purchase Accounts</DSPDISPNAME></DSPACCNAME><PLAMT><PLSUBAMT></PLSUBAMT><BSMAINAMT>-8597507.90</BSMAINAMT></PLAMT>
<DSPACCNAME><DSPDISPNAME>Sales Accounts</DSPDISPNAME></DSPACCNAME><PLAMT><PLSUBAMT></PLSUBAMT><BSMAINAMT>10123015.55</BSMAINAMT></PLAMT>
<DSPACCNAME><DSPDISPNAME>Closing Stock</DSPDISPNAME></DSPACCNAME><PLAMT><PLSUBAMT></PLSUBAMT><BSMAINAMT>6411098.28</BSMAINAMT></PLAMT>
</ENVELOPE>`

func near149(a, b float64) bool { return math.Abs(a-b) < 0.005 }

func sideAmt(list []TallySide, name string) (float64, bool) {
	for _, x := range list {
		if x.Name == name {
			return x.Amount, true
		}
	}
	return 0, false
}

func rajivReport(t *testing.T) TallyReport {
	t.Helper()
	lines := parseTBLines(tbXML(rajivTB))
	var groups []TallyLine
	for _, l := range lines {
		groups = append(groups, TallyLine{Name: l.Name, Dr: l.Dr, Cr: l.Cr})
	}
	groups, ok := attachChildren(groups, parseTBLines(rajivDetailed()))
	if !ok {
		t.Fatal("detailed lines did not attach")
	}
	o, c, okO, okC := parseStockFromPL(rajivPL)
	if !okO || !okC || !near149(o, 6224951.55) || !near149(c, 6411098.28) {
		t.Fatalf("stock from P&L: %v %v %v %v", o, c, okO, okC)
	}
	return buildTallyReport(groups, o, c, true)
}

// Galti 1: debit minus me aata hai - Capital Account Dr tha, Cr dikha.
func TestTBDebitIsNegativeInTallyExport(t *testing.T) {
	rows := parseTrialBalance(tbXML(rajivTB))
	got := map[string]TBRowOne{}
	for _, r := range rows {
		got[r.Name] = r
	}
	if r := got["Capital Account"]; !r.Dr || !near149(r.Amount, 564987) {
		t.Fatalf("Capital Account must be Dr 5,64,987.00 as in Tally, got %+v", r)
	}
	if r := got["Current Assets"]; !r.Dr || !near149(r.Amount, 15167199.49) {
		t.Fatalf("Current Assets net must be Dr 1,51,67,199.49 (not 1,75,37,429.49 Cr), got %+v", r)
	}
	if r := got["Investments"]; r.Dr || !near149(r.Amount, 929744) {
		t.Fatalf("Investments Cr 9,29,744: %+v", r)
	}
}

// Galti 2: export ke group ledger nahi hain.
func TestTBGroupSummaryIsNotLedgers(t *testing.T) {
	var names []string
	for _, g := range rajivTB {
		names = append(names, g[0].(string))
	}
	if !tbIsGroupSummary(names, nil) {
		t.Fatal("Tally's condensed Trial Balance must be seen as primary groups")
	}
	if tbIsGroupSummary([]string{"Shree Laxmi Cardmom Co.", "NISARG, Ahmedabad", "Cash"}, nil) {
		t.Fatal("party ledgers are not a group summary")
	}
	GROUP_PARENTS = map[string]string{"Sundry Debtors": "Current Assets"}
	defer func() { GROUP_PARENTS = map[string]string{} }()
	rows := dropGroupRows([]ledgerBal{{Name: "Current Assets"}, {Name: "Sundry Debtors"}, {Name: "NISARG, Ahmedabad"}})
	if len(rows) != 1 || rows[0].Name != "NISARG, Ahmedabad" {
		t.Fatalf("groups must be dropped from ledger balances: %+v", rows)
	}
}

func TestTallyTrialBalanceOrderAndTotals(t *testing.T) {
	r := rajivReport(t)
	want := []string{"Capital Account", "Loans (Liability)", "Current Liabilities", "Fixed Assets", "Investments", "Current Assets", "Sales Accounts", "Purchase Accounts", "Direct Expenses", "Indirect Expenses", "Profit & Loss A/c"}
	for i, g := range r.Groups {
		if g.Name != want[i] {
			t.Fatalf("Trial Balance order must be Tally's own: line %d is %q, want %q", i, g.Name, want[i])
		}
	}
	if !near149(r.TBDr, 26965487.30) || !near149(r.TBCr, 26965487.30) {
		t.Fatalf("Trial Balance totals: Dr %.2f Cr %.2f", r.TBDr, r.TBCr)
	}
	if len(r.Groups[2].Children) != 6 || r.Groups[2].Children[0].Name != "Duties & Taxes" {
		t.Fatalf("Current Liabilities must show its lines in Tally's order: %+v", r.Groups[2].Children)
	}
}

// Tally ka apna P&L: Gross Profit 14,68,530.38, Nett Profit 14,79,430.22.
func TestTallyProfitAndLoss(t *testing.T) {
	r := rajivReport(t)
	if !near149(r.GrossProfit, 1468530.38) {
		t.Fatalf("gross profit %.2f, Tally shows 14,68,530.38", r.GrossProfit)
	}
	if !near149(r.TradeTotal, 16534113.83) {
		t.Fatalf("trading total %.2f, Tally shows 1,65,34,113.83", r.TradeTotal)
	}
	if !near149(r.NetProfit, 1479430.22) {
		t.Fatalf("nett profit %.2f, Tally shows 14,79,430.22", r.NetProfit)
	}
	left := []string{"Opening Stock", "Purchase Accounts", "Direct Expenses", "Gross Profit c/o"}
	for i, x := range r.TradeLeft {
		if x.Name != left[i] {
			t.Fatalf("trading left side order: %+v", r.TradeLeft)
		}
	}
	right := []string{"Sales Accounts", "Closing Stock"}
	for i, x := range r.TradeRight {
		if x.Name != right[i] {
			t.Fatalf("trading right side order: %+v", r.TradeRight)
		}
	}
	if v, ok := sideAmt(r.PLRight, "Indirect Expenses"); !ok || !near149(v, 10899.84) {
		t.Fatalf("Indirect Expenses (credit in these books) sits on the right, as in Tally: %+v", r.PLRight)
	}
	if v, ok := sideAmt(r.PLLeft, "Nett Profit"); !ok || !near149(v, 1479430.22) {
		t.Fatalf("Nett Profit on the left: %+v", r.PLLeft)
	}
}

// Tally ka apna Balance Sheet, as at 12-Dec-26.
func TestTallyBalanceSheet(t *testing.T) {
	r := rajivReport(t)
	wantL := []struct {
		n string
		v float64
	}{{"Current Liabilities", 11525311.90}, {"Investments", 929744.00}, {"Profit & Loss A/c", 3967081.85}}
	wantA := []struct {
		n string
		v float64
	}{{"Capital Account", 564987.00}, {"Loans (Liability)", 340140.12}, {"Fixed Assets", 163664.41}, {"Current Assets", 15353346.22}}
	if len(r.Liabilities) != len(wantL) || len(r.Assets) != len(wantA) {
		t.Fatalf("sides: L %+v A %+v", r.Liabilities, r.Assets)
	}
	for i, w := range wantL {
		if r.Liabilities[i].Name != w.n || !near149(r.Liabilities[i].Amount, w.v) {
			t.Fatalf("liabilities line %d: got %s %.2f, Tally shows %s %.2f", i, r.Liabilities[i].Name, r.Liabilities[i].Amount, w.n, w.v)
		}
	}
	for i, w := range wantA {
		if r.Assets[i].Name != w.n || !near149(r.Assets[i].Amount, w.v) {
			t.Fatalf("assets line %d: got %s %.2f, Tally shows %s %.2f", i, r.Assets[i].Name, r.Assets[i].Amount, w.n, w.v)
		}
	}
	if !near149(r.LiabTotal, 16422137.75) || !near149(r.AssetTotal, 16422137.75) {
		t.Fatalf("both sides must be 1,64,22,137.75: %.2f / %.2f", r.LiabTotal, r.AssetTotal)
	}
	ca := r.Assets[3].Children
	if ca[0].Name != "Closing Stock" || !near149(ca[0].Amount, 6411098.28) {
		t.Fatalf("Current Assets must open with Closing Stock: %+v", ca)
	}
	if v, _ := sideAmt(ca, "Loans & Advances (Asset)"); !near149(v, -571701) {
		t.Fatalf("Loans & Advances shows (-)5,71,701.00 as in Tally, got %.2f", v)
	}
	if v, _ := sideAmt(ca, "Sundry Debtors"); !near149(v, 7491587) {
		t.Fatalf("Sundry Debtors 74,91,587.00, got %.2f", v)
	}
	if _, ok := sideAmt(ca, "Opening Stock"); ok {
		t.Fatal("Opening Stock belongs to the Trial Balance, not the Balance Sheet")
	}
	pl := r.Liabilities[2].Children
	if !near149(pl[0].Amount, 2487651.63) || !near149(pl[1].Amount, 1479430.22) {
		t.Fatalf("P&L A/c: Opening Balance 24,87,651.63 + Current Period 14,79,430.22: %+v", pl)
	}
	cl := r.Liabilities[0].Children
	if v, _ := sideAmt(cl, "GST Payable Account"); !near149(v, -96788.38) {
		t.Fatalf("GST Payable Account shows (-)96,788.38 under Current Liabilities, got %.2f", v)
	}
}

// Detailed export do level khol de to bachchon ka jod nahi milta - tab
// group sirf apna total dikhata hai, galat jod nahi.
func TestDetailedChildrenMustAddUp(t *testing.T) {
	groups := []TallyLine{{Name: "Current Liabilities", Dr: 0, Cr: 1000}}
	d := parseTBLines(tbXML([][3]interface{}{
		{"Current Liabilities", 0.0, 1000.0},
		{"Sundry Creditors", 0.0, 1000.0},
		{"A Party", 0.0, 600.0},
		{"B Party", 0.0, 400.0},
	}))
	g, ok := attachChildren(groups, d)
	if ok || len(g[0].Children) != 0 {
		t.Fatalf("children that do not add up must not be shown: %+v", g)
	}
}

func TestTallyReportRequests(t *testing.T) {
	CUR_COMPANY = "Spice House (New)"
	FROM_DATE, TO_DATE = "20260401", "20261212"
	for _, req := range []string{tbDetailedRequest(), plReportRequest()} {
		if err := validateTallyRequest(req); err != nil {
			t.Fatalf("request fails the pre-send check: %v", err)
		}
	}
	if !strings.Contains(tbDetailedRequest(), "<EXPLODEFLAG>Yes</EXPLODEFLAG>") {
		t.Fatal("detailed Trial Balance must ask for the exploded view")
	}
	if !strings.Contains(plReportRequest(), "<ID>Profit and Loss</ID>") {
		t.Fatal("P&L request id")
	}
}
