package main

// 1.99: shuruaat ka cover aur left menu ki tasveer.
//
// Jo galti yahan ho sakti hai wo ye hai: cover wapas "patti" wala ho jaye
// (object-fit: contain / background-size: contain), ya tasveer app ke andar se
// hat jaye, ya phone ke published page par tasveer ka naam reh jaye aur file
// upload hi na ho. Teenon yahan pakde jaate hain.

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestCoverIsFullBleed(t *testing.T) {
	for _, f := range []string{"ui.html", "phone/index.html"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		txt := string(b)
		if !strings.Contains(txt, `id="coverSplash"`) {
			t.Fatalf("%s has no opening cover", f)
		}
		// cover ka img poora bharne wala hi ho
		i := strings.Index(txt, "#coverSplash img{")
		if i < 0 {
			t.Fatalf("%s: no rule for the cover image", f)
		}
		rule := txt[i : i+min(240, len(txt)-i)]
		rule = rule[:strings.Index(rule, "}")+1]
		if !strings.Contains(rule, "object-fit:cover") {
			t.Fatalf("%s: the cover image does not fill the window (%s)", f, rule)
		}
		if strings.Contains(rule, "contain") {
			t.Fatalf("%s: the cover is letterboxed again (%s)", f, rule)
		}
		if !strings.Contains(rule, "height:100%") || !strings.Contains(rule, "width:100%") {
			t.Fatalf("%s: the cover image does not take the whole area (%s)", f, rule)
		}
	}
}

func TestCoverFilesAreRealJPEGs(t *testing.T) {
	for _, f := range []string{"cover.jpg", "cover-rail.jpg", "phone/cover.jpg"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if len(b) < 5000 || !bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}) {
			t.Fatalf("%s is not a real JPEG (%d bytes)", f, len(b))
		}
	}
}

// phone ke published page par bhi wahi cover: naam upload list me ho.
func TestPhoneCoverIsUploaded(t *testing.T) {
	found := false
	for _, n := range hostUploadNames() {
		if n == "cover.jpg" {
			found = true
		}
	}
	if !found {
		t.Fatal("cover.jpg is not in the upload list, so the published phone page would show no cover")
	}
	if !strings.Contains(string(mustRead(t, "phone/index.html")), `src="cover.jpg"`) {
		t.Fatal("the phone page does not ask for cover.jpg by its uploaded name")
	}
}

// app ke andar dono tasveerein embedded hon, aur server unhe serve kare.
func TestCoverServedFromApp(t *testing.T) {
	src := string(mustRead(t, "server.go"))
	for _, want := range []string{"//go:embed cover.jpg", "//go:embed cover-rail.jpg", `"/cover.jpg"`, `"/cover-rail.jpg"`} {
		if !strings.Contains(src, want) {
			t.Fatalf("server.go is missing %s", want)
		}
	}
	ui := string(mustRead(t, "ui.html"))
	// 1.200: shuruaat ki screen par wahi tasveer jo phone par hai (jis par uska
	// apna bar chhapa hua hai). Purana landscape cover.jpg embedded aur served
	// rahta hai, isliye dono chalte hain.
	if !strings.Contains(ui, `src="/cover.jpg"`) && !strings.Contains(ui, `src="/splash-cover.jpg"`) {
		t.Fatal("ui.html does not use the opening cover")
	}
	for _, want := range []string{"/splash-track.png", "/splash-fill.png", `id="ldFill"`} {
		if !strings.Contains(ui, want) {
			t.Fatalf("the opening screen is missing %s", want)
		}
	}
	for _, want := range []string{"//go:embed splash-cover.jpg", "//go:embed splash-track.png", "//go:embed splash-fill.png"} {
		if !strings.Contains(src, want) {
			t.Fatalf("server.go is missing %s", want)
		}
	}
	// 1.172: the new shell carries a wordmark and the company card at the top
	// of the left menu instead of the photo. The photo is still embedded and
	// served, so the old cover keeps working for anyone who opens it.
	if !strings.Contains(ui, `class="rname"`) || !strings.Contains(ui, `class="rcard"`) {
		t.Fatal("the left menu has no wordmark and company card at its top")
	}
}

func mustRead(t *testing.T, f string) []byte {
	t.Helper()
	b, err := os.ReadFile(f)
	if err != nil {
		t.Fatalf("%s: %v", f, err)
	}
	return b
}
