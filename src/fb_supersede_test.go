//go:build !console

package main

// 1.338: ek hi entry cloud me do baar - ek purane code se band (khulti nahi),
// ek naye se (khul gayi). Test: purana document "superseded" likha jaata hai
// aur screen par ginti me nahi aata; jo entry sach me alag hai wo ginti me aati
// hai. Dono ek hi nakli cloud par, asli account chhue bina.

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func sealForTest(t *testing.T, code, plain string) string {
	t.Helper()
	block, err := aes.NewCipher(pairKeyFromCode(code))
	if err != nil {
		t.Fatal(err)
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, 12)
	ct := g.Seal(nil, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(append(nonce, ct...))
}

type fakeCloud struct {
	mu      sync.Mutex
	docs    []map[string]interface{}
	patched map[string]map[string]string
}

func (f *fakeCloud) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/token"):
			json.NewEncoder(w).Encode(map[string]string{"access_token": "FAKE"})
		case r.Method == "GET" && strings.Contains(r.URL.Path, "/documents/entries"):
			f.mu.Lock()
			out := map[string]interface{}{"documents": f.docs}
			f.mu.Unlock()
			json.NewEncoder(w).Encode(out)
		case r.Method == "PATCH" && strings.Contains(r.URL.Path, "/documents/entries/"):
			var body struct {
				Fields map[string]map[string]string `json:"fields"`
			}
			json.NewDecoder(r.Body).Decode(&body)
			id := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
			f.mu.Lock()
			if f.patched == nil {
				f.patched = map[string]map[string]string{}
			}
			fields := map[string]string{}
			for k, v := range body.Fields {
				fields[k] = v["stringValue"]
			}
			f.patched[id] = fields
			f.mu.Unlock()
			w.Write([]byte(`{}`))
		default:
			w.Write([]byte(`{}`))
		}
	}
}

func doc(id, created, device, blob string) map[string]interface{} {
	return map[string]interface{}{
		"name": "projects/fixture/databases/(default)/documents/entries/" + id,
		"fields": map[string]interface{}{
			"status":     map[string]string{"stringValue": "pending"},
			"created_at": map[string]string{"stringValue": created},
			"device":     map[string]string{"stringValue": device},
			"blob":       map[string]string{"stringValue": blob},
		},
	}
}

func setupCloud(t *testing.T, docs []map[string]interface{}) *fakeCloud {
	t.Helper()
	oldBase, oldAPI := BASE_DIR, FirestoreAPI
	dir := t.TempDir()
	BASE_DIR = dir
	t.Cleanup(func() { BASE_DIR = oldBase; FirestoreAPI = oldAPI })
	if err := os.MkdirAll(filepath.Join(dir, PRIVATE_DIR), 0o700); err != nil {
		t.Fatal(err)
	}
	f := &fakeCloud{docs: docs}
	srv := httptest.NewServer(f.handler(t))
	t.Cleanup(srv.Close)

	rk, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pemKey := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: mustPKCS8(t, rk)})
	keyPath := filepath.Join(dir, "key.json")
	kb, _ := json.Marshal(map[string]string{
		"project_id": "fixture", "client_email": "fixture@fixture.iam.gserviceaccount.com",
		"private_key": string(pemKey), "token_uri": srv.URL + "/token",
	})
	os.WriteFile(keyPath, kb, 0600)

	FirestoreAPI = srv.URL + "/v1"
	st.mu.Lock()
	st.settings.FBOn = true
	st.settings.FBKeyPath = keyPath
	st.mu.Unlock()
	rxUnopenedReset()
	return f
}

func mustPKCS8(t *testing.T, k *rsa.PrivateKey) []byte {
	t.Helper()
	b, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestOldCodeCopyIsMarkedSuperseded(t *testing.T) {
	code := pairCode()
	if code == "" {
		t.Skip("no pairing code on this machine")
	}
	typed := "2026-12-20T11:04:22.418Z"
	dev := "phone-A"
	plain, _ := json.Marshal(map[string]interface{}{
		"type": "Payment", "date": "2026-12-20", "party": "Malabar Spices",
		"amount": 121826, "narration": "UPI", "typed_at": typed, "device": dev,
	})
	f := setupCloud(t, []map[string]interface{}{
		doc("old-copy", typed, dev, sealForTest(t, "WRONGCODE1", string(plain))),
		doc("new-copy", typed, dev, sealForTest(t, code, string(plain))),
		doc("really-stuck", "2026-12-19T09:00:00.000Z", dev, sealForTest(t, "WRONGCODE2", string(plain))),
	})
	n, err := fbPullEntries()
	if err != nil {
		t.Fatalf("look failed: %v", err)
	}
	if n != 1 {
		t.Fatalf("took %d entries, want 1", n)
	}
	if got := f.patched["old-copy"]["status"]; got != "superseded" {
		t.Fatalf("old copy status %q, want superseded (patched: %v)", got, f.patched)
	}
	if got := f.patched["new-copy"]["status"]; got != "in_pc" {
		t.Fatalf("new copy status %q, want in_pc", got)
	}
	if _, ok := f.patched["really-stuck"]; ok {
		t.Fatalf("a genuinely stranded entry must not be touched")
	}
	cnt, reason, _ := rxUnopenedSnap()
	if cnt != 1 {
		t.Fatalf("banner count %d, want 1 (only the genuinely stuck one)", cnt)
	}
	if !strings.Contains(reason, "code") {
		t.Fatalf("reason %q should say the code was not held", reason)
	}
}

func TestBannerClearsWhenNothingIsStuck(t *testing.T) {
	code := pairCode()
	if code == "" {
		t.Skip("no pairing code on this machine")
	}
	typed := "2026-12-21T08:15:00.000Z"
	plain, _ := json.Marshal(map[string]interface{}{
		"type": "Receipt", "date": "2026-12-21", "party": "Rupam Provision Stores",
		"amount": 57677, "narration": "UPI", "typed_at": typed, "device": "phone-A",
	})
	setupCloud(t, []map[string]interface{}{
		doc("only-one", typed, "phone-A", sealForTest(t, code, string(plain))),
	})
	if _, err := fbPullEntries(); err != nil {
		t.Fatalf("look failed: %v", err)
	}
	if cnt, reason, _ := rxUnopenedSnap(); cnt != 0 || reason != "" {
		t.Fatalf("after a clean look the banner must be empty, got count %d reason %q", cnt, reason)
	}
}
