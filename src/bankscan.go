// bankscan.go - bank statement PDF ko rows me padhna, offline.
//
// 1.171. Ye Gemini wala scan nahi hai: bank statement ki PDF isi PC par padhi
// jaati hai, kuch bahar nahi jaata. PDF se text uski jagah (x, y) ke saath
// nikalta hai, kyunki debit aur credit sirf apne column se pehchane jaate hain.
//
// Teen baatein jo is file ka poora matlab hain:
//  1. Har row par tick - bina tick ke koi row books me nahi jaati.
//  2. Ulta direction (credit debit ban gaya ho) balance ki chain se pakda
//     jaata hai, theek kiya jaata hai, aur row par likha jaata hai ki theek
//     kiya gaya - chupchaap nahi.
//  3. Jod bank ke apne opening/closing se milta hai ya nahi - screen par
//     saaf, farq ke saath. Jo screen apna hisaab saabit na kar sake, wo aankde
//     dikhane ke bajaye saaf kehti hai.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// ---------------------------------------------------------------- PDF se jagah ke saath text

type bankRun struct {
	Page int
	X, Y float64
	Text string
}

func pdfPositionedRuns(path string) ([]bankRun, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	fonts := pdfFonts(raw)
	pages := pdfPageStreams(raw)
	if len(pages) == 0 {
		pages = pdfStreams(raw)
	}
	var out []bankRun
	for i, s := range pages {
		for _, r := range textRunsOf(s, fonts) {
			out = append(out, bankRun{Page: i + 1, X: r.X, Y: r.Y, Text: r.Text})
		}
	}
	return out, nil
}

type bankLine struct {
	Page int
	Y    float64
	Runs []bankRun
	Text string
}

// bankLines: ek hi baseline par baithe tukde ek line. Har line ke andar tukde
// baayein se daayein.
func bankLines(runs []bankRun) []bankLine {
	sorted := make([]bankRun, len(runs))
	copy(sorted, runs)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Page != sorted[j].Page {
			return sorted[i].Page < sorted[j].Page
		}
		if absF(sorted[i].Y-sorted[j].Y) > 2.5 {
			return sorted[i].Y > sorted[j].Y
		}
		return sorted[i].X < sorted[j].X
	})
	var lines []bankLine
	for _, r := range sorted {
		if strings.TrimSpace(r.Text) == "" {
			continue
		}
		n := len(lines)
		if n > 0 && lines[n-1].Page == r.Page && absF(lines[n-1].Y-r.Y) <= 2.5 {
			lines[n-1].Runs = append(lines[n-1].Runs, r)
			continue
		}
		lines = append(lines, bankLine{Page: r.Page, Y: r.Y, Runs: []bankRun{r}})
	}
	for i := range lines {
		sort.SliceStable(lines[i].Runs, func(a, b int) bool { return lines[i].Runs[a].X < lines[i].Runs[b].X })
		var sb strings.Builder
		last := 0.0
		for j, r := range lines[i].Runs {
			if j > 0 && r.X-last > 6 {
				sb.WriteByte(' ')
			}
			sb.WriteString(strings.TrimSpace(r.Text))
			last = r.X
		}
		lines[i].Text = strings.Join(strings.Fields(sb.String()), " ")
	}
	return lines
}

// ---------------------------------------------------------------- bank profiles (data)

type bankProfile struct {
	Key      string   `json:"key"`
	Name     string   `json:"name"`
	Keywords []string `json:"keywords"`
	IFSC     []string `json:"ifsc"`
	Layout   string   `json:"layout"` // double | suffix | type
	DateRx   []string `json:"date_rx"`
	Opening  []string `json:"opening_rx"`
	Closing  []string `json:"closing_rx"`
	Debits   []string `json:"debits_rx"`
	Credits  []string `json:"credits_rx"`
}

// builtinBankProfiles: Canara aur ICICI ke naam se, aur ek generic jo har us
// statement par chalta hai jisme column headings saaf likhi hon. Naya bank
// add karna ho to data/bank_profiles.json me ek entry - code chhune ki zaroorat
// nahi, kyunki sab kuch data hai.
func builtinBankProfiles() []bankProfile {
	return []bankProfile{
		{
			Key: "canara", Name: "Canara Bank",
			Keywords: []string{"CANARA BANK", "CANARA", "CNRB"},
			IFSC:     []string{"CNRB"},
			Layout:   "double",
			DateRx:   []string{`^\d{2}[-/.]\d{2}[-/.]\d{4}$`, `^\d{2}[-/.]\d{2}[-/.]\d{2}$`},
			Opening:  []string{`(?i)opening\s+balance[^0-9\-]*([0-9][0-9,]*\.?\d{0,2})`, `(?i)balance\s+b/?f[^0-9\-]*([0-9][0-9,]*\.?\d{0,2})`},
			Closing:  []string{`(?i)closing\s+balance[^0-9\-]*([0-9][0-9,]*\.?\d{0,2})`, `(?i)balance\s+c/?f[^0-9\-]*([0-9][0-9,]*\.?\d{0,2})`},
			Debits:   []string{`(?i)total\s+(?:withdrawal|debit)s?[^0-9\-]*([0-9][0-9,]*\.?\d{0,2})`},
			Credits:  []string{`(?i)total\s+(?:deposit|credit)s?[^0-9\-]*([0-9][0-9,]*\.?\d{0,2})`},
		},
		{
			Key: "icici", Name: "ICICI Bank",
			Keywords: []string{"ICICI BANK", "ICICI", "ICIC0"},
			IFSC:     []string{"ICIC"},
			Layout:   "double",
			DateRx:   []string{`^\d{2}[-/.]\d{2}[-/.]\d{4}$`, `^\d{2}[-/.]\d{2}[-/.]\d{2}$`},
			Opening:  []string{`(?i)opening\s+balance[^0-9\-]*([0-9][0-9,]*\.?\d{0,2})`},
			Closing:  []string{`(?i)closing\s+balance[^0-9\-]*([0-9][0-9,]*\.?\d{0,2})`},
			Debits:   []string{`(?i)total\s+(?:debit|withdrawal)s?[^0-9\-]*([0-9][0-9,]*\.?\d{0,2})`},
			Credits:  []string{`(?i)total\s+(?:credit|deposit)s?[^0-9\-]*([0-9][0-9,]*\.?\d{0,2})`},
		},
		{
			Key: "generic", Name: "Any bank (columns read from the heading)",
			Keywords: []string{},
			Layout:   "double",
			DateRx:   []string{`^\d{2}[-/.]\d{2}[-/.]\d{4}$`, `^\d{2}[-/.]\d{2}[-/.]\d{2}$`, `^\d{2}-[A-Za-z]{3}-\d{4}$`},
			Opening:  []string{`(?i)opening\s+balance[^0-9\-]*([0-9][0-9,]*\.?\d{0,2})`},
			Closing:  []string{`(?i)closing\s+balance[^0-9\-]*([0-9][0-9,]*\.?\d{0,2})`},
			Debits:   []string{`(?i)total\s+(?:debit|withdrawal)s?[^0-9\-]*([0-9][0-9,]*\.?\d{0,2})`},
			Credits:  []string{`(?i)total\s+(?:credit|deposit)s?[^0-9\-]*([0-9][0-9,]*\.?\d{0,2})`},
		},
	}
}

// bankProfiles: builtin + data/bank_profiles.json (jo user ka ho wo aage).
func bankProfiles() []bankProfile {
	profs := builtinBankProfiles()
	p := filepath.Join(privateDir(), "bank_profiles.json")
	if b, err := os.ReadFile(p); err == nil {
		var extra []bankProfile
		if json.Unmarshal(b, &extra) == nil && len(extra) > 0 {
			profs = append(extra, profs...)
		}
	}
	return profs
}

func detectBank(text string, profs []bankProfile) (bankProfile, bool) {
	up := strings.ToUpper(text)
	for _, p := range profs {
		if p.Key == "generic" {
			continue
		}
		for _, kw := range p.Keywords {
			if kw != "" && strings.Contains(up, strings.ToUpper(kw)) {
				return p, true
			}
		}
		for _, f := range p.IFSC {
			if f != "" && regexp.MustCompile(`\b`+f+`[0-9A-Z]{0,6}\b`).MatchString(up) {
				return p, true
			}
		}
	}
	return profs[len(profs)-1], false
}

// ---------------------------------------------------------------- rows

type bankRow struct {
	Index      int     `json:"index"`
	Date       string  `json:"date"`
	Narration  string  `json:"narration"`
	Debit      float64 `json:"debit"`
	Credit     float64 `json:"credit"`
	Balance    float64 `json:"balance"`
	HasBalance bool    `json:"has_balance"`
	Corrected  bool    `json:"corrected"`
	Why        string  `json:"why"`
	Tick       bool    `json:"tick"`
}

type bankTieOut struct {
	Opening      float64 `json:"opening"`
	OpeningFound bool    `json:"opening_found"`
	Closing      float64 `json:"closing"`
	ClosingFound bool    `json:"closing_found"`
	SumDebit     float64 `json:"sum_debit"`
	SumCredit    float64 `json:"sum_credit"`
	Computed     float64 `json:"computed"`
	Diff         float64 `json:"diff"`
	OK           bool    `json:"ok"`
	Note         string  `json:"note"`
	Reversed     bool    `json:"reversed"`
	Unbalanced   int     `json:"unbalanced_rows"`
}

type bankScanResult struct {
	OK        bool       `json:"ok"`
	Error     string     `json:"error"`
	File      string     `json:"file"`
	BankKey   string     `json:"bank_key"`
	BankName  string     `json:"bank_name"`
	Detected  bool       `json:"detected"`
	Rows      []bankRow  `json:"rows"`
	TieOut    bankTieOut `json:"tieout"`
	TextLayer bool       `json:"text_layer"`
	Pages     int        `json:"pages"`
	Warnings  []string   `json:"warnings"`
}

var moneyRx = regexp.MustCompile(`^\(?-?[0-9][0-9,]*\.\d{1,2}\)?$`)

func moneyVal(s string) (float64, bool) {
	t := strings.TrimSpace(s)
	neg := false
	if strings.HasPrefix(t, "(") && strings.HasSuffix(t, ")") {
		neg, t = true, t[1:len(t)-1]
	}
	t = strings.ReplaceAll(t, ",", "")
	if strings.HasPrefix(t, "-") {
		neg, t = true, t[1:]
	}
	v, err := strconv.ParseFloat(t, 64)
	if err != nil {
		return 0, false
	}
	if neg {
		v = -v
	}
	return v, true
}

type colRole int

const (
	colDate colRole = iota
	colNarr
	colDebit
	colCredit
	colBalance
	colType
)

func headerRoles(text string) map[colRole]bool {
	up := strings.ToUpper(text)
	got := map[colRole]bool{}
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(up, w) {
				return true
			}
		}
		return false
	}
	if has("DATE") {
		got[colDate] = true
	}
	if has("NARRATION", "PARTICULARS", "DESCRIPTION", "REMARKS", "TRANSACTION DETAILS") {
		got[colNarr] = true
	}
	if has("WITHDRAWAL", "DEBIT", "DR AMOUNT", "PAID OUT") {
		got[colDebit] = true
	}
	if has("DEPOSIT", "CREDIT", "CR AMOUNT", "PAID IN") {
		got[colCredit] = true
	}
	if has("BALANCE") {
		got[colBalance] = true
	}
	if has("TYPE") {
		got[colType] = true
	}
	return got
}

// parseBankStatement: PDF ke rows. Yahi wo jagah hai jahan "jo dikha wahi
// padha" lagu hota hai - jo samajh nahi aaya wo khaali rehta hai, andaaza nahi.
func parseBankStatement(path string) bankScanResult {
	res := bankScanResult{OK: true, File: filepath.Base(path)}
	runs, err := pdfPositionedRuns(path)
	if err != nil || len(runs) == 0 {
		res.OK, res.Error = false, "This PDF has no text layer. It looks like a scan of paper, so there are no rows to read. Nothing has been guessed."
		return res
	}
	lines := bankLines(runs)
	if len(lines) == 0 {
		res.OK, res.Error = false, "No text could be read out of this PDF."
		return res
	}
	seen := map[int]bool{}
	for _, l := range lines {
		seen[l.Page] = true
	}
	res.Pages, res.TextLayer = len(seen), true
	full := make([]string, len(lines))
	for i, l := range lines {
		full[i] = l.Text
	}
	allText := strings.Join(full, "\n")
	profs := bankProfiles()
	prof, det := detectBank(allText, profs)
	res.BankKey, res.BankName, res.Detected = prof.Key, prof.Name, det
	if !det {
		res.Warnings = append(res.Warnings, "The bank's name was not found in this PDF, so the general column reader was used. The columns are read from the heading line, not from the bank's name.")
	}
	// date pattern: profile ke, warna generic
	dateRx := []*regexp.Regexp{}
	for _, p := range prof.DateRx {
		if re, err := regexp.Compile(p); err == nil {
			dateRx = append(dateRx, re)
		}
	}
	if len(dateRx) == 0 {
		dateRx = append(dateRx, regexp.MustCompile(`^\d{2}[-/.]\d{2}[-/.]\d{2,4}$`))
	}
	isDate := func(s string) bool {
		for _, re := range dateRx {
			if re.MatchString(strings.TrimSpace(s)) {
				return true
			}
		}
		return false
	}
	// heading line: sabse zyada role wali line
	bestIdx, bestScore := -1, 0
	for i, l := range lines {
		if sc := len(headerRoles(l.Text)); sc > bestScore {
			bestIdx, bestScore = i, sc
		}
	}
	if bestScore < 3 {
		res.OK, res.Error = false, "The column headings (date, narration, debit, credit, balance) were not found in this PDF, so the columns cannot be told apart. Nothing has been guessed."
		return res
	}
	cols := map[colRole]float64{}
	for _, r := range lines[bestIdx].Runs {
		up := strings.ToUpper(r.Text)
		switch {
		case strings.Contains(up, "DATE"):
			cols[colDate] = r.X
		case strings.Contains(up, "NARRATION"), strings.Contains(up, "PARTICULARS"), strings.Contains(up, "DESCRIPTION"), strings.Contains(up, "REMARKS"):
			cols[colNarr] = r.X
		case strings.Contains(up, "WITHDRAWAL"), strings.Contains(up, "DEBIT"):
			cols[colDebit] = r.X
		case strings.Contains(up, "DEPOSIT"), strings.Contains(up, "CREDIT"):
			cols[colCredit] = r.X
		case strings.Contains(up, "BALANCE"):
			cols[colBalance] = r.X
		case strings.Contains(up, "TYPE"):
			cols[colType] = r.X
		}
	}
	// debit/credit dono ek hi column me ho (suffix layout) to wo alag hai
	layout := prof.Layout
	if _, okD := cols[colDebit]; !okD {
		if _, okC := cols[colCredit]; okC {
			layout = "suffix"
		}
	}
	// column ke naam se hi role: har amount us column par jaata hai jiska
	// heading uske sabse kareeb hai (x se, kram se nahi).
	roleAt := func(x float64) colRole {
		best, bd := colNarr, 1e9
		for role, cx := range cols {
			if role == colDate || role == colNarr {
				continue
			}
			if d := absF(x - cx); d < bd {
				best, bd = role, d
			}
		}
		return best
	}
	var rows []bankRow
	var cur *bankRow
	started := false
	for i := bestIdx + 1; i < len(lines); i++ {
		l := lines[i]
		if len(l.Runs) == 0 {
			continue
		}
		first := strings.TrimSpace(l.Runs[0].Text)
		if isDate(first) && l.Runs[0].X <= cols[colDate]+40 {
			started = true
			rows = append(rows, bankRow{Date: first})
			cur = &rows[len(rows)-1]
			for _, r := range l.Runs[1:] {
				t := strings.TrimSpace(r.Text)
				if t == "" {
					continue
				}
				if v, ok := moneyVal(t); ok && moneyRx.MatchString(t) {
					switch roleAt(r.X) {
					case colBalance:
						cur.Balance, cur.HasBalance = v, true
					case colCredit:
						cur.Credit += v
					case colDebit:
						cur.Debit += v
					default:
						if cur.Credit == 0 && cur.Debit == 0 {
							cur.Debit = v
						} else {
							cur.Balance, cur.HasBalance = v, true
						}
					}
					continue
				}
				if up := strings.ToUpper(t); up == "DR" || up == "CR" || up == "DEBIT" || up == "CREDIT" {
					if layout == "suffix" && cur.Debit != 0 {
						if strings.HasPrefix(up, "CR") {
							cur.Credit, cur.Debit = cur.Debit, 0
						}
					}
					continue
				}
				if strings.Contains(t, "Opening Balance") || strings.Contains(t, "B/F") || strings.Contains(t, "Brought Forward") {
					continue
				}
				if cur.Narration == "" {
					cur.Narration = t
				} else {
					cur.Narration += " " + t
				}
			}
			continue
		}
		if !started || cur == nil {
			continue
		}
		// continuation line: sirf narration badhti hai
		var extra []string
		for _, r := range l.Runs {
			t := strings.TrimSpace(r.Text)
			if t == "" {
				continue
			}
			if _, ok := moneyVal(t); ok && moneyRx.MatchString(t) {
				continue
			}
			extra = append(extra, t)
		}
		if len(extra) > 0 && len(cur.Narration) < 240 {
			cur.Narration = strings.TrimSpace(cur.Narration + " " + strings.Join(extra, " "))
		}
	}
	// sirf wahi rows jinme kam se kam ek amount hai
	clean := rows[:0]
	for _, r := range rows {
		if r.Debit != 0 || r.Credit != 0 || r.HasBalance {
			clean = append(clean, r)
		}
	}
	rows = clean
	if len(rows) == 0 {
		res.OK, res.Error = false, "The column headings were found, but no dated rows with amounts were read under them. Nothing has been guessed."
		return res
	}
	for i := range rows {
		rows[i].Index = i
	}
	res.Rows = rows
	res.TieOut = bankTieOutFor(rows, allText, prof)
	// direction repair: balance ki chain
	res.Rows, res.TieOut = repairDirections(res.Rows, res.TieOut)
	return res
}

func firstMatch(pats []string, text string) (float64, bool) {
	for _, p := range pats {
		re, err := regexp.Compile(p)
		if err != nil {
			continue
		}
		if m := re.FindStringSubmatch(text); m != nil && len(m) > 1 {
			if v, ok := moneyVal(m[1]); ok {
				return v, true
			}
		}
	}
	return 0, false
}

func bankTieOutFor(rows []bankRow, text string, prof bankProfile) bankTieOut {
	t := bankTieOut{}
	for _, r := range rows {
		t.SumDebit += r.Debit
		t.SumCredit += r.Credit
	}
	if v, ok := firstMatch(prof.Opening, text); ok {
		t.Opening, t.OpeningFound = v, true
	}
	if v, ok := firstMatch(prof.Closing, text); ok {
		t.Closing, t.ClosingFound = v, true
	}
	// opening na mile to pehli row ke balance se peeche chalo - aur likho ki
	// ye bank ka likha hua nahi, humara nikala hua hai
	if !t.OpeningFound && rows[0].HasBalance {
		t.Opening = rows[0].Balance + rows[0].Debit - rows[0].Credit
		t.OpeningFound = false
	}
	if !t.ClosingFound && rows[len(rows)-1].HasBalance {
		t.Closing = rows[len(rows)-1].Balance
	}
	t.Computed = t.Opening + t.SumCredit - t.SumDebit
	t.Diff = bankRound2(t.Computed - t.Closing)
	t.OK = absF(t.Diff) < 0.02
	switch {
	case !t.OpeningFound:
		t.Note = "The bank's own opening balance is not printed in this PDF. The opening here is worked back from the first row's balance, so it is this program's figure, not the bank's."
	case !t.ClosingFound:
		t.Note = "The bank's own closing balance is not printed in this PDF. The closing here is the last row's balance."
	case t.OK:
		t.Note = "The rows add up to the bank's own opening and closing balance."
	default:
		t.Note = fmt.Sprintf("The rows do not add up to the bank's closing balance. Opening %.2f plus credits %.2f minus debits %.2f comes to %.2f, while the bank says %.2f - a difference of %.2f.",
			t.Opening, t.SumCredit, t.SumDebit, t.Computed, t.Closing, t.Diff)
	}
	return t
}

// repairDirections: agar kisi row me credit debit ban gaya ho, balance ki chain
// use pakadti hai. Theek karne par row par likha jaata hai ki theek kiya gaya -
// chupchaap nahi.
func repairDirections(rows []bankRow, t bankTieOut) ([]bankRow, bankTieOut) {
	if len(rows) < 2 {
		return rows, t
	}
	// ulta kram (naya pehle) ho to seedha kar do - BOB netbanking aisa hi hota hai
	if rows[0].HasBalance && rows[1].HasBalance {
		fwd := absF(rows[1].Balance - (rows[0].Balance - rows[1].Debit + rows[1].Credit))
		rev := absF(rows[0].Balance - (rows[1].Balance - rows[0].Debit + rows[0].Credit))
		if rev+0.02 < fwd {
			for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
				rows[i], rows[j] = rows[j], rows[i]
			}
			t.Reversed = true
			t.Note = strings.TrimSpace("The statement runs newest first, so the rows were turned around to oldest first. " + t.Note)
		}
	}
	bad := 0
	for i := 1; i < len(rows); i++ {
		if !rows[i].HasBalance || !rows[i-1].HasBalance {
			continue
		}
		want := bankRound2(rows[i-1].Balance - rows[i].Debit + rows[i].Credit)
		if absF(want-rows[i].Balance) < 0.02 {
			continue
		}
		flip := bankRound2(rows[i-1].Balance - rows[i].Credit + rows[i].Debit)
		if absF(flip-rows[i].Balance) < 0.02 {
			rows[i].Debit, rows[i].Credit = rows[i].Credit, rows[i].Debit
			rows[i].Corrected = true
			rows[i].Why = "The balance chain says this amount moves the other way: the previous balance and this row's balance only agree when it is the other direction. It has been turned around."
			continue
		}
		bad++
	}
	for i := range rows {
		rows[i].Index = i
	}
	t.Unbalanced = bad
	if bad > 0 {
		t.Note = strings.TrimSpace(t.Note + fmt.Sprintf(" %d row(s) do not fit the balance chain in either direction - they are left as printed.", bad))
	}
	return rows, t
}

func bankRound2(v float64) float64 {
	s := 1.0
	if v < 0 {
		s = -1
	}
	return float64(int64(v*100+s*0.5)) / 100
}
