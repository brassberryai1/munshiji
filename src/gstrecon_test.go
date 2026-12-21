package main

// gstrecon_test.go - GSTR-1 ke saamne kitaabein.
//
// Har haalat ka ek invoice: mel khata hua, total ka farq, tax ka farq, kitaab
// me hai par return me nahi, return me hai par kitaab me nahi. Sab nakli data
// hai - koi asli return, koi asli kitaab nahi.

import (
	"encoding/json"
	"strings"
	"testing"
)

func booksFixture() map[string]interface{} {
	type L = map[string]interface{}
	mk := func(no, date, party string, amount, cgst, sgst float64, hsn string, qty float64) map[string]interface{} {
		leds := []interface{}{L{"name": party, "amount": amount, "dr": true}}
		if cgst > 0 {
			leds = append(leds, L{"name": "Output CGST", "amount": cgst, "dr": false})
		}
		if sgst > 0 {
			leds = append(leds, L{"name": "Output SGST", "amount": sgst, "dr": false})
		}
		bill := []interface{}{}
		if hsn != "" {
			bill = append(bill, L{"label": "HSN", "value": hsn, "blank": false})
		}
		if qty > 0 {
			bill = append(bill, L{"label": "Nett weight", "value": qty, "unit": "KGS", "blank": false})
		}
		return map[string]interface{}{"type": "Sales", "no": no, "date_iso": date, "party": party,
			"amount": amount, "ledgers": leds, "bill": bill}
	}
	return map[string]interface{}{
		"company": "Test Co",
		"vouchers": []interface{}{
			mk("INV/001", "2026-04-05", "Agarwal & Sons", 118000, 9000, 9000, "0904", 50),
			mk("INV/002", "2026-04-06", "Sharma Traders", 59000, 0, 0, "0904", 20),
			mk("INV/003", "2026-04-07", "Gupta & Co", 23600, 1800, 1800, "0910", 10),
			mk("INV/004", "2026-04-08", "Delhi Hardware Mart", 10000, 0, 0, "", 0),
			// counter sale: return ke B2B me nahi, isliye B2C ki taraf
			mk("INV/006", "2026-04-10", "Counter sale", 11800, 900, 900, "0910", 5),
			// doosre mahine ki sale - is mahine ke report me nahi aani chahiye
			mk("INV/005", "2026-05-02", "Delhi Hardware Mart", 5000, 0, 0, "", 0),
			// receipt kabhi sale nahi
			map[string]interface{}{"type": "Receipt", "no": "RCT/1", "date_iso": "2026-04-09", "party": "Agarwal & Sons", "amount": 1000},
		},
	}
}

func returnFixture() []byte {
	return []byte(`{"gstr1":{"fp":"042026","b2b":[
	  {"ctin":"07AAACA1111A1Z1","inv":[
	    {"inum":"INV/001","idt":"05-04-2026","val":118000,"txval":100000,
	     "itms":[{"itm_det":{"rt":18,"txval":100000,"camt":9000,"samt":9000}}]},
	    {"inum":"INV/002","idt":"06-04-2026","val":60000,"txval":50847.46,
	     "itms":[{"itm_det":{"rt":18,"txval":50847.46,"camt":4576.27,"samt":4576.27}}]},
	    {"inum":"INV/003","idt":"07-04-2026","val":23600,"txval":20000,
	     "itms":[{"itm_det":{"rt":18,"txval":20000,"camt":1700,"samt":1700}}]},
	    {"inum":"INV/009","idt":"20-04-2026","val":5000,"txval":4237.29,
	     "itms":[{"itm_det":{"rt":18,"txval":4237.29,"camt":381.36,"samt":381.36}}]}
	  ]}
	],
	  "b2cs":[{"sply_ty":"INTRA","rt":18,"txval":10000,"camt":900,"samt":900}],
	  "hsn":{"data":[
	    {"hsn_sc":"0904","uqc":"KGS","qty":70,"txval":100000,"camt":9000,"samt":9000},
	    {"hsn_sc":"0910","uqc":"KGS","qty":15,"txval":20000,"camt":1800,"samt":1800}
	  ]}
	}}`)
}

func TestReconcileGSTR1(t *testing.T) {
	rep, err := reconcileGSTR1(returnFixture(), booksFixture())
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if rep.Period != "04-2026" || rep.From != "2026-04-01" || rep.To != "2026-04-30" {
		t.Fatalf("period: %+v", rep)
	}
	byInv := map[string]gstRow{}
	for _, r := range rep.Rows {
		byInv[strings.ReplaceAll(r.Invoice, "/", "")] = r
	}
	want := map[string]string{
		"INV001": "matched",
		"INV002": "value-differs",
		"INV003": "tax-differs",
		"INV004": "only-tally",
		"INV009": "only-return",
	}
	for inv, status := range want {
		r, ok := byInv[inv]
		if !ok {
			t.Fatalf("%s is missing from the report", inv)
		}
		if r.Status != status {
			t.Fatalf("%s: got %q want %q (%s)", inv, r.Status, status, r.Why)
		}
	}
	// doosre mahine ki sale report me nahi
	for _, r := range rep.Rows {
		if strings.Contains(r.Invoice, "INV/005") {
			t.Fatal("a sale from another month came into this month's report")
		}
	}
	if rep.ReturnInvoices != 4 || rep.TallyInvoices != 5 {
		t.Fatalf("counts: return=%d tally=%d", rep.ReturnInvoices, rep.TallyInvoices)
	}
	if rep.Problems != 5 {
		t.Fatalf("problems: got %d want 5", rep.Problems)
	}
	// jis invoice me GST line hi nahi, wahan tax "kitaab me nahi" - zero nahi
	if r := byInv["INV002"]; r.TaxInBooks {
		t.Fatal("INV002 has no GST ledger line but the report says the tax is in the books")
	}
	if r := byInv["INV001"]; !r.TaxInBooks || r.TaxTally != 18000 {
		t.Fatalf("INV001 tax from the books: %+v", r)
	}
	// GSTIN return se aata hai
	if r := byInv["INV001"]; r.GSTIN != "07AAACA1111A1Z1" {
		t.Fatalf("GSTIN not carried from the return: %q", r.GSTIN)
	}
	// koi bhi row apne aap ka GSTIN nahi banati
	for _, r := range rep.Rows {
		if r.Status == "only-tally" && r.GSTIN != "" {
			t.Fatalf("a books-only row invented a GSTIN: %q", r.GSTIN)
		}
	}
}

func TestReconcileNeedsARealGSTR1(t *testing.T) {
	if _, err := reconcileGSTR1([]byte(`{"hello":"world"}`), booksFixture()); err == nil {
		t.Fatal("a file that is not a GSTR-1 was accepted")
	}
	if _, err := reconcileGSTR1([]byte(`not json`), booksFixture()); err == nil {
		t.Fatal("a file that is not JSON was accepted")
	}
}

// Invoice number ka roop: "INV/2026-27/0012" aur "inv-2026-27-12" ek hi hain.
func TestNormInvoice(t *testing.T) {
	same := [][2]string{
		{"INV/001", "inv-001"},
		{"INV/2026-27/0012", "INV-2026-27-12"},
		{"  SP/0007 ", "sp/7"},
	}
	for _, p := range same {
		if normInvoice(p[0]) != normInvoice(p[1]) {
			t.Fatalf("%q and %q should be the same invoice: %q vs %q", p[0], p[1], normInvoice(p[0]), normInvoice(p[1]))
		}
	}
	if normInvoice("INV/1") == normInvoice("INV/2") {
		t.Fatal("two different invoices were treated as one")
	}
}

// Report JSON me wahi naam hon jo screen padhti hai.
func TestReportMarshals(t *testing.T) {
	rep, _ := reconcileGSTR1(returnFixture(), booksFixture())
	b, err := json.Marshal(rep)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, k := range []string{"return_invoices", "tally_invoices", "matched", "problems", "rows", "notes"} {
		if !strings.Contains(string(b), `"`+k+`"`) {
			t.Fatalf("report is missing %q", k)
		}
	}
}

// B2C: return ki rate-wise row kitaab ki B2C sale ke saamne.
func TestReconcileB2C(t *testing.T) {
	rep, err := reconcileGSTR1(returnFixture(), booksFixture())
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if len(rep.B2C) == 0 {
		t.Fatal("no B2C rows at all")
	}
	byRate := map[float64]b2cRow{}
	for _, r := range rep.B2C {
		byRate[r.Rate] = r
	}
	r18, ok := byRate[18]
	if !ok {
		t.Fatalf("no 18%% row: %+v", rep.B2C)
	}
	if r18.Status != "matched" {
		t.Fatalf("18%% row should match: %+v", r18)
	}
	if r18.BooksTaxable != 10000 || r18.ReturnTaxable != 10000 {
		t.Fatalf("18%% taxable: books %v return %v", r18.BooksTaxable, r18.ReturnTaxable)
	}
	// jis invoice me GST line hi nahi, uska rate kitaab me nahi - -1 row
	if r, ok := byRate[-1]; !ok || r.Label != "rate not in the books" {
		t.Fatalf("the no-tax sale should sit in its own row: %+v", rep.B2C)
	}
	if rep.B2CProblems != 1 {
		t.Fatalf("b2c problems: got %d want 1", rep.B2CProblems)
	}
}

// HSN: return ka HSN saaransh kitaab ke HSN ke saamne.
func TestReconcileHSN(t *testing.T) {
	rep, err := reconcileGSTR1(returnFixture(), booksFixture())
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	byCode := map[string]hsnRow{}
	for _, r := range rep.HSN {
		byCode[r.HSN] = r
	}
	h, ok := byCode["0904"]
	if !ok {
		t.Fatalf("no 0904 row: %+v", rep.HSN)
	}
	// kitaab: INV/001 (1,00,000) + INV/002 (59,000) = 1,59,000
	if h.BooksTaxable != 159000 || h.BooksInvoices != 2 {
		t.Fatalf("0904 books side: %+v", h)
	}
	if h.Status != "differs" {
		t.Fatalf("0904 should differ from the return's 1,00,000: %+v", h)
	}
	if h.BooksQty != 70 {
		t.Fatalf("0904 quantity from the invoices: %v", h.BooksQty)
	}
	// bina HSN wala invoice alag row me, zero nahi
	no, ok := byCode["(no HSN on the invoice)"]
	if !ok {
		t.Fatalf("invoices without an HSN are missing: %+v", rep.HSN)
	}
	if no.Status != "books-no-hsn" || no.BooksInvoices != 1 {
		t.Fatalf("no-HSN row: %+v", no)
	}
	if rep.HSNProblems != 3 {
		t.Fatalf("hsn problems: got %d want 3", rep.HSNProblems)
	}
}
