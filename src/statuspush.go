package main

// Phone tak likhne ka natija: pehle sirf ek raaste se cloud par jaata tha,
// baaki raaston (baad me pushti, "Tally me haath se likha", PC se delete) par
// phone "Pending" hi dikhata rehta tha. Ab har 30 second me PC apni entries ka
// haal dekhta hai aur jo badla hai wahi bhejta hai.

import (
	"strings"
	"time"
)

var statusSent = map[string]string{} // cloud doc -> pichhli baar kya bheja

// phoneStateOf: phone ko bhejne layak haal. status khali = kuch nahi bhejna.
func phoneStateOf(e phoneEntry) (status, voucher string) {
	switch {
	case e.WriteStatus == "removed_pc":
		return "removed_pc", ""
	case e.WriteStatus == "written" || e.Status == "written":
		return "written", strings.TrimSpace(e.WrittenVoucher)
	case e.Done:
		return "typed", ""
	}
	return "", ""
}

func pushPhoneStatuses() {
	st.mu.Lock()
	on := st.settings.FBOn
	st.mu.Unlock()
	if !on {
		return
	}
	box := loadPhoneInbox()
	phoneWriteStatus(box.Entries)
	tok, project := "", ""
	for _, e := range box.Entries {
		status, voucher := phoneStateOf(e)
		key := status + "|" + voucher
		if e.CloudDoc == "" || status == "" || statusSent[e.CloudDoc] == key {
			continue
		}
		if tok == "" {
			k, err := fbLoadKey()
			if err != nil {
				return
			}
			if tok, err = fbAccessToken(k); err != nil {
				return
			}
			project = k.ProjectID
		}
		f := map[string]string{"status": status, "written_voucher": voucher, "written_at": e.WrittenAt}
		// Bhejna fail ho to yaad mat rakho - agli baar phir.
		if fbPatchEntry(tok, project, e.CloudDoc, f) == nil {
			statusSent[e.CloudDoc] = key
		}
	}
}

func phoneStatusPushLoop() {
	for {
		func() {
			defer func() { recover() }()
			pushPhoneStatuses()
		}()
		time.Sleep(30 * time.Second)
	}
}
