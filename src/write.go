//go:build write

package main

// Munimji ka Tally-write raasta (1.50).
//
// Do darwaze hain, dono ek hi rails se hokar jaate hain:
//   - Button: PC par card dekhta hai, phir "Write this into Tally" dabata hai.
//   - Automatic: phone se entry aayi, PC ne khud likh di (Settings me band/on,
//     default band).
//
// Rails (har write par, dono raaste me):
//   - sirf Receipt aur Payment; sales/purchase/stock kabhi nahi
//   - company jo Tally me khuli hai wahi honi chahiye jo sync hui thi
//   - party ledger aur contra ledger Tally me pehle se hone chahiye; master nahi banta
//   - voucher type company ke data me pehle se dikha hona chahiye
//   - tareekh company ke period ke andar
//   - ek entry ek hi baar: entry id ki ledger, aur date+party+amount ka check
//   - timeout par Day Book padho, phir socho - andha retry kabhi nahi
//
// Jo cheez yahan verify nahi ho sakti (Rajiv ki machine ke bina): Tally write
// request sweekar karta hai ya nahi, aur write par koi dialog aata hai ya nahi.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const writeLedgerFile = "written-vouchers.json"

type writtenVoucher struct {
	EntryID   string  `json:"entry_id"`
	VoucherNo string  `json:"voucher_no"`
	Type      string  `json:"type"`
	Date      string  `json:"date"`
	Party     string  `json:"party"`
	Amount    float64 `json:"amount"`
	At        string  `json:"at"`
	Company   string  `json:"company"`
	How       string  `json:"how"`       // button | auto
	Confirmed string  `json:"confirmed"` // tally | daybook
	State     string  `json:"state"`     // unknown (includes in flight), written, absent, deleted
	// 1.255: Munimji ne apna hi likha voucher Tally se hataya - kab, aur kis
	// number ka, taaki journal sach bole aur wahi entry dobara na likhi jaye.
	DeletedAt string `json:"deleted_at,omitempty"`
	// 1.256: Tally se bahar hataya gaya (haath se, ya kisi aur ne). Na likha
	// hua, na "waiting" - apna alag sach.
	RemovedAt string `json:"removed_at,omitempty"`
	// 1.256: "Write it again" - jaan-boojh kar liya gaya faisla. Sirf isi
	// haalat me ek hataya gaya voucher dobara ja sakta hai, aur ek hi baar.
	Again bool `json:"again,omitempty"`
	// 1.256: PC par kya badla - pehle kya tha, ab kya hai.
	EditedOnPC bool              `json:"edited_on_pc,omitempty"`
	EditNote   string            `json:"edit_note,omitempty"`
	EditOrigin map[string]string `json:"edit_origin,omitempty"`
	Debit      string            `json:"debit"`
	Credit     string            `json:"credit"`
	// 1.100: mapping audit - har write ke saath, kaunsa field kahan gaya.
	Mapping []mapRow `json:"mapping,omitempty"`
}

// exactLedgerName: Tally ka bilkul wahi naam, sirf spelling-normalise karke.
// Naya ledger banane ki koshish nahi - na mile to "na mile" hi kehte hain.
func exactLedgerName(names map[string]string, want string) (string, bool) {
	nw := normName(want)
	if nw == "" {
		return "", false
	}
	for _, real := range names {
		if normName(real) == nw {
			return real, true
		}
	}
	return "", false
}

// voucherMapping: jo XML bhejta hai, wahi yahan likha hai - do jagah alag
// alag nahi. Naam Tally ke apne hain (LEDGERNAME, AMOUNT, DATE ...).
func voucherMapping(e phoneEntry, vchType, contra, party, partyReal, contraReal, company string) []mapRow {
	rows := []mapRow{
		{Source: "Company (Tally me khuli hui)", Tally: "SVCURRENTCOMPANY", Value: company},
		{Source: "Entry type", Tally: "VOUCHERTYPENAME / VCHTYPE", Value: vchType},
		{Source: "Date", Tally: "DATE", Value: ymd(e.Date)},
		{Source: "Party", Tally: "PARTYLEDGERNAME", Value: partyReal},
		{Source: "Amount", Tally: "ALLLEDGERENTRIES.LIST / AMOUNT", Value: inrText(e.Amount)},
		{Source: "Narration", Tally: "NARRATION", Value: strings.TrimSpace(e.Narration)},
		{Source: "Other side", Tally: "ALLLEDGERENTRIES.LIST / LEDGERNAME", Value: contraReal},
	}
	if !sameName(party, partyReal) {
		rows = append(rows, mapRow{Source: "Party (as typed)", Tally: "PARTYLEDGERNAME", Value: partyReal,
			Note: "Tally's own spelling was used: " + party + " -> " + partyReal})
	}
	if !sameName(contra, contraReal) {
		rows = append(rows, mapRow{Source: "Cash ledger (as typed)", Tally: "ALLLEDGERENTRIES.LIST / LEDGERNAME", Value: contraReal,
			Note: "Tally's own spelling was used: " + contra + " -> " + contraReal})
	}
	return rows
}

type writeLedgerFileT struct {
	Entries     []writtenVoucher `json:"entries"`
	TestCompany string           `json:"test_company"`
	TestEntry   string           `json:"test_entry"`
	// 1.328: jin companies me Rs 1 voucher likh kar Tally ke apne Day Book me
	// pakka ho chuka hai. Ye nishaan ek baar banta hai aur phir rehta hai:
	// voucher baad me Tally se hata bhi de to proof nahi jaata. Proof is baat
	// ka hai ki Munimji likh sakta hai aur Tally leta hai - is baat ka nahi ki
	// ek Rs 1 voucher hamesha uski books me pada rahe.
	Proven []string `json:"proven_companies,omitempty"`
}

// markProven: company ka proof nishaan lagao. badla hua ho to true.
func (w *writeLedgerFileT) markProven(company string) bool {
	company = strings.TrimSpace(company)
	if company == "" {
		return false
	}
	for _, c := range w.Proven {
		if sameName(c, company) {
			return false
		}
	}
	w.Proven = append(w.Proven, company)
	return true
}

var writeMu sync.Mutex // ek samay par ek hi write

func writeLedgerPath() string { return filepath.Join(privateDir(), writeLedgerFile) }

func loadWriteLedger() (writeLedgerFileT, error) {
	var w writeLedgerFileT
	raw, err := os.ReadFile(writeLedgerPath())
	if errors.Is(err, os.ErrNotExist) {
		return w, nil
	}
	if err != nil {
		return w, err
	}
	if err = json.Unmarshal(raw, &w); err != nil {
		return w, err
	}
	if w.Entries == nil {
		return w, fmt.Errorf("writing journal has no entry list")
	}
	return w, nil
}

func saveWriteLedger(w writeLedgerFileT) error {
	if err := os.MkdirAll(privateDir(), 0700); err != nil {
		return err
	}
	if w.Entries == nil {
		w.Entries = []writtenVoucher{}
	}
	raw, err := json.MarshalIndent(w, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(privateDir(), ".write-journal-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(raw)
	if err == nil {
		err = f.Sync()
	}
	cerr := f.Close()
	if err != nil {
		return err
	}
	if cerr != nil {
		return cerr
	}
	return commitWriteJournal(f.Name(), writeLedgerPath())
}

func (w writeLedgerFileT) find(id string) (int, writtenVoucher) {
	for i := len(w.Entries) - 1; i >= 0; i-- {
		if w.Entries[i].EntryID == id {
			return i, w.Entries[i]
		}
	}
	return -1, writtenVoucher{}
}
func (v writtenVoucher) state() string {
	if v.State == "" {
		return "written"
	}
	return v.State
}
func (w writeLedgerFileT) tested() bool {
	_, v := w.find(w.TestEntry)
	// Auto ka taala sirf Day Book se khulta hai: Rs 1 ka voucher Tally ke
	// apne Day Book me dikha ho.
	//
	// 1.100: pehle yahan savedCompanyName() == w.TestCompany bhi chahiye tha -
	// yaani Rs 1 test usi company me hota tha jiske hisaab app me hain. Wo
	// ulta guard tha: test live company me hota, aur live company hi phir
	// likhi jaati. Ab test ka voucher us company ka hona chahiye jo TEST
	// company hai, aur live company usse alag.
	return w.TestEntry != "" && v.state() == "written" && v.Confirmed == "daybook" &&
		v.Amount == 1 && v.How == "test" && strings.TrimSpace(w.TestCompany) != "" && sameName(v.Company, w.TestCompany)
}

// testCompanyName: settings me likhi test company.
func testCompanyName() string {
	st.mu.Lock()
	defer st.mu.Unlock()
	return strings.TrimSpace(st.settings.TestCompany)
}

// writeGate: test company ka darwaza. Har write (button, auto, test) yahan se
// guzarta hai. Iska niyam simple hai: ek bhi voucher live company me tab tak
// nahi jaata jab tak ek Rs 1 voucher test company me jaakar Tally ke Day Book
// me na dikh chuka ho.
func writeGate(how, company string, led writeLedgerFileT) error {
	tc := testCompanyName()
	// 1.246: Rajiv ne khud kaha - "test company nahi, isi company me likho,
	// aaj ki tareekh se". Ek hi Rs 1 receipt, apne naam wale party ledger par.
	// Ye darwaza sirf tab khulta hai jab PC se saaf-saaf kaha jaye (how="real"),
	// aur wo bhi ek hi baar - journal usi din ka nishaan rakhta hai. Baaki har
	// rail (party ledger Tally me ho, period, journal) waisi hi chalti hai.
	if how == "real" {
		if tc != "" && sameName(company, tc) {
			return fmt.Errorf("Real entries cannot be written while the Test company box in Settings names %s, the company you are working in. Clear that box in Settings and save, then write again", tc)
		}
		return nil
	}
	// 1.256: agar isi live company me ek Rs 1 voucher ja chuka hai aur Tally ke
	// Day Book me dikh chuka hai, to darwaza khula hai - usi company ke liye.
	// Yahi Rajiv ka apna faisla hai ("test company nahi, isi company me likho"),
	// aur ab uska sabooot journal me hai, zubaani nahi.
	if led.realProven(company) {
		return nil
	}
	if tc == "" {
		return errors.New("Nothing has been written into Tally yet. Send the Rs 1 voucher from the Received from phone page first; that one voucher is the whole check, and it goes into the company Tally has open")
	}
	if how == "test" {
		if !sameName(company, tc) {
			return fmt.Errorf("The Rs 1 check goes only into your test company (%s). Tally has %s open right now, so nothing was written", tc, company)
		}
		return nil
	}
	if !led.tested() {
		return fmt.Errorf("Nothing has been written into Tally yet. Send the Rs 1 voucher from the Received from phone page first; until it shows in Tally's own Day Book, no entry is written")
	}
	if sameName(company, tc) {
		return fmt.Errorf("Tally has %s open, which is the company named in the Test company box in Settings. Real entries go into your own company: either open your own company in Tally, or clear the Test company box in Settings and save", tc)
	}
	return nil
}

// realProven: isi company me ek Rs 1 voucher likha aur Day Book me dikh chuka?
func (w writeLedgerFileT) realProven(company string) bool {
	// 1.328: pehle record kiya hua proof dekho. Ek baar Tally ke Day Book me
	// dikh chuka Rs 1 voucher hi proof hai; baad me wo voucher Tally se hat
	// jaaye to bhi proof nahi jaata.
	for _, c := range w.Proven {
		if sameName(c, company) {
			return true
		}
	}
	// 1.330: purani history se bhi proof banao. Jo entry ek baar Tally ke apne
	// Day Book me confirm ho chuki hai (confirmed daybook, Rs 1, real ya test),
	// wo proof hai - chahe wo voucher baad me Tally se hat gaya ho. Isse un PCs
	// par darwaza apne aap khul jaata hai jahan Rs 1 voucher pehle hi confirm ho
	// chuka tha aur baad me delete kar diya gaya.
	for _, v := range w.Entries {
		if v.Amount != 1 || v.Confirmed != "daybook" {
			continue
		}
		if v.How != "real" {
			continue
		}
		switch v.state() {
		case "written", "removed", "deleted":
			if sameName(v.Company, company) {
				return true
			}
		case "absent":
			// 1.331: "Put back in line" ne entry ko absent kar diya tha, par uska
			// voucher number maujood hai - yaani Tally ne wo voucher banaya tha aur
			// baad me Day Book me nahi mila (usne Tally se hata diya). Number ke
			// bina absent ka matlab hai "banaya hi nahi" - wo proof nahi hai.
			if strings.TrimSpace(v.VoucherNo) != "" && sameName(v.Company, company) {
				return true
			}
		}
	}
	for _, v := range w.Entries {
		if v.How != "real" || v.state() != "written" || v.Confirmed != "daybook" || v.Amount != 1 {
			continue
		}
		if sameName(v.Company, company) {
			return true
		}
	}
	return false
}

func alreadyWritten(entryID string) (writtenVoucher, bool) {
	w, err := loadWriteLedger()
	if err != nil {
		return writtenVoucher{}, false
	}
	i, v := w.find(entryID)
	return v, i >= 0 && v.state() == "written"
}

// ---------- switches ----------

func writeSwitches() (button, auto bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.settings.WriteButton, st.settings.WriteAuto
}

type writeSettingsBody struct {
	Button bool `json:"button"`
	Auto   bool `json:"auto"`
}

func writeSettingsHandler(w http.ResponseWriter, r *http.Request) {
	var b writeSettingsBody
	if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&b) != nil {
		http.Error(w, "Expected write settings", 400)
		return
	}
	writeMu.Lock()
	defer writeMu.Unlock()
	led, err := loadWriteLedger()
	if b.Auto && (err != nil || !led.tested()) {
		writeJSON(w, map[string]interface{}{"saved": false, "message": "Run the Rs 1 test first. Tally's own Day Book has to show that voucher before automatic writing can be switched on."})
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	next := st.settings
	next.WriteButton = b.Button
	next.WriteAuto = b.Auto
	contents, err := json.MarshalIndent(next, "", "  ")
	if err == nil {
		err = writeFileAtomic(settingsPath(), contents)
	}
	if err != nil {
		writeJSON(w, map[string]interface{}{"saved": false, "message": "Could not save the switches."})
		return
	}
	st.settings = next
	writeJSON(w, map[string]interface{}{"saved": true, "button": b.Button, "auto": b.Auto})
}

// writeTestCompanyHandler: test company ka naam settings me rakho.
func writeTestCompanyHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", 405)
		return
	}
	var b struct {
		Name string `json:"name"`
	}
	if json.NewDecoder(r.Body).Decode(&b) != nil {
		http.Error(w, "Expected a name", 400)
		return
	}
	name := strings.TrimSpace(b.Name)
	// 1.256: uski live company ko test company ke roop me save mat karo. Warna
	// app ka apna niyam uske asli voucher rok deta hai - aur wo galti uski nahi,
	// hamari hai. Naam Tally ke khule company se ya uske hisaab wale company se
	// milta ho to saaf mana kar do, aur batao kaunsa dabba khaali karna hai.
	if name != "" {
		if open, err := companyForWrite(); err == nil && sameName(open, name) {
			writeJSON(w, map[string]interface{}{"saved": false,
				"message": "Not saved: " + name + " is the company Tally has open right now, and the one your books are in. The Test company box is for a separate copy of the company, used once for the Rs 1 check. Clear this box instead, and real entries can be written again."})
			return
		}
		if saved := savedCompanyName(); saved != "" && sameName(saved, name) {
			writeJSON(w, map[string]interface{}{"saved": false,
				"message": "Not saved: " + name + " is the company your books are in. The Test company box is for a separate copy, used once for the Rs 1 check. Clear this box instead."})
			return
		}
	}
	st.mu.Lock()
	next := st.settings
	next.TestCompany = name
	contents, err := json.MarshalIndent(next, "", "  ")
	if err == nil {
		err = writeFileAtomic(settingsPath(), contents)
	}
	if err == nil {
		st.settings = next
	}
	st.mu.Unlock()
	if err != nil {
		writeJSON(w, map[string]interface{}{"saved": false, "message": "Could not save the test company name."})
		return
	}
	msg := "Saved. The Rs 1 check goes into this company only."
	if name == "" {
		msg = "Cleared. Nothing is written into Tally until a test company is named."
	}
	writeJSON(w, map[string]interface{}{"saved": true, "test_company": name, "message": msg})
}

// lastWriteMapping: aakhri likhe hue voucher ki mapping (screen ke liye).
func lastWriteMapping() []mapRow {
	led, err := loadWriteLedger()
	if err != nil || len(led.Entries) == 0 {
		return nil
	}
	last := led.Entries[len(led.Entries)-1]
	if len(last.Mapping) == 0 {
		return nil
	}
	return last.Mapping
}

func writeStateHandler(w http.ResponseWriter, r *http.Request) {
	button, auto := writeSwitches()
	led, err := loadWriteLedger()
	// 1.335: "tested" ka matlab ab dono raaste hain - purana test-company voucher,
	// ya usi company me Rs 1 ka asli voucher jo Tally ke Day Book me dikh chuka.
	// Warna ek safal Rs 1 ke baad bhi screen "No Rs 1 voucher has gone into Tally
	// yet" likhti rehti thi - wahi ulti baat jo usne screenshot me pakdi.
	tested := err == nil && (led.tested() || led.realProven(savedCompanyName()))
	// 1.326: jo PC pehle hi Rs 1 proof kar chuka hai (Day Book me dikha hua),
	// uske per-entry buttons bina Settings chhue dikhne chahiye. Switch band
	// mila par proof maujood hai to yahin on kar dete hain - automatic switch
	// ko haath nahi lagta.
	if err == nil && !button && led.realProven(savedCompanyName()) {
		buttonSwitchOn()
		button = true
	}
	writeJSON(w, map[string]interface{}{"enabled": true, "button": button && err == nil, "auto": auto && tested, "tested": tested, "journal_ok": err == nil, "test_company": testCompanyName()})
}

func writeResolutionHandler(w http.ResponseWriter, r *http.Request) {
	var b struct {
		ID      string `json:"id"`
		Action  string `json:"action"`
		Voucher string `json:"voucher"`
	}
	if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&b) != nil {
		http.Error(w, "Expected resolution", 400)
		return
	}
	writeMu.Lock()
	defer writeMu.Unlock()
	result := func(ok bool, msg string) { writeJSON(w, map[string]interface{}{"ok": ok, "message": msg}) }
	led, err := loadWriteLedger()
	if err != nil {
		result(false, "The write journal cannot be read.")
		return
	}
	i, rec := led.find(b.ID)
	if i < 0 || rec.Company != savedCompanyName() {
		result(false, "No matching attempt for this company.")
		return
	}
	switch b.Action {
	case "found":
		if rec.state() != "unknown" || strings.TrimSpace(b.Voucher) == "" {
			result(false, "Enter the voucher number you found in Day Book.")
			return
		}
		rec.State = "written"
		rec.Confirmed = "daybook"
		rec.VoucherNo = strings.TrimSpace(b.Voucher)
		led.Entries[i] = rec
		if rec.Amount == 1 && (rec.How == "real" || rec.How == "test") {
			led.markProven(rec.Company)
		}
	case "absent":
		if rec.state() != "unknown" {
			result(false, "This entry is not awaiting a check.")
			return
		}
		rec.State = "absent"
		rec.Confirmed = "daybook"
		led.Entries[i] = rec
	case "check":
		// Day Book khud dekho. Koi voucher number type nahi karna.
		state, no, msg := settleFromDayBook(rec)
		switch state {
		case "written":
			rec.State = "written"
			rec.Confirmed = "daybook"
			if no != "" {
				rec.VoucherNo = no
			}
		case "absent":
			rec.State = "absent"
			rec.Confirmed = "daybook"
		}
		led.Entries[i] = rec
		if rec.state() == "written" && rec.Amount == 1 && rec.How == "test" {
			led.TestCompany = rec.Company
			led.TestEntry = rec.EntryID
		}
		if rec.state() == "written" && rec.Amount == 1 && (rec.How == "real" || rec.How == "test") {
			led.markProven(rec.Company)
		}
		if err := saveWriteLedger(led); err != nil {
			result(false, "The check was not saved. No voucher was sent.")
			return
		}
		// 1.326: Day Book ne Rs 1 ka voucher dikha diya - per-entry switch on.
		if rec.state() == "written" && rec.Confirmed == "daybook" && rec.Amount == 1 &&
			(rec.How == "test" || rec.How == "real") {
			buttonSwitchOn()
		}
		result(state != "unknown", msg+".")
		return
	case "test":
		// Purana action: ab bhi Day Book hi dekhta hai, voucher number nahi maangta.
		state, no, msg := settleFromDayBook(rec)
		if state == "written" {
			rec.State = "written"
			rec.Confirmed = "daybook"
			if no != "" {
				rec.VoucherNo = no
			}
			led.Entries[i] = rec
			if rec.Amount == 1 && rec.How == "test" {
				led.TestCompany = rec.Company
				led.TestEntry = rec.EntryID
			}
			if rec.Amount == 1 && (rec.How == "real" || rec.How == "test") {
				led.markProven(rec.Company)
			}
		}
		if err := saveWriteLedger(led); err != nil {
			result(false, "The check was not saved. No voucher was sent.")
			return
		}
		result(state != "unknown", msg+".")
		return
	default:
		result(false, "Unknown action.")
		return
	}
	if err := saveWriteLedger(led); err != nil {
		result(false, "The check was not saved. No voucher was sent.")
		return
	}
	result(true, "Day Book check saved. No voucher was sent.")
}

func phoneWriteStatus(entries []phoneEntry) {
	led, err := loadWriteLedger()
	for i := range entries {
		e := &entries[i]
		if err != nil {
			e.WriteStatus = "blocked"
			continue
		}
		// 1.256: PC par hataya gaya entry phone ko "deleted on PC" dikhni chahiye,
		// na "waiting". Ye journal ka state nahi, PC ka apna faisla hai.
		if side, _ := removalSide(*e); side != "" {
			if side == "phone" {
				e.WriteStatus = "removed_phone"
			} else {
				e.WriteStatus = "removed_pc"
			}
			continue
		}
		j, v := led.find(e.ID)
		if j < 0 {
			continue
		}
		e.WriteStatus = v.state()
		e.WrittenVoucher = v.VoucherNo
		e.WrittenAt = v.At
		e.WriteDebit = v.Debit
		e.WriteCredit = v.Credit
		e.WriteRef = shortEntryID(v.EntryID)
		e.WriteCompany = v.Company
		e.WriteTestCandidate = v.How == "button" && v.Amount == 1 && v.state() == "written" && !led.tested()
	}
}

// ---------- checks that ask Tally or the saved data ----------

var ledgerCacheMu sync.Mutex
var ledgerCacheAt time.Time
var ledgerCacheNames map[string]string // lower name -> real name

// tallyLedgerNames: Tally se ledger ke naam. Ek hi proven collection
// ("List of Ledgers") - koi naya shape nahi. 2 minute tak cache.
func tallyLedgerNames() (map[string]string, error) {
	ledgerCacheMu.Lock()
	if ledgerCacheNames != nil && time.Since(ledgerCacheAt) < 2*time.Minute {
		m := ledgerCacheNames
		ledgerCacheMu.Unlock()
		return m, nil
	}
	ledgerCacheMu.Unlock()

	resp, err := tallyPostTimeout(builtinColl("List of Ledgers"), "text/xml", 25*time.Second)
	if err != nil {
		return nil, fmt.Errorf("Tally did not answer when asked for the ledger list: %v", err)
	}
	names := map[string]string{}
	addName := func(t string) {
		t = strings.TrimSpace(t)
		if t != "" {
			names[strings.ToLower(t)] = t
		}
	}
	var walk func(n *Node)
	walk = func(n *Node) {
		if strings.EqualFold(n.Name, "LEDGER") {
			// Tally LEDGER NAME="..." attribute me naam bhejta hai.
			addName(attrOf(n, "NAME"))
			for _, k := range n.Kids {
				if strings.EqualFold(k.Name, "NAME") || strings.EqualFold(k.Name, "LEDGERNAME") {
					addName(k.Text)
				}
			}
		}
		if strings.EqualFold(n.Name, "LEDGERNAME") {
			addName(n.Text)
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	if root, perr := parseTallyXML(resp); perr == nil {
		walk(root)
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("Tally answered but no ledger names came back")
	}
	ledgerCacheMu.Lock()
	ledgerCacheNames, ledgerCacheAt = names, time.Now()
	ledgerCacheMu.Unlock()
	return names, nil
}

// savedV: hisab-data.json ka ek voucher (jo app ne pichhle sync me rakha).
type savedV struct {
	Type    string  `json:"type"`
	No      string  `json:"no"`
	Date    string  `json:"date"`
	DateISO string  `json:"date_iso"`
	Party   string  `json:"party"`
	Amount  float64 `json:"amount"`
	Ledgers []struct {
		Name string `json:"name"`
	} `json:"ledgers"`
}

type savedBooks struct {
	Company  string   `json:"company"`
	Vouchers []savedV `json:"vouchers"`
	Debtors  struct {
		Parties []struct {
			Name string `json:"name"`
		} `json:"parties"`
	} `json:"debtors"`
	Creditors struct {
		Parties []struct {
			Name string `json:"name"`
		} `json:"parties"`
	} `json:"creditors"`
}

func loadSavedBooks() savedBooks {
	var d savedBooks
	if raw, err := os.ReadFile(filepath.Join(BASE_DIR, PRIVATE_DIR, "hisab-data.json")); err == nil {
		json.Unmarshal(raw, &d)
	}
	return d
}

// savedLedgerNames: jo ledger naam pichhle sync ke data se pata chale -
// voucher ki ledger lines aur party lists. Live list ke saath mila kar use
// hote hain, taaki Tally ka jawab khaali ho to bhi rail kaam kare.
func savedLedgerNames() map[string]string {
	out := map[string]string{}
	add := func(t string) {
		t = strings.TrimSpace(t)
		if t != "" {
			out[strings.ToLower(t)] = t
		}
	}
	d := loadSavedBooks()
	for _, v := range d.Vouchers {
		for _, l := range v.Ledgers {
			add(l.Name)
		}
	}
	for _, p := range d.Debtors.Parties {
		add(p.Name)
	}
	for _, p := range d.Creditors.Parties {
		add(p.Name)
	}
	return out
}

// knownLedgers: live list + saved list. Live jawab khaali ho to saved hi chalega.
func knownLedgers() (map[string]string, error) {
	live, err := tallyLedgerNames()
	if err == nil && len(live) > 0 {
		for k, v := range savedLedgerNames() {
			if _, ok := live[k]; !ok {
				live[k] = v
			}
		}
		return live, nil
	}
	saved := savedLedgerNames()
	if len(saved) > 0 {
		return saved, nil
	}
	if err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("Tally sent no ledger names and the saved books have none either")
}

// knownVoucherTypes: company ke saved vouchers aur type settings se.
func knownVoucherTypes() map[string]string {
	out := map[string]string{}
	for _, v := range loadSavedBooks().Vouchers {
		if t := strings.TrimSpace(v.Type); t != "" {
			out[strings.ToLower(t)] = t
		}
	}
	st.mu.Lock()
	for t := range st.settings.TypeDirection {
		if strings.TrimSpace(t) != "" {
			out[strings.ToLower(t)] = t
		}
	}
	st.mu.Unlock()
	return out
}

func savedCompanyName() string { return lastKnownCompany() }

// sameName company.go me hai (read-only build me bhi chahiye).

// dupInSaved: date + party + amount + type ka voucher pehle se data me hai?
func dupInSaved(dateISO, party string, amount float64, vchType string) (string, bool) {
	for _, v := range loadSavedBooks().Vouchers {
		if !sameName(v.Type, vchType) || !sameName(v.Party, party) {
			continue
		}
		d := v.DateISO
		if d == "" {
			d = v.Date
		}
		if ymd(d) != ymd(dateISO) {
			continue
		}
		amt := v.Amount
		if amt < 0 {
			amt = -amt
		}
		if amount-amt < 0.005 && amt-amount < 0.005 {
			return v.No, true
		}
	}
	return "", false
}

// ---------- the write itself ----------

type writeOutcome struct {
	OK        bool   `json:"ok"`
	Refused   bool   `json:"refused"`
	Message   string `json:"message"`
	VoucherNo string `json:"voucher_no"`
	Unknown   bool   `json:"unknown"`
}

func writeVoucherXML(company string, e phoneEntry, vchType, contra, party string) string {
	d := ymd(e.Date)
	nar := strings.TrimSpace(e.Narration)
	tag := shortEntryID(e.ID)
	if nar == "" {
		nar = "Phone entry " + tag
	} else {
		nar = nar + " (phone " + tag + ")"
	}
	// Receipt: Cash Dr / Party Cr. Payment: Party Dr / Cash Cr.
	var d1, d2 string
	var a1, a2 float64
	if strings.EqualFold(vchType, "Receipt") {
		d1, d2 = contra, party
	} else {
		d1, d2 = party, contra
	}
	a1, a2 = -e.Amount, e.Amount
	// 1.252: Tally ka documented import shape, ek-ek karke:
	//  - header me sirf TALLYREQUEST (VERSION export ka hota hai, import ka nahi)
	//  - VOUCHER par REMOTEID (bahar se diya hua id: dobara bhejne par ALTER,
	//    naya voucher nahi - aur galat voucher isi id se hataaya ja sakta hai)
	//  - VOUCHER par OBJVIEW, aur DATE ke saath EFFECTIVEDATE
	//  - har naam XML-escaped (raw & se Tally "Unknown Request" deta hai)
	remote := "MUNSHIJI-" + strings.TrimSpace(e.ID)
	msg := fmt.Sprintf(`<TALLYMESSAGE xmlns:UDF="TallyUDF"><VOUCHER REMOTEID="%s" VCHTYPE="%s" ACTION="Create" OBJVIEW="Accounting Voucher View">`+
		`<DATE>%s</DATE><EFFECTIVEDATE>%s</EFFECTIVEDATE><NARRATION>%s</NARRATION><VOUCHERTYPENAME>%s</VOUCHERTYPENAME>`+
		`<PARTYLEDGERNAME>%s</PARTYLEDGERNAME>`+
		`<ALLLEDGERENTRIES.LIST><LEDGERNAME>%s</LEDGERNAME><ISDEEMEDPOSITIVE>Yes</ISDEEMEDPOSITIVE><AMOUNT>%.2f</AMOUNT></ALLLEDGERENTRIES.LIST>`+
		`<ALLLEDGERENTRIES.LIST><LEDGERNAME>%s</LEDGERNAME><ISDEEMEDPOSITIVE>No</ISDEEMEDPOSITIVE><AMOUNT>%.2f</AMOUNT></ALLLEDGERENTRIES.LIST>`+
		`</VOUCHER></TALLYMESSAGE>`,
		xesc(remote), xesc(vchType), d, d, xesc(nar), xesc(vchType), xesc(party), xesc(d1), a1, xesc(d2), a2)
	// 1.303: the party line now carries the bill-wise split the owner chose on
	// the phone. Before this, "Against Bill" never reached Tally at all: the
	// voucher posted, and the bill it was supposed to close stayed open.
	sign := 1.0
	if !strings.EqualFold(vchType, "Receipt") {
		sign = -1.0
	}
	if at := strings.Index(msg, "<LEDGERNAME>"+xesc(party)+"</LEDGERNAME>"); at >= 0 {
		if end := strings.Index(msg[at:], "</AMOUNT>"); end >= 0 {
			cut := at + end + len("</AMOUNT>")
			msg = msg[:cut] + billAllocXML(e.Bills, e.Amount, sign) + msg[cut:]
		}
	}
	// Scan ki entry: bank line par instrument (NEFT / cheque, number, date).
	if e.From == "scan" && e.Instrument != "" {
		a := a1
		if !strings.EqualFold(vchType, "Receipt") {
			a = a2
		}
		if at := strings.Index(msg, "<LEDGERNAME>"+xesc(contra)+"</LEDGERNAME>"); at >= 0 {
			if end := strings.Index(msg[at:], "</AMOUNT>"); end >= 0 {
				cut := at + end + len("</AMOUNT>")
				msg = msg[:cut] + bankAllocXML(e, vchType, party, d, a) + msg[cut:]
			}
		}
	}
	sv := ""
	if company != "" {
		sv = "<STATICVARIABLES><SVCURRENTCOMPANY>" + xesc(company) + "</SVCURRENTCOMPANY></STATICVARIABLES>"
	}
	return `<ENVELOPE><HEADER><TALLYREQUEST>Import Data</TALLYREQUEST></HEADER>` +
		`<BODY><IMPORTDATA><REQUESTDESC><REPORTNAME>Vouchers</REPORTNAME>` + sv +
		`</REQUESTDESC><REQUESTDATA>` + msg + `</REQUESTDATA></IMPORTDATA></BODY></ENVELOPE>`
}

// rawAmpersands: envelope me aise & dhoondho jo kisi entity ka hissa na ho -
// Tally aise request ko "Unknown Request" kehkar chhod deta hai. Sirf jaanch,
// badla kuch nahi jaata.
// billAllocXML: the party line's bill-wise split, as Tally's import format wants
// it. Never more than the voucher amount: each bill takes what is left, and the
// remainder goes as On Account. A Receipt is a debit to the party and carries a
// plus sign; a payment is a credit and carries a minus. No bills means no block
// at all, so the voucher posts exactly as it did before.
func billAllocXML(bills []phoneBill, total, sign float64) string {
	if len(bills) == 0 {
		return ""
	}
	line := func(kind, name string, amt float64) string {
		n := ""
		if name != "" && kind != "On Account" {
			n = "<NAME>" + xesc(name) + "</NAME>"
		}
		return fmt.Sprintf("<BILLALLOCATIONS.LIST>%s<BILLTYPE>%s</BILLTYPE><AMOUNT>%.2f</AMOUNT></BILLALLOCATIONS.LIST>", n, xesc(kind), sign*amt)
	}
	out, left := "", total
	for _, b := range bills {
		amt, kind := b.Amount, b.Type
		if kind == "" {
			kind = "Agst Ref"
		}
		if amt > left {
			amt = left
		}
		if amt < 0.005 {
			continue
		}
		out += line(kind, b.Bill, amt)
		left -= amt
	}
	if left >= 0.005 {
		out += line("On Account", "", left)
	}
	return out
}

func rawAmpersands(body string) int {
	n := 0
	for i := 0; i < len(body); i++ {
		if body[i] != '&' {
			continue
		}
		rest := body[i+1:]
		ok := false
		for _, ent := range []string{"amp;", "lt;", "gt;", "quot;", "apos;", "#"} {
			if strings.HasPrefix(rest, ent) {
				ok = true
				break
			}
		}
		if !ok {
			n++
		}
	}
	return n
}

// parseWriteResult: Tally ka jawab - kitne bane, voucher number, aur galtiyan.
func parseWriteResult(resp string) (created int, vchNo string, msgs []string) {
	root, err := parseTallyXML(resp)
	if err != nil {
		return 0, "", []string{"Tally's reply could not be read"}
	}
	var walk func(n *Node)
	walk = func(n *Node) {
		switch strings.ToUpper(n.Name) {
		case "CREATED":
			created += int(num(n.Text))
		case "VOUCHERNUMBER":
			if t := strings.TrimSpace(n.Text); t != "" && vchNo == "" {
				vchNo = t
			}
		case "LINEERROR":
			if t := strings.TrimSpace(n.Text); t != "" {
				msgs = append(msgs, t)
			}
		case "EXCEPTIONS", "ERRORS", "ALTERED", "DELETED", "CANCELLED", "IGNORED":
			if t := strings.TrimSpace(n.Text); t != "" && t != "0" {
				msgs = append(msgs, t)
			}
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	walk(root)
	return
}

// findInDayBook: is tareekh ke Day Book me party+amount ka voucher hai?
// A single attempt, with no retry or redirects. Do not use the read request helper here.
var sendWriteOnce = func(body string) (string, error) {
	tallyMu.Lock()
	defer tallyMu.Unlock()
	// 1.251: HTTP ki poori detail yaad rakho - method, URL, headers, status.
	// "Unknown Request" HTTP layer ka jawab bhi ho sakta hai, aur bina in
	// cheezon ke file se pata hi nahi chalta.
	WRITE_HTTP = fmt.Sprintf("POST http://127.0.0.1:9000/ (root path)\n  Content-Type: text/xml; charset not declared, body is UTF-8, no BOM, line endings kept as written\n  bytes sent: %d\n  raw & not part of an entity: %d\n  first bytes sent: %s",
		len(body), rawAmpersands(body), firstChars(body, 60))
	cli := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := cli.Post("http://127.0.0.1:9000", "text/xml", strings.NewReader(body))
	if err != nil {
		WRITE_HTTP += "\n  connection error: " + err.Error()
		return "", err
	}
	defer resp.Body.Close()
	WRITE_HTTP += "\n  status: " + resp.Status
	for _, h := range []string{"Content-Type", "Server", "Content-Length"} {
		if v := resp.Header.Get(h); v != "" {
			WRITE_HTTP += "\n  " + h + ": " + v
		}
	}
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("Tally returned HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if err != nil {
		return "", err
	}
	return decodeTallyBody(raw), nil
}

var WRITE_HTTP string

// saveWriteExchange: aakhri write ka request aur response, data folder me.
// Do file: tally-write-last.xml (har baar badalti hai) aur tally-write-<stamp>.xml.
func saveWriteExchange(req, resp string, perr error) {
	dir := privateDir()
	if dir == "" {
		return
	}
	stamp := time.Now().Format("20060102-150405")
	head := "<!-- Munimji: HOW IT WAS SENT -->\n"
	if WRITE_HTTP != "" {
		head += WRITE_HTTP + "\n"
	} else {
		head += "POST http://127.0.0.1:9000/ (details not recorded)\n"
	}
	// 1.251: usi waqt port zinda hai ya nahi - ek chhoti read. Isse pata
	// chalta hai ki likhne se mana hua ya port hi jawab nahi de raha.
	if probe, perr2 := tallyPostQuiet("<ENVELOPE><HEADER><VERSION>1</VERSION><TALLYREQUEST>Export Data</TALLYREQUEST><TYPE>Collection</TYPE><ID>List of Companies</ID></HEADER><BODY><DESC><STATICVARIABLES><SVEXPORTFORMAT>$$SysName:XML</SVEXPORTFORMAT></STATICVARIABLES></DESC></BODY></ENVELOPE>", "text/xml", 15*time.Second); perr2 != nil {
		head += "read check right after: Tally did not answer (" + firstChars(perr2.Error(), 120) + ")\n"
	} else {
		head += "read check right after: Tally answered " + itoa(len(probe)) + " bytes - the port is alive and reads work\n"
	}
	body := head + "\n<!-- Munimji: voucher write request (what we sent) -->\n" + req +
		"\n\n<!-- Munimji: Tally's reply (what came back) -->\n"
	if perr != nil {
		body += "<!-- no reply: " + perr.Error() + " -->\n"
	} else {
		body += resp
	}
	os.MkdirAll(dir, 0o700)
	os.WriteFile(filepath.Join(dir, "tally-write-last.xml"), []byte(body), 0o600)
	os.WriteFile(filepath.Join(dir, "tally-write-"+stamp+".xml"), []byte(body), 0o600)
	// Sirf aakhri 5 rakho - folder bharta na rahe.
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var keep []string
	for _, en := range ents {
		if strings.HasPrefix(en.Name(), "tally-write-2") && strings.HasSuffix(en.Name(), ".xml") {
			keep = append(keep, en.Name())
		}
	}
	sort.Strings(keep)
	for len(keep) > 5 {
		os.Remove(filepath.Join(dir, keep[0]))
		keep = keep[1:]
	}
}

// writePhoneEntry: ek phone entry Tally me. Caller switch pehle check karta hai.
func writePhoneEntry(e phoneEntry, how string) writeOutcome {
	writeMu.Lock()
	defer writeMu.Unlock()

	refuse := func(msg string) writeOutcome {
		return writeOutcome{OK: false, Refused: true, Message: msg}
	}

	// 1.96: demo company ke waqt Tally me kuch nahi jaata. Demo ke vouchers
	// uske asli hisaab me kabhi na pahunchein - isliye yahan se hi rok dete hain.
	if demoOn() {
		return refuse("The demo company is loaded, so nothing is written into Tally. Close the demo company first (Sync Process page) and sync your own books.")
	}

	led, err := loadWriteLedger()
	if err != nil {
		return refuse("The write journal could not be read. No voucher was sent.")
	}
	i, prior := led.find(e.ID)
	// 1.256: "pending" sirf ek nishaan hai (PC par edit hua, likha kuch nahi).
	// Use koshish nahi ginte - warna pehla hi likhna "outcome unknown" ban jaata.
	if i >= 0 && prior.state() != "pending" {
		switch prior.state() {
		case "written":
			return refuse("This entry is already in Tally" + atVoucher(prior.VoucherNo) + ". Nothing was sent again.")
		case "removed":
			return refuse("This entry went into Tally as voucher " + prior.VoucherNo + " and was later removed in Tally. Munimji will not write it again by itself. If you want it back, press \"Write it again\" on its row.")
		case "deleted":
			return refuse("This entry's voucher (" + prior.VoucherNo + ") was deleted from Tally on " + prior.DeletedAt + ". Munimji will not write it again by itself.")
		case "absent":
			if how == "auto" {
				return refuse("Only the button can retry an entry after a Day Book check.")
			}
			if how == "test" {
				return refuse("This Rs 1 test was already checked in the Day Book. Nothing was sent again.")
			}
		default:
			return writeOutcome{Unknown: true, Message: "Outcome unknown. Check this entry in Tally's Day Book before trying again."}
		}
	}
	button, auto := writeSwitches()
	// "test" raasta (Rs 1) apne aap chalta hai: isi test ke baad button on hota
	// hai, to usko button switch se pehle rokna galat hoga.
	if how != "test" && ((how == "button" && !button) || (how == "auto" && (!auto || !led.tested()))) {
		return refuse("This write route is switched off or not ready.")
	}
	if side, when := removalSide(e); side != "" {
		where := "on the PC"
		if side == "phone" {
			where = "on the phone"
		}
		return refuse("This entry was deleted " + where + " on " + when + ". It was never sent to Tally and will not be sent now.")
	}
	if e.ID == "" || e.Done {
		return refuse("This entry is no longer available for writing.")
	}
	// 2. sirf receipt aur payment
	var vchType string
	switch strings.ToLower(strings.TrimSpace(e.Type)) {
	case "receipt":
		vchType = "Receipt"
	case "payment":
		vchType = "Payment"
	case "sales":
		return refuse("Sales vouchers are not written by Munimji. Only receipts and payments.")
	case "purchase":
		// 1.116: phone se aayi purchase invoice PC par draft rehti hai, Tally me nahi jaati.
		return refuse("A purchase invoice stays as a draft here. Munimji does not write purchase vouchers into Tally.")
	default:
		return refuse("This entry is a " + e.Type + ". Munimji writes only receipts and payments.")
	}
	if e.Amount <= 0 || math.IsNaN(e.Amount) || math.IsInf(e.Amount, 0) || math.Abs(e.Amount*100-math.Round(e.Amount*100)) > 1e-6 {
		return refuse("Enter a positive amount with at most two decimal places.")
	}

	// 3. tareekh
	day := ymd(e.Date)
	if d, err := time.Parse("20060102", day); err != nil || d.Format("20060102") != day {
		return refuse("The date on this entry could not be read, so nothing was written.")
	}
	c, _ := loadVCache()
	if c.PeriodFrom != "" && day < ymd(c.PeriodFrom) {
		return refuse("This date is before the period Munimji has synced (" + niceDate(c.PeriodFrom) + "). Nothing was written.")
	}
	if c.PeriodTo != "" && day > ymd(c.PeriodTo) {
		return refuse("This date is after the period Munimji has synced (" + niceDate(c.PeriodTo) + "). Nothing was written.")
	}

	// 4. company - Tally ke apne jawab se (companyForWrite), prompt se nahi.
	company, cerr := companyForWrite()
	if cerr != nil {
		return refuse(cerr.Error() + ".")
	}

	// 4b. test company ka darwaza - sabse pehle, ledger se bhi pehle.
	if gerr := writeGate(how, company, led); gerr != nil {
		return refuse(gerr.Error() + ".")
	}

	// 5. ledgers - party aur contra dono Tally me hone chahiye
	names, err := tallyLedgerNames()
	if err != nil {
		return refuse(err.Error() + ". Nothing was written.")
	}
	partyReal, near, kind := resolveLedgerKind(names, e.Party)
	if kind == "prefix" {
		// 1.100: "Agarwal" ko chupchaap "Agarwal & Sons" mat banao. Naam
		// Tally me bilkul wahi hona chahiye - warna galat party ka voucher
		// ban sakta hai.
		return refuse("Tally has no ledger called " + e.Party + ". The closest name in Tally is " + partyReal + ". Type the exact name and send it again. Nothing was written.")
	}
	if partyReal == "" {
		if len(near) > 0 {
			if len(near) > 3 {
				near = near[:3]
			}
			return refuse("There is no single ledger in Tally for " + e.Party + ". It could be: " + strings.Join(near, ", ") + ". Nothing was written.")
		}
		return refuse("There is no ledger called " + e.Party + " in Tally. Munimji does not create ledgers. Nothing was written.")
	}
	// 1.186: paisa bank se aaya to doosri side wahi bank ledger hai, Cash nahi.
	// Naam phone ne Tally ke apne ledger list se chuna hota hai.
	// 1.341: receipt/payment par "cash ya bank" ka faisla Munimji nahi karta.
	// Pehle khaali bank ledger chupchaap Cash ban jaata tha - yaani uske paise
	// galat ledger me. Ab rukta hai aur row par chunne ko kehta hai.
	isMoneyIn := strings.EqualFold(vchType, "Receipt") || strings.EqualFold(vchType, "Payment")
	thru := strings.ToLower(strings.TrimSpace(e.Through))
	if isMoneyIn {
		if thru != "bank" && thru != "cash" && thru != "credit" {
			return refuse("This " + strings.ToLower(vchType) + " does not say whether it is cash or bank, so nothing was written. Choose cash or bank on this row, then press Write to Tally.")
		}
		// 1.351: "credit" ka matlab hi nahi hai - Receipt/Payment me paisa
		// kisi na kisi cash ya bank ledger se guzarta hai. Pehle ye chupchaap
		// Cash ban jaata tha, yaani uske paise galat ledger me.
		if thru == "credit" {
			return refuse("This " + strings.ToLower(vchType) + " says credit, but a " + strings.ToLower(vchType) + " has to move money through a bank or a cash ledger. Nothing was written. Choose cash or bank on this row, then press Write to Tally.")
		}
		if thru == "bank" && strings.TrimSpace(e.BankLedger) == "" {
			return refuse("This " + strings.ToLower(vchType) + " goes through the bank but has no bank ledger, so nothing was written. Choose the bank ledger on this row, then press Write to Tally. Munimji will not pick one for you.")
		}
	}
	contraReal, ok := "", false
	wantContra := ""
	if strings.EqualFold(strings.TrimSpace(e.Through), "bank") {
		wantContra = strings.TrimSpace(e.BankLedger)
	}
	if wantContra != "" {
		contraReal, ok = exactLedgerName(names, wantContra)
		if !ok {
			return refuse("Tally has no ledger called " + wantContra + ", so this " + strings.ToLower(vchType) + " has no other side. Nothing was written.")
		}
	} else {
		contraReal, ok = cashLedgerReal(names)
		if !ok {
			return refuse("There is no Cash ledger in Tally, so this " + strings.ToLower(vchType) + " has no other side. Nothing was written.")
		}
	}

	if partyReal == contraReal {
		return refuse("The debit and credit cannot be to the same ledger.")
	}
	// 6. voucher type company ke data me hai?
	types := knownVoucherTypes()
	realType, ok := types[strings.ToLower(vchType)]
	if !ok {
		return refuse("This company's Tally has no voucher type called " + vchType + ". Nothing was written.")
	}

	// 7. pehle se aisa voucher data me?
	if no, dup := dupInSaved(day, partyReal, e.Amount, realType); dup {
		return refuse("A " + strings.ToLower(realType) + " of " + inrText(e.Amount) + " for " + partyReal + " on " + niceDate(day) + " is already in Tally" + atVoucher(no) + ". Nothing was written again.")
	}

	for _, row := range led.Entries {
		_, v := led.find(row.EntryID)
		if v.EntryID != e.ID && v.Company == company && v.Date == day && sameName(v.Party, partyReal) && sameName(v.Type, realType) && v.Amount == e.Amount && (v.state() == "written" || v.state() == "unknown") {
			return refuse("The write journal already contains a matching voucher or unresolved attempt. Check the Day Book before entering anything.")
		}
	}
	// 1.186: bank wale receipt/payment me bank, instrument aur uska number
	// Tally ke narration me jaata hai, taaki voucher dekh ke pata chale.
	eForXML := e
	if strings.EqualFold(strings.TrimSpace(e.Through), "bank") {
		var bits []string
		if b := strings.TrimSpace(e.BankLedger); b != "" {
			bits = append(bits, b)
		}
		if i := strings.TrimSpace(e.Instrument); i != "" {
			bits = append(bits, i)
		}
		if r := strings.TrimSpace(e.InstrumentRef); r != "" {
			bits = append(bits, r)
		}
		if d := strings.TrimSpace(e.InstrumentDate); d != "" {
			bits = append(bits, d)
		}
		if len(bits) > 0 {
			note := strings.Join(bits, " ")
			if strings.TrimSpace(e.Narration) != "" {
				eForXML.Narration = strings.TrimSpace(e.Narration) + " | " + note
			} else {
				eForXML.Narration = note
			}
		}
	}
	req := writeVoucherXML(company, eForXML, realType, contraReal, partyReal)
	if err := validateTallyRequest(req); err != nil {
		return refuse("The voucher failed its checks. Nothing was sent.")
	}
	dr, cr := contraReal, partyReal
	if vchType == "Payment" {
		dr, cr = cr, dr
	}
	rec := writtenVoucher{EntryID: e.ID, Type: realType, Date: day, Party: partyReal, Amount: e.Amount, At: nowStamp(), Company: company, How: how, Debit: dr, Credit: cr, State: "unknown",
		Mapping: voucherMapping(e, realType, contraReal, e.Party, partyReal, contraReal, company)}
	// 1.256: edit ka nishaan (pending record) yahin asli record ban jaata hai -
	// do record ek entry ke nahi rehte.
	if i >= 0 && led.Entries[i].state() == "pending" {
		rec.EditedOnPC = led.Entries[i].EditedOnPC
		rec.EditNote = led.Entries[i].EditNote
		rec.EditOrigin = led.Entries[i].EditOrigin
		led.Entries[i] = rec
	} else {
		led.Entries = append(led.Entries, rec)
		i = len(led.Entries) - 1
	}
	if err := saveWriteLedger(led); err != nil {
		return refuse("The write journal could not be saved. No voucher was sent.")
	}
	// 1.258: bhejne se thik pehle ek aakhri nazar. Agar entry PC par hat gayi ya
	// badal gayi jab ye likha jaa raha tha, to voucher bahar nahi jaata - warna
	// guard sach hota hai jab chalta hai, aur uske ek pal baad jhoot.
	if cur, ok := phoneEntryByID(e.ID); ok {
		if why := entryChangedSince(e, cur); why != "" {
			rec.State = "absent"
			rec.Confirmed = ""
			led.Entries[i] = rec
			saveWriteLedger(led)
			return refuse(why)
		}
		// 1.339: jo screen se aaya aur jo inbox me hai - dono me insaan ka likha
		// kuch bhi alag nahi. To voucher inbox wali taaza copy se banta hai,
		// taaki re-seal ya status badalne se taareekh/shakal ka farq andar na aaye.
		e = cur
	}
	resp, perr := sendWriteOnce(req)
	// 1.247: har write ka poora sawaal aur poora jawab ek file me - bina iske
	// "Tally ne kya kaha" ka jawab sirf andaza hota hai.
	saveWriteExchange(req, resp, perr)
	// Raasta A: saaf receipt. Raasta B: box/khali jawab/timeout - tab Day Book
	// khud dekhte hain. Dono me code ek hi hai.
	created, no, msgs := 0, "", []string(nil)
	if perr == nil {
		created, no, msgs = parseWriteResult(resp)
	}
	// 1.263: Tally ka "created" akela kaafi nahi. 22 December ko Tally ne
	// voucher banaya aur bola bhi, par Day Book me wo nahi tha - aur usi se
	// doosra voucher bana. Ab jab tak Day Book me na dikhe, ye row "pending
	// verification" rehti hai aur dobara nahi jaati.
	if perr == nil && created == 1 && len(msgs) == 0 {
		st, dno, dmsg := settleFromDayBook(rec)
		if st == "written" {
			rec.State = "written"
			rec.Confirmed = "daybook"
			rec.VoucherNo = no
			if dno != "" {
				rec.VoucherNo = dno
			}
			rec.At = nowStamp()
			led.Entries[i] = rec
			/* 1.346: likhne ka natija phone tak wapas. Phone apni entry ke
			   document me hi dekhta hai - status "written" aur voucher ka
			   number. Bina iske phone hamesha "Pending" dikhata rehta hai. */
			if e.CloudDoc != "" {
				fbPushEntryState(e.CloudDoc, map[string]string{
					"status": "written", "written_voucher": rec.VoucherNo, "written_at": rec.At,
				})
			}
			if err := saveWriteLedger(led); err != nil {
				return writeOutcome{Unknown: true, Message: "Outcome unknown. Check this entry in Tally's Day Book before trying again."}
			}
			return writeOutcome{OK: true, VoucherNo: rec.VoucherNo, Message: "Written into Tally" + atVoucher(rec.VoucherNo) + ", checked in the Day Book."}
		}
		rec.State = "unknown"
		rec.Confirmed = "receipt"
		if no != "" {
			rec.VoucherNo = no
		}
		rec.At = nowStamp()
		led.Entries[i] = rec
		saveWriteLedger(led)
		said := "Tally answered that it created a voucher"
		if no != "" {
			said = "Tally answered that it created voucher " + no
		}
		why := dmsg
		if st == "absent" {
			why = "its Day Book for " + niceDate(rec.Date) + " does not show it"
		}
		return writeOutcome{Unknown: true, VoucherNo: no, Message: said + ", but " + why +
			". This row stays pending verification and will not be sent again. Check that voucher in Tally's Day Book."}
	}
	// Raasta B: Tally se us din ka Day Book poochho aur khud settle karo.
	state, dno, dmsg := settleFromDayBook(rec)
	why := ""
	if perr != nil {
		why = firstChars(perr.Error(), 80)
	} else if len(msgs) > 0 {
		why = firstChars(msgs[0], 90)
	}
	switch state {
	case "written":
		rec.State = "written"
		rec.Confirmed = "daybook"
		if dno != "" {
			rec.VoucherNo = dno
		}
		rec.At = nowStamp()
		led.Entries[i] = rec
		// 1.383: Raasta B ka natija bhi phone tak. Pehle sirf Raasta A push
		// karta tha, isliye Day Book se settle hui entry phone par hamesha
		// "Pending" dikhti rehti thi.
		if e.CloudDoc != "" {
			fbPushEntryState(e.CloudDoc, map[string]string{
				"status": "written", "written_voucher": rec.VoucherNo, "written_at": rec.At,
			})
		}
		if err := saveWriteLedger(led); err != nil {
			return writeOutcome{Unknown: true, Message: "Outcome unknown. Check this entry in Tally's Day Book before trying again."}
		}
		return writeOutcome{OK: true, VoucherNo: dno, Message: "Written into Tally" + atVoucher(dno) + ", checked in the Day Book."}
	case "absent":
		rec.State = "absent"
		rec.Confirmed = "daybook"
		led.Entries[i] = rec
		if err := saveWriteLedger(led); err != nil {
			return writeOutcome{Unknown: true, Message: "Outcome unknown. Check this entry in Tally's Day Book before trying again."}
		}
		m := dmsg + ". You can send it again."
		if why != "" {
			m = dmsg + ". Tally said: " + why + ". You can send it again."
		}
		return writeOutcome{OK: false, Message: m}
	}
	m := dmsg + ". Check the Tally screen on the PC before trying again."
	if why != "" {
		m = dmsg + " (Tally said: " + why + "). Check the Tally screen on the PC before trying again."
	}
	return writeOutcome{Unknown: true, Message: m}
}

func atVoucher(no string) string {
	if strings.TrimSpace(no) == "" {
		return ""
	}
	return ", voucher " + strings.TrimSpace(no)
}

func niceDate(d string) string {
	d = ymd(d)
	if len(d) != 8 {
		return d
	}
	return d[6:8] + "-" + d[4:6] + "-" + d[0:4]
}

// ---------- handlers ----------

func writeEntryHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", 405)
		return
	}
	button, _ := writeSwitches()
	if !button {
		writeJSON(w, map[string]interface{}{"ok": false, "refused": true, "message": "Writing into Tally is switched off in Settings."})
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	var found *phoneEntry
	in := loadPhoneInbox()
	for i := range in.Entries {
		if in.Entries[i].ID == body.ID {
			e := in.Entries[i]
			found = &e
		}
	}
	if found == nil {
		writeJSON(w, map[string]interface{}{"ok": false, "refused": true, "message": "That entry is not in the list any more."})
		return
	}
	out := writePhoneEntry(*found, "button")
	writeJSON(w, out)
}

// writeBatchHandler: 1.243 - "Received from phone" tab par tick ki hui entries.
// Sirf wahi likhi jaati hain jo bheji gayi hain; jo tick nahi hui wo is call me
// chhooti hi nahi. Har entry ka apna nateeja wapas jaata hai, taaki ek fail
// hone par baaki ka haal bhi screen par ho.
func writeBatchHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", 405)
		return
	}
	button, _ := writeSwitches()
	if !button {
		writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
			"message": "Writing into Tally is switched off in Settings. Nothing was sent."})
		return
	}
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(w, map[string]interface{}{"ok": false, "refused": true, "message": "The list of ticked entries could not be read."})
		return
	}
	if len(body.IDs) == 0 {
		writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
			"message": "No entry is ticked, so nothing was written."})
		return
	}
	if len(body.IDs) > 200 {
		writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
			"message": "That is more entries than this button takes at once. Tick up to 200."})
		return
	}
	in := loadPhoneInbox()
	byID := map[string]phoneEntry{}
	for _, e := range in.Entries {
		byID[e.ID] = e
	}
	type result struct {
		ID      string `json:"id"`
		OK      bool   `json:"ok"`
		Refused bool   `json:"refused"`
		Message string `json:"message"`
		Voucher string `json:"voucher"`
	}
	out := []result{}
	written, failed := 0, 0
	for _, id := range body.IDs {
		e, ok := byID[id]
		if !ok {
			out = append(out, result{ID: id, Refused: true, Message: "That entry is not in the list any more, so nothing was sent for it."})
			failed++
			continue
		}
		// Duplicate guard: writePhoneEntry itself checks the write journal by
		// entry id and refuses a second voucher. This is a second, cheaper
		// look so the screen can say it plainly without sending anything.
		if prior, done := alreadyWritten(e.ID); done {
			out = append(out, result{ID: id, OK: true, Voucher: prior.VoucherNo,
				Message: "Already in Tally" + atVoucher(prior.VoucherNo) + " - nothing was sent again."})
			written++
			continue
		}
		o := writePhoneEntry(e, "button")
		res := result{ID: id, OK: o.OK, Refused: o.Refused, Message: o.Message, Voucher: o.VoucherNo}
		if o.OK {
			written++
		} else {
			failed++
		}
		out = append(out, res)
	}
	// 1.243: jo nahi likhi gayi, uski wajah entry par hi likh do - screen par
	// row ke neeche dikhegi, aur page dobara kholne par bhi rahegi.
	if failed > 0 {
		in2 := loadPhoneInbox()
		changed := false
		for i := range in2.Entries {
			for _, res := range out {
				if in2.Entries[i].ID == res.ID && !res.OK && res.Message != "" {
					in2.Entries[i].ReviewNote = res.Message
					changed = true
				}
			}
		}
		if changed {
			savePhoneInbox(in2)
		}
	}
	msg := fmt.Sprintf("%d %s written into Tally, %d not written.", written, plural2(written, "entry", "entries"), failed)
	if written == 0 && failed > 0 {
		if failed == 1 {
			msg = "Nothing was written. The entry is still waiting."
		} else {
			msg = fmt.Sprintf("Nothing was written. All %d entries are still waiting.", failed)
		}
	}
	writeJSON(w, map[string]interface{}{"ok": failed == 0, "written": written, "failed": failed,
		"message": msg, "results": out})
}

// writeRealOneHandler: 1.246 - ek asli voucher, uski apni company me, Rs 1,
// aaj ki tareekh, aur sirf usi party ledger par jo wo khud naam le kar bataye.
// Ek hi baar: usi din ke liye journal me nishaan lag jaata hai, isliye dobara
// dabane par doosra voucher nahi banta.
func writeRealOneHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", 405)
		return
	}
	var body struct {
		Party   string `json:"party"`
		Confirm string `json:"confirm"`
		Date    string `json:"date"`
	}
	json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&body)
	party := strings.TrimSpace(body.Party)
	if party == "" {
		writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
			"message": "No party was named, so nothing was written. Type the party ledger exactly as it is in Tally."})
		return
	}
	if strings.TrimSpace(body.Confirm) != "ONE" {
		writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
			"message": "This writes a real voucher into your own books. Tick the box that says so, then press again."})
		return
	}
	day := ymd(strings.TrimSpace(body.Date))
	if len(day) != 8 {
		day = time.Now().Format("20060102")
	}
	// Ek din me ek hi: journal me usi din ka asli nishaan ho to dobara nahi.
	id := "real-rs1-" + day
	led, err := loadWriteLedger()
	if err != nil {
		writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
			"message": "The write journal could not be read, so nothing was written."})
		return
	}
	if i, v := led.find(id); i >= 0 && v.Again {
		// 1.256: usne khud "Write it again" dabaya. Ek hi baar - nishaan abhi
		// mita dete hain, taaki agla press phir se guard se guzre.
		v.Again = false
		led.Entries[i] = v
		saveWriteLedger(led)
	} else if i, v := led.find(id); i >= 0 {
		// 1.254: any earlier attempt for this date stops this card - written,
		// unknown, or one whose Day Book check found nothing. The two vouchers
		// in his books came through this hole: the first press's Day Book check
		// did not see the voucher, the app recorded "absent", and the second
		// press was allowed to send. Now it is one press per date, full stop.
		switch v.state() {
		case "written":
			writeJSON(w, map[string]interface{}{"ok": false, "refused": true, "voucher": v.VoucherNo,
				"message": "The Rs 1 voucher for this date is already in Tally" + atVoucher(v.VoucherNo) + ". Nothing was sent again."})
			return
		case "deleted", "removed":
			// 1.329: wo voucher Tally me hai hi nahi - usi date ke liye dobara
			// likhna safe hai. Row ka "Write it again" button hata diya hai,
			// isliye yahi ek button wahi kaam karta hai: nishaan hatao aur likho.
			v.Again = false
			v.State = "absent"
			led.Entries[i] = v
			saveWriteLedger(led)
		case "absent":
			writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
				"message": "An Rs 1 voucher was already sent for this date, and Tally's Day Book did not show it back. Open today's Day Book in Tally and look before anything else: this card will not send a second Rs 1 voucher for a date."})
			return
		default:
			writeJSON(w, map[string]interface{}{"ok": false, "refused": true, "unknown": true,
				"message": "An Rs 1 voucher was already sent for this date and Tally's answer was not confirmed. Check today's Day Book in Tally. This card will not send a second Rs 1 voucher for a date."})
			return
		}
	}
	e := phoneEntry{
		ID: id, From: "pc", TypedBy: "this PC", TypedAt: nowStamp(), ReceivedAt: nowStamp(),
		Type: "Receipt", TypeKey: "receipt", Date: day, Party: party, Amount: 1,
		Narration: "Rs 1 check from Munimji", Through: "cash",
	}
	out := writePhoneEntry(e, "real")
	// 1.246: Tally ne "ban gaya" kaha ho to bhi, uska apna Day Book padh kar
	// pakka karo - wahi jawab jo Rs 1 check me hai. Bina iske "written" ek
	// dawa hai, gawahi nahi.
	if out.OK {
		writeMu.Lock()
		rec, msg, saved := applySettle(e.ID)
		writeMu.Unlock()
		if !saved {
			writeJSON(w, map[string]interface{}{"ok": false, "unknown": true, "voucher_no": out.VoucherNo,
				"message": "Tally took the voucher but its Day Book did not show it back: " + msg + ". Check today's Day Book in Tally before anything else. Nothing will be sent again by itself."})
			return
		}
		// 1.254: jab Tally ne voucher liya par uska Day Book use dikhata nahi,
		// to ek hi saaf baat - na "written", na "nothing was created". Do
		// voucher isi ulti-seedhi line ke bharose bane the.
		if rec.state() != "written" {
			writeJSON(w, map[string]interface{}{"ok": false, "refused": true, "unknown": true,
				"voucher_no": out.VoucherNo,
				"message":    "Tally took the Rs 1 voucher" + atVoucher(out.VoucherNo) + ", but its Day Book for " + niceDate(day) + " did not show it back. Look at today's Day Book in Tally before anything else. This card will not send a second Rs 1 voucher for a date."})
			return
		}
		out.Message = "Written into Tally" + atVoucher(rec.VoucherNo) + ", and found again in Tally's own Day Book."
		if rec.VoucherNo != "" {
			out.VoucherNo = rec.VoucherNo
		}
		// 1.328: proof ab journal me likh do, taaki voucher delete karne par bhi rahe.
		if l2, e2 := loadWriteLedger(); e2 == nil && l2.markProven(rec.Company) {
			saveWriteLedger(l2)
		}
		// 1.326: Rs 1 ka voucher Day Book me dikh gaya - to per-entry switch khud
		// on ho jaata hai, warna owner ko Settings me jaakar use dhoondhna padta
		// hai (buttonSwitchOn pehle likha tha par kahin se bula hi nahi raha tha).
		// Automatic switch ko haath nahi lagate - wo uska apna faisla hai.
		buttonSwitchOn()
	}
	writeJSON(w, out)
}

// writeProbeHandler: 1.253 - Tally ka likhne ka darwaza khula hai ya nahi,
// bina kuch banaye. Ek hi request: canonical import envelope, par ledger ka
// naam aisa jo Tally me hai hi nahi. Teen jawab, teen matlab:
//   - field error (ledger ka naam le kar)  -> darwaza khula hai, Tally humein
//     padh raha hai; asli voucher me koi field galat hai
//   - "Unknown Request"                     -> Tally Import Data leta hi nahi
//     (ya koi modal uske import engine ko roke baitha hai)
//   - koi jawab nahi / timeout              -> wahi modal ya band darwaza
//
// Kuch banta nahi: ledger exist nahi karta, isliye voucher ban hi nahi sakta.
func writeProbeHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", 405)
		return
	}
	company, cerr := companyForWrite()
	if cerr != nil {
		writeJSON(w, map[string]interface{}{"ok": false, "message": cerr.Error()})
		return
	}
	day := time.Now().Format("20060102")
	e := phoneEntry{ID: "probe-" + day, Date: day, Party: "Munimji Probe Ledger", Amount: 1,
		Narration: "probe - nothing is created", Through: "cash"}
	body := writeVoucherXML(company, e, "Receipt", "Munimji Probe Ledger", "Munimji Probe Ledger")
	started := time.Now()
	resp, err := sendWriteOnce(body)
	elapsed := time.Since(started)
	verdict, detail := "", ""
	switch {
	case err != nil && strings.Contains(strings.ToLower(err.Error()), "timeout"):
		verdict = "no answer"
		detail = "Tally did not answer within 30 seconds. That is a modal dialog or a blocked import, not a field problem."
	case err != nil:
		verdict = "could not send"
		detail = err.Error()
	case strings.Contains(strings.ToLower(resp), "unknown request"):
		verdict = "refused whole request"
		detail = "Tally answered \"Unknown Request, cannot be processed\" to a request it could read. That is Tally refusing Import Data (or a modal holding its import engine), not a field in the voucher."
	case strings.Contains(strings.ToLower(resp), "ledger") || strings.Contains(strings.ToLower(resp), "lineerror") || strings.Contains(strings.ToLower(resp), "errors>1"):
		verdict = "door open"
		detail = "Tally read the request and answered about the ledger. Import works; the fault is in the voucher's fields."
	default:
		verdict = "answered"
		detail = "Tally answered: " + firstChars(strings.TrimSpace(resp), 300)
	}
	saveWriteExchange(body, resp, err)
	writeJSON(w, map[string]interface{}{
		"ok": verdict == "door open", "verdict": verdict, "detail": detail,
		"company": company, "ms": elapsed.Milliseconds(),
		"reply": firstChars(strings.TrimSpace(resp), 600),
	})
}

// autoWriteEntry: nothing goes into Tally on its own.
//
// 1.303: the owner's rule, in his words - "Direct tally me kuch nahi jayega".
// No timed write, no write on sync, no write when the phone approves. The only
// way into Tally is the button he presses on this PC. The function stays so the
// four call sites keep compiling, and it does nothing - a path that only exists
// behind a build tag is still a path, so the path itself is gone.
func autoWriteEntry(e phoneEntry) {}

// bankAllocXML: Tally ki bank allocation - transaction type, number, date.
func bankAllocXML(e phoneEntry, vchType, party, day string, amt float64) string {
	kind := "Others"
	switch e.Instrument {
	case "Cheque":
		kind = "Cheque"
	case "Card":
		kind = "Card"
	case "NEFT", "RTGS", "IMPS":
		if strings.EqualFold(vchType, "Receipt") {
			kind = "Inter Bank Transfer"
		} else {
			kind = "e-Fund Transfer"
		}
	}
	idate := day
	if x := ymd(e.InstrumentDate); len(x) == 8 {
		idate = x
	}
	return fmt.Sprintf("<BANKALLOCATIONS.LIST><DATE>%s</DATE><INSTRUMENTDATE>%s</INSTRUMENTDATE><TRANSACTIONTYPE>%s</TRANSACTIONTYPE><INSTRUMENTNUMBER>%s</INSTRUMENTNUMBER><PAYMENTFAVOURING>%s</PAYMENTFAVOURING><AMOUNT>%.2f</AMOUNT></BANKALLOCATIONS.LIST>",
		day, idate, kind, xesc(e.InstrumentRef), xesc(party), amt)
}
