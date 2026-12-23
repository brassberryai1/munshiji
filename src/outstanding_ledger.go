package main

// outstanding_ledger.go - 1.321: Outstanding ka total Tally ke ledger se.
//
// Bills Receivable me wo receipt nahi ghatti jo kisi bill se adjust nahi hui
// (On Account). Spice House me bill-wise jod Rs 1.16 crore tha, jabki Sundry
// Debtors Rs 76.53 lakh. Isliye har party ka baaki uske ledger closing se
// liya jaata hai; bina adjust wali rakam sabse purane bill se ghatayi jaati
// hai (FIFO) - ye hamara niyam hai, Tally ka nahi, aur screen par likha hai.

import (
	"sort"
	"strconv"
	"strings"
	"time"
)

func matchLedgerBalances(o Outstanding, ledgers []map[string]string, group string, drSide bool, today time.Time) Outstanding {
	bal := map[string]int{}
	var names []string
	for _, l := range ledgers {
		name := strings.TrimSpace(pick(l, "name", "ledgername"))
		if name == "" || !strings.EqualFold(strings.TrimSpace(groupOfLedger(name)), group) {
			continue
		}
		amt, dr, ok := balOf(pick(l, "closingbalance", "closing_balance", "closing", "balance"))
		if !ok {
			continue
		}
		v := ir(amt)
		if dr != drSide {
			v = -v
		}
		k := strings.ToLower(name)
		if _, seen := bal[k]; !seen {
			names = append(names, name)
		}
		bal[k] = v
	}
	// Tally ne balance hi nahi bheja to jo tha wahi rehta hai.
	if len(names) == 0 {
		return o
	}
	have := map[string]Party{}
	for _, p := range o.Parties {
		k := strings.ToLower(strings.TrimSpace(p.Name))
		if _, ok := bal[k]; !ok {
			// is party ka ledger balance nahi aaya - bills jaise the waise
			names = append(names, p.Name)
			bal[k] = p.Total
		}
		have[k] = p
	}

	out := Outstanding{Ageing: map[string]int{"b0_30": 0, "b31_60": 0, "b61_90": 0, "b90p": 0}, Parties: []Party{}}
	unadjusted := 0
	for _, name := range names {
		k := strings.ToLower(strings.TrimSpace(name))
		want := bal[k]
		p, ok := have[k]
		if !ok {
			p = Party{Name: name, Dr: drSide, Bills: []BillEntry{}}
		}
		billed := 0
		for _, b := range p.Bills {
			billed += b.Amount
		}
		if want == 0 {
			unadjusted += billed
			continue
		}
		switch {
		case want < 0:
			// ulta balance (advance): is taraf se ghatta hai, bill nahi.
			unadjusted += billed
			p.Bills = []BillEntry{}
			out.CreditCount++
			out.CreditTotal -= want
		case billed > want:
			extra := billed - want
			unadjusted += extra
			sort.SliceStable(p.Bills, func(i, j int) bool { return p.Bills[i].Due > p.Bills[j].Due })
			for i := range p.Bills {
				cut := p.Bills[i].Amount
				if cut > extra {
					cut = extra
				}
				p.Bills[i].Amount -= cut
				extra -= cut
			}
		case billed < want && len(p.Bills) > 0:
			p.Bills = append(p.Bills, BillEntry{Bill: "On account", Date: today.Format("02-Jan-2006"), Amount: want - billed})
		}
		p.Total, p.B030, p.B3160, p.B6190, p.B90p = want, 0, 0, 0, 0
		if len(p.Bills) == 0 {
			p.B030 = want
		}
		for _, b := range p.Bills {
			switch ageBucket(b.Due) {
			case "b0_30":
				p.B030 += b.Amount
			case "b31_60":
				p.B3160 += b.Amount
			case "b61_90":
				p.B6190 += b.Amount
			default:
				p.B90p += b.Amount
			}
		}
		out.Total += p.Total
		out.Ageing["b0_30"] += p.B030
		out.Ageing["b31_60"] += p.B3160
		out.Ageing["b61_90"] += p.B6190
		out.Ageing["b90p"] += p.B90p
		out.Parties = append(out.Parties, p)
	}
	sort.Slice(out.Parties, func(i, j int) bool { return out.Parties[i].Total > out.Parties[j].Total })
	out.TallyTotal = out.Total
	out.Basis = "ledger"
	if unadjusted > 0 {
		OUTSTANDING_NOTE = append(OUTSTANDING_NOTE, group+": Rs "+strconv.Itoa(unadjusted)+" of Tally's open bills is not owed as per the ledger balances (receipts or payments not set against bills); it is taken off the oldest bills first.")
	}
	return out
}
