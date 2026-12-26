//go:build write

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 1.351: /api/phone/data - poora book. Pehle galat code par koi rok nahi thi
// aur jawab par Access-Control-Allow-Origin: * tha.
func TestPhoneDataNeedsTheCodeAndHasALimit(t *testing.T) {
	harkSetup(t)
	codeMu.Lock()
	codeTrys = map[string]*codeTry{}
	codeMu.Unlock()
	handler := http.HandlerFunc(phoneDataHandler)
	do := func(origin, code string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/api/phone/data?code="+code, nil)
		r.RemoteAddr = "192.168.1.50:51000"
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	for i := 0; i < 5; i++ {
		if w := do("", "0000"); w.Code != http.StatusForbidden {
			t.Fatalf("wrong code %d gave %d, want 403", i+1, w.Code)
		}
	}
	if w := do("", "0000"); w.Code != http.StatusTooManyRequests {
		t.Fatalf("sixth wrong code gave %d, want 429 - the code can still be walked", w.Code)
	}
	// the real code must not open it from a blocked address either
	st.mu.Lock()
	want := st.settings.PairCode
	st.mu.Unlock()
	if w := do("", want); w.Code != http.StatusTooManyRequests {
		t.Fatalf("the right code from a blocked address gave %d, want 429", w.Code)
	}
	codeMu.Lock()
	codeTrys = map[string]*codeTry{}
	codeMu.Unlock()
}

func TestPhoneDataDoesNotAnswerForeignWebsites(t *testing.T) {
	harkSetup(t)
	st.mu.Lock()
	want := st.settings.PairCode
	st.mu.Unlock()
	do := func(origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/api/phone/data?code="+want, nil)
		r.RemoteAddr = "192.168.1.50:51000"
		r.Host = "192.168.1.10:8090"
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		http.HandlerFunc(phoneDataHandler).ServeHTTP(w, r)
		return w
	}
	if w := do("https://evil.example"); w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("a foreign website is given CORS: %q", w.Header().Get("Access-Control-Allow-Origin"))
	}
	if w := do(pagesOrigin); w.Header().Get("Access-Control-Allow-Origin") != pagesOrigin {
		t.Fatalf("his own page is not allowed: %q", w.Header().Get("Access-Control-Allow-Origin"))
	}
}

// 1.351: koi bhi website is PC par POST kar sakti thi - request loopback se
// aati thi, isliye "apna hai" maan li jaati thi.
func TestAnotherWebsiteCannotDriveThePC(t *testing.T) {
	harkSetup(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/settings", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	h := lanGuard(mux)
	cases := []struct {
		origin string
		want   int
	}{
		{"https://evil.example", 403},
		{"http://127.0.0.1:8090", 200},
		{pagesOrigin, 200},
		{"", 200},
	}
	for _, c := range cases {
		r := httptest.NewRequest("POST", "/api/settings", strings.NewReader("{}"))
		r.RemoteAddr = "127.0.0.1:51000"
		r.Host = "127.0.0.1:8090"
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Fatalf("origin %q gave %d, want %d", c.origin, w.Code, c.want)
		}
	}
}

// 1.351: pairing ka code kisi website se padha nahi ja sakta.
func TestPairCodeIsOnlyForThePC(t *testing.T) {
	harkSetup(t)
	r := httptest.NewRequest("GET", "/api/phone/paircode", nil)
	r.RemoteAddr = "192.168.1.50:51000"
	w := httptest.NewRecorder()
	http.HandlerFunc(pairCodeHandler).ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("an unpaired LAN caller got the pairing code (%d)", w.Code)
	}
	if strings.Contains(w.Body.String(), pairCode()) {
		t.Fatalf("the pairing code is in the answer to an unpaired caller")
	}
}

func TestPairCodeIsLongAndRandom(t *testing.T) {
	harkSetup(t)
	a, b := genPairCode(), genPairCode()
	if len(a) < 10 || len(b) < 10 {
		t.Fatalf("code too short: %q %q", a, b)
	}
	if a == b {
		t.Fatalf("two codes came out the same")
	}
}
