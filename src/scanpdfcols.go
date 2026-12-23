package main

// 1.264: bank PDF ka asli layout - column se padhna.
//
// Rajiv ke Kotak statement me:
//   - har row: serial, tareekh ("01 Nov 2026"), vivaran, Chq/Ref, phir
//     Withdrawal YA Deposit (dono me se ek hi bhara hota hai), phir Balance.
//   - vivaran do ya teen line me toot kar aata hai; aisi line ko upar wali row
//     me jodna hai, nayi row nahi banana.
//   - rakam Indian grouping me: 1,21,826.00 - commas hata kar padhna hai.
//   - opening balance apni hi row hai.
//   - har page par header dobara aata hai, aur aakhir me boilearplate
//     (footers, "Commonly Used Narrations") hota hai - wo transaction nahi.
//
// Isliye yahan column ki jagah se padhte hain, line ke text se nahi: header ki
// jagah har page par thodi badalti hai, isliye har page ke header se seemayein
// dobara nikaalte hain, aur har rakam ko uske sabse nazdeek column me daalte
// hain.

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

type stmtCols struct {
	descStart int
	chqStart  int
	wEnd      int
	dEnd      int
	bEnd      int
}

var (
	colRowStart = regexp.MustCompile(`^\s*(\d{1,4})\s{1,}(\d{1,2}\s+[A-Za-z]{3}\s+\d{4})\s+(.*)$`)
	colMoney    = regexp.MustCompile(`\d[\d,]*\.\d{2}`)
)

// headerCols: header line se column ki seemayein. Nahi mili to ok=false.
func headerCols(line string) (stmtCols, bool) {
	l := strings.ToLower(line)
	if !strings.Contains(l, "withdrawal") || !strings.Contains(l, "deposit") || !strings.Contains(l, "balance") {
		return stmtCols{}, false
	}
	idxEnd := func(sub string) int {
		i := strings.Index(l, sub)
		if i < 0 {
			return -1
		}
		j := i + len(sub)
		// "withdrawal (dr.)" jaisa poora token bhi le lo
		for j < len(line) && (line[j] == ' ' || line[j] == ')') {
			if line[j] == ')' {
				j++
				break
			}
			j++
		}
		return j
	}
	c := stmtCols{
		descStart: strings.Index(l, "description"),
		chqStart:  strings.Index(l, "chq"),
		wEnd:      idxEnd("withdrawal"),
		dEnd:      idxEnd("deposit"),
		bEnd:      idxEnd("balance"),
	}
	if c.wEnd < 0 || c.dEnd < 0 || c.bEnd < 0 || c.chqStart < 0 || c.descStart < 0 {
		return stmtCols{}, false
	}
	return c, true
}

// looksLikeRef: ek akela token jo reference number jaisa hai, vivaran nahi.
func looksLikeRef(t string) bool {
	if t == "" || strings.ContainsAny(t, " /:,") {
		return false
	}
	digits := 0
	for _, r := range t {
		if r >= '0' && r <= '9' {
			digits++
		}
	}
	return digits >= 2 && digits*2 >= len(t)
}

// isPageFurniture: page ka header/footer ya boilearplate - transaction nahi.
func isPageFurniture(low string) bool {
	for _, k := range []string{
		"account statement", "account no.", "account type", "account status",
		"current account transactions", "branch ", "micr", "ifsc", "crn ",
		"ckyc", "nominee", "currency ", "statement generated on", "page ",
		"spice house", "commonly used narration", "keeping you informed",
		"rbi mandate", "goods and services tax", "deposit insurance",
		"account summary", "statement summary", "closing balance", "end of statement",
	} {
		if strings.Contains(low, k) {
			return true
		}
	}
	// "01 Nov 2026 - 30 Nov 2026" jaisi range line
	if strings.Contains(low, " - ") && strings.Count(low, " 2026") >= 2 {
		return true
	}
	return false
}

// chqAt: is line me Chq/Ref column kahan se shuru hota hai. Header ki jagah
// har page par thodi khisakti hai, isliye line me hi dekhte hain - 60 se 90 ke
// beech pehla asli akshar. Na mile to header wali jagah se pehle tak.
func (c stmtCols) chqAt(line string) int {
	from := c.chqStart - 8
	if from < 0 {
		from = 0
	}
	to := c.chqStart + 22
	if to > len(line) {
		to = len(line)
	}
	for i := from; i < to; i++ {
		if line[i] != ' ' && line[i] != '\t' {
			return i
		}
	}
	if c.chqStart-3 < len(line) {
		return c.chqStart - 3
	}
	return len(line)
}

// moneyTokens: line me har rakam aur uski jagah.
type moneyTok struct {
	start, end int
	val        float64
}

func moneyTokens(line string) []moneyTok {
	var out []moneyTok
	for _, m := range colMoney.FindAllStringIndex(line, -1) {
		v, ok := parseAmount(line[m[0]:m[1]])
		if !ok {
			continue
		}
		out = append(out, moneyTok{start: m[0], end: m[1], val: v})
	}
	return out
}

// colOf: rakam kis column ki hai - uske ANT ka sabse nazdeek header ka ant.
// 0 = withdrawal, 1 = deposit, 2 = balance, -1 = kisi ka nahi.
func (c stmtCols) colOf(t moneyTok) int {
	best, bestD := -1, 99
	for i, e := range []int{c.wEnd, c.dEnd, c.bEnd} {
		d := t.end - e
		if d < 0 {
			d = -d
		}
		if d < bestD {
			best, bestD = i, d
		}
	}
	if bestD > 12 {
		return -1
	}
	return best
}

// parseStatementColumns: column layout wala PDF text. rows mile to ok=true.
func parseStatementColumns(lines []string) (stmtResult, bool) {
	res := stmtResult{Kind: "pdf"}
	var cols stmtCols
	inTable := false
	stopped := false
	cur := -1 // res.Rows me chalu row
	for _, raw := range lines {
		line := strings.TrimRight(raw, " \t")
		if strings.TrimSpace(line) == "" {
			continue
		}
		low := strings.ToLower(line)
		if strings.Contains(low, "commonly used narration") {
			stopped = true
			break
		}
		if stopped {
			continue
		}
		if c, ok := headerCols(line); ok {
			cols, inTable = c, true
			cur = -1
			continue
		}
		if strings.Contains(low, "statement generated on") || strings.HasPrefix(strings.TrimSpace(low), "page ") {
			continue
		}
		if !inTable {
			continue
		}
		toks := moneyTokens(line)
		if m := colRowStart.FindStringSubmatch(line); m != nil {
			sr := stmtRow{Line: len(res.Rows) + 1, Raw: strings.TrimSpace(line)}
			sr.Date = parseDateWords(m[2])
			// Vivaran tareekh ke turant baad shuru hota hai aur Chq/Ref
			// column se pehle khatam - header ki jagah par bharosa nahi,
			// kyunki wo har page par thodi khisakti hai.
			descFrom := strings.Index(line, m[2]) + len(m[2]) + 1
			descTo := cols.chqAt(line)
			if descTo > len(line) {
				descTo = len(line)
			}
			if descFrom < 0 || descFrom > descTo {
				descFrom = descTo
			}
			desc := strings.TrimSpace(line[descFrom:descTo])
			sr.Narration = strings.Join(strings.Fields(desc), " ")
			for _, t := range toks {
				switch cols.colOf(t) {
				case 0:
					sr.Debit = t.val
				case 1:
					sr.Credit = t.val
				case 2:
					sr.Balance, sr.HasBal = t.val, true
				}
			}
			if sr.Date == "" {
				sr.Problem = "the date on this line could not be read"
			}
			res.Rows = append(res.Rows, sr)
			cur = len(res.Rows) - 1
			continue
		}
		// Opening balance: apni row, transaction nahi.
		if strings.Contains(low, "opening balance") || strings.Contains(low, "brought forward") || strings.Contains(low, "b/f") {
			for _, t := range toks {
				if cols.colOf(t) == 2 && !res.HasOpen {
					res.Opening, res.HasOpen = t.val, true
				}
			}
			cur = -1
			continue
		}
		if strings.Contains(low, "closing balance") || strings.Contains(low, "carried forward") || strings.Contains(low, "c/f") {
			for _, t := range toks {
				if cols.colOf(t) == 2 && !res.HasClose {
					res.Closing, res.HasClose = t.val, true
				}
			}
			cur = -1
			continue
		}
		// Vivaran ki agli line: rakam nahi, serial nahi - upar wali row me jodo.
		// Page ka header/footer aisi line jaisa dikhta hai, isliye pehle use
		// chhodte hain - warna wo vivaran me ghus jaata hai.
		if cur >= 0 && len(toks) == 0 {
			if isPageFurniture(low) {
				continue
			}
			// shuruaat: line ka pehla asli akshar (fixed column nahi, warna
			// word beech se kat jaata hai)
			from := 0
			for from < len(line) && (line[from] == ' ' || line[from] == '\t') {
				from++
			}
			end := cols.chqAt(line)
			if end > len(line) {
				end = len(line)
			}
			if from < end {
				add := strings.Join(strings.Fields(line[from:end]), " ")
				// Chq/Ref ki agli line ("337201010536", "79") vivaran nahi hai.
				if looksLikeRef(add) || len(add) < 2 {
					continue
				}
				if add != "" {
					if res.Rows[cur].Narration != "" {
						res.Rows[cur].Narration += " "
					}
					res.Rows[cur].Narration += add
				}
			}
			continue
		}
		// Aur kuch: rakam wali line par serial nahi mila. Row banane ki koshish
		// mat karo - ginti galat ho jaati hai. Note likh do.
		if len(toks) > 0 && cur >= 0 {
			res.Rows[cur].Problem = "a line after this row had an amount but no date, so it may belong to this row"
		}
	}
	if len(res.Rows) == 0 {
		return res, false
	}
	// occ + totals, wahi niyam jo CSV me
	seen := map[string]int{}
	for i := range res.Rows {
		r := &res.Rows[i]
		k := r.Date + "|" + r.Narration + "|" + strconvAmt(r.Debit) + "|" + strconvAmt(r.Credit) + "|" + strconvAmt(r.Balance)
		r.Occ = seen[k]
		seen[k]++
		res.TotalDr += r.Debit
		res.TotalCr += r.Credit
	}
	if !res.HasClose && len(res.Rows) > 0 && res.Rows[len(res.Rows)-1].HasBal {
		res.Closing, res.HasClose = res.Rows[len(res.Rows)-1].Balance, true
	}
	res.Note = fmt.Sprintf("Read %d rows from the PDF.", len(res.Rows))
	return res, true
}

// indianAmount: 1403323.7 -> "14,03,323.70" - sirf message ke liye.
func indianAmount(v float64) string {
	neg := v < 0
	if neg {
		v = -v
	}
	s := strconv.FormatFloat(v, 'f', 2, 64)
	parts := strings.SplitN(s, ".", 2)
	digits, dec := parts[0], ""
	if len(parts) == 2 {
		dec = parts[1]
	}
	// aakhri 3, phir 2-2
	var out []string
	for len(digits) > 3 {
		out = append([]string{digits[len(digits)-3:]}, out...)
		digits = digits[:len(digits)-3]
		if len(digits) > 2 {
			out = append([]string{digits[len(digits)-2:]}, out...)
			digits = digits[:len(digits)-2]
		}
	}
	out = append([]string{digits}, out...)
	r := strings.Join(out, ",")
	if dec != "" {
		r += "." + dec
	}
	if neg {
		r = "-" + r
	}
	return r
}

// parseStatementRunning: un PDF statements ke liye jahan columns theek se
// nahi khulte (font mapping adhoora ho, ya layout badal jaaye). Har row me
// tareekh, vivaran aur aakhir me do rakamein hoti hain - balance aur us row
// ki rakam. Side balance ki chaal se nikalta hai: balance badha = jama
// (credit), ghata = nikala (debit). Yahi statement khud guarantee karta hai,
// aur yahi humein row-by-row check bhi de deta hai.
func parseStatementRunning(lines []string) (stmtResult, bool) {
	res := stmtResult{Kind: "pdf"}
	prev := 0.0
	havePrev := false
	cur := -1
	rowRe := regexp.MustCompile(`^\s*(\d{1,4})\s+(\d{1,2}\s+[A-Za-z]{3}\s+\d{4})\s*(.*)$`)
	split := regexp.MustCompile(`\s{2,}`)
	for _, raw := range lines {
		line := strings.TrimRight(raw, " \t")
		if strings.TrimSpace(line) == "" {
			continue
		}
		low := strings.ToLower(line)
		if strings.Contains(low, "commonly used narration") {
			break
		}
		toks := moneyTokens(line)
		// opening balance
		if strings.Contains(low, "opening balance") || strings.Contains(low, "brought forward") {
			if len(toks) > 0 && !res.HasOpen {
				res.Opening, res.HasOpen = toks[len(toks)-1].val, true
				prev, havePrev = res.Opening, true
			}
			cur = -1
			continue
		}
		if m := rowRe.FindStringSubmatch(line); m != nil {
			sr := stmtRow{Line: len(res.Rows) + 1, Raw: strings.TrimSpace(line)}
			sr.Date = parseDateWords(m[2])
			rest := strings.TrimSpace(m[3])
			parts := split.Split(rest, -1)
			// aakhir se: balance, phir rakam
			if len(parts) < 2 {
				continue
			}
			bal, okB := parseAmount(parts[len(parts)-1])
			amt, okA := parseAmount(parts[len(parts)-2])
			if !okB || !okA {
				continue
			}
			descParts := parts[:len(parts)-2]
			sr.Narration = strings.Join(strings.Fields(strings.Join(descParts, " ")), " ")
			sr.Balance, sr.HasBal = bal, true
			if havePrev {
				d := bal - prev
				if d > 0 {
					sr.Credit = amt
					if math.Abs(d-amt) > 0.005 {
						sr.Problem = "the balance moves by " + indianAmount(d) + " but the row says " + indianAmount(amt)
					}
				} else if d < 0 {
					sr.Debit = amt
					if math.Abs(-d-amt) > 0.005 {
						sr.Problem = "the balance moves by " + indianAmount(-d) + " but the row says " + indianAmount(amt)
					}
				} else {
					sr.Problem = "this row does not move the balance, so its side could not be read"
				}
			} else {
				sr.Problem = "no opening balance above this row, so its side could not be read"
			}
			prev, havePrev = bal, true
			res.Rows = append(res.Rows, sr)
			cur = len(res.Rows) - 1
			continue
		}
		// vivaran ki agli line
		if cur >= 0 && len(toks) == 0 && !isPageFurniture(low) {
			add := strings.Join(strings.Fields(line), " ")
			if add != "" && !looksLikeRef(add) && len(add) >= 2 {
				if res.Rows[cur].Narration != "" {
					res.Rows[cur].Narration += " "
				}
				res.Rows[cur].Narration += add
			}
		}
	}
	if len(res.Rows) < 2 || !res.HasOpen {
		return res, false
	}
	seen := map[string]int{}
	for i := range res.Rows {
		r := &res.Rows[i]
		k := r.Date + "|" + r.Narration + "|" + strconvAmt(r.Debit) + "|" + strconvAmt(r.Credit) + "|" + strconvAmt(r.Balance)
		r.Occ = seen[k]
		seen[k]++
		res.TotalDr += r.Debit
		res.TotalCr += r.Credit
	}
	if len(res.Rows) > 0 {
		last := res.Rows[len(res.Rows)-1]
		if last.HasBal {
			res.Closing, res.HasClose = last.Balance, true
		}
	}
	res.Note = fmt.Sprintf("Read %d rows from the PDF.", len(res.Rows))
	return res, true
}
