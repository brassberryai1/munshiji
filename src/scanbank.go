package main

// 1.262: bank statement padhna - PC par hi, koi service nahi.
//
// Niyam:
//  - padhna sirf padhna hai; yahan se kuch Tally me nahi jaata.
//  - har row waisi hi dikhti hai jaisi statement me hai (tareekh, vivaran,
//    debit, credit, balance). Party ka naam app khud nahi lagata - galat party
//    matlab uske hisaab me galat khata.
//  - jo samajh na aaye wo khaali chhodo aur row par likh do ki nahi padhi gayi.

import (
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// stmtRow: statement ki ek line.
type stmtRow struct {
	Line      int     `json:"line"`
	Date      string  `json:"date"`
	Narration string  `json:"narration"`
	Debit     float64 `json:"debit"`
	Credit    float64 `json:"credit"`
	Balance   float64 `json:"balance"`
	HasBal    bool    `json:"has_balance"`
	Raw       string  `json:"raw"`
	Occ       int     `json:"occ"` // isi statement me pehle aisi hi kitni lines aayi
	Problem   string  `json:"problem,omitempty"`
}

// stmtResult: ek statement ka poora padha hua.
type stmtResult struct {
	BankName string    `json:"bank_name,omitempty"`
	Kind     string    `json:"kind"` // pdf | csv | xlsx | unknown
	Rows     []stmtRow `json:"rows"`
	Note     string    `json:"note"`
	Pages    int       `json:"pages,omitempty"`
	Opening  float64   `json:"opening"`
	HasOpen  bool      `json:"has_opening"`
	Closing  float64   `json:"closing"`
	HasClose bool      `json:"has_closing"`
	TotalDr  float64   `json:"total_debit"`  // Munimji ka jod, statement ka nahi
	TotalCr  float64   `json:"total_credit"` // Munimji ka jod, statement ka nahi
}

var (
	stmtDate = regexp.MustCompile(`^(\d{1,2})[/-](\d{1,2})[/-](\d{2,4})$`)
	stmtAmt  = regexp.MustCompile(`^-?[\d,]+\.\d{2}$`)
)

// strconvAmt: rakam ka wahi roop har jagah - 15000 -> "15000.00".
func strconvAmt(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
}

// parseDateWords: statement ki tareekh ko yyyy-mm-dd me. Samajh na aaye to "".
func parseDateWords(s string) string {
	s = strings.TrimSpace(strings.Trim(s, "\"'"))
	// ISO pehle: Excel aur kai exports 2026-12-01 dete hain.
	if m := regexp.MustCompile(`^(\d{4})-(\d{1,2})-(\d{1,2})$`).FindStringSubmatch(s); m != nil {
		y, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		d, _ := strconv.Atoi(m[3])
		if d >= 1 && d <= 31 && mo >= 1 && mo <= 12 && y >= 1900 && y <= 2100 {
			return fmt.Sprintf("%04d-%02d-%02d", y, mo, d)
		}
	}
	if m := stmtDate.FindStringSubmatch(s); m != nil {
		d, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		y, _ := strconv.Atoi(m[3])
		if y < 100 {
			y += 2000
		}
		if d >= 1 && d <= 31 && mo >= 1 && mo <= 12 {
			return fmt.Sprintf("%04d-%02d-%02d", y, mo, d)
		}
	}
	// 19 Dec 2026 / 19-Dec-26
	m2 := regexp.MustCompile(`^(\d{1,2})[\s-]([A-Za-z]{3,})[\s-](\d{2,4})$`).FindStringSubmatch(s)
	if m2 != nil {
		mon := map[string]int{"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6,
			"jul": 7, "aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12}[strings.ToLower(m2[2])[:3]]
		d, _ := strconv.Atoi(m2[1])
		y, _ := strconv.Atoi(m2[3])
		if y < 100 {
			y += 2000
		}
		if mon > 0 && d >= 1 && d <= 31 {
			return fmt.Sprintf("%04d-%02d-%02d", y, mon, d)
		}
	}
	return ""
}

// parseAmount: "1,23,456.78" / "1234.56" / "1,234.56 Cr" -> number.
func parseAmount(s string) (float64, bool) {
	t := strings.TrimSpace(s)
	if t == "" || t == "-" {
		return 0, false
	}
	t = strings.TrimSuffix(strings.TrimSuffix(t, "Cr"), "Dr")
	t = strings.ReplaceAll(strings.TrimSpace(t), ",", "")
	t = strings.ReplaceAll(t, "₹", "")
	t = strings.TrimSpace(t)
	v, err := strconv.ParseFloat(t, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// parseStatementCSV: CSV/Excel-export. Grid parser ko hi chalata hai.
func parseStatementCSV(data []byte) stmtResult {
	r := csv.NewReader(strings.NewReader(string(data)))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	rows, err := r.ReadAll()
	if err != nil || len(rows) == 0 {
		return stmtResult{Kind: "csv", Note: "The file could not be read as CSV. Nothing was read."}
	}
	return parseStatementGrid(rows, "csv")
}

// parseStatementGrid: CSV aur Excel dono ka ek hi parser. Header ho to naam se
// column dhoondho (pehli 15 lines me kahin bhi), warna (date, narration, debit,
// credit, balance) ki tarteeb maan lo.
func parseStatementGrid(rows [][]string, kind string) stmtResult {
	res := stmtResult{Kind: kind}
	if len(rows) == 0 {
		res.Note = "The file has no rows in it. Nothing was read."
		return res
	}
	col := map[string]int{}
	headAt := -1
	best := 0
	for i := 0; i < len(rows) && i < 15; i++ {
		c := map[string]int{}
		for j, cell := range rows[i] {
			k := strings.ToLower(strings.TrimSpace(cell))
			switch {
			case strings.Contains(k, "date") || k == "dt" || strings.Contains(k, "tran date"):
				c["date"] = j
			case strings.Contains(k, "narration") || strings.Contains(k, "description") || strings.Contains(k, "particular") || strings.Contains(k, "remark") || strings.Contains(k, "details"):
				c["narration"] = j
			case strings.Contains(k, "debit") || strings.Contains(k, "withdraw") || strings.Contains(k, "dr"):
				c["debit"] = j
			case strings.Contains(k, "credit") || strings.Contains(k, "deposit") || k == "cr":
				c["credit"] = j
			case strings.Contains(k, "balance"):
				c["balance"] = j
			}
		}
		if len(c) > best {
			best, col, headAt = len(c), c, i
		}
	}
	start := 0
	if best >= 3 && headAt >= 0 {
		start = headAt + 1
	} else {
		col = map[string]int{"date": 0, "narration": 1, "debit": 2, "credit": 3, "balance": 4}
	}
	at := func(row []string, k string) string {
		i, ok := col[k]
		if !ok || i >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[i])
	}
	for i := start; i < len(rows); i++ {
		row := rows[i]
		if len(row) == 0 {
			continue
		}
		rawLine := strings.Join(row, " | ")
		low := strings.ToLower(rawLine)
		sr := stmtRow{Line: i + 1, Raw: rawLine}
		sr.Date = parseDateWords(at(row, "date"))
		sr.Narration = at(row, "narration")
		if v, ok := parseAmount(at(row, "debit")); ok {
			sr.Debit = v
		}
		if v, ok := parseAmount(at(row, "credit")); ok {
			sr.Credit = v
		}
		if v, ok := parseAmount(at(row, "balance")); ok {
			sr.Balance, sr.HasBal = v, true
		}
		// opening / closing balance: statement ki apni line, row nahi.
		if strings.Contains(low, "opening balance") || strings.Contains(low, "b/f") || strings.Contains(low, "brought forward") {
			if sr.HasBal && !res.HasOpen {
				res.Opening, res.HasOpen = sr.Balance, true
			}
			continue
		}
		if strings.Contains(low, "closing balance") || strings.Contains(low, "c/f") || strings.Contains(low, "carried forward") {
			if sr.HasBal && !res.HasClose {
				res.Closing, res.HasClose = sr.Balance, true
			}
			continue
		}
		if strings.Contains(low, "total") && sr.Date == "" {
			continue
		}
		if sr.Date == "" && sr.Debit == 0 && sr.Credit == 0 {
			continue
		}
		if sr.Date == "" {
			sr.Problem = "the date on this line could not be read"
		}
		res.Rows = append(res.Rows, sr)
	}
	// occ: poori tarah ek jaisi lines ko alag pehchaan do (do asli debits jo
	// dikhne me ek jaise hain, dono bache rahein).
	seen := map[string]int{}
	for i := range res.Rows {
		r := &res.Rows[i]
		k := r.Date + "|" + r.Narration + "|" + strconvAmt(r.Debit) + "|" + strconvAmt(r.Credit) + "|" + strconvAmt(r.Balance)
		r.Occ = seen[k]
		seen[k]++
		res.TotalDr += r.Debit
		res.TotalCr += r.Credit
	}
	// closing balance na ho to aakhri row ka balance hi closing maano - par
	// sirf tab jab statement me balance column ho.
	if !res.HasClose && len(res.Rows) > 0 && res.Rows[len(res.Rows)-1].HasBal {
		res.Closing, res.HasClose = res.Rows[len(res.Rows)-1].Balance, true
	}
	what := "CSV"
	if kind == "xlsx" {
		what = "Excel sheet"
	}
	if len(res.Rows) == 0 {
		res.Note = "No dated row was found in this " + what + ". Nothing was read."
		return res
	}
	res.Note = fmt.Sprintf("Read %d rows from the %s.", len(res.Rows), what)
	return res
}

// parseStatementPDF: digital PDF (jis me text ki ek parat hai). pdfText se
// lines nikaal kar har line me tareekh aur rakam dhoondhte hain.
func parseStatementPDF(path string) stmtResult {
	res := stmtResult{Kind: "pdf"}
	lines, err := pdfText(path)
	if err != nil {
		res.Note = "This PDF could not be opened: " + err.Error()
		return res
	}
	// 1.264: pehle column wala raasta - asli bank statements isi shakal me
	// aate hain (Kotak, ICICI, Union, Canara). Wahan se rows mile to wahi
	// sach hai; nahi mile to neeche wala purana line-by-line raasta.
	if run, ok := parseStatementRunning(lines); ok && len(run.Rows) > 0 {
		run.Pages = res.Pages
		return run
	}
	if cols, ok := parseStatementColumns(lines); ok && len(cols.Rows) > 0 {
		cols.Pages = res.Pages
		return cols
	}
	usable := 0
	for _, ln := range lines {
		t := strings.TrimSpace(ln)
		if t == "" {
			continue
		}
		usable++
		fields := strings.Fields(t)
		sr := stmtRow{Line: usable, Raw: t}
		for i, f := range fields {
			if sr.Date == "" && i < 3 {
				if d := parseDateWords(f); d != "" {
					sr.Date = d
					continue
				}
			}
		}
		// amounts: right side se - balance, phir credit/debit
		amts := []float64{}
		for i := len(fields) - 1; i >= 0 && len(amts) < 3; i-- {
			if stmtAmt.MatchString(strings.ReplaceAll(fields[i], "₹", "")) {
				if v, ok := parseAmount(fields[i]); ok {
					amts = append(amts, v)
				}
			}
		}
		if sr.Date == "" || len(amts) == 0 {
			continue
		}
		if len(amts) >= 3 {
			sr.Balance, sr.HasBal = amts[0], true
			sr.Credit, sr.Debit = amts[1], amts[2]
		} else if len(amts) == 2 {
			sr.Balance, sr.HasBal = amts[0], true
			// ek hi rakam: usme se sirf ek side pata chalti hai - narration se
			sr.Problem = "which side this amount is on could not be read; set debit or credit yourself"
			sr.Credit = amts[1]
		} else {
			sr.Credit = amts[0]
			sr.Problem = "only one amount on this line; set debit or credit yourself"
		}
		// narration: date ke baad, pehli rakam se pehle
		words := []string{}
		seenDate := false
		for _, f := range fields {
			if !seenDate && parseDateWords(f) != "" {
				seenDate = true
				continue
			}
			if stmtAmt.MatchString(strings.ReplaceAll(f, "₹", "")) {
				break
			}
			if seenDate {
				words = append(words, f)
			}
		}
		sr.Narration = strings.Join(words, " ")
		res.Rows = append(res.Rows, sr)
	}
	if len(res.Rows) == 0 {
		res.Note = "No rows could be read from this PDF. If it is a scanned picture of a statement, there is no text inside it to read, and this build cannot read pictures."
	} else {
		res.Note = fmt.Sprintf("Read %d rows from the PDF text.", len(res.Rows))
	}
	return res
}

// scanStatementHandler: POST /api/scan/statement - file upload, padho, dikhao.
// Yahan se Tally me kuch nahi jaata.
func scanStatementHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", 405)
		return
	}
	if err := r.ParseMultipartForm(24 << 20); err != nil {
		writeJSON(w, map[string]interface{}{"ok": false, "note": "The file could not be read: " + err.Error()})
		return
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, map[string]interface{}{"ok": false, "note": "No file was sent."})
		return
	}
	defer f.Close()
	tmp, err := os.CreateTemp("", "munimji-stmt-*"+filepath.Ext(hdr.Filename))
	if err != nil {
		writeJSON(w, map[string]interface{}{"ok": false, "note": "The file could not be saved on this PC."})
		return
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, io.LimitReader(f, 24<<20)); err != nil {
		tmp.Close()
		writeJSON(w, map[string]interface{}{"ok": false, "note": "The file could not be read."})
		return
	}
	tmp.Close()
	ext := strings.ToLower(filepath.Ext(hdr.Filename))
	var res stmtResult
	switch ext {
	case ".pdf":
		res = parseStatementPDF(tmp.Name())
	case ".csv", ".txt":
		b, _ := os.ReadFile(tmp.Name())
		res = parseStatementCSV(b)
	case ".xlsx", ".xlsm":
		b, _ := os.ReadFile(tmp.Name())
		res = parseStatementXLSX(b)
	case ".xls":
		res = stmtResult{Kind: "unknown", Note: "This is the old .xls Excel format, which this build cannot read. In Excel, use Save As and choose .xlsx or .csv, then read that file."}
	default:
		res = stmtResult{Kind: "unknown", Note: "This build reads PDF, Excel (.xlsx), CSV and text files. " + ext + " is not read yet."}
	}
	res.BankName = statementBankFromFile(tmp.Name())
	// 1.361: bank_name page tak jaata hai. Pehle detect hota tha par jawab me
	// nahi bhejа jaata tha, isliye page ko bank ka naam kabhi milta hi nahi tha.
	writeJSON(w, map[string]interface{}{"ok": true, "kind": res.Kind, "rows": res.Rows,
		"note": res.Note, "file": hdr.Filename, "bank_name": res.BankName,
		"opening": res.Opening, "has_opening": res.HasOpen,
		"closing": res.Closing, "has_closing": res.HasClose,
		"total_debit": res.TotalDr, "total_credit": res.TotalCr})
}
