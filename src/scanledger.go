package main

// Bank/PDF Scan ka ledger popup: Tally ke ledger, unke group, khule bill.
// Sirf padhta hai.

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

type scanLedger struct {
	Name  string      `json:"name"`
	Group string      `json:"group"`
	Side  string      `json:"side"` // debtor | creditor | unknown | ""
	Bills []BillEntry `json:"bills,omitempty"`
}

// scanSideOf: group ki chain upar tak chalo - "Local Debtors" bhi debtor hai.
func scanSideOf(group string, parents map[string]string) string {
	low := map[string]string{}
	for g, p := range parents {
		low[strings.ToLower(g)] = p
	}
	g := strings.ToLower(strings.TrimSpace(group))
	for i := 0; i < 20 && g != ""; i++ {
		switch g {
		case "sundry debtors":
			return "debtor"
		case "sundry creditors":
			return "creditor"
		}
		g = strings.ToLower(strings.TrimSpace(low[g]))
	}
	return ""
}

// 1.348: ek hi list baar-baar Tally se nahi maangi jaati. Har call teen Tally
// requests karti hai; screen ke kai hisse poochhte hain, aur Tally tab port band
// kar deta hai - jisse screen "Tally ki settings" ka message dikhane lagti thi.
var scanLedCache struct {
	mu   sync.Mutex
	at   time.Time
	body []byte
}

func scanLedgersHandler(w http.ResponseWriter, r *http.Request) {
	scanLedCache.mu.Lock()
	if len(scanLedCache.body) > 0 && time.Since(scanLedCache.at) < 20*time.Second {
		b := scanLedCache.body
		scanLedCache.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
		return
	}
	scanLedCache.mu.Unlock()
	scanLedgersHandlerUncached(w, r)
}

func scanLedgersHandlerUncached(w http.ResponseWriter, r *http.Request) {
	dropLedgerCache()
	names, err := knownLedgers()
	var of, parents map[string]string
	note := ""
	if err != nil {
		// Tally chup hai: pichhle sync ke ledger dikhao, screen khali nahi.
		names = savedNamesForScan()
		for n := range ledgerParentCopy() {
			names[strings.ToLower(n)] = n
		}
		if len(names) == 0 {
			writeJSON(w, map[string]interface{}{"ok": false, "message": err.Error()})
			return
		}
		note = "Tally did not answer, so this list is from the last Sync."
	} else {
		of, _, note = readLedgerParentsOnce()
		var gnote string
		parents, _, gnote = readGroupChainOnce()
		if note == "" {
			note = gnote
		}
	}
	bills := savedPartyBills()
	// List of Ledgers har company me group nahi deta. Tab wahi group lo jo
	// sync ne paaya tha.
	if of == nil {
		of = map[string]string{}
	}
	for k, g := range savedLedgerGroups() {
		if of[k] == "" {
			of[k] = g
		}
	}
	for k, g := range LEDGER_PARENT {
		if of[strings.ToLower(k)] == "" {
			of[strings.ToLower(k)] = g
		}
	}
	all := map[string]string{}
	for g, p := range GROUP_PARENTS {
		all[g] = p
	}
	for g, p := range parents {
		all[g] = p
	}
	parents = all
	out := []scanLedger{}
	for _, n := range names {
		k := strings.ToLower(n)
		l := scanLedger{Name: n, Group: of[k], Side: scanSideOf(of[k], parents)}
		// Outstanding list me hai to party hi hai, group mile ya na mile.
		if l.Side == "" {
			for _, s := range []string{"debtor", "creditor"} {
				if _, ok := bills[s+"|"+k]; ok {
					l.Side = s
					break
				}
			}
		}
		// Group pata hi nahi: chupchaap "party nahi" mat maano, reference poochho.
		if l.Side == "" && l.Group == "" {
			l.Side = "unknown"
		}
		l.Bills = bills[l.Side+"|"+k]
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	groups := []string{}
	for g := range parents {
		groups = append(groups, g)
	}
	sort.Strings(groups)
	payload, _ := json.Marshal(map[string]interface{}{"ok": true, "ledgers": out, "groups": groups, "note": note})
	scanLedCache.mu.Lock()
	scanLedCache.body = payload
	scanLedCache.at = time.Now()
	scanLedCache.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.Write(payload)
}
