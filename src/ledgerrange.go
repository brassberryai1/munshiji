package main

// 1.63: ek bank ledger ka opening aur closing, chuni hui tareekhon ke liye,
// Tally se. Jo Tally nahi deta, wo khaali rehta hai - apne jod se bhara nahi
// jaata, kyunki zero se shuru hone wala running balance galat number hota hai.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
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
	Found   bool     `json:"found"`
	Name    string   `json:"name,omitempty"`
	Note    string   `json:"note,omitempty"`
	Source  string   `json:"source,omitempty"`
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

func ledgerRangeLookup(name, from, to string) rangeBal {
	// 1.198: pehle wahi jawab jo sync ne already padh liya - na extra request,
	// na doosra figure. Sign wahi jo poore book par laga.
	if oc, ok := CASHBANK_OC[name]; ok {
		o, c := oc[0], oc[1]
		note := "opening and closing from the same sync read as the Bank list"
		if BALANCE_SIGN_FIXED {
			o, c = -o, -c
			note += "; side corrected the same way as the rest of the book"
			logSync(fmt.Sprintf("Bank %s: balance side corrected to match the rest of the book", name))
		}
		return rangeBal{Name: name, Source: "Tally, ledger row from the sync", Opening: &o, Closing: &c, OK: true, Found: true, Note: note}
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
		reqs = append(reqs, ledgerRangeRequestTDL(from, to), ledgerRangeRequestNative(from, to))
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
	if out.OK || okCl {
		RANGE_BAL_MU.Lock()
		RANGE_BAL_CACHE[key] = out
		RANGE_BAL_MU.Unlock()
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
	json.NewEncoder(w).Encode(out)
}

// CASHBANK_OC: sync me har bank ledger ka opening aur closing, usi row se
// jahan Tally ne bheje. List aur detail dono isi se padhte hain.
var CASHBANK_OC = map[string][2]float64{}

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
		out = append(out, map[string]interface{}{
			"name": name, "opening": o, "closing": c,
			"source": "tally ledger row",
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i]["name"].(string) < out[j]["name"].(string)
	})
	return out
}
