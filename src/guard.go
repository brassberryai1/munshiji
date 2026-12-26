package main

import (
	"crypto/rand"
	"net/http"
	"net/url"
	"strings"
)

// 1.351: is PC ka browser kisi bhi website par khula ho sakta hai, aur wahi
// page http://127.0.0.1:<port> par POST kar sakta hai - us request ka pata
// 127.0.0.1 hota hai, isliye "loopback hai to apna hai" kaafi nahi tha.
// Asli sawaal ye hai ki request kis page se aayi.
const pagesOrigin = "https://brassberryai1.github.io"

func originAllowed(r *http.Request) bool {
	o := strings.TrimSpace(r.Header.Get("Origin"))
	if o == "" {
		// Browser ke bahar se (phone app, curl, PC ka apna kaam): koi page
		// is request ko nahi bhej raha, isliye Origin ka sawaal hi nahi.
		return true
	}
	u, err := url.Parse(o)
	if err != nil || u.Host == "" {
		return false
	}
	// Apna hi page - jo PC se khula ho ya WiFi par phone se.
	if strings.EqualFold(u.Host, r.Host) {
		return true
	}
	// Uska apna published phone page.
	if u.Scheme == "https" && strings.EqualFold(u.Host, "brassberryai1.github.io") {
		return true
	}
	return false
}

// setCORS: pehle har jawab par Access-Control-Allow-Origin: * tha, yaani
// duniya ki koi bhi website is PC se padh sakti thi. Ab sirf apna origin.
func setCORS(w http.ResponseWriter, r *http.Request) {
	o := strings.TrimSpace(r.Header.Get("Origin"))
	if o == "" {
		return
	}
	if !originAllowed(r) {
		return
	}
	w.Header().Set("Access-Control-Allow-Origin", o)
	w.Header().Set("Vary", "Origin")
}

// pairCodeAlphabet: jo akshar phone par type karne me ulajhte nahi.
const pairCodeAlphabet = "23456789abcdefghjkmnpqrstuvwxyz"

// genPairCode: 12 akshar crypto/rand se. Pehle 4 ank the - 9,000 koshishon me
// poora book khul jaata tha, phir 8. 1.449 (owner's list, item 5) me 12:
// 31 akshar ke alphabet par 12 akshar = 31^12, type karna abhi bhi aasan.
func genPairCode() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	out := make([]byte, len(b))
	for i, v := range b {
		out[i] = pairCodeAlphabet[int(v)%len(pairCodeAlphabet)]
	}
	return string(out)
}
