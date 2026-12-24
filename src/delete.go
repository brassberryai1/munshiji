//go:build write

// 1.255: undo our own write.
//
// Why this exists: on 22-12-2026 two Rs 1 receipts went into the owner's live
// company from one card, and there was no way to take one back from the app.
// A tool that can write has to be able to undo, and it has to undo the exact
// voucher it recorded - never a REMOTEID guess, because his Tally did not treat
// a repeated REMOTEID as an alter, so we cannot assume the REMOTEID identifies
// one voucher there.
//
// The recipe is the reference's own delete (quirks #12): an Import Data
// envelope whose voucher carries REMOTEID, VCHTYPE, DATE, VOUCHERTYPENAME and
// ACTION="Delete", answered with <DELETED>n</DELETED>. Tally wants a date and a
// voucher number as well, so all of them go, and the answer is not taken on
// trust: the Day Book for that date is read back, and the voucher number must
// be gone before anything is called deleted.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// deleteVoucherXML builds the delete request for one voucher the app wrote.
func deleteVoucherXML(company, remoteID, vchType, date, voucherNo string) string {
	sv := ""
	if company != "" {
		sv = "<STATICVARIABLES><SVCURRENTCOMPANY>" + xesc(company) + "</SVCURRENTCOMPANY></STATICVARIABLES>"
	}
	msg := fmt.Sprintf(`<TALLYMESSAGE xmlns:UDF="TallyUDF">`+
		`<VOUCHER REMOTEID="%s" VCHTYPE="%s" ACTION="Delete">`+
		`<DATE>%s</DATE><EFFECTIVEDATE>%s</EFFECTIVEDATE>`+
		`<VOUCHERTYPENAME>%s</VOUCHERTYPENAME><VOUCHERNUMBER>%s</VOUCHERNUMBER>`+
		`</VOUCHER></TALLYMESSAGE>`,
		xesc(remoteID), xesc(vchType), date, date, xesc(vchType), xesc(voucherNo))
	return `<ENVELOPE><HEADER><TALLYREQUEST>Import Data</TALLYREQUEST></HEADER>` +
		`<BODY><IMPORTDATA><REQUESTDESC><REPORTNAME>Vouchers</REPORTNAME>` + sv +
		`</REQUESTDESC><REQUESTDATA>` + msg + `</REQUESTDATA></IMPORTDATA></BODY></ENVELOPE>`
}

// parseDeleted reads Tally's <DELETED>n</DELETED> count.
func parseDeleted(resp string) (int, bool) {
	m := regexp.MustCompile(`(?i)<DELETED>\s*(\d+)\s*</DELETED>`).FindStringSubmatch(resp)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, false
	}
	return n, true
}

// deleteWrittenHandler: POST /api/write/delete {"entry_id":"...","confirm":"ONE"}
//
// One voucher, the one the journal says Munimji wrote, named by the voucher
// number Tally gave back. Nothing happens without the tick.
func deleteWrittenHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", 405)
		return
	}
	var body struct {
		EntryID string `json:"entry_id"`
		Confirm string `json:"confirm"`
	}
	json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&body)
	id := strings.TrimSpace(body.EntryID)
	if id == "" {
		writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
			"message": "No voucher was named, so nothing was deleted."})
		return
	}
	if strings.TrimSpace(body.Confirm) != "ONE" {
		writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
			"message": "This deletes a voucher from your own books. Tick the box that says so, then press again."})
		return
	}
	led, err := loadWriteLedger()
	if err != nil {
		writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
			"message": "The write journal could not be read, so nothing was deleted."})
		return
	}
	i, rec := led.find(id)
	if i < 0 || rec.State != "written" {
		writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
			"message": "The journal has no written voucher for this entry, so there is nothing to delete. Munimji only deletes what it wrote itself."})
		return
	}
	if rec.VoucherNo == "" {
		writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
			"message": "The journal does not hold the voucher number Tally gave back, so Munimji cannot name the voucher to delete. Delete it in Tally by hand."})
		return
	}
	company, cerr := companyForWrite()
	if cerr != nil {
		writeJSON(w, map[string]interface{}{"ok": false, "refused": true, "message": cerr.Error() + ". Nothing was deleted."})
		return
	}
	remote := "MUNSHIJI-" + strings.TrimSpace(rec.EntryID)
	req := deleteVoucherXML(company, remote, rec.Type, rec.Date, rec.VoucherNo)
	// The same bookkeeping the write path does: the question and the answer are
	// kept on disk before anything is called done.
	resp, perr := sendWriteOnce(req)
	saveWriteExchange(req, resp, perr)
	if perr != nil {
		writeJSON(w, map[string]interface{}{"ok": false, "unknown": true,
			"message": "Tally did not answer the delete: " + firstChars(perr.Error(), 90) + ". Check the voucher in Tally before trying again."})
		return
	}
	n, ok := parseDeleted(resp)
	if !ok {
		writeJSON(w, map[string]interface{}{"ok": false, "unknown": true,
			"message": "Tally answered, but not with a delete count. Check voucher " + rec.VoucherNo + " in Tally. Nothing was recorded as deleted."})
		return
	}
	if n == 0 {
		writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
			"message": "Tally deleted nothing. Voucher " + rec.VoucherNo + " is either not there any more or not the voucher Munimji recorded. Check it in Tally. Nothing was recorded as deleted."})
		return
	}
	// Not taken on trust: read the Day Book for that date back and look for the
	// voucher number Tally gave us.
	if gone, checked := voucherGone(company, rec.Date, rec.VoucherNo); checked {
		if !gone {
			writeJSON(w, map[string]interface{}{"ok": false, "unknown": true, "voucher_no": rec.VoucherNo,
				"message": "Tally said it deleted one voucher, but its Day Book for " + niceDate(rec.Date) + " still shows voucher " + rec.VoucherNo + ". Check it in Tally. Nothing was recorded as deleted."})
			return
		}
	} else {
		writeJSON(w, map[string]interface{}{"ok": false, "unknown": true, "voucher_no": rec.VoucherNo,
			"message": "Tally said it deleted one voucher, but its Day Book did not answer, so Munimji could not check voucher " + rec.VoucherNo + " is gone. Look at Tally. Nothing was recorded as deleted."})
		return
	}
	rec.State = "deleted"
	rec.DeletedAt = nowStamp()
	led.Entries[i] = rec
	if err := saveWriteLedger(led); err != nil {
		writeJSON(w, map[string]interface{}{"ok": false, "unknown": true, "voucher_no": rec.VoucherNo,
			"message": "Tally deleted voucher " + rec.VoucherNo + ", but the journal could not be saved. Note it down; the app will still refuse to write this entry again."})
		return
	}
	writeJSON(w, map[string]interface{}{"ok": true, "voucher_no": rec.VoucherNo,
		"message": "Deleted voucher " + rec.VoucherNo + " from Tally, and its Day Book no longer shows it."})
}

// voucherGone: is that voucher number absent from the Day Book of that date?
// checked=false means the Day Book did not answer, which is not the same as
// "gone".
func voucherGone(company, day, voucherNo string) (gone bool, checked bool) {
	day = ymd(day)
	if len(day) != 8 || strings.TrimSpace(voucherNo) == "" {
		return false, false
	}
	rows, _, _, err := askTally(daybookOnDayXMLFor(company, day), 25*time.Second)
	if err != nil {
		return false, false
	}
	want := strings.TrimSpace(voucherNo)
	for _, r := range rows {
		if strings.TrimSpace(pick(r, "no", "vouchernumber")) == want {
			return false, true
		}
	}
	return true, true
}

// writtenListHandler: GET /api/write/written - every voucher Munimji wrote
// that Tally still has, newest first. This is what the delete control lists,
// so the app can only ever offer to delete its own vouchers, by number.
func writtenListHandler(w http.ResponseWriter, r *http.Request) {
	// 1.256: pehle Tally se milaan, phir list. Jo voucher journal me likha hai
	// par us din ke Day Book me nahi hai, wo Tally se bahar hataya gaya hai -
	// use "removed" likh do, na "written", na "waiting".
	reconcileJournal()
	led, err := loadWriteLedger()
	if err != nil {
		writeJSON(w, map[string]interface{}{"vouchers": []interface{}{}, "message": "The write journal could not be read."})
		return
	}
	out := []map[string]interface{}{}
	for i := len(led.Entries) - 1; i >= 0; i-- {
		v := led.Entries[i]
		st := v.state()
		if (st != "written" && st != "removed") || strings.TrimSpace(v.VoucherNo) == "" {
			continue
		}
		out = append(out, map[string]interface{}{
			"entry_id": v.EntryID, "voucher_no": v.VoucherNo, "type": v.Type,
			"date": v.Date, "party": v.Party, "amount": v.Amount, "how": v.How,
			"state": st, "removed_at": v.RemovedAt,
		})
	}
	writeJSON(w, map[string]interface{}{"vouchers": out})
}

// reconcileJournal: journal aur Tally ke Day Book ka milaan. Jis din ka Day
// Book padha ja sakta hai, us din ke har likhe hue voucher ka number wahan
// dhoondho. Na mile to wo Tally se bahar hataya gaya hai - "removed", apne waqt
// ke saath. Isse app apni hi likhawat par zid nahi karta, aur use chupchaap
// "waiting" bhi nahi kar deta (warna wahi voucher dobara chala jaata).
func reconcileJournal() (checked int, removed int) {
	led, err := loadWriteLedger()
	if err != nil {
		return 0, 0
	}
	company, cerr := companyForWrite()
	if cerr != nil {
		return 0, 0
	}
	days := []string{}
	seen := map[string]bool{}
	for _, v := range led.Entries {
		if v.state() != "written" || v.Date == "" || seen[v.Date] || len(days) >= 3 {
			continue
		}
		seen[v.Date] = true
		days = append(days, v.Date)
	}
	changed := false
	for _, day := range days {
		rows, _, _, err := askTally(daybookOnDayXMLFor(company, day), 25*time.Second)
		if err != nil {
			continue
		}
		checked++
		present := map[string]bool{}
		for _, r := range rows {
			present[strings.TrimSpace(pick(r, "no", "vouchernumber"))] = true
		}
		for i, v := range led.Entries {
			if v.state() != "written" || v.Date != day || strings.TrimSpace(v.VoucherNo) == "" {
				continue
			}
			if present[v.VoucherNo] {
				continue
			}
			v.State = "removed"
			v.RemovedAt = nowStamp()
			led.Entries[i] = v
			removed++
			changed = true
		}
	}
	if changed {
		saveWriteLedger(led)
	}
	return checked, removed
}

// writeAgainHandler: POST /api/write/again {"entry_id":"...","confirm":"ONE"}
// Sirf tab, jab wo khud kahe. Tally se hataya gaya voucher apne aap wapas nahi
// jaata - ye raasta use jaan-boojh kar dobara khaali karta hai.
func writeAgainHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", 405)
		return
	}
	var body struct {
		EntryID string `json:"entry_id"`
		Confirm string `json:"confirm"`
	}
	json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&body)
	if strings.TrimSpace(body.Confirm) != "ONE" {
		writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
			"message": "Tick the box first: this puts the entry back in line to be written again."})
		return
	}
	led, err := loadWriteLedger()
	if err != nil {
		writeJSON(w, map[string]interface{}{"ok": false, "refused": true, "message": "The write journal could not be read."})
		return
	}
	i, rec := led.find(strings.TrimSpace(body.EntryID))
	if i < 0 || rec.state() != "removed" {
		writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
			"message": "This entry is not marked as removed in Tally, so there is nothing to put back."})
		return
	}
	rec.State = "absent"
	rec.Confirmed = "daybook"
	rec.RemovedAt = ""
	rec.Again = true
	led.Entries[i] = rec
	if err := saveWriteLedger(led); err != nil {
		writeJSON(w, map[string]interface{}{"ok": false, "refused": true, "message": "The write journal could not be saved."})
		return
	}
	writeJSON(w, map[string]interface{}{"ok": true,
		"message": "Put back in line. Voucher " + rec.VoucherNo + " was removed in Tally; the entry can be written again now."})
}

// editEntryHandler: POST /api/write/edit - entry ko Tally me likhne se PEHLE
// PC par theek karo.
//
// Niyam (owner ke shabdon me):
//   - sirf likhne se pehle. Jo voucher Tally me ban chuka, wo Tally ka hai;
//     use yahan se badalna alag, jaan-boojh kar liya gaya kaam hai - wo aaj
//     nahi hai.
//   - ledger ka naam Tally ki apni list se chuna jaata hai, khula text nahi;
//     Munimji ledger banata hi nahi.
//   - purani value bhi journal/entry me rehti hai, taaki phone ne kya bheja
//     tha aur PC par kya badla, dono pata rahe.
//   - amount ya party badla to row par saaf likha jaata hai, kyunki wahi waqt
//     hai jab galat number hisaab me ja sakta hai.
func editEntryHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", 405)
		return
	}
	var b entryEditBody
	json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&b)
	out, code := editEntryCore(b, "pc")
	if code != 0 {
		w.WriteHeader(code)
	}
	writeJSON(w, out)
}

// noteEditInJournal: journal ke us entry ke record me "PC par badla" likh do.
// Record abhi bana nahi ho to ek nishaan bana dete hain, taaki likhne ke waqt
// pata rahe ki phone ne kuch aur bheja tha.
func noteEditInJournal(e phoneEntry) {
	led, err := loadWriteLedger()
	if err != nil {
		return
	}
	i, rec := led.find(e.ID)
	if i < 0 {
		rec = writtenVoucher{EntryID: e.ID, State: "pending", At: nowStamp()}
		led.Entries = append(led.Entries, rec)
		i = len(led.Entries) - 1
	}
	rec.EditedOnPC = true
	rec.EditNote = describeEdits(e.Edits)
	rec.EditOrigin = e.EditOrigin
	led.Entries[i] = rec
	saveWriteLedger(led)
}

// describeEdits: ek line me, plain English - row aur report dono isi ko dikhate hain.
func describeEdits(edits []phoneEdit) string {
	if len(edits) == 0 {
		return ""
	}
	parts := []string{}
	for _, ed := range edits {
		f := ed.Field
		if f == "bank_ledger" {
			f = "bank ledger"
		}
		parts = append(parts, f+" "+ed.From+" -> "+ed.To)
	}
	return strings.Join(parts, "; ")
}

// removeEntryHandler: POST /api/write/remove - entry ko likhne se PEHLE list se
// hatao. Tally ko haath nahi lagta. Ye tombstone hai: entry inbox me rehti hai
// (apne id ke saath), isliye agla sync use dobara "waiting" nahi bana sakta.
func removeEntryHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", 405)
		return
	}
	var b struct {
		EntryID string `json:"entry_id"`
	}
	json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&b)
	out, code := removeEntryCore(b.EntryID, "pc")
	if code != 0 {
		w.WriteHeader(code)
	}
	writeJSON(w, out)
}

// journalState: journal me is entry ka sach (likha / anjaan / hataya), inbox
// ki copy se nahi.
func journalState(entryID string) (string, writtenVoucher) {
	led, err := loadWriteLedger()
	if err != nil {
		return "", writtenVoucher{}
	}
	i, v := led.find(entryID)
	if i < 0 {
		return "", writtenVoucher{}
	}
	return v.state(), v
}

// phoneEntryByID: inbox se ek entry, apne id se.
func phoneEntryByID(id string) (phoneEntry, bool) {
	if strings.TrimSpace(id) == "" {
		return phoneEntry{}, false
	}
	phoneInboxMu.Lock()
	defer phoneInboxMu.Unlock()
	in := loadPhoneInboxLocked()
	for _, e := range in.Entries {
		// 1.351: WiFi par "a1b2c3", cloud par "fb-a1b2c3" - ek hi entry.
		if e.ID == id || entrySameID(e.ID, id) {
			return e, true
		}
	}
	return phoneEntry{}, false
}

// 1.339: guard sirf us par hai jo insaan ne likha hai - party, taareekh, rakam,
// zariya, bank, narration, bill. Document ka version, EditedAt, device, cloud ka
// nishaan - in sab par nahi. Wajah: phone jab entry dobara band karke bhejta hai
// (1.337 ka re-lock), to document badal jaata hai par entry wahi rehti hai -
// pehle us par bhi write ruk jaata tha, aur wo ek jaal ban gaya tha.
func sameDayStr(a, b string) bool {
	x, y := strings.TrimSpace(a), strings.TrimSpace(b)
	if x == y {
		return true
	}
	shapes := []string{"2006-01-02", "02 Jan 2006", "2 Jan 2006", "02-Jan-2006", "2-Jan-2006",
		"02-01-2006", "2-1-2006", "02/01/2006", "2/1/2006", "2006/01/02", "01/02/2006"}
	pick := func(v string) (time.Time, bool) {
		for _, sh := range shapes {
			if t, err := time.Parse(sh, v); err == nil {
				return t, true
			}
		}
		return time.Time{}, false
	}
	t1, ok1 := pick(x)
	t2, ok2 := pick(y)
	if ok1 && ok2 {
		return t1.Year() == t2.Year() && t1.Month() == t2.Month() && t1.Day() == t2.Day()
	}
	return false
}

// sameText: khaali aur khaali barabar hain, warna trim + case chhod kar.
// sameNameOrBothEmpty: do khaali naam barabar, warna sameName ka niyam.
func sameNameOrBothEmpty(a, b string) bool {
	if strings.TrimSpace(a) == "" && strings.TrimSpace(b) == "" {
		return true
	}
	return sameName(a, b)
}

func sameText(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

func sameMoney(a, b float64) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d < 0.005
}

// entryFieldDiff: kaun sa field badla, insaan ki bhasha me. Khaali matlab kuch
// bhi nahi badla.
func entryFieldDiff(read, now phoneEntry) string {
	if !sameText(now.Type, read.Type) && !sameText(now.TypeKey, read.TypeKey) {
		return "the voucher type is now " + strings.TrimSpace(now.Type) + "."
	}
	if !sameDayStr(now.Date, read.Date) {
		return "the date is now " + strings.TrimSpace(now.Date) + "."
	}
	if !sameName(now.Party, read.Party) {
		return "the party is now " + strings.TrimSpace(now.Party) + "."
	}
	if !sameMoney(now.Amount, read.Amount) {
		return fmt.Sprintf("the amount is now %.2f.", now.Amount)
	}
	if !strings.EqualFold(strings.TrimSpace(now.Through), strings.TrimSpace(read.Through)) {
		return "it now goes through " + strings.TrimSpace(now.Through) + "."
	}
	// 1.364: sameName() do khaali naam ko "alag" maanta hai (uska niyam:
	// khaali naam kisi naam se match nahi karta). Cash entry me bank ledger
	// dono taraf khaali hota hai, isliye ye jaanch har cash entry ko "badal
	// gayi" kehkar rok deti thi - Write dabate raho, kuch nahi jaata.
	// Do khaali barabar hain; ek khaali ek bhara ho to farq hai.
	if !sameNameOrBothEmpty(now.BankLedger, read.BankLedger) {
		return "the bank ledger is now " + strings.TrimSpace(now.BankLedger) + "."
	}
	if !strings.EqualFold(strings.TrimSpace(now.Instrument), strings.TrimSpace(read.Instrument)) ||
		!strings.EqualFold(strings.TrimSpace(now.InstrumentRef), strings.TrimSpace(read.InstrumentRef)) {
		return "the instrument details changed."
	}
	if strings.TrimSpace(now.Narration) != strings.TrimSpace(read.Narration) {
		return "the narration is now " + strings.TrimSpace(now.Narration) + "."
	}
	if len(now.Lines) != len(read.Lines) || len(now.Bills) != len(read.Bills) {
		return "the bill split changed."
	}
	return ""
}

// entryChangedSince: jo entry padhi thi aur jo ab inbox me hai - koi farq?
// Khaali jawab matlab kuch nahi badla. Har jawab ek poora vaakya hai jo screen
// par ja sakta hai, aur usme wahi field naam se hota hai jo badla hai.
func entryChangedSince(read, now phoneEntry) string {
	if now.RemovedOnPC {
		return "This entry was deleted on this PC while it was being written, so nothing was sent to Tally."
	}
	if d := entryFieldDiff(read, now); d != "" {
		return "This entry changed while it was being written: " + d + " Nothing was sent to Tally. The row on screen now shows the current values - press Write to Tally once more and it will go."
	}
	return ""
}

// entryEditBody: PC aur phone dono isi shakal me edit bhejte hain.
type entryEditBody struct {
	EntryID string  `json:"entry_id"`
	Party   string  `json:"party"`
	Date    string  `json:"date"`
	Amount  float64 `json:"amount"`
	Through string  `json:"through"`
	Bank    string  `json:"bank_ledger"`
	Narr    string  `json:"narration"`
}

// applyEntryEdit / applyEntryRemove: ek hi niyam dono taraf - phone ho ya PC.
// Yahan se hi PC ke handler aur phone ke signed raaste dono guzarte hain, taaki
// do jagah do tarah ka sach na bane.

// phoneEditHandler: POST /api/phone/edit - phone se, signed.
func phoneEditHandler(w http.ResponseWriter, r *http.Request) {
	corsPost(w, r)
	if r.Method == "OPTIONS" {
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 16<<10))
	if err != nil || len(raw) == 0 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if !phoneSigned(r, raw) {
		w.WriteHeader(http.StatusUnauthorized)
		writeJSON(w, map[string]interface{}{"error": "this phone is not paired with this PC"})
		return
	}
	var b entryEditBody
	if json.Unmarshal(raw, &b) != nil {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]interface{}{"error": "unreadable"})
		return
	}
	out, code := editEntryCore(b, "phone")
	if code != 0 {
		w.WriteHeader(code)
	}
	writeJSON(w, out)
}

// phoneRemoveHandler: POST /api/phone/remove - phone se entry hatao, signed.
func phoneRemoveHandler(w http.ResponseWriter, r *http.Request) {
	corsPost(w, r)
	if r.Method == "OPTIONS" {
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 4<<10))
	if err != nil || len(raw) == 0 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if !phoneSigned(r, raw) {
		w.WriteHeader(http.StatusUnauthorized)
		writeJSON(w, map[string]interface{}{"error": "this phone is not paired with this PC"})
		return
	}
	var b struct {
		EntryID string `json:"entry_id"`
	}
	if json.Unmarshal(raw, &b) != nil {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]interface{}{"error": "unreadable"})
		return
	}
	out, code := removeEntryCore(b.EntryID, "phone")
	if code != 0 {
		w.WriteHeader(code)
	}
	writeJSON(w, out)
}

// phoneSigned: wahi auth jo /api/phone/entry par hai.
func phoneSigned(r *http.Request, body []byte) bool {
	// 1.351: phone apna signature "ts:sig" me bhejta hai aur MAC me asli path
	// judta hai - pehle yahan doosra format aur path ke bina MAC dekha jaata
	// tha, isliye phone ki apni sahi request bhi rad ho jaati thi.
	path := r.URL.Path
	if path == "" {
		path = "/"
	}
	return phoneAuthOK(r, path, body) == nil
}

// editEntryCore: edit ka poora niyam, ek jagah. side "pc" ya "phone" - sirf
// shabd badalte hain, niyam nahi.
func editEntryCore(b entryEditBody, side string) (map[string]interface{}, int) {
	id := strings.TrimSpace(b.EntryID)
	if id == "" {
		return map[string]interface{}{"ok": false, "refused": true, "message": "No entry was named."}, 0
	}
	where := "this PC"
	if side == "phone" {
		where = "the phone"
	}
	phoneInboxMu.Lock()
	in := loadPhoneInboxLocked()
	idx := -1
	for i := range in.Entries {
		if in.Entries[i].ID == id || entrySameID(in.Entries[i].ID, id) {
			idx = i
			break
		}
	}
	if idx < 0 {
		phoneInboxMu.Unlock()
		return map[string]interface{}{"ok": false, "refused": true, "message": "That entry is no longer in the phone inbox."}, 0
	}
	e := in.Entries[idx]
	if st, v := journalState(e.ID); e.Done || (st != "" && st != "absent" && st != "pending") {
		phoneInboxMu.Unlock()
		msg := "This entry is already Tally's voucher (" + v.VoucherNo + "). It is not edited from " + where + " any more."
		if st == "removed" || st == "deleted" {
			msg = "This entry was written as voucher " + v.VoucherNo + " and then removed in Tally. It is not edited from " + where + " any more."
		}
		if st == "unknown" {
			msg = "An earlier attempt for this entry was sent and Tally's answer was not confirmed. Check the Day Book before changing it."
		}
		return map[string]interface{}{"ok": false, "refused": true, "message": msg}, 0
	}
	orig := e.EditOrigin
	if orig == nil {
		orig = map[string]string{
			"party": e.Party, "date": e.Date, "amount": fmt.Sprintf("%.2f", e.Amount),
			"through": e.Through, "bank_ledger": e.BankLedger, "narration": e.Narration,
		}
	}
	now := nowStamp()
	edits := e.Edits
	add := func(field, from, to string) {
		if strings.TrimSpace(from) == strings.TrimSpace(to) {
			return
		}
		edits = append(edits, phoneEdit{Field: field, From: from, To: to, At: now})
	}
	if p := strings.TrimSpace(b.Party); p != "" {
		add("party", e.Party, p)
		e.Party = p
	}
	if d := ymd(strings.TrimSpace(b.Date)); len(d) == 8 {
		add("date", e.Date, d)
		e.Date = d
	}
	if b.Amount > 0 {
		add("amount", fmt.Sprintf("%.2f", e.Amount), fmt.Sprintf("%.2f", b.Amount))
		e.Amount = b.Amount
	}
	if t := strings.ToLower(strings.TrimSpace(b.Through)); t == "cash" || t == "bank" || t == "credit" {
		add("mode", e.Through, t)
		e.Through = t
	}
	if bk := strings.TrimSpace(b.Bank); bk != "" {
		add("bank_ledger", e.BankLedger, bk)
		e.BankLedger = bk
	}
	if n := strings.TrimSpace(b.Narr); n != "" {
		add("narration", e.Narration, n)
		e.Narration = n
	}
	if len(edits) == len(e.Edits) {
		phoneInboxMu.Unlock()
		return map[string]interface{}{"ok": true, "message": "Nothing was changed.", "entry": e}, 0
	}
	e.EditedOnPC = side == "pc"
	e.EditedOnPhone = side == "phone"
	e.EditedAt = now
	e.EditOrigin = orig
	e.Edits = edits
	in.Entries[idx] = e
	err := savePhoneInbox(in)
	phoneInboxMu.Unlock()
	if err != nil {
		return map[string]interface{}{"ok": false, "refused": true, "message": "The edit could not be saved, so nothing changed."}, 0
	}
	noteEditInJournal(e)
	words := "Saved. The row says what was changed on this PC."
	if side == "phone" {
		words = "Saved. The PC shows this entry as edited on the phone."
	}
	return map[string]interface{}{"ok": true, "message": words, "entry": e}, 0
}

// removeEntryCore: list se hatao, Tally ko chhue bina. side batata hai kis
// taraf se hataya gaya - aur wahi row par likha jaata hai.
func removeEntryCore(id string, side string) (map[string]interface{}, int) {
	id = strings.TrimSpace(id)
	if id == "" {
		return map[string]interface{}{"ok": false, "refused": true, "message": "No entry was named."}, 0
	}
	phoneInboxMu.Lock()
	in := loadPhoneInboxLocked()
	idx := -1
	for i := range in.Entries {
		if in.Entries[i].ID == id || entrySameID(in.Entries[i].ID, id) {
			idx = i
			break
		}
	}
	if idx < 0 {
		phoneInboxMu.Unlock()
		return map[string]interface{}{"ok": false, "refused": true, "message": "That entry is not in the phone inbox."}, 0
	}
	e := in.Entries[idx]
	if st, v := journalState(e.ID); st == "written" || st == "unknown" || st == "removed" || st == "deleted" {
		phoneInboxMu.Unlock()
		msg := "This entry is already Tally's voucher (" + v.VoucherNo + "). Use Delete voucher " + v.VoucherNo + " if you want it out of Tally."
		if st == "removed" || st == "deleted" {
			msg = "This entry was written as voucher " + v.VoucherNo + " and then removed in Tally. It is not deleted from here."
		}
		return map[string]interface{}{"ok": false, "refused": true, "message": msg}, 0
	}
	now := nowStamp()
	sideWords := "on the PC"
	if side == "phone" {
		e.RemovedOnPhone = true
		e.RemovedAtPhone = now
		sideWords = "on the phone"
	} else {
		e.RemovedOnPC = true
		e.RemovedAtPC = now
	}
	e.Status = "removed_pc"
	if side == "phone" {
		e.Status = "removed_phone"
	}
	e.ReviewNote = "Deleted " + sideWords + " on " + now + ". It was never sent to Tally and will not be offered again."
	in.Entries[idx] = e
	err := savePhoneInbox(in)
	phoneInboxMu.Unlock()
	if err != nil {
		return map[string]interface{}{"ok": false, "refused": true, "message": "The removal could not be saved, so the entry is still in the list."}, 0
	}
	// 1.261: cloud se aayi entry PC par hati to cloud par bhi nishaan - warna
	// phone usko dobara dikha deta hai.
	if e.CloudDoc != "" {
		go fbMarkCloudRemoved(e.CloudDoc, side)
	}
	words := "Entry deleted on this PC. It was never sent to Tally."
	if side == "phone" {
		words = "Entry deleted on the phone. It was never sent to Tally."
	}
	return map[string]interface{}{"ok": true, "message": words}, 0
}

// applyPhoneChange: cloud se aaya phone ka edit/delete, inbox par lagao. Ye
// wrapper isliye hai ki read-only build me bhi fbentries.go compile ho, par
// kuch badle nahi.
func applyPhoneChange(st, target string, m map[string]interface{}) map[string]interface{} {
	if st == "delete_pending" {
		out, _ := removeEntryCore(target, "phone")
		return out
	}
	out, _ := editEntryCore(entryEditBody{
		EntryID: target,
		Party:   str(m["party"]),
		Date:    str(m["date"]),
		Amount:  num(str(m["amount"])),
		Through: str(m["through"]),
		Bank:    str(m["bank_ledger"]),
		Narr:    str(m["narration"]),
	}, "phone")
	return out
}

// fbMarkCloudRemoved: cloud par entry ka haal "removed_pc"/"removed_phone" likh
// do, taaki phone agli baar use na dikhaye.
func fbMarkCloudRemoved(docID, side string) {
	st.mu.Lock()
	on := st.settings.FBOn
	st.mu.Unlock()
	if !on || docID == "" {
		return
	}
	k, err := fbLoadKey()
	if err != nil {
		return
	}
	tok, err := fbAccessToken(k)
	if err != nil {
		return
	}
	status := "removed_pc"
	if side == "phone" {
		status = "removed_phone"
	}
	fbPatchEntry(tok, k.ProjectID, docID, map[string]string{"status": status, "pc_at": nowStamp()})
}
