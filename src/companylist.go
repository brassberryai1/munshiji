//go:build !console

package main

// companylist.go - Tally ne aakhri baar kaun si companies khuli batayi thi, wo
// yaad rakhta hai. Sirf ek kaam ke liye: jab invoice ka profile kisi naam par
// save ho aur Tally me company ka naam badal jaye, to purana profile naye naam
// par copy ho - par tabhi jab purana naam Tally ki list se gayab ho. Doosri
// company ke bill par pehli company ka bank account kabhi nahi jaata.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func companyListPath() string { return filepath.Join(privateDir(), "company-list.json") }

func saveCompanyList(names []string) {
	seen := map[string]bool{}
	var out []string
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" || seen[strings.ToLower(n)] {
			continue
		}
		seen[strings.ToLower(n)] = true
		out = append(out, n)
	}
	if len(out) == 0 {
		return
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(privateDir(), 0o755)
	_ = os.WriteFile(companyListPath(), b, 0o644)
}

func knownCompanyNames() []string {
	b, err := os.ReadFile(companyListPath())
	if err != nil {
		return nil
	}
	var out []string
	if json.Unmarshal(b, &out) != nil {
		return nil
	}
	return out
}

// companyStillOpen: kya ye naam Tally ki aakhri list me abhi bhi hai?
func companyStillOpen(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	for _, n := range knownCompanyNames() {
		if sameName(n, name) {
			return true
		}
	}
	return false
}

// recordCompanyList: sync ke waqt Tally se company list padh kar yaad rakho.
func recordCompanyList() {
	resp, err := tallyPostQuiet(builtinColl("List of Companies"), "text/xml; charset=utf-8", 15*time.Second)
	if err != nil || strings.TrimSpace(resp) == "" {
		return
	}
	var names []string
	for _, blk := range tagBlocks(resp, "COMPANY") {
		n := strings.TrimSpace(unescapeXML(attrVal(blk, "NAME")))
		if n == "" {
			n = strings.TrimSpace(unescapeXML(tagVal(blk, "NAME")))
		}
		if n != "" {
			names = append(names, n)
		}
	}
	saveCompanyList(names)
}
