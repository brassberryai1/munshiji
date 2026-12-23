package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// savedPartyBills: pichhle sync ke khule bill, "side|party" ke hisaab se.
func savedPartyBills() map[string][]BillEntry {
	type side struct {
		Parties []Party `json:"parties"`
	}
	var d struct {
		Debtors     side `json:"debtors"`
		Creditors   side `json:"creditors"`
		Outstanding struct {
			Debtors   side `json:"debtors"`
			Creditors side `json:"creditors"`
		} `json:"outstanding"`
	}
	if raw, err := os.ReadFile(filepath.Join(BASE_DIR, PRIVATE_DIR, "hisab-data.json")); err == nil {
		json.Unmarshal(raw, &d)
	}
	out := map[string][]BillEntry{}
	add := func(kind string, s side) {
		for _, p := range s.Parties {
			k := kind + "|" + strings.ToLower(strings.TrimSpace(p.Name))
			if _, ok := out[k]; !ok || len(out[k]) == 0 {
				out[k] = p.Bills
			}
		}
	}
	add("debtor", d.Debtors)
	add("creditor", d.Creditors)
	add("debtor", d.Outstanding.Debtors)
	add("creditor", d.Outstanding.Creditors)
	return out
}

// savedLedgerGroups: saved data me jahan bhi ledger ka group likha hai.
func savedLedgerGroups() map[string]string {
	out := map[string]string{}
	raw, err := os.ReadFile(filepath.Join(BASE_DIR, PRIVATE_DIR, "hisab-data.json"))
	if err != nil {
		return out
	}
	var root interface{}
	if json.Unmarshal(raw, &root) != nil {
		return out
	}
	add := func(n, g string) {
		n, g = strings.ToLower(strings.TrimSpace(n)), strings.TrimSpace(g)
		if n != "" && g != "" && out[n] == "" {
			out[n] = g
		}
	}
	var walk func(v interface{}, key string)
	walk = func(v interface{}, key string) {
		switch t := v.(type) {
		case map[string]interface{}:
			if key == "ledger_groups" {
				for n, g := range t {
					s, _ := g.(string)
					add(n, s)
				}
				return
			}
			if key == "trial_balance" || key == "bs_ledgers" || key == "ledger_openings" {
				n, _ := t["name"].(string)
				g, _ := t["group"].(string)
				add(n, g)
			}
			for k, c := range t {
				walk(c, k)
			}
		case []interface{}:
			for _, c := range t {
				walk(c, key)
			}
		}
	}
	walk(root, "")
	return out
}
