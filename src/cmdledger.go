package main

// cmdledger.go - 1.362: command box ka ledger jawab.
//
// UI ka chhota box ("ramdev 150000 jama kotak") ledger ka naam chunta hai aur
// uske pichhle sync ke voucher poochhta hai: GET /api/cmd/ledger?name=&from=&to=
// Jawab: {"rows":[{date,type,no,amount}]}. Sirf padhta hai - jo file sync ne
// likhi hai, wahi. Tally me kuch nahi jaata.

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func cmdLedgerHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	from := strings.TrimSpace(r.URL.Query().Get("from"))
	to := strings.TrimSpace(r.URL.Query().Get("to"))
	rows := []map[string]interface{}{}
	if name == "" {
		writeJSON(w, map[string]interface{}{"ok": true, "rows": rows})
		return
	}
	var d struct {
		Vouchers []VoucherFull `json:"vouchers"`
	}
	if raw, err := os.ReadFile(filepath.Join(BASE_DIR, PRIVATE_DIR, "hisab-data.json")); err == nil {
		json.Unmarshal(raw, &d)
	}
	want := strings.ToLower(name)
	for _, v := range d.Vouchers {
		if !voucherTouchesLedger(v, want) {
			continue
		}
		day := v.DateISO
		if day == "" {
			day = v.Date
		}
		if from != "" && day != "" && day < from {
			continue
		}
		if to != "" && day != "" && day > to {
			continue
		}
		rows = append(rows, map[string]interface{}{
			"date": day, "type": v.Type, "no": v.No, "amount": v.Amount,
		})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return rows[i]["date"].(string) > rows[j]["date"].(string)
	})
	writeJSON(w, map[string]interface{}{"ok": true, "name": name, "rows": rows})
}

// voucherTouchesLedger: voucher ki koi line isi ledger ki hai, ya party wahi hai.
func voucherTouchesLedger(v VoucherFull, want string) bool {
	if strings.ToLower(strings.TrimSpace(v.Party)) == want {
		return true
	}
	for _, l := range v.Ledgers {
		if strings.ToLower(strings.TrimSpace(l.Name)) == want {
			return true
		}
	}
	return false
}
