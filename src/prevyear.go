package main

import (
	"fmt"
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
