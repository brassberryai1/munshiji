package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// 1.407: dashboard ke "pichhle saal ka wahi mahina" tooltip ke liye sales ka
// month-wise jod, sync period se theek pehle ke 12 mahino ka. Koi naya Tally
// request nahi: sirf wahi vouchers jo is sync me pehle se hain (incremental
// cache ya register jo range se bahar bhi bhej deta hai) aur jo period ke
// bahar hone ki wajah se baaki screens se hata diye jaate hain. Jo mahina
// yahan nahi hai, screen use "not in this sync" hi likhti hai - andaza nahi.
var SALES_MONTHLY_PREV = []MonthAmt{}

// prevYearSalesMonthly: from (yyyymmdd) se pehle ke 12 mahino ke sales
// vouchers ka mahine-war jod. Galat from par khaali list, chup-chaap kuch nahi
// banta.
func prevYearSalesMonthly(rows []map[string]string, from string) []MonthAmt {
	out := []MonthAmt{}
	f, ok := tdate(from)
	if !ok {
		return out
	}
	start := f.AddDate(-1, 0, 0)
	type ym struct{ y, m int }
	sum := map[ym]float64{}
	for _, r := range rows {
		d, ok := tdate(pick(r, "date", "voucherdate"))
		if !ok || d.Before(start) || !d.Before(f) {
			continue
		}
		// Wahi andaza jo is saal ke sales_monthly me lagta hai (main.go 1.95).
		if inferView(strings.ToLower(pick(r, "type", "vouchertypename", "vchtype"))) != "sales" {
			continue
		}
		amt := pickNum(r, "amount", "voucheramount")
		if amt < 0 {
			amt = -amt
		}
		if amt == 0 {
			continue
		}
		sum[ym{d.Year(), int(d.Month())}] += amt
	}
	var keys []ym
	for k := range sum {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].y != keys[j].y {
			return keys[i].y < keys[j].y
		}
		return keys[i].m < keys[j].m
	})
	for _, k := range keys {
		out = append(out, MonthAmt{Month: fmt.Sprintf("%s %d", MONTHS[k.m-1], k.y), Amount: ir(sum[k])})
	}
	return out
}

// prevYearWindow: log line ke liye wo 12 mahine jo dekhe gaye.
func prevYearWindow(from string) string {
	f, ok := tdate(from)
	if !ok {
		return ""
	}
	return f.AddDate(-1, 0, 0).Format("02-Jan-2006") + " to " + f.Add(-24*time.Hour).Format("02-Jan-2006")
}

// ---------- 1.439: pichhla saal Tally se hi ----------

// PrevMonth: ek mahine ka jod, pichhle saal ka. Sirf wahi mahine jo Tally ne
// bheje - jo nahi aaya wo list me hi nahi (screen "Tally ne nahi bheja" likhti
// hai, andaza nahi lagati).
type PrevMonth struct {
	Month     string  `json:"month"` // "Apr 2025"
	Sales     float64 `json:"sales"`
	Purchase  float64 `json:"purchase"`
	CashIn    float64 `json:"cash_in"` // cash + bank, dono milkar (dashboard ka tile)
	CashOut   float64 `json:"cash_out"`
	Expense   float64 `json:"expense"` // sirf tab jab ledger groups mile hon
	Profit    float64 `json:"profit"`  // sales - purchase - expense
	HasProfit bool    `json:"has_profit"`
}

// PrevYear: pichhle 12 mahine ka jod aur uski sachchai - kahan se aaya, kya
// maanga gaya, kya nahi mila.
type PrevYear struct {
	From   string      `json:"from"`
	To     string      `json:"to"`
	Source string      `json:"source"` // tally | sync | ""
	Asked  bool        `json:"asked"`
	Note   string      `json:"note,omitempty"`
	Months []PrevMonth `json:"months"`
}

// PREV_YEAR: sync ke baad DASH me jaata hai.
var PREV_YEAR = PrevYear{}

// prevYearAggregate: pichhle saal ki rows se mahine-war jod. Pure function.
// groups (ledger -> group ka naam) na ho to expense/profit nahi bante aur
// HasProfit false rehta hai - jhoota profit kabhi nahi.
func prevYearAggregate(rows []map[string]string, from, to string, groups map[string]string) PrevYear {
	out := PrevYear{From: from, To: to, Months: []PrevMonth{}}
	f, okF := tdate(from)
	t, okT := tdate(to)
	if !okF || !okT || !t.After(f) {
		out.Note = "The previous year's dates could not be read, so nothing is shown."
		return out
	}
	type key struct{ y, m int }
	agg := map[key]*PrevMonth{}
	order := []key{}
	for _, r := range rows {
		d, ok := tdate(pick(r, "date", "voucherdate"))
		if !ok || d.Before(f) || d.After(t) {
			continue
		}
		k := key{d.Year(), int(d.Month())}
		cur := agg[k]
		if cur == nil {
			cur = &PrevMonth{Month: fmt.Sprintf("%s %d", MONTHS[int(d.Month())-1], d.Year())}
			agg[k] = cur
			order = append(order, k)
		}
		amt := pickNum(r, "amount", "voucheramount")
		if amt < 0 {
			amt = -amt
		}
		if amt == 0 {
			continue
		}
		switch inferView(strings.ToLower(pick(r, "type", "vouchertypename", "vchtype"))) {
		case "sales":
			cur.Sales += amt
		case "purchase":
			cur.Purchase += amt
		case "bank_receipt":
			cur.CashIn += amt
		case "payment":
			cur.CashOut += amt
			// payment hi expense hota hai, par sirf jab uska ledger kharch ka
			// head ho - groups mile hon tab hi.
			if groups != nil {
				if g := strings.ToLower(groups[pick(r, "ledger", "ledgername")]); strings.Contains(g, "expense") {
					cur.Expense += amt
				}
			}
		}
	}
	sort.Slice(order, func(i, j int) bool {
		if order[i].y != order[j].y {
			return order[i].y < order[j].y
		}
		return order[i].m < order[j].m
	})
	for _, k := range order {
		m := *agg[k]
		if groups != nil {
			m.Profit = r2(m.Sales - m.Purchase - m.Expense)
			m.HasProfit = true
		}
		m.Sales, m.Purchase = r2(m.Sales), r2(m.Purchase)
		m.CashIn, m.CashOut, m.Expense = r2(m.CashIn), r2(m.CashOut), r2(m.Expense)
		out.Months = append(out.Months, m)
	}
	if len(out.Months) == 0 {
		out.Note = "Tally sent no vouchers for the previous year."
	}
	if groups == nil && len(out.Months) > 0 {
		out.Note = "The profit trend needs the ledger groups from the same reply; without them only sales, purchase and cash are shown."
	}
	return out
}

// prevYearRange: FROM_DATE se theek pehle ke 12 mahine.
func prevYearRange(from string) (string, string, bool) {
	f, ok := tdate(from)
	if !ok {
		return "", "", false
	}
	start := f.AddDate(-1, 0, 0)
	end := f.Add(-24 * time.Hour)
	return start.Format("20060102"), end.Format("20060102"), true
}

// r2: do dasamlav tak, jaisa baaki screens dikhati hain.
func r2(v float64) float64 { return math.Round(v*100) / 100 }
