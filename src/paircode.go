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
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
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
// 1.455 (owner's list, item 7): chaabi ab PBKDF2-SHA256 se - 1,20,000 chakkar,
// har entry ka apna namak (salt). Purani entry (bina "v2:" wali) waisi hi
// khulti hai, isliye kuch bhi dobara bhejna nahi padta.
const entryPBKDF2Iter = 120000
const entryV2Prefix = "v2:"

func entryKeyV2(secret, salt []byte) []byte {
	key, err := pbkdf2.Key(sha256.New, string(secret), salt, entryPBKDF2Iter, 32)
	if err != nil {
		return nil
	}
	return key
}

// decryptPairBlobV2: "v2:<salt b64url>:<nonce+ct b64>"
func decryptPairBlobV2(rest string) ([]byte, error) {
	parts := strings.SplitN(rest, ":", 2)
	if len(parts) != 2 {
		return nil, fmt.Errorf("the locked envelope is not readable")
	}
	salt, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil || len(salt) < 8 {
		return nil, fmt.Errorf("the locked envelope has no salt")
	}
	raw, err := base64.StdEncoding.DecodeString(parts[1])
	if err != nil || len(raw) < 12+16 {
		return nil, fmt.Errorf("the locked envelope is not readable as a locked envelope")
	}
	type cand struct {
		secret []byte
		code   string
	}
	var cands []cand
	if k := syncKeyBytes(); len(k) == 32 {
		cands = append(cands, cand{secret: k})
	}
	for _, code := range pairCodeCandidates() {
		cands = append(cands, cand{secret: []byte(code), code: code})
	}
	for _, c := range cands {
		key := entryKeyV2(c.secret, salt)
		if len(key) != 32 {
			continue
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			continue
		}
		g, err := cipher.NewGCM(block)
		if err != nil {
			continue
		}
		if plain, err := g.Open(nil, raw[:12], raw[12:], nil); err == nil {
			if c.code != "" {
				rememberPairCode(c.code)
			}
			return plain, nil
		}
	}
	return nil, fmt.Errorf("this entry was locked with a code this PC has not held - pair the phone again once")
}

func decryptPairBlob(b64 string) ([]byte, error) {
	/* 1.455: naye lifafe par "v2:" likha hota hai - PBKDF2 + namak. Purane
	   lifafe (sirf base64) neeche wale purane raaste se khulte hain. */
	if blob := strings.TrimSpace(b64); strings.HasPrefix(blob, entryV2Prefix) {
		return decryptPairBlobV2(strings.TrimPrefix(blob, entryV2Prefix))
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return nil, fmt.Errorf("the entry is not readable as a locked envelope")
	}
	if len(raw) < 12+16 {
		return nil, fmt.Errorf("the locked envelope is too short")
	}
	// 1.333: entry kis code se band hui thi, ye PC ko pata nahi hota. To wo har
	// apna jaana-maana code aazmaata hai: apna abhi ka code, PC par dikhaya gaya
	// 4 ank ka code, aur wo codes jo pehle kisi entry ko khol chuke. Jo chale,
	// wahi aage ke liye yaad rakh liya jaata hai.
	// 1.356: naya tareeqa - entry PC ki apni sync key se band hoti hai, jo phone
	// ne ek baar pairing par li thi. Code ab sirf pairing ka hai, taala nahi.
	if k := syncKeyBytes(); len(k) == 32 {
		if block, err := aes.NewCipher(k); err == nil {
			if g, err := cipher.NewGCM(block); err == nil {
				if plain, err := g.Open(nil, raw[:12], raw[12:], nil); err == nil {
					return plain, nil
				}
			}
		}
	}
	// purani entries (code se band) ab bhi khulti hain
	for _, code := range pairCodeCandidates() {
		block, err := aes.NewCipher(pairKeyFromCode(code))
		if err != nil {
			continue
		}
		g, err := cipher.NewGCM(block)
		if err != nil {
			continue
		}
		plain, err := g.Open(nil, raw[:12], raw[12:], nil)
		if err == nil {
			rememberPairCode(code)
			return plain, nil
		}
	}
	return nil, fmt.Errorf("this entry was locked with a code this PC has not held - pair the phone again once")
}

// pairCodeCandidates: wo codes jo PC aazma sakta hai - bina kisi se poochhe.
func pairCodeCandidates() []string {
	out := []string{}
	seen := map[string]bool{}
	add := func(c string) {
		c = strings.ToUpper(strings.Join(strings.Fields(c), ""))
		if c == "" || seen[c] {
			return
		}
		seen[c] = true
		out = append(out, c)
	}
	add(pairCode())
	st.mu.Lock()
	add(st.settings.PairCode)
	for _, c := range st.settings.PairCodes {
		add(c)
	}
	st.mu.Unlock()
	return out
}

// rememberPairCode: jo code kisi entry ko khol chuka, use settings me yaad rakho.
func rememberPairCode(code string) {
	code = strings.ToUpper(strings.Join(strings.Fields(code), ""))
	if code == "" {
		return
	}
	st.mu.Lock()
	for _, c := range st.settings.PairCodes {
		if strings.EqualFold(c, code) {
			st.mu.Unlock()
			return
		}
	}
	next := st.settings
	next.PairCodes = append(append([]string{}, next.PairCodes...), code)
	if len(next.PairCodes) > 6 {
		next.PairCodes = next.PairCodes[len(next.PairCodes)-6:]
	}
	contents, err := json.MarshalIndent(next, "", "  ")
	if err == nil {
		err = writeFileAtomic(settingsPath(), contents)
	}
	if err == nil {
		st.settings = next
	}
	st.mu.Unlock()
}

// pairCodeHandler: phone par likhne ke liye code. Sirf isi PC par dikhta hai.
// pairGateOK: pairing ka code (aur naya code) sirf is PC se. 1.351/1.352 ka
// niyam wahi hai - koi doosri website, ya bina Origin wala anjaan caller, in
// routes se code nahi le sakta.
func pairGateOK(r *http.Request) bool {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return true
	}
	sameOrigin := false
	for _, h := range []string{r.Header.Get("Origin"), r.Header.Get("Referer")} {
		if h == "" {
			continue
		}
		if u, err := url.Parse(h); err == nil && strings.EqualFold(u.Host, r.Host) {
			sameOrigin = true
		}
	}
	if sameOrigin {
		return true
	}
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 8<<10))
	return phoneSigned(r, raw)
}

func pairCodeHandler(w http.ResponseWriter, r *http.Request) {
	if !pairGateOK(r) {
		http.Error(w, "This code is shown on the PC only.", http.StatusForbidden)
		return
	}
	if r.Method == "OPTIONS" {
		return
	}
	// 1.363: jo code screen par dikhta hai wahi phone par chalta hai.
	// Pehle yahan pairCode() jaata tha - SyncKey se bana 10 akshar ka nishaan -
	// jabki /api/phone/key settings.PairCode se milaata hai (8 akshar, chhote
	// akshar). Yaani jo code Rajiv screen par padhta tha, usse phone judta hi
	// nahi tha: 403 "wrong code". Ab dono ek hi hain.
	writeJSON(w, map[string]interface{}{
		"code": phoneCode(),
		/* 1.455: phone ko PC ka build batao. Naya lifafa (PBKDF2) tabhi banega
		   jab PC use padh sakta ho - warna purana phone naye PC par theek, par
		   naya phone purane PC par atak jaata. */
		"build": AppVersion,
		"note":  "Type this code on the phone once. After that the phone locks every entry with it and this PC opens them by itself.",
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
		// 1.383: phone ka bill total aur "to" ledger bhi saath aate hain,
		// warna PC par entry adhoori dikhti thi.
		BillTotal: num("bill_total"), ToLedger: str("to_ledger"),
		// 1.384: the invoice draft the new phone form sends.
		Mode: str("mode"), PartyGSTIN: str("party_gstin"),
		SupplierInvNo: str("supplier_inv_no"), SupplierInvDate: str("supplier_inv_date"),
		Godown: str("godown"), GSTAmount: num("gst_amount"), NetAmount: num("net_amount"),
	}
	// 1.384: buyer / despatch / e-way / order blocks, agar phone ne bheje hain.
	blk := func(k string) map[string]interface{} {
		if v, ok := m[k]; ok && v != nil {
			if mm, ok2 := v.(map[string]interface{}); ok2 {
				return mm
			}
		}
		return nil
	}
	bs := func(b map[string]interface{}, k string) string {
		if b == nil {
			return ""
		}
		if v, ok := b[k]; ok && v != nil {
			return strings.TrimSpace(fmt.Sprint(v))
		}
		return ""
	}
	if b := blk("buyer"); b != nil {
		e.Buyer = phonePartyBlock{Name: bs(b, "name"), Address: bs(b, "address"), City: bs(b, "city"),
			State: bs(b, "state"), GSTIN: bs(b, "gstin")}
	}
	if b := blk("despatch"); b != nil {
		e.Despatch = phoneDespatchBlock{DocNo: bs(b, "doc_no"), Through: bs(b, "through"),
			Destination: bs(b, "destination"), LRNo: bs(b, "lr_no")}
	}
	if b := blk("eway"); b != nil {
		e.Eway = phoneEwayBlock{No: bs(b, "no"), Date: bs(b, "date")}
	}
	if b := blk("order"); b != nil {
		e.Order = phoneOrderBlock{No: bs(b, "no"), Date: bs(b, "date")}
	}
	if b := blk("bill_ref"); b != nil {
		e.BillRef = phoneBillRefBlock{Type: bs(b, "type"), DueDate: bs(b, "due_date")}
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

// 1.238: PC apne dum par cloud dekhta hai - Tally khuli ho ya band.
// Ye teen cheezein screen par dikhti hain: aakhri baar kab dekha, kitni
// entries aayi, aur koi dikkat to nahi. Pehle screen par sirf "auto sync
// Tally khuli hone par chalta hai" tha, jisse lagta tha ki phone ki entry
// bhi Tally khuli hone par hi aayegi - jabki aisa nahi hai.
var rxRecvMu sync.Mutex
var rxRecvLast time.Time
var rxRecvErr string
var rxRecvTook int

// 1.316: ek entry cloud me hai par ye PC use khol nahi paaya (doosra code) -
// pehle ye sirf sync log me jaata tha aur screen "kuch naya nahi" dikhati thi.
// Ab ginti, wajah aur waqt screen tak aate hain.
var rxUnopenedCount int
var rxUnopenedReason string
var rxUnopenedAt string

// 1.317: aakhri look me cloud me kitne documents dekhe gaye - isse pata
// chalta hai ki list khaali thi ya window chhoti.
var rxSeenDocs int

func rxSeenSet(n int) {
	rxRecvMu.Lock()
	rxSeenDocs = n
	rxRecvMu.Unlock()
}

func rxSeenSnap() int {
	rxRecvMu.Lock()
	defer rxRecvMu.Unlock()
	return rxSeenDocs
}

func rxUnopenedReset() {
	rxRecvMu.Lock()
	rxUnopenedCount = 0
	rxUnopenedReason = ""
	rxUnopenedAt = ""
	rxRecvMu.Unlock()
}

func rxUnopenedAdd(reason string) {
	rxRecvMu.Lock()
	rxUnopenedCount++
	rxUnopenedReason = reason
	rxUnopenedAt = time.Now().Format("02 Jan, 15:04")
	rxRecvMu.Unlock()
}

func rxUnopenedSnap() (int, string, string) {
	rxRecvMu.Lock()
	defer rxRecvMu.Unlock()
	return rxUnopenedCount, rxUnopenedReason, rxUnopenedAt
}

const rxRecvEverySecs = 30

func rxRecvSet(err error, took int) {
	rxRecvMu.Lock()
	rxRecvLast = time.Now()
	rxRecvTook = took
	if err != nil {
		rxRecvErr = err.Error()
	} else {
		rxRecvErr = ""
	}
	rxRecvMu.Unlock()
}

func rxRecvSnap() (string, string, int) {
	rxRecvMu.Lock()
	defer rxRecvMu.Unlock()
	last := ""
	if !rxRecvLast.IsZero() {
		last = rxRecvLast.Format("02 Jan, 15:04")
	}
	return last, rxRecvErr, rxRecvTook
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
				rxRecvMu.Lock()
				rxRecvLast = time.Now()
				rxRecvErr = ""
				rxRecvTook = 0
				rxRecvMu.Unlock()
				return
			}
			n, err := fbPullEntries()
			rxRecvSet(err, n)
			if err == nil && n > 0 {
				logSync("Cloud inbox: " + itoa(n) + " locked entries opened on this PC")
			}
		}()
	}
}

// pairCheck: cloud me code ki jagah yahi jaata hai - code ka ek nishaan.
// Isse code wapas nahi banta, isliye document padhne wala kuch khol nahi sakta.
func pairCheck(code string) string {
	norm := strings.ToUpper(strings.Join(strings.Fields(code), ""))
	h := sha256.Sum256([]byte("munimji-pair-check|" + norm))
	return hex.EncodeToString(h[:])
}

// phoneNewCodeHandler: PC par "New code" - naya 12 akshar ka code, aur us naye
// code ke liye chabi ka ek baar wala darwaza dobara khul jaata hai.
// 1.450 (owner's list, item 5).
func phoneNewCodeHandler(w http.ResponseWriter, r *http.Request) {
	if !pairGateOK(r) {
		http.Error(w, "This button works on the PC only.", http.StatusForbidden)
		return
	}
	if r.Method != "POST" {
		w.WriteHeader(http.StatusMethodNotAllowed)
		writeJSON(w, map[string]interface{}{"error": "POST only"})
		return
	}
	fresh := genPairCode()
	if fresh == "" {
		w.WriteHeader(http.StatusInternalServerError)
		writeJSON(w, map[string]interface{}{"error": "A new code could not be made. Try again."})
		return
	}
	st.mu.Lock()
	st.settings.PairCode = fresh
	st.settings.KeyIssuedFor = ""
	cur := st.settings
	st.mu.Unlock()
	saveSettingsFile(cur)
	writeJSON(w, map[string]interface{}{
		"code": fresh,
		"note": "New code. Type it on the phone once - after that this code stops handing out the key.",
	})
}
