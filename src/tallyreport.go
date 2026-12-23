package main

// 1.149: Balance Sheet, Profit & Loss aur Trial Balance - Tally ki hi shakal.
//
// Rajiv ke 18 Dec ke screenshots se teen galtiyan pakdi gayin:
//
//  1. Tally ke Trial Balance export me DEBIT ka figure minus ke saath aata hai
//     (DSPCLDRAMTA -564987.00) aur credit plus ke saath. Parser "dr >= cr"
//     dekhta tha, isliye har debit group credit ban jaata tha: Capital Account
//     5,64,987 Dr ko Cr dikhaya, aur Current Assets ka Dr 1,63,52,314.49 aur
//     Cr 11,85,115 jod kar 1,75,37,429.49 Cr bana diya.
//  2. Wo export sirf upar ke (primary) group bhejta hai - Capital Account,
//     Loans (Liability), Current Liabilities ... Unhe ledger maan liya gaya,
//     isliye "Group not sent by Tally" ke neeche group aur party ek saath
//     mile, aur Profit & Loss khaali raha.
//  3. Order figure ke size se tha; Tally apna order rakhta hai.
//
// Ab: primary group ke figure Tally ke apne export order me, sahi Dr/Cr ke
// saath, aur unse Tally ka hi Trial Balance, Trading + Profit & Loss aur
// Balance Sheet banta hai. Har group apne balance ki taraf jaata hai - jaise
// Tally karta hai (Rajiv ki books me Capital Account Dr hai, to Tally use
// Assets ki taraf dikhata hai; yahan bhi wahi).
//
// Do extra request, dono ek-ek baar, koi retry nahi, fail ho to sirf note:
//   - Trial Balance "Detailed" (EXPLODEFLAG) - group ke andar ek level
//     (Duties & Taxes, Sundry Creditors, GST Payable Account ...).
//   - Profit and Loss export - sirf Opening Stock aur Closing Stock ke figure.

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

// TallyLine: report ki ek line. Dr/Cr gross (dono positive), jaisa Tally ke
// Trial Balance ke do column me hota hai.
type TallyLine struct {
	Name     string      `json:"name"`
	Dr       float64     `json:"dr"`
	Cr       float64     `json:"cr"`
	Kind     string      `json:"kind,omitempty"` // "bs", "trading", "pl", "plac"
	Children []TallyLine `json:"children,omitempty"`
}

func (l TallyLine) Net() float64 { return round2(l.Dr - l.Cr) } // + = Dr

// TallySide: Balance Sheet / P&L ki ek taraf ki line.
type TallySide struct {
	Name     string      `json:"name"`
	Amount   float64     `json:"amount"`
	Children []TallySide `json:"children,omitempty"`
	Italic   bool        `json:"italic,omitempty"` // c/o, b/f, Nett Profit
}

type TallyReport struct {
	OK           bool        `json:"ok"`
	Groups       []TallyLine `json:"groups"`
	Detailed     bool        `json:"detailed"`
	OpeningStock float64     `json:"opening_stock"`
	ClosingStock float64     `json:"closing_stock"`
	StockRead    bool        `json:"stock_read"`
	StockFrom    string      `json:"stock_from,omitempty"`
	TBDr         float64     `json:"tb_dr"`
	TBCr         float64     `json:"tb_cr"`
	// Trading + P&L, Tally ki horizontal shakal: left = Dr, right = Cr.
	TradeLeft   []TallySide `json:"trade_left"`
	TradeRight  []TallySide `json:"trade_right"`
	TradeTotal  float64     `json:"trade_total"`
	PLLeft      []TallySide `json:"pl_left"`
	PLRight     []TallySide `json:"pl_right"`
	PLTotal     float64     `json:"pl_total"`
	GrossProfit float64     `json:"gross_profit"` // - = gross loss
	NetProfit   float64     `json:"net_profit"`   // - = nett loss
	Liabilities []TallySide `json:"liabilities"`
	Assets      []TallySide `json:"assets"`
	LiabTotal   float64     `json:"liab_total"`
	AssetTotal  float64     `json:"asset_total"`
	Notes       []string    `json:"notes,omitempty"`
}

var (
	TALLY_REPORT TallyReport
	TB_RAW       string // condensed Trial Balance export, jaisa aaya
)

// Tally ke 28 reserved group me se primary wale, aur unka kaam.
var tallyPrimaryKind = map[string]string{
	"capital account": "bs", "loans (liability)": "bs", "current liabilities": "bs",
	"fixed assets": "bs", "investments": "bs", "current assets": "bs",
	"branch / divisions": "bs", "suspense a/c": "bs", "misc. expenses (asset)": "bs",
	"sales accounts": "trading", "purchase accounts": "trading",
	"direct incomes": "trading", "direct expenses": "trading",
	"indirect incomes": "pl", "indirect expenses": "pl",
	"profit & loss a/c": "plac",
}

// tallyAmt: "-564987.00", "5,64,987.00 Dr", "(-)96,788.38" - number, positive.
func tallyAmt(s string) float64 {
	t := strings.TrimSpace(s)
	if t == "" {
		return 0
	}
	t = strings.NewReplacer(",", "", "₹", "", "(-)", "-", " ", "").Replace(t)
	t = strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(t, "Dr"), "Cr"), "dr"), "cr")
	v := amtOf(t)
	return math.Abs(round2(v))
}

// tbLine: Trial Balance DSP export ki ek line (naam + dono column).
type tbLine struct {
	Name   string
	Dr, Cr float64
}

// parseTBLines: DSPACCNAME se agle DSPACCNAME tak ek line. Order wahi jo Tally
// ne bheja; naam dobara aaye to bhi line rehti hai (detailed export me ho
// sakta hai). Debit minus ke saath aaye ya plus, dono column positive.
func parseTBLines(xml string) []tbLine {
	var out []tbLine
	idx := []int{}
	low := xml
	for i := 0; ; {
		j := strings.Index(low[i:], "<DSPACCNAME>")
		if j < 0 {
			break
		}
		idx = append(idx, i+j)
		i += j + len("<DSPACCNAME>")
	}
	for k, a := range idx {
		end := len(xml)
		if k+1 < len(idx) {
			end = idx[k+1]
		}
		seg := xml[a:end]
		name := strings.TrimSpace(tagVal(seg, "DSPDISPNAME"))
		if name == "" {
			continue
		}
		dr := tallyAmt(tagVal(seg, "DSPCLDRAMTA"))
		cr := tallyAmt(tagVal(seg, "DSPCLCRAMTA"))
		if dr == 0 && cr == 0 {
			dr = tallyAmt(tagVal(seg, "DSPCLDRAMT"))
			cr = tallyAmt(tagVal(seg, "DSPCLCRAMT"))
		}
		out = append(out, tbLine{Name: name, Dr: dr, Cr: cr})
	}
	return out
}

// isTallyGroupName: ye naam group hai, ledger nahi - Tally ka reserved
// primary group, ya Tally ki group list me aaya naam.
func isTallyGroupName(name string, groupParents map[string]string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	if _, ok := tallyPrimaryKind[n]; ok {
		return true
	}
	for g := range groupParents {
		if strings.EqualFold(strings.TrimSpace(g), n) {
			return true
		}
	}
	return false
}

// tbIsGroupSummary: export ki zyada-tar lines group hain - to ye ledger list
// nahi, Tally ka condensed Trial Balance hai.
func tbIsGroupSummary(names []string, groupParents map[string]string) bool {
	if len(names) == 0 {
		return false
	}
	g := 0
	for _, n := range names {
		if isTallyGroupName(n, groupParents) {
			g++
		}
	}
	return g*2 >= len(names)
}

// primaryKind: group kis report me jaata hai. Apna banaya primary group
// (jo reserved list me nahi) Balance Sheet me - nature Tally ne nahi bheja.
func primaryKind(name string) string {
	if k, ok := tallyPrimaryKind[strings.ToLower(strings.TrimSpace(name))]; ok {
		return k
	}
	return "bs"
}

// attachChildren: detailed export se har primary group ke neeche ki lines.
// Sirf tab rakhte hain jab bachchon ka jod group ke figure se milta hai -
// warna (do level khul gaye, ya kuch chhoot gaya) group bina bachchon ke.
func attachChildren(groups []TallyLine, detailed []tbLine) ([]TallyLine, bool) {
	if len(detailed) == 0 {
		return groups, false
	}
	pos := map[string]int{}
	for i, g := range groups {
		pos[strings.ToLower(g.Name)] = i
	}
	kids := make([][]TallyLine, len(groups))
	cur := -1
	for _, l := range detailed {
		if i, ok := pos[strings.ToLower(l.Name)]; ok {
			cur = i
			continue
		}
		if cur < 0 || (l.Dr == 0 && l.Cr == 0) {
			continue
		}
		kids[cur] = append(kids[cur], TallyLine{Name: l.Name, Dr: l.Dr, Cr: l.Cr})
	}
	any := false
	for i := range groups {
		if len(kids[i]) == 0 {
			continue
		}
		var dr, cr float64
		for _, c := range kids[i] {
			dr += c.Dr
			cr += c.Cr
		}
		// Tally group ke dono column bachchon ke jod hote hain; net milna
		// kaafi hai (kuch versions group line par sirf net dikhate hain).
		if math.Abs(round2(dr-cr)-groups[i].Net()) <= 1 {
			groups[i].Children = kids[i]
			any = true
		}
	}
	return groups, any
}

// readReportNow: 1.321. Report screen se seedha Tally se report padhna, sync ka
// intezaar kiye bina. Pehle report sirf sync ke andar banti thi (TALLY_REPORT),
// isliye jis PC ne sync nahi kiya - ya jiska sync stock padhne se pehle ruk gaya -
// uski Balance Sheet aur P&L me Closing Stock hi nahi aata tha, jabki Tally khud
// wo report dikha raha hota tha.
func readReportNow() (TallyReport, error) {
	if isOffline() {
		return TallyReport{}, fmt.Errorf("this copy is offline, so Tally cannot be read from here")
	}
	// Group list sync me nahi aayi to abhi padh lo - warna Trial Balance ko
	// group summary pehchana hi nahi jaata.
	if len(GROUP_PARENTS) == 0 {
		if g, n, note := readLedgerParentsOnce(); n > 0 {
			for k, v := range g {
				GROUP_PARENTS[k] = v
			}
		} else if note != "" {
			logSync("Reports: group list not read before the live report - " + note)
		}
	}
	resp, err := tallyPostQuiet(trialBalanceRequest(), "text/xml", 2*time.Minute)
	if err != nil {
		return TallyReport{}, fmt.Errorf("Tally did not answer the Trial Balance: %s", firstChars(err.Error(), 140))
	}
	if strings.TrimSpace(resp) == "" {
		return TallyReport{}, fmt.Errorf("Tally sent an empty Trial Balance")
	}
	if reportLooksRefused(resp) {
		return TallyReport{}, fmt.Errorf("Tally refused the Trial Balance: %s", firstChars(strings.Join(strings.Fields(stripTags(resp)), " "), 160))
	}
	TB_RAW = resp
	rep := readTallyReport(GROUP_PARENTS)
	TALLY_REPORT = rep
	if !rep.OK {
		msg := "Tally's Trial Balance did not come as a group summary, so the report cannot be laid out"
		if len(rep.Notes) > 0 {
			msg = rep.Notes[0]
		}
		return rep, fmt.Errorf("%s", msg)
	}
	return rep, nil
}

// buildTallyReport: primary groups (Tally order) + stock -> teeno report.
func buildTallyReport(groups []TallyLine, openStock, closeStock float64, stockRead bool) TallyReport {
	// 1.172: report ki lines ka sign bhi book se poocha jaata hai (signs.go).
	if flipped, note := flipTallyLines(groups); flipped {
		TALLY_SIGN_NOTE = note
		logSync(note)
	}
	rep := TallyReport{OK: len(groups) > 0, Groups: groups, OpeningStock: openStock, ClosingStock: closeStock, StockRead: stockRead}
	for i := range rep.Groups {
		rep.Groups[i].Kind = primaryKind(rep.Groups[i].Name)
		rep.TBDr += rep.Groups[i].Dr
		rep.TBCr += rep.Groups[i].Cr
	}
	rep.TBDr, rep.TBCr = round2(rep.TBDr), round2(rep.TBCr)

	kidsOn := func(g TallyLine, groupDr bool) []TallySide {
		var out []TallySide
		for _, c := range g.Children {
			v := c.Net()
			if !groupDr {
				v = -v
			}
			out = append(out, TallySide{Name: c.Name, Amount: round2(v)})
		}
		return out
	}

	// ---- Trading ----
	tl := []TallySide{}
	tr := []TallySide{}
	if openStock != 0 {
		tl = append(tl, TallySide{Name: "Opening Stock", Amount: openStock})
	}
	var tradeDr, tradeCr float64 = openStock, 0
	for _, g := range rep.Groups {
		if g.Kind != "trading" {
			continue
		}
		n := g.Net()
		if n > 0 {
			tl = append(tl, TallySide{Name: g.Name, Amount: n, Children: kidsOn(g, true)})
			tradeDr += n
		} else if n < 0 {
			tr = append(tr, TallySide{Name: g.Name, Amount: -n, Children: kidsOn(g, false)})
			tradeCr += -n
		}
	}
	if closeStock != 0 {
		tr = append(tr, TallySide{Name: "Closing Stock", Amount: closeStock})
		tradeCr += closeStock
	}
	gp := round2(tradeCr - tradeDr)
	rep.GrossProfit = gp
	if gp >= 0 {
		tl = append(tl, TallySide{Name: "Gross Profit c/o", Amount: gp, Italic: true})
		rep.TradeTotal = round2(tradeCr)
	} else {
		tr = append(tr, TallySide{Name: "Gross Loss c/o", Amount: -gp, Italic: true})
		rep.TradeTotal = round2(tradeDr)
	}
	rep.TradeLeft, rep.TradeRight = tl, tr

	// ---- Profit & Loss ----
	pl := []TallySide{}
	pr := []TallySide{}
	var plDr, plCr float64
	if gp >= 0 {
		pr = append(pr, TallySide{Name: "Gross Profit b/f", Amount: gp, Italic: true})
		plCr += gp
	} else {
		pl = append(pl, TallySide{Name: "Gross Loss b/f", Amount: -gp, Italic: true})
		plDr += -gp
	}
	for _, g := range rep.Groups {
		if g.Kind != "pl" {
			continue
		}
		n := g.Net()
		if n > 0 {
			pl = append(pl, TallySide{Name: g.Name, Amount: n, Children: kidsOn(g, true)})
			plDr += n
		} else if n < 0 {
			pr = append(pr, TallySide{Name: g.Name, Amount: -n, Children: kidsOn(g, false)})
			plCr += -n
		}
	}
	np := round2(plCr - plDr)
	rep.NetProfit = np
	if np >= 0 {
		pl = append(pl, TallySide{Name: "Nett Profit", Amount: np, Italic: true})
		rep.PLTotal = round2(plCr)
	} else {
		pr = append(pr, TallySide{Name: "Nett Loss", Amount: -np, Italic: true})
		rep.PLTotal = round2(plDr)
	}
	rep.PLLeft, rep.PLRight = pl, pr

	// ---- Balance Sheet ----
	var liab, assets []TallySide
	for _, g := range rep.Groups {
		switch g.Kind {
		case "bs":
			n := g.Net()
			children := g.Children
			isCA := strings.EqualFold(g.Name, "Current Assets") && (openStock != 0 || closeStock != 0)
			if isCA {
				// Trial Balance me Opening Stock hota hai; Balance Sheet me
				// uski jagah Closing Stock (Tally bhi yahi karta hai).
				n = round2(n - openStock + closeStock)
				children = nil
				if closeStock != 0 && len(g.Children) > 0 {
					children = append(children, TallyLine{Name: "Closing Stock", Dr: closeStock})
				}
				for _, c := range g.Children {
					if !strings.EqualFold(c.Name, "Opening Stock") {
						children = append(children, c)
					}
				}
			}
			kids := kidsOn(TallyLine{Children: children}, n >= 0)
			if n > 0 {
				assets = append(assets, TallySide{Name: g.Name, Amount: n, Children: kids})
			} else if n < 0 {
				liab = append(liab, TallySide{Name: g.Name, Amount: -n, Children: kids})
			}
		case "plac":
			// Profit & Loss A/c: pichla (opening) + is period ka.
			open := -g.Net() // + = credit = pichla profit
			tot := round2(open + np)
			kids := []TallySide{{Name: "Opening Balance", Amount: open}, {Name: "Current Period", Amount: np}}
			if tot >= 0 {
				liab = append(liab, TallySide{Name: g.Name, Amount: tot, Children: kids})
			} else {
				for i := range kids {
					kids[i].Amount = -kids[i].Amount
				}
				assets = append(assets, TallySide{Name: g.Name, Amount: -tot, Children: kids})
			}
		}
	}
	hasPLAc := false
	for _, g := range rep.Groups {
		if g.Kind == "plac" {
			hasPLAc = true
		}
	}
	if !hasPLAc && np != 0 {
		// Pichla P&L balance nahi tha - sirf is period ka.
		if np > 0 {
			liab = append(liab, TallySide{Name: "Profit & Loss A/c", Amount: np, Children: []TallySide{{Name: "Current Period", Amount: np}}})
		} else {
			assets = append(assets, TallySide{Name: "Profit & Loss A/c", Amount: -np, Children: []TallySide{{Name: "Current Period", Amount: -np}}})
		}
	}
	for _, x := range liab {
		rep.LiabTotal += x.Amount
	}
	for _, x := range assets {
		rep.AssetTotal += x.Amount
	}
	rep.LiabTotal, rep.AssetTotal = round2(rep.LiabTotal), round2(rep.AssetTotal)
	if liab == nil {
		liab = []TallySide{}
	}
	if assets == nil {
		assets = []TallySide{}
	}
	rep.Liabilities, rep.Assets = liab, assets
	return rep
}

// ---- Tally requests ----

func tbDetailedRequest() string {
	sv := strings.Replace(reportSVBlock(), "</STATICVARIABLES>", "<EXPLODEFLAG>Yes</EXPLODEFLAG></STATICVARIABLES>", 1)
	return `<?xml version="1.0" encoding="utf-8"?><ENVELOPE><HEADER><VERSION>1</VERSION><TALLYREQUEST>Export</TALLYREQUEST><TYPE>Data</TYPE><ID>Trial Balance</ID></HEADER><BODY><DESC>` + sv + `</DESC></BODY></ENVELOPE>`
}

func plReportRequest() string {
	return `<?xml version="1.0" encoding="utf-8"?><ENVELOPE><HEADER><VERSION>1</VERSION><TALLYREQUEST>Export</TALLYREQUEST><TYPE>Data</TYPE><ID>Profit and Loss</ID></HEADER><BODY><DESC>` + reportSVBlock() + `</DESC></BODY></ENVELOPE>`
}

var reAnyAmt = regexp.MustCompile(`(?is)<([A-Z]*AMT[A-Z]*)>\s*([^<]*?)\s*</([A-Z]*AMT[A-Z]*)>`)

// parseStockFromPL: Profit and Loss export me "Opening Stock" aur "Closing
// Stock" ki line ke baad ka pehla figure.
func parseStockFromPL(xml string) (open, close float64, okOpen, okClose bool) {
	parts := strings.Split(xml, "<DSPACCNAME>")
	for _, p := range parts[1:] {
		name := strings.ToLower(strings.TrimSpace(tagVal(p, "DSPDISPNAME")))
		// 1.321: Tally ka P&L "Less: Closing Stock" / "Add: ..." likhta hai.
		name = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(name, "less:"), "add:"))
		if name != "opening stock" && name != "closing stock" {
			continue
		}
		for _, m := range reAnyAmt.FindAllStringSubmatch(p, -1) {
			if strings.TrimSpace(m[2]) == "" {
				continue
			}
			v := tallyAmt(m[2])
			if name == "opening stock" && !okOpen {
				open, okOpen = v, true
			}
			if name == "closing stock" && !okClose {
				close, okClose = v, true
			}
			break
		}
	}
	return
}

func reportLooksRefused(resp string) bool {
	low := strings.ToLower(resp)
	return strings.TrimSpace(resp) == "" || strings.Contains(low, "unknown request") || strings.Contains(low, "could not find") || strings.Contains(low, "no such")
}

// readTallyReport: sync ke andar ek baar. Condensed Trial Balance (jo pehle
// hi aa chuka, TB_RAW) se primary groups; detailed aur P&L ek-ek koshish.
func readTallyReport(groupParents map[string]string) TallyReport {
	lines := parseTBLines(TB_RAW)
	names := make([]string, 0, len(lines))
	for _, l := range lines {
		names = append(names, l.Name)
	}
	if !tbIsGroupSummary(names, groupParents) {
		return TallyReport{Notes: []string{"Tally's Trial Balance export did not come as a group summary, so the reports are built from the ledger balances."}}
	}
	var groups []TallyLine
	for _, l := range lines {
		if l.Dr == 0 && l.Cr == 0 {
			continue
		}
		groups = append(groups, TallyLine{Name: l.Name, Dr: l.Dr, Cr: l.Cr})
	}
	var notes []string
	detailed := false
	if !isOffline() {
		t0 := time.Now()
		resp, err := tallyPostQuiet(tbDetailedRequest(), "text/xml", 2*time.Minute)
		switch {
		case err != nil:
			notes = append(notes, "Tally did not answer the detailed Trial Balance ("+firstChars(err.Error(), 80)+"), so each group shows its total only.")
		case reportLooksRefused(resp):
			notes = append(notes, "Tally refused the detailed Trial Balance, so each group shows its total only.")
		default:
			groups, detailed = attachChildren(groups, parseTBLines(resp))
			logSync("Reports: detailed Trial Balance read in " + time.Since(t0).Round(100*time.Millisecond).String())
		}
	}
	// Stock: pehle Tally ka apna P&L, warna detailed TB ki Opening Stock line.
	var open, close float64
	stockRead := false
	from := ""
	if !isOffline() {
		resp, err := tallyPostQuiet(plReportRequest(), "text/xml", 2*time.Minute)
		if err == nil && !reportLooksRefused(resp) {
			o, c, okO, okC := parseStockFromPL(resp)
			if okO && !okC {
				notes = append(notes, "Tally's Profit & Loss export gave no Closing Stock line, so closing stock is not included here.")
			}
			if okO || okC {
				open, close, stockRead, from = o, c, true, "Tally's own Profit & Loss"
			}
		}
	}
	if !stockRead {
		for _, g := range groups {
			for _, c := range g.Children {
				if strings.EqualFold(c.Name, "Opening Stock") {
					open = c.Net()
					from = "the Trial Balance (opening stock only)"
				}
			}
		}
		notes = append(notes, "Tally's Profit & Loss export did not give the closing stock, so the gross profit and Current Assets here do not include it - Tally's own screen will differ by the closing stock.")
	}
	rep := buildTallyReport(groups, open, close, stockRead)
	rep.Detailed = detailed
	rep.StockFrom = from
	rep.Notes = append(rep.Notes, notes...)
	return rep
}

// TALLY_SIGN_NOTE: report layout ka sign palta gaya to uski wajah (log/screen).
var TALLY_SIGN_NOTE string
