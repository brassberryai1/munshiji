//go:build write

package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// 1.449 (owner's list, item 5): the pair code travels in the X-Munji-Pair
// header, not in the URL. The old query form still works for a cached page.
func TestPhoneKeyTakesCodeInHeader(t *testing.T) {
	harkSetup(t)
	codeMu.Lock()
	codeTrys = map[string]*codeTry{}
	codeMu.Unlock()
	st.mu.Lock()
	want := st.settings.PairCode
	st.mu.Unlock()
	if want == "" {
		t.Fatal("no pair code in the test harness")
	}
	call := func(header, query, ip string) *httptest.ResponseRecorder {
		u := "/api/phone/key"
		if query != "" {
			u += "?code=" + query
		}
		r := httptest.NewRequest("GET", u, nil)
		r.RemoteAddr = ip + ":51000"
		if header != "" {
			r.Header.Set("X-Munji-Pair", header)
		}
		w := httptest.NewRecorder()
		phoneKeyHandler(w, r)
		return w
	}
	if w := call(want, "", "192.168.1.50"); w.Code != 200 || !strings.Contains(w.Body.String(), "key") {
		t.Fatalf("header form: status %d, body %s", w.Code, w.Body.String())
	}
	// 1.450: the key is handed out once per code, so the second try - by the
	// old query form or the header - must be refused with the plain reason.
	if w := call("", want, "192.168.1.51"); w.Code != 409 || !strings.Contains(w.Body.String(), "already been used once") {
		t.Fatalf("second try with the same code: status %d, body %s", w.Code, w.Body.String())
	}
	// A fresh code opens the door again.
	st.mu.Lock()
	st.settings.PairCode = genPairCode()
	st.settings.KeyIssuedFor = ""
	fresh := st.settings.PairCode
	st.mu.Unlock()
	if w := call(fresh, "", "192.168.1.53"); w.Code != 200 {
		t.Fatalf("fresh code: status %d, body %s", w.Code, w.Body.String())
	}
	if w := call("wrongcode12x", "", "192.168.1.52"); w.Code != 403 {
		t.Fatalf("wrong code in the header gave %d, want 403", w.Code)
	}
}
