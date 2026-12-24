package main

// 1.130: har ledger ka group, wahin se jahan se ledger aata hai.
//
// List of Accounts (jisse naam aur closing balance aate hain) ledger ka group
// nahi deta. Isliye uska group alag se, ek hi baar, Tally ke apne built-in
// collection "List of Ledgers" se padha jaata hai - wahi collection jo Bank
// screen pehle se use karti hai. Koi naya collection naam nahi, koi inline
// TDL nahi.
//
// Guard wahi hai jo group chain ka hai: ek hi koshish, pre-send check, Tally
// ka error, khaali jawab - har haal me chhod diya jaata hai aur sync chalta
// rehta hai. Koi retry nahi.

import (
	"fmt"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	LEDGER_PARENT = map[string]string{} // chhota naam -> group
	// 1.350: LEDGER_PARENT sync ke waqt poora badal jaata hai (naya map), aur
	// scan wala raasta use padhta hai. Bina lock ke ye data race hai - aur Go
	// map par ek saath padhna/likhna panic kar sakta hai.
	ledgerParentMu     sync.RWMutex
	LEDGER_PARENT_NOTE = ""
	LEDGER_FIELD_COUNT = map[string]int{} // ledger reply me kaun sa field kitni rows me
	LEDGER_ROWS_SEEN   = 0
	LEDGER_GROUP_FROM  = "" // kahan se group aaya: ledger list, ODBC, ya kuch nahi

	// 1.139: wo ledger jinka group Tally ne bheja, par wo group uski group
	// list me hi nahi - ledger ka naam -> jo group Tally ne likha.
	PARENT_UNRESOLVED      = map[string]string{}
	PARENT_UNRESOLVED_NOTE = ""
)

// parentIsRoot: kya ye parent text asli root ka nishan hai (matlab iske oopar
// koi group nahi). Sirf teen cheezein root hain - khaali, "Primary", aur wo
// anpadh character jo Tally kabhi bhejta hai. Baaki har naam ko group maana
// jaata hai, chahe wo hamari list me mile ya na mile.
func parentIsRoot(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || strings.EqualFold(s, "Primary") {
		return true
	}
	if strings.Trim(s, "\uFFFD?\u0000") == "" {
		return true
	}
	return false
}

// markUnresolvedParents: kis ledger ka group us group list me nahi hai jo Tally
// ne is sync me bheji. Aise ledger ko root nahi banaya jaata aur uske group ka
// text badla nahi jaata - wo waise hi rehta hai, bas "unclassified" gina jaata
// hai taaki screen ek line me wajah likh sake.
//
// Ye jaan-boojh kar group list ke baad chalta hai: list se pehle har parent
// "nahi mila" lagta, aur phir sab kuch galat tarike se unclassified ho jaata.
// Group list hi nahi aayi to kuch bhi unclassified nahi kaha jaata - bina list
// ke ye daava jhootha hoga.
func markUnresolvedParents(ledgers []map[string]string, groupParents map[string]string) map[string]string {
	out := map[string]string{}
	if len(groupParents) == 0 {
		return out
	}
	known := map[string]bool{}
	for k := range groupParents {
		known[strings.ToLower(strings.TrimSpace(k))] = true
	}
	for _, r := range ledgers {
		name := strings.TrimSpace(pick(r, "name", "ledgername"))
		g := strings.TrimSpace(pick(r, "parent", "parentgroup", "primarygroup"))
		if name == "" || g == "" || parentIsRoot(g) {
			continue
		}
		if !known[strings.ToLower(g)] {
			out[name] = g
		}
	}
	return out
}

// unresolvedNote: ek line, screen par. Naam teen se zyada nahi - warna line
// padhi nahi jaati.
func unresolvedNote(m map[string]string) string {
	if len(m) == 0 {
		return ""
	}
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	sort.Strings(names)
	show, more := names, 0
	if len(show) > 3 {
		more = len(show) - 3
		show = show[:3]
	}
	noun, verb := "ledgers", "carry"
	if len(m) == 1 {
		noun, verb = "ledger", "carries"
	}
	s := itoa(len(m)) + " " + noun + " " + verb + " a group that Tally's group list did not include (" + strings.Join(show, ", ")
	if more > 0 {
		s += " and " + itoa(more) + " more"
	}
	return s + "); they are left unclassified and keep the group name Tally sent"
}

// ledgerFieldCensus: jo rows sync me pehle se hain, unme kaun kaun se field
// aaye aur kitni rows me. Isse pata chalta hai ki group kisi doosre naam se
// to nahi aaya.
func ledgerFieldCensus(rows []map[string]string) map[string]int {
	out := map[string]int{}
	for _, r := range rows {
		for k, v := range r {
			if strings.TrimSpace(v) == "" {
				continue
			}
			out[strings.ToLower(k)]++
		}
	}
	return out
}

// readLedgerParentsOnce: ledger ka group, List of Ledgers se. Ek koshish.
func readLedgerParentsOnce() (map[string]string, int, string) {
	body := builtinColl("List of Ledgers")
	if err := validateTallyRequest(body); err != nil {
		return nil, 0, "the ledger-list request did not pass the pre-send check, so it was not sent: " + firstChars(err.Error(), 140)
	}
	resp, err := tallyPostQuiet(body, "text/xml", 15*time.Second)
	if err != nil {
		return nil, 0, "Tally did not answer the ledger list: " + firstChars(err.Error(), 140)
	}
	if strings.TrimSpace(resp) == "" {
		return nil, 0, "Tally sent an empty answer for the ledger list"
	}
	low := strings.ToLower(resp)
	if strings.Contains(low, "unknown request") || strings.Contains(low, "could not find") || strings.Contains(low, "no such") {
		return nil, 0, "Tally did not accept the ledger collection: " + firstChars(strings.Join(strings.Fields(stripTags(resp)), " "), 160)
	}
	out := map[string]string{}
	blocks := tagBlocks(resp, "LEDGER")
	for _, blk := range blocks {
		name := ""
		if m := reGroupNameAttr.FindStringSubmatch(blk); len(m) == 2 {
			name = strings.TrimSpace(unescapeXML(m[1]))
		}
		if name == "" {
			name = strings.TrimSpace(unescapeXML(tagVal(blk, "NAME")))
		}
		parent := strings.TrimSpace(unescapeXML(tagVal(blk, "PARENT")))
		if name == "" || parent == "" {
			continue
		}
		out[strings.ToLower(name)] = parent
	}
	if len(blocks) == 0 {
		return nil, 0, "the ledger list came back without a single ledger block"
	}
	if len(out) == 0 {
		return nil, 0, "the ledger list sent " + itoa(len(blocks)) + " ledgers and not one of them carried a group"
	}
	return out, len(out), ""
}

// readLedgerParentsODBC: TallyPrime ke apne ODBC server se ledger ka parent.
// Yahan koi TDL nahi jaata aur koi envelope nahi - sirf ek SELECT. Isliye ye
// raasta Tally ke screen par koi box nahi khol sakta; fail hone par sirf ek
// error string aati hai, jo screen par likh di jaati hai.
func readLedgerParentsODBC() (map[string]string, int, string) {
	if runtime.GOOS != "windows" && odbcFake() == "" {
		return nil, 0, "the ODBC route only runs on Windows"
	}
	dsns := odbcDSNs()
	if len(dsns) == 0 {
		return nil, 0, "no Tally ODBC driver is registered on this PC"
	}
	const q = `SELECT $Name, $Parent FROM Ledger`
	r := odbcRun(dsns[0], q)
	if r.Error != "" {
		return nil, 0, "ODBC: " + firstChars(strings.Join(strings.Fields(r.Error), " "), 160)
	}
	if len(r.Rows) == 0 {
		return nil, 0, "ODBC answered the ledger query with no rows"
	}
	out := map[string]string{}
	for _, row := range r.Rows {
		name, parent := "", ""
		for k, v := range row {
			kl := strings.ToLower(k)
			switch {
			case strings.Contains(kl, "parent"):
				parent = strings.TrimSpace(fmt.Sprint(v))
			case strings.Contains(kl, "name"):
				name = strings.TrimSpace(fmt.Sprint(v))
			}
		}
		if name == "" || parent == "" {
			continue
		}
		out[strings.ToLower(name)] = parent
	}
	if len(out) == 0 {
		return nil, 0, "ODBC sent " + itoa(len(r.Rows)) + " ledger rows and none carried a parent"
	}
	return out, len(out), ""
}

// 1.135: wahi shakal jo Tally ke apne "Database Loader" tool ki export
// definition me hai - COLLECTION ke andar NATIVEMETHOD. 1.139: sirf Name aur
// Parent. "_PrimaryGroup" hata diya - TDL Reference me underscore ka matlab
// "ODBC ke liye khola hua method" hai, aur ye sirf Group ke liye tool ki
// definition me hai, Ledger ke liye nahi. Jo cheez pakki nahi, wo request me
// nahi jaati: ek galat method poore jawab ko khaali kar sakta hai.
func readLedgerParentsNative() (map[string]string, int, string) {
	body := collExportNative("List of Ledgers", "Ledger", []string{"Name", "Parent"})
	if err := validateTallyRequest(body); err != nil {
		return nil, 0, "the native ledger request did not pass the pre-send check, so it was not sent: " + firstChars(err.Error(), 140)
	}
	resp, err := tallyPostQuiet(body, "text/xml", 15*time.Second)
	if err != nil {
		return nil, 0, "Tally did not answer the native ledger request: " + firstChars(err.Error(), 140)
	}
	if strings.TrimSpace(resp) == "" {
		return nil, 0, "Tally sent an empty answer for the native ledger request"
	}
	low := strings.ToLower(resp)
	if strings.Contains(low, "unknown request") || strings.Contains(low, "could not find") || strings.Contains(low, "no such") {
		return nil, 0, "Tally did not accept the native ledger collection: " + firstChars(strings.Join(strings.Fields(stripTags(resp)), " "), 160)
	}
	out := map[string]string{}
	for _, blk := range tagBlocks(resp, "LEDGER") {
		name := ""
		if m := reGroupNameAttr.FindStringSubmatch(blk); len(m) == 2 {
			name = strings.TrimSpace(unescapeXML(m[1]))
		}
		if name == "" {
			name = strings.TrimSpace(unescapeXML(tagVal(blk, "NAME")))
		}
		parent := strings.TrimSpace(unescapeXML(tagVal(blk, "PARENT")))
		if parent == "" {
			parent = strings.TrimSpace(unescapeXML(tagVal(blk, "_PRIMARYGROUP")))
		}
		if parentIsRoot(parent) {
			parent = ""
		}
		if name == "" || parent == "" {
			continue
		}
		out[strings.ToLower(name)] = parent
	}
	if len(out) == 0 {
		return nil, 0, "the native ledger reply carried no ledger with a parent"
	}
	return out, len(out), ""
}

// readGroupsNative: Group collection, Name aur Parent ke saath. Isse group
// ka poora ped milta hai - ledger ka _PrimaryGroup isi se poora hota hai.
func readGroupsNative() (map[string]string, int, string) {
	body := collExportNative("List of Groups", "Group", []string{"Name", "Parent", "_PrimaryGroup"})
	if err := validateTallyRequest(body); err != nil {
		return nil, 0, "the group request did not pass the pre-send check, so it was not sent: " + firstChars(err.Error(), 140)
	}
	resp, err := tallyPostQuiet(body, "text/xml", 15*time.Second)
	if err != nil {
		return nil, 0, "Tally did not answer the group collection: " + firstChars(err.Error(), 140)
	}
	if strings.TrimSpace(resp) == "" {
		return nil, 0, "Tally sent an empty answer for the group collection"
	}
	low := strings.ToLower(resp)
	if strings.Contains(low, "unknown request") || strings.Contains(low, "could not find") || strings.Contains(low, "no such") {
		return nil, 0, "Tally did not accept the group collection: " + firstChars(strings.Join(strings.Fields(stripTags(resp)), " "), 160)
	}
	out := map[string]string{}
	for _, blk := range tagBlocks(resp, "GROUP") {
		name := ""
		if m := reGroupNameAttr.FindStringSubmatch(blk); len(m) == 2 {
			name = strings.TrimSpace(unescapeXML(m[1]))
		}
		if name == "" {
			name = strings.TrimSpace(unescapeXML(tagVal(blk, "NAME")))
		}
		parent := strings.TrimSpace(unescapeXML(tagVal(blk, "PARENT")))
		if parent == "" {
			parent = strings.TrimSpace(unescapeXML(tagVal(blk, "_PRIMARYGROUP")))
		}
		if parentIsRoot(parent) {
			parent = ""
		}
		// 1.139: top-level group (jiska parent root hai) bhi list me rehta
		// hai, khaali parent ke saath - warna har ledger ka group "list me
		// nahi mila" lagta hai.
		if name == "" {
			continue
		}
		out[strings.ToLower(name)] = parent
	}
	if len(out) == 0 {
		return nil, 0, "the group collection came back with no group block"
	}
	return out, len(out), ""
}

// 1.135: wahi shakal jo Tally Database Loader tool bhejta hai - built-in
// collection nahi, balki ek chhoti TDL report jo COLLECTION ke andar fields
// maangti hai. Tool ka request: TYPE=Data, ID=<report>, SVEXPORTFORMAT
// "XML (Data Interchange)", aur TDLMESSAGE me REPORT/FORM/PART/LINE/FIELD +
// COLLECTION NAME="MyCollection"><TYPE>Ledger</TYPE>.
//
// 1.139: Parent ki shart wahi hai jo do chalte hue tools me hai -
// `if $$IsEqual:$Parent:$$SysName:Primary then "" else $Parent`. Ek waqt par
// ise `$Parent = "Primary"` likh diya gaya tha; wo wapas badla gaya, kyunki
// `=` filter me chalta hai par field expression me dono jagah (loader ki YAML
// aur Tally MCP server ki definition) `$$IsEqual` hi likha hai.
func reportSVBlock() string {
	s := "<STATICVARIABLES><SVEXPORTFORMAT>XML (Data Interchange)</SVEXPORTFORMAT>"
	f, tt := FROM_DATE, TO_DATE
	if WALK_FROM != "" {
		f, tt = WALK_FROM, WALK_TO
	}
	if f != "" {
		s += "<SVFROMDATE>" + xesc(f) + "</SVFROMDATE>"
	}
	if tt != "" {
		s += "<SVTODATE>" + xesc(tt) + "</SVTODATE>"
	}
	if CUR_COMPANY != "" {
		s += "<SVCURRENTCOMPANY>" + xesc(CUR_COMPANY) + "</SVCURRENTCOMPANY>"
	}
	return s + "</STATICVARIABLES>"
}

// 1.139: har field ek method ka reference hai, isliye ek hi $ - `$Name`,
// `$Parent`. Pehle yahan `$$Name` aur `$$_PrimaryGroup` tha, jo tool ke
// generator se copy hua tha; TDL Reference ("Symbols and Prefixes"): $ se
// method ki value aati hai, $$ se function call hota hai. `$$Name` ka matlab
// Tally ke liye "Name naam ka function chalao" - aur aisa function nahi hota.
// _PrimaryGroup wala teesra field bhi hata diya: wo sirf Group ke liye tool ki
// definition me hai, aur `$Parent` se kaam ho jaata hai.
func parentsReportRequest(collection string) string {
	return `<?xml version="1.0" encoding="utf-8"?><ENVELOPE><HEADER><VERSION>1</VERSION><TALLYREQUEST>Export</TALLYREQUEST><TYPE>Data</TYPE><ID>TallyDatabaseLoaderReport</ID></HEADER><BODY><DESC>` + reportSVBlock() + `<TDL><TDLMESSAGE><REPORT NAME="TallyDatabaseLoaderReport"><FORMS>MyForm</FORMS></REPORT><FORM NAME="MyForm"><PARTS>MyPart01</PARTS></FORM><PART NAME="MyPart01"><LINES>MyLine01</LINES><REPEAT>MyLine01 : MyCollection</REPEAT><SCROLLED>Vertical</SCROLLED></PART><LINE NAME="MyLine01"><FIELDS>Fld01,Fld02</FIELDS></LINE><FIELD NAME="Fld01"><SET>$Name</SET><XMLTAG>F01</XMLTAG></FIELD><FIELD NAME="Fld02"><SET>if $$IsEqual:$Parent:$$SysName:Primary then "" else $Parent</SET><XMLTAG>F02</XMLTAG></FIELD><COLLECTION NAME="MyCollection"><TYPE>` + xesc(collection) + `</TYPE></COLLECTION></TDLMESSAGE></TDL></DESC></BODY></ENVELOPE>`
}

// readParentsByReport: ek collection ke liye report wala request bhej kar
// naam -> parent nikaalo. Koi bhi gadbad par khaali map aur ek saaf note.
// keepParentless: Group collection ke liye sach - upar wala group bhi list ka
// hissa hai (uska parent khaali). Ledger collection ke liye nahi - wahan khaali
// parent ka matlab hai "Tally ne group nahi bheja", aur use ginti me nahi
// lete.
func readParentsByReport(collection string, keepParentless bool) (map[string]string, int, string) {
	body := parentsReportRequest(collection)
	if err := validateTallyRequest(body); err != nil {
		return nil, 0, "the " + collection + " report request did not pass the pre-send check, so it was not sent: " + firstChars(err.Error(), 140)
	}
	resp, err := tallyPostQuiet(body, "text/xml", 20*time.Second)
	if err != nil {
		return nil, 0, "Tally did not answer the " + collection + " report request: " + firstChars(err.Error(), 140)
	}
	if strings.TrimSpace(resp) == "" {
		return nil, 0, "Tally sent an empty answer for the " + collection + " report request"
	}
	low := strings.ToLower(resp)
	if strings.Contains(low, "unknown request") || strings.Contains(low, "could not find") || strings.Contains(low, "no such") {
		return nil, 0, "Tally refused the " + collection + " report request: " + firstChars(strings.Join(strings.Fields(stripTags(resp)), " "), 160)
	}
	out := map[string]string{}
	for _, blk := range tagBlocks(resp, strings.ToUpper(collection)) {
		name := strings.TrimSpace(unescapeXML(tagVal(blk, "F01")))
		if name == "" {
			name = strings.TrimSpace(unescapeXML(tagVal(blk, "NAME")))
		}
		parent := strings.TrimSpace(unescapeXML(tagVal(blk, "F02")))
		if parent == "" {
			parent = strings.TrimSpace(unescapeXML(tagVal(blk, "F03")))
		}
		if parentIsRoot(parent) {
			parent = ""
		}
		if name == "" || (parent == "" && !keepParentless) {
			continue
		}
		out[strings.ToLower(name)] = parent
	}
	if len(out) == 0 {
		return nil, 0, "the " + collection + " report reply carried no row with a parent"
	}
	return out, len(out), ""
}

// ---------------------------------------------------------------------------
// 1.140: group aur ledger, Tally ki apni COLLECTION + FETCH se.
//
// Ye shakal kisi tool ki TDL nahi hai, balki wahi hai jo do chalte hue Tally
// tools bhejte hain (TallyPy tally_ledgers.py, aur tally-mcp-server ki
// definition.mts): ek COLLECTION, TYPE Group ya Ledger, aur FETCH me plain
// field naam - koi $ nahi, koi report/form/part/line nahi. Unme Group par
// OpeningBalance aur ClosingBalance bhi maange jaate hain, aur Tally unhe
// seedha de deta hai. Hamne aaj tak group se balance kabhi maanga hi nahi tha.
//
// Isliye ab pehle yahi try hota hai. Report wala raasta (parentsReportRequest)
// peeche hi rehta hai - hata nahi rahe.

// GROUP_CLOSING: group ka closing balance, jaisa Tally ne bheja. Abhi sirf
// saboot ke liye rakha jaata hai; Balance Sheet abhi bhi ledgers ke balance se
// banti hai. Jab tak ye raasta uski machine par saabit na ho, ise screen ka
// hisaab nahi banaya jaata.
var (
	GROUP_CLOSING    = map[string]string{}
	GROUP_BALANCES   = 0
	GROUP_FETCH_NOTE = ""
)

// groupFields: wahi list jo chalte hue tools maangte hain. Nature aur teen
// flags Tally ke apne hain - inhi se pata chalta hai kaunsa group P&L ka hai.
var groupFields = []string{
	"Name", "Parent", "Nature", "IsRevenue", "IsDeemedPositive",
	"AffectsGrossProfit", "OpeningBalance", "ClosingBalance",
}

// groupsByFetchRequest: ek COLLECTION, TYPE Group, FETCH ke saath.
func groupsByFetchRequest() string {
	return collExport("MunshiGroups", "Group", strings.Join(groupFields, ", "))
}

// ledgerParentsByFetchRequest: wahi cheez Ledger ke liye - naam aur parent.
func ledgerParentsByFetchRequest() string {
	return collExport("MunshiLedgers", "Ledger", "Name, Parent")
}

// readGroupsByFetch: group -> parent, aur saath me group ke closing balance.
func readGroupsByFetch() (map[string]string, int, string) {
	body := groupsByFetchRequest()
	if err := validateTallyRequest(body); err != nil {
		return nil, 0, "the group fetch request did not pass the pre-send check, so it was not sent: " + firstChars(err.Error(), 140)
	}
	resp, err := tallyPostQuiet(body, "text/xml", 20*time.Second)
	if err != nil {
		return nil, 0, "Tally did not answer the group fetch request: " + firstChars(err.Error(), 140)
	}
	if strings.TrimSpace(resp) == "" {
		return nil, 0, "Tally sent an empty answer for the group fetch request"
	}
	low := strings.ToLower(resp)
	if strings.Contains(low, "unknown request") || strings.Contains(low, "could not find") || strings.Contains(low, "no such") {
		return nil, 0, "Tally refused the group fetch request: " + firstChars(strings.Join(strings.Fields(stripTags(resp)), " "), 160)
	}
	out, closing := parseGroupFetchReply(resp)
	if len(out) == 0 {
		return nil, 0, "the group fetch reply carried no group block"
	}
	GROUP_CLOSING = closing
	GROUP_BALANCES = len(closing)
	if len(closing) == 0 {
		GROUP_FETCH_NOTE = "Tally sent " + itoa(len(out)) + " groups but no closing balance for any of them"
	} else {
		GROUP_FETCH_NOTE = ""
	}
	return out, len(out), ""
}

// readLedgerParentsByFetch: ledger -> parent, COLLECTION + FETCH se.
func readLedgerParentsByFetch() (map[string]string, int, string) {
	body := ledgerParentsByFetchRequest()
	if err := validateTallyRequest(body); err != nil {
		return nil, 0, "the ledger fetch request did not pass the pre-send check, so it was not sent: " + firstChars(err.Error(), 140)
	}
	resp, err := tallyPostQuiet(body, "text/xml", 20*time.Second)
	if err != nil {
		return nil, 0, "Tally did not answer the ledger fetch request: " + firstChars(err.Error(), 140)
	}
	if strings.TrimSpace(resp) == "" {
		return nil, 0, "Tally sent an empty answer for the ledger fetch request"
	}
	low := strings.ToLower(resp)
	if strings.Contains(low, "unknown request") || strings.Contains(low, "could not find") || strings.Contains(low, "no such") {
		return nil, 0, "Tally refused the ledger fetch request: " + firstChars(strings.Join(strings.Fields(stripTags(resp)), " "), 160)
	}
	out := parseLedgerFetchReply(resp)
	if len(out) == 0 {
		return nil, 0, "the ledger fetch reply carried no ledger with a parent"
	}
	return out, len(out), ""
}

// parseGroupFetchReply: group ka jawab - naam -> parent, aur naam -> closing
// balance. Element ke naam se, position se nahi. "Primary" root hai, isliye
// khaali.
func parseGroupFetchReply(resp string) (map[string]string, map[string]string) {
	parents := map[string]string{}
	closing := map[string]string{}
	for _, blk := range tagBlocks(resp, "GROUP") {
		name := strings.TrimSpace(unescapeXML(attrStr(blk, "NAME")))
		if name == "" {
			name = strings.TrimSpace(unescapeXML(tagVal(blk, "NAME")))
		}
		if name == "" {
			continue
		}
		parent := strings.TrimSpace(unescapeXML(tagVal(blk, "PARENT")))
		if parentIsRoot(parent) {
			parent = ""
		}
		parents[name] = parent
		if b := strings.TrimSpace(unescapeXML(tagVal(blk, "CLOSINGBALANCE"))); b != "" {
			closing[name] = b
		}
	}
	return parents, closing
}

// parseLedgerFetchReply: ledger ka jawab - chhota naam -> parent. Jis ledger
// ka parent khaali hai wo ginti me nahi aata (Tally ne group nahi bheja).
func parseLedgerFetchReply(resp string) map[string]string {
	out := map[string]string{}
	for _, blk := range tagBlocks(resp, "LEDGER") {
		name := strings.TrimSpace(unescapeXML(attrStr(blk, "NAME")))
		if name == "" {
			name = strings.TrimSpace(unescapeXML(tagVal(blk, "NAME")))
		}
		parent := strings.TrimSpace(unescapeXML(tagVal(blk, "PARENT")))
		if parentIsRoot(parent) {
			parent = ""
		}
		if name == "" || parent == "" {
			continue
		}
		out[strings.ToLower(name)] = parent
	}
	return out
}

// ---- 1.160: jo ledger kisi bhi bulk jawab me nahi aaya, use naam se poochho ----
//
// Rajiv ke PC par 227 me se 36 ledger bina group ke reh jaate hain: na List of
// Accounts me unka PARENT aata hai, na bulk ledger fetch me wo naam aata hai.
// Inke liye Tally ka apna "Ledger" export, ek-ek naam se - wahi jawab jisme
// PARENT hota hai. Cap lagaya gaya hai taaki ek kharab book poori sync na roke.

// 1.383: pehle 40 par cap tha - usse zyada bina group wale ledger chup-chaap
// bina group ke reh jaate the. Ab cap nahi: sab poochhe jaate hain, par ek
// samay-seema hai taaki kharab book poora sync na roke. Jo samay khatam hone
// tak bache, wo "still" me wapas jaate hain aur log me naam se likhe jaate hain.
const parentLookupBudget = 90 * time.Second

func ledgerByNameRequest(name string) string {
	sv := svBlock()
	if strings.Contains(sv, "</STATICVARIABLES>") {
		sv = strings.Replace(sv, "</STATICVARIABLES>", "<LEDGERNAME>"+xesc(name)+"</LEDGERNAME></STATICVARIABLES>", 1)
	} else {
		sv += "<STATICVARIABLES><LEDGERNAME>" + xesc(name) + "</LEDGERNAME></STATICVARIABLES>"
	}
	return `<ENVELOPE><HEADER><VERSION>1</VERSION><TALLYREQUEST>Export</TALLYREQUEST><TYPE>Data</TYPE><ID>Ledger</ID></HEADER><BODY><DESC>` + sv + `</DESC></BODY></ENVELOPE>`
}

// readOneLedgerParent: ek naam ka parent. Khaali = Tally ne kuch nahi diya.
func readOneLedgerParent(name string) string {
	body := ledgerByNameRequest(name)
	if err := validateTallyRequest(body); err != nil {
		return ""
	}
	resp, err := tallyPostQuiet(body, "text/xml", 5*time.Second)
	if err != nil || strings.TrimSpace(resp) == "" {
		return ""
	}
	if reportLooksRefused(resp) {
		return ""
	}
	for _, blk := range tagBlocks(resp, "LEDGER") {
		p := strings.TrimSpace(unescapeXML(tagVal(blk, "PARENT")))
		if p != "" {
			return p
		}
	}
	return ""
}

// fillParentsByName: bina group wale ledgers ke liye naam se poochhta hai.
// Lautata hai: kitne bhare, aur kaun bache.
func fillParentsByName(ledgers []map[string]string) (int, []string) {
	var missing []string
	for _, r := range ledgers {
		if strings.TrimSpace(pick(r, "parent", "parentgroup", "primarygroup")) != "" {
			continue
		}
		if n := strings.TrimSpace(pick(r, "name", "ledgername")); n != "" {
			missing = append(missing, n)
		}
	}
	if len(missing) == 0 {
		return 0, nil
	}
	filled := 0
	still := []string{}
	deadline := time.Now().Add(parentLookupBudget)
	for _, name := range missing {
		if time.Now().After(deadline) {
			// samay khatam: baaki naam bina group ke, par gum nahi - naam ke saath wapas
			still = append(still, name)
			continue
		}
		p := readOneLedgerParent(name)
		if p == "" {
			still = append(still, name)
			continue
		}
		for _, r := range ledgers {
			if strings.EqualFold(strings.TrimSpace(pick(r, "name", "ledgername")), name) {
				r["parent"] = p
				break
			}
		}
		filled++
	}
	return filled, still
}

// ---- 1.160: closing balances ek COLLECTION + FETCH se ----
//
// "List of Accounts" Tally ka built-in collection hai. Built-in sirf naam deta
// hai; usme closing balance maanga hi nahi ja sakta. Dummy book par wo balance
// de deta tha kyunki mock usme balance daal deta hai - isliye fixture pass tha
// aur asli PC par balance khaali. Ab wahi shakal jo groups ke liye chalti hai:
// ek COLLECTION, TYPE Ledger, FETCH me Name, Parent, ClosingBalance.

var ledgerFields = []string{"Name", "Parent", "ClosingBalance", "OpeningBalance"}

func ledgersByFetchRequest() string {
	return collExport("MunshiLedgersBal", "Ledger", strings.Join(ledgerFields, ", "))
}

// readLedgersByFetch: ledger rows - naam, parent, closing balance.
func readLedgersByFetch() ([]map[string]string, string) {
	body := ledgersByFetchRequest()
	if err := validateTallyRequest(body); err != nil {
		return nil, "the ledger balance fetch did not pass the pre-send check: " + firstChars(err.Error(), 140)
	}
	resp, err := tallyPostQuiet(body, "text/xml", 25*time.Second)
	if err != nil {
		return nil, "Tally did not answer the ledger balance fetch: " + firstChars(err.Error(), 140)
	}
	if strings.TrimSpace(resp) == "" {
		return nil, "Tally sent an empty answer for the ledger balance fetch"
	}
	if reportLooksRefused(resp) {
		return nil, "Tally refused the ledger balance fetch: " + firstChars(strings.Join(strings.Fields(stripTags(resp)), " "), 160)
	}
	var out []map[string]string
	for _, blk := range tagBlocks(resp, "LEDGER") {
		name := strings.TrimSpace(unescapeXML(attrStr(blk, "NAME")))
		if name == "" {
			name = strings.TrimSpace(unescapeXML(tagVal(blk, "NAME")))
		}
		if name == "" {
			continue
		}
		row := map[string]string{"name": name}
		if p := strings.TrimSpace(unescapeXML(tagVal(blk, "PARENT"))); p != "" {
			row["parent"] = p
		}
		if c := strings.TrimSpace(unescapeXML(tagVal(blk, "CLOSINGBALANCE"))); c != "" {
			row["closingbalance"] = c
		}
		if o := strings.TrimSpace(unescapeXML(tagVal(blk, "OPENINGBALANCE"))); o != "" {
			row["openingbalance"] = o
		}
		out = append(out, row)
	}
	if len(out) == 0 {
		return nil, "the ledger balance fetch reply carried no ledger block"
	}
	return out, ""
}

// rowsHaveBalances: kitni rows ke paas closing balance hai.
func rowsHaveBalances(rows []map[string]string) int {
	n := 0
	for _, r := range rows {
		if strings.TrimSpace(pick(r, "closingbalance", "closing_balance", "closing")) != "" {
			n++
		}
	}
	return n
}

// 1.175: ek ledger ka group, jitna Tally ne is sync me bataya. Khaali matlab
// Tally ne us ledger ka group nahi bheja - aise ledger ko party nahi maana
// jaata (Top parties, Outstanding, ageing - teenon ek hi population hain).
func groupOfLedger(name string) string {
	n := strings.TrimSpace(name)
	if n == "" {
		return ""
	}
	if g, ok := LEDGER_PARENT[n]; ok {
		return strings.TrimSpace(g)
	}
	for k, v := range LEDGER_PARENT {
		if strings.EqualFold(strings.TrimSpace(k), n) {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// ledgerParentCopy: LEDGER_PARENT ki ek copy, lock ke andar. Jo raasta ise
// padhta hai (scan ka ledger list) uske liye - warna sync ke beech panic.
func ledgerParentCopy() map[string]string {
	ledgerParentMu.RLock()
	defer ledgerParentMu.RUnlock()
	out := make(map[string]string, len(LEDGER_PARENT))
	for k, v := range LEDGER_PARENT {
		out[k] = v
	}
	return out
}

// setLedgerParent: naya map ek saath, lock ke andar.
func setLedgerParent(m map[string]string) {
	ledgerParentMu.Lock()
	LEDGER_PARENT = m
	ledgerParentMu.Unlock()
}
