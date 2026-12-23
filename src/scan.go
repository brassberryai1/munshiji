//go:build !console

package main

// 1.95: ek bill ya bank statement ki photo/PDF padh kar DRAFT banana.
//
// Teen baatein is file me saaf hain:
//  1. Ye switch band rehta hai jab tak owner khud on na kare aur apni key
//     na daale. Key usi PC ke private folder me rehti hai.
//  2. Jo file chuni jaati hai wo Google ke paas jaati hai. App yahi likhta
//     hai - chhupata nahi.
//  3. Scan kabhi Tally me kuch nahi likhta aur queue me bhi apne aap nahi
//     daalta: pehle draft dikhta hai, owner use theek karke khud "Add to the
//     phone entries list" dabata hai. Jo padha nahi gaya, wo khaali rehta hai -
//     andaaza lagakar number nahi bhartay.

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const scanEndpoint = "https://generativelanguage.googleapis.com/v1beta/interactions"

type scanLine struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type scanRow struct {
	Date        string  `json:"date"`
	Particulars string  `json:"particulars"`
	Debit       float64 `json:"debit"`
	Credit      float64 `json:"credit"`
	Narration   string  `json:"narration"`
}

type scanDraft struct {
	Document  string     `json:"document"` // bill | bank_statement | other
	Readable  bool       `json:"readable"`
	Problem   string     `json:"problem"`
	Party     string     `json:"party"`
	Date      string     `json:"date"`
	Amount    float64    `json:"amount"`
	Narration string     `json:"narration"`
	Type      string     `json:"type"`
	Lines     []scanLine `json:"lines"`
	Rows      []scanRow  `json:"rows"`
	Account   string     `json:"account"`
	Period    string     `json:"period"`
}

const scanSchema = `{
  "type": "object",
  "properties": {
    "document": {"type": "string", "enum": ["bill", "bank_statement", "other"]},
    "readable": {"type": "boolean"},
    "problem": {"type": "string"},
    "party": {"type": "string"},
    "date": {"type": "string"},
    "amount": {"type": "number"},
    "narration": {"type": "string"},
    "type": {"type": "string", "enum": ["Sales", "Purchase", "Receipt", "Payment", ""]},
    "lines": {"type": "array", "items": {"type": "object",
      "properties": {"label": {"type": "string"}, "value": {"type": "string"}},
      "required": ["label", "value"]}},
    "account": {"type": "string"},
    "period": {"type": "string"},
    "rows": {"type": "array", "items": {"type": "object",
      "properties": {"date": {"type": "string"}, "particulars": {"type": "string"},
        "debit": {"type": "number"}, "credit": {"type": "number"},
        "narration": {"type": "string"}},
      "required": ["date", "particulars"]}}
  },
  "required": ["document", "readable"]
}`

const scanPrompt = `Read this document from an Indian trading business.
Decide first what it is: "bill" (a supplier or sales bill / invoice), "bank_statement" (a bank account statement with rows of transactions), or "other".
Rules:
- Copy values exactly as printed. Never compute, round, guess or invent a figure. If a figure is not printed, leave it 0 or "".
- Write dates as printed on the document (DD-MM-YYYY if that is what it shows).
- For a bill: fill party (the other party's name), date, amount (the bill total, including tax if the total includes it), type (Sales if this business sold, Purchase if it bought, otherwise ""), narration (bill number and any short note), and lines (label/value pairs such as taxable, CGST, SGST, IGST, round off).
- For a bank_statement: fill account, period, and rows - one row per transaction line, with debit for money out and credit for money in. Put the particulars text in particulars. Do not invent rows.
- If the image is too blurry, cropped, or you cannot read a value with confidence: set readable=false and say plainly in problem what you could not read. Never fill a number you are not sure of.`

// scanConfigHandler: switch, key aur model. GET par haal, POST par save.
func scanConfigHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == "POST" {
		var in struct {
			On    bool   `json:"on"`
			Key   string `json:"key"`
			Model string `json:"model"`
			Clear bool   `json:"clear_key"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&in); err != nil {
			writeJSON(w, map[string]interface{}{"ok": false, "error": "could not read that"})
			return
		}
		st.mu.Lock()
		s := st.settings
		if in.Clear {
			// Key hataana = scanning band. Bina key ke switch on ka koi matlab nahi.
			s.ScanKey = ""
			s.ScanOn = false
			st.settings = s
			st.mu.Unlock()
			saveSettingsFile(s)
			writeJSON(w, map[string]interface{}{"ok": true, "saved": true})
			return
		}
		if strings.TrimSpace(in.Key) != "" {
			s.ScanKey = strings.TrimSpace(in.Key)
		}
		if strings.TrimSpace(in.Model) != "" {
			s.ScanModel = strings.TrimSpace(in.Model)
		}
		if in.On && strings.TrimSpace(s.ScanKey) == "" {
			st.mu.Unlock()
			writeJSON(w, map[string]interface{}{"ok": false,
				"error": "Paste your Gemini API key first. Without a key nothing can be read."})
			return
		}
		s.ScanOn = in.On
		st.settings = s
		st.mu.Unlock()
		saveSettingsFile(s)
		writeJSON(w, map[string]interface{}{"ok": true, "saved": true})
		return
	}
	st.mu.Lock()
	s := st.settings
	st.mu.Unlock()
	keyThere := s.ScanKey != ""
	model := s.ScanModel
	if model == "" {
		model = "gemini-flash-latest"
	}
	writeJSON(w, map[string]interface{}{
		"on": s.ScanOn, "key_saved": keyThere, "model": model,
		"last_at": s.ScanLastAt, "last_ok": s.ScanLastOK, "last_msg": s.ScanLastMsg,
	})
}

func scanNote(ok bool, msg string) {
	st.mu.Lock()
	st.settings.ScanLastOK = ok
	st.settings.ScanLastMsg = msg
	st.settings.ScanLastAt = time.Now().Format("02 Jan, 15:04")
	s := st.settings
	st.mu.Unlock()
	saveSettingsFile(s)
}

// scanCall: file Google ko bhejkar JSON wapas lena.
func scanCall(key, model, mime, b64 string) (scanDraft, error) {
	var d scanDraft
	kind := "document"
	if strings.HasPrefix(mime, "image/") {
		kind = "image"
	}
	body := map[string]interface{}{
		"model":              model,
		"system_instruction": "You read business documents for a small Indian trader. You never guess a number.",
		"input": []interface{}{
			map[string]interface{}{"type": kind, "data": b64, "mime_type": mime},
			map[string]interface{}{"type": "text", "text": scanPrompt},
		},
		"response_format": map[string]interface{}{
			"type":      "text",
			"mime_type": "application/json",
			"schema":    json.RawMessage(scanSchema),
		},
	}
	jb, _ := json.Marshal(body)
	req, err := http.NewRequest("POST", scanEndpoint, strings.NewReader(string(jb)))
	if err != nil {
		return d, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", key)
	cli := &http.Client{Timeout: 120 * time.Second}
	resp, err := cli.Do(req)
	if err != nil {
		return d, fmt.Errorf("Google could not be reached. Check the internet on this PC")
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode/100 != 2 {
		low := strings.ToLower(string(rb))
		switch {
		case resp.StatusCode == 400 && strings.Contains(low, "api key"):
			return d, fmt.Errorf("Google did not accept the API key. Check that it is the Gemini API key and that it is copied fully")
		case resp.StatusCode == 403:
			return d, fmt.Errorf("Google refused this key (403). The key may be restricted or the API may not be switched on for it")
		case resp.StatusCode == 429:
			return d, fmt.Errorf("Google said the key is over its limit for now. Try again in a few minutes")
		case resp.StatusCode >= 500:
			return d, fmt.Errorf("Google had a problem on its side. Try again in a little while")
		}
		return d, fmt.Errorf("Google said no (%d)", resp.StatusCode)
	}
	var out struct {
		Status string `json:"status"`
		Steps  []struct {
			Type    string `json:"type"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"steps"`
	}
	if err := json.Unmarshal(rb, &out); err != nil {
		return d, fmt.Errorf("Google's answer could not be read")
	}
	txt := ""
	for _, st := range out.Steps {
		if st.Type != "model_output" {
			continue
		}
		for _, c := range st.Content {
			if c.Type == "text" && strings.TrimSpace(c.Text) != "" {
				txt = c.Text
			}
		}
	}
	if txt == "" {
		return d, fmt.Errorf("Google sent no reading back")
	}
	if err := json.Unmarshal([]byte(txt), &d); err != nil {
		return d, fmt.Errorf("the reading came back in an unexpected shape")
	}
	return d, nil
}

// scanHandler: file lo, draft wapas do. Kuch bhi save nahi hota.
func scanHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		w.WriteHeader(http.StatusMethodNotAllowed)
		writeJSON(w, map[string]interface{}{"error": "POST only"})
		return
	}
	st.mu.Lock()
	on, key, model := st.settings.ScanOn, st.settings.ScanKey, st.settings.ScanModel
	st.mu.Unlock()
	if !on {
		writeJSON(w, map[string]interface{}{"ok": false,
			"error": "Scanning is switched off. Turn it on in Settings > Scanning first."})
		return
	}
	if strings.TrimSpace(key) == "" {
		writeJSON(w, map[string]interface{}{"ok": false,
			"error": "No API key is saved. Add your Gemini API key in Settings > Scanning."})
		return
	}
	if model == "" {
		model = "gemini-flash-latest"
	}
	var in struct {
		Name string `json:"name"`
		Mime string `json:"mime"`
		Data string `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 24<<20)).Decode(&in); err != nil {
		writeJSON(w, map[string]interface{}{"ok": false, "error": "That file could not be read."})
		return
	}
	if strings.TrimSpace(in.Data) == "" {
		writeJSON(w, map[string]interface{}{"ok": false, "error": "No file was chosen."})
		return
	}
	mime := strings.TrimSpace(in.Mime)
	if mime == "" {
		mime = "application/pdf"
	}
	switch {
	case strings.HasPrefix(mime, "image/"), mime == "application/pdf":
	default:
		writeJSON(w, map[string]interface{}{"ok": false,
			"error": "That kind of file cannot be read. Use a photo (JPG/PNG) or a PDF."})
		return
	}
	d, err := scanCall(key, model, mime, in.Data)
	if err != nil {
		scanNote(false, err.Error())
		writeJSON(w, map[string]interface{}{"ok": false, "error": err.Error()})
		return
	}
	if d.Lines == nil {
		d.Lines = []scanLine{}
	}
	if d.Rows == nil {
		d.Rows = []scanRow{}
	}
	note := "read a " + d.Document
	if !d.Readable {
		note = "could not read it"
	}
	scanNote(true, note+" - "+in.Name)
	writeJSON(w, map[string]interface{}{"ok": true, "draft": d, "file": in.Name})
}

// scanAcceptHandler: owner ne draft theek karke khud kaha - ab queue me.
// Yahin se Tally me kuch nahi jaata; wo alag confirm hai.
// 1.347: statement ka bank Tally ke ledger se milao. Poora naam kabhi ek jaisa
// nahi hota ("Kotak Mahindra Bank A/c XX1234" badla "Kotak Mahindra Bank"), isliye
// shabd milaye jaate hain - aur sirf Bank ya Cash group ki ledgers me.
func scanBankLedgerNames() []string {
	names, err := tallyNamesForScan()
	if err != nil || names == nil {
		return nil
	}
	groups := map[string]string{}
	for k, g := range savedLedgerGroups() {
		groups[strings.ToLower(k)] = g
	}
	for k, g := range LEDGER_PARENT {
		if groups[strings.ToLower(k)] == "" {
			groups[strings.ToLower(k)] = g
		}
	}
	out := []string{}
	for n := range names {
		g := strings.ToLower(groups[strings.ToLower(n)])
		if strings.Contains(g, "bank") || strings.Contains(g, "cash") {
			out = append(out, n)
		}
	}
	return out
}

// resolveStatementBank: ek match mila to wahi; warna jo candidate us bank ke
// lagte hain. Kuch bhi na mile to khaali - tab poora Bank/Cash list dikhta hai.
func resolveStatementBank(hint string, ledgers []string) (string, []string) {
	words := func(s string) []string {
		f := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
			return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9')
		})
		out := []string{}
		for _, w := range f {
			if len(w) >= 3 && w != "bank" && w != "ltd" && w != "limited" && w != "account" && w != "the" {
				out = append(out, w)
			}
		}
		return out
	}
	hw := words(hint)
	if len(hw) == 0 {
		return "", nil
	}
	hits := []string{}
	for _, l := range ledgers {
		lw := words(l)
		for _, a := range hw {
			for _, b := range lw {
				if a == b {
					hits = append(hits, l)
					goto next
				}
			}
		}
	next:
	}
	if len(hits) == 1 {
		return hits[0], hits
	}
	return "", hits
}

func scanAcceptHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		w.WriteHeader(http.StatusMethodNotAllowed)
		writeJSON(w, map[string]interface{}{"error": "POST only"})
		return
	}
	var in struct {
		Source  string `json:"source"` // scan_photo | scan_pdf
		Bank    string `json:"bank"`   // statement ka bank, jaise "Kotak Mahindra Bank A/c ..."
		Entries []struct {
			Type      string  `json:"type"`
			Date      string  `json:"date"`
			Party     string  `json:"party"`
			Amount    float64 `json:"amount"`
			Narration string  `json:"narration"`
		} `json:"entries"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 256<<10)).Decode(&in); err != nil || len(in.Entries) == 0 {
		writeJSON(w, map[string]interface{}{"ok": false, "error": "Nothing to add."})
		return
	}
	src := in.Source
	if src != "scan_photo" && src != "scan_pdf" && src != "purchase_invoice" {
		src = "scan_photo"
	}
	added, skipped := 0, 0
	for _, e := range in.Entries {
		party := strings.TrimSpace(e.Party)
		if party == "" || e.Amount <= 0 {
			skipped++
			continue
		}
		id := "scan-" + fmt.Sprintf("%d", time.Now().UnixNano()) + "-" + fmt.Sprintf("%d", added)
		pe := phoneEntry{
			ID: id, From: "scan", TypedBy: "scanner", TypedAt: nowStamp(),
			ReceivedAt: nowStamp(), How: "scan", Device: "this PC",
			Source: src, Status: "",
			Type: strings.TrimSpace(e.Type), Date: strings.TrimSpace(e.Date),
			Party: party, Amount: e.Amount, Narration: strings.TrimSpace(e.Narration),
			Lines: []phoneLine{{Label: "Party name", Value: party}},
		}
		// 1.347: statement se aayi entry apna bank jaanti hai. Tally me theek ek
		// ledger mile to wahin bhar do; do ya zyada mile to poochho - par sirf
		// unhi me se, aur naam bata kar.
		if b := strings.TrimSpace(in.Bank); b != "" {
			match, _ := resolveStatementBank(b, scanBankLedgerNames())
			pe.BankHint = b
			if match != "" {
				pe.Through = "bank"
				pe.BankLedger = match
			}
		}
		if _, err := addPhoneEntry(pe); err != nil {
			writeJSON(w, map[string]interface{}{"ok": false, "error": "The PC could not save it."})
			return
		}
		added++
	}
	say("Scan added to the phone entries list:", added)
	// 1.326: kuch bhi add nahi hua to ye safalta nahi hai. Pehle yahan ok:true
	// aur "Added 0" jaata tha - screen usko safalta samajh leti thi aur owner
	// ko list me kuch na milta. Ab saaf inkaar, aur wajah.
	if added == 0 {
		writeJSON(w, map[string]interface{}{"ok": false, "added": 0, "skipped": skipped,
			"error": "Nothing was added. No row had a party ledger and an amount, so nothing went into the list. Pick the ledger for each row first."})
		return
	}
	writeJSON(w, map[string]interface{}{"ok": true, "added": added, "skipped": skipped})
}
