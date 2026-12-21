package main

// outstanding150.go - 1.150: Outstanding Tally ki apni report se.
//
// Pehle Outstanding sirf List of Accounts ke ledger balance se banta tha, aur
// wo bhi sirf tab jab ledger ka seedha group "Sundry Debtors" ho. Rajiv ke PC
// par List of Accounts 0 rows deta hai, isliye Outstanding gayab tha.
//
// Ab sync me do koshish, ek-ek baar, koi retry nahi:
//  1. Tally ki "Bills Receivable" / "Bills Payable" report (bill-wise, date,
//     due date ke saath) - jaisa Tally ka Outstanding screen dikhata hai.
//  2. Wo khaali aaye to "Group Summary" of Sundry Debtors / Sundry Creditors -
//     party-wise closing, bina bill ke.
// Dono na aaye to purana raasta (ledger balances), ab group chain ke saath:
// Sundry Debtors ke sub-group ki parties bhi gini jaati hain.

import (
	"strconv"
	"strings"
	"time"
)

var OUTSTANDING_NOTE []string

func billsRequest(id string) string {
	return `<?xml version="1.0" encoding="utf-8"?><ENVELOPE><HEADER><VERSION>1</VERSION><TALLYREQUEST>Export</TALLYREQUEST><TYPE>Data</TYPE><ID>` + xesc(id) + `</ID></HEADER><BODY><DESC>` + reportSVBlock() + `</DESC></BODY></ENVELOPE>`
}

func groupSummaryRequest(group string) string {
	sv := strings.Replace(reportSVBlock(), "</STATICVARIABLES>", "<GROUPNAME>"+xesc(group)+"</GROUPNAME></STATICVARIABLES>", 1)
	return `<?xml version="1.0" encoding="utf-8"?><ENVELOPE><HEADER><VERSION>1</VERSION><TALLYREQUEST>Export</TALLYREQUEST><TYPE>Data</TYPE><ID>Group Summary</ID></HEADER><BODY><DESC>` + sv + `</DESC></BODY></ENVELOPE>`
}

// tallyDateYMD: "1-Apr-26", "01-Apr-2026", "20260401" -> "20260401".
func tallyDateYMD(s string) string {
	s = strings.TrimSpace(s)
	if _, ok := tdate(s); ok && len(s) == 8 {
		return s
	}
	p := strings.Split(strings.ReplaceAll(s, " ", "-"), "-")
	if len(p) != 3 {
		return ""
	}
	d, e1 := strconv.Atoi(p[0])
	y, e2 := strconv.Atoi(p[2])
	if e1 != nil || e2 != nil || d < 1 || d > 31 {
		return ""
	}
	if y < 100 {
		y += 2000
	}
	months := "janfebmaraprmayjunjulaugsepoctnovdec"
	mm := strings.ToLower(p[1])
	if len(mm) < 3 {
		return ""
	}
	i := strings.Index(months, mm[:3])
	if i < 0 || i%3 != 0 {
		return ""
	}
	return time.Date(y, time.Month(i/3+1), d, 0, 0, 0, 0, time.UTC).Format("20060102")
}

// parseBillsReport: Tally ki Bills Receivable/Payable export. Har bill
// <BILLFIXED> (date, ref, party) ke baad <BILLCL> (baaki rakam), <BILLDUE>.
func parseBillsReport(xml string) []map[string]string {
	var out []map[string]string
	parts := strings.Split(xml, "<BILLFIXED>")
	for _, p := range parts[1:] {
		party := strings.TrimSpace(unescapeXML(tagVal(p, "BILLPARTY")))
		if party == "" {
			continue
		}
		amt := tallyAmt(tagVal(p, "BILLCL"))
		// 1.203: poora chuka bill (BILLCL 0) phenka nahi jaata - uski line
		// "Nil" padhni hai. Jod me uski rakam 0 hi hai.
		row := map[string]string{
			"party":  party,
			"bill":   strings.TrimSpace(unescapeXML(tagVal(p, "BILLREF"))),
			"amount": strconv.FormatFloat(amt, 'f', 2, 64),
		}
		if d := tallyDateYMD(tagVal(p, "BILLDATE")); d != "" {
			row["billdate"] = d
		}
		if d := tallyDateYMD(tagVal(p, "BILLDUE")); d != "" {
			row["billduedate"] = d
		}
		out = append(out, row)
	}
	return out
}

// groupSummaryParties: Group Summary ki lines -> party rows. Debtors ke liye
// sirf Dr balance (lena), creditors ke liye sirf Cr (dena). Ulta balance
// (advance) outstanding nahi hai, isliye nahi gina jaata.
func groupSummaryParties(xml string, debtorSide bool) []map[string]string {
	var out []map[string]string
	for _, l := range parseTBLines(xml) {
		net := round2(l.Dr - l.Cr)
		if !debtorSide {
			net = -net
		}
		if net <= 0 {
			continue
		}
		out = append(out, map[string]string{"party": l.Name, "amount": strconv.FormatFloat(net, 'f', 2, 64)})
	}
	return out
}

// sideOfGroup: Tally ka group kis taraf ka hai. Naam se kuch andaza nahi -
// sirf Tally ne jo group bheja hai, aur uske parents.
func sideOfGroup(group string) string {
	g := strings.ToLower(strings.TrimSpace(group))
	if g == "" {
		return ""
	}
	for _, t := range []string{"sundry debtors", "current assets", "fixed assets", "cash-in-hand",
		"cash in hand", "bank accounts", "stock-in-hand", "stock in hand", "deposits", "loans & advances (asset)"} {
		if underGroup(g, t) {
			return "debtor"
		}
	}
	for _, t := range []string{"sundry creditors", "current liabilities", "duties & taxes", "provisions",
		"loans (liability)", "secured loans", "unsecured loans", "capital account",
		"reserves & surplus", "suspense a/c", "bank od a/c", "branch/divisions"} {
		if underGroup(g, t) {
			return "creditor"
		}
	}
	return ""
}

// keepSide: ek taraf ki list me sirf wahi party rakho jiska group Tally me usi
// taraf ka hai. 1.189: T V H MULKHAND Sundry Creditors me hai par Tally ki
// Bills Receivable report usko "lene wale" me daal deti hai - aisa ledger
// collect list me nahi aana chahiye. Group na mile to party hataayi nahi jaati
// (bina group ke ilzaam nahi lagate), bas note me likh diya jaata hai.
func keepSide(rows []map[string]string, debtorSide bool) []map[string]string {
	want := "debtor"
	if !debtorSide {
		want = "creditor"
	}
	var out []map[string]string
	moved := map[string]string{}
	unknown := map[string]bool{}
	for _, r := range rows {
		party := strings.TrimSpace(r["party"])
		g := groupOfLedger(party)
		side := sideOfGroup(g)
		if side != "" && side != want {
			if _, done := moved[party]; !done {
				moved[party] = g
			}
			continue
		}
		if side == "" {
			unknown[party] = true
		}
		out = append(out, r)
	}
	for party, g := range moved {
		OUTSTANDING_NOTE = append(OUTSTANDING_NOTE, party+" is in \""+g+"\" in Tally, so it is not on this side; it is shown on the other side.")
	}
	for party := range unknown {
		OUTSTANDING_NOTE = append(OUTSTANDING_NOTE, party+": Tally did not send this ledger's group in this sync, so its side could not be checked.")
	}
	return out
}

// readOutstandingOnce: sync ke andar ek baar (offline/file import me nahi).
func readOutstandingOnce() (rec, pay []map[string]string) {
	OUTSTANDING_NOTE = nil
	if isOffline() || IMPORT_FILE != "" {
		return nil, nil
	}
	one := func(billsID, group string, debtorSide bool) []map[string]string {
		if resp, err := tallyPostQuiet(billsRequest(billsID), "text/xml", 2*time.Minute); err == nil && !reportLooksRefused(resp) {
			if rows := parseBillsReport(resp); len(rows) > 0 {
				logSync("Outstanding: " + billsID + " gave " + strconv.Itoa(len(rows)) + " open bills")
				return rows
			}
		}
		if resp, err := tallyPostQuiet(groupSummaryRequest(group), "text/xml", 2*time.Minute); err == nil && !reportLooksRefused(resp) {
			if rows := groupSummaryParties(resp, debtorSide); len(rows) > 0 {
				logSync("Outstanding: " + billsID + " gave no bills; " + group + " gave " + strconv.Itoa(len(rows)) + " parties (party-wise, no bill detail)")
				OUTSTANDING_NOTE = append(OUTSTANDING_NOTE, group+": party-wise from Tally's Group Summary (Tally sent no bill-wise detail).")
				return rows
			}
		}
		logSync("Outstanding: Tally gave neither " + billsID + " nor the " + group + " summary")
		return nil
	}
	rec = one("Bills Receivable", "Sundry Debtors", true)
	pay = one("Bills Payable", "Sundry Creditors", false)
	// 1.189: Tally ki report jo bhi de, group Tally ka hi faisla hai.
	rec = keepSide(rec, true)
	pay = keepSide(pay, false)
	return
}

// underGroup: group (ya uska koi parent) target hai? Sub-group bhi gina jaata hai.
func underGroup(group, target string) bool {
	cur := strings.TrimSpace(group)
	seen := map[string]bool{}
	for i := 0; i < 12 && cur != ""; i++ {
		k := strings.ToLower(cur)
		if k == target {
			return true
		}
		if seen[k] {
			break
		}
		seen[k] = true
		nxt := ""
		for g, p := range GROUP_PARENTS {
			if strings.EqualFold(g, cur) {
				nxt = p
				break
			}
		}
		cur = strings.TrimSpace(nxt)
	}
	return false
}
