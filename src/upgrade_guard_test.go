//go:build write

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 1.352: PC-only routes ka darwaza. Origin check akela kaafi nahi tha - bina
// Origin wali request us check se paas ho jaati hai. Ye test batata hai ki
// network se aane wali request in routes par rukti hai, chahe Origin ho ya na ho.
func TestPcOnlyRoutesNeedThisPC(t *testing.T) {
	harkSetup(t)
	mux := http.NewServeMux()
	ok := func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }
	routes := []string{
		"/api/write/entry", "/api/write/batch", "/api/write/delete", "/api/write/real",
		"/api/settings", "/api/quit", "/api/open-folder", "/api/fb",
		"/api/phone/inbox", "/api/phone/inbox/done", "/api/phone/inbox/edit",
	}
	for _, p := range routes {
		mux.HandleFunc(p, ok)
	}
	h := lanGuard(mux)
	for _, p := range routes {
		for _, origin := range []string{"", "https://brassberryai1.github.io"} {
			r := httptest.NewRequest("POST", p, strings.NewReader("{}"))
			r.RemoteAddr = "192.168.1.50:51000"
			r.Host = "192.168.1.10:8090"
			if origin != "" {
				r.Header.Set("Origin", origin)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != http.StatusForbidden {
				t.Fatalf("%s from another machine (origin %q) gave %d, want 403", p, origin, w.Code)
			}
		}
		r := httptest.NewRequest("POST", p, strings.NewReader("{}"))
		r.RemoteAddr = "127.0.0.1:51000"
		r.Host = "127.0.0.1:8090"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("%s from this PC gave %d, want 200", p, w.Code)
		}
	}
}

// 1.352: purane build ke chhote scan id se likhi row, naye poore hash wale id ke
// saath dobara likhi ja sakti thi. Ab purana id bhi dekha jaata hai.
func TestOldScanRowIdIsNotWrittenTwice(t *testing.T) {
	harkSetup(t)
	row := scanWriteRow{Date: "2026-11-03", Debit: 0, Credit: 57677, Narration: "UPI"}
	fullID := "scan-" + scanRowHash(scanRowID(row))
	legacyID := "scan-" + shortEntryID(scanRowID(row))
	if fullID == legacyID {
		t.Fatalf("the two id schemes are identical, so this test proves nothing")
	}
	if _, ok := legacyScanEntry(row); ok {
		t.Fatalf("an empty list already reports a legacy row")
	}
	// what an earlier build left behind: written, under the short id
	addPhoneEntry(phoneEntry{ID: legacyID, Type: "Receipt", Date: row.Date, Party: "Debtor One",
		Amount: 57677, Through: "bank", BankLedger: "Sample Bank", WrittenVoucher: "RCT/009"})
	got, ok := legacyScanEntry(row)
	if !ok {
		t.Fatalf("the row written by an earlier build was not recognised (new id %s, old id %s) - it would be written a second time", fullID, legacyID)
	}
	if got.WrittenVoucher != "RCT/009" {
		t.Fatalf("the earlier voucher is not carried through: %q", got.WrittenVoucher)
	}
	// and a row that is still waiting is recognised too, so it is held, not guessed
	addPhoneEntry(phoneEntry{ID: "scan-" + shortEntryID(scanRowID(scanWriteRow{Date: "2026-11-04", Credit: 100, Narration: "NEFT"})),
		Type: "Receipt", Date: "2026-11-04", Party: "Debtor One", Amount: 100, Through: "bank"})
	if _, ok := legacyScanEntry(scanWriteRow{Date: "2026-11-04", Credit: 100, Narration: "NEFT"}); !ok {
		t.Fatalf("a waiting row from an earlier build is not recognised, so it would be queued twice")
	}
}

// 1.352: PC jo phone page khud serve karta hai, wo same-origin hai - usse code
// milta rahe; koi doosra LAN caller (bina Origin/Referer) na mile.
func TestPairCodeAnswersItsOwnServedPage(t *testing.T) {
	harkSetup(t)
	do := func(origin, referer string) int {
		r := httptest.NewRequest("GET", "/api/phone/paircode", nil)
		r.RemoteAddr = "192.168.1.50:51000"
		r.Host = "192.168.1.10:8090"
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if referer != "" {
			r.Header.Set("Referer", referer)
		}
		w := httptest.NewRecorder()
		http.HandlerFunc(pairCodeHandler).ServeHTTP(w, r)
		return w.Code
	}
	if got := do("", "http://192.168.1.10:8090/phone/"); got != 200 {
		t.Fatalf("the page the PC itself serves got %d, want 200", got)
	}
	if got := do("", ""); got != http.StatusForbidden {
		t.Fatalf("a bare LAN caller got %d, want 403", got)
	}
	if got := do("https://evil.example", ""); got != http.StatusForbidden {
		t.Fatalf("a foreign website got %d, want 403", got)
	}
}
