package main

// 1.65: ui.html ka JavaScript har build se pehle parse hona chahiye.
//
// 1.64 me ek bholi si quote (ek line ke aakhir me bacha hua ') poore script ko
// tod gayi. App khulti thi, sab khaali dikhta tha, aur koi error nahi dikhta
// tha - kyunki browser ne script parse hi nahi ki. Isliye yahan node se
// --check chalate hain; node na ho to test skip hota hai, fail nahi.
//
// After 1.418: phone page (phone/index.html) bhi isi check me. Pehle sirf
// ui.html check hota tha, to phone ki tooti script CI me pakdi nahi jaati thi.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// inlineScripts: page ke saare inline <script> blocks. src= waale (bahar ki
// file) chhod dete hain, unka body khaali hota hai.
var scriptRe = regexp.MustCompile(`(?is)<script([^>]*)>(.*?)</script>`)

func inlineScripts(html string) []string {
	var out []string
	for _, m := range scriptRe.FindAllStringSubmatch(html, -1) {
		if strings.Contains(strings.ToLower(m[1]), "src=") {
			continue
		}
		out = append(out, m[2])
	}
	return out
}

func checkPageScripts(t *testing.T, node, page string) {
	t.Helper()
	html, err := os.ReadFile(page)
	if err != nil {
		t.Fatalf("%s: %v", page, err)
	}
	blocks := inlineScripts(string(html))
	if len(blocks) == 0 {
		t.Fatalf("no inline <script> block found in %s", page)
	}
	dir := t.TempDir()
	for i, js := range blocks {
		p := filepath.Join(dir, fmt.Sprintf("s%d.js", i))
		if err := os.WriteFile(p, []byte(js), 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(node, "--check", p).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: inline script block %d does not parse:\n%s", page, i, string(out))
		}
	}
}

func TestUIScriptsParse(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not on PATH, so the JavaScript check could not run")
	}
	for _, page := range []string{"ui.html", filepath.Join("phone", "index.html")} {
		t.Run(page, func(t *testing.T) { checkPageScripts(t, node, page) })
	}
}

// Failure path: a broken block must be caught, a src= block must be skipped.
func TestInlineScriptsFailurePath(t *testing.T) {
	html := `<script src="x.js"></script><script>var a = 'oops;</script>`
	blocks := inlineScripts(html)
	if len(blocks) != 1 {
		t.Fatalf("want 1 inline block (src= skipped), got %d", len(blocks))
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not on PATH")
	}
	p := filepath.Join(t.TempDir(), "bad.js")
	if err := os.WriteFile(p, []byte(blocks[0]), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command(node, "--check", p).Run(); err == nil {
		t.Fatal("node --check accepted a broken script; the check would miss real breaks")
	}
}
