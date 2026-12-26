package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// 1.444: ek hi build number, chhah jagah. 1.444 me src/phone/version.json
// 1.443 reh gaya tha, isliye phone ne naya build offer hi nahi kiya. Ab ye
// test har `go test ./...` me chalega aur release se pehle pakad lega.
func TestVersionOneNumberEverywhere(t *testing.T) {
	read := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		return string(b)
	}
	find := func(body, re, what, file string) string {
		m := regexp.MustCompile(re).FindStringSubmatch(body)
		if m == nil {
			t.Fatalf("%s: %s not found", file, what)
		}
		return m[1]
	}
	want := AppVersion
	if want == "" {
		t.Fatal("AppVersion is empty")
	}
	ph := read("phone/index.html")
	cases := []struct{ file, got string }{
		{"phone/index.html BUILD comment", find(ph, `<!-- BUILD:([0-9.]+) -->`, "BUILD comment", "phone/index.html")},
		{"phone/index.html var BUILD", find(ph, `(?m)^var BUILD = "([0-9.]+)"`, "var BUILD", "phone/index.html")},
		{"phone/sw.js CACHE", find(read("phone/sw.js"), `var CACHE = "munimji-([0-9.]+)"`, "CACHE", "phone/sw.js")},
		{"phone/version.json build", find(read("phone/version.json"), `"build":\s*"([0-9.]+)"`, "build", "phone/version.json")},
		{"../version.json build", find(read("../version.json"), `"build":\s*"([0-9.]+)"`, "build", "../version.json")},
		{"../sw.js CACHE", find(read("../sw.js"), `var CACHE = "munimji-([0-9.]+)"`, "CACHE", "../sw.js")},
		{"../update.json version", find(read("../update.json"), `"version":\s*"([0-9.]+)"`, "version", "../update.json")},
	}
	for _, c := range cases {
		if c.got != want {
			t.Errorf("%s is %q, expected %q - the phone would never see this build", c.file, c.got, want)
		}
	}
	upd := read("../update.json")
	if !strings.Contains(upd, "/v"+want+"/Munshi-"+want+".exe") {
		t.Errorf("update.json exe_url does not point at v%s: %s", want, upd)
	}
	pub := find(read("phone/version.json"), `"published":\s*"([^"]+)"`, "published", "phone/version.json")
	if !regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d`).MatchString(pub) {
		t.Errorf("phone/version.json published is %q, not a timestamp", pub)
	}
}
