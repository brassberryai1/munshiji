package main

// 1.98: the README must not describe a publishing route the app no longer has.
// This caught a real contradiction: the 1.95 bullet still said the button put
// the page on GitHub Pages while 1.98 moved it to Firebase Hosting.

import (
	"os"
	"strings"
	"testing"
)

func TestReadmePublishingRoute(t *testing.T) {
	for _, f := range []string{"README-ENGLISH.txt", "README-HINDI.txt"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Skipf("%s not readable here: %v", f, err)
		}
		txt := string(b)
		for _, stale := range []string{
			"puts the phone page on GitHub Pages",
			"फोन के पेज को GitHub Pages पर रख देता है",
		} {
			if strings.Contains(txt, stale) {
				t.Fatalf("%s still tells him the page goes to GitHub Pages: %q", f, stale)
			}
		}
		if !strings.Contains(txt, "1.98") && !strings.Contains(txt, "1.99") {
			t.Fatalf("%s does not name the current version near the top", f)
		}
	}
	en, _ := os.ReadFile("README-ENGLISH.txt")
	if !strings.Contains(string(en), "no GitHub repo, no token, no Pages step") {
		t.Fatal("README-ENGLISH.txt no longer says the publish needs no repo, token or Pages step")
	}
}
