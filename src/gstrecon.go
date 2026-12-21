package main

// gstrecon.go - GSTR-1 ke saamne kitaabein rakhna (sirf padhna).
//
// Kaam ek hi hai: jo return file hui hai, uske har B2B invoice ko Tally ki
// sale ke saamne rakho, aur jo mel na khaye use wajah ke saath dikhao. Kuch
// bhi Tally me likha nahi jaata, kuch bahar nahi jaata - file Rajiv khud
// portal se utaar kar deta hai, aur sab is PC par rehta hai.
//
// Do baatein saaf-saaf:
//   - GSTIN return se aata hai. App ki synced kitaabon me party ka GSTIN
//     nahi hota, isliye "kaun" return batata hai aur "kitna" Tally. Jo cheez
//     kitaab me nahi hai use app apne aap se nahi bharta.
//   - Tax ka jod Tally ki ledger lines se banta hai (CGST/SGST/IGST/Cess).
//     Jis invoice me aisi line nahi milti, wahan app "tax kitaab me nahi"
//     likhta hai - zero nahi.

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// ---------- GSTR-1 file ----------

type g1Item struct {
	Num   int     `json:"num"`
	Rt    float64 `json:"rt"`
	Txval float64 `json:"txval"`
	Camt  float64 `json:"camt"`
	Samt  float64 `json:"samt"`
	Iamt  float64 `json:"iamt"`
	Csamt float64 `json:"csamt"`
}

type g1Inv struct {
	Inum  string  `json:"inum"`
	Idt   string  `json:"idt"`
	Val   float64 `json:"val"`
	Txval float64 `json:"txval"`
	Itms  []struct {
		ItmDet g1Item `json:"itm_det"`
	} `json:"itms"`
}

type g1B2B struct {
	Ctin string  `json:"ctin"`
	Inv  []g1Inv `json:"inv"`
}

type g1B2CS struct {
	SplyTy string  `json:"sply_ty"`
	Pos    string  `json:"pos"`
	Typ    string  `json:"typ"`
	Rt     float64 `json:"rt"`
	Txval  float64 `json:"txval"`
	Camt   float64 `json:"camt"`
	Samt   float64 `json:"samt"`
	Iamt   float64 `json:"iamt"`
	Csamt  float64 `json:"csamt"`
}

type g1HSN struct {
	HsnSc string  `json:"hsn_sc"`
	Uqc   string  `json:"uqc"`
	Qty   float64 `json:"qty"`
	Txval float64 `json:"txval"`
	Camt  float64 `json:"camt"`
	Samt  float64 `json:"samt"`
	Iamt  float64 `json:"iamt"`
	Csamt float64 `json:"csamt"`
}

type gstr1Doc struct {
	FP    string `json:"fp"`
	GSTR1 struct {
		FP   string   `json:"fp"`
		B2B  []g1B2B  `json:"b2b"`
		B2CS []g1B2CS `json:"b2cs"`
		HSN  struct {
			Data []g1HSN `json:"data"`
		} `json:"hsn"`
	} `json:"gstr1"`
	// Kuch downloads me wrapper nahi hota - us haalat me yahi fields upar
	// ki tarah padhe jaate hain.
	B2B  []g1B2B  `json:"b2b"`
	B2CS []g1B2CS `json:"b2cs"`
	HSN  struct {
		Data []g1HSN `json:"data"`
	} `json:"hsn"`
}

// fp: period wahan hota hai jahan wrapper hota hai - dono jagah dekhte hain.
func (d gstr1Doc) fp() string {
	if strings.TrimSpace(d.GSTR1.FP) != "" {
		return strings.TrimSpace(d.GSTR1.FP)
	}
	return strings.TrimSpace(d.FP)
}

func (d gstr1Doc) b2b() []g1B2B {
	if len(d.GSTR1.B2B) > 0 {
		return d.GSTR1.B2B
	}
	return d.B2B
}
func (d gstr1Doc) b2cs() []g1B2CS {
	if len(d.GSTR1.B2CS) > 0 {
		return d.GSTR1.B2CS
	}
	return d.B2CS
}
func (d gstr1Doc) hsn() []g1HSN {
	if len(d.GSTR1.HSN.Data) > 0 {
		return d.GSTR1.HSN.Data
	}
	return d.HSN.Data
}

// ---------- Tally side ----------

type tallyInvoice struct {
	No      string
	NoNorm  string
	DateISO string
	Party   string
	Amount  float64
	CGST    float64
	SGST    float64
	IGST    float64
	Cess    float64
	TaxSeen bool // koi GST ledger line mili?
	HSN     string
	Qty     float64
	UQC     string
}

func isSalesType(t string) bool {
	l := strings.ToLower(strings.TrimSpace(t))
	if l == "" {
		return false
	}
	for _, bad := range []string{"credit note", "return", "debit note"} {
		if strings.Contains(l, bad) {
			return false
		}
	}
	return strings.Contains(l, "sale") || strings.Contains(l, "invoice") || strings.Contains(l, "tax inv")
}

// normInvoice: invoice number ka wahi roop jo dono taraf milta hai.
// "INV/2026-27/0012" aur "inv-2026-27-12" ek hi invoice hain.
func normInvoice(s string) string {
	var b strings.Builder
	var run []rune
	flush := func() {
		i := 0
		for i < len(run)-1 && run[i] == '0' {
			i++
		}
		b.WriteString(string(run[i:]))
		run = run[:0]
	}
	for _, r := range strings.ToUpper(strings.TrimSpace(s)) {
		switch {
		case r >= '0' && r <= '9':
			run = append(run, r)
		case r >= 'A' && r <= 'Z':
			if len(run) > 0 {
				flush()
			}
			b.WriteRune(r)
		default:
			if len(run) > 0 {
				flush()
			}
		}
	}
	if len(run) > 0 {
		flush()
	}
	return b.String()
}

func loadBooksFile() (map[string]interface{}, error) {
	raw, err := os.ReadFile(filepath.Join(BASE_DIR, PRIVATE_DIR, OUT_FILE))
	if err != nil {
		return nil, err
	}
	var d map[string]interface{}
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, err
	}
	return d, nil
}

// tallySales: kitaab ki sale invoices.
func tallySales(d map[string]interface{}) []tallyInvoice {
	out := []tallyInvoice{}
	vs, _ := d["vouchers"].([]interface{})
	for _, v := range vs {
		m, _ := v.(map[string]interface{})
		if m == nil {
			continue
		}
		typ, _ := m["type"].(string)
		if !isSalesType(typ) {
			continue
		}
		inv := tallyInvoice{
			No:      str(m["no"]),
			DateISO: str(m["date_iso"]),
			Party:   str(m["party"]),
			Amount:  valueOf(m["amount"]),
		}
		inv.NoNorm = normInvoice(inv.No)
		if bill, ok := m["bill"].([]interface{}); ok {
			for _, b := range bill {
				bm, _ := b.(map[string]interface{})
				if bm == nil || boolOf(bm["blank"]) {
					continue
				}
				switch strings.ToLower(str(bm["label"])) {
				case "hsn":
					inv.HSN = str(bm["value"])
				case "nett weight", "quantity", "qty":
					inv.Qty = valueOf(bm["value"])
					inv.UQC = str(bm["unit"])
				}
			}
		}
		if leds, ok := m["ledgers"].([]interface{}); ok {
			for _, l := range leds {
				lm, _ := l.(map[string]interface{})
				if lm == nil {
					continue
				}
				name := strings.ToUpper(str(lm["name"]))
				amt := valueOf(lm["amount"])
				if amt < 0 {
					amt = -amt
				}
				switch {
				case strings.Contains(name, "CGST"):
					inv.CGST += amt
					inv.TaxSeen = true
				case strings.Contains(name, "SGST") || strings.Contains(name, "UTGST"):
					inv.SGST += amt
					inv.TaxSeen = true
				case strings.Contains(name, "IGST"):
					inv.IGST += amt
					inv.TaxSeen = true
				case strings.Contains(name, "CESS"):
					inv.Cess += amt
					inv.TaxSeen = true
				}
			}
		}
		out = append(out, inv)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DateISO < out[j].DateISO })
	return out
}

func boolOf(v interface{}) bool {
	b, _ := v.(bool)
	return b
}

func str(v interface{}) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

// valueOf: data file ke number - jo JSON se float64 aate hain, kabhi string bhi.
func valueOf(v interface{}) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case int:
		return float64(t)
	case string:
		return num(t)
	}
	return 0
}

// ---------- reconciliation ----------

type gstRow struct {
	Status      string  `json:"status"` // matched | value-differs | tax-differs | only-tally | only-return
	GSTIN       string  `json:"gstin"`
	Invoice     string  `json:"invoice"`
	Date        string  `json:"date"`
	Party       string  `json:"party"`
	TallyAmount float64 `json:"tally_amount"`
	ReturnValue float64 `json:"return_value"`
	TaxTally    float64 `json:"tax_tally"`
	TaxReturn   float64 `json:"tax_return"`
	TaxInBooks  bool    `json:"tax_in_books"`
	Why         string  `json:"why"`
}

// b2cRow: ek GST rate par B2C ka jod.
type b2cRow struct {
	Rate          float64 `json:"rate"`  // -1 = rate kitaab me nahi
	Label         string  `json:"label"` // "18%", "rate not in the books"
	BooksTaxable  float64 `json:"books_taxable"`
	BooksTax      float64 `json:"books_tax"`
	ReturnTaxable float64 `json:"return_taxable"`
	ReturnTax     float64 `json:"return_tax"`
	Status        string  `json:"status"`
	Why           string  `json:"why"`
}

// hsnRow: ek HSN code par jod.
type hsnRow struct {
	HSN           string  `json:"hsn"`
	UQC           string  `json:"uqc"`
	BooksTaxable  float64 `json:"books_taxable"`
	BooksInvoices int     `json:"books_invoices"`
	BooksQty      float64 `json:"books_qty"`
	ReturnTaxable float64 `json:"return_taxable"`
	ReturnQty     float64 `json:"return_qty"`
	Status        string  `json:"status"`
	Why           string  `json:"why"`
}

type gstReport struct {
	Period         string   `json:"period"`
	From           string   `json:"from"`
	To             string   `json:"to"`
	ReturnInvoices int      `json:"return_invoices"`
	TallyInvoices  int      `json:"tally_invoices"`
	Matched        int      `json:"matched"`
	Problems       int      `json:"problems"`
	Rows           []gstRow `json:"rows"`
	B2C            []b2cRow `json:"b2c"`
	HSN            []hsnRow `json:"hsn"`
	B2CProblems    int      `json:"b2c_problems"`
	HSNProblems    int      `json:"hsn_problems"`
	Notes          []string `json:"notes"`
}

// monthRange: GSTR-1 ka fp "042026" -> 2026-04-01 .. 2026-04-30.
func monthRange(fp string) (string, string, string) {
	fp = strings.TrimSpace(fp)
	if len(fp) != 6 {
		return "", "", ""
	}
	mm, err1 := strconv.Atoi(fp[0:2])
	yy, err2 := strconv.Atoi(fp[2:6])
	if err1 != nil || err2 != nil || mm < 1 || mm > 12 {
		return "", "", ""
	}
	from := fmt.Sprintf("%04d-%02d-01", yy, mm)
	last := 31
	switch mm {
	case 4, 6, 9, 11:
		last = 30
	case 2:
		last = 28
		if (yy%4 == 0 && yy%100 != 0) || yy%400 == 0 {
			last = 29
		}
	}
	to := fmt.Sprintf("%04d-%02d-%02d", yy, mm, last)
	label := fmt.Sprintf("%02d-%04d", mm, yy)
	return from, to, label
}

// idtDate: GSTR-1 ki date "01-04-2026" -> "2026-04-01".
func idtDate(s string) string {
	s = strings.TrimSpace(s)
	if len(s) == 10 && s[2] == '-' && s[5] == '-' {
		return s[6:10] + "-" + s[3:5] + "-" + s[0:2]
	}
	if len(s) == 10 && s[4] == '-' {
		return s
	}
	return s
}

func invTax(inv g1Inv) (c, s, i, cs float64) {
	for _, it := range inv.Itms {
		c += it.ItmDet.Camt
		s += it.ItmDet.Samt
		i += it.ItmDet.Iamt
		cs += it.ItmDet.Csamt
	}
	return
}

// reconcileGSTR1: return + kitaab -> report. Pure function, isliye test hota hai.
func reconcileGSTR1(returnBytes []byte, books map[string]interface{}) (gstReport, error) {
	var doc gstr1Doc
	if err := json.Unmarshal(returnBytes, &doc); err != nil {
		return gstReport{}, fmt.Errorf("this is not a GSTR-1 JSON file: %v", err)
	}
	b2b := doc.b2b()
	if len(b2b) == 0 && len(doc.b2cs()) == 0 && len(doc.hsn()) == 0 {
		return gstReport{}, fmt.Errorf("the file has no B2B invoices in it. Download the GSTR-1 JSON for the month from the GST portal")
	}
	from, to, label := monthRange(doc.fp())
	rep := gstReport{Period: label, From: from, To: to}
	sales := tallySales(books)
	byNorm := map[string][]tallyInvoice{}
	for _, s := range sales {
		if from != "" && (s.DateISO < from || s.DateISO > to) {
			continue
		}
		rep.TallyInvoices++
		byNorm[s.NoNorm] = append(byNorm[s.NoNorm], s)
	}
	used := map[string]bool{}
	for _, b := range b2b {
		for _, inv := range b.Inv {
			rep.ReturnInvoices++
			c, s, i, cs := invTax(inv)
			row := gstRow{
				GSTIN: b.Ctin, Invoice: inv.Inum, Date: idtDate(inv.Idt),
				ReturnValue: inv.Val, TaxReturn: round2(c + s + i + cs),
			}
			key := normInvoice(inv.Inum)
			cands := byNorm[key]
			var pick *tallyInvoice
			for k := range cands {
				if !used[cands[k].No] {
					pick = &cands[k]
					break
				}
			}
			if pick == nil {
				row.Status = "only-return"
				row.Why = "in the filed return, no sale with this invoice number in the synced books for " + label
				rep.Rows = append(rep.Rows, row)
				continue
			}
			used[pick.No] = true
			row.Party = pick.Party
			row.TallyAmount = pick.Amount
			row.TaxInBooks = pick.TaxSeen
			row.TaxTally = round2(pick.CGST + pick.SGST + pick.IGST + pick.Cess)
			switch {
			case absf(pick.Amount-inv.Val) > 1:
				row.Status = "value-differs"
				row.Why = fmt.Sprintf("invoice total in the books is %s, in the return %s", inrText(pick.Amount), inrText(inv.Val))
			case pick.TaxSeen && absf(row.TaxTally-row.TaxReturn) > 1:
				row.Status = "tax-differs"
				row.Why = fmt.Sprintf("tax in the books is %s, in the return %s", inrText(row.TaxTally), inrText(row.TaxReturn))
			case !pick.TaxSeen:
				row.Status = "matched"
				row.Why = "total matches; no GST ledger line in the books, so the tax split is the return's"
			default:
				row.Status = "matched"
				row.Why = "total and tax both match"
			}
			rep.Matched++
			rep.Rows = append(rep.Rows, row)
		}
	}
	// kitaab me hai, return me nahi
	for _, s := range sales {
		if from != "" && (s.DateISO < from || s.DateISO > to) {
			continue
		}
		if used[s.No] {
			continue
		}
		rep.Rows = append(rep.Rows, gstRow{
			Status: "only-tally", Invoice: s.No, Date: s.DateISO, Party: s.Party,
			TallyAmount: s.Amount, TaxTally: round2(s.CGST + s.SGST + s.IGST + s.Cess), TaxInBooks: s.TaxSeen,
			Why: "a sale in the books for " + label + " that is not in the return's B2B list. It may be a B2C sale - the B2C summary below is where that is checked",
		})
	}
	for _, r := range rep.Rows {
		if r.Status != "matched" {
			rep.Problems++
		}
	}
	b2cAndHSN(&rep, doc, sales, used, from, to)
	sort.SliceStable(rep.Rows, func(i, j int) bool {
		order := map[string]int{"only-tally": 0, "only-return": 1, "value-differs": 2, "tax-differs": 3, "matched": 4}
		if order[rep.Rows[i].Status] != order[rep.Rows[j].Status] {
			return order[rep.Rows[i].Status] < order[rep.Rows[j].Status]
		}
		return rep.Rows[i].Date < rep.Rows[j].Date
	})
	rep.Notes = []string{
		"The GSTIN comes from the filed return. The synced books do not carry a party's GSTIN, so the app never invents one.",
		"Tax in the books is added up from the GST ledger lines on the invoice (CGST, SGST/UTGST, IGST, Cess). Where an invoice has no such line the row says so instead of showing a zero.",
		"Nothing here is written into Tally, and the file you chose stays on this PC.",
	}
	return rep, nil
}

// standardRates: GST ki wahi darj jo return me aati hain.
var standardRates = []float64{0, 0.25, 3, 5, 12, 18, 28}

// rateBucket: kitaab ke tax se rate nikaalo. Tax hi nahi mila to -1.
func rateBucket(tax, taxable float64, seen bool) float64 {
	if !seen || taxable <= 0 {
		return -1
	}
	r := tax / taxable * 100
	best, diff := -1.0, 99.0
	for _, sr := range standardRates {
		d := absf(r - sr)
		if d < diff {
			best, diff = sr, d
		}
	}
	if diff <= 0.6 {
		return best
	}
	return -1
}

func rateLabel(r float64) string {
	if r < 0 {
		return "rate not in the books"
	}
	return strconv.FormatFloat(r, 'f', -1, 64) + "%"
}

// b2cAndHSN: return ka B2C saaransh aur HSN saaransh, kitaab ke saamne.
//
// B2C ki kitaab wali taraf ka niyam: is mahine ki jo sale kisi B2B invoice se
// nahi mili, wahi B2C maani jaati hai. Ye assumption report me likhi jaati hai -
// chhupayi nahi jaati.
func b2cAndHSN(rep *gstReport, doc gstr1Doc, sales []tallyInvoice, used map[string]bool, from, to string) {
	type acc struct {
		taxable, tax float64
		n            int
	}
	booksByRate := map[float64]*acc{}
	for _, s := range sales {
		if from != "" && (s.DateISO < from || s.DateISO > to) {
			continue
		}
		if used[s.No] {
			continue // B2B return se mil gaya
		}
		tax := s.CGST + s.SGST + s.IGST + s.Cess
		taxable := s.Amount - tax
		if !s.TaxSeen {
			taxable = s.Amount
		}
		r := rateBucket(tax, taxable, s.TaxSeen)
		a := booksByRate[r]
		if a == nil {
			a = &acc{}
			booksByRate[r] = a
		}
		a.taxable += taxable
		a.tax += tax
		a.n++
	}
	retByRate := map[float64]*acc{}
	for _, b := range doc.b2cs() {
		a := retByRate[b.Rt]
		if a == nil {
			a = &acc{}
			retByRate[b.Rt] = a
		}
		a.taxable += b.Txval
		a.tax += b.Camt + b.Samt + b.Iamt + b.Csamt
		a.n++
	}
	rates := map[float64]bool{}
	for r := range booksByRate {
		rates[r] = true
	}
	for r := range retByRate {
		rates[r] = true
	}
	order := []float64{}
	for r := range rates {
		order = append(order, r)
	}
	sort.Float64s(order)
	for _, r := range order {
		bk, rt := booksByRate[r], retByRate[r]
		row := b2cRow{Rate: r, Label: rateLabel(r)}
		if bk != nil {
			row.BooksTaxable, row.BooksTax = round2(bk.taxable), round2(bk.tax)
		}
		if rt != nil {
			row.ReturnTaxable, row.ReturnTax = round2(rt.taxable), round2(rt.tax)
		}
		switch {
		case bk != nil && rt != nil && absf(row.BooksTaxable-row.ReturnTaxable) <= 1:
			row.Status = "matched"
			row.Why = "taxable value agrees"
		case bk != nil && rt != nil:
			row.Status = "differs"
			row.Why = fmt.Sprintf("taxable in the books is %s, in the return %s", inrText(row.BooksTaxable), inrText(row.ReturnTaxable))
		case bk != nil:
			row.Status = "only-tally"
			row.Why = "this rate is in the books but has no B2C row in the return"
		default:
			row.Status = "only-return"
			row.Why = "this rate is in the return but has no B2C sale in the books"
		}
		if row.Status != "matched" {
			rep.B2CProblems++
		}
		rep.B2C = append(rep.B2C, row)
	}

	// ---------- HSN ----------
	type hacc struct {
		taxable, qty float64
		n            int
		uqc          string
	}
	booksByHSN := map[string]*hacc{}
	for _, s := range sales {
		if from != "" && (s.DateISO < from || s.DateISO > to) {
			continue
		}
		tax := s.CGST + s.SGST + s.IGST + s.Cess
		taxable := s.Amount - tax
		if !s.TaxSeen {
			taxable = s.Amount
		}
		h := strings.TrimSpace(s.HSN)
		a := booksByHSN[h]
		if a == nil {
			a = &hacc{}
			booksByHSN[h] = a
		}
		a.taxable += taxable
		a.qty += s.Qty
		a.n++
		if a.uqc == "" {
			a.uqc = s.UQC
		}
	}
	retByHSN := map[string]*hacc{}
	for _, h := range doc.hsn() {
		code := strings.TrimSpace(h.HsnSc)
		a := retByHSN[code]
		if a == nil {
			a = &hacc{}
			retByHSN[code] = a
		}
		a.taxable += h.Txval
		a.qty += h.Qty
		a.uqc = h.Uqc
	}
	codes := map[string]bool{}
	for c := range booksByHSN {
		codes[c] = true
	}
	for c := range retByHSN {
		codes[c] = true
	}
	sorted := []string{}
	for c := range codes {
		sorted = append(sorted, c)
	}
	sort.Strings(sorted)
	for _, c := range sorted {
		bk, rt := booksByHSN[c], retByHSN[c]
		row := hsnRow{HSN: c}
		if c == "" {
			row.HSN = "(no HSN on the invoice)"
		}
		if bk != nil {
			row.BooksTaxable, row.BooksQty, row.BooksInvoices, row.UQC = round2(bk.taxable), bk.qty, bk.n, bk.uqc
		}
		if rt != nil {
			row.ReturnTaxable, row.ReturnQty = round2(rt.taxable), rt.qty
			if row.UQC == "" {
				row.UQC = rt.uqc
			}
		}
		switch {
		case c == "":
			row.Status = "books-no-hsn"
			row.Why = fmt.Sprintf("%d invoice(s) in the books have no HSN filled in, so they cannot be matched to the return's HSN summary", row.BooksInvoices)
		case bk != nil && rt != nil && absf(row.BooksTaxable-row.ReturnTaxable) <= 1:
			row.Status = "matched"
			row.Why = "taxable value agrees"
		case bk != nil && rt != nil:
			row.Status = "differs"
			row.Why = fmt.Sprintf("taxable in the books is %s, in the return %s", inrText(row.BooksTaxable), inrText(row.ReturnTaxable))
		case bk != nil:
			row.Status = "only-tally"
			row.Why = "this HSN is on invoices in the books but has no row in the return"
		default:
			row.Status = "only-return"
			row.Why = "this HSN is in the return but not on any invoice in the books"
		}
		if row.Status != "matched" {
			rep.HSNProblems++
		}
		rep.HSN = append(rep.HSN, row)
	}

	rep.Notes = append(rep.Notes,
		"For the B2C summary, the books' side is every sale in the month that was not matched to a B2B invoice in the return, grouped by the GST rate worked out from the invoice's own tax lines.",
		"For the HSN summary, the books' side uses the HSN written on each invoice and its net weight; an invoice with no HSN is shown as such and never counted as zero.")
}

func absf(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

// gstReconHandler: file browser se aati hai, report wapas jaati hai.
func gstReconHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", 405)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 32<<20))
	if err != nil {
		writeJSON(w, map[string]interface{}{"ok": false, "error": "The file could not be read."})
		return
	}
	books, err := loadBooksFile()
	if err != nil {
		writeJSON(w, map[string]interface{}{"ok": false, "error": "There are no synced books on this PC yet. Run a sync first."})
		return
	}
	rep, err := reconcileGSTR1(body, books)
	if err != nil {
		writeJSON(w, map[string]interface{}{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]interface{}{"ok": true, "report": rep})
}
