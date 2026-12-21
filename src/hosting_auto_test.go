package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Faisla: sirf tab publish jab build ka page badla ho.
func TestPageAction(t *testing.T) {
	cases := []struct {
		local, deployed string
		rec             pageRec
		have            bool
		want            string
	}{
		{"1.112", "1.111", pageRec{}, false, "publish"},                      // naya build, live purana
		{"1.112", "1.112", pageRec{}, false, "skip"},                         // live wahi hai
		{"1.112", "1.111", pageRec{Build: "1.112"}, true, "skip"},            // is build ke liye ek hi baar
		{"1.112", "1.111", pageRec{Build: "1.112", OK: false}, true, "skip"}, // fail hua to bhi apne aap dobara nahi
		{"", "1.111", pageRec{}, false, "skip"},                              // page me marker nahi
	}
	for _, c := range cases {
		if got := pageAction(c.local, c.deployed, c.rec, c.have); got != c.want {
			t.Fatalf("local=%s deployed=%s rec=%v got=%s want=%s", c.local, c.deployed, c.rec, got, c.want)
		}
	}
}

// Live page se build marker padhna.
func TestDeployedBuild(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("<html><!-- BUILD:1.112 --><title>x</title></html>"))
	}))
	defer srv.Close()
	got, err := deployedBuild(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if got != "1.112" {
		t.Fatalf("got %q", got)
	}
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer srv2.Close()
	if _, err := deployedBuild(srv2.URL); err == nil {
		t.Fatal("404 should be an error, not a silent skip")
	}
}

// App ke andar ke page ka marker.
func TestPageBuildMarker(t *testing.T) {
	if b := pageBuild(); b == "" {
		t.Fatal("embedded phone page carries no BUILD marker")
	}
}
