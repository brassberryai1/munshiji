package main

// 1.357: "Remove this phone" - ek button jo asli kaam karta hai. Phone ki
// chaabi badal jaati hai, isliye purane phone ki bheji hui band entries is PC
// par khulti hi nahi, aur jo code yaad rakhe gaye the wo bhi saaf ho jaate hain.
// Naya phone ek baar code type karke judta hai - wahi ek baar jo aaj bhi karna
// padta hai.

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
)

func unpairPhone() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	st.mu.Lock()
	st.settings.SyncKey = base64.StdEncoding.EncodeToString(b)
	// purane code yaad nahi rakhe jaate: unse koi purani entry khul nahi sakti.
	st.settings.PairCodes = nil
	// 1.357: naya code bhi. Sirf chaabi badalna kaafi nahi - jo aadmi code dekh
	// chuka hai wo dobara jud sakta tha. Ab phone hatane par screen par bhi
	// naya code aata hai, isliye agla phone naya code padh kar judta hai.
	if code := genPairCode(); code != "" {
		st.settings.PairCode = code
	}
	saveSettingsFile(st.settings)
	st.mu.Unlock()
	// cloud par jo code likha hai wo bhi ab purana hai
	go func() { defer func() { recover() }(); fbWritePairCode() }()
	return "This phone has been removed. The next phone needs the code from this screen once.", nil
}

func unpairPhoneHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	msg, err := unpairPhone()
	if err != nil {
		writeJSON(w, map[string]interface{}{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]interface{}{"ok": true, "message": msg})
}
