package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// 5:00pm: feed aur exe alag na ho - version, size aur sha256 usi file se
// aayein jo publish ho rahi hai.
func TestUpdateFeedMatchesTheExeItPublishes(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "Munshi.exe")
	if err := os.WriteFile(exe, []byte("not really an exe, but bytes are bytes"), 0644); err != nil {
		t.Fatal(err)
	}
	out, err := writeUpdateFeed(exe, "1.207", "phone theme, stock opening and closing")
	if err != nil {
		t.Fatalf("feed: %v", err)
	}
	if filepath.Base(out) != "update.json" {
		t.Fatalf("feed file is %s, want update.json", out)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var m updManifest
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("feed is not readable json: %v", err)
	}
	sum, _ := fileSHA256(exe)
	if m.SHA256 != sum {
		t.Fatalf("feed checksum %s, exe is %s - the two would drift", m.SHA256, sum)
	}
	if m.Size != int64(len("not really an exe, but bytes are bytes")) {
		t.Fatalf("feed size %d does not match the exe", m.Size)
	}
	if m.Version != "1.207" {
		t.Fatalf("feed version %q", m.Version)
	}
	if verNum(m.Version) <= verNum("1.205") {
		t.Fatalf("the published version must read as newer than the running one")
	}
}

// 5:00pm: bina checksum ke update kabhi nahi - aur exe ko chhua bhi nahi jaata.
func TestUpdateRefusesWithoutAChecksum(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, exeName())
	body := []byte("the copy that is working right now")
	if err := os.WriteFile(exe, body, 0755); err != nil {
		t.Fatal(err)
	}
	old := updOldPath()
	_ = old

	updMu.Lock()
	updNow.Available = true
	updMan = updManifest{Version: "9.999", ExeURL: "http://127.0.0.1:1/never.exe"}
	updMu.Unlock()
	defer func() {
		updMu.Lock()
		updNow.Available = false
		updMan = updManifest{}
		updMu.Unlock()
	}()

	if _, err := updApply(); err == nil {
		t.Fatalf("an update with no checksum was allowed")
	}
	got, err := os.ReadFile(exe)
	if err != nil || string(got) != string(body) {
		t.Fatalf("the working exe changed: %v", err)
	}
}

// 5:00pm: 1.94 build 1.205 se purana hai - yahi galti usko roz dikh rahi thi.
func TestVersionOrderIsNotTextOrder(t *testing.T) {
	if verNum("1.94") >= verNum("1.205") {
		t.Fatalf("1.94 must read as older than 1.205")
	}
	if verNum("1.206") <= verNum("1.205") {
		t.Fatalf("1.206 must read as newer than 1.205")
	}
	if r := verRelation("1.94", "1.205"); r != "older" {
		t.Fatalf("relation is %q, want older", r)
	}
}
