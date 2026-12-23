package main

// 1.204: phone zip ki deployment shell ki jaanch. 1.203 ka zip publish karne
// par haath lagana pada tha - asli Firebase config, footer, service worker
// registration aur ?v= strings page se gayab the. Ye test wahi pakadta hai,
// publish se pehle.

import (
	"os"
	"strings"
	"testing"
)

func TestPhonePageDeploymentShell(t *testing.T) {
	b, err := os.ReadFile("phone/index.html")
	if err != nil {
		t.Fatalf("phone/index.html: %v", err)
	}
	s := string(b)
	must := []struct{ what, needle string }{
		{"asli Firebase config", `window.FB_CFG = {"apiKey"`},
		{"project munshiji-f20b6", `"projectId":"munshiji-f20b6"`},
		{"footer", `id="phFoot"`},
		{"build number footer me", `id="phBuild"`},
		{"service worker registration", `serviceWorker.register("sw.js"`},
		// 5:30pm: page khud update ho - har open par update(), aur naya
		// worker control le to ek reload. Chip akela kaafi nahi.
		{"service worker update call", `reg.update()`},
		{"controllerchange reload", `addEventListener("controllerchange"`},
		{"reload loop guard", `sessionStorage.setItem(SW_RELOADED`},
		{"manifest cache-busting", `manifest.webmanifest?v=`},
		{"data.js cache-busting", `data.js?v=`},
		{"drive.js cache-busting", `drive.js?v=`},
	}
	for _, m := range must {
		if !strings.Contains(s, m.needle) {
			t.Errorf("phone page me %s nahi mila (%q)", m.what, m.needle)
		}
	}
	if strings.Contains(s, "window.FB_CFG = window.FB_CFG || null") {
		t.Error("phone page me placeholder FB_CFG hai - asli config chahiye")
	}
	if !strings.HasSuffix(strings.TrimSpace(s), "</html>") {
		t.Error("phone page </html> par khatam nahi hota - aakhri hissa kat gaya")
	}

	// 1.204: build number teeno jagah ek hi hona chahiye - HTML ka comment
	// (page ka apna update check isi ko padhta hai), var BUILD, aur footer pill.
	ver := AppVersion
	if !strings.Contains(s, "<!-- BUILD:"+ver+" -->") {
		t.Errorf("HTML ka BUILD comment %s nahi hai - page apne aap ko purana batata hai", ver)
	}
	if !strings.Contains(s, `var BUILD = "`+ver+`"`) {
		t.Errorf("var BUILD %s nahi hai", ver)
	}
	if !strings.Contains(s, `<span id="phBuild">v`+ver+`</span>`) {
		t.Errorf("footer pill v%s nahi hai", ver)
	}

	sw, err := os.ReadFile("phone/sw.js")
	if err != nil {
		t.Fatalf("phone/sw.js: %v", err)
	}
	w := string(sw)
	if !strings.Contains(w, `var CACHE = "munimji-`+ver+`"`) {
		t.Errorf("sw.js ka cache naam munimji-%s nahi hai", ver)
	}
	for _, ex := range []struct{ what, needle string }{
		{"api calls", `"/api/"`},
		{"data.enc", `"data.enc"`},
		{"googleapis", `"googleapis.com"`},
		{"gstatic", `"gstatic.com"`},
	} {
		if !strings.Contains(w, ex.needle) {
			t.Errorf("sw.js me %s ka exclusion nahi hai (%q)", ex.what, ex.needle)
		}
	}
	if !strings.Contains(w, "icon-192.png") || !strings.Contains(w, "icon-512.png") {
		t.Error("sw.js ke FILES me icons nahi hain")
	}
}
