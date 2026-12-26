package main

// 1.442: card D ka wo hissa jo aaj honestly ban sakta hai - har party ki apni
// credit limit, PC par party ke screen se set hoti hai, aur Sales bill aur
// statement par warning deti hai.
//
// Tally ki apni CREDITLIMIT field abhi nahi padhi jaati: uske tag ka naam kisi
// asli jawab me nahi dekha gaya. Jab tak wo nahi milta, limit yahan local
// rehti hai - aur screen saaf likhti hai ki ye Tally se nahi aayi.

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type creditLimits struct {
	Updated string             `json:"updated,omitempty"`
	Limits  map[string]float64 `json:"limits"`
	Note    string             `json:"note,omitempty"`
}

var creditMu sync.Mutex

func creditLimitsPath() string {
	d := privateDir()
	if d == "" {
		return ""
	}
	return filepath.Join(d, "credit-limits.json")
}

func loadCreditLimits() creditLimits {
	out := creditLimits{Limits: map[string]float64{}}
	p := creditLimitsPath()
	if p == "" {
		return out
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return out
	}
	var cl creditLimits
	if json.Unmarshal(b, &cl) != nil {
		return out
	}
	if cl.Limits == nil {
		cl.Limits = map[string]float64{}
	}
	return cl
}

func saveCreditLimits(cl creditLimits) error {
	p := creditLimitsPath()
	if p == "" {
		return os.ErrNotExist
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	cl.Updated = time.Now().Format(time.RFC3339)
	b, err := json.MarshalIndent(cl, "", " ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// creditKey: party ka naam saaf karke key - "  Debtor   One " aur "debtor one"
// ek hi party hain.
func creditKey(party string) string {
	return strings.ToLower(strings.Join(strings.Fields(party), " "))
}

// creditLimitOf: us party ki limit. Doosra return batata hai ki limit lagi hai
// ya nahi (0 ka matlab "limit nahi hai", "limit 0 hai" nahi).
func creditLimitOf(cl creditLimits, party string) (float64, bool) {
	if cl.Limits == nil {
		return 0, false
	}
	v, ok := cl.Limits[creditKey(party)]
	return v, ok
}

// creditCheck: bill ke baad party ka kitna baki ho jaayega aur limit ke saath
// uska hisaab. outstanding = us waqt tak ka baki (Tally se), add = naya bill.
// Limit na ho to Warn false rehta hai aur Note batata hai ki limit set nahi hai.
func creditCheck(limit float64, has bool, outstanding, add float64) map[string]interface{} {
	after := outstanding + add
	out := map[string]interface{}{
		"limit_set":   has,
		"limit":       limit,
		"outstanding": outstanding,
		"bill":        add,
		"after":       after,
		"over":        0.0,
		"warn":        false,
		"note":        "",
	}
	if !has {
		out["note"] = "No credit limit is set for this party. Set one on the party screen."
		return out
	}
	// limit 0 bhi ek limit hai: us party par udhaar nahi.
	if after > limit {
		out["warn"] = true
		out["over"] = after - limit
		out["note"] = "This bill takes the party past the credit limit."
	}
	return out
}

// ---------- handlers ----------

func creditLimitsHandler(w http.ResponseWriter, r *http.Request) {
	lockCORS(w, r)
	if r.Method == "OPTIONS" {
		w.WriteHeader(204)
		return
	}
	if r.Method == "GET" {
		cl := loadCreditLimits()
		lockJSON(w, 200, map[string]interface{}{"ok": true, "limits": cl.Limits, "updated": cl.Updated,
			"source": "local", "note": "These limits are set here, not read from Tally. Tally's own credit limit field is not read yet."})
		return
	}
	if r.Method != "POST" {
		lockJSON(w, 405, map[string]interface{}{"ok": false, "error": "GET or POST."})
		return
	}
	var in struct {
		Party string   `json:"party"`
		Limit *float64 `json:"limit"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "The request could not be read."})
		return
	}
	if strings.TrimSpace(in.Party) == "" {
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "Say which party."})
		return
	}
	creditMu.Lock()
	defer creditMu.Unlock()
	cl := loadCreditLimits()
	k := creditKey(in.Party)
	if in.Limit == nil {
		delete(cl.Limits, k)
	} else {
		if *in.Limit < 0 {
			lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "A credit limit cannot be negative."})
			return
		}
		cl.Limits[k] = *in.Limit
	}
	if err := saveCreditLimits(cl); err != nil {
		lockJSON(w, 500, map[string]interface{}{"ok": false, "error": "The limit could not be saved."})
		return
	}
	lockJSON(w, 200, map[string]interface{}{"ok": true, "limits": cl.Limits})
}
