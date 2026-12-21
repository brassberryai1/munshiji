//go:build !write

package main

// Read-only build (1.49 aur uske jaisa). Yahan Tally me likhne ka koi raasta
// nahi hai: handlers saaf mana kar dete hain, aur automatic raasta kuch
// karta hi nahi. Write wala asli code `-tags write` (1.50) me hai.

import "net/http"

// 1.96: do tarah se rok - build hi read-only hai, aur demo company load hone
// par bhi mana. Dono me se koi ek galat ho jaye to bhi demo voucher uske
// asli hisaab tak nahi pahunchta.
func demoRefusal() string {
	if demoOn() {
		return "The demo company is loaded, so nothing is written into Tally. Close the demo company first (Sync Process page)."
	}
	return ""
}

func writeEntryHandler(w http.ResponseWriter, r *http.Request) {
	if msg := demoRefusal(); msg != "" {
		writeJSON(w, map[string]interface{}{"ok": false, "refused": true, "message": msg})
		return
	}
	writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
		"message": "This build reads from Tally and does not create vouchers in it. Voucher writing is not in this build yet."})
}

func writeSettingsHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]interface{}{"saved": false, "button": false, "auto": false,
		"message": "This build reads from Tally and does not create vouchers in it."})
}

func writeStateHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]interface{}{"enabled": false, "button": false, "auto": false, "written_count": 0, "last": map[string]interface{}{}})
}

func autoWriteEntry(e phoneEntry) {}

func phoneWriteStatus(_ []phoneEntry)                               {}
func writeResolutionHandler(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) }

func writeTestHandler(w http.ResponseWriter, r *http.Request) {
	if msg := demoRefusal(); msg != "" {
		writeJSON(w, map[string]interface{}{"ok": false, "refused": true, "message": msg})
		return
	}
	writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
		"message": "This build reads from Tally and does not create vouchers in it."})
}

func writeTestCompanyHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]interface{}{"saved": false,
		"message": "This build reads from Tally and does not create vouchers in it, so it has no test company."})
}

func lastWriteMapping() []mapRow { return nil }
