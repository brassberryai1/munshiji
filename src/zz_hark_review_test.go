//go:build write

package main

// Hark review: proofs for the phone <-> PC loop bugs. Each test FAILS on 1.350
// when the bug is present (t.Errorf), so `go test -tags write -run Hark -v`
// prints the evidence.

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func harkSetup(t *testing.T) []byte {
	dir := t.TempDir()
	old := os.Getenv("HISAB_DATA_DIR")
	os.Setenv("HISAB_DATA_DIR", dir)
	t.Cleanup(func() { os.Setenv("HISAB_DATA_DIR", old) })
	os.MkdirAll(filepath.Join(dir, "Hisab-Private-Data"), 0700)
	st.mu.Lock()
	st.settings.SyncKey = base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	st.settings.PairCode = "1234"
	st.mu.Unlock()
	return syncKeyBytes()
}

// Signs exactly the way phone/index.html phonePost() does (1.350):
// ts = Date.now() (milliseconds), MAC over "POST\n<path>\n<ts>\n"+body,
// header "ts:sig".
func phoneStyleSign(key []byte, path, body string) string {
	ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
	m := hmac.New(sha256.New, syncSubkey(key, "http"))
	m.Write([]byte("POST\n" + path + "\n" + ts + "\n" + body))
	return ts + ":" + hex.EncodeToString(m.Sum(nil))
}

func TestHark_LanGuardBlocksPhoneEditRemoveMine(t *testing.T) {
	harkSetup(t)
	mux := http.NewServeMux()
	ok := func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }
	for _, p := range []string{"/api/phone/edit", "/api/phone/remove", "/api/phone/mine", "/api/phone/format", "/api/phone/paircode"} {
		mux.HandleFunc(p, ok)
	}
	h := lanGuard(mux)
	for _, p := range []string{"/api/phone/edit", "/api/phone/remove", "/api/phone/mine", "/api/phone/format", "/api/phone/paircode"} {
		r := httptest.NewRequest("POST", p, strings.NewReader("{}"))
		r.RemoteAddr = "192.168.1.50:51000" // the phone on shop Wi-Fi
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code == 403 {
			t.Errorf("BUG: %s from the phone on Wi-Fi is refused by lanGuard (403)", p)
		}
	}
}

func TestHark_PhoneSignedRejectsThePhonesOwnSignature(t *testing.T) {
	key := harkSetup(t)
	body := `{"entry_id":"abc"}`
	r := httptest.NewRequest("POST", "/api/phone/remove", strings.NewReader(body))
	r.Header.Set("X-Munshi-Auth", phoneStyleSign(key, "/api/phone/remove", body))
	if !phoneSigned(r, []byte(body)) {
		t.Errorf("BUG: phoneSigned() rejects a correctly signed /api/phone/remove from the phone (header format ts:sig, ms timestamp, MAC bound to the real path)")
	}
}

func TestHark_FormatAuthRejectsMillisecondTimestamp(t *testing.T) {
	key := harkSetup(t)
	body := `{"format":"spice"}`
	r := httptest.NewRequest("POST", "/api/phone/format", strings.NewReader(body))
	r.Header.Set("X-Munshi-Auth", phoneStyleSign(key, "/api/phone/format", body))
	if err := phoneAuthOK(r, "/api/phone/format", []byte(body)); err != nil {
		t.Errorf("BUG: phoneAuthOK refuses the phone's /api/phone/format: %v (phone sends Date.now() in ms, PC expects seconds)", err)
	}
}

func TestHark_SameEntryViaWifiAndCloudBecomesTwoRows(t *testing.T) {
	harkSetup(t)
	wifi := phoneEntry{ID: "a1b2c3", Type: "Receipt", Date: "2026-12-20", Party: "X Traders", Amount: 500, Through: "cash", TypedAt: "2026-12-20T10:00:00Z", Device: "Phone"}
	cloud := wifi
	cloud.ID = "fb-" + wifi.ID // fbPullEntries: pe.ID = "fb-" + docID, and docID == sync_id
	addPhoneEntry(wifi)
	fresh, _ := addPhoneEntry(cloud)
	if fresh {
		t.Errorf("BUG: the same phone entry delivered by Wi-Fi and by the cloud is stored twice (%q and %q)", wifi.ID, cloud.ID)
	}
	// and a cloud edit for it targets "fb-"+id, which the Wi-Fi row never has
}

func TestHark_InboxCapDropsUnwrittenEntries(t *testing.T) {
	harkSetup(t)
	first := phoneEntry{ID: "oldest-pending", Type: "Receipt", Date: "2026-12-01", Party: "P", Amount: 1, Through: "cash"}
	addPhoneEntry(first)
	for i := 0; i < 500; i++ {
		addPhoneEntry(phoneEntry{ID: "n" + strconv.Itoa(i), Type: "Receipt", Date: "2026-12-02", Party: "P", Amount: 2, Through: "cash", Done: true})
	}
	if _, ok := phoneEntryByID("oldest-pending"); !ok {
		t.Errorf("BUG: after 500 newer entries the oldest entry, never written to Tally, was silently dropped from the inbox")
	}
}
