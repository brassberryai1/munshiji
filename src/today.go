package main

// today.go - 1.367: "Aaj ka haal" card. PC aur phone dono isi ek jagah se
// padhte hain, taaki dono par figure ek hi rahe.
//
// Sirf wahi jo Tally se aaya: cash + bank ke closing balance, Sundry Debtors
// aur Creditors ke total, aur Day Book ke vouchers (money vouchers hi, jaise
// baaki dashboard). Kuch andaze se nahi bharta - jo nahi aaya wo 0 nahi,
// khaali rehta hai.

import "time"

type todayBucket struct {
	Sales     float64 `json:"sales"`
	SalesN    int     `json:"sales_n"`
	Receipts  float64 `json:"receipts"`
	ReceiptsN int     `json:"receipts_n"`
	Payments  float64 `json:"payments"`
	PaymentsN int     `json:"payments_n"`
	Purchase  float64 `json:"purchase"`
	PurchaseN int     `json:"purchase_n"`
	From      string  `json:"from"` // yyyymmdd
	To        string  `json:"to"`
	FromLabel string  `json:"from_label"`
	ToLabel   string  `json:"to_label"`
}

func (b *todayBucket) add(r bookRow) {
	a := r.Amount
	if a < 0 {
		a = -a
	}
	switch r.Bucket {
	case "sales":
		b.Sales += a
		b.SalesN++
	case "bank_receipt":
		b.Receipts += a
		b.ReceiptsN++
	case "payment":
		b.Payments += a
		b.PaymentsN++
	case "purchase":
		b.Purchase += a
		b.PurchaseN++
	}
}

// pctChange: pichhle se kitna upar/neeche, %. Pichhla 0 ho to nil.
func pctChange(now, before float64) interface{} {
	if before == 0 {
		return nil
	}
	return round2((now - before) * 100 / before)
}

// buildToday: today = yyyymmdd (PC ki aaj ki date, sync ke waqt).
func buildToday(rows []bookRow, cashBank []NameAmt, debtors, creditors Outstanding, today string) map[string]interface{} {
	t, ok := tdate(today)
	if !ok {
		return nil
	}
	ymd := func(x time.Time) string { return x.Format("20060102") }
	lbl := func(s string) string { return tallyDate(s) }

	// Is mahine 1 tarikh se aaj tak, aur pichhle mahine ki 1 se usi tarikh tak
	// (31 Mar ke saamne 28/29 Feb - mahina chhota ho to uski aakhri tarikh).
	mFrom := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	pFrom := mFrom.AddDate(0, -1, 0)
	pEnd := mFrom.AddDate(0, 0, -1)
	pTo := time.Date(pFrom.Year(), pFrom.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	if pTo.After(pEnd) {
		pTo = pEnd
	}
	day := todayBucket{From: today, To: today, FromLabel: lbl(today), ToLabel: lbl(today)}
	mtd := todayBucket{From: ymd(mFrom), To: today, FromLabel: lbl(ymd(mFrom)), ToLabel: lbl(today)}
	prev := todayBucket{From: ymd(pFrom), To: ymd(pTo), FromLabel: lbl(ymd(pFrom)), ToLabel: lbl(ymd(pTo))}

	last := ""
	for _, r := range rows {
		if !r.Money || r.YMD == "" {
			continue
		}
		if r.YMD <= today && r.YMD > last {
			last = r.YMD
		}
		if r.YMD == today {
			day.add(r)
		}
		if r.YMD >= mtd.From && r.YMD <= mtd.To {
			mtd.add(r)
		}
		if r.YMD >= prev.From && r.YMD <= prev.To {
			prev.add(r)
		}
	}

	out := map[string]interface{}{
		"date":       today,
		"date_label": lbl(today),
		"today":      day,
		"mtd":        mtd,
		"prev_mtd":   prev,
		"change_pct": map[string]interface{}{
			"sales":    pctChange(mtd.Sales, prev.Sales),
			"receipts": pctChange(mtd.Receipts, prev.Receipts),
			"payments": pctChange(mtd.Payments, prev.Payments),
			"purchase": pctChange(mtd.Purchase, prev.Purchase),
		},
		"last_entry":       last,
		"last_entry_label": lbl(last),
		"basis":            "From Tally in this sync: cash and bank closing balances, Sundry Debtors and Creditors totals, and money vouchers by date. Sales are bill totals including GST.",
	}
	if len(cashBank) > 0 {
		var cb float64
		for _, c := range cashBank {
			if c.Exact != 0 {
				cb += c.Exact
			} else {
				cb += float64(c.Amount)
			}
		}
		// Upar ke cash_bank jaisa hi: + matlab paisa haath/bank me (Dr), - matlab overdraft (Cr).
		out["cash_bank"] = round2(cb)
		out["cash_bank_n"] = len(cashBank)
	}
	if len(debtors.Parties) > 0 || debtors.Total != 0 {
		out["receivables"] = debtors.Total
	}
	if len(creditors.Parties) > 0 || creditors.Total != 0 {
		out["payables"] = creditors.Total
	}
	return out
}
