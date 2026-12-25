package main

// 1.97: the deploy's upload list is a fixed allowlist and nothing else. These
// tests fail if anyone ever widens it into a folder walk or lets a data file,
// a key or a profile onto the public page.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// hostUploadNames: the list hostFiles() reads, kept in one place so a test can
// hold it still.
func hostUploadNames() []string {
	return []string{"index.html", "drive.js", "manifest.webmanifest", "sw.js", "icon-192.png", "icon-512.png", "cover.jpg", "intro.webp", "munimji-themes.css", "munimji-themes.js"}
}

func TestHostUploadListIsCodeOnly(t *testing.T) {
	allowedExt := map[string]bool{".html": true, ".js": true, ".css": true, ".png": true, ".jpg": true, ".webp": true, ".webmanifest": true}
	names := hostUploadNames()
	if len(names) == 0 {
		t.Fatal("the upload list is empty")
	}
	for _, n := range names {
		if strings.Contains(n, "/") || strings.Contains(n, "..") {
			t.Fatalf("upload list must be flat file names, got %q", n)
		}
		if !allowedExt[strings.ToLower(filepath.Ext(n))] {
			t.Fatalf("upload list has a file type that is not an app asset: %q", n)
		}
		low := strings.ToLower(n)
		for _, bad := range []string{"key", "enc", "profile", "sign", "snapshot", "hisab-data", "settings", "inbox", "secret", "token", "backup"} {
			if strings.Contains(low, bad) {
				t.Fatalf("upload list has a file that must never be published: %q", n)
			}
		}
		if low == "data.js" {
			t.Fatalf("data.js carries the sample company's figures and must not be published")
		}
	}
	// and the list the code actually uses must be the same one
	src, err := os.ReadFile("hosting.go")
	if err != nil {
		t.Skipf("hosting.go not readable here: %v", err)
	}
	body := string(src)
	start := strings.Index(body, "names := []string{")
	if start < 0 {
		t.Fatal("hostFiles() no longer declares its list as a plain slice")
	}
	end := strings.Index(body[start:], "}")
	line := body[start : start+end]
	for _, n := range names {
		if !strings.Contains(line, `"`+n+`"`) {
			t.Fatalf("hosting.go does not upload %q, but the test expects it", n)
		}
	}
	if strings.Contains(line, "data.js") {
		t.Fatal("hosting.go still uploads data.js")
	}
	if strings.Contains(body, "filepath.Walk") || strings.Contains(body, "os.ReadDir") {
		t.Fatal("the deploy walks a folder; it must read only the fixed allowlist")
	}
}

func TestHostFilesAreCodeOnly(t *testing.T) {
	files, err := hostFiles()
	if err != nil {
		t.Fatalf("hostFiles: %v", err)
	}
	// 1.150: allowlist ke saath sirf version file aati hai. Program ki exe
	// nahi - Google ke free plan par executable 400 deta hai.
	if len(files) != len(hostUploadNames())+1 {
		t.Fatalf("hostFiles returned %d files, allowlist has %d (+1 for the version file)", len(files), len(hostUploadNames()))
	}
	var sawExe, sawVer bool
	for _, f := range files {
		if strings.HasSuffix(strings.ToLower(f.path), ".exe") {
			sawExe = true
		}
		if f.path == "/version.json" {
			sawVer = true
		}
	}
	if sawExe {
		t.Fatal("hostFiles still carries an executable - Google's free plan refuses it")
	}
	if !sawVer {
		t.Fatal("hostFiles does not carry the version file")
	}
	for _, f := range files {
		if strings.Contains(strings.ToLower(f.path), "data.js") {
			t.Fatalf("hostFiles included %q", f.path)
		}
	}
}

// 1.111: Firebase Hosting par page hosted hai - warna wo khud ko PC ka page
// samajh kar PC se baat karne ki koshish karta hai. Aur khaali phone par
// password nahi maangna chahiye: pehle sach, ki kuch aaya hi nahi.
func TestPhonePageKnowsFirebaseHosting(t *testing.T) {
	src, err := os.ReadFile("phone/index.html")
	if err != nil {
		t.Skipf("phone page not readable here: %v", err)
	}
	s := string(src)
	for _, want := range []string{`web\.app`, `firebaseapp\.com`, "renderFirstRun", "Nothing from your PC yet"} {
		if !strings.Contains(s, want) {
			t.Fatalf("phone page missing %q", want)
		}
	}
	if strings.Contains(s, `CLOUD_STATE = "needpw"; draw(); return;`) {
		t.Fatal("cloudBoot still asks for a password before checking whether any data file exists")
	}
}
