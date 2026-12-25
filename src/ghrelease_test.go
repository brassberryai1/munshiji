package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 1.419: exe Release asset banti hai - release na ho to banti hai, purani same
// naam ki asset hatti hai, aur download link wapas aata hai.
func TestReleaseAssetCreatesReleaseAndReplacesAsset(t *testing.T) {
	var created, deleted bool
	var uploaded string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "GET" && r.URL.Path == "/repos/o/r/releases/tags/v1.419":
			if created {
				io.WriteString(w, `{"id":7,"assets":[{"id":9,"name":"Munshi-1.419.exe"}]}`)
				return
			}
			w.WriteHeader(404)
		case r.Method == "POST" && r.URL.Path == "/repos/o/r/releases":
			b, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(b), `"tag_name":"v1.419"`) || !strings.Contains(string(b), `"target_commitish":"main"`) {
				t.Errorf("release body %s", b)
			}
			created = true
			w.WriteHeader(201)
			io.WriteString(w, `{"id":7,"assets":[]}`)
		case r.Method == "DELETE" && r.URL.Path == "/repos/o/r/releases/assets/9":
			deleted = true
			w.WriteHeader(204)
		case r.Method == "POST" && r.URL.Path == "/repos/o/r/releases/7/assets":
			if r.URL.Query().Get("name") != "Munshi-1.419.exe" {
				t.Errorf("asset name %q", r.URL.Query().Get("name"))
			}
			b, _ := io.ReadAll(r.Body)
			uploaded = string(b)
			w.WriteHeader(201)
			io.WriteString(w, `{"browser_download_url":"https://github.com/o/r/releases/download/v1.419/Munshi-1.419.exe"}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(500)
		}
	}))
	defer srv.Close()
	oa, ou := ghAPIBase, ghUploadBase
	ghAPIBase, ghUploadBase = srv.URL, srv.URL
	defer func() { ghAPIBase, ghUploadBase = oa, ou }()

	u, err := ghPutReleaseAsset("t", "o", "r", "main", "v1.419", "Munshi-1.419.exe", []byte("exe-1"))
	if err != nil {
		t.Fatalf("first upload: %v", err)
	}
	if !created || uploaded != "exe-1" || !strings.HasSuffix(u, "/v1.419/Munshi-1.419.exe") {
		t.Fatalf("created=%v uploaded=%q url=%s", created, uploaded, u)
	}
	if _, err := ghPutReleaseAsset("t", "o", "r", "main", "v1.419", "Munshi-1.419.exe", []byte("exe-2")); err != nil {
		t.Fatalf("second upload: %v", err)
	}
	if !deleted || uploaded != "exe-2" {
		t.Fatalf("old asset not replaced: deleted=%v uploaded=%q", deleted, uploaded)
	}
}

// Failure path: GitHub mana kare to error saaf aaye, link khaali.
func TestReleaseAssetReportsRefusal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(403)
		io.WriteString(w, `{"message":"Resource not accessible by personal access token"}`)
	}))
	defer srv.Close()
	oa, ou := ghAPIBase, ghUploadBase
	ghAPIBase, ghUploadBase = srv.URL, srv.URL
	defer func() { ghAPIBase, ghUploadBase = oa, ou }()

	u, err := ghPutReleaseAsset("t", "o", "r", "main", "v1.419", "Munshi-1.419.exe", []byte("x"))
	if err == nil || u != "" {
		t.Fatalf("a refused upload passed: url=%q err=%v", u, err)
	}
	if _, err := ghPutReleaseAsset("", "o", "r", "main", "v1.419", "Munshi-1.419.exe", []byte("x")); err == nil {
		t.Fatalf("no token was allowed")
	}
}
