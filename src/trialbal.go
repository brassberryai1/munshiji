package main

// 1.137: balance ka bharosa Collection ke ClosingBalance par nahi.
// quirks.md #5: bade multi-year book me wo khaali aata hai; #5a: poore book ka
// balance maangna Tally ko minute bhar ke liye jam kar deta hai, aur phir har
// naya request queue me intezaar karta hai. Isliye Trial Balance report export
// - date range ke saath, 5 minute ka timeout, aur timeout par koi retry nahi
// (retry se queue aur bhaari hoti hai).

import (
	"fmt"
	"strings"
	"time"
)

// trialBalanceRequest: Tally ka apna Trial Balance report, XML me.
func trialBalanceRequest() string {
	return `<?xml version="1.0" encoding="utf-8"?><ENVELOPE><HEADER><VERSION>1</VERSION><TALLYREQUEST>Export</TALLYREQUEST><TYPE>Data</TYPE><ID>Trial Balance</ID></HEADER><BODY><DESC>` + reportSVBlock() + `</DESC></BODY></ENVELOPE>`
}

// TBRowOne: ek ledger ka closing balance report se.
type TBRowOne struct {
	Name   string
	Amount float64 // positive
	Dr     bool
}

// parseTrialBalance: report ka jawab. Do shakal aati hain - ledger block jisme
// DSPCLDRAMT/DSPCLCRAMT hote hain, aur DSPACCNAME/DSPDISPNAME wala block.
// Dono padhe jaate hain, element ke naam se, position se nahi.
func parseTrialBalance(xml string) []TBRowOne {
	var out []TBRowOne
	add := func(name string, dr, cr float64) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		if dr == 0 && cr == 0 {
			return
		}
		if dr >= cr {
			out = append(out, TBRowOne{Name: name, Amount: round2(dr - cr), Dr: true})
		} else {
			out = append(out, TBRowOne{Name: name, Amount: round2(cr - dr), Dr: false})
		}
	}
	for _, blk := range tagBlocks(xml, "LEDGER") {
		name := strings.TrimSpace(unescapeXML(attrStr(blk, "NAME")))
		if name == "" {
			name = strings.TrimSpace(tagVal(blk, "DSPDISPNAME"))
		}
		if name == "" {
			name = strings.TrimSpace(tagVal(blk, "NAME"))
		}
		// 1.149: Tally debit ko minus ke saath bhejta hai (-564987.00); dono
		// column positive karke hi taraf tay hoti hai.
		dr := tallyAmt(tagVal(blk, "DSPCLDRAMTA"))
		cr := tallyAmt(tagVal(blk, "DSPCLCRAMTA"))
		if dr == 0 && cr == 0 {
			dr = tallyAmt(tagVal(blk, "DSPCLDRAMT"))
			cr = tallyAmt(tagVal(blk, "DSPCLCRAMT"))
		}
		add(name, dr, cr)
	}
	// Doosri shakal: DSPACCNAME ke andar naam, aur uske aage amount.
	for _, blk := range tagBlocksAfter(xml, "DSPACCNAME") {
		name := strings.TrimSpace(unescapeXML(tagVal(blk, "DSPDISPNAME")))
		if name == "" {
			continue
		}
		dup := false
		for _, r := range out {
			if strings.EqualFold(r.Name, name) {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		// amount usi block me ya uske turant baad wale DSPCLDRAMT me
		dr := tallyAmt(tagVal(blk, "DSPCLDRAMTA"))
		cr := tallyAmt(tagVal(blk, "DSPCLCRAMTA"))
		add(name, dr, cr)
	}
	return out
}

// readBalancesByReport: Trial Balance export, 5 minute, koi retry nahi.
func readBalancesByReport() ([]TBRowOne, string) {
	TB_RAW = ""
	body := trialBalanceRequest()
	resp, err := tallyPostTimeout(body, "text/xml", 5*time.Minute)
	if err != nil {
		return nil, "Tally did not answer the Trial Balance export within 5 minutes: " + firstChars(err.Error(), 140)
	}
	if strings.TrimSpace(resp) == "" {
		return nil, "Tally sent an empty Trial Balance export"
	}
	low := strings.ToLower(resp)
	if strings.Contains(low, "unknown request") || strings.Contains(low, "could not find") || strings.Contains(low, "no such") {
		return nil, "Tally refused the Trial Balance export: " + firstChars(strings.Join(strings.Fields(stripTags(resp)), " "), 160)
	}
	TB_RAW = resp
	rows := parseTrialBalance(resp)
	if len(rows) == 0 {
		return nil, "the Trial Balance export carried no ledger with a balance"
	}
	return rows, ""
}

// attrStr: block ke opening tag se ek attribute (validate.go ka attrOf Node
// leta hai, ye string leta hai).
func attrStr(block, name string) string {
	i := strings.Index(block, ">")
	if i < 0 {
		return ""
	}
	head := block[:i]
	key := name + "=\""
	j := strings.Index(head, key)
	if j < 0 {
		return ""
	}
	rest := head[j+len(key):]
	k := strings.Index(rest, "\"")
	if k < 0 {
		return ""
	}
	return rest[:k]
}

// tagBlocksAfter: DSPACCNAME wale jawab me naam ek block me aur amount uske
// baad aata hai, isliye har block ke saath uske aage ka hissa bhi diya jaata
// hai (400 akshar, jitne me DSPCLDRAMT/DSPCLCRAMT aa jaate hain).
func tagBlocksAfter(xml, tag string) []string {
	var out []string
	blocks := tagBlocks(xml, tag)
	for _, b := range blocks {
		i := strings.Index(xml, b)
		if i < 0 {
			out = append(out, b)
			continue
		}
		end := i + len(b) + 400
		if end > len(xml) {
			end = len(xml)
		}
		out = append(out, xml[i:end])
	}
	return out
}

// SMALL_BOOK_LEDGERS: itne se zyada ledger wale book me collection ke closing
// balance par bharosa nahi kiya jaata (quirks #5a: whole-book balance pull
// Tally ko minute bhar ke liye jam kar deta hai).
const SMALL_BOOK_LEDGERS = 500

// tbRowsAsLedgerRows: report ke rows ko usi shakal me jo baaki app padhta hai.
func tbRowsAsLedgerRows(rows []TBRowOne) []map[string]string {
	out := make([]map[string]string, 0, len(rows))
	for _, r := range rows {
		side := "Cr"
		if r.Dr {
			side = "Dr"
		}
		out = append(out, map[string]string{
			"name":           r.Name,
			"closingbalance": fmt.Sprintf("%.2f %s", r.Amount, side),
		})
	}
	return out
}

// namesWithoutBalances: rows ke closing balance khaali kar do - naam aur group
// waise hi rehte hain. Key hatai nahi jaati, sirf value khaali hoti hai, taaki
// row ledger hi rahe (balance wali row pehchaan me aata hai) par uske paas
// dikhane ke liye koi figure na ho. Jo figure bharose ka nahi, uski jagah
// khaali sach hai; galat number jhooth.
func namesWithoutBalances(rows []map[string]string) []map[string]string {
	for _, r := range rows {
		for k := range r {
			switch strings.ToLower(strings.TrimSpace(k)) {
			case "closing", "closingbalance", "closingbalanceamount", "closing_balance":
				r[k] = ""
			}
		}
	}
	return rows
}
