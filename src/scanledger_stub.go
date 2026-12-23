//go:build !write

package main

import (
	"errors"
	"net/http"
)

func tallyNamesForScan() (map[string]string, error) { return nil, errors.New("This build cannot read the live ledger list.") }

func scanLedgerCreateHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]interface{}{"ok": false, "message": "This build does not write into Tally."})
}

func savedNamesForScan() map[string]string { return map[string]string{} }
