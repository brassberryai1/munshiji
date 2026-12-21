package main

// 1.150: publish sirf page ki files bheje. Ek test jo wahi rok lagata hai jo
// Google ne 400 se lagaya tha - aur PC par, upload se pehle.

import (
	"strings"
	"testing"
)

func TestHostFilesAreOnlyThePage(t *testing.T) {
	files, err := hostFiles()
	if err != nil {
		t.Fatalf("hostFiles: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("no files to publish")
	}
	for _, f := range files {
		if strings.HasSuffix(strings.ToLower(f.path), ".exe") {
			t.Fatalf("%s would be refused by Google on the free plan", f.path)
		}
		if !hostAllowed[f.path] {
			t.Fatalf("%s is not in the allowlist", f.path)
		}
	}
	if err := hostCheck(files); err != nil {
		t.Fatalf("hostCheck refused the real list: %v", err)
	}
}

func TestHostCheckRefusesAStrayFile(t *testing.T) {
	bad := []hostFile{{path: "/Munshi.exe"}, {path: "/index.html"}}
	err := hostCheck(bad)
	if err == nil {
		t.Fatal("an exe must be refused before upload")
	}
	if !strings.Contains(err.Error(), "/Munshi.exe") {
		t.Fatalf("the message must name the file, got: %v", err)
	}
	if err := hostCheck(nil); err == nil {
		t.Fatal("an empty list must be refused")
	}
}
