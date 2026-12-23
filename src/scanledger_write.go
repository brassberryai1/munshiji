//go:build write

package main

// "+ Create ledger": Tally me naya ledger, wahi rails jo voucher ke hain
// (demo band, write button on, sahi company, naam pehle se na ho), aur
// banne ke baad Tally se dobara padh kar pakka karna.

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

func dropLedgerCache() {
	ledgerCacheMu.Lock()
	ledgerCacheNames = nil
	ledgerCacheMu.Unlock()
}

func tallyNamesForScan() (map[string]string, error) { return tallyLedgerNames() }

func savedNamesForScan() map[string]string { return savedLedgerNames() }

func ledgerMasterXML(company, name, group string, billwise bool) string {
	bw := "No"
	if billwise {
		bw = "Yes"
	}
	return `<ENVELOPE><HEADER><TALLYREQUEST>Import Data</TALLYREQUEST></HEADER><BODY><IMPORTDATA>` +
		`<REQUESTDESC><REPORTNAME>All Masters</REPORTNAME><STATICVARIABLES><SVCURRENTCOMPANY>` + xesc(company) +
		`</SVCURRENTCOMPANY></STATICVARIABLES></REQUESTDESC><REQUESTDATA><TALLYMESSAGE xmlns:UDF="TallyUDF">` +
		`<LEDGER NAME="` + xesc(name) + `" ACTION="Create"><NAME.LIST><NAME>` + xesc(name) + `</NAME></NAME.LIST>` +
		`<PARENT>` + xesc(group) + `</PARENT><ISBILLWISEON>` + bw + `</ISBILLWISEON></LEDGER>` +
		`</TALLYMESSAGE></REQUESTDATA></IMPORTDATA></BODY></ENVELOPE>`
}

func scanLedgerCreateHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", 405)
		return
	}
	var b struct {
		Name  string `json:"name"`
		Group string `json:"group"`
	}
	json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&b)
	name, group := strings.TrimSpace(b.Name), strings.TrimSpace(b.Group)
	no := func(msg string) {
		writeJSON(w, map[string]interface{}{"ok": false, "message": msg})
	}
	if name == "" || group == "" {
		no("Type the ledger name and choose the group it goes under.")
		return
	}
	writeMu.Lock()
	defer writeMu.Unlock()
	if demoOn() {
		no("The demo company is loaded, so nothing is written into Tally.")
		return
	}
	if button, _ := writeSwitches(); !button {
		no("Writing into Tally is switched off in Settings.")
		return
	}
	led, err := loadWriteLedger()
	if err != nil {
		no("The write journal could not be read. Nothing was sent.")
		return
	}
	company, err := companyForWrite()
	if err != nil {
		no(err.Error() + ".")
		return
	}
	if err := writeGate("button", company, led); err != nil {
		no(err.Error() + ".")
		return
	}
	dropLedgerCache()
	names, err := tallyNamesForScan()
	if err != nil {
		no(err.Error() + ". Nothing was written.")
		return
	}
	if real, ok := exactLedgerName(names, name); ok {
		no("Tally already has a ledger called " + real + ". Pick it from the list.")
		return
	}
	groups, _, gnote := readGroupChainOnce()
	realGroup := ""
	for g := range groups {
		if sameName(g, group) {
			realGroup = g
		}
	}
	if realGroup == "" {
		no("Tally has no group called " + group + ". " + gnote)
		return
	}
	side := scanSideOf(realGroup, groups)
	resp, perr := sendWriteOnce(ledgerMasterXML(company, name, realGroup, side != ""))
	dropLedgerCache()
	scanLedCache.mu.Lock()
	scanLedCache.body = nil
	scanLedCache.mu.Unlock()
	after, aerr := tallyNamesForScan()
	if aerr == nil {
		if real, ok := exactLedgerName(after, name); ok {
			writeJSON(w, map[string]interface{}{"ok": true, "ledger": scanLedger{Name: real, Group: realGroup, Side: side},
				"message": "Ledger " + real + " created under " + realGroup + "."})
			return
		}
	}
	if perr != nil {
		no("Tally did not answer. Check in Tally whether the ledger was created before trying again.")
		return
	}
	_, _, msgs := parseWriteResult(resp)
	no("Tally did not show the ledger after the request. " + strings.Join(msgs, " "))
}
