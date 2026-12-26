//go:build !console

package main

// phonesync.go - phone ke entries seedha PC tak, wahi WiFi par.
//
// Pehle: phone par entry banti thi, file banti thi, wo file haath se PC ke
// folder me daalni padti thi, phir PC par load karni padti thi. Teen step,
// aur teeno bhool sakte the.
//
// Ab: phone entry ko lock karke seedha is PC ko de deta hai. PC use apne
// shabdon me rakhta hai (jo phone par likha gaya wahi) aur "Phone entries"
// screen par dikhata hai. Tally me entry ab bhi wahi daalta hai, haath se.
//
// Chabi (key): pairing ke waqt PC ek 32-byte chabi banata hai aur phone ko
// de deta hai. Wo chabi do kaam karti hai:
//   - phone par rakhi entries ko lock karti hai
//   - har upload par signature lagati hai, taaki WiFi par koi doosra
//     aadmi apni entry PC me na daal sake
// 4 ank ka pairing code chabi nahi hai: 10,000 koshish me khul jaata.

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const phoneInboxFile = "phone-inbox.json"

// ---------- chabi ----------

// phoneSyncKey: pairing ki asli chabi. Pehli baar mangne par banti hai.
func phoneSyncKey() string {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.settings.SyncKey == "" {
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			return ""
		}
		st.settings.SyncKey = base64.StdEncoding.EncodeToString(b)
		saveSettingsFile(st.settings)
	}
	return st.settings.SyncKey
}

func syncSubkey(key []byte, purpose string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte("hisab-sync-v1/" + purpose))
	return m.Sum(nil)
}

func syncKeyBytes() []byte {
	k, err := base64.StdEncoding.DecodeString(phoneSyncKey())
	if err != nil {
		return nil
	}
	return k
}

// ---------- envelope ----------

type syncEnvelope struct {
	Magic     string `json:"hisab_sync"`
	V         int    `json:"v"`
	ID        string `json:"id"`
	From      string `json:"from"`
	CreatedAt string `json:"created_at"`
	IV        string `json:"iv"`
	CT        string `json:"ct"`
	Mac       string `json:"mac"`
}

func openSyncEnvelope(key []byte, e syncEnvelope) ([]byte, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("this PC has no phone key yet")
	}
	iv, err := base64.StdEncoding.DecodeString(e.IV)
	if err != nil || len(iv) != 12 {
		return nil, fmt.Errorf("bad envelope")
	}
	ct, err := base64.StdEncoding.DecodeString(e.CT)
	if err != nil || len(ct) == 0 {
		return nil, fmt.Errorf("bad envelope")
	}
	mac := hmac.New(sha256.New, syncSubkey(key, "mac"))
	mac.Write([]byte(e.ID))
	mac.Write(iv)
	mac.Write(ct)
	want, err := hex.DecodeString(e.Mac)
	if err != nil || !hmac.Equal(mac.Sum(nil), want) {
		return nil, fmt.Errorf("this entry is not signed by this phone")
	}
	blk, err := aes.NewCipher(syncSubkey(key, "entry"))
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, err
	}
	pt, err := g.Open(nil, iv, ct, []byte(e.ID))
	if err != nil {
		return nil, fmt.Errorf("the entry could not be opened")
	}
	return pt, nil
}

// verifySyncSig: POST par laga signature. method+path+ts+body.
func verifySyncSig(key []byte, ts int64, body []byte, sigHex string) error {
	if len(key) != 32 {
		return fmt.Errorf("no key")
	}
	now := time.Now().Unix()
	if ts < now-600 || ts > now+600 {
		return fmt.Errorf("this request is too old")
	}
	mac := hmac.New(sha256.New, syncSubkey(key, "http"))
	mac.Write([]byte("POST\n/api/phone/entry\n" + strconv.FormatInt(ts, 10) + "\n"))
	mac.Write(body)
	want, err := hex.DecodeString(sigHex)
	if err != nil || !hmac.Equal(mac.Sum(nil), want) {
		return fmt.Errorf("signature does not match")
	}
	return nil
}

func parseAuthHeader(h string) (int64, string, bool) {
	ts, sig := int64(0), ""
	for _, part := range strings.Split(h, ";") {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, "ts=") {
			ts, _ = strconv.ParseInt(strings.TrimPrefix(part, "ts="), 10, 64)
		}
		if strings.HasPrefix(part, "sig=") {
			sig = strings.TrimPrefix(part, "sig=")
		}
	}
	return ts, sig, ts > 0 && sig != ""
}

// ---------- phone ki entry, jaisi phone par likhi gayi ----------

type phoneLine struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// phoneEdit: ek field ka badlaav - pehle kya tha, ab kya hai, kab.
type phoneEdit struct {
	Field string `json:"field"`
	From  string `json:"from"`
	To    string `json:"to"`
	At    string `json:"at"`
}

type phoneEntry struct {
	ID         string      `json:"id"`
	From       string      `json:"from"`
	TypedBy    string      `json:"typed_by"`
	TypedAt    string      `json:"typed_at"`
	ReceivedAt string      `json:"received_at"`
	How        string      `json:"how"` // wifi | drive
	Type       string      `json:"type"`
	TypeKey    string      `json:"type_key"`
	Date       string      `json:"date"`
	Party      string      `json:"party"`
	Amount     float64     `json:"amount"`
	Narration  string      `json:"narration"`
	Lines      []phoneLine `json:"lines"`
	Done       bool        `json:"done"`
	DoneAt     string      `json:"done_at"`
	// 1.95: kahan se aayi (phone/scan_photo/scan_pdf/csv/excel), kis device se,
	// aur owner ne kya kiya - reject ka kaaran bhi, jo phone par dikhta hai.
	Device     string `json:"device,omitempty"`
	Source     string `json:"source,omitempty"`
	Status     string `json:"status,omitempty"` // "" = pending, "rejected", "written"
	ReviewNote string `json:"review_note,omitempty"`
	ReviewedAt string `json:"reviewed_at,omitempty"`
	EditedAt   string `json:"edited_at,omitempty"`
	// 1.95: cloud se aayi entry ka document - rad karne par kaaran wahin wapas
	// likha jaata hai, taaki phone par dikhe.
	CloudDoc string `json:"cloud_doc,omitempty"`
	// 1.50: Tally me likh diya gaya voucher (button ya automatic).
	WrittenVoucher     string `json:"written_voucher"`
	WrittenAt          string `json:"written_at"`
	WriteStatus        string `json:"write_status,omitempty"`
	WriteDebit         string `json:"write_debit,omitempty"`
	WriteCredit        string `json:"write_credit,omitempty"`
	WriteRef           string `json:"write_ref,omitempty"`
	WriteCompany       string `json:"write_company,omitempty"`
	WriteTestCandidate bool   `json:"write_test_candidate,omitempty"`
	// 1.184: phone par party ke khule bill chune gaye - Tally ke apne bill-wise
	// data se, aur jo hissa kisi bill par nahi laga woh on-account.
	Bills []phoneBill `json:"bills,omitempty"`
	// 1.256: PC par badla gaya - phone ne kya bheja tha, ab kya hai, aur kab
	// badla. Purani value bhi rehti hai, sirf nayi nahi.
	EditedOnPC    bool `json:"edited_on_pc,omitempty"`
	EditedOnPhone bool `json:"edited_on_phone,omitempty"`
	// 1.256: PC par list se hataya gaya, Tally ko chhue bina. Ye nishaan entry
	// ke saath hi rehta hai (id se juda), isliye agla sync use wapas "waiting"
	// nahi bana sakta - phone dobara wahi id bhejta hai, aur wo pehle se hai.
	RemovedOnPC bool   `json:"removed_on_pc,omitempty"`
	RemovedAtPC string `json:"removed_at_pc,omitempty"`
	// 1.258: phone se hataya gaya. Dono taraf ek hi sach: jo baad me hua wahi
	// chalta hai, aur row batati hai kis taraf se aaya.
	RemovedOnPhone bool              `json:"removed_on_phone,omitempty"`
	RemovedAtPhone string            `json:"removed_at_phone,omitempty"`
	EditOrigin     map[string]string `json:"edit_origin,omitempty"`
	Edits          []phoneEdit       `json:"edits,omitempty"`
	BillTotal      float64           `json:"bill_total,omitempty"`
	OnAccount      float64           `json:"on_account,omitempty"`
	// 1.186: cash ya bank (ledger Tally ka), instrument aur uska number.
	Through    string `json:"through,omitempty"`
	BankLedger string `json:"bank_ledger,omitempty"`
	// 1.347: entry kis statement se aayi, uska bank - jaise "Kotak Mahindra Bank".
	// Jab Tally me theek ek ledger mile to BankLedger khud bhar jaata hai; do ya
	// zyada mile to yahi naam screen par dikhta hai, taaki poora list na dekhna pade.
	BankHint       string `json:"bank_hint,omitempty"`
	Instrument     string `json:"instrument,omitempty"`
	InstrumentRef  string `json:"instrument_ref,omitempty"`
	InstrumentDate string `json:"instrument_date,omitempty"`
	// 1.300: the second account on a Contra or a Journal. The phone has always
	// sent this as to_ledger; this struct was dropping it on receipt, so the
	// second side of a Contra or Journal never reached the PC at all.
	ToLedger string `json:"to_ledger,omitempty"`
	// 1.384: the sales/purchase invoice draft. Mode, the party's GSTIN, the
	// supplier's own bill on a purchase, and the four sections the phone can
	// fill in. Every field is optional: an entry made before this build simply
	// has none of them.
	Mode            string  `json:"mode,omitempty"`
	PartyGSTIN      string  `json:"party_gstin,omitempty"`
	SupplierInvNo   string  `json:"supplier_inv_no,omitempty"`
	SupplierInvDate string  `json:"supplier_inv_date,omitempty"`
	Godown          string  `json:"godown,omitempty"`
	GSTAmount       float64 `json:"gst_amount,omitempty"`
	NetAmount       float64 `json:"net_amount,omitempty"`
	// 1.384: the invoice itself - the phone has always sent these, the PC was
	// dropping them and showing only the label/value lines.
	Form       string               `json:"form,omitempty"`
	BillNo     string               `json:"bill_no,omitempty"`
	MainLedger string               `json:"ledger,omitempty"`
	Items      []phoneInvoiceItem   `json:"items,omitempty"`
	Charges    []phoneInvoiceCharge `json:"charges,omitempty"`
	RoundOff   float64              `json:"round_off,omitempty"`
	Buyer      phonePartyBlock      `json:"buyer,omitempty"`
	Despatch   phoneDespatchBlock   `json:"despatch,omitempty"`
	Eway       phoneEwayBlock       `json:"eway,omitempty"`
	Order      phoneOrderBlock      `json:"order,omitempty"`
	BillRef    phoneBillRefBlock    `json:"bill_ref,omitempty"`
}

// 1.384: one line of the phone's invoice, and one tax/charge line.
type phoneInvoiceItem struct {
	Item   string  `json:"item"`
	Qty    string  `json:"qty,omitempty"`
	Unit   string  `json:"unit,omitempty"`
	Rate   string  `json:"rate,omitempty"`
	Amount float64 `json:"amount,omitempty"`
	Bags   string  `json:"bags,omitempty"`
	GSTPct string  `json:"gst_pct,omitempty"`
}

type phoneInvoiceCharge struct {
	Ledger string  `json:"ledger"`
	Pct    string  `json:"pct,omitempty"`
	Amount float64 `json:"amount,omitempty"`
}

// 1.384: the small blocks the phone's invoice form can fill in.
type phonePartyBlock struct {
	Name    string `json:"name,omitempty"`
	Address string `json:"address,omitempty"`
	City    string `json:"city,omitempty"`
	State   string `json:"state,omitempty"`
	GSTIN   string `json:"gstin,omitempty"`
}

type phoneDespatchBlock struct {
	DocNo       string `json:"doc_no,omitempty"`
	Through     string `json:"through,omitempty"`
	Destination string `json:"destination,omitempty"`
	LRNo        string `json:"lr_no,omitempty"`
}

type phoneEwayBlock struct {
	No   string `json:"no,omitempty"`
	Date string `json:"date,omitempty"`
}

type phoneOrderBlock struct {
	No   string `json:"no,omitempty"`
	Date string `json:"date,omitempty"`
}

type phoneBillRefBlock struct {
	Type    string `json:"type,omitempty"`
	DueDate string `json:"due_date,omitempty"`
}

// phoneBill: ek bill jo phone ne chuna. Naam Tally ka hi hota hai.
type phoneBill struct {
	Bill   string  `json:"bill"`
	Amount float64 `json:"amount"`
	Date   string  `json:"date,omitempty"`
	// 1.303: which kind of bill this is, as the owner chose it on the phone:
	// Agst Ref (against this bill), New Ref, Advance, On Account. Empty means
	// the phone did not say, and the XML then sends it as Agst Ref.
	Type string `json:"type,omitempty"`
}

type phoneInbox struct {
	Entries []phoneEntry `json:"entries"`
	// Wrong-code koshish: phone ka code koi guess kar raha hai to PC par dikhe.
	WrongTries int    `json:"wrong_tries"`
	WrongFrom  string `json:"wrong_from"`
	WrongAt    string `json:"wrong_at"`
}

var phoneInboxMu sync.Mutex

func nowStamp() string { return time.Now().Format("2 Jan 2006, 3:04 pm") }

func phoneInboxPath() string { return filepath.Join(privateDir(), phoneInboxFile) }

func loadPhoneInbox() phoneInbox {
	phoneInboxMu.Lock()
	defer phoneInboxMu.Unlock()
	return loadPhoneInboxLocked()
}

func loadPhoneInboxLocked() phoneInbox {
	var in phoneInbox
	raw, err := os.ReadFile(phoneInboxPath())
	if err == nil {
		json.Unmarshal(raw, &in)
	}
	if in.Entries == nil {
		in.Entries = []phoneEntry{}
	}
	return in
}

func savePhoneInbox(in phoneInbox) error {
	os.MkdirAll(privateDir(), 0755)
	raw, err := json.MarshalIndent(in, "", "  ")
	if err != nil {
		return err
	}
	tmp := phoneInboxPath() + ".tmp"
	if err := os.WriteFile(tmp, raw, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, phoneInboxPath())
}

// addPhoneEntry: ek hi entry do baar na aaye. Naya hai to true.
// entrySameID: ek hi entry ke do naam. WiFi par "a1b2c3", cloud par
// "fb-a1b2c3" - pehle ye do alag rows ban jaate the, aur cloud ki edit WiFi
// wali row par kabhi nahi pahunchti thi.
func entrySameID(a, b string) bool {
	return strings.TrimPrefix(strings.TrimSpace(a), "fb-") == strings.TrimPrefix(strings.TrimSpace(b), "fb-")
}

// entryFinished: Tally ja chuki, ya band ho chuki. Sirf aisi entry hi kabhi
// 500 ki hadd se bahar hoti hai.
func entryFinished(e phoneEntry) bool {
	return e.Done || strings.TrimSpace(e.WrittenVoucher) != "" || strings.TrimSpace(e.WrittenAt) != "" ||
		e.RemovedOnPC || e.RemovedOnPhone
}

func addPhoneEntry(e phoneEntry) (bool, error) {
	phoneInboxMu.Lock()
	defer phoneInboxMu.Unlock()
	in := loadPhoneInboxLocked()
	for _, old := range in.Entries {
		if old.ID == e.ID || entrySameID(old.ID, e.ID) {
			return false, nil
		}
	}
	in.Entries = append(in.Entries, e)
	// 1.351: hadd par pehle sabse purani entry girti thi - chahe wo Tally me
	// gayi hi na ho. Ab sirf wo entry jaati hai jo ho chuki hai; jo likhne
	// baaki hai wo kabhi nahi girti, chahe list 500 se lambi ho jaye.
	if len(in.Entries) > 500 {
		over := len(in.Entries) - 500
		out := make([]phoneEntry, 0, len(in.Entries))
		for _, x := range in.Entries {
			if over > 0 && entryFinished(x) {
				over--
				continue
			}
			out = append(out, x)
		}
		in.Entries = out
	}
	return true, savePhoneInbox(in)
}

// removalSide: entry kis taraf se hati, aur kab. Dono taraf hatayi gayi ho to
// baad wali jeetati hai - jo baad me jaan-boojh kar kiya gaya, wahi aakhri
// faisla hai.
func removalSide(e phoneEntry) (side, when string) {
	if e.RemovedOnPC && e.RemovedOnPhone {
		if e.RemovedAtPhone > e.RemovedAtPC {
			return "phone", e.RemovedAtPhone
		}
		return "pc", e.RemovedAtPC
	}
	if e.RemovedOnPhone {
		return "phone", e.RemovedAtPhone
	}
	if e.RemovedOnPC {
		return "pc", e.RemovedAtPC
	}
	return "", ""
}

// ---------- 1.315: report ka haal, chhote badge me ----------

// rxRowState: ek entry ka haal teen hisson me - poora vakya (state), chhota
// badge (badge), aur kya wo ho chuki hai (finished). Screen badge dikhati hai,
// poora vakya row ke title me rehta hai.
type rxStateWords struct {
	state    string
	badge    string
	finished bool
	note     string
}

func rxRowState(e phoneEntry) rxStateWords {
	if side, when := removalSide(e); side != "" {
		if side == "phone" {
			return rxStateWords{"deleted on the phone", "Deleted on phone", true,
				"Deleted on the phone on " + when + ". It was never sent to Tally."}
		}
		return rxStateWords{"deleted on this PC", "Deleted on PC", true,
			"Deleted on this PC on " + when + ". It was never sent to Tally."}
	}
	if e.WriteStatus == "written" || e.Status == "written" {
		return rxStateWords{"written", "Written to Tally", true, ""}
	}
	if e.Done {
		return rxStateWords{"typed in Tally", "Typed in Tally", true, ""}
	}
	if e.Status == "rejected" {
		return rxStateWords{"sent back", "Failed", false, e.ReviewNote}
	}
	return rxStateWords{"waiting", "Waiting", false, ""}
}

// phoneReportClearHandler: "Clear finished" - jo ho chuka hai use is PC ki
// list se sach me hata deta hai (file se), sirf dikhana band nahi karta.
// Jo baaki hai ya fail hui hai wo kabhi nahi hatti. Har hataayi entry audit
// log me likhi jaati hai, taaki baad me pata rahe kya gaya.
func phoneReportClearHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		w.WriteHeader(http.StatusMethodNotAllowed)
		writeJSON(w, map[string]interface{}{"error": "POST only"})
		return
	}
	in := loadPhoneInbox()
	phoneWriteStatus(in.Entries)
	keep := []phoneEntry{}
	kinds := map[string]int{}
	ids := []string{}
	for _, e := range in.Entries {
		st := rxRowState(e)
		if !st.finished {
			keep = append(keep, e)
			continue
		}
		kinds[st.badge]++
		ids = append(ids, e.ID)
	}
	deleted := len(ids)
	if deleted > 0 {
		in.Entries = keep
		if err := savePhoneInbox(in); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			writeJSON(w, map[string]interface{}{"ok": false, "error": "the PC could not save the list"})
			return
		}
		say("Phone entries cleared:", deleted, "finished entries removed from the list")
	}
	leftWaiting, leftFailed := 0, 0
	for _, e := range keep {
		st := rxRowState(e)
		if st.finished {
			continue
		}
		if st.badge == "Failed" {
			leftFailed++
		} else {
			leftWaiting++
		}
	}
	writeJSON(w, map[string]interface{}{
		"ok": true, "deleted": deleted, "ids": ids, "kinds": kinds,
		"left": len(keep), "left_waiting": leftWaiting, "left_failed": leftFailed,
		"at": nowStamp(),
	})
}

// ---------- wrong code ki ginti ----------

type codeTry struct {
	fails int
	first time.Time
	until time.Time
}

var (
	codeMu   sync.Mutex
	codeTrys = map[string]*codeTry{}
)

func codeAllowed(ip string) bool {
	codeMu.Lock()
	defer codeMu.Unlock()
	t := codeTrys[ip]
	if t == nil {
		return true
	}
	return time.Now().After(t.until)
}

func codeFail(ip string) {
	codeMu.Lock()
	defer codeMu.Unlock()
	t := codeTrys[ip]
	if t == nil || time.Since(t.first) > 10*time.Minute {
		t = &codeTry{first: time.Now()}
		codeTrys[ip] = t
	}
	t.fails++
	if t.fails >= 5 {
		t.until = time.Now().Add(10 * time.Minute)
		t.fails = 0
		t.first = time.Now()
	}
	// PC par dikhane ke liye
	phoneInboxMu.Lock()
	in := loadPhoneInboxLocked()
	in.WrongTries++
	in.WrongFrom = ip
	in.WrongAt = time.Now().Format("2 Jan, 3:04 pm")
	savePhoneInbox(in)
	phoneInboxMu.Unlock()
}

func codeOK(ip string) {
	codeMu.Lock()
	delete(codeTrys, ip)
	codeMu.Unlock()
}

func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// ---------- handlers ----------

func corsPost(w http.ResponseWriter, r *http.Request) {
	setCORS(w, r)
	// 1.351: khula CORS hata diya - sirf apna page (guard.go).
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Munshi-Auth, X-Munji-Lock, X-Munji-Pair")
	w.Header().Set("Access-Control-Max-Age", "600")
}

// phoneKeyHandler: pairing ke baad phone apni chabi yahan se leta hai.
// Sirf sahi code par, aur galat koshishon par darwaza band.
func phoneKeyHandler(w http.ResponseWriter, r *http.Request) {
	corsPost(w, r)
	if r.Method == "OPTIONS" {
		return
	}
	ip := remoteIP(r)
	if !codeAllowed(ip) {
		w.WriteHeader(http.StatusTooManyRequests)
		writeJSON(w, map[string]interface{}{"error": "Too many wrong codes. Wait ten minutes."})
		return
	}
	/* 1.449 (owner's list, item 5): code URL me nahi - header me aata hai,
	   taaki wo server ke logs aur browser history me na baithe. Purane
	   cached phone page ke liye query wala raasta abhi bhi chalta hai. */
	code := strings.TrimSpace(r.Header.Get("X-Munji-Pair"))
	if code == "" {
		code = strings.TrimSpace(r.URL.Query().Get("code"))
	}
	st.mu.Lock()
	want := st.settings.PairCode
	st.mu.Unlock()
	if want == "" || subtle.ConstantTimeCompare([]byte(code), []byte(want)) != 1 {
		codeFail(ip)
		w.WriteHeader(http.StatusForbidden)
		writeJSON(w, map[string]interface{}{"error": "wrong code"})
		return
	}
	/* 1.450 (owner: "chaabi sirf pehli pairing par mile"): ek code se chabi
	   ek hi baar. Dobara maangne par saaf jawab - PC par New code dabana hai. */
	st.mu.Lock()
	issued := st.settings.KeyIssuedFor
	st.mu.Unlock()
	if issued != "" && issued == want {
		w.WriteHeader(http.StatusConflict)
		writeJSON(w, map[string]interface{}{
			"error": "This code has already been used once. Press New code on the PC (Settings > Phone and cloud) and type the new code here.",
			"used":  true,
		})
		return
	}
	codeOK(ip)
	st.mu.Lock()
	st.settings.KeyIssuedFor = want
	cur := st.settings
	st.mu.Unlock()
	saveSettingsFile(cur)
	writeJSON(w, map[string]interface{}{"key": phoneSyncKey(), "app": "hisab"})
}

// phoneEntryHandler: phone ek locked entry bhejta hai. Yahan se Tally me
// kuch nahi jaata - entry sirf inbox me baithti hai, review ke liye.
func phoneEntryHandler(w http.ResponseWriter, r *http.Request) {
	corsPost(w, r)
	if r.Method == "OPTIONS" {
		return
	}
	if r.Method != "POST" {
		w.WriteHeader(http.StatusMethodNotAllowed)
		writeJSON(w, map[string]interface{}{"error": "POST only"})
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	if err != nil || len(body) == 0 {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]interface{}{"error": "empty"})
		return
	}
	key := syncKeyBytes()
	ts, sig, ok := parseAuthHeader(r.Header.Get("X-Munshi-Auth"))
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		writeJSON(w, map[string]interface{}{"error": "this phone is not paired with this PC"})
		return
	}
	if err := verifySyncSig(key, ts, body, sig); err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		writeJSON(w, map[string]interface{}{"error": err.Error()})
		return
	}
	var env syncEnvelope
	if err := json.Unmarshal(body, &env); err != nil || env.ID == "" {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]interface{}{"error": "not an entry"})
		return
	}
	plain, err := openSyncEnvelope(key, env)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]interface{}{"error": err.Error()})
		return
	}
	var p struct {
		Kind      string      `json:"kind"`
		ID        string      `json:"id"`
		TypedBy   string      `json:"typed_by"`
		TypedAt   string      `json:"typed_at"`
		Device    string      `json:"device"`
		Type      string      `json:"type"`
		TypeKey   string      `json:"type_key"`
		Date      string      `json:"date"`
		Party     string      `json:"party"`
		Amount    float64     `json:"amount"`
		Narration string      `json:"narration"`
		Lines     []phoneLine `json:"lines"`
		// 1.184: phone par party ke khule bill chune gaye.
		Bills     []phoneBill `json:"bills"`
		BillTotal float64     `json:"bill_total"`
		OnAccount float64     `json:"on_account"`
		// 1.186: paisa cash se ya bank se, aur bank ka instrument + number.
		Through        string `json:"through"`
		BankLedger     string `json:"bank_ledger"`
		Instrument     string `json:"instrument"`
		InstrumentRef  string `json:"instrument_ref"`
		InstrumentDate string `json:"instrument_date"`
		// 1.351: phone hamesha to_ledger bhejta raha, par ye decode struct use
		// gira deta tha - Contra/Journal ki doosri side PC tak pahunchti hi
		// nahi thi.
		ToLedger string `json:"to_ledger"`
	}
	if err := json.Unmarshal(plain, &p); err != nil || p.Kind != "entry" {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]interface{}{"error": "entry could not be read"})
		return
	}
	e := phoneEntry{
		ID: env.ID, From: "phone", TypedBy: p.TypedBy, TypedAt: p.TypedAt,
		Device: strings.TrimSpace(p.Device), Source: "phone", Status: "",
		ReceivedAt: nowStamp(),
		How:        "wifi", Type: p.Type, TypeKey: p.TypeKey, Date: p.Date, Party: p.Party,
		Amount: p.Amount, Narration: p.Narration, Lines: p.Lines,
		Bills: p.Bills, BillTotal: p.BillTotal, OnAccount: p.OnAccount,
		Through: p.Through, BankLedger: p.BankLedger, Instrument: p.Instrument,
		InstrumentRef: p.InstrumentRef, InstrumentDate: p.InstrumentDate,
		ToLedger: p.ToLedger,
	}
	if e.TypedAt == "" {
		e.TypedAt = env.CreatedAt
	}
	fresh, err := addPhoneEntry(e)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		writeJSON(w, map[string]interface{}{"error": "the PC could not save it"})
		return
	}
	if !fresh {
		w.WriteHeader(http.StatusConflict)
		writeJSON(w, map[string]interface{}{"ok": false, "error": "this PC already has it"})
		return
	}
	say("Phone entry received:", e.Type, e.Party)
	// Automatic raasta: switch on hai to yahin se Tally me chala jayega.
	autoWriteEntry(e)
	writeJSON(w, map[string]interface{}{"ok": true, "taken": e.ID})
}

// phoneInboxHandler: PC ki apni screen ke liye. Sirf is PC se.
func phoneInboxHandler(w http.ResponseWriter, r *http.Request) {
	// Drive wali entries pehle utha lo (agar folder laga hua hai).
	scanDriveInbox()
	// 1.95: cloud wali entries bhi - dukaan ke bahar se aayi hui.
	if n, err := fbPullEntries(); err == nil && n > 0 {
		say("Cloud inbox:", n, "entries")
	}
	in := loadPhoneInbox()
	phoneWriteStatus(in.Entries)
	open := []phoneEntry{}
	for _, e := range in.Entries {
		// 1.393: PC ya phone par Delete ki gayi entry khuli list me nahi rehti.
		// Record "Received from phone" tab (?all=1) me rehta hai.
		if side, _ := removalSide(e); side != "" {
			continue
		}
		if !e.Done || e.WriteStatus == "written" || e.WriteStatus == "unknown" {
			open = append(open, e)
		}
	}
	// 1.236: "Received from phone" tab har entry dikhata hai, hatayi hui bhi -
	// usme likha hota hai ki wo Tally me type ho chuki hai. Settings wala card
	// wahi karta rahe jo karta aaya: sirf khuli entries.
	list := open
	if r.URL.Query().Get("all") == "1" {
		list = append([]phoneEntry{}, in.Entries...)
		if len(list) > 60 {
			list = list[:60]
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].ReceivedAt > list[j].ReceivedAt })
	// 1.238: screen ko batata hai ki PC khud cloud dekh raha hai ya nahi -
	// taaki khaali list par galat wajah na likhi jaye.
	st.mu.Lock()
	cloudOn := st.settings.FBOn
	st.mu.Unlock()
	recvLast, recvErr, recvTook := rxRecvSnap()
	unCount, unReason, unAt := rxUnopenedSnap()
	seenDocs := rxSeenSnap()
	writeJSON(w, map[string]interface{}{
		"entries": list, "pending": len(open), "total": len(in.Entries),
		"wrong_tries": in.WrongTries, "wrong_from": in.WrongFrom, "wrong_at": in.WrongAt,
		"paired": phoneSyncKey() != "",
		"recv": map[string]interface{}{
			"cloud_on": cloudOn, "last": recvLast, "error": recvErr,
			"took": recvTook, "every_secs": rxRecvEverySecs,
			"unopened": unCount, "unopened_reason": unReason, "unopened_at": unAt,
			"seen": seenDocs,
		},
	})
}

// phoneReportHandler: 1.244 - phone se aayi entries ka report. Jo file me
// pada hai wahi padha jaata hai (koi yaad rakha summary nahi), tareekh ke
// hisaab se chhaanta jaata hai, aur har row par uska haal.
func phoneReportHandler(w http.ResponseWriter, r *http.Request) {
	from := strings.ReplaceAll(strings.TrimSpace(r.URL.Query().Get("from")), "-", "")
	to := strings.ReplaceAll(strings.TrimSpace(r.URL.Query().Get("to")), "-", "")
	in := loadPhoneInbox()
	// 1.245: likha hua haal wahi jagah se aata hai jahan se list ko aata hai -
	// write journal. Pehle report seedha file padhta tha, isliye jo row list me
	// "Written into Tally" thi wo report me "waiting" dikhti thi.
	phoneWriteStatus(in.Entries)
	type row struct {
		ID         string  `json:"id"`
		Date       string  `json:"date"`
		Type       string  `json:"type"`
		Party      string  `json:"party"`
		Amount     float64 `json:"amount"`
		State      string  `json:"state"`
		Badge      string  `json:"badge"`
		Finished   bool    `json:"finished"`
		Voucher    string  `json:"voucher"`
		WrittenAt  string  `json:"written_at"`
		ReceivedAt string  `json:"received_at"`
		How        string  `json:"how"`
		Note       string  `json:"note"`
	}
	rows := []row{}
	written, waiting, doneManually, failed := 0, 0, 0, 0
	total, writtenTotal := 0.0, 0.0
	for _, e := range in.Entries {
		d := strings.ReplaceAll(strings.TrimSpace(e.Date), "-", "")
		if len(d) != 8 {
			continue
		}
		if from != "" && d < from {
			continue
		}
		if to != "" && d > to {
			continue
		}
		// 1.315: har row ka haal do hisson me - ek chhota badge jo column me
		// baithta hai, aur poora vakya jo row ke title me rehta hai. Pehle
		// poora vakya hi STATE column me jaata tha aur TALLY VOUCHER par
		// chadh jaata tha.
		st := rxRowState(e)
		note := e.ReviewNote
		if st.note != "" {
			note = st.note
		}
		// 1.315: ginti unhi rows ki jo is view me dikh rahi hain, taaki
		// summary aur table kabhi alag na bolein.
		switch {
		case st.badge == "Written to Tally":
			written++
			writtenTotal += e.Amount
		case st.badge == "Typed in Tally":
			doneManually++
		case st.badge == "Failed":
			failed++
		case !st.finished:
			waiting++
		}
		rows = append(rows, row{ID: e.ID, Date: e.Date, Type: e.Type, Party: e.Party, Amount: e.Amount,
			State: st.state, Badge: st.badge, Finished: st.finished, Voucher: e.WrittenVoucher,
			WrittenAt: e.WrittenAt, ReceivedAt: e.ReceivedAt, How: e.How, Note: note})
		total += e.Amount
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Date != rows[j].Date {
			return rows[i].Date > rows[j].Date
		}
		return rows[i].ReceivedAt > rows[j].ReceivedAt
	})
	writeJSON(w, map[string]interface{}{
		"rows": rows, "count": len(rows), "written": written, "waiting": waiting,
		"typed_in_tally": doneManually, "failed": failed, "amount": total, "written_amount": writtenTotal,
		"from": from, "to": to,
	})
}

// phoneInboxDoneHandler: "Tally me daal diya" - entry inbox se hat jaati hai.
func phoneInboxDoneHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeJSON(w, map[string]interface{}{"error": "POST only"})
		return
	}
	var body struct {
		IDs []string `json:"ids"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	phoneInboxMu.Lock()
	in := loadPhoneInboxLocked()
	n := 0
	phoneWriteStatus(in.Entries)
	for i := range in.Entries {
		for _, id := range body.IDs {
			if in.Entries[i].ID == id && !in.Entries[i].Done && in.Entries[i].WriteStatus != "unknown" && in.Entries[i].WriteStatus != "written" && in.Entries[i].WriteStatus != "blocked" {
				in.Entries[i].Done = true
				in.Entries[i].DoneAt = time.Now().Format("2 Jan, 3:04 pm")
				n++
			}
		}
	}
	err := savePhoneInbox(in)
	phoneInboxMu.Unlock()
	if err != nil {
		writeJSON(w, map[string]interface{}{"error": "could not save"})
		return
	}
	writeJSON(w, map[string]interface{}{"ok": true, "done": n})
}

// phoneSyncSelfTest: chabi aur envelope ka ek chhota check, taaki galat
// chabi ya toota format chupchap na chale. Test aur diagnostics dono use karte hain.
func phoneSyncSelfTest(key []byte, id string, plain []byte) (bool, error) {
	if len(key) != 32 {
		return false, fmt.Errorf("key is not 32 bytes")
	}
	iv := make([]byte, 12)
	if _, err := rand.Read(iv); err != nil {
		return false, err
	}
	blk, err := aes.NewCipher(syncSubkey(key, "entry"))
	if err != nil {
		return false, err
	}
	g, err := cipher.NewGCM(blk)
	if err != nil {
		return false, err
	}
	ct := g.Seal(nil, iv, plain, []byte(id))
	mac := hmac.New(sha256.New, syncSubkey(key, "mac"))
	mac.Write([]byte(id))
	mac.Write(iv)
	mac.Write(ct)
	env := syncEnvelope{
		Magic: "1", V: 1, ID: id, From: "selftest",
		IV:  base64.StdEncoding.EncodeToString(iv),
		CT:  base64.StdEncoding.EncodeToString(ct),
		Mac: hex.EncodeToString(mac.Sum(nil)),
	}
	got, err := openSyncEnvelope(key, env)
	if err != nil {
		return false, err
	}
	return string(got) == string(plain), nil
}

// ---------- 1.95: queue par owner ka faisla ----------

// phoneInboxRejectHandler: entry ko rad karo aur kaaran likho. Kaaran phone
// par dikhta hai, isliye jo bheja hai use pata chalta hai ki kyun nahi hua.
func phoneInboxRejectHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		w.WriteHeader(http.StatusMethodNotAllowed)
		writeJSON(w, map[string]interface{}{"error": "POST only"})
		return
	}
	var in struct {
		ID   string `json:"id"`
		Note string `json:"note"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&in); err != nil || strings.TrimSpace(in.ID) == "" {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]interface{}{"error": "which entry?"})
		return
	}
	phoneInboxMu.Lock()
	box := loadPhoneInboxLocked()
	found := false
	cloudDoc, note, at := "", "", ""
	for i := range box.Entries {
		if box.Entries[i].ID == in.ID {
			box.Entries[i].Status = "rejected"
			box.Entries[i].ReviewNote = strings.TrimSpace(in.Note)
			box.Entries[i].ReviewedAt = nowStamp()
			cloudDoc = box.Entries[i].CloudDoc
			note = box.Entries[i].ReviewNote
			at = box.Entries[i].ReviewedAt
			found = true
			break
		}
	}
	var err error
	if found {
		err = savePhoneInbox(box)
	}
	phoneInboxMu.Unlock()
	if !found {
		w.WriteHeader(http.StatusNotFound)
		writeJSON(w, map[string]interface{}{"error": "that entry is not in the list"})
		return
	}
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		writeJSON(w, map[string]interface{}{"error": "could not save"})
		return
	}
	// Phone par kaaran pahunchana: cloud wali entry ho to wahin likho.
	if cloudDoc != "" {
		fbPushEntryState(cloudDoc, map[string]string{
			"status": "rejected", "review_note": note, "reviewed_at": at,
		})
	}
	writeJSON(w, map[string]interface{}{"ok": true, "status": "rejected"})
}

// phoneInboxEditHandler: likhne se pehle owner field theek kar sakta hai.
func phoneInboxEditHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		w.WriteHeader(http.StatusMethodNotAllowed)
		writeJSON(w, map[string]interface{}{"error": "POST only"})
		return
	}
	var in struct {
		ID        string   `json:"id"`
		Party     *string  `json:"party"`
		Type      *string  `json:"type"`
		Date      *string  `json:"date"`
		Narration *string  `json:"narration"`
		Amount    *float64 `json:"amount"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&in); err != nil || strings.TrimSpace(in.ID) == "" {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]interface{}{"error": "which entry?"})
		return
	}
	phoneInboxMu.Lock()
	box := loadPhoneInboxLocked()
	var out *phoneEntry
	for i := range box.Entries {
		e := &box.Entries[i]
		if e.ID != in.ID {
			continue
		}
		if e.Status == "written" {
			break
		}
		if in.Party != nil {
			e.Party = strings.TrimSpace(*in.Party)
		}
		if in.Type != nil && strings.TrimSpace(*in.Type) != "" {
			e.Type = strings.TrimSpace(*in.Type)
		}
		if in.Date != nil && strings.TrimSpace(*in.Date) != "" {
			e.Date = strings.TrimSpace(*in.Date)
		}
		if in.Narration != nil {
			e.Narration = strings.TrimSpace(*in.Narration)
		}
		if in.Amount != nil && *in.Amount > 0 {
			e.Amount = *in.Amount
		}
		e.EditedAt = nowStamp()
		cp := *e
		out = &cp
		break
	}
	var err error
	if out != nil {
		err = savePhoneInbox(box)
	}
	phoneInboxMu.Unlock()
	if out == nil {
		w.WriteHeader(http.StatusNotFound)
		writeJSON(w, map[string]interface{}{"error": "that entry cannot be corrected"})
		return
	}
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		writeJSON(w, map[string]interface{}{"error": "could not save"})
		return
	}
	if out.CloudDoc != "" {
		fbPushEntryState(out.CloudDoc, map[string]string{
			"status": "corrected", "party": out.Party, "type": out.Type,
			"date": out.Date, "reviewed_at": out.EditedAt,
		})
	}
	writeJSON(w, map[string]interface{}{"ok": true, "entry": out})
}

// phoneMineHandler: phone apni bheji entries ka haal poochhta hai - rad hui to
// kaaran bhi. Pair code wahi hai jo data ke liye.
func phoneMineHandler(w http.ResponseWriter, r *http.Request) {
	corsOpen(w, r)
	if r.Method == "OPTIONS" {
		return
	}
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	st.mu.Lock()
	want := st.settings.PairCode
	st.mu.Unlock()
	if want == "" || subtle.ConstantTimeCompare([]byte(code), []byte(want)) != 1 {
		w.WriteHeader(http.StatusForbidden)
		writeJSON(w, map[string]interface{}{"error": "wrong code"})
		return
	}
	box := loadPhoneInbox()
	phoneWriteStatus(box.Entries)
	type row struct {
		ID         string  `json:"id"`
		Status     string  `json:"status"`
		Note       string  `json:"review_note"`
		ReviewedAt string  `json:"reviewed_at"`
		Written    string  `json:"written_voucher"`
		Party      string  `json:"party"`
		Amount     float64 `json:"amount"`
		Type       string  `json:"type"`
	}
	out := []row{}
	for i := len(box.Entries) - 1; i >= 0 && len(out) < 40; i-- {
		e := box.Entries[i]
		if e.From != "phone" {
			continue
		}
		status := e.Status
		if s, _ := phoneStateOf(e); s != "" {
			status = s
		}
		out = append(out, row{ID: e.ID, Status: status, Note: e.ReviewNote, ReviewedAt: e.ReviewedAt,
			Written: e.WrittenVoucher, Party: e.Party, Amount: e.Amount, Type: e.Type})
	}
	writeJSON(w, map[string]interface{}{"entries": out})
}

// phoneAuthOK: phone ka signature, us raaste ke naam par. Phone header
// "ts:sig" bhejta hai (purana "ts=..;sig=.." bhi chalta hai), aur HMAC
// "POST\n<path>\n<ts>\n" + body par banta hai.
func phoneAuthOK(r *http.Request, path string, body []byte) error {
	key := syncKeyBytes()
	if len(key) != 32 {
		return fmt.Errorf("no key")
	}
	h := strings.TrimSpace(r.Header.Get("X-Munshi-Auth"))
	ts, sig := int64(0), ""
	rawTs := ""
	if strings.Contains(h, ":") && !strings.Contains(h, "=") {
		parts := strings.SplitN(h, ":", 2)
		rawTs = strings.TrimSpace(parts[0])
		ts, _ = strconv.ParseInt(rawTs, 10, 64)
		sig = parts[1]
	} else {
		ts, sig, _ = parseAuthHeader(h)
		rawTs = strconv.FormatInt(ts, 10)
	}
	if ts <= 0 || sig == "" {
		return fmt.Errorf("this phone is not paired with this PC")
	}
	// 1.351: phone Date.now() se milliseconds bhejta hai, PC seconds samajh
	// kar "too old" keh deta tha - isliye WiFi par edit/remove kabhi nahi
	// chalta tha. Umar seconds me naapo, par MAC wahi timestamp rahe jo bheja
	// gaya tha.
	secs := ts
	if ts > 1e12 {
		secs = ts / 1000
	}
	now := time.Now().Unix()
	if secs < now-600 || secs > now+600 {
		return fmt.Errorf("this request is too old")
	}
	mac := hmac.New(sha256.New, syncSubkey(key, "http"))
	mac.Write([]byte("POST\n" + path + "\n" + rawTs + "\n"))
	mac.Write(body)
	want, err := hex.DecodeString(sig)
	if err != nil || !hmac.Equal(mac.Sum(nil), want) {
		return fmt.Errorf("signature does not match")
	}
	return nil
}

// 1.308: phone se invoice ka format. Ye books ka data nahi - sirf chhapne ka
// faisla - isliye Tally ko kuch nahi jaata, aur wahi ek value badalti hai jo
// PC ki Settings aur print screen likhte hain. Phone par koi alag copy nahi.
func phoneFormatHandler(w http.ResponseWriter, r *http.Request) {
	corsPost(w, r)
	if r.Method == "OPTIONS" {
		return
	}
	if r.Method != "POST" {
		w.WriteHeader(http.StatusMethodNotAllowed)
		writeJSON(w, map[string]interface{}{"error": "POST only"})
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<10))
	if err != nil || len(body) == 0 {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]interface{}{"error": "empty"})
		return
	}
	if err := phoneAuthOK(r, "/api/phone/format", body); err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		writeJSON(w, map[string]interface{}{"error": err.Error()})
		return
	}
	var in struct {
		Format string `json:"format"`
	}
	if err := json.Unmarshal(body, &in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]interface{}{"error": "not a format"})
		return
	}
	f := strings.ToLower(strings.TrimSpace(in.Format))
	if f != "full" && f != "blue" && f != "pre" {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]interface{}{"error": "unknown format", "format": ""})
		return
	}
	co := lastKnownCompany()
	saveInvoiceFormat(co, f)
	// Jo sach me save hua wahi wapas - phone apne aap se kuch nahi maanta.
	got := loadSpiceProfileFor(co).InvFormat
	writeJSON(w, map[string]interface{}{"saved": got == f, "format": got, "company": co})
}
