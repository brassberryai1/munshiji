package main

// balances.go - ledger closing balances ka raasta.
//
// Jo baat Day Book par saabit hui thi: Rajiv ke TallyPrime par report-name wali
// request ("Could not find Report") nahi chalti, par TYPE=Data + ID=<Tally ka
// apna report id> + SVCURRENTDATE/SVTODATE chalti hai. To balances bhi usi
// shape me maange jaate hain, report ke naam se nahi.
//
// Ek waqt me ek hi request jaati hai (Tally ek saath ek hi sambhalta hai),
// aur jo pehli shape asli closing balance de de, wahi use hoti hai. Kuch bhi
// answer na kare to kuch bhi nahi dikhaya jaata - vouchers ka jod balance
// banakar nahi dikhaya jaata.

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// BALANCE_SOURCE: kis Tally request se balances aaye (khaali = kuch nahi aaya).
// BALANCE_PROBE: is sync me balances ka kya hua - "answered", "none",
// "skipped" (quick sync), ya "offline" (Tally jawab nahi de raha).
var BALANCE_SOURCE, BALANCE_PROBE string

// 1.172: closing balance ka sign kis taraf ka tha - aur agar ulta tha to wo
// ek hi jagah palta gaya (signs.go). Ye do cheezein log aur screen ke liye
// hain: koi chhupata nahi ki data ko theek kiya gaya.
var BALANCE_SIGN_FIXED bool
var BALANCE_SIGN_NOTE string

// BAL_DIAG: is sync me balance ke liye kya bheja gaya aur Tally ne kya
// lautaya - poora request aur jawab ka shuru, taaki Rajiv ko kuch batane ki
// zaroorat na pade. Data file me save hota hai.
var BAL_DIAG []map[string]interface{}

// LAST_REQ: sabse aakhir me Tally ko bheja gaya request, jaisa bheja gaya.
var LAST_REQ string

func balDiagReset() { BAL_DIAG = nil }

func balDiagAdd(name, req, resp, errStr string, rows int, took string) {
	head := resp
	if len(head) > 6000 {
		head = head[:6000] + "\n... (response was " + fmt.Sprintf("%d", len(resp)) + " bytes, showing the first 6000)"
	}
	BAL_DIAG = append(BAL_DIAG, map[string]interface{}{
		"request_name": name,
		"request":      req,
		"response":     head,
		"bytes":        len(resp),
		"error":        errStr,
		"ledgers":      rows,
		"took":         took,
		"at":           time.Now().Format("2006-01-02 15:04:05"),
	})
	if len(BAL_DIAG) > 6 {
		BAL_DIAG = BAL_DIAG[len(BAL_DIAG)-6:]
	}
}

// balPlain: screen par Tally ke apne naam.
func balPlain(id string) string {
	switch id {
	case "TrialBalance":
		return "Trial Balance"
	case "GroupSummary":
		return "Group Summary"
	case "BalanceSheet":
		return "Balance Sheet"
	}
	return id
}

func balTriedWords() string {
	return "Trial Balance, Group Summary, Balance Sheet and List of Ledgers"
}

type ledgerBal struct {
	Name    string
	Group   string
	Balance float64
	Dr      bool
	// 1.204: Tally ka apna opening, jab wo bheje. Khaali = Tally ne nahi bheja.
	Opening string
}

// dataIDRequest: Day Book wala hi shape, sirf ID badla hua.
func dataIDRequest(id string) string {
	sv := "<STATICVARIABLES><SVEXPORTFORMAT>$$SysName:XML</SVEXPORTFORMAT>"
	if CUR_COMPANY != "" {
		sv += "<SVCURRENTCOMPANY>" + xesc(CUR_COMPANY) + "</SVCURRENTCOMPANY>"
	}
	to := TO_DATE
	if to == "" {
		to = FROM_DATE
	}
	if to != "" {
		d := xesc(tallyDate(to))
		sv += `<SVCURRENTDATE TYPE="Date">` + d + `</SVCURRENTDATE>`
		sv += `<SVFROMDATE TYPE="Date">` + xesc(tallyDate(FROM_DATE)) + `</SVFROMDATE>`
		sv += `<SVTODATE TYPE="Date">` + d + `</SVTODATE>`
	}
	sv += "</STATICVARIABLES>"
	return fmt.Sprintf(`<ENVELOPE>
<HEADER><VERSION>1</VERSION><TALLYREQUEST>Export</TALLYREQUEST><TYPE>Data</TYPE><ID>%s</ID></HEADER>
<BODY><DESC>%s</DESC></BODY>
</ENVELOPE>`, xesc(id), sv)
}

// balanceShapes: kram me - jo Day Book ke sabse kareeb hai pehle.
func balanceShapes() []struct {
	Name string
	XML  string
} {
	return []struct {
		Name string
		XML  string
	}{
		{"TrialBalance", dataIDRequest("TrialBalance")},
		{"GroupSummary", dataIDRequest("GroupSummary")},
		{"BalanceSheet", dataIDRequest("BalanceSheet")},
		{"List of Ledgers", builtinColl("List of Ledgers")},
	}
}

func numOf(s string) (float64, bool) {
	t := strings.TrimSpace(s)
	if t == "" {
		return 0, false
	}
	v := num(t)
	if v == 0 && !strings.ContainsAny(t, "0123456789") {
		return 0, false
	}
	return v, true
}

// parseLedgerBalances: do tarah ke jawab sambhalta hai -
//  1. <LEDGER NAME=".."><PARENT>..</PARENT><CLOSINGBALANCE>..</CLOSINGBALANCE></LEDGER>
//  2. report ki DSP lines: <DSPACCNAME><DSPDISPNAME>..</DSPDISPNAME></DSPACCNAME>
//     aur <DSPCLAMTA><DSPCLAMT>..</DSPCLAMT></DSPCLAMTA> (Dr/Cr saath me)
func parseLedgerBalances(xml string) []ledgerBal {
	var out []ledgerBal
	seen := map[string]bool{}
	// 1.230: opening bhi isi block se - pehle sirf closing padhi jaati thi aur
	// struct ka Opening khaali rehta tha, isliye opening kisi screen tak
	// pahunch hi nahi sakti thi.
	add := func(name, group, opening string, amount float64, dr bool) {
		name = strings.TrimSpace(unescapeXML(name))
		group = strings.TrimSpace(unescapeXML(group))
		if name == "" || seen[strings.ToLower(name)] {
			return
		}
		seen[strings.ToLower(name)] = true
		out = append(out, ledgerBal{Name: name, Group: strings.TrimSpace(group), Balance: amount, Dr: dr, Opening: strings.TrimSpace(unescapeXML(opening))})
	}

	// (1) LEDGER blocks
	for _, blk := range tagBlocks(xml, "LEDGER") {
		name := attrVal(blk, "NAME")
		if name == "" {
			name = tagVal(blk, "NAME")
		}
		if name == "" {
			continue
		}
		group := tagVal(blk, "PARENT")
		cb := tagVal(blk, "CLOSINGBALANCE")
		ob := tagVal(blk, "OPENINGBALANCE")
		if strings.TrimSpace(ob) == "" {
			ob = tagVal(blk, "OPENINGBAL")
		}
		if amt, ok := numOf(cb); ok {
			add(name, group, ob, amt, sideOfAmount(cb, amt))
		}
	}
	if len(out) > 0 {
		return out
	}

	// (2) DSP report lines. Do shakl aati hain: naam aur amount ek hi
	// DSPACCINFO block me, ya alag DSPACCNAME / DSPCLAMTA blocks me.
	amts := dspAmounts(xml)
	if infos := tagBlocks(xml, "DSPACCINFO"); len(infos) > 0 {
		for i, blk := range infos {
			n := tagVal(blk, "DSPDISPNAME")
			if n == "" {
				continue
			}
			if a := tagVal(blk, "DSPCLAMT"); a != "" {
				if v, ok := numOf(a); ok {
					add(n, "", "", v, sideOfAmount(a, v))
					continue
				}
			}
			if i < len(amts) && amts[i].ok {
				add(n, "", "", amts[i].v, amts[i].dr)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	names := dspNames(xml)
	for i := 0; i < len(names) && i < len(amts); i++ {
		if amts[i].ok {
			add(names[i], "", "", amts[i].v, amts[i].dr)
		}
	}
	return out
}

type dspAmt struct {
	v  float64
	dr bool
	ok bool
}

func dspNames(xml string) []string {
	var out []string
	for _, blk := range tagBlocks(xml, "DSPACCNAME") {
		n := tagVal(blk, "DSPDISPNAME")
		if n == "" {
			n = tagVal(blk, "DSPACCNAME")
		}
		out = append(out, unescapeXML(n))
	}
	return out
}

// sideOfAmount: Tally ke DSP jawab me taraf do tarah se batayi jaati hai -
// kabhi "Cr" shabd se, kabhi sirf nishaan se (credit negative). 1.143: pehle
// sirf shabd dekha jaata tha, isliye bina shabd wala -1600000.00 "Dr" ban
// jaata tha aur creditor Balance Sheet par asset dikhta tha.
func sideOfAmount(raw string, v float64) bool {
	low := strings.ToLower(raw)
	if strings.Contains(low, "cr") {
		return false
	}
	if strings.Contains(low, "dr") {
		return true
	}
	return v >= 0
}

func dspAmounts(xml string) []dspAmt {
	var out []dspAmt
	for _, blk := range tagBlocks(xml, "DSPCLAMTA") {
		raw := tagVal(blk, "DSPCLAMT")
		if raw == "" {
			raw = strings.TrimSpace(stripTags(blk))
		}
		v, ok := numOf(raw)
		out = append(out, dspAmt{v: v, dr: sideOfAmount(raw, v), ok: ok})
	}
	return out
}

// tagBlocks: <TAG ...> ... </TAG> ke andar ka hissa, sabhi blocks.
func tagBlocks(xml, tag string) []string {
	var out []string
	open := "<" + tag
	closeTag := "</" + tag + ">"
	i := 0
	for {
		a := strings.Index(xml[i:], open)
		if a < 0 {
			break
		}
		a += i
		// tag ke naam ka aage ka hissa letter na ho (LEDGER vs LEDGERS)
		after := a + len(open)
		if after < len(xml) {
			c := xml[after]
			if c != '>' && c != ' ' && c != '\n' && c != '\r' && c != '\t' && c != '/' {
				i = after
				continue
			}
		}
		gt := strings.Index(xml[a:], ">")
		if gt < 0 {
			break
		}
		start := a + gt + 1
		if strings.HasSuffix(xml[a:a+gt], "/") { // self closing
			i = start
			continue
		}
		e := strings.Index(xml[start:], closeTag)
		if e < 0 {
			break
		}
		out = append(out, xml[a:start+e+len(closeTag)])
		i = start + e + len(closeTag)
	}
	return out
}

func attrVal(blk, name string) string {
	low := strings.ToLower(blk)
	key := strings.ToLower(name) + "=\""
	i := strings.Index(low, key)
	if i < 0 {
		return ""
	}
	rest := blk[i+len(key):]
	j := strings.Index(rest, "\"")
	if j < 0 {
		return ""
	}
	return rest[:j]
}

func stripTags(s string) string {
	var b strings.Builder
	depth := 0
	for _, r := range s {
		switch r {
		case '<':
			depth++
		case '>':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

// probeBalances: ek-ek karke shapes, pehli jo asli balance de wahi.
// Har koshish log me ek line ke saath jaati hai, taaki Rajiv ki machine par
// kaunsi shape chali, wahi dikhe.
// tallyPostQuiet: balance ke liye ek request, jo fail hone par app ko
// "Tally band hai" nahi maanti. Balance ek extra sawaal hai - uske jawab na
// aane se sync ya check strip kharab nahi honi chahiye.
func tallyPostQuiet(body, ct string, wait time.Duration) (string, error) {
	tallyMu.Lock()
	defer tallyMu.Unlock()
	if err := validateTallyRequest(body); err != nil {
		return "", err
	}
	cli := &http.Client{Timeout: wait}
	resp, err := cli.Post(fmt.Sprintf("http://%s:%d", HOST, PORT), ct, strings.NewReader(body))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	return decodeTallyBody(b), nil
}

type balState struct {
	Working string `json:"working"` // jo shape chali (khaali = abhi tak koi nahi)
	Probed  string `json:"probed"`  // kis sync me poora try hua (full/incremental)
}

func balStatePath() string {
	return filepath.Join(BASE_DIR, PRIVATE_DIR, "balance-shape.json")
}

func loadBalState() balState {
	var st balState
	if b, err := os.ReadFile(balStatePath()); err == nil {
		json.Unmarshal(b, &st)
	}
	return st
}

func saveBalState(st balState) {
	os.MkdirAll(filepath.Join(BASE_DIR, PRIVATE_DIR), 0755)
	if b, err := json.MarshalIndent(st, "", "  "); err == nil {
		os.WriteFile(balStatePath(), b, 0600)
	}
}

// LEDGER_OPENINGS: Tally ke apne opening, naam ke chhote roop par. 1.205:
// sawaal wahi ek shakal, jawab jahan bhi mile - dump hamesha.
var LEDGER_OPENINGS = map[string]string{}

// 1.224: ledger ki Tally pehchaan (MasterID) - naam se zyada bharosa isi par.
var LEDGER_IDS = map[string]string{}

// 1.227: har ledger ka closing aur uske opening ka source.
var LEDGER_CLOSINGS = map[string]string{}
var LEDGER_SRC = map[string]string{}

// 1.219: naam ka ek hi roop - chhote akshar, ek se zyada space ek, shuru ka
// "M/s" hata, aakhir ke space/dot hata. Isi roop par opening milti hai, taaki
// sirf spacing ke farak se opening chhup na jaye.
func openingKey(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = strings.Join(strings.Fields(s), " ")
	s = strings.TrimSpace(strings.TrimPrefix(s, "m/s"))
	s = strings.TrimRight(s, ". ")
	return s
}

// 1.219: agar is sync me Tally ne opening nahi di, purani copy bachi rahe -
// achhi copy ko found=false se kabhi nahi badalte.
var OPENINGS_CARRIED = 0

// 1.228: ek ledger ka opening do jagah se aa sakta hai - uske apne row ke
// "openingbalance" field se, ya opening wali alag read se (jo naam ke ek hi
// roop par rakhi jaati hai). Dono jagah na mile to opening bheja hi nahi gaya
// - aur wo baat screen par likhni chahiye, 0 dikhana galat hai.
func openingForRow(r map[string]string) (string, bool) {
	if t := strings.TrimSpace(pick(r, "openingbalance", "opening_balance", "openingbal")); t != "" {
		return t, true
	}
	if k := openingKey(pick(r, "name", "ledgername")); k != "" {
		if t, ok := LEDGER_OPENINGS[k]; ok && strings.TrimSpace(t) != "" {
			return strings.TrimSpace(t), true
		}
	}
	return "", false
}

// fetchLedgerOpenings: opening naam se maango (TDL FETCH, phir NATIVEMETHOD),
// jawab debug folder me dump karo, aur jo mile wo map me rakho. Return: kitne.
// parseLedgerReply: jawab se naam, opening, closing aur MasterID.
func parseLedgerReply(resp string) (open, close map[string]string, ids map[string]string) {
	open, close, ids = map[string]string{}, map[string]string{}, map[string]string{}
	c2, _ := sanitizeXML(resp)
	for _, blk := range tagBlocks(c2, "LEDGER") {
		n := strings.TrimSpace(unescapeXML(attrVal(blk, "NAME")))
		if n == "" {
			n = strings.TrimSpace(unescapeXML(tagVal(blk, "NAME")))
		}
		if n == "" {
			continue
		}
		k := openingKey(n)
		LEDGER_DISPLAY_NAME[k] = n
		// 1.228: kuch Tally build field ko OPENINGBAL kehte hain. Doosre
		// parser me ye pehle se chalta tha; isi raaste me nahi, aur opening
		// isi raaste se aati hai.
		if ob := strings.TrimSpace(unescapeXML(tagVal(blk, "OPENINGBALANCE"))); ob != "" {
			open[k] = ob
		} else if ob := strings.TrimSpace(unescapeXML(tagVal(blk, "OPENINGBAL"))); ob != "" {
			open[k] = ob
		}
		if cb := strings.TrimSpace(unescapeXML(tagVal(blk, "CLOSINGBALANCE"))); cb != "" {
			close[k] = cb
		}
		if mid := strings.TrimSpace(unescapeXML(tagVal(blk, "MASTERID"))); mid != "" {
			ids[k] = mid
		}
	}
	return
}

// fetchLedgerOpenings: 1.227 - do pass.
//
//	Pass A: bina date (ledger master ka books-beginning opening).
//	Pass B: period ki date ke saath (period opening aur closing).
//
// Period opening mile to wahi, warna master wali - aur har ledger ke saath
// likha jaata hai ki figure kahan se aaya. Kuch bhi ulta nahi palta jaata:
// side Tally ke apne "Dr"/"Cr" suffix se, warna ISDEEMEDPOSITIVE se, warna
// "side not sent".
// OPENING_ATTEMPTS: har opening read ne kya kaha - screen isi ko apne shabdon
// me likhti hai, taaki "no opening" ka matlab pata chale.
var OPENING_ATTEMPTS []string

func fetchLedgerOpenings() int {
	OPENING_ATTEMPTS = nil
	LEDGER_OPENINGS = map[string]string{}
	LEDGER_IDS = map[string]string{}
	LEDGER_CLOSINGS = map[string]string{}
	LEDGER_SRC = map[string]string{}

	ask := func(label, req string) (map[string]string, map[string]string, map[string]string, bool) {
		r2, e2 := tallyPostQuiet(req, "text/xml; charset=utf-8", 25*time.Second)
		if e2 != nil || strings.TrimSpace(r2) == "" {
			if e2 != nil {
				logSync("Openings: " + label + " - no answer (" + firstChars(e2.Error(), 100) + ")")
				OPENING_ATTEMPTS = append(OPENING_ATTEMPTS, label+" did not answer ("+firstChars(e2.Error(), 60)+")")
			} else {
				logSync("Openings: " + label + " - empty answer")
				OPENING_ATTEMPTS = append(OPENING_ATTEMPTS, label+" answered with nothing")
			}
			return nil, nil, nil, false
		}
		o, c, i := parseLedgerReply(r2)
		if len(o) == 0 && len(c) == 0 {
			if n := parseLedgerJSONOpenings(r2); n > 0 {
				o = map[string]string{}
				for k, v := range LEDGER_OPENINGS {
					o[k] = v
				}
				for k, v := range LEDGER_IDS {
					i[k] = v
				}
			}
		}
		logSync(fmt.Sprintf("Openings: %s - %d ledgers with an opening, %d with a closing", label, len(o), len(c)))
		return o, c, i, true
	}

	// Pass A - master opening, koi date nahi.
	masterOpen, _, masterIDs, masterOK := ask("master opening (no dates)", ledgerNoDateRequest())

	// Pass B - period opening/closing, date ke saath.
	periodOpen, periodClose, periodIDs, periodOK := ask("period opening and closing (with dates)",
		collExportDoc("Ledgers", "Ledger", []string{"Name", "Parent", "OpeningBalance", "ClosingBalance", "MasterID", "AlterID"}))

	// Agar dono khaali rahe to baaki shakal bhi aazmao.
	if (!masterOK || len(masterOpen) == 0) && (!periodOK || len(periodOpen) == 0) {
		for _, alt := range []struct{ label, req string }{
			{"collection + FETCH", collExport("HisabLedgerBalances", "Ledger", "NAME,PARENT,OPENINGBALANCE,CLOSINGBALANCE")},
			{"collection + NATIVEMETHOD", collExportNative("HisabLedgerBalances", "Ledger", []string{"Name", "Parent", "OpeningBalance", "ClosingBalance", "MasterID", "AlterID"})},
			{"FETCHLIST object export", ledgerFetchListRequest()},
			{"JSON reply", ledgerJsonRequest()},
		} {
			o, c, i, ok := ask(alt.label, alt.req)
			if ok && (len(o) > 0 || len(c) > 0) {
				if periodOpen == nil {
					periodOpen = o
				}
				if periodClose == nil {
					periodClose = c
				}
				if periodIDs == nil {
					periodIDs = i
				}
				break
			}
		}
	}

	// Period opening pehle, phir master. Source har ledger ke saath.
	for k, v := range masterOpen {
		LEDGER_OPENINGS[k] = v
		LEDGER_SRC[k] = "master (no dates)"
	}
	for k, v := range periodOpen {
		LEDGER_OPENINGS[k] = v
		LEDGER_SRC[k] = "period (with dates)"
	}
	for k, v := range periodClose {
		LEDGER_CLOSINGS[k] = v
	}
	for k, v := range masterIDs {
		LEDGER_IDS[k] = v
	}
	for k, v := range periodIDs {
		LEDGER_IDS[k] = v
	}
	best := "none answered"
	switch {
	case len(periodOpen) > 0:
		best = "the dated read"
	case len(masterOpen) > 0:
		best = "the no-date master read"
	}
	if n := len(LEDGER_OPENINGS); n > 0 {
		logSync(fmt.Sprintf("Openings: %d ledgers have an opening - %s carried it", n, best))
	}
	return len(LEDGER_OPENINGS)
}

// carryOpeningsFromSaved: is sync me opening nahi mili to pichhli saved copy
// ki openings wapas laao. Sirf wahi rows jinka opening Tally ne diya tha.
func carryOpeningsFromSaved() int {
	raw, err := os.ReadFile(filepath.Join(BASE_DIR, PRIVATE_DIR, OUT_FILE))
	if err != nil {
		return 0
	}
	var doc struct {
		Openings []OpeningRow `json:"ledger_openings"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return 0
	}
	n := 0
	for _, r := range doc.Openings {
		if !r.Found || strings.TrimSpace(r.Name) == "" {
			continue
		}
		v := math.Abs(r.Opening)
		if strings.EqualFold(strings.TrimSpace(r.Side), "Cr") {
			v = -v
		}
		k := openingKey(r.Name)
		if _, ok := LEDGER_OPENINGS[k]; ok {
			continue
		}
		LEDGER_OPENINGS[k] = strconv.FormatFloat(v, 'f', 2, 64)
		LEDGER_DISPLAY_NAME[k] = r.Name
		if strings.TrimSpace(r.ID) != "" {
			LEDGER_IDS[k] = r.ID
		}
		n++
	}
	OPENINGS_CARRIED = n
	return n
}

// ledgerOpeningRows: har ledger ka opening. Pehle wo ledgers jo balances wali
// read me aaye (group ke saath), phir koi ledger jo sirf opening wali read me
// aaya ho - wo bhi chhootna nahi chahiye.
func ledgerOpeningRows(rows []map[string]string) []OpeningRow {
	out := make([]OpeningRow, 0, len(rows)+8)
	seen := map[string]bool{}
	for _, r := range rows {
		rname := strings.TrimSpace(r["name"])
		key := openingKey(rname)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		// 1.230: balance wali rows group ko "parent" me rakhti hain, opening
		// wali "group" me - dono dekhe jaate hain.
		grp := strings.TrimSpace(pick(r, "group", "parent", "parentgroup", "primarygroup"))
		if grp == "" {
			if g, ok := LEDGER_PARENT[key]; ok {
				grp = strings.TrimSpace(g)
			}
		}
		or := OpeningRow{Name: rname, Group: grp, ID: LEDGER_IDS[key], Source: "not fetched from Tally"}
		// 10:50pm: opening do jagah se aa sakta hai - ledger row ke apne
		// "openingbalance" field se, ya opening wali alag read se. Pehle row.
		if raw := strings.TrimSpace(r["openingbalance"]); raw != "" {
			if v, side, explicit, ok := parseOpeningEx(raw); ok {
				or.Found, or.Opening, or.Side = true, math.Abs(v), side
				or.SideFrom = sideFromWord(explicit)
				or.Source = "Tally's own opening balance"
			}
		}
		if raw, ok := LEDGER_OPENINGS[key]; ok && !or.Found {
			// 1.230: yahan bhi wahi suffix-wala parser - "439000.00 Dr" bhi
			// padha jaaye, plain number bhi.
			if v, side, explicit, ok := parseOpeningEx(raw); ok {
				or.Found = true
				or.Opening = math.Abs(v)
				or.Side = side
				or.SideFrom = sideFromWord(explicit)
				or.Source = "Tally's own opening balance"
			}
		}
		if or.Found && OPENINGS_CARRIED > 0 && LEDGER_OPENINGS[key] != "" {
			or.Source = "Tally's own opening balance, kept from the last sync that fetched it"
		}
		out = append(out, or)
	}
	for k, raw := range LEDGER_OPENINGS {
		if seen[k] {
			continue
		}
		// 1.227: Tally "439000.00 Dr" bhejta hai - suffix parseOpening padhta
		// hai. Pehle yahan seedha ParseFloat tha, isliye suffix wali opening
		// chup-chaap chhoot jaati thi.
		v, side, ok := parseOpening(raw)
		if !ok {
			continue
		}
		name := k
		if n, ok := LEDGER_DISPLAY_NAME[k]; ok && n != "" {
			name = n
		}
		out = append(out, OpeningRow{
			Name: name, Group: strings.TrimSpace(LEDGER_PARENT[k]),
			Opening: math.Abs(v), Side: side, Found: true,
			Source: "Tally's own opening balance",
		})
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// parseOpening: Tally ka opening "1234.56 Dr" ya "-1234.56" dono shakal me
// aata hai. Side shabd me, ank bina nishan ke - screen par minus nahi.
func parseOpening(raw string) (float64, string, bool) {
	v, side, _, ok := parseOpeningEx(raw)
	return v, side, ok
}

// parseOpeningEx: wahi, par ye bhi batata hai ki side Tally ne khud likhi thi
// (suffix) ya sirf number ke nishan se nikli thi. 1.232: ye farq zaroori hai -
// suffix Tally ka apna shabd hai, use haath nahi lagta; nishan se nikli side
// usi convention me hoti hai jisme poora jawab hai, isliye wo book ke faisle
// ke saath badalti hai.
func parseOpeningEx(raw string) (float64, string, bool, bool) {
	t := strings.TrimSpace(raw)
	if t == "" {
		return 0, "", false, false
	}
	side := ""
	low := strings.ToLower(t)
	if strings.HasSuffix(low, "dr") {
		side = "Dr"
		t = strings.TrimSpace(t[:len(t)-2])
	} else if strings.HasSuffix(low, "cr") {
		side = "Cr"
		t = strings.TrimSpace(t[:len(t)-2])
	}
	t = strings.ReplaceAll(t, ",", "")
	v, err := strconv.ParseFloat(t, 64)
	if err != nil {
		return 0, "", false, false
	}
	explicit := side != ""
	if side == "" {
		if v < 0 {
			side = "Cr"
		} else {
			side = "Dr"
		}
	}
	return v, side, explicit, true
}

// LEDGER_DISPLAY_NAME: opening wali read chhote naam par key karti hai; screen
// par Tally ka apna naam dikhna chahiye.
var LEDGER_DISPLAY_NAME = map[string]string{}

func probeBalances() ([]ledgerBal, string) {
	if isOffline() {
		// 1.205: khaamoshi se lautna sabse mehnga hai - kyun, wo log me.
		logSync(fmt.Sprintf("Balances: not asked - Tally was marked offline, %d seconds left in that window", offlineWait()))
		return nil, ""
	}
	// Jo shape ek baar chal gayi, aage sirf wahi maangi jaati hai. Jo kabhi
	// nahi chali, use har chhote sync me dobara nahi poochte - poore sync par
	// ek baar phir try hoti hai. Isse roz ka sync dheema nahi hota.
	st := loadBalState()
	balDiagReset()
	shapes := balanceShapes()
	if st.Working != "" {
		only := shapes[:0]
		for _, sh := range shapes {
			if sh.Name == st.Working {
				only = append(only, sh)
			}
		}
		if len(only) > 0 {
			shapes = only
		}
	} else if st.Probed != "" && SYNC_MODE != "full" {
		BALANCE_PROBE = "skipped"
		logSync("Balances: quick sync, so Tally was not asked for balances again (a full sync asks once more)")
		return nil, ""
	}
	for _, sh := range shapes {
		t0 := time.Now()
		resp, err := tallyPostQuiet(sh.XML, "text/xml", 8*time.Second)
		took := time.Since(t0).Round(100 * time.Millisecond)
		if err != nil {
			why := err.Error()
			if strings.Contains(why, "EOF") || strings.Contains(strings.ToLower(why), "connection") || strings.Contains(why, "reset") {
				why = "Tally closed the connection"
			}
			logSync(fmt.Sprintf("Balances: the %s request got no answer (%s) %s", balPlain(sh.Name), why, took))
			balDiagAdd(sh.Name, sh.XML, "", why, 0, took.String())
			if isOffline() {
				BALANCE_PROBE = "offline"
				logSync("Balances: Tally stopped answering during the balance requests. The vouchers above are saved; balances were not read this time.")
				return nil, ""
			}
			continue
		}
		_, decoded := detectEncoding([]byte(resp))
		clean, _ := sanitizeXML(string(decoded))
		if m := strings.TrimSpace(tagVal(clean, "LINEERROR")); m != "" {
			logSync(fmt.Sprintf("Balances: the %s request came back with: %s %s", balPlain(sh.Name), firstChars(m, 60), took))
			balDiagAdd(sh.Name, sh.XML, clean, "LINEERROR: "+firstChars(m, 300), 0, took.String())
			continue
		}
		// 1.204: opening bhi Tally se. Sirf tab jab unki haan ho (flag), aur
		// hamesha dump ke saath - jawab aaya ya nahi, dono ka record.
		openMap := map[string]string{}
		if askBalanceFields() {
			for i, rq := range []string{ledgerCollRequest(), collExportNative("HisabLedgerBalances", "Ledger", []string{"Name", "Parent", "OpeningBalance", "ClosingBalance"})} {
				r2, e2 := tallyPostQuiet(rq, "text/xml", 12*time.Second)
				dumpLedgerRangeReply(10+i, rq, r2)
				if e2 != nil || strings.TrimSpace(r2) == "" {
					continue
				}
				c2, _ := sanitizeXML(r2)
				for _, blk := range tagBlocks(c2, "LEDGER") {
					n := strings.TrimSpace(unescapeXML(attrVal(blk, "NAME")))
					if n == "" {
						n = strings.TrimSpace(unescapeXML(tagVal(blk, "NAME")))
					}
					if n == "" {
						continue
					}
					if ob := strings.TrimSpace(unescapeXML(tagVal(blk, "OPENINGBALANCE"))); ob != "" {
						openMap[strings.ToLower(n)] = ob
					}
				}
				if len(openMap) > 0 {
					logSync(fmt.Sprintf("Balances: Tally sent an opening for %d ledgers", len(openMap)))
					break
				}
			}
		}
		rows := dropGroupRows(parseLedgerBalances(clean))
		if len(openMap) > 0 {
			for i := range rows {
				if ob, ok := openMap[strings.ToLower(strings.TrimSpace(rows[i].Name))]; ok {
					rows[i].Opening = ob
				}
			}
		}
		if len(rows) == 0 {
			logSync(fmt.Sprintf("Balances: the %s request came back with no closing balance (%d bytes) %s", balPlain(sh.Name), len(resp), took))
			balDiagAdd(sh.Name, sh.XML, clean, "no closing balance in the response", 0, took.String())
			continue
		}
		BALANCE_PROBE = "answered"
		logSync(fmt.Sprintf("Balances: Tally answered the %s request - %d ledgers with a closing balance %s", balPlain(sh.Name), len(rows), took))
		balDiagAdd(sh.Name, sh.XML, clean, "", len(rows), took.String())
		markProven(sh.Name)
		saveBalState(balState{Working: sh.Name, Probed: "full"})
		return rows, sh.Name
	}
	BALANCE_PROBE = "none"
	logSync("Balances: tried " + balTriedWords() + " - Tally sent no closing balance for any of them, so nothing is shown here and no balance is added up from vouchers.")
	saveBalState(balState{Working: "", Probed: "full"})
	return nil, ""
}

// balancesAsLedgerRows: probe ke rows ko usi shakl me jodta hai jo
// "List of Accounts" deta hai, taaki aage ka poora hisaab waisa hi chale.
func balancesAsLedgerRows(rows []ledgerBal) []map[string]string {
	out := make([]map[string]string, 0, len(rows))
	for _, r := range rows {
		side := "Dr"
		amt := r.Balance
		if !r.Dr {
			side = "Cr"
		}
		// Balance ka sign Tally ke convention me Cr ke liye negative hota hai.
		// Yahan Dr/Cr shabd se bataya jaata hai, isliye number bina sign ka:
		// warna aage num() "Cr" dekh kar dobara ulta kar deta hai aur creditor
		// debtor ban jaata hai.
		if amt < 0 {
			amt = -amt
		}
		row := map[string]string{
			"name":           r.Name,
			"parent":         r.Group,
			"closingbalance": fmt.Sprintf("%.2f %s", amt, side),
			"_shape":         "balance",
		}
		// 1.230: Tally ne opening bheja ho to wo row par jaata hai - khaali
		// chhoda jaata hai jab nahi bheja, 0 nahi.
		if strings.TrimSpace(r.Opening) != "" {
			row["openingbalance"] = strings.TrimSpace(r.Opening)
		}
		out = append(out, row)
	}
	return out
}

// ledgerCollRequest: TDL se bana collection, jisme har ledger ke saath
// CLOSINGBALANCE maanga jaata hai. Ye CredFlow jaise integrations ka shape hai.
//
// DHYAN: ye request abhi kahin bheji nahi jaati. Rajiv ki machine par
// TDL wali request ne ek baar Tally me error popup khola tha aur port 9000
// jawab dena band kar diya tha, isliye ise bhejne se pehle unki haan chahiye.
func ledgerCollRequest() string {
	return collExport("HisabLedgerBalances", "Ledger", "NAME,PARENT,CLOSINGBALANCE")
}

// countGroups: kitne ledgers ke saath group bhi aaya (party list ke liye zaroori).
func countGroups(rows []ledgerBal) int {
	n := 0
	for _, r := range rows {
		if strings.TrimSpace(r.Group) != "" {
			n++
		}
	}
	return n
}

// tdlCollectionProbe: TDL wali collection ek hi baar bhejta hai, aur sirf
// tab jab koi insaan Settings me button dabaye. Ye function sync, retry,
// cloud ya kisi bhi apne-aap chalne wale raaste se nahi bulaya jaata.
//
// Wajah: 9 Dec 2026 ko isi shape ne Rajiv ke Tally me error popup khola tha
// aur port 9000 jawab dena band kar diya tha. Isliye pehle confirm, phir bhejo.
func tdlCollectionProbe() (rows []ledgerBal, raw string, msg string) {
	// 1.52: ye button sirf insaan dabata hai. Isliye 60-second offline gate ise
	// nahi rokta - ek baar koshish hoti hai, aur jo sach hua wahi batate hain.
	// (Gate auto-sync jaise apne-aap chalne wale raaston ke liye hai.)
	resp, err := tallyPostQuiet(ledgerCollRequest(), "text/xml", 20*time.Second)
	if err != nil {
		why := err.Error()
		low := strings.ToLower(why)
		if strings.Contains(why, "EOF") || strings.Contains(low, "connection") || strings.Contains(why, "reset") {
			why = "Tally closed the connection"
		}
		if n := offlineSecondsAgo(); n >= 0 {
			why = why + ". Tally stopped answering " + strconv.Itoa(n) + " seconds ago"
		}
		return nil, "", "No answer from Tally (" + why + "). Nothing was written. If Tally is showing an error box, click OK in Tally, then close Tally and open it again."
	}
	_, decoded := detectEncoding([]byte(resp))
	clean, _ := sanitizeXML(string(decoded))
	if m := strings.TrimSpace(tagVal(clean, "LINEERROR")); m != "" {
		return nil, clean, "Tally refused this request: " + firstChars(m, 140)
	}
	rows = parseLedgerBalances(clean)
	if len(rows) == 0 {
		return nil, clean, "Tally answered (" + itoa(len(resp)) + " bytes) but no ledger carried a closing balance."
	}
	return rows, clean, "Tally answered: " + itoa(len(rows)) + " ledgers with a closing balance, " + itoa(countGroups(rows)) + " of them with a group."
}

// dropGroupRows: 1.149 - report wale jawab me Tally ke group (Capital
// Account, Current Assets ...) bhi aate hain. Wo ledger nahi hain; unhe
// ledger maanne se group aur party ek saath gine jaate the.
func dropGroupRows(rows []ledgerBal) []ledgerBal {
	out := rows[:0]
	for _, r := range rows {
		if isTallyGroupName(r.Name, GROUP_PARENTS) {
			continue
		}
		out = append(out, r)
	}
	return out
}

// 1.235: opening ke haal ke teen aankde - screen inhi ko likhti hai.
var (
	OPENINGS_SENT  int
	OPENINGS_TOTAL int
	OPENINGS_NOTE  string
)
