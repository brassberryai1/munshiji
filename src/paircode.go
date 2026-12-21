// paircode.go - 1.204: phone se PC tak entry, cloud ke raste, bina kisi ke
// padh sake.
//
// Phone entry ko apne aap me band karke (AES-GCM) cloud par rakhta hai. PC
// wahi entry uthata hai aur kholta hai. Chaabi ek baar banti hai: PC ek chhota
// code dikhata hai, Rajiv wo code phone par ek baar likhta hai. Us code se
// dono taraf wahi chaabi nikalti hai - cloud me sirf band lifafa rehta hai.

package main

import (
	"crypto/aes"
	"encoding/json"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// pairCodeOverride sirf test ke liye - asli code SyncKey se banta hai.
var pairCodeOverride string

const pairAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // 0/O/1/I nahi - padhne me galti na ho

// pairCode: PC ka apna code, jo phone par ek baar likha jaata hai. Ye SyncKey
// se banta hai, isliye app band hone par bhi wahi rehta hai.
func pairCode() string {
	if pairCodeOverride != "" {
		return pairCodeOverride
	}
	seed := phoneSyncKey()
	if seed == "" {
		return ""
	}
	h := sha256.Sum256([]byte("munimji-pair-code|" + seed))
	out := make([]byte, 10)
	for i := range out {
		out[i] = pairAlphabet[int(h[i])%len(pairAlphabet)]
	}
	return string(out)
}

// pairKeyFromCode: code se 32-byte chaabi - dono taraf bilkul ek jaisi.
func pairKeyFromCode(code string) []byte {
	norm := strings.ToUpper(strings.Join(strings.Fields(code), ""))
	h := sha256.Sum256([]byte("munimji-phone-inbox|" + norm))
	return h[:]
}

// decryptPairBlob: phone ne jo band lifafa bheja, use kholna.
func decryptPairBlob(b64 string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return nil, fmt.Errorf("the entry is not readable as a locked envelope")
	}
	if len(raw) < 12+16 {
		return nil, fmt.Errorf("the locked envelope is too short")
	}
	block, err := aes.NewCipher(pairKeyFromCode(pairCode()))
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plain, err := g.Open(nil, raw[:12], raw[12:], nil)
	if err != nil {
		return nil, fmt.Errorf("this entry was locked with a different code - pair the phone again")
	}
	return plain, nil
}

// pairCodeHandler: phone par likhne ke liye code. Sirf isi PC par dikhta hai.
func pairCodeHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]interface{}{
		"code": pairCode(),
		"note": "Type this code on the phone once. After that the phone locks every entry with it and this PC opens them by itself.",
	})
}

// phoneEntryFromPairMap: kholi hui entry ko wahi shape milti hai jo cloud ki
// saaf entry se banti hai - aage ka poora raasta bina badle chalta hai.
func phoneEntryFromPairMap(m map[string]interface{}) phoneEntry {
	str := func(k string) string {
		if v, ok := m[k]; ok && v != nil {
			return strings.TrimSpace(fmt.Sprint(v))
		}
		return ""
	}
	num := func(k string) float64 {
		if v, ok := m[k]; ok && v != nil {
			switch t := v.(type) {
			case float64:
				return t
			case int:
				return float64(t)
			case string:
				var f float64
				fmt.Sscanf(t, "%f", &f)
				return f
			}
		}
		return 0
	}
	e := phoneEntry{
		TypedBy: str("typed_by"), TypedAt: str("typed_at"), Device: str("device"),
		Type: str("type"), TypeKey: str("type_key"), Date: str("date"),
		Party: str("party"), Amount: num("amount"), Narration: str("narration"),
		Through: str("through"), BankLedger: str("bank_ledger"),
		Instrument: str("instrument"), InstrumentRef: str("instrument_ref"),
		InstrumentDate: str("instrument_date"), OnAccount: num("on_account"),
	}
	if raw, ok := m["lines"]; ok && raw != nil {
		b, _ := json.Marshal(raw)
		json.Unmarshal(b, &e.Lines)
	}
	if raw, ok := m["bills"]; ok && raw != nil {
		b, _ := json.Marshal(raw)
		json.Unmarshal(b, &e.Bills)
	}
	return e
}

// pairInboxLoop: har 30 second me cloud dekhta hai. Jo entry phone ne band
// lifafe me rakhi hai wo khol kar inbox me daal deta hai. Kuch nahi mila to
// chup rehta hai - log me shor nahi.
func pairInboxLoop() {
	for {
		time.Sleep(30 * time.Second)
		func() {
			defer func() { recover() }()
			st.mu.Lock()
			on := st.settings.FBOn
			st.mu.Unlock()
			if !on {
				return
			}
			n, err := fbPullEntries()
			if err == nil && n > 0 {
				logSync("Cloud inbox: " + itoa(n) + " locked entries opened on this PC")
			}
		}()
	}
}
