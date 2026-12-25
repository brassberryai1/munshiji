package main

// 1.63: ek bank ledger ka opening aur closing, chuni hui tareekhon ke liye,
// Tally se. Jo Tally nahi deta, wo khaali rehta hai - apne jod se bhara nahi
// jaata, kyunki zero se shuru hone wala running balance galat number hota hai.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type rangeBal struct {
	OK bool `json:"ok"`
	// 1.130: pointer, taaki "Tally ne 0 bheja" aur "Tally ne kuch nahi bheja"
	// do alag cheezein rahein. Zero ek asli figure hai; khaali jagah nahi.
	Opening *float64 `json:"opening"`
	Closing *float64 `json:"closing"`
	// 5:15pm: side ko minus se nahi, saaf field se bhejo - wahi niyam jo
	// cash_bank_rows par hai. Magnitude wahi, label alag. Screen isi se
	// Dr/Cr likhti hai aur guard isi side par hisaab karta hai.
	OpeningSide string `json:"opening_side,omitempty"`
	ClosingSide string `json:"closing_side,omitempty"`
	Found       bool   `json:"found"`
	Name        string `json:"name,omitempty"`
	Note        string `json:"note,omitempty"`
	Source      string `json:"source,omitempty"`
	// 7:12pm: Tally band hone par bhi saved data chalta rahe - Rajiv ka niyam.
	// TallyUp sach batata hai ki Tally is waqt jawab de raha hai ya nahi, aur
	// SavedAt wo waqt jab ye figure PC par save hua tha.
	TallyUp   bool   `json:"tally_up"`
	SavedAt   string `json:"saved_at,omitempty"`
	FromSaved bool   `json:"from_saved,omitempty"`
}

var (
	RANGE_BAL_CACHE = map[string]rangeBal{}
	RANGE_BAL_MU    sync.Mutex
)

// ledgerRangeRequest: proven collection "List of Ledgers", sirf tareekhein
// saath me - koi naya collection naam nahi, koi TDL nahi.
// askBalanceFields: opening/closing ko naam se maangne wali shakal bhejni hai
// ya nahi. Default band - Tally me popup kholne ka puraana case documented hai.
func askBalanceFields() bool {
	// 3:26pm: Rajiv ne khud haan di ("are karo"), isliye ab default ON.
	// HISAB_ASK_BALANCE=0 se band - kuch galat dikhe to ek line me.
	return strings.TrimSpace(os.Getenv("HISAB_ASK_BALANCE")) != "0"
}

// ledgerRangeStatic: company aur dates - dono request shaklon me ek jaisa.
func ledgerRangeStatic(from, to string) string {
	sv := "<STATICVARIABLES><SVEXPORTFORMAT>$$SysName:XML</SVEXPORTFORMAT>"
	if CUR_COMPANY != "" {
		sv += "<SVCURRENTCOMPANY>" + xesc(CUR_COMPANY) + "</SVCURRENTCOMPANY>"
	}
	if to != "" {
		sv += `<SVCURRENTDATE TYPE="Date">` + xesc(tallyDate(to)) + `</SVCURRENTDATE>`
	}
	if from != "" {
		sv += `<SVFROMDATE TYPE="Date">` + xesc(tallyDate(from)) + `</SVFROMDATE>`
	}
	if to != "" {
		sv += `<SVTODATE TYPE="Date">` + xesc(tallyDate(to)) + `</SVTODATE>`
	}
	return sv + "</STATICVARIABLES>"
}

func ledgerRangeRequest(from, to string) string {
	sv := "<STATICVARIABLES><SVEXPORTFORMAT>$$SysName:XML</SVEXPORTFORMAT>"
	if CUR_COMPANY != "" {
		sv += "<SVCURRENTCOMPANY>" + xesc(CUR_COMPANY) + "</SVCURRENTCOMPANY>"
	}
	if to != "" {
		sv += `<SVCURRENTDATE TYPE="Date">` + xesc(tallyDate(to)) + `</SVCURRENTDATE>`
	}
	if from != "" {
		sv += `<SVFROMDATE TYPE="Date">` + xesc(tallyDate(from)) + `</SVFROMDATE>`
	}
	if to != "" {
		sv += `<SVTODATE TYPE="Date">` + xesc(tallyDate(to)) + `</SVTODATE>`
	}
	sv += "</STATICVARIABLES>"
	return `<ENVELOPE>
<HEADER><VERSION>1</VERSION><TALLYREQUEST>Export</TALLYREQUEST><TYPE>Collection</TYPE><ID>List of Ledgers</ID></HEADER>
<BODY><DESC>` + sv + `</DESC></BODY>
</ENVELOPE>`
}

// ledgerBlockOf: jawab me is ledger ka block. Naam exact match pehle, phir
// bina case ka.
func ledgerBlockOf(xml, name string) string {
	want := strings.ToLower(strings.TrimSpace(name))
	if want == "" {
		return ""
	}
	for _, blk := range tagBlocks(xml, "LEDGER") {
		n := strings.ToLower(strings.TrimSpace(attrVal(blk, "NAME")))
		if n == "" {
			n = strings.ToLower(strings.TrimSpace(stripTags(tagVal(blk, "NAME"))))
		}
		if n == want {
			return blk
		}
	}
	return ""
}

// ledgerRangeRequestTDL: wahi built-in collection, par explicit FETCH ke saath.
// 1.204: Rajiv ke Tally ne built-in "List of Ledgers" ke jawab me opening aur
// closing bheje hi nahi - kyunki maanga hi nahi gaya tha. Yahan dono naam
// saaf likhe hain.
func ledgerRangeRequestTDL(from, to string) string {
	// 1.230: header ka ID wahi hona chahiye jo collection ka naam hai. Pehle
	// yahan <ID>List of Ledgers</ID> tha aur TDL me COLLECTION NAME=
	// "HisabBankLedgers" - Tally ID se collection chunta hai, isliye apni
	// collection chhoot kar built-in chalti thi, jisme opening/closing field
	// hi nahi hoti, aur ye koshish bekaar jaati thi.
	return `<ENVELOPE>
<HEADER><VERSION>1</VERSION><TALLYREQUEST>Export</TALLYREQUEST><TYPE>Collection</TYPE><ID>HisabBankLedgers</ID></HEADER>
<BODY><DESC>` + ledgerRangeStatic(from, to) + `
<TDL><TDLMESSAGE>
<COLLECTION NAME="HisabBankLedgers" ISMODIFY="No"><TYPE>Ledger</TYPE><FETCH>NAME,PARENT,OPENINGBALANCE,CLOSINGBALANCE</FETCH></COLLECTION>
</TDLMESSAGE></TDL>
</DESC></BODY>
</ENVELOPE>`
}

// ledgerRangeRequestTDLBuiltinID: wahi TDL, par header me built-in collection
// ka naam. 1.230: pehle sirf yahi shakal thi aur wo upar wali galti ke saath
// chalti thi; ab ye aakhir me, ek extra koshish ke taur par.
func ledgerRangeRequestTDLBuiltinID(from, to string) string {
	return `<ENVELOPE>
<HEADER><VERSION>1</VERSION><TALLYREQUEST>Export</TALLYREQUEST><TYPE>Collection</TYPE><ID>List of Ledgers</ID></HEADER>
<BODY><DESC>` + ledgerRangeStatic(from, to) + `
<TDL><TDLMESSAGE>
<COLLECTION NAME="HisabBankLedgers" ISMODIFY="No"><TYPE>Ledger</TYPE><FETCH>NAME,PARENT,OPENINGBALANCE,CLOSINGBALANCE</FETCH></COLLECTION>
</TDLMESSAGE></TDL>
</DESC></BODY>
</ENVELOPE>`
}

// ledgerRangeRequestNative: TDL reference manual ka native-method shape - kuch
// Tally versions FETCH ko chhod kar sirf NATIVEMETHOD padhte hain.
func ledgerRangeRequestNative(from, to string) string {
	return `<ENVELOPE>
<HEADER><VERSION>1</VERSION><TALLYREQUEST>EXPORT</TALLYREQUEST><TYPE>COLLECTION</TYPE><ID>HisabBankLedgers</ID></HEADER>
<BODY><DESC>` + ledgerRangeStatic(from, to) + `
<TDL><TDLMESSAGE>
<COLLECTION NAME="HisabBankLedgers" ISMODIFY="No"><TYPE>Ledger</TYPE>
<NATIVEMETHOD>Name</NATIVEMETHOD><NATIVEMETHOD>Parent</NATIVEMETHOD><NATIVEMETHOD>OpeningBalance</NATIVEMETHOD><NATIVEMETHOD>ClosingBalance</NATIVEMETHOD>
</COLLECTION>
</TDLMESSAGE></TDL>
</DESC></BODY>
</ENVELOPE>`
}

// dumpLedgerRangeReply: 1.204 - Tally ka asli jawab file me. Bina iske pata
// nahi chal sakta ki field aayi hi nahi ya doosre naam se aayi.
func dumpLedgerRangeReply(attempt int, req, resp string) {
	defer func() { recover() }()
	dir := privateDir() + "/debug"
	if err := os.MkdirAll(dir, 0755); err != nil {
		return
	}
	name := fmt.Sprintf("%s/ledgerrange-%d-attempt%d.xml", dir, time.Now().Unix(), attempt)
	body := "<!-- REQUEST -->\n" + req + "\n<!-- REPLY -->\n" + resp
	os.WriteFile(name, []byte(body), 0644)
}

// sideOf: Dr-positive space me sign se side. 0 Dr hai (koi balance nahi).
func sideOf(v float64) string {
	if v < 0 {
		return "Cr"
	}
	return "Dr"
}

func withSides(b rangeBal) rangeBal {
	if b.Opening != nil {
		b.OpeningSide = sideOf(*b.Opening)
	}
	if b.Closing != nil {
		b.ClosingSide = sideOf(*b.Closing)
	}
	return b
}

// seedCashBankFromSaved: sync ne jo opening/closing read ki thi, wo data file
// me save hoti hai. App dobara khule aur Tally band ho, to bhi bank ka
// opening khaali nahi dikhna chahiye - wahi saved figure wapas uthate hain.
var cashBankSeedOnce sync.Once

func seedCashBankFromSaved() {
	cashBankSeedOnce.Do(func() {
		p := filepath.Join(privateDir(), OUT_FILE)
		b, err := os.ReadFile(p)
		if err != nil {
			return
		}
		var m map[string]interface{}
		if json.Unmarshal(b, &m) != nil {
			return
		}
		// raw figure: jis shakal me Tally ne bheja tha, bina flip ke. Flip
		// ek hi jagah lagta hai (cashBankOpenClose / withSides).
		if rows, ok := m["cash_bank_oc_raw"].([]interface{}); ok {
			for _, r := range rows {
				rm, ok := r.(map[string]interface{})
				if !ok {
					continue
				}
				name, _ := rm["name"].(string)
				op, ok1 := rm["opening"].(float64)
				cl, ok2 := rm["closing"].(float64)
				if name == "" || !ok1 || !ok2 {
					continue
				}
				if _, have := CASHBANK_OC[name]; !have {
					CASHBANK_OC[name] = [2]float64{op, cl}
					// 1.228: purani saved file me ye field nahi hoti - usme
					// opening tab hi likha gaya tha jab Tally ne bheja tha.
					sent := true
					if v, ok := rm["opening_sent"].(bool); ok {
						sent = v
					}
					if sent {
						CASHBANK_HAS_OP[name] = true
					}
				}
			}
		}
		if fi, err := os.Stat(p); err == nil {
			CASHBANK_SAVED_AT = fi.ModTime().Format("02 Jan, 15:04")
		}
	})
}

// CASHBANK_SAVED_AT: data file kab likhi gayi - screen par "saved at" ke liye.
var CASHBANK_SAVED_AT string

func ledgerRangeLookup(name, from, to string) rangeBal {
	// 7:12pm: pehle saved file se bharo, phir dekho. Tally band ho to bhi
	// opening milega.
	seedCashBankFromSaved()
	// 1.198: pehle wahi jawab jo sync ne already padh liya - na extra request,
	// na doosra figure. Sign wahi jo poore book par laga.
	// 7:36pm: sync ki read POORE period ki hai. Kisi mahine ki range ke liye
	// usi ko lautana galat tha (har mahine wahi opening). Sirf tab use karo
	// jab range wahi ho jo sync ne padhi thi.
	pf, pt := ymdOf(FROM_DATE), ymdOf(TO_DATE)
	if pf == "" || pt == "" {
		// 7:47pm: app dobara khula aur Tally band - globals khaali hote hain.
		// Period saved cache se lo, warna poore period ka figure hi nahi milta.
		if c, ok := loadVCache(); ok {
			pf, pt = ymdOf(c.PeriodFrom), ymdOf(c.PeriodTo)
		}
	}
	// 7:42pm: sync ki read us range ke liye hai jo sync ne padhi. Screen ke
	// date boxes kabhi usi ke barabar hote hain, kabhi usse bade.
	wholeSyncRange := (pf != "" && ymdOf(from) <= pf && ymdOf(to) >= pt)
	if key, ok := cashBankName(name); ok && wholeSyncRange {
		oc := CASHBANK_OC[key]
		o, c := oc[0], oc[1]
		note := "opening and closing from the same sync read as the Bank list"
		if BALANCE_SIGN_FIXED {
			o, c = -o, -c
			note += "; side corrected the same way as the rest of the book"
			logSync(fmt.Sprintf("Bank %s: balance side corrected to match the rest of the book", name))
		}
		// 1.228: Tally ne opening bheja hi nahi to opening khaali rehta hai -
		// 0 nahi. Closing to bheja tha, wo rehta hai.
		sent := CASHBANK_HAS_OP[key]
		var opPtr *float64
		if sent {
			opPtr = &o
		} else {
			note += "; Tally sent no opening for this ledger, so none is shown"
		}
		b := withSides(rangeBal{Name: name, Source: "Tally, ledger row from the sync", Opening: opPtr, Closing: &c, OK: true, Found: true, Note: note})
		b.SavedAt = CASHBANK_SAVED_AT
		b.FromSaved = true
		b.TallyUp = tallyRunning()
		return b
	}

	key := strings.ToLower(strings.TrimSpace(name)) + "|" + from + "|" + to
	RANGE_BAL_MU.Lock()
	if v, ok := RANGE_BAL_CACHE[key]; ok {
		RANGE_BAL_MU.Unlock()
		return v
	}
	RANGE_BAL_MU.Unlock()

	out := rangeBal{Name: name, Source: "Tally, List of Ledgers"}
	// 1.204: teen shakal me poochho. Pehla wahi purana sawaal hai, isliye jo
	// Tally aaj theek jawab de raha hai uska behaviour nahi badalta. Doosra aur
	// teesra opening aur closing ko naam se maangte hain.
	// 1.204: TDL wali shakal apne aap nahi bheji jaati. 1.108 ke baad note hai
	// ki Rajiv ki machine par TDL request ne Tally me error popup khola tha aur
	// port 9000 jawab dena band kar gaya tha. Isliye pehle sirf purana sawaal
	// jaata hai aur uska raw jawab dump hota hai; doosri-teesri shakal tabhi
	// jab unki haan ho (env HISAB_ASK_BALANCE=1).
	reqs := []string{ledgerRangeRequest(from, to)}
	if askBalanceFields() {
		reqs = append(reqs, ledgerRangeRequestTDL(from, to), ledgerRangeRequestNative(from, to),
			ledgerRangeRequestTDLBuiltinID(from, to))
	}
	var resp string
	var err error
	for i, rq := range reqs {
		var r string
		var e error
		r, e = tallyPostQuiet(rq, "text/xml", 15*time.Second)
		dumpLedgerRangeReply(i+1, rq, r)
		if e != nil {
			if resp == "" {
				err = e
			}
			continue
		}
		if strings.TrimSpace(r) == "" {
			continue
		}
		if resp == "" {
			resp = r
		}
		blk := ledgerBlockOf(r, name)
		if blk != "" && (strings.Contains(blk, "OPENINGBALANCE") || strings.Contains(blk, "CLOSINGBALANCE")) {
			resp = r
			err = nil
			break
		}
	}
	if err != nil && resp == "" {
		out.Note = "Tally did not answer the balance request: " + firstChars(err.Error(), 80)
		return out
	}
	if strings.TrimSpace(resp) == "" {
		out.Note = "Tally sent an empty answer to the balance request"
		return out
	}
	blk := ledgerBlockOf(resp, name)
	if blk == "" {
		out.Note = "Tally's ledger list did not contain " + name
		if near := nearLedgerNames(resp, name, 3); len(near) > 0 {
			out.Note += " (it did contain " + strings.Join(near, ", ") + ")"
		}
		return out
	}
	out.Found = true
	// 1.198: agar sync ne isi ledger ka opening/closing pehle hi padh liya hai,
	// wahi lautao - do requests ka do figure kabhi na aaye.
	op, okOp := firstNum(blk, "OPENINGBALANCE", "OPENINGBAL", "OPBALANCE", "OPENBALANCE")
	cl, okCl := firstNum(blk, "CLOSINGBALANCE", "CLOSINGBAL", "CLBALANCE", "CLOSINGBALANCEAMOUNT")
	if okOp {
		v := op
		out.Opening = &v
		out.OK = true
	}
	if okCl {
		v := cl
		out.Closing = &v
	}
	if BALANCE_SIGN_FIXED && (okOp || okCl) {
		// Wahi convention jo poore book par lagi - yahan bhi.
		if okOp {
			v := -op
			out.Opening = &v
		}
		if okCl {
			v := -cl
			out.Closing = &v
		}
		out.Note = "side corrected the same way as the rest of the book"
		logSync(fmt.Sprintf("Bank %s: balance side corrected to match the rest of the book", name))
	}
	switch {
	case okOp && okCl:
	case okCl:
		out.Note = "Tally sent this ledger's closing balance but no opening balance"
	case okOp:
		out.Note = "Tally sent this ledger's opening balance but no closing balance"
	default:
		out.Note = "Tally sent this ledger with neither an opening nor a closing balance"
	}
	out = withSides(out)
	if out.OK || okCl {
		RANGE_BAL_MU.Lock()
		RANGE_BAL_CACHE[key] = out
		RANGE_BAL_MU.Unlock()
		// 7:31pm: Tally ne jo jawab diya use disk par rakho - Tally band hone
		// par mahine ka apna opening isi se milega, hisaab se nahi.
		saveRangeBalCache()
	}
	return out
}

// firstNum: pehla tag jo number de, wahi. Field ka naam Tally har build me
// ek hi nahi rehta, isliye kai naam dekhe jaate hain.
func firstNum(blk string, tags ...string) (float64, bool) {
	for _, t := range tags {
		if v, ok := numOf(tagVal(blk, t)); ok {
			return v, true
		}
	}
	return 0, false
}

// nearLedgerNames: jawab me jo ledger naam hain unme se chune hue, taaki
// screen keh sake ki naam mila kaunsa. Kuch banaya nahi jaata.
func nearLedgerNames(xml, want string, max int) []string {
	want = strings.ToLower(strings.TrimSpace(want))
	var out []string
	for _, blk := range tagBlocks(xml, "LEDGER") {
		n := strings.TrimSpace(unescapeXML(attrVal(blk, "NAME")))
		if n == "" {
			continue
		}
		low := strings.ToLower(n)
		if strings.Contains(low, want) || strings.Contains(want, low) {
			out = append(out, n)
			if len(out) >= max {
				break
			}
		}
	}
	return out
}

func ledgerRangeHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	from := strings.TrimSpace(r.URL.Query().Get("from"))
	to := strings.TrimSpace(r.URL.Query().Get("to"))
	if name == "" {
		json.NewEncoder(w).Encode(rangeBal{Note: "no account chosen"})
		return
	}
	if to == "" {
		to = ymdOf(TO_DATE)
	}
	if from == "" {
		from = ymdOf(FROM_DATE)
	}
	from, to = ymdOf(from), ymdOf(to)
	out := ledgerRangeLookup(name, from, to)
	if out.Note == "" && !out.OK {
		out.Note = fmt.Sprintf("Tally sent no opening balance for %s", name)
	}
	// 7:13pm: screen ko saaf pata rahe ki Tally jawab de raha hai ya band hai.
	out.TallyUp = tallyRunning()
	if out.FromSaved && out.SavedAt == "" {
		out.SavedAt = CASHBANK_SAVED_AT
	}
	json.NewEncoder(w).Encode(out)
}

// rangeBalCachePath / saveRangeBalCache / loadRangeBalCache: har range ka
// jawab jo Tally ne khud diya tha. Ye hi mahine ke opening ka sach hai.
func rangeBalCachePath() string { return filepath.Join(privateDir(), "range-bal-cache.json") }

func saveRangeBalCache() {
	RANGE_BAL_MU.Lock()
	cp := make(map[string]rangeBal, len(RANGE_BAL_CACHE))
	for k, v := range RANGE_BAL_CACHE {
		cp[k] = v
	}
	RANGE_BAL_MU.Unlock()
	b, err := json.Marshal(cp)
	if err != nil {
		return
	}
	tmp := rangeBalCachePath() + ".tmp"
	if os.WriteFile(tmp, b, 0644) == nil {
		os.Rename(tmp, rangeBalCachePath())
	}
}

var rangeBalLoaded bool

func loadRangeBalCache() {
	if rangeBalLoaded {
		return
	}
	rangeBalLoaded = true
	b, err := os.ReadFile(rangeBalCachePath())
	if err != nil {
		return
	}
	var m map[string]rangeBal
	if json.Unmarshal(b, &m) != nil {
		return
	}
	RANGE_BAL_MU.Lock()
	for k, v := range m {
		if _, have := RANGE_BAL_CACHE[k]; !have {
			RANGE_BAL_CACHE[k] = v
		}
	}
	RANGE_BAL_MU.Unlock()
}

func atoiSafe(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return n
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func prevDayYMD(s string) string {
	t, err := time.Parse("20060102", s)
	if err != nil {
		return s
	}
	return t.AddDate(0, 0, -1).Format("20060102")
}

// bankMonthsHandler: har mahine ka apna opening/closing - har mahine ke liye
// Tally se usi range ka sawaal (ya jo jawab pehle saved hai). Kabhi hisaab se
// nahi.
func bankMonthsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	from := ymdOf(strings.TrimSpace(r.URL.Query().Get("from")))
	to := ymdOf(strings.TrimSpace(r.URL.Query().Get("to")))
	if name == "" || len(from) != 8 || len(to) != 8 {
		writeJSON(w, map[string]interface{}{"months": []interface{}{}})
		return
	}
	loadRangeBalCache()
	seedCashBankFromSaved()
	out := []map[string]interface{}{}
	y, m := atoiSafe(from[0:4]), atoiSafe(from[4:6])
	ey, em := atoiSafe(to[0:4]), atoiSafe(to[6:8])
	for guard := 0; guard < 120; guard++ {
		if y > ey || (y == ey && m > em) {
			break
		}
		ms := fmt.Sprintf("%04d%02d01", y, m)
		var me string
		if m == 12 {
			me = fmt.Sprintf("%04d1231", y)
		} else {
			me = prevDayYMD(fmt.Sprintf("%04d%02d01", y, m+1))
		}
		b := ledgerRangeLookup(name, ms, me)
		out = append(out, map[string]interface{}{
			"key": fmt.Sprintf("%04d-%02d", y, m), "from": ms, "to": me,
			"opening": b.Opening, "closing": b.Closing,
			"opening_side": b.OpeningSide, "closing_side": b.ClosingSide,
			"ok": b.OK, "source": b.Source, "note": b.Note,
		})
		m++
		if m > 12 {
			m = 1
			y++
		}
	}
	writeJSON(w, map[string]interface{}{"months": out, "tally_up": tallyRunning()})
}

// CASHBANK_OC: sync me har bank ledger ka opening aur closing, usi row se
// jahan Tally ne bheje. List aur detail dono isi se padhte hain.
var CASHBANK_OC = map[string][2]float64{}

// CASHBANK_HAS_OP: 1.228 - kis ledger ka opening Tally ne waqai bheja. Jo
// naam yahan nahi, uske liye opening "0" nahi hai, "bheja hi nahi gaya" hai.
var CASHBANK_HAS_OP = map[string]bool{}

// cashBankName: CASHBANK_OC ki chaabi display naam hai. Screen jo naam bheje
// usme spacing/case ka farak ho to bhi figure mile - 1.228.
func cashBankName(name string) (string, bool) {
	if _, ok := CASHBANK_OC[name]; ok {
		return name, true
	}
	k := openingKey(name)
	for n := range CASHBANK_OC {
		if openingKey(n) == k {
			return n, true
		}
	}
	return name, false
}

// cashBankRawRows: bilkul wahi figure jo sync ne padha, bina flip ke. Sirf
// apne PC par wapas uthane ke liye.
func cashBankRawRows() []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(CASHBANK_OC))
	for name, oc := range CASHBANK_OC {
		// 1.228: opening_sent saath jaata hai, warna app dobara khulne par
		// "bheja nahi gaya" wapas 0 ban jaata hai.
		out = append(out, map[string]interface{}{"name": name, "opening": oc[0], "closing": oc[1], "opening_sent": CASHBANK_HAS_OP[name]})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i]["name"].(string) < out[j]["name"].(string)
	})
	return out
}

// cashBankOpenClose: phone/list ke liye wahi do figure, naam ke saath.
func cashBankOpenClose() []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(CASHBANK_OC))
	for name, oc := range CASHBANK_OC {
		o, c := oc[0], oc[1]
		// 1.198: list bhi wahi side dikhaye jo detail dikhata hai. CASHBANK_OC
		// me kaccha figure rehta hai, flip yahan ek hi jagah lagta hai.
		if BALANCE_SIGN_FIXED {
			o, c = -o, -c
		}
		row := map[string]interface{}{
			"name": name, "closing": c,
			"source": "tally ledger row",
		}
		// 1.228: opening sirf tab jab Tally ne bheja ho. Warna null - aur
		// phone "—" likhta hai, "0.00" nahi.
		if CASHBANK_HAS_OP[name] {
			row["opening"] = o
			row["opening_sent"] = true
		} else {
			row["opening"] = nil
			row["opening_sent"] = false
		}
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i]["name"].(string) < out[j]["name"].(string)
	})
	return out
}
