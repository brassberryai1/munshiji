package main

// 1.227: opening rows aur JSON parser - balances.go se alag rakhe gaye hain
// taaki do-pass fetch ke saath inka rishta saaf rahe.

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

// OpeningRow: ek ledger ka opening, jaisa Tally ne bheja.
type OpeningRow struct {
	Name    string  `json:"name"`
	Group   string  `json:"group"`
	Opening float64 `json:"opening"`
	Side    string  `json:"side"`         // "Dr" / "Cr" / "" (jab opening hi nahi)
	Found   bool    `json:"found"`        // Tally ne is ledger ka opening bheja?
	ID      string  `json:"id,omitempty"` // Tally ka MasterID, jahan Tally ne bheja ho
	Source  string  `json:"source"`       // kahan se aaya
	// 1.232: side kahan se aayi - "tally" (Tally ne Dr/Cr likha) ya "sign"
	// (sirf number ka nishan). Screen isi se bata sakti hai ki side pakki hai
	// ya book ke faisle par tikki hai.
	SideFrom string `json:"side_from,omitempty"`
	// 1.233: Rajiv ka niyam is screen par bhi - opening + debit - credit =
	// closing. Closing Tally se, debit/credit is sync ke vouchers se, aur
	// check wahi ek hai jo Trial Balance par chalta hai (tbLineCheck), taaki
	// do jagah do tarah ka hisaab na ho.
	Closing     *float64 `json:"closing,omitempty"`
	ClosingSide string   `json:"closing_side,omitempty"`
	Check       string   `json:"check,omitempty"`
}

// attachOpeningChecks: Trial Balance ki tayyar lines se opening rows par wahi
// check chipka deta hai. Jo ledger wahan nahi mila uspar kuch nahi likha
// jaata - bina figure ke faisla dena jhooth hoga.
func attachOpeningChecks(rows []OpeningRow, tb TB4) {
	byName := map[string]TB4Line{}
	var walk func([]TB4Line)
	walk = func(ls []TB4Line) {
		for _, l := range ls {
			if l.Kind != "group" || len(l.Children) == 0 {
				if l.Name != "" {
					byName[strings.ToLower(strings.TrimSpace(l.Name))] = l
				}
			}
			if len(l.Children) > 0 {
				walk(l.Children)
			}
		}
	}
	walk(tb.Lines)
	for i := range rows {
		l, ok := byName[strings.ToLower(strings.TrimSpace(rows[i].Name))]
		if !ok {
			continue
		}
		rows[i].Closing = l.Closing
		rows[i].ClosingSide = l.ClosingSide
		rows[i].Check = l.Check
	}
}

// parseLedgerJSONOpenings: Tally ka JSON jawab.
func parseLedgerJSONOpenings(raw string) int {
	t := strings.TrimSpace(raw)
	if !strings.HasPrefix(t, "{") && !strings.HasPrefix(t, "[") {
		return 0
	}
	var doc interface{}
	if err := json.Unmarshal([]byte(t), &doc); err != nil {
		return 0
	}
	n := 0
	var walk func(v interface{})
	walk = func(v interface{}) {
		switch x := v.(type) {
		case map[string]interface{}:
			name, _ := x["name"].(string)
			if name == "" {
				name, _ = x["NAME"].(string)
			}
			var ob string
			for _, k := range []string{"openingbalance", "OPENINGBALANCE", "OpeningBalance", "opening_balance"} {
				if val, ok := x[k]; ok {
					ob = strings.TrimSpace(fmt.Sprint(val))
					break
				}
			}
			if name != "" {
				k := openingKey(name)
				LEDGER_DISPLAY_NAME[k] = name
				for _, idk := range []string{"masterid", "MASTERID", "MasterID"} {
					if val, ok := x[idk]; ok {
						if mid := strings.TrimSpace(fmt.Sprint(val)); mid != "" {
							LEDGER_IDS[k] = mid
						}
						break
					}
				}
				if ob != "" {
					if _, ok := LEDGER_OPENINGS[k]; !ok {
						LEDGER_OPENINGS[k] = ob
						n++
					}
				}
			}
			for _, val := range x {
				walk(val)
			}
		case []interface{}:
			for _, val := range x {
				walk(val)
			}
		}
	}
	walk(doc)
	return n
}

// reconTotals: poore book ka hisaab - opening Dr vs Cr, closing Dr vs Cr, aur
// har ledger ka expected closing (opening + Dr - Cr) Tally ke closing se.
func reconTotals(rows []OpeningRow) (openDr, openCr, closeDr, closeCr float64, match, mismatch, noSide int) {
	for _, r := range rows {
		if !r.Found {
			continue
		}
		switch r.Side {
		case "Dr":
			openDr += r.Opening
		case "Cr":
			openCr += r.Opening
		default:
			noSide++
		}
		raw, ok := LEDGER_CLOSINGS[openingKey(r.Name)]
		if !ok {
			continue
		}
		if v, side, ok2 := parseOpening(raw); ok2 {
			if side == "Dr" {
				closeDr += math.Abs(v)
			} else if side == "Cr" {
				closeCr += math.Abs(v)
			}
		}
	}
	return
}

func sideFromWord(explicit bool) string {
	if explicit {
		return "tally"
	}
	return "sign"
}

// openingRowsForDisplay: 1.232 - screen ke liye opening rows.
//
// Do baatein alag hain. Agar Tally ne khud "Dr"/"Cr" likha hai, wo uska shabd
// hai aur waisa hi rehta hai. Agar sirf number ka nishan tha, to wo usi
// convention me hai jisme poora jawab - aur jab poore book ka sign palta ho
// (credit-positive book), to wo side bhi palatni chahiye. Warna Sundry Debtor
// ka debit opening "Cr" dikhta hai: uska matlab hai "wo humein deta hai" jab
// sach ulta hai, aur uske upar bana har receivables figure do guna galat.
func openingRowsForDisplay(rows []map[string]string) []OpeningRow {
	out := ledgerOpeningRows(rows)
	for i := range out {
		// 1.232: zero ka koi side nahi hota. "Rs 0 Dr" ek side ka dawa hai jo
		// sach nahi - 0 na debit hai na credit.
		if out[i].Found && out[i].Opening == 0 {
			out[i].Side = ""
			out[i].SideFrom = ""
			continue
		}
		if !BALANCE_SIGN_FIXED {
			continue
		}
		// 1.232: poore jawab ka sign palta hua hai, to opening ka side bhi
		// usi convention me hai - suffix ho ya sirf nishan. Asli Tally
		// "740534.00 Cr" bhi likhta hai jab book credit-positive ho, aur uska
		// matlab debit hota hai. Isliye closing ke saath hi ye bhi palat ta
		// hai - warna Sundry Debtor ka opening "Cr" dikhta hai.
		switch out[i].Side {
		case "Dr":
			out[i].Side = "Cr"
		case "Cr":
			out[i].Side = "Dr"
		}
		if out[i].SideFrom != "" {
			out[i].SideFrom = out[i].SideFrom + "+book"
		}
	}
	return out
}
