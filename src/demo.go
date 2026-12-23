//go:build !console

package main

// 1.96: demo company.
//
// Rajiv apne asli hisaab cloud ke paas le jaane se pehle poora raasta dekh
// sakta hai - bina Tally ko chhue. Ek button demo company load karta hai:
// kuch party, darna vouchers, chhota bank statement, chaar mahine ke jod.
// Sab kuch usi pipeline se guzarta hai jo asli sync me chalta hai, isliye
// dashboard, phone aur cloud - teeno par wahi shape aati hai jo asli data
// par aati hai.
//
// Do sakhht shartein:
//  1. Demo load hone ke waqt Tally me likhne ka raasta band hai. Ek bhi demo
//     voucher uske asli Tally me nahi ja sakta.
//  2. Data me is_sample: true rehta hai, aur phone usi field se SAMPLE badge
//     dikhata hai - page ke apne sample se nahi.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const demoCompany = "Sample Traders (Demo Data)"

// demoVouchers: mahine ke hisaab se chhote, saaf vouchers.
// type, no, date(YYYYMMDD), party, amount, lines (name \t amount \t D/C)
type demoV struct {
	typ, no, ymd, party, narr string
	amount                    float64
	lines                     [][3]string // name, amount, D/C
}

func demoRows() (vch []map[string]string, ledg []map[string]string, entries []map[string]string) {
	type party struct {
		name, gstin string
		bal         float64 // + means he owes us (debtor)
		dr          bool
	}
	parties := []party{
		{"Agarwal & Sons", "07AACFA1234B1Z5", 184500, true},
		{"Sheela Lamin Carton Co", "24AACCS9876K1Z2", 96300, true},
		{"Nisarg Traders", "24ACPPJ0301LZM", 41200, true},
		{"Bombay Masala House", "", 58000, true},
		{"Kishan Lal & Brothers", "08AAFCK5555L1ZW", 74250, false},
		{"Gujarat Packaging", "24AAECG4321M1ZP", 31100, false},
	}
	// chaar mahine: Aug se Nov 2026
	type sale struct {
		ymd, no, party string
		taxable        float64
	}
	sales := []sale{
		{"20260812", "SH/041/26-27", "Agarwal & Sons", 42000},
		{"20260827", "SH/042/26-27", "Nisarg Traders", 18600},
		{"20260909", "SH/048/26-27", "Sheela Lamin Carton Co", 63500},
		{"20260924", "SH/049/26-27", "Bombay Masala House", 27400},
		{"20261007", "SH/055/26-27", "Agarwal & Sons", 51800},
		{"20261021", "SH/056/26-27", "Nisarg Traders", 33250},
		{"20261105", "SH/061/26-27", "Sheela Lamin Carton Co", 44900},
		{"20261119", "SH/062/26-27", "Bombay Masala House", 39700},
	}
	type purch struct {
		ymd, no, party string
		taxable        float64
	}
	purchs := []purch{
		{"20260806", "GP/011/26-27", "Kishan Lal & Brothers", 61000},
		{"20260903", "GP/014/26-27", "Gujarat Packaging", 22400},
		{"20261002", "GP/019/26-27", "Kishan Lal & Brothers", 48750},
		{"20261111", "GP/023/26-27", "Gujarat Packaging", 35100},
	}
	for _, s := range sales {
		cgst := demoRound2(s.taxable * 0.09)
		sgst := cgst
		total := demoRound2(s.taxable + cgst + sgst)
		vch = append(vch, map[string]string{
			"date": s.ymd, "type": "GST INVOICE", "no": s.no, "vouchernumber": s.no, "party": s.party,
			"narration": "Sale of goods", "amount": fmt.Sprintf("%.2f", total),
			"_ledgers": s.party + fmt.Sprintf("\t%.2f\tD", total) + "\n" +
				"Sales - Local" + fmt.Sprintf("\t%.2f\tC", s.taxable) + "\n" +
				"CGST" + fmt.Sprintf("\t%.2f\tC", cgst) + "\n" +
				"SGST" + fmt.Sprintf("\t%.2f\tC", sgst),
			"_items": "Black Pepper (PH)\t50 KGS\t620.00\t" + fmt.Sprintf("%.2f", s.taxable),
		})
	}
	for _, p := range purchs {
		igst := demoRound2(p.taxable * 0.05)
		total := demoRound2(p.taxable + igst)
		vch = append(vch, map[string]string{
			"date": p.ymd, "type": "InterState Purchase", "no": p.no, "vouchernumber": p.no, "party": p.party,
			"narration": "Goods received", "amount": fmt.Sprintf("%.2f", total),
			"_ledgers": p.party + fmt.Sprintf("\t%.2f\tC", total) + "\n" +
				"Purchase - Local" + fmt.Sprintf("\t%.2f\tD", p.taxable) + "\n" +
				"IGST" + fmt.Sprintf("\t%.2f\tD", igst),
			"_items": "Bardana (Bag)\t200 BAG\t175.00\t" + fmt.Sprintf("%.2f", p.taxable),
		})
	}
	// receipts: party se paisa aaya, bank me gaya
	type receipt struct {
		ymd, no, party string
		amount         float64
	}
	recs := []receipt{
		{"20260820", "RCT/021", "Agarwal & Sons", 40000},
		{"20260915", "RCT/027", "Sheela Lamin Carton Co", 50000},
		{"20261012", "RCT/033", "Nisarg Traders", 30000},
		{"20261116", "RCT/041", "Agarwal & Sons", 45000},
	}
	for _, r := range recs {
		vch = append(vch, map[string]string{
			"date": r.ymd, "type": "Receipt", "no": r.no, "vouchernumber": r.no, "party": r.party,
			"narration": "Collection against credit", "amount": fmt.Sprintf("%.2f", r.amount),
			"_ledgers": "HDFC Bank" + fmt.Sprintf("\t%.2f\tD", r.amount) + "\n" +
				r.party + fmt.Sprintf("\t%.2f\tC", r.amount),
		})
	}
	// payments: freight aur bhugtan
	pays := []receipt{
		{"20260825", "PMT/018", "Kishan Lal & Brothers", 35000},
		{"20260922", "PMT/024", "Gujarat Packaging", 20000},
		{"20261018", "PMT/030", "Freight Carrier", 12500},
		{"20261122", "PMT/038", "Kishan Lal & Brothers", 30000},
	}
	for _, p := range pays {
		vch = append(vch, map[string]string{
			"date": p.ymd, "type": "Payment", "no": p.no, "vouchernumber": p.no, "party": p.party,
			"narration": "Paid by bank", "amount": fmt.Sprintf("%.2f", p.amount),
			"_ledgers": p.party + fmt.Sprintf("\t%.2f\tD", p.amount) + "\n" +
				"HDFC Bank" + fmt.Sprintf("\t%.2f\tC", p.amount),
		})
	}

	// ledgers with closing balances (Tally shape)
	addLedger := func(name, parent string, bal float64, dr bool) {
		sign := ""
		if !dr {
			sign = "-"
		}
		ledg = append(ledg, map[string]string{
			"name": name, "parent": parent,
			"closingbalance": fmt.Sprintf("%s%.2f", sign, bal),
		})
	}
	for _, p := range parties {
		parent := "Sundry Debtors"
		if !p.dr {
			parent = "Sundry Creditors"
		}
		addLedger(p.name, parent, p.bal, p.dr)
	}
	addLedger("Cash", "Cash-in-Hand", 42500, true)
	addLedger("HDFC Bank", "Bank Accounts", 168300, true)
	addLedger("Sales - Local", "Sales Accounts", 320150, false)
	addLedger("Purchase - Local", "Purchase Accounts", 167250, true)
	addLedger("Freight Inward", "Direct Expenses", 12500, true)
	addLedger("CGST", "Duties & Taxes", 28813.50, true)
	addLedger("SGST", "Duties & Taxes", 28813.50, true)
	addLedger("IGST", "Duties & Taxes", 8362.50, true)
	addLedger("Freight Carrier", "Sundry Creditors", 12500, false)

	// voucher -> ledger entries (dashboard ke jod ke liye)
	for _, v := range vch {
		no := v["no"]
		for _, ln := range strings.Split(v["_ledgers"], "\n") {
			f := strings.Split(ln, "\t")
			if len(f) < 3 {
				continue
			}
			entries = append(entries, map[string]string{
				"vouchernumber": no, "ledgername": f[0], "amount": f[1],
			})
		}
	}
	return vch, ledg, entries
}

func demoRound2(f float64) float64 {
	return float64(int64(f*100+0.5)) / 100
}

// demoPayload: wahi map jo asli sync banata hai, bas is_sample true aur
// company demo ki. Jod usi buildDash se aate hain jo asli data par chalta hai.
func demoPayload() map[string]interface{} {
	vch, ledg, entries := demoRows()
	vouchersFull, withLines, withUdf := buildVouchers(vch)
	dash := buildDash(vch, ledg, entries, "Demo company: sample figures, not your books")
	debtors := []dashItem{}
	creditors := []dashItem{}
	for _, l := range ledg {
		name := pick(l, "name", "ledgername")
		parent := strings.ToLower(pick(l, "parent", "parentgroup"))
		amt, dr, ok := balOf(pick(l, "closingbalance"))
		if !ok || amt == 0 {
			continue
		}
		it := dashItem{Party: name, Amount: amt}
		switch {
		case strings.Contains(parent, "debtor"):
			debtors = append(debtors, it)
			_ = dr
		case strings.Contains(parent, "creditor"):
			creditors = append(creditors, it)
		}
	}
	now := time.Now().Format("2006-01-02 15:04")
	data := map[string]interface{}{
		"app_name":          APP_NAME,
		"company":           demoCompany,
		"is_sample":         true,
		"demo":              true,
		"generated_at":      now,
		"fin_year":          "Books from 01-Apr-2026",
		"snapshot_id":       fmt.Sprintf("DEMO-%s", time.Now().Format("20060102-150405")),
		"sales_monthly":     demoMonthly(vch, "sales"),
		"purchases_monthly": demoMonthly(vch, "purchase"),
		"cash_bank": []map[string]interface{}{
			{"name": "Cash", "amount": 42500},
			{"name": "HDFC Bank", "amount": 168300},
		},
		"debtors":             debtors,
		"creditors":           creditors,
		"recent_vouchers":     recentVouchers(vouchersFull),
		"vouchers":            vouchersFull,
		"vouchers_count":      len(vouchersFull),
		"vouchers_with_lines": withLines,
		"vouchers_with_udf":   withUdf,
		"dash":                dash,
		"balance_source":      "demo company",
	}
	return data
}

// recentVouchers: dashboard ki "recent" list - taareekh ke ulta kram me.
func recentVouchers(vs []VoucherFull) []map[string]interface{} {
	out := []map[string]interface{}{}
	n := len(vs)
	for i := n - 1; i >= 0 && len(out) < 8; i-- {
		v := vs[i]
		// 1.302: the same shape the live snapshot sends - date_iso and the
		// voucher's own lines - so the demo page proves what the real one does.
		row := map[string]interface{}{
			"date": v.Date, "date_iso": v.DateISO, "type": v.Type, "no": v.No,
			"party": v.Party, "amount": v.Amount,
		}
		if len(v.Ledgers) > 0 {
			row["ledgers"] = v.Ledgers
		}
		if len(v.Items) > 0 {
			row["items"] = v.Items
		}
		out = append(out, row)
	}
	return out
}

// demoLoad: demo company ko hi "aaj ka data" bana do, file me likho, aur
// cloud par bhej do (agar cloud on hai). Tally se kuch nahi padha jaata.
func demoLoad() error {
	data := demoPayload()
	blob, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Join(BASE_DIR, PRIVATE_DIR)
	os.MkdirAll(dir, 0755)
	if err := writeFileAtomic(filepath.Join(dir, OUT_FILE), blob); err != nil {
		return err
	}
	RESULT_DATA = data
	CLOUD_PLAIN = blob
	dataGen.Add(1)
	st.mu.Lock()
	st.settings.DemoOn = true
	s := st.settings
	st.mu.Unlock()
	saveSettingsFile(s)
	logSync("Demo company loaded: " + demoCompany)
	fbPushAsync()
	return nil
}

// demoOff: demo hata do. Purana asli data jaan-boojh kar nahi chhedte -
// agla sync apne aap asli data le aayega.
func demoOff() error {
	st.mu.Lock()
	st.settings.DemoOn = false
	s := st.settings
	st.mu.Unlock()
	saveSettingsFile(s)
	RESULT_DATA = nil
	CLOUD_PLAIN = nil
	logSync("Demo company closed")
	return nil
}

func demoHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == "POST" {
		var in struct {
			On bool `json:"on"`
		}
		json.NewDecoder(r.Body).Decode(&in)
		var err error
		if in.On {
			err = demoLoad()
		} else {
			err = demoOff()
		}
		if err != nil {
			writeJSON(w, map[string]interface{}{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, map[string]interface{}{"ok": true, "on": demoOn()})
		return
	}
	st.mu.Lock()
	on := st.settings.DemoOn
	st.mu.Unlock()
	writeJSON(w, map[string]interface{}{"on": on, "company": demoCompany})
}

// demoMonthly: mahine ke hisaab se jod, wahi shape jo asli sync bhejta hai.
func demoMonthly(vch []map[string]string, want string) []map[string]interface{} {
	type key struct{ y, m int }
	sums := map[key]float64{}
	for _, r := range vch {
		if inferView(pick(r, "type", "vouchertypename", "vchtype")) != want {
			continue
		}
		d, ok := tdate(pick(r, "date", "voucherdate"))
		if !ok {
			continue
		}
		sums[key{d.Year(), int(d.Month())}] += pickNum(r, "amount", "voucheramount")
	}
	keys := []key{}
	for k := range sums {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].y != keys[j].y {
			return keys[i].y < keys[j].y
		}
		return keys[i].m < keys[j].m
	})
	out := []map[string]interface{}{}
	for _, k := range keys {
		out = append(out, map[string]interface{}{
			"month":  fmt.Sprintf("%s %d", MONTHS[k.m-1], k.y),
			"amount": demoRound2(sums[k]),
		})
	}
	return out
}
