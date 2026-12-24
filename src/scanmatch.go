package main

// scanmatch.go - statement ki kaunsi line Tally ki bank book me pehle se hai.
// Sirf padhta hai (pichhle sync ka data), Tally me kuch nahi likhta.

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type scanMatchRow struct {
	Date   string  `json:"date"`
	Debit  float64 `json:"debit"`
	Credit float64 `json:"credit"`
}

type scanMatch struct {
	I    int    `json:"i"`
	No   string `json:"no"`
	Type string `json:"type"`
	Date string `json:"date"`
}

// Bank wali line ki rakam barabar, taareekh 3 din ke andar, aur ek voucher
// sirf ek hi statement line se judta hai. Sabse paas ki taareekh pehle.
func matchStatement(bank string, rows []scanMatchRow, vouchers []VoucherFull) []scanMatch {
	type pair struct{ row, v, gap int }
	pairs := []pair{}
	for i, r := range rows {
		rd, err := time.Parse("2006-01-02", r.Date)
		if err != nil {
			continue
		}
		amt, in := r.Debit, false
		if r.Credit > 0 {
			amt, in = r.Credit, true
		}
		if amt <= 0 {
			continue
		}
		for j, v := range vouchers {
			t := strings.ToLower(v.Type)
			if (strings.Contains(t, "receipt") && !in) || (strings.Contains(t, "payment") && in) {
				continue
			}
			vd, err := time.Parse("2006-01-02", v.DateISO)
			if err != nil {
				continue
			}
			gap := int(math.Abs(vd.Sub(rd).Hours() / 24))
			if gap > 3 {
				continue
			}
			for _, l := range v.Ledgers {
				if sameName(l.Name, bank) && math.Abs(math.Abs(l.Amount)-amt) < 0.005 {
					pairs = append(pairs, pair{i, j, gap})
					break
				}
			}
		}
	}
	sort.SliceStable(pairs, func(a, b int) bool { return pairs[a].gap < pairs[b].gap })
	out := []scanMatch{}
	doneRow, doneV := map[int]bool{}, map[int]bool{}
	for _, p := range pairs {
		if doneRow[p.row] || doneV[p.v] {
			continue
		}
		doneRow[p.row], doneV[p.v] = true, true
		v := vouchers[p.v]
		out = append(out, scanMatch{I: p.row, No: v.No, Type: v.Type, Date: v.DateISO})
	}
	return out
}

func scanMatchHandler(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Bank string         `json:"bank"`
		Rows []scanMatchRow `json:"rows"`
	}
	if r.Method != http.MethodPost || json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in) != nil {
		http.Error(w, "bad request", 400)
		return
	}
	var d struct {
		Vouchers []VoucherFull `json:"vouchers"`
	}
	if raw, err := os.ReadFile(filepath.Join(BASE_DIR, PRIVATE_DIR, "hisab-data.json")); err == nil {
		json.Unmarshal(raw, &d)
	}
	withLines := 0
	for _, v := range d.Vouchers {
		if len(v.Ledgers) > 0 {
			withLines++
		}
	}
	writeJSON(w, map[string]interface{}{
		"ok": true, "matches": matchStatement(strings.TrimSpace(in.Bank), in.Rows, d.Vouchers),
		"vouchers": len(d.Vouchers), "with_lines": withLines,
	})
}
