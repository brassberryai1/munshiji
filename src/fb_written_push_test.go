//go:build !console

package main

// 1.346: likhne ka natija phone tak - PC entry ke document par status "written"
// aur voucher ka number likhta hai. Ye test wahi raasta chalata hai.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestWrittenStatusReachesTheCloud(t *testing.T) {
	var mu sync.Mutex
	var body map[string]map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/token") {
			json.NewEncoder(w).Encode(map[string]string{"access_token": "FAKE"})
			return
		}
		if r.Method == "PATCH" {
			var in struct {
				Fields map[string]map[string]string `json:"fields"`
			}
			json.NewDecoder(r.Body).Decode(&in)
			mu.Lock()
			body = in.Fields
			mu.Unlock()
		}
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	oldBase, oldAPI := BASE_DIR, FirestoreAPI
	dir := t.TempDir()
	BASE_DIR = dir
	t.Cleanup(func() { BASE_DIR = oldBase; FirestoreAPI = oldAPI })
	srv2 := srv // same server answers the token and the document
	_ = srv2
	FirestoreAPI = srv.URL + "/v1"
	if err := writeFixtureKey(t, dir, srv.URL); err != nil {
		t.Fatal(err)
	}
	st.mu.Lock()
	st.settings.FBOn = true
	st.settings.FBKeyPath = dir + "/key.json"
	st.mu.Unlock()

	fbPushEntryState("doc-1", map[string]string{
		"status": "written", "written_voucher": "141", "written_at": "23 Dec, 18:47",
	})
	for i := 0; i < 100; i++ {
		mu.Lock()
		got := body
		mu.Unlock()
		if got != nil {
			if got["status"]["stringValue"] != "written" {
				t.Fatalf("status %q, want written", got["status"]["stringValue"])
			}
			if got["written_voucher"]["stringValue"] != "141" {
				t.Fatalf("voucher %q, want 141", got["written_voucher"]["stringValue"])
			}
			return
		}
		sleepMs(20)
	}
	t.Fatal("the PC never wrote the outcome back to the cloud")
}

func sleepMs(n int) { time.Sleep(time.Duration(n) * time.Millisecond) }
