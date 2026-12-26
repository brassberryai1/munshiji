package main

// 1.429: bank match (BRS) ka nateeja - card G.
//
// Matching khud browser me hota hai (shared brsMatch, PC aur phone par ek hi
// code). PC jab statement milata hai to nateeja yahan likhta hai: private
// folder me ek chhoti alag file brs-last.json. Hisab-data.json ki shakal
// bilkul nahi badalti - jo cheez wo sync karta hai wo waisi hi rehti hai.
// Phone isi file ko padhta hai; file na ho ya kharab ho to wo saaf kehta hai
// ki PC par abhi koi statement nahi milaya gaya - andaza nahi lagata.

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func brsLastPath() string { return filepath.Join(privateDir(), "brs-last.json") }

// scanLastHandler: PC ka page match ka nateeja bhejta hai. Sirf likhna hai -
// koi hisaab nahi badalta, Tally me kuch nahi jaata.
func scanLastHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeJSON(w, map[string]interface{}{"ok": false, "error": "POST only"})
		return
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil || len(b) == 0 {
		writeJSON(w, map[string]interface{}{"ok": false, "error": "nothing was sent"})
		return
	}
	var v map[string]interface{}
	if err := json.Unmarshal(b, &v); err != nil {
		writeJSON(w, map[string]interface{}{"ok": false, "error": "the match result was not readable"})
		return
	}
	if _, ok := v["lines"]; !ok {
		writeJSON(w, map[string]interface{}{"ok": false, "error": "the match result has no lines"})
		return
	}
	v["ok"] = true
	v["saved"] = time.Now().Format("02 Jan 2006, 15:04")
	out, err := json.Marshal(v)
	if err != nil {
		writeJSON(w, map[string]interface{}{"ok": false, "error": "the match result could not be stored"})
		return
	}
	if err := os.MkdirAll(privateDir(), 0o755); err == nil {
		err = os.WriteFile(brsLastPath(), out, 0o600)
	}
	if err != nil {
		writeJSON(w, map[string]interface{}{"ok": false, "error": "the file could not be written: " + err.Error()})
		return
	}
	writeJSON(w, map[string]interface{}{"ok": true, "saved": v["saved"]})
}

// phoneBrsHandler: phone ke liye wahi file, usi code ke saath jo poora book
// maangta hai. File na ho to saaf jawab - khaali screen nahi.
func phoneBrsHandler(w http.ResponseWriter, r *http.Request) {
	corsOpen(w, r)
	setCORS(w, r)
	if r.Method == "OPTIONS" {
		return
	}
	ip := remoteIP(r)
	if !codeAllowed(ip) {
		w.WriteHeader(http.StatusTooManyRequests)
		writeJSON(w, map[string]interface{}{"ok": false, "error": "Too many wrong codes. Wait ten minutes."})
		return
	}
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	st.mu.Lock()
	want := st.settings.PairCode
	st.mu.Unlock()
	if want == "" || code != want {
		codeFail(ip)
		w.WriteHeader(http.StatusForbidden)
		writeJSON(w, map[string]interface{}{"ok": false, "error": "wrong code"})
		return
	}
	codeOK(ip)
	b, err := os.ReadFile(brsLastPath())
	if err != nil {
		writeJSON(w, map[string]interface{}{"ok": false, "error": "no statement matched yet on the PC"})
		return
	}
	var v map[string]interface{}
	if err := json.Unmarshal(b, &v); err != nil {
		writeJSON(w, map[string]interface{}{"ok": false, "error": "the file on the PC could not be read"})
		return
	}
	writeJSON(w, v)
}
