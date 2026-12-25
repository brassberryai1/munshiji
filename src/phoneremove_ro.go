//go:build !write

package main

// 1.392: read-only build me bhi phone se aayi entry PC par Delete ho sake.
// Ye sirf Munimji ki apni inbox file badalta hai - Tally ko chhoota bhi nahi.
// Pehle stub seedha mana kar deta tha, isliye "Delete kaam nahi karta" tha.

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

func localRemoveEntry(id string, side string) map[string]interface{} {
	id = strings.TrimSpace(id)
	if id == "" {
		return map[string]interface{}{"ok": false, "refused": true, "message": "No entry was named."}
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
		return map[string]interface{}{"ok": false, "refused": true, "message": "That entry is not in the phone inbox."}
	}
	e := in.Entries[idx]
	if strings.TrimSpace(e.WrittenVoucher) != "" || e.WriteStatus == "written" {
		phoneInboxMu.Unlock()
		return map[string]interface{}{"ok": false, "refused": true,
			"message": "This entry is already Tally's voucher (" + e.WrittenVoucher + "). Delete it in Tally."}
	}
	now := nowStamp()
	sideWords := "on the PC"
	if side == "phone" {
		e.RemovedOnPhone = true
		e.RemovedAtPhone = now
		e.Status = "removed_phone"
		sideWords = "on the phone"
	} else {
		e.RemovedOnPC = true
		e.RemovedAtPC = now
		e.Status = "removed_pc"
	}
	e.ReviewNote = "Deleted " + sideWords + " on " + now + ". It was never sent to Tally and will not be offered again."
	in.Entries[idx] = e
	err := savePhoneInbox(in)
	phoneInboxMu.Unlock()
	if err != nil {
		return map[string]interface{}{"ok": false, "refused": true, "message": "The removal could not be saved, so the entry is still in the list."}
	}
	if e.CloudDoc != "" {
		go fbMarkCloudRemovedRO(e.CloudDoc, side)
	}
	if side == "phone" {
		return map[string]interface{}{"ok": true, "message": "Entry deleted on the phone. It was never sent to Tally."}
	}
	return map[string]interface{}{"ok": true, "message": "Entry deleted on this PC. It was never sent to Tally."}
}

// Cloud par bhi nishaan, warna phone use dobara dikha deta hai.
func fbMarkCloudRemovedRO(docID, side string) {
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

func removeEntryHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", 405)
		return
	}
	var b struct {
		EntryID string `json:"entry_id"`
	}
	json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&b)
	writeJSON(w, localRemoveEntry(b.EntryID, "pc"))
}
