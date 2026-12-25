//go:build !console

package main

import (
	"bytes"
	"embed"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// Phone ka pura app PC ke andar hi rehta hai. Phone usi PC se page kholta hai,
// to pata type karne ki zaroorat nahi - sirf 4 ank ka code.
//
//go:embed phone
var phoneFS embed.FS

// 1.131: phone page par build number ek hi jagah se aata hai - chal rahe
// program ka AppVersion. Page me jo likha hai wo sirf jagah pakad ke rakhta
// hai; serve aur publish, dono par yahin se badalta hai. Isliye page kabhi
// purana build number nahi dikha sakta.
var (
	rePhoneBuildMark = regexp.MustCompile(`BUILD:[0-9]+\.[0-9]+`)
	rePhoneBuildVar  = regexp.MustCompile(`var BUILD = "[0-9]+\.[0-9]+"`)
)

func phonePageBytes(raw []byte) []byte {
	out := rePhoneBuildMark.ReplaceAll(raw, []byte("BUILD:"+AppVersion))
	out = rePhoneBuildVar.ReplaceAll(out, []byte(`var BUILD = "`+AppVersion+`"`))
	return out
}

func phoneWebHandler(w http.ResponseWriter, r *http.Request) {
	// /phone par slash zaroori hai, warna page ke andar ke file naam
	// (data.js, manifest, icons) galat jagah dhoonde jaate hain.
	if r.URL.Path == "/phone" {
		http.Redirect(w, r, "/phone/", http.StatusFound)
		return
	}
	p := strings.TrimPrefix(r.URL.Path, "/phone")
	p = strings.TrimPrefix(p, "/")
	if p == "" || strings.HasSuffix(p, "/") {
		p += "index.html"
	}
	p = path.Clean(p)
	if strings.HasPrefix(p, "..") || strings.Contains(p, "..") {
		http.NotFound(w, r)
		return
	}
	b, err := phoneFS.ReadFile("phone/" + p)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if p == "index.html" {
		b = phonePageBytes(b)
	}
	// 1.95: phone ko cloud ka public config wahin milta hai jahan se page
	// aata hai. Ye config chhupane wali cheez nahi - Firestore ke rules hi
	// tay karte hain ki sirf owner ka account padh sakta hai.
	if p == "index.html" {
		b = injectFBConfig(b)
	}
	switch {
	case strings.HasSuffix(p, ".html"):
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	case strings.HasSuffix(p, ".css"):
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case strings.HasSuffix(p, ".js"):
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	case strings.HasSuffix(p, ".webmanifest"):
		w.Header().Set("Content-Type", "application/manifest+json")
	case strings.HasSuffix(p, ".png"):
		w.Header().Set("Content-Type", "image/png")
	case strings.HasSuffix(p, ".jpg"), strings.HasSuffix(p, ".jpeg"):
		w.Header().Set("Content-Type", "image/jpeg")
	case strings.HasSuffix(p, ".css"):
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	}
	// Phone ke browser ko har baar taaza file mile, purani nahi.
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Service-Worker-Allowed", "/phone/")
	w.Write(b)
}

// phoneServeURL: jo address phone ke Chrome me kholega.
func phoneServeURL() string {
	ip := lanIP()
	if ip == "" {
		return ""
	}
	return "http://" + ip + ":" + strconv.Itoa(APPPORT) + "/phone"
}

// injectFBConfig: page ke placeholder me asli config daalna.
func injectFBConfig(page []byte) []byte {
	cfg := fbWebConfigJSON()
	if cfg == "" {
		return page
	}
	return bytes.Replace(page,
		[]byte("window.FB_CFG = window.FB_CFG || null;"),
		[]byte("window.FB_CFG = "+cfg+";"), 1)
}
