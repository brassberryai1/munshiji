package main

// forecast.go - 1.369: "Agle 30 din" - cash flow forecast.
//
// Sirf Tally ki due date par: Bills Receivable (aana hai) aur Bills Payable
// (jaana hai) ke har khule bill ki due date. Kuch andaze se nahi -
//   - jis bill ki due date Tally ne nahi bheji, wo forecast me nahi judta,
//     alag "due date nahi" me gina jaata hai;
//   - jo bill pehle hi due nikal chuka (overdue), wo bhi alag gina jaata hai,
//     kyunki wo kab aayega/jayega Tally nahi batata;
//   - kiraya, salary jaise kharche jo bill nahi hain, isme nahi aate.
// Shuruaati figure Tally ka cash + bank closing hai (Aaj ka haal wala).
// PC aur phone dono isi ek jagah se padhte hain.

import (
	"sort"
	"time"
)

type fcWeek struct {
	From      string  `json:"from"` // yyyymmdd
	To        string  `json:"to"`
	FromLabel string  `json:"from_label"`
	ToLabel   string  `json:"to_label"`
	In        float64 `json:"in"`
	InN       int     `json:"in_n"`
	Out       float64 `json:"out"`
	OutN      int     `json:"out_n"`
	Net       float64 `json:"net"`
	Closing   float64 `json:"closing,omitempty"` // cash+bank + ab tak ka net; sirf tab jab cash+bank aaya
}

type fcBill struct {
	Party   string  `json:"party"`
	Bill    string  `json:"bill"`
	Due     string  `json:"due"` // yyyymmdd
	DueLbl  string  `json:"due_label"`
	Amount  float64 `json:"amount"`
	DaysOut int     `json:"days"` // aaj se kitne din baad (overdue me kitne din pehle)
}

type fcSide struct {
	Next30     float64  `json:"next30"`
	Next30N    int      `json:"next30_n"`
	Overdue    float64  `json:"overdue"`
	OverdueN   int      `json:"overdue_n"`
	Later      float64  `json:"later"` // 30 din ke baad due
	LaterN     int      `json:"later_n"`
	NoDue      float64  `json:"no_due"` // Tally ne due date nahi di
	NoDueN     int      `json:"no_due_n"`
	Upcoming   []fcBill `json:"upcoming"`    // agle 30 din, due date ke kram me, pehle 8
	OverdueTop []fcBill `json:"overdue_top"` // sabse bade overdue, pehle 5
	Basis      string   `json:"basis"`
}

const fcDays = 30

// forecastDue: BillEntry.DueDate "02-Jan-2006" ya yyyymmdd.
func forecastDue(s string) (time.Time, bool) {
	if s == "" {
		return time.Time{}, false
	}
	if t, ok := tdate(s); ok && len(s) == 8 {
		return t, true
	}
	if t, err := time.Parse("02-Jan-2006", s); err == nil {
		return t, true
	}
	if y := tallyDateYMD(s); y != "" {
		return tdate(y)
	}
	return time.Time{}, false
}

func forecastSide(o Outstanding, today time.Time, weeks []fcWeek, in bool) fcSide {
	end := today.AddDate(0, 0, fcDays)
	s := fcSide{Upcoming: []fcBill{}, OverdueTop: []fcBill{}, Basis: o.Basis}
	var up, od []fcBill
	for _, p := range o.Parties {
		// Tally ne is party ka bill-wise nahi diya (sirf party ka baaki) - to
		// due date bhi nahi; poora baaki "due date nahi" me.
		if len(p.Bills) == 0 && p.Total > 0 {
			s.NoDue += float64(p.Total)
			s.NoDueN++
			continue
		}
		for _, b := range p.Bills {
			if b.Amount <= 0 {
				continue
			}
			a := float64(b.Amount)
			d, ok := forecastDue(b.DueDate)
			if !ok {
				s.NoDue += a
				s.NoDueN++
				continue
			}
			days := int(d.Sub(today).Hours() / 24)
			fb := fcBill{Party: p.Name, Bill: b.Bill, Due: d.Format("20060102"), DueLbl: tallyDate(d.Format("20060102")), Amount: a, DaysOut: days}
			switch {
			case d.Before(today):
				s.Overdue += a
				s.OverdueN++
				fb.DaysOut = -days
				od = append(od, fb)
			case d.After(end):
				s.Later += a
				s.LaterN++
			default:
				s.Next30 += a
				s.Next30N++
				up = append(up, fb)
				ymd := fb.Due
				for i := range weeks {
					if ymd >= weeks[i].From && ymd <= weeks[i].To {
						if in {
							weeks[i].In += a
							weeks[i].InN++
						} else {
							weeks[i].Out += a
							weeks[i].OutN++
						}
						break
					}
				}
			}
		}
	}
	sort.SliceStable(up, func(i, j int) bool {
		if up[i].Due != up[j].Due {
			return up[i].Due < up[j].Due
		}
		return up[i].Amount > up[j].Amount
	})
	sort.SliceStable(od, func(i, j int) bool { return od[i].Amount > od[j].Amount })
	if len(up) > 8 {
		up = up[:8]
	}
	if len(od) > 5 {
		od = od[:5]
	}
	if up != nil {
		s.Upcoming = up
	}
	if od != nil {
		s.OverdueTop = od
	}
	s.Next30, s.Overdue, s.Later, s.NoDue = round2(s.Next30), round2(s.Overdue), round2(s.Later), round2(s.NoDue)
	return s
}

// buildForecast: todayYMD = PC ki aaj ki date (sync ke waqt).
func buildForecast(debtors, creditors Outstanding, cashBank []NameAmt, todayYMD string) map[string]interface{} {
	today, ok := tdate(todayYMD)
	if !ok {
		return nil
	}
	// Chaar khaane: 1-7, 8-14, 15-21, 22-30 din (aaj ko din 0 gin kar).
	var weeks []fcWeek
	for _, r := range [][2]int{{0, 6}, {7, 13}, {14, 20}, {21, fcDays}} {
		f := today.AddDate(0, 0, r[0]).Format("20060102")
		t := today.AddDate(0, 0, r[1]).Format("20060102")
		weeks = append(weeks, fcWeek{From: f, To: t, FromLabel: tallyDate(f), ToLabel: tallyDate(t)})
	}
	rec := forecastSide(debtors, today, weeks, true)
	pay := forecastSide(creditors, today, weeks, false)

	out := map[string]interface{}{
		"date":       todayYMD,
		"date_label": tallyDate(todayYMD),
		"to":         weeks[len(weeks)-1].To,
		"to_label":   weeks[len(weeks)-1].ToLabel,
		"days":       fcDays,
		"in":         rec,
		"out":        pay,
		"net":        round2(rec.Next30 - pay.Next30),
	}
	haveCB := len(cashBank) > 0
	var cb float64
	if haveCB {
		for _, c := range cashBank {
			if c.Exact != 0 {
				cb += c.Exact
			} else {
				cb += float64(c.Amount)
			}
		}
		cb = round2(cb)
		out["cash_bank"] = cb
		out["closing"] = round2(cb + rec.Next30 - pay.Next30)
	}
	run := cb
	for i := range weeks {
		weeks[i].In, weeks[i].Out = round2(weeks[i].In), round2(weeks[i].Out)
		weeks[i].Net = round2(weeks[i].In - weeks[i].Out)
		run += weeks[i].Net
		if haveCB {
			weeks[i].Closing = round2(run)
		}
	}
	out["weeks"] = weeks
	// Koi bhi bill due date ke saath nahi aaya to forecast khaali hai - ye
	// "0 aayega" nahi, "Tally ne due date nahi di" hai. Screen yahi likhti hai.
	dated := rec.Next30N + rec.OverdueN + rec.LaterN + pay.Next30N + pay.OverdueN + pay.LaterN
	out["has_due_dates"] = dated > 0
	out["basis"] = "From Tally's Bills Receivable and Bills Payable: each open bill by its due date. Bills without a due date, overdue bills, and expenses that are not bills (rent, salary) are not in the 30-day figure."
	return out
}
