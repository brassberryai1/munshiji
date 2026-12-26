package main

// 1.432: app lock (card F, piece 1) ka server-side test. Asli baat ye hai ki
// lock screen par nahi, server par lagta hai: lock on hone par /api/* bina
// unlock 423 deta hai. Yahan wahi, PIN/pattern ki shuddhta, 5 galat koshishon
// ka 5 minute lock, PC par reset, aur file me plain PIN na hona - sab jaancha
// jaata hai.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func lockTestSetup(t *testing.T) string {
	t.Helper()
	oldBase := BASE_DIR
	dir := t.TempDir()
	BASE_DIR = dir
	t.Cleanup(func() { BASE_DIR = oldBase; lockClear() })
	lockClear()
	return filepath.Join(dir, PRIVATE_DIR)
}

func lockPost(t *testing.T, h http.HandlerFunc, body interface{}, remote string) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(body)
	r := httptest.NewRequest("POST", "/api/lock/x", bytes.NewReader(b))
	r.RemoteAddr = remote
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func lockPostTok(t *testing.T, h http.HandlerFunc, body interface{}, remote, tok string) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(body)
	r := httptest.NewRequest("POST", "/api/lock/x", bytes.NewReader(b))
	r.RemoteAddr = remote
	r.Header.Set(lockHeader, tok)
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func lockGet(t *testing.T, h http.HandlerFunc, remote, query string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest("GET", "/api/lock/state"+query, nil)
	r.RemoteAddr = remote
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func lockBody(t *testing.T, w *httptest.ResponseRecorder) map[string]interface{} {
	t.Helper()
	var m map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("jawab JSON nahi hai: %q", w.Body.String())
	}
	return m
}

func TestLockPINAndPatternRules(t *testing.T) {
	if s, msg := normPIN("1234"); s != "1234" || msg != "" {
		t.Fatalf("1234 rejected: %q %q", s, msg)
	}
	if s, _ := normPIN(" 12 34 "); s != "1234" {
		t.Fatalf("spaces not trimmed: %q", s)
	}
	if _, msg := normPIN("123"); msg == "" {
		t.Fatal("a 3 digit PIN was accepted")
	}
	if _, msg := normPIN("1234567"); msg == "" {
		t.Fatal("a 7 digit PIN was accepted")
	}
	if _, msg := normPIN("12a4"); msg == "" {
		t.Fatal("a PIN with a letter was accepted")
	}
	if s, msg := normPattern("1234"); s != "1234" || msg != "" {
		t.Fatalf("pattern 1234 rejected: %q %q", s, msg)
	}
	if _, msg := normPattern("123"); msg == "" {
		t.Fatal("a 3 dot pattern was accepted")
	}
	if _, msg := normPattern("1231"); msg == "" {
		t.Fatal("a pattern touching the same dot twice was accepted")
	}
	if s, _ := normPattern("1-2-3-4"); s != "1234" {
		t.Fatalf("pattern with separators not read: %q", s)
	}
}

func TestLockHashIsSaltedAndNotPlain(t *testing.T) {
	dir := lockTestSetup(t)
	m1, err := lockHash("1234")
	if err != nil {
		t.Fatal(err)
	}
	m2, _ := lockHash("1234")
	if m1.Salt == m2.Salt || m1.Hash == m2.Hash {
		t.Fatal("two hashes of the same PIN are identical - no salt")
	}
	if !lockVerify(m1, "1234") {
		t.Fatal("the right PIN does not verify")
	}
	if lockVerify(m1, "1235") {
		t.Fatal("a wrong PIN verifies")
	}
	if lockVerify(nil, "1234") {
		t.Fatal("a missing method verifies")
	}
	if err := saveLockFile(lockFile{Enabled: true, PIN: m1}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "lock.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "1234") {
		t.Fatalf("the PIN is in the lock file in plain: %s", raw)
	}
	fi, _ := os.Stat(filepath.Join(dir, "lock.json"))
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("lock.json is %v, want 0600", fi.Mode().Perm())
	}
}

func TestLockGateHidesDataUntilUnlocked(t *testing.T) {
	lockTestSetup(t)
	if w := lockPost(t, lockSetupHandler, map[string]string{"kind": "pin", "secret": "4321"}, "127.0.0.1:5000"); w.Code != 200 {
		t.Fatalf("setup on the PC failed: %d %s", w.Code, w.Body.String())
	}
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.Write([]byte(`{"ok":true,"data":"the books"}`))
	})
	gated := lockGate(inner)
	get := func(path, remote, tok string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		r.RemoteAddr = remote
		if tok != "" {
			r.Header.Set(lockHeader, tok)
		}
		w := httptest.NewRecorder()
		gated.ServeHTTP(w, r)
		return w
	}
	if w := get("/api/sync/state", "127.0.0.1:5000", ""); w.Code != 423 {
		t.Fatalf("locked /api/sync/state gave %d, want 423", w.Code)
	}
	if w := get("/api/phone/data?code=x", "192.168.1.9:5000", ""); w.Code != 423 {
		t.Fatalf("locked phone data gave %d, want 423", w.Code)
	}
	if w := get("/api/lock/state", "127.0.0.1:5000", ""); w.Code != 200 {
		t.Fatalf("the lock state route itself is gated: %d", w.Code)
	}
	if w := get("/", "127.0.0.1:5000", ""); w.Code != 200 {
		t.Fatalf("the page is gated, so the lock screen cannot even load: %d", w.Code)
	}
	w := lockPost(t, lockUnlockHandler, map[string]string{"kind": "pin", "secret": "4321"}, "127.0.0.1:5000")
	if w.Code != 200 {
		t.Fatalf("unlock failed: %d %s", w.Code, w.Body.String())
	}
	tok, _ := lockBody(t, w)["token"].(string)
	if tok == "" {
		t.Fatal("unlock gave no token")
	}
	if w := get("/api/sync/state", "127.0.0.1:5000", tok); w.Code != 200 {
		t.Fatalf("after unlock the data is still gated: %d", w.Code)
	}
	if w := get("/api/sync/state", "127.0.0.1:5000", "not-the-token"); w.Code != 423 {
		t.Fatalf("a made up token opened the books: %d", w.Code)
	}
	// "Lock" button: token turant bekaar.
	lockPost(t, lockNowHandler, map[string]string{}, "127.0.0.1:5000")
	if w := get("/api/sync/state", "127.0.0.1:5000", tok); w.Code != 423 {
		t.Fatalf("after locking, the old token still works: %d", w.Code)
	}
}

func TestLockFiveWrongTriesThenFiveMinutes(t *testing.T) {
	lockTestSetup(t)
	if w := lockPost(t, lockSetupHandler, map[string]string{"kind": "pin", "secret": "1111"}, "127.0.0.1:5000"); w.Code != 200 {
		t.Fatalf("setup failed: %d", w.Code)
	}
	for i := 0; i < 4; i++ {
		w := lockPost(t, lockUnlockHandler, map[string]string{"kind": "pin", "secret": "9999"}, "127.0.0.1:5000")
		if w.Code != 401 {
			t.Fatalf("wrong try %d gave %d, want 401", i+1, w.Code)
		}
		m := lockBody(t, w)
		if left, _ := m["attempts_left"].(float64); int(left) != 4-i {
			t.Fatalf("wrong try %d says %v tries left", i+1, m["attempts_left"])
		}
	}
	w := lockPost(t, lockUnlockHandler, map[string]string{"kind": "pin", "secret": "9999"}, "127.0.0.1:5000")
	if w.Code != 423 {
		t.Fatalf("the fifth wrong try gave %d, want 423", w.Code)
	}
	if ra, _ := lockBody(t, w)["retry_after"].(float64); ra < 250 || ra > 301 {
		t.Fatalf("retry_after is %v, want about 300 seconds", ra)
	}
	// Penalty ke dauraan sahi PIN bhi nahi khulta.
	if w := lockPost(t, lockUnlockHandler, map[string]string{"kind": "pin", "secret": "1111"}, "127.0.0.1:5000"); w.Code != 423 {
		t.Fatalf("the right PIN opened the app during the penalty: %d", w.Code)
	}
	// App band karke kholne par bhi penalty bachi rahe.
	lf := loadLockFile()
	if lockRetryAfter(lf) <= 0 {
		t.Fatal("the penalty did not survive a reload of the lock file")
	}
	// Waqt nikalne par phir se khulta hai.
	lf.Until = ""
	if err := saveLockFile(lf); err != nil {
		t.Fatal(err)
	}
	if w := lockPost(t, lockUnlockHandler, map[string]string{"kind": "pin", "secret": "1111"}, "127.0.0.1:5000"); w.Code != 200 {
		t.Fatalf("after the penalty the right PIN still does not open: %d %s", w.Code, w.Body.String())
	}
}

func TestLockPhoneCannotChangeOrReset(t *testing.T) {
	lockTestSetup(t)
	lan := "192.168.1.44:51000"
	if w := lockPost(t, lockSetupHandler, map[string]string{"kind": "pin", "secret": "2222"}, lan); w.Code != 403 {
		t.Fatalf("the phone set a PIN: %d", w.Code)
	}
	if w := lockPost(t, lockSetupHandler, map[string]string{"kind": "pin", "secret": "2222"}, "127.0.0.1:5000"); w.Code != 200 {
		t.Fatalf("setup on the PC failed: %d", w.Code)
	}
	if w := lockPost(t, lockResetHandler, map[string]string{}, lan); w.Code != 403 {
		t.Fatalf("the phone reset the lock: %d", w.Code)
	}
	if w := lockPost(t, lockRemoveHandler, map[string]string{"kind": "all"}, lan); w.Code != 403 {
		t.Fatalf("the phone removed the lock: %d", w.Code)
	}
	// Phone par state padh sakta hai, aur wahi se unlock kar sakta hai.
	w := lockGet(t, lockStateHandler, lan, "")
	m := lockBody(t, w)
	if m["enabled"] != true || m["has_pin"] != true {
		t.Fatalf("the phone does not see the lock: %v", m)
	}
	if m["on_pc"] != false {
		t.Fatalf("the phone is told it is the PC: %v", m)
	}
	if m["unlocked"] != false {
		t.Fatalf("an unlocked session appeared out of nowhere: %v", m)
	}
	uw := lockPost(t, lockUnlockHandler, map[string]string{"kind": "pin", "secret": "2222"}, lan)
	if uw.Code != 200 {
		t.Fatalf("the phone could not unlock with the right PIN: %d", uw.Code)
	}
	if tok, _ := lockBody(t, uw)["token"].(string); tok == "" {
		t.Fatal("the phone got no token")
	}
	// Reset sirf PC se.
	if w := lockPost(t, lockResetHandler, map[string]string{}, "127.0.0.1:5000"); w.Code != 200 {
		t.Fatalf("the PC could not reset the lock: %d", w.Code)
	}
	if lf := loadLockFile(); lf.Enabled || lf.PIN != nil {
		t.Fatalf("after the reset the lock is still on: %+v", lf)
	}
}

func TestLockPatternUnlockAndOff(t *testing.T) {
	lockTestSetup(t)
	if w := lockPost(t, lockSetupHandler, map[string]string{"kind": "pattern", "secret": "1478"}, "127.0.0.1:5000"); w.Code != 200 {
		t.Fatalf("pattern setup failed: %d %s", w.Code, w.Body.String())
	}
	if w := lockPost(t, lockUnlockHandler, map[string]string{"kind": "pattern", "secret": "1479"}, "127.0.0.1:5000"); w.Code != 401 {
		t.Fatalf("a wrong pattern opened the app: %d", w.Code)
	}
	uw := lockPost(t, lockUnlockHandler, map[string]string{"kind": "pattern", "secret": "1478"}, "127.0.0.1:5000")
	if uw.Code != 200 {
		t.Fatalf("the right pattern did not open: %d %s", uw.Code, uw.Body.String())
	}
	tok, _ := lockBody(t, uw)["token"].(string)
	w := lockPostTok(t, lockRemoveHandler, map[string]string{"kind": "all"}, "127.0.0.1:5000", tok)
	if w.Code != 200 {
		t.Fatalf("turning the lock off failed: %d", w.Code)
	}
	if lf := loadLockFile(); lf.Enabled {
		t.Fatal("the lock is still on after removing the only method")
	}
	// Lock off hone par gate kuch nahi rokta.
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	r := httptest.NewRequest("GET", "/api/sync/state", nil)
	r.RemoteAddr = "192.168.1.9:5000"
	rec := httptest.NewRecorder()
	lockGate(inner).ServeHTTP(rec, r)
	if rec.Code != 200 {
		t.Fatalf("with the lock off the gate still blocks: %d", rec.Code)
	}
}

func TestLockSetupNeedsUnlockWhenAlreadyOn(t *testing.T) {
	lockTestSetup(t)
	if w := lockPost(t, lockSetupHandler, map[string]string{"kind": "pin", "secret": "5555"}, "127.0.0.1:5000"); w.Code != 200 {
		t.Fatal("first setup failed")
	}
	// Bina unlock, doosra PIN nahi badal sakta.
	if w := lockPost(t, lockSetupHandler, map[string]string{"kind": "pin", "secret": "6666"}, "127.0.0.1:5000"); w.Code != 403 {
		t.Fatalf("the PIN was changed without unlocking first: %d", w.Code)
	}
	// Reset ke baad naya PIN laga sakta hai.
	lockPost(t, lockResetHandler, map[string]string{}, "127.0.0.1:5000")
	if w := lockPost(t, lockSetupHandler, map[string]string{"kind": "pin", "secret": "6666"}, "127.0.0.1:5000"); w.Code != 200 {
		t.Fatalf("a new PIN could not be set after the reset: %d", w.Code)
	}
	if !lockVerify(loadLockFile().PIN, "6666") {
		t.Fatal("the new PIN is not the one that was set")
	}
}
