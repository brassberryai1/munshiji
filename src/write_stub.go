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

// 1.383: read-only build me bhi ye teen naam chahiye - delete.go aur scan
// code dono build me compile hote hain.
func phoneEntryByID(id string) (phoneEntry, bool)                                        { return phoneEntry{}, false }
func phoneSigned(r *http.Request, body []byte) bool                                      { return false }
func writeVoucherXML(company string, e phoneEntry, vchType, contra, party string) string { return "" }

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

// writeBatchHandler: read-only build me bhi raasta maujood hai, par saaf mana
// karta hai - screen par "kuch nahi likha gaya" hi dikhega.
func writeBatchHandler(w http.ResponseWriter, r *http.Request) {
	if msg := demoRefusal(); msg != "" {
		writeJSON(w, map[string]interface{}{"ok": false, "refused": true, "message": msg})
		return
	}
	writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
		"message": "This copy of Munimji only reads from Tally. Nothing was written."})
}

// writeRealOneHandler: read-only build me bhi raasta hai, par likhta kuch nahi.
func writeRealOneHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
		"message": "This copy of Munimji only reads from Tally. Nothing was written."})
}

// writeProbeHandler: read-only build me probe bhi nahi - kuch bhejta hi nahi.
func writeProbeHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]interface{}{"ok": false, "verdict": "read-only",
		"detail": "This copy of Munimji only reads from Tally, so it does not probe the write door."})
}

// 1.255: read-only build me undo/edit/remove ke raaste maujood hain, par kuch
// badalte nahi - jo likha hi nahi gaya, use hatane ki baat hi nahi.
func deleteWrittenHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
		"message": "This copy of Munimji only reads from Tally, so it has no voucher to delete."})
}

func writtenListHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]interface{}{"vouchers": []interface{}{}})
}

func writeAgainHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
		"message": "This copy of Munimji only reads from Tally, so there is nothing to put back."})
}

func editEntryHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
		"message": "This copy of Munimji only reads from Tally, so entries are not edited here."})
}

// removeEntryHandler: 1.392 se phoneremove_ro.go me - inbox se hatana Tally ko nahi chhoota.

// 1.259: read-only build me phone ke edit/remove bhi kuch nahi badalte.
func phoneEditHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
		"message": "This copy of Munimji only reads from Tally, so entries are not edited here."})
}

func phoneRemoveHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
		"message": "This copy of Munimji only reads from Tally, so entries are not removed here."})
}

// 1.260: read-only build me cloud se aaya edit/delete bhi kuch nahi badalta.
func applyPhoneChange(st, target string, m map[string]interface{}) map[string]interface{} {
	// 1.392: phone par delete - sirf inbox se hatana, Tally ko nahi chhoota.
	if st == "delete_pending" {
		return localRemoveEntry(target, "phone")
	}
	return map[string]interface{}{"ok": false, "refused": true,
		"message": "This copy of Munimji only reads from Tally, so a change from the phone is not applied."}
}
