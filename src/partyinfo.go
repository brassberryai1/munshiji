// partyinfo.go - 1.203: party ka pata ek hi jagah.
//
// Tally ke ledger master me jo hai (address lines, state, pincode, GSTIN) wo
// Tally se aata hai. Jo wahan nahi hai (aksar city, aur kabhi GSTIN bhi) wo
// Rajiv ek baar yahan likh deta hai - ek party ke liye ek baar, har bill ke
// liye nahi. Dono jagah ka source screen par alag dikhta hai.

package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type PartyInfo struct {
	Name      string `json:"name,omitempty"`
	Address   string `json:"address,omitempty"`
	City      string `json:"city,omitempty"`
	State     string `json:"state,omitempty"`
	Pincode   string `json:"pincode,omitempty"`
	GSTIN     string `json:"gstin,omitempty"`
	StateCode string `json:"state_code,omitempty"`
	Broker    string `json:"broker,omitempty"`
	Phone     string `json:"phone,omitempty"`
	Contact   string `json:"contact,omitempty"`
	Email     string `json:"email,omitempty"`
	At        string `json:"at,omitempty"`
}

var PARTY_INFO = map[string]PartyInfo{}
var PARTY_INFO_NOTE string

func partyInfoPath() string { return filepath.Join(privateDir(), "party-info.json") }

func loadPartyInfo() {
	PARTY_INFO = map[string]PartyInfo{}
	b, err := os.ReadFile(partyInfoPath())
	if err != nil {
		return
	}
	var raw map[string]PartyInfo
	if err := json.Unmarshal(b, &raw); err != nil {
		PARTY_INFO_NOTE = "party-info.json could not be read: " + err.Error()
		return
	}
	for k, v := range raw {
		PARTY_INFO[strings.ToLower(strings.TrimSpace(k))] = v
	}
}

func savePartyInfo() error {
	if err := os.MkdirAll(privateDir(), 0755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(PARTY_INFO, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(partyInfoPath(), b, 0600)
}

func partyInfoFor(name string) PartyInfo { return PARTY_INFO[strings.ToLower(strings.TrimSpace(name))] }

// stateCodeOf: GSTIN ke pehle do ankh hi state code hote hain. Ye Tally se
// aaya hua nahi, isliye screen par "from GSTIN" likha jaata hai.
func stateCodeOf(gstin string) string {
	g := strings.TrimSpace(gstin)
	if len(g) >= 2 && g[0] >= '0' && g[0] <= '9' && g[1] >= '0' && g[1] <= '9' {
		return g[:2]
	}
	return ""
}

// mergePartyPlace: Tally ka data aur Rajiv ka likha hua ek saath, aur har
// field ke saath uska source - "tally", "you" ya "gstin".
func mergePartyPlace(name string, t PartyPlace) PartyPlace {
	ov := partyInfoFor(name)
	out := PartyPlace{}
	out.Src = map[string]string{}
	set := func(dst *string, key, tallyVal, typedVal, tallySrc string) {
		if v := strings.TrimSpace(typedVal); v != "" {
			*dst = v
			out.Src[key] = "you"
			return
		}
		if v := strings.TrimSpace(tallyVal); v != "" {
			*dst = v
			out.Src[key] = tallySrc
		}
	}
	set(&out.Address, "address", t.Address, ov.Address, "tally")
	set(&out.City, "city", t.City, ov.City, "tally")
	set(&out.State, "state", t.State, ov.State, "tally")
	set(&out.Pincode, "pincode", t.Pincode, ov.Pincode, "tally")
	set(&out.GSTIN, "gstin", t.GSTIN, ov.GSTIN, "tally")
	set(&out.Broker, "broker", t.Broker, ov.Broker, "tally")
	set(&out.StateCode, "state_code", t.StateCode, ov.StateCode, "tally")
	// 1.404: sampark bhi usi niyam se - likha hua pehle, phir Tally ka.
	set(&out.Phone, "phone", t.Phone, ov.Phone, "tally")
	set(&out.Contact, "contact", t.Contact, ov.Contact, "tally")
	set(&out.Email, "email", t.Email, ov.Email, "tally")
	if out.StateCode == "" {
		if sc := stateCodeOf(out.GSTIN); sc != "" {
			out.StateCode = sc
			out.Src["state_code"] = "gstin"
		}
	}
	return out
}

// partyInfoHandler: GET ?name= - ek party ka mila-jula pata. POST - jo Rajiv
// likhta hai wo yaad rehta hai. Khaali string bhejne par wo field hatti hai.
func partyInfoHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		name := strings.TrimSpace(r.URL.Query().Get("name"))
		if name == "" {
			writeJSON(w, map[string]interface{}{"ok": false, "error": "Party ka naam chahiye."})
			return
		}
		pp := mergePartyPlace(name, PartyPlace{})
		writeJSON(w, map[string]interface{}{"ok": true, "party": name, "info": pp, "note": PARTY_INFO_NOTE})
	case "POST":
		var in map[string]interface{}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in); err != nil {
			writeJSON(w, map[string]interface{}{"ok": false, "error": "Could not read that."})
			return
		}
		name := strings.TrimSpace(str(in["name"]))
		if name == "" {
			writeJSON(w, map[string]interface{}{"ok": false, "error": "Party ka naam chahiye."})
			return
		}
		k := strings.ToLower(name)
		cur := PARTY_INFO[k]
		touched := false
		take := func(dst *string, key string) {
			if v, ok := in[key]; ok {
				*dst = strings.TrimSpace(str(v))
				touched = true
			}
		}
		take(&cur.Address, "address")
		take(&cur.City, "city")
		take(&cur.State, "state")
		take(&cur.Pincode, "pincode")
		take(&cur.GSTIN, "gstin")
		take(&cur.StateCode, "state_code")
		take(&cur.Broker, "broker")
		take(&cur.Phone, "phone")
		take(&cur.Contact, "contact")
		take(&cur.Email, "email")
		if touched {
			cur.At = time.Now().Format("2006-01-02 15:04")
			cur.Name = name
		}
		empty := cur.Address == "" && cur.City == "" && cur.State == "" && cur.Pincode == "" &&
			cur.GSTIN == "" && cur.StateCode == "" && cur.Broker == "" &&
			cur.Phone == "" && cur.Contact == "" && cur.Email == ""
		if empty {
			delete(PARTY_INFO, k)
		} else {
			PARTY_INFO[k] = cur
		}
		if err := savePartyInfo(); err != nil {
			writeJSON(w, map[string]interface{}{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, map[string]interface{}{"ok": true, "party": name, "info": mergePartyPlace(name, PartyPlace{}),
			"file": partyInfoPath()})
	default:
		writeJSON(w, map[string]interface{}{"ok": false, "error": "GET or POST."})
	}
}

// mergedPartyPlace: poore payload ke liye - har party ka mila-jula pata, aur
// wo parties bhi jo Tally ke ledger master me nahi aayin par Rajiv ne ek baar
// likh di hain.
// PARTY_PLACE_ALL: aakhri baar bane poore payload ka pata-sarta. Print page
// aur phone invoice isi se bharte hain - do jagah do figure nahi.
var PARTY_PLACE_ALL = map[string]PartyPlace{}

func mergedPartyPlace(tally map[string]PartyPlace) map[string]PartyPlace {
	loadPartyInfo()
	out := map[string]PartyPlace{}
	for name, pp := range tally {
		out[name] = mergePartyPlace(name, pp)
	}
	for k, ov := range PARTY_INFO {
		hit := ""
		for name := range out {
			if strings.ToLower(strings.TrimSpace(name)) == k {
				hit = name
				break
			}
		}
		if hit != "" {
			continue
		}
		nm := strings.TrimSpace(ov.Name)
		if nm == "" {
			nm = k
		}
		out[nm] = mergePartyPlace(nm, PartyPlace{})
	}
	PARTY_PLACE_ALL = out
	return out
}
