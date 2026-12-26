// Hisab Connector - Windows exe (Go se bana)
// Tally PC pe chalta hai. SIRF localhost:9000 se baat karta hai.
// Internet se koi connection nahi karta. Koi data kisi ko nahi bhejta.
//
// Build: GOOS=windows GOARCH=amd64 go build -o Hisab-Connector.exe main.go
package main

import (
	"bufio"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	HOST          = "127.0.0.1"
	PORT          = 9000
	APP_NAME      = "Munimji"
	PRIVATE_DIR   = "Hisab-Private-Data"
	OUT_FILE      = "hisab-data.json"
	BATCHES_FILE  = "imported-batches.json"
	PBKDF2_ROUNDS = 200000
)

var BASE_DIR string

// GUI ke liye: progress aur nateeja (console me khaali rehta hai)
var PROGRESS func(step string, pct int)
var RESULT_DATA map[string]interface{}

// BS_FROM: balance sheet kis source se bana - "ledger_set" ya purani "ledgers" list.
var BS_FROM = "ledgers"

func prog(step string, pct int) {
	if PROGRESS != nil {
		PROGRESS(step, pct)
	}
}

func init() {
	exe, err := os.Executable()
	exeDir := ""
	if err == nil {
		exeDir = filepath.Dir(exe)
	} else {
		exeDir, _ = os.Getwd()
	}
	BASE_DIR = dataRoot(exeDir)
	migrateOldData(exeDir, BASE_DIR)
}

// ---------- generic XML ----------
type Node struct {
	Name  string
	Text  string
	Kids  []*Node
	Attrs map[string]string
}

func parseXML(data []byte) (*Node, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var root *Node
	var stack []*Node
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &Node{Name: t.Name.Local, Attrs: map[string]string{}}
			for _, a := range t.Attr {
				n.Attrs[strings.ToLower(a.Name.Local)] = strings.TrimSpace(a.Value)
			}
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.Kids = append(p.Kids, n)
			} else {
				root = n
			}
			stack = append(stack, n)
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].Text += string(t)
			}
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	if root == nil {
		return nil, fmt.Errorf("khaali XML")
	}
	return root, nil
}

// har wo node jiske saare bachhe leaf hain = ek row
func extractRows(root *Node) []map[string]string {
	var rows []map[string]string
	var walk func(n *Node)
	walk = func(n *Node) {
		if len(n.Kids) > 0 {
			allLeaf := true
			for _, k := range n.Kids {
				if len(k.Kids) > 0 {
					allLeaf = false
					break
				}
			}
			if allLeaf {
				row := map[string]string{}
				for _, k := range n.Kids {
					row[strings.ToLower(k.Name)] = strings.TrimSpace(k.Text)
				}
				if len(row) > 0 {
					rows = append(rows, row)
				}
				return
			}
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	walk(root)
	return rows
}

func xesc(s string) string {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

// ---------- Tally HTTP (SIRF localhost) ----------
func tallyPost(body string) (string, error) {
	return tallyPostCT(body, "text/xml")
}

type Field struct {
	Tag string
	Set string
}

func buildReportXML(report, coll, typ string, fields []Field) string {
	return customTDLRequest(report, coll, typ, fields)
}

func fetchRows(report, coll, typ string, fields []Field) ([]map[string]string, error) {
	return fetchWithFallback(report, coll, typ, fields, "", nil, false)
}

// Tally me pehle se maujood default collection ka naam
func defaultCollFor(typ string) string {
	switch typ {
	case "Company":
		return "List of Companies"
	case "Ledger":
		return "List of Ledgers"
	case "Voucher":
		return "List of Vouchers"
	case "StockItem":
		return "List of Stock Items"
	}
	return ""
}

// Tally ke classic collection ID (Header me TYPE+ID wala tareeka)
func idsFor(typ string) []string {
	switch typ {
	case "Company":
		return []string{"List of Companies", "Company Collection"}
	case "Ledger":
		return []string{"List of Ledgers", "Ledger Collection"}
	case "Voucher":
		return []string{"List of Vouchers", "Voucher Collection"}
	case "StockItem":
		return []string{"List of Stock Items", "StockItem Collection"}
	case "Bills Receivable":
		return []string{"List of Bills Receivable", "Bills Receivable Collection"}
	case "Bills Payable":
		return []string{"List of Bills Payable", "Bills Payable Collection"}
	}
	return []string{typ + " Collection"}
}

// Ek label ko chhote naam me badalna (request ke naam ke liye)
func slug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "(", "")
	s = strings.ReplaceAll(s, ")", "")
	return s
}

// Saare tareeke, achhe se kharab ke kram me:
//  1. inline-TDL collection export (asli TallyPrime pe yahi chalta hai)
//  2. Tally ki asli reports ("List of Accounts" + ACCOUNTTYPE, "Day Book")
//  3. purane collection/report shapes
//  4. Data + ID wale export (kuch Tally versions me ID report banta hai)
func variantsFor(report, coll, typ string, fields []Field, builtin string) []reqVariant {
	// Rajiv ke TallyPrime par sirf collection shape kaam karta hai
	// (TYPE=Collection + ID=<builtin collection>). Report-name wali requests
	// "Could not find Report" deti hain, isliye collection pehle aur report
	// kabhi nahi. Data-export sirf aakhri fallback hai.
	var v []reqVariant
	add := func(name, xml string) { v = append(v, reqVariant{name, xml}) }
	switch typ {
	case "Ledger":
		add("coll-ListOfLedgers", builtinColl("List of Ledgers"))
		add("coll-ListOfAccounts", builtinColl("List of Accounts"))
	case "Voucher":
		add("coll-ListOfVouchers", builtinColl("List of Vouchers"))
		add("coll-DayBook", builtinColl("Day Book"))
	case "StockItem":
		add("coll-ListOfStockItems", builtinColl("List of Stock Items"))
	case "Bills Receivable":
		add("coll-ListOfBillsReceivable", builtinColl("List of Bills Receivable"))
	case "Bills Payable":
		add("coll-ListOfBillsPayable", builtinColl("List of Bills Payable"))
	}
	if builtin != "" && builtin != "List of Accounts" {
		add("coll-"+slug(builtin), builtinColl(builtin))
	}
	add("data-"+slug(report), dataExport(report, "Data"))
	_ = fields
	_ = coll
	return v
}

func methodsToFetch(methods []string) string { return strings.Join(methods, ",") }

// Pehla tareeka jo asli rows de, wahi lete hain.
func fetchWithFallback(report, coll, typ string, fields []Field, builtin string, need []string, verbose bool) ([]map[string]string, error) {
	return fetchData(report, need, variantsFor(report, coll, typ, fields, builtin), verbose)
}

// ---------- helpers ----------
func num(s string) float64 {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return 0
	}
	low := strings.ToLower(raw)
	// "38250.00 Dr" / "38250.00 Cr" jaisa text bhi chalta hai
	var b strings.Builder
	for _, c := range raw {
		if (c >= '0' && c <= '9') || c == '.' || c == '-' || c == '+' {
			b.WriteRune(c)
		}
	}
	clean := b.String()
	if clean == "" || clean == "-" || clean == "+" {
		return 0
	}
	f, err := strconv.ParseFloat(clean, 64)
	if err != nil {
		return 0
	}
	if strings.Contains(low, "cr") && !strings.Contains(low, "dr") {
		f = -f
	}
	return f
}

func tdate(s string) (time.Time, bool) {
	if len(s) >= 8 {
		y, e1 := strconv.Atoi(s[0:4])
		m, e2 := strconv.Atoi(s[4:6])
		d, e3 := strconv.Atoi(s[6:8])
		if e1 == nil && e2 == nil && e3 == nil && m >= 1 && m <= 12 && d >= 1 && d <= 31 {
			return time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC), true
		}
	}
	return time.Time{}, false
}

func ir(x float64) int {
	if x < 0 {
		return int(x - 0.5)
	}
	return int(x + 0.5)
}

var MONTHS = []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}

// ---------- encryption (PBKDF2-HMAC-SHA256 + AES-256-CBC + HMAC) ----------
// format: JSON {hisab_enc:1, salt, iv, hmac, data} (sab base64)
// hmac = HMAC-SHA256(key2, salt||iv||ciphertext); key = PBKDF2(password), key2 = sha256("hmac"||key)

func pbkdf2SHA256(password, salt []byte, rounds, keyLen int) []byte {
	hLen := 32
	numBlocks := (keyLen + hLen - 1) / hLen
	var dk []byte
	for block := 1; block <= numBlocks; block++ {
		mac := hmac.New(sha256.New, password)
		mac.Write(salt)
		var blk [4]byte
		binary.BigEndian.PutUint32(blk[:], uint32(block))
		mac.Write(blk[:])
		u := mac.Sum(nil)
		t := make([]byte, len(u))
		copy(t, u)
		for i := 1; i < rounds; i++ {
			mac = hmac.New(sha256.New, password)
			mac.Write(u)
			u = mac.Sum(nil)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:keyLen]
}

func hmacKey(key []byte) []byte {
	h := sha256.New()
	h.Write([]byte("hmac"))
	h.Write(key)
	return h.Sum(nil)
}

type EncFile struct {
	HisabEnc int    `json:"hisab_enc"`
	Salt     string `json:"salt"`
	IV       string `json:"iv"`
	HMAC     string `json:"hmac"`
	Data     string `json:"data"`
}

func encryptJSON(plain []byte, password string) ([]byte, error) {
	salt := make([]byte, 16)
	iv := make([]byte, aes.BlockSize)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	if _, err := rand.Read(iv); err != nil {
		return nil, err
	}
	key := pbkdf2SHA256([]byte(password), salt, PBKDF2_ROUNDS, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	// PKCS7 pad
	pad := aes.BlockSize - len(plain)%aes.BlockSize
	buf := make([]byte, len(plain)+pad)
	copy(buf, plain)
	for i := len(plain); i < len(buf); i++ {
		buf[i] = byte(pad)
	}
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(buf, buf)
	mac := hmac.New(sha256.New, hmacKey(key))
	mac.Write(salt)
	mac.Write(iv)
	mac.Write(buf)
	ef := EncFile{
		HisabEnc: 1,
		Salt:     base64.StdEncoding.EncodeToString(salt),
		IV:       base64.StdEncoding.EncodeToString(iv),
		HMAC:     base64.StdEncoding.EncodeToString(mac.Sum(nil)),
		Data:     base64.StdEncoding.EncodeToString(buf),
	}
	return json.MarshalIndent(ef, "", "  ")
}

func decryptJSON(blob []byte, password string) ([]byte, error) {
	var ef EncFile
	if err := json.Unmarshal(blob, &ef); err != nil {
		return nil, fmt.Errorf("does not look like an encrypted file")
	}
	if ef.HisabEnc != 1 {
		return nil, fmt.Errorf("does not look like an encrypted file")
	}
	salt, err := base64.StdEncoding.DecodeString(ef.Salt)
	if err != nil {
		return nil, err
	}
	iv, err := base64.StdEncoding.DecodeString(ef.IV)
	if err != nil {
		return nil, err
	}
	ct, err := base64.StdEncoding.DecodeString(ef.Data)
	if err != nil {
		return nil, err
	}
	wantMAC, err := base64.StdEncoding.DecodeString(ef.HMAC)
	if err != nil {
		return nil, err
	}
	key := pbkdf2SHA256([]byte(password), salt, PBKDF2_ROUNDS, 32)
	mac := hmac.New(sha256.New, hmacKey(key))
	mac.Write(salt)
	mac.Write(iv)
	mac.Write(ct)
	if !hmac.Equal(mac.Sum(nil), wantMAC) {
		return nil, fmt.Errorf("wrong password, or the file was changed")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	if len(ct)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("the file is broken")
	}
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(ct, ct)
	pad := int(ct[len(ct)-1])
	if pad < 1 || pad > aes.BlockSize || pad > len(ct) {
		return nil, fmt.Errorf("the file is broken")
	}
	return ct[:len(ct)-pad], nil
}

// ---------- data build (tally_connector.py jaisa) ----------
// CLOUD_PLAIN: last sync ka plain payload (jo file PC par likhi gayi). GUI
// build ka cloud publish isi ko lock karke bhejta hai.
var CLOUD_PLAIN []byte

type Party struct {
	Name  string      `json:"name"`
	Dr    bool        `json:"dr"` // true = ye party hume deti hai (debtor)
	Total int         `json:"total"`
	B030  int         `json:"b0_30"`
	B3160 int         `json:"b31_60"`
	B6190 int         `json:"b61_90"`
	B90p  int         `json:"b90p"`
	Bills []BillEntry `json:"bills"`
}

// PartyPlace: party ka state/address, jo Tally ke ledger master se aaya.
type PartyPlace struct {
	State     string `json:"state,omitempty"`
	Address   string `json:"address,omitempty"`
	GSTIN     string `json:"gstin,omitempty"`
	City      string `json:"city,omitempty"`
	Pincode   string `json:"pincode,omitempty"`
	StateCode string `json:"state_code,omitempty"`
	Broker    string `json:"broker,omitempty"`
	// 1.404: party ka sampark - ledger master me jo Tally bheje (mobile/phone,
	// contact person, email). Party statement ke upar dikhta hai.
	Phone   string            `json:"phone,omitempty"`
	Contact string            `json:"contact,omitempty"`
	Email   string            `json:"email,omitempty"`
	Src     map[string]string `json:"src,omitempty"`
}

type BillEntry struct {
	Bill    string `json:"bill"`
	Date    string `json:"date"`
	Amount  int    `json:"amount"`
	Due     int    `json:"due"`
	DueDate string `json:"due_date,omitempty"` // 1.112: Tally ne di ho to
}

// debtorsFallbackParty: jab Tally bill-wise report nahi deta, tab har debtor
// ledger se ek party row. Closing ka SIGN wahi rehta hai jo Tally ne bheja -
// credit par baithi party receivables se GHATATI hai, judti nahi. 1.320 se
// pehle yahan absolute value jaati thi aur wahi 76.52 lakh ko 1.13 crore bana
// raha tha.
func debtorsFallbackParty(name string, closing float64) Party {
	return Party{Name: name, Dr: closing > 0, Total: ir(closing), B030: ir(closing), Bills: []BillEntry{}}
}

type Outstanding struct {
	Total   int            `json:"total"`
	Ageing  map[string]int `json:"ageing"`
	Parties []Party        `json:"parties"`
	// 1.320: Tally ka apna Sundry Debtors closing total, aur us jod me se kitna
	// credit-balance parties ka hai. Screen dono ek saath dikhati hai taaki
	// "1.13 crore" aur "76.52 lakh" ka farak usi screen par dikhe.
	TallyTotal  int    `json:"tally_total"`
	CreditCount int    `json:"credit_count"`
	CreditTotal int    `json:"credit_total"`
	Basis       string `json:"basis"`
}

// 1.175: Outstanding aur ageing sirf Tally ke apne group se party hain -
// debtors ke liye Sundry Debtors, creditors ke liye Sundry Creditors. Bank,
// cash, capital aur khud company ka ledger isme nahi aata. Group na mila to
// ledger bahar rehta hai, andaza nahi lagaya jaata.
func keepOutstandingGroup(o Outstanding, want string) Outstanding {
	out := Outstanding{Ageing: map[string]int{"b0_30": 0, "b31_60": 0, "b61_90": 0, "b90p": 0}, Parties: []Party{}}
	for _, p := range o.Parties {
		if !strings.EqualFold(strings.TrimSpace(groupOfLedger(p.Name)), want) {
			continue
		}
		out.Parties = append(out.Parties, p)
		out.Total += p.Total
		out.Ageing["b0_30"] += p.B030
		out.Ageing["b31_60"] += p.B3160
		out.Ageing["b61_90"] += p.B6190
		out.Ageing["b90p"] += p.B90p
	}
	return out
}

func ageBucket(days int) string {
	switch {
	case days <= 30:
		return "b0_30"
	case days <= 60:
		return "b31_60"
	case days <= 90:
		return "b61_90"
	default:
		return "b90p"
	}
}

func buildOutstanding(rows []map[string]string, today time.Time) Outstanding {
	pm := map[string]*Party{}
	// 1.203: jo bill poora chuk gaya par Tally ne use apni list me rakha hai
	// (closing 0), wo yahan yaad rehta hai - uski line "Nil" padhne ke liye.
	// Jod me uski koi rakam nahi jaati.
	zeroBills := map[string][]BillEntry{}
	for _, r := range rows {
		party := pick(r, "party", "ledgername")
		if party == "" {
			party = "Unknown"
		}
		amt := pickNum(r, "amount", "openingbalance", "billamount")
		if amt < 0 {
			amt = -amt
		}
		if amt == 0 {
			due := 0
			dstr := ""
			if bd, ok := tdate(pick(r, "billdate", "date", "billdatevalue", "billdate")); ok {
				due = int(today.Sub(bd).Hours() / 24)
				if due < 0 {
					due = 0
				}
				dstr = bd.Format("02-Jan-2006")
			}
			zeroBills[party] = append(zeroBills[party], BillEntry{Bill: pick(r, "bill", "billname", "name"), Date: dstr, Amount: 0, Due: due})
			continue
		}
		due := 0
		dstr := ""
		if bd, ok := tdate(pick(r, "billdate", "date", "billdatevalue", "billdate")); ok {
			due = int(today.Sub(bd).Hours() / 24)
			if due < 0 {
				due = 0
			}
			dstr = bd.Format("02-Jan-2006")
		}
		p, ok := pm[party]
		if !ok {
			p = &Party{Name: party}
			pm[party] = p
		}
		switch ageBucket(due) {
		case "b0_30":
			p.B030 += ir(amt)
		case "b31_60":
			p.B3160 += ir(amt)
		case "b61_90":
			p.B6190 += ir(amt)
		case "b90p":
			p.B90p += ir(amt)
		}
		p.Total += ir(amt)
		ddstr := ""
		if dd, ok := tdate(pick(r, "billduedate", "duedate", "billdue", "due")); ok {
			ddstr = dd.Format("02-Jan-2006")
		}
		p.Bills = append(p.Bills, BillEntry{Bill: pick(r, "bill", "billname", "name"), Date: dstr, Amount: ir(amt), Due: due, DueDate: ddstr})
	}
	out := Outstanding{Ageing: map[string]int{"b0_30": 0, "b31_60": 0, "b61_90": 0, "b90p": 0}}
	for name, zs := range zeroBills {
		if p, ok := pm[name]; ok {
			p.Bills = append(p.Bills, zs...)
		}
	}
	for _, p := range pm {
		out.Ageing["b0_30"] += p.B030
		out.Ageing["b31_60"] += p.B3160
		out.Ageing["b61_90"] += p.B6190
		out.Ageing["b90p"] += p.B90p
		out.Total += p.Total
		if p.Bills == nil {
			p.Bills = []BillEntry{}
		}
		out.Parties = append(out.Parties, *p)
	}
	sort.Slice(out.Parties, func(i, j int) bool { return out.Parties[i].Total > out.Parties[j].Total })
	if out.Parties == nil {
		out.Parties = []Party{}
	}
	return out
}

type NameAmt struct {
	Name   string `json:"name"`
	Amount int    `json:"amount"`
	// 10:12pm: Tally ka poora figure paise ke saath. amount gola hua hai
	// (purane screens usi ko padhte hain), exact wahi hai jo Tally ne bheja.
	// Phone balance isi se dikhata hai - 17,34,605.94 par 17,34,606 nahi.
	Exact float64 `json:"exact,omitempty"`
}

// NameAmtPaise: balance sheet ke liye, paise ke saath (NameAmt rupee me int hai).
type NameAmtPaise struct {
	Name   string  `json:"name"`
	Amount float64 `json:"amount"`
}

/*
1.182: Balance Sheet ka ek group - Tally ka apna group naam, uske andar ke

	ledger aur unka jod. Har amount Tally ka closing balance hai.
*/
type BSGroup struct {
	Group   string         `json:"group"`
	Total   float64        `json:"total"`
	Ledgers []NameAmtPaise `json:"ledgers"`
}

/*
1.182: ek ledger, uske Tally group ke saath - balance sheet ki line par

	baithane ke liye. Amount Tally ka closing balance hai, Dr ya Cr.
*/
type BSLedger struct {
	Name    string  `json:"name"`
	Group   string  `json:"group"`
	Primary string  `json:"primary"`
	Amount  float64 `json:"amount"`
	Dr      bool    `json:"dr"`
}

// Tally ke apne group, usi tarteeb me jo Tally ki balance sheet me hoti hai.
var bsGroupOrder = map[string][]string{
	"liabilities": {"Capital Account", "Loans (Liability)", "Current Liabilities", "Sundry Creditors",
		"Duties & Taxes", "Bank OD A/c", "Bank OD", "Provisions", "Profit & Loss A/c", "No group in Tally"},
	"assets": {"Fixed Assets", "Current Assets", "Sundry Debtors", "Cash & Bank", "Stock in Hand",
		"Loans & Advances (Asset)", "Investments", "Misc. Expenses (Asset)", "No group in Tally"},
}

// bsGroupList: ek taraf ke groups, Tally ki tarteeb me, phir baaki naam se.
func bsGroupList(side string, m map[string]*BSGroup) []BSGroup {
	out := []BSGroup{}
	if m == nil {
		return out
	}
	rank := func(name string) int {
		for i, g := range bsGroupOrder[side] {
			if strings.EqualFold(g, name) {
				return i
			}
		}
		return 500
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		ri, rj := rank(keys[i]), rank(keys[j])
		if ri != rj {
			return ri < rj
		}
		return keys[i] < keys[j]
	})
	for _, k := range keys {
		g := m[k]
		if g.Ledgers == nil {
			g.Ledgers = []NameAmtPaise{}
		}
		sort.Slice(g.Ledgers, func(i, j int) bool { return g.Ledgers[i].Amount > g.Ledgers[j].Amount })
		out = append(out, *g)
	}
	return out
}

type MonthAmt struct {
	Month  string `json:"month"`
	Amount int    `json:"amount"`
}
type StockRow struct {
	Item  string `json:"item"`
	Qty   string `json:"qty"`
	Rate  int    `json:"rate"`
	Value int    `json:"value"`
	// 1.176: Tally jo bheje wahi - group, unit aur opening. Na bheje to khaali,
	// aur screen saaf keh deti hai ki Tally ne nahi bheja.
	Group   string `json:"group,omitempty"`
	Unit    string `json:"unit,omitempty"`
	Opening string `json:"opening,omitempty"`
}
type TBRow struct {
	Name  string `json:"name"`
	Group string `json:"group"`
	Dr    int    `json:"dr"`
	Cr    int    `json:"cr"`
}
type ExpGroup struct {
	Group   string    `json:"group"`
	Ledgers []NameAmt `json:"ledgers"`
}
type VchRow struct {
	Type string `json:"type"`
	No   string `json:"no"`
	Date string `json:"date"`
	// 1.302: the phone reads every date from date_iso. The recent list carried
	// only "date" (28-Nov-2026), so on a snapshot that had nothing else the
	// dashboard added up to zero and the balance tiles fell back to 31-Mar.
	DateISO string `json:"date_iso"`
	Party   string `json:"party"`
	Amount  int    `json:"amount"`
	// 1.302: and without its own lines the amount check had nothing to compare.
	// Same shape as VoucherFull, from the same parser.
	Ledgers []VLine `json:"ledgers,omitempty"`
	Items   []VItem `json:"items,omitempty"`
}

// RECENT_TOTAL: is sync me kitne voucher the (recent_vouchers me sirf 25).
var RECENT_TOTAL int

func exportData(encrypted bool, password string) error {
	today := time.Now()
	// 1.228: ek sync, ek sign faisla (signs.go). Iske bina pichle sync ka
	// faisla is sync par chipak jaata.
	resetBookSign()
	var errs []string
	if IMPORT_FILE != "" {
		say("[OK] Reading a Tally export file, no live request.")
	} else {
		say("Trying to reach Tally (localhost:9000)...")

		_, pingErr := tallyPost(builtinColl("List of Companies"))
		if pingErr != nil {
			say()
			say("[ERROR] Could not connect to Tally.")
			say("Reason:", pingErr)
			say()
			say("Check:")
			say("  1. Is TallyPrime open with a company loaded?")
			say("  2. F1 > Settings > Connectivity > Client/Server me")
			say("     is 'TallyPrime acts as' = Server and Port = 9000?")
			say("Ye screenshot Instinct ko WhatsApp pe bhej do.")
			return pingErr
		}
		say("[OK] Connected to Tally.")
		prog("Connected to Tally", 5)
	}
	company := CUR_COMPANY
	if IMPORT_FILE == "" {
		if c, _ := detectCompany(true); c != "" {
			company = c
			CUR_COMPANY = c
		}
	}
	SYNC_LOG = nil
	SIGN_LINE_DOC, SIGN_LINE_INV = 0, 0
	STOCK_GROUPS = map[string]string{}
	// 1.194: stock ka asli jawab bhi har sync par khaali - purana jawab naye
	// sync me nahi ghusna chahiye.
	STOCK_REPLY_XML = ""
	SYNC_RAW = nil
	FORM_INFO = nil
	BUSY = false
	WALK_STOPPED_DATE = ""
	INC_WALK_OK = false
	INC_DAYS_OK = map[string]bool{}
	// 1.383: HIST_ONLY ka faisla planRun se pehle hota hai (server.go). Yahan
	// reset karne se history-only ka nishaan sync ke beech me ud jaata tha.
	st.mu.Lock()
	HIST_FROM = strings.TrimSpace(st.settings.HistFrom)
	st.mu.Unlock()
	CACHE_USED = 0
	SYNC_ANSWERED, SYNC_NOROWS, SYNC_ERRORS, SYNC_UNPARSED = 0, 0, 0, 0
	// Period: pehle jo app me chuna gaya, warna company ka apna period.
	// Company ka apna period hi asli hai; koi period hard-code nahi hota.
	// 1.124: pehle from-date ko current financial year tak utha diya jaata tha,
	// isliye 2023 se pehle ka data kabhi nahi aata tha. Ab company ke apne
	// STARTINGFROM se hi shuru hota hai. Poori history ek sync me nahi aati -
	// Day Book din-dar-din padhta hai, to purane din thodi-thodi baar me bharte
	// hain (daybookfix.go), aur naya data pehle aata hai.
	if PERIOD_FROM != "" && PERIOD_TO != "" {
		pf := PERIOD_FROM
		if FROM_DATE == "" {
			FROM_DATE = pf
		}
		if TO_DATE == "" {
			TO_DATE = PERIOD_TO
		}
		if FROM_DATE == pf && TO_DATE == PERIOD_TO {
			PERIOD_SOURCE = "from the Tally company"
		}
	}
	if TO_DATE == "" || FROM_DATE == "" {
		// Company period nahi mila: tab hi current financial year, aur box me
		// saaf likha jaata hai ki ye guess hai.
		fy, ft := currentFY()
		if FROM_DATE == "" {
			FROM_DATE = fy
		}
		if TO_DATE == "" {
			TO_DATE = ft
		}
		PERIOD_SOURCE = "current financial year (Tally did not give the company period)"
	}
	if PERIOD_SOURCE == "" {
		PERIOD_SOURCE = "chosen in the app"
	}
	booksFrom := FROM_DATE
	if company == "" {
		// 1.52: naam na mile to banate nahi. Jo asli naam pichhle sync se pata
		// hai wahi rakhte hain, warna khaali - taaki write ka raasta saaf
		// keh sake ki company pata nahi.
		company = lastKnownCompany()
		if company != "" {
			sayf("[OK] Company: %s (from the last sync; Tally did not give the name this time) | Period: %s to %s (%s)\n", company, FROM_DATE, TO_DATE, PERIOD_SOURCE)
		} else {
			sayf("[OK] Period: %s to %s (%s) | company name not known yet\n", FROM_DATE, TO_DATE, PERIOD_SOURCE)
		}
	} else {
		sayf("[OK] Company: %s | Period: %s to %s (%s)\n", company, FROM_DATE, TO_DATE, PERIOD_SOURCE)
		prog("Company: "+company, 10)
	}

	if IMPORT_FILE == "" && isOffline() {
		return errors.New(T(msgClosed))
	}
	// Sirf report names. Galat report name ka jawab saaf error hota hai aur
	// Tally me koi popup nahi aata; collection ID popup laa sakta hai.
	var stopMsg string
	reports := []string{"Day Book", "Sales Register", "Purchase Register", "Ledger Vouchers", "List of Accounts", "Trial Balance", "Stock Summary"}
	got := map[string][]map[string]string{}
	var answered []string
	importNote := ""
	// Plan C pehle: TallyPrime ka ODBC server, koi envelope nahi.
	if IMPORT_FILE == "" && (runtime.GOOS == "windows" || os.Getenv("HISAB_ODBC_FAKE") != "") {
		for _, l := range odbcProbe() {
			logSync(l)
		}
	}
	if IMPORT_FILE != "" {
		importNote = importTallyFile(got, &answered)
		if CUR_COMPANY != "" {
			company = CUR_COMPANY
		}
	}
	busyNote := false
	for _, rn := range reports {
		if IMPORT_FILE != "" || stopMsg != "" {
			break
		}
		if BUSY {
			busyNote = true
			break
		}
		// Day Book: pehle ek din ka probe (SVCURRENTDATE), phir din-dar-din.
		// Yahi raasta 9 Dec 2026 ko Rajiv ke TallyPrime par chala (357 voucher).
		var rows []map[string]string
		var bytes int
		var raw string
		var silent bool
		var msg string
		var err error
		// 1.146: Sales/Purchase Register par kuch TallyPrime khaali jawab deta
		// hai (Rajiv ke PC par 2928 bytes, koi row nahi). Jab Day Book khud
		// voucher de raha hai, in do requests ka koi kaam nahi - sirf do
		// bekaar lines aur do mare hue report. Tab inhe maanga hi nahi jaata.
		if (rn == "Sales Register" || rn == "Purchase Register") && !SHOW_REGISTER_AUDIT && len(got["Day Book"]) > 0 {
			if !REG_SKIPPED {
				logSync("Sales and Purchase Register are not asked for: the Day Book already carried the vouchers from this Tally")
				REG_SKIPPED = true
			}
			continue
		}
		if rn == "Day Book" {
			rows = dayBookRoute()
			if len(rows) > 0 {
				SYNC_ANSWERED++
				got[rn] = rows
				answered = append(answered, fmt.Sprintf("%s %d rows", rn, len(rows)))
				prog(fmt.Sprintf("%s: %d rows", rn, len(rows)), 45)
			} else {
				prog("Day Book: nothing", 25)
			}
			continue
		}
		t0 := time.Now()
		rows, bytes, raw, silent, msg, err, _ = reportTrial(rn, []string{"data"})
		elapsed := " " + secsText(time.Since(t0).Seconds())
		if raw != "" {
			SYNC_RAW = append(SYNC_RAW, rn+":\n"+raw)
		}
		// Balances ka saboot: jo request gayi aur jo jawab aaya, jaisa tha.
		if rn == "List of Accounts" || rn == "Trial Balance" {
			balDiagAdd(rn, LAST_REQ, raw, msg, len(rows), elapsed)
		}
		if silent {
			stopMsg = rn + ": " + errLine(err, msg)
			logSync(rn + ": " + fmt.Sprint(bytes) + " bytes, stopped - " + errLine(err, msg))
			say("[STOP] " + stopMsg)
			break
		}
		if len(rows) > 0 {
			SYNC_ANSWERED++
			logSync(shortLine(rn, bytes, len(rows), msg, errLine(err, msg)) + elapsed)
			got[rn] = rows
			answered = append(answered, fmt.Sprintf("%s %d rows", rn, len(rows)))
			sayf("[OK] %s: %d rows\n", rn, len(rows))
			prog(fmt.Sprintf("%s: %d rows", rn, len(rows)), 25)
		} else {
			SYNC_NOROWS++
			if msg != "" {
				SYNC_ERRORS++
			} else {
				SYNC_UNPARSED++
			}
			logSync(shortLine(rn, bytes, 0, msg, errLine(err, msg)) + elapsed)
			sayf("[--] %s: %s\n", rn, errLine(err, msg))
			prog(rn+": nothing", 20)
		}
	}
	if busyNote {
		logSync("Other reports skipped this sync: Tally did not answer the Day Book request, so it was left alone.")
	}
	// 1.108: group chain - ek koshish, guard ke saath. Fail ho to chhod do.
	// 1.140: pehle wahi shakal jo chalte hue Tally tools bhejte hain - ek
	// COLLECTION, TYPE Group, FETCH ke saath, aur group ka balance bhi. Wo na
	// chale to built-in List of Groups, phir report wala raasta.
	GROUP_CLOSING = map[string]string{}
	GROUP_BALANCES = 0
	GROUP_FETCH_NOTE = ""
	gFetch, nFetch, noteFetch := readGroupsByFetch()
	gBuiltin, nBuiltin, noteBuiltin := map[string]string{}, 0, ""
	if nFetch == 0 {
		gBuiltin, nBuiltin, noteBuiltin = readGroupChainOnce()
	}
	switch {
	case nFetch > 0:
		GROUP_PARENTS = gFetch
		GROUP_CHAIN_NOTE = fmt.Sprintf("Group fetch sent %d groups", nFetch)
		logSync(fmt.Sprintf("Groups: fetch sent %d groups with their parents", nFetch))
		if GROUP_BALANCES > 0 {
			logSync(fmt.Sprintf("Groups: fetch also sent a closing balance for %d of them", GROUP_BALANCES))
		} else if GROUP_FETCH_NOTE != "" {
			logSync("Groups: " + GROUP_FETCH_NOTE)
		}
	case nBuiltin > 0:
		GROUP_PARENTS = gBuiltin
		GROUP_CHAIN_NOTE = ""
		logSync(fmt.Sprintf("Groups: Tally sent %d groups with their parents", nBuiltin))
		logSync("Groups: the fetch request did not answer - " + noteFetch)
	default:
		GROUP_PARENTS = map[string]string{}
		GROUP_CHAIN_NOTE = noteFetch + " | " + noteBuiltin
		logSync("Groups: " + GROUP_CHAIN_NOTE)
	}
	// 1.137: balances ka pehla raasta ab Trial Balance export hai (quirks #5,
	// #5a). Collection se closing balance bade book me khaali aata hai aur
	// poore book ka pull Tally ko jam kar deta hai, isliye collection sirf
	// chhote book ke liye bachta hai - SMALL_BOOK_LEDGERS se kam ledger.
	var tbRows []TBRowOne
	if brows, tnote := readBalancesByReport(); len(brows) > 0 {
		tbRows = brows
		logSync(fmt.Sprintf("Balances: Trial Balance export sent %d ledgers with a closing balance", len(brows)))
	} else if tnote != "" {
		logSync("Balances: Trial Balance export - " + tnote)
	}
	// 1.149: export ki lines Tally ke primary group hain (Capital Account,
	// Current Assets ...) to wo ledger nahi - unse Tally ki shakal ke
	// Balance Sheet / P&L / Trial Balance bante hain (tallyreport.go), aur
	// ledger balance ka raasta alag chalta hai. Pehle yahi group "ledger"
	// ban kar parties ke saath mil jaate the.
	if len(tbRows) > 0 {
		names := make([]string, 0, len(tbRows))
		for _, r := range tbRows {
			names = append(names, r.Name)
		}
		if tbIsGroupSummary(names, GROUP_PARENTS) {
			logSync(fmt.Sprintf("Balances: the Trial Balance export carried %d primary groups (Capital Account, Current Assets ...), not ledgers - they make Tally's own report layout and are not used as ledger balances", len(tbRows)))
			tbRows = nil
		}
	}
	TALLY_REPORT = TallyReport{}
	if TB_RAW != "" {
		TALLY_REPORT = readTallyReport(GROUP_PARENTS)
		if TALLY_REPORT.OK {
			logSync(fmt.Sprintf("Reports: Tally layout built from %d primary groups - Trial Balance Dr %.2f Cr %.2f, nett profit %.2f, Balance Sheet %.2f / %.2f", len(TALLY_REPORT.Groups), TALLY_REPORT.TBDr, TALLY_REPORT.TBCr, TALLY_REPORT.NetProfit, TALLY_REPORT.LiabTotal, TALLY_REPORT.AssetTotal))
		}
		for _, n := range TALLY_REPORT.Notes {
			logSync("Reports: " + n)
		}
	}
	// 1.146: Tally ka Trial Balance export kabhi poora ledger list nahi deta -
	// sirf upar ke group. Rajiv ke PC par 222 ledger wali company ka export 10
	// row ka aaya (2723 bytes). Usi ko ledger list maan lena har screen ka
	// hisaab bigaad deta hai, isliye itne kam row par uski jagah ledger list
	// ke apne closing balance chalte hain.
	ledgerCount := len(got["List of Accounts"])
	if len(tbRows) > 0 && ledgerCount > 0 && len(tbRows)*2 < ledgerCount {
		logSync(fmt.Sprintf("Balances: the Trial Balance export carried %d rows against %d ledgers in the book, so it is a group summary, not a ledger list; the ledger list's own closing balances are used instead", len(tbRows), ledgerCount))
		tbRows = nil
	}
	if len(tbRows) > 0 {
		got["Trial Balance"] = tbRowsAsLedgerRows(tbRows)
	}
	ledgers := got["List of Accounts"]
	balFrom := "List of Accounts"
	if len(tbRows) > 0 {
		ledgers = got["Trial Balance"]
		balFrom = "the Trial Balance export"
	}
	// 1.160: "List of Accounts" Tally ka built-in hai - usme balance maanga hi
	// nahi ja sakta. Agar uski rows bina balance ki hain, balance ek COLLECTION
	// + FETCH se maanga jaata hai (wahi shakal jo groups ke liye chalti hai).
	if rowsHaveBalances(ledgers) == 0 {
		if fr, fnote := readLedgersByFetch(); len(fr) > 0 && rowsHaveBalances(fr) > 0 {
			ledgers = fr
			balFrom = "a ledger fetch that asks for the closing balance"
			logSync(fmt.Sprintf("Balances: the ledger list carried no closing balance, so the ledger fetch was used - %d ledgers, %d with a balance", len(fr), rowsHaveBalances(fr)))
		} else if fnote != "" {
			logSync("Balances: the ledger list carried no closing balance, and " + fnote)
		}
	}
	if len(ledgers) == 0 {
		ledgers = got["Trial Balance"]
		balFrom = "Trial Balance"
	}
	// Chhota book = SMALL_BOOK_LEDGERS se kam ledger. Sirf tab collection ke
	// closing balance par bharosa, warna wahi whole-book pull ban jaata hai
	// jisse Tally jam hota hai.
	//
	// 1.139: pehle yahan line likhi jaati thi ki collection ka balance nahi
	// liya ja raha, aur uske baad wahi balance screen par chala jaata tha. Ab
	// ek hi sach hai: limit se zyada ledger hone par collection ke closing
	// balance hata diye jaate hain (naam rehte hain, group ke liye), aur
	// BALANCE_SOURCE khaali - yaani jo line log me hai, wahi screen par hai.
	collectionTooBig := balFrom == "List of Accounts" && len(ledgers) > SMALL_BOOK_LEDGERS
	if collectionTooBig {
		// 1.383: bade book par pehle asli balance maango, seedha hatao nahi.
		logSync(fmt.Sprintf("Balances: the collection carried %d ledgers, more than the %d this app takes from the collection, so the ledger balance fetch is used instead", len(ledgers), SMALL_BOOK_LEDGERS))
		if fr, fnote := readLedgersByFetch(); len(fr) > 0 && rowsHaveBalances(fr) > 0 {
			got := rowsHaveBalances(fr)
			ledgers = fr
			balFrom = "a ledger fetch that asks for the closing balance"
			collectionTooBig = false
			logSync(fmt.Sprintf("Balances: the ledger fetch gave %d ledgers, %d with a closing balance", len(fr), got))
			if got < len(fr) {
				logSync(fmt.Sprintf("Balances: %d of those %d ledgers came back without a closing balance - Tally sent none for them", len(fr)-got, len(fr)))
			}
		} else {
			if fnote != "" {
				logSync("Balances: " + fnote)
			}
			logSync(fmt.Sprintf("Balances: no closing balance could be read for this %d-ledger book, so balances are left out - names and groups are complete", len(ledgers)))
			ledgers = namesWithoutBalances(ledgers)
			balFrom = ""
		}
	}
	// Closing balance: sirf wahi raasta jo Day Book par saabit hua - Tally ke
	// apne report id ke saath, date static variable ke saath. Kuch bhi answer
	// na kare to ledgers khaali rehte hain aur screen par balance nahi aata.
	BALANCE_SOURCE, BALANCE_PROBE = "", ""
	if len(ledgers) > 0 && balFrom != "" {
		BALANCE_SOURCE, BALANCE_PROBE = balFrom, "answered"
		logSync(fmt.Sprintf("Balances: Tally sent closing balances from its %s report (%d ledgers)", balFrom, len(ledgers)))
	} else if SYNC_ANSWERED > 0 && !isOffline() {
		if brows, bsrc := probeBalances(); len(brows) > 0 {
			ledgers = balancesAsLedgerRows(brows)
			BALANCE_SOURCE = bsrc
		}
	} else if isOffline() {
		BALANCE_PROBE = "offline"
	}
	// 1.205: opening wahi ek shakal se, jahan bhi closing mila ho. Pehle yeh
	// sirf probeBalances me tha, jo report ke jawab aane par chalta hi nahi -
	// isliye opening ka sawaal kabhi jaata hi nahi tha.
	// 1.228: quick sync ne balances jaan-boojh kar chhode hain to opening ki
	// teen request phir se nahi bheji jaati - warna har chhote sync par 2-3
	// request, har ek 12 second tak.
	if askBalanceFields() && !isOffline() && BALANCE_PROBE != "skipped" {
		// 1.219: opening na mile to purani achhi copy bachi rahe - usse
		// found=false se kabhi nahi badalte.
		if n := fetchLedgerOpenings(); n == 0 {
			if c := carryOpeningsFromSaved(); c > 0 {
				logSync(fmt.Sprintf("Openings: this sync could not read openings from Tally, so the %d openings saved earlier are kept", c))
			}
		} else {
			logSync(fmt.Sprintf("Openings: Tally sent an opening for %d ledgers", n))
		}
	} else {
		if c := carryOpeningsFromSaved(); c > 0 {
			logSync(fmt.Sprintf("Openings: Tally was not asked for openings in this sync, so the %d openings saved earlier are kept", c))
		}
	}
	// 1.235: opening ki read ne kya kaha - screen ke liye ek line me.
	OPENINGS_SENT, OPENINGS_TOTAL, OPENINGS_NOTE = tb4OpeningCount(ledgers, OPENING_ATTEMPTS)
	// 1.230: opening wali alag read ko ledger rows tak pahunchao. Pehle wo
	// sirf LEDGER_OPENINGS map me baithi rehti thi, isliye dashboard, trial
	// balance aur balance sheet opening dekhte hi nahi the.
	if len(LEDGER_OPENINGS) > 0 && len(ledgers) > 0 {
		filled := 0
		for _, r := range ledgers {
			if strings.TrimSpace(pick(r, "openingbalance", "opening_balance", "openingbal")) != "" {
				continue
			}
			k := openingKey(pick(r, "name", "ledgername"))
			if v, ok := LEDGER_OPENINGS[k]; ok && strings.TrimSpace(v) != "" {
				r["openingbalance"] = v
				filled++
			}
		}
		if filled > 0 {
			logSync(fmt.Sprintf("Openings: %d ledgers got their opening from Tally's opening read", filled))
		}
	}
	if collectionTooBig && BALANCE_SOURCE == "" && BALANCE_PROBE == "" {
		BALANCE_PROBE = fmt.Sprintf("this book has %d ledgers, and Tally gave no closing balance for them in this sync (the collection and the ledger balance fetch both came back without one)", len(ledgers))
		logSync("Balances: " + BALANCE_PROBE)
	}
	// 1.130: ledger ka group wahin se jahan se ledger aata hai. Balances wali
	// report ledger ka group nahi deti; List of Ledgers deti hai. Ek hi
	// koshish, aur na mile to jo hai wahi chalta hai - screen par wajah likhi
	// jaati hai, andaza nahi lagaya jaata.
	LEDGER_FIELD_COUNT = ledgerFieldCensus(ledgers)
	LEDGER_ROWS_SEEN = len(ledgers)
	if len(ledgers) > 0 {
		if g, n, note := readLedgerParentsOnce(); n > 0 {
			setLedgerParent(g)
			LEDGER_PARENT_NOTE = ""
			LEDGER_GROUP_FROM = "the ledger list"
			logSync(fmt.Sprintf("Ledger groups: Tally sent %d ledgers with their group", n))
		} else {
			// 1.135: built-in collection ne group nahi diya. Pehle wahi request
			// us shakal me bhejo jo Tally ke apne Database Loader tool ki export
			// definition me hai - COLLECTION + NATIVEMETHOD, aur ledger ke saath
			// Parent/_PrimaryGroup. Uske baad hi ODBC.
			// Pehle wahi report jo tool bhejta hai (Ledger), phir Group.
			// 1.140: pehle COLLECTION + FETCH (jo chalte hue tools bhejte
			// hain), phir report, phir NATIVEMETHOD wali collection.
			gn, nn, gnote := readLedgerParentsByFetch()
			if nn == 0 {
				gn, nn, gnote = readParentsByReport("Ledger", false)
			}
			if nn == 0 {
				gn, nn, gnote = readLedgerParentsNative()
			}
			if nn > 0 {
				setLedgerParent(gn)
				LEDGER_PARENT_NOTE = ""
				LEDGER_GROUP_FROM = "the ledger list (Parent/_PrimaryGroup)"
				logSync(fmt.Sprintf("Ledger groups: native request sent %d ledgers with their group", nn))
				if gp, ng, _ := readParentsByReport("Group", true); ng > 0 {
					GROUP_PARENTS = gp
					GROUP_CHAIN_NOTE = fmt.Sprintf("Group report sent %d groups", ng)
					logSync("Ledger groups: group report sent " + itoa(ng) + " groups")
				} else if gp, ng, _ := readGroupsNative(); ng > 0 {
					GROUP_PARENTS = gp
					GROUP_CHAIN_NOTE = fmt.Sprintf("Group collection sent %d groups", ng)
					logSync("Ledger groups: group collection sent " + itoa(ng) + " groups")
				}
			} else if g2, n2, note2 := readLedgerParentsODBC(); n2 > 0 {
				setLedgerParent(g2)
				LEDGER_PARENT_NOTE = ""
				LEDGER_GROUP_FROM = "Tally's ODBC server"
				logSync(fmt.Sprintf("Ledger groups: ODBC sent %d ledgers with their group", n2))
			} else {
				setLedgerParent(map[string]string{})
				LEDGER_PARENT_NOTE = note + " | " + gnote + " | " + note2
				LEDGER_GROUP_FROM = ""
				logSync("Ledger groups: " + LEDGER_PARENT_NOTE)
			}
		}
		filled := 0
		for _, r := range ledgers {
			if strings.TrimSpace(pick(r, "parent", "parentgroup", "primarygroup")) != "" {
				continue
			}
			n := strings.ToLower(strings.TrimSpace(pick(r, "name", "ledgername")))
			if n == "" {
				continue
			}
			if g := LEDGER_PARENT[n]; g != "" {
				r["parent"] = g
				filled++
			}
		}
		if filled > 0 {
			logSync(fmt.Sprintf("Ledger groups: %d ledgers got their group from the ledger list", filled))
		}
		// 1.160: jo ab bhi bina group ke hain, unhe Tally se naam se poochho.
		// Bulk jawab me na aaye to bhi ek ledger ka parent mil jaata hai.
		if got2, still := fillParentsByName(ledgers); got2 > 0 {
			logSync(fmt.Sprintf("Ledger groups: %d ledgers got their group by asking Tally for that ledger by name", got2))
			if len(still) > 0 {
				logSync("Ledger groups: even after asking by name, no group for: " + strings.Join(still, ", "))
			}
		}
		// 1.147: kitne ledger bina group ke reh gaye, aur kaun - ek line me.
		// Isse pata chalta hai ki wo sach me bina group ke hain ya hamari
		// padhai me chhoot rahe hain. Rajiv ke PC par 191 / 222 aaya tha.
		withGroup, without := 0, []string{}
		for _, r := range ledgers {
			n := strings.TrimSpace(pick(r, "name", "ledgername"))
			if n == "" {
				continue
			}
			if strings.TrimSpace(pick(r, "parent", "parentgroup", "primarygroup")) != "" {
				withGroup++
				continue
			}
			if len(without) < 5 {
				without = append(without, n)
			}
		}
		if len(without) > 0 || withGroup > 0 {
			line := fmt.Sprintf("Ledger groups: %d of %d ledgers in the list carry a group", withGroup, len(ledgers))
			if len(without) > 0 {
				line += "; without one, for example: " + strings.Join(without, ", ")
			}
			logSync(line)
		}
		// 1.139: teen haal alag alag. Root ka nishan ("Primary") khaali kiya
		// jaata hai - wo asli root hai. Lekin jo group Tally ne bheja aur
		// Tally ki hi group list me nahi hai, wo root nahi hai: wo unresolved
		// hai. Uska text jaisa hai waisa rehta hai, ledger unclassified rehta
		// hai, aur screen ek line me wajah likhti hai. Warna missing group
		// export chup-chaap figures ko ek taraf se doosri taraf le jaata.
		PARENT_UNRESOLVED = markUnresolvedParents(ledgers, GROUP_PARENTS)
		PARENT_UNRESOLVED_NOTE = ""
		if len(PARENT_UNRESOLVED) > 0 {
			PARENT_UNRESOLVED_NOTE = unresolvedNote(PARENT_UNRESOLVED)
			logSync("Ledger groups: " + PARENT_UNRESOLVED_NOTE)
		}
	}
	vchRows := got["Day Book"]
	// 1.200: amount ka faisla poore sync par ek baar - Day Book din-din par
	// aata hai, isliye parse karte waqt faisla ho hi nahi sakta. Yahan, dedup
	// se pehle, taaki har row par evidence poori ho.
	if n := finalizeAmounts(vchRows); n > 0 {
		logSync(fmt.Sprintf("Amounts: %d voucher(s) left without an amount - the same figure appeared on many vouchers with no ledger lines to check it against, which is the shape of a running balance, not a voucher amount", n))
	}
	// 1.172: Tally ka Day Book kisi book me har voucher ki ek row deta hai,
	// aur kisi me har ledger line ki alag row - ek hi voucher do-teen baar.
	// Us par jod lene se Receipts ka figure total se bada ho jaata tha (Rajiv
	// ke PC par 41 crore receipts, jab poore book ka jod 2.83 crore tha).
	// Isliye ek hi voucher ek hi baar gina jaata hai: date + number + type.
	vchRows, VCH_DEDUP = dedupDayBook(vchRows)
	if VCH_DEDUP > 0 {
		logSync(fmt.Sprintf("Vouchers: the Day Book listed %d rows that were the same voucher again (one row per ledger line), so they were counted once - %d vouchers left", VCH_DEDUP, len(vchRows)))
	}
	// Incremental: pehle se saved vouchers + is run me aaye naye. Poora saal
	// dobara nahi kheenchna padta, aur purana data kabhi nahi khota.
	if SYNC_MODE == "incremental" {
		if c, ok := loadVCache(); ok && len(c.Vouchers) > 0 && sameCompany(c.Company, company) {
			vchRows = mergeCache(c, vchRows)
			CACHE_USED = len(c.Vouchers)
			if !INC_WALK_OK && !INC_SKIP {
				logSync("Day Book did not answer this run - kept the " + itoa(len(c.Vouchers)) + " vouchers already saved")
			}
		}
	}
	if len(vchRows) == 0 {
		vchRows = append(append([]map[string]string{}, got["Sales Register"]...), got["Purchase Register"]...)
	}
	// 1.58: register ka apna jod - milaan ke liye, vouchers ke jod se alag.
	REG_AUDIT = map[string]interface{}{}
	for _, nm := range []string{"Sales Register", "Purchase Register"} {
		sum, n := 0.0, 0
		for _, r := range got[nm] {
			if r["_shape"] == "dsp" {
				sum += amtOf(pick(r, "closingbalance", "closingbalanceamount", "amount"))
				n++
			}
		}
		if n > 0 {
			REG_AUDIT[nm] = map[string]interface{}{"sum": sum, "rows": n}
		}
	}
	// Report display rows voucher nahi hote; unhe voucher list me na lo.
	kept := vchRows[:0]
	for _, r := range vchRows {
		if r["_shape"] != "dsp" {
			kept = append(kept, r)
		}
	}
	vchRows = kept
	// 1.439: pichhla saal Tally se hi maanga jaata hai (ek extra request, poora
	// period, din me ek baar) - pehle sirf un rows se andaza lagta tha jo is
	// sync me aa gayi hon. Fail ho to sync nahi rukta, screen wajah likhti hai.
	if FROM_DATE != "" && IMPORT_FILE == "" && !BUSY {
		PREV_YEAR = prevYearFromTally(FROM_DATE)
		if len(PREV_YEAR.Months) > 0 {
			logSync(fmt.Sprintf("Previous year: %d months read from Tally for %s to %s", len(PREV_YEAR.Months), PREV_YEAR.From, PREV_YEAR.To))
		} else if PREV_YEAR.Note != "" {
			logSync("Previous year: " + PREV_YEAR.Note)
		}
	}
	// 1.407: range se bahar ki rows hatne se pehle, pichhle 12 mahino ki sales
	// ka mahine-war jod - dashboard ka "last year" tooltip isi se milata hai.
	SALES_MONTHLY_PREV = prevYearSalesMonthly(vchRows, FROM_DATE)
	if PREV_YEAR.Source == "tally" && len(PREV_YEAR.Months) > 0 {
		// Tally ne khud jo bheja wahi sach hai; andaza peeche.
		prev := []MonthAmt{}
		for _, m := range PREV_YEAR.Months {
			prev = append(prev, MonthAmt{Month: m.Month, Amount: int(math.Round(m.Sales))})
		}
		SALES_MONTHLY_PREV = prev
	}
	if len(SALES_MONTHLY_PREV) > 0 {
		logSync(fmt.Sprintf("Sales last year: %d months found in this sync for %s (used only for the dashboard's last-year comparison)", len(SALES_MONTHLY_PREV), prevYearWindow(FROM_DATE)))
	}
	// 1.138: quirks #6 - register apna date filter kabhi kabhi nahi maanta aur
	// poora saal bhej deta hai. Jo rows range se bahar hain unhe yahin hata
	// diya jaata hai, taaki har screen ek hi period dikhaye.
	if len(vchRows) > 0 && FROM_DATE != "" && TO_DATE != "" {
		if in, dropped := inRange(vchRows, FROM_DATE, TO_DATE); dropped > 0 {
			vchRows = in
			logSync(fmt.Sprintf("Vouchers: %d rows were outside %s to %s and were left out (Tally's register sent them anyway)", dropped, FROM_DATE, TO_DATE))
		}
	}
	// 1.148: broker ka naam voucher ke apne field se (Brokerage screen).
	if len(vchRows) > 0 {
		fetchBrokerNames(vchRows)
	}
	// 1.160: Outstanding Tally ki apni report se - pehle Bills Receivable /
	// Bills Payable (bill-wise), phir Group Summary, phir ledger balances.
	recRows, payRows := readOutstandingOnce()
	var stockRows []map[string]string
	entryRows := got["Ledger Vouchers"]
	dashNote := ""
	if importNote != "" {
		dashNote = importNote
	} else if len(answered) > 0 {
		// 4:24pm: kaun si report ne kitni rows di - yeh diagnostics hai, normal
		// user ke dashboard par nahi. Advanced on ho tabhi.
		st.mu.Lock()
		adv := st.settings.Advanced
		st.mu.Unlock()
		if adv {
			dashNote = "Reports that answered: " + strings.Join(answered, ", ") + "."
		}
	} else {
		dashNote = "No report name returned rows on this Tally."
	}
	if len(entryRows) == 0 {
		dashNote += " Bank receipts and payments are counted by voucher type; no report gave voucher ledger entries, so the bank ledger is not confirmed."
	}
	// 1.321: sign ka faisla dashboard se PEHLE. Pehle buildDash kaccha balance
	// padh leta tha, isliye Balance Sheet aur Schedule III me Cash/Debtors ulti
	// taraf aate the aur screen par use dobara palatna padta tha.
	if flip, sgnNote := applySignConvention(ledgers); true {
		BALANCE_SIGN_FIXED = flip
		BALANCE_SIGN_NOTE = sgnNote
		logSync(sgnNote)
	}
	dash := buildDash(vchRows, ledgers, entryRows, dashNote)
	if len(GROUP_PARENTS) > 0 {
		dash["group_parents"] = GROUP_PARENTS
		dash["groups_read"] = len(GROUP_PARENTS)
	}
	if PARENT_UNRESOLVED_NOTE != "" {
		dash["parents_unresolved"] = PARENT_UNRESOLVED
		dash["parents_unresolved_note"] = PARENT_UNRESOLVED_NOTE
	}
	if GROUP_CHAIN_NOTE != "" {
		dash["groups_note"] = GROUP_CHAIN_NOTE
	}
	if GROUP_BALANCES > 0 {
		dash["group_closing"] = GROUP_CLOSING
		dash["group_balances"] = GROUP_BALANCES
	}
	if GROUP_FETCH_NOTE != "" {
		dash["group_balances_note"] = GROUP_FETCH_NOTE
	}
	// books ke andar bhi, taaki ledger_groups ke saath hi rahe.
	if b, ok := dash["books"].(map[string]interface{}); ok {
		if len(GROUP_PARENTS) > 0 {
			b["group_parents"] = GROUP_PARENTS
			b["groups_read"] = len(GROUP_PARENTS)
		}
		if PARENT_UNRESOLVED_NOTE != "" {
			b["parents_unresolved"] = PARENT_UNRESOLVED
			b["parents_unresolved_note"] = PARENT_UNRESOLVED_NOTE
		}
		if GROUP_CHAIN_NOTE != "" {
			b["groups_note"] = GROUP_CHAIN_NOTE
		}
	}
	// 1.62: is run ke ank - Sync screen inhi ko dikhata hai.
	SYNC_VOUCHERS = len(vchRows)
	SYNC_WITH_LINES = 0
	for _, r := range vchRows {
		if pick(r, "_ledgers") != "" {
			SYNC_WITH_LINES++
		}
	}

	// ---- ledgers ----
	var tb []TBRow
	var cashBank, salesLed, purchLed, incomeLines []NameAmt
	var debtorsFB, creditorsFB []Party
	expMap := map[string][]NameAmt{}
	plLedgers := 0
	// 1.112: Tally ke jawab me ledger ke andar uske UDF/field ki rows bhi aa
	// jaati hain. Unka "name" field ka label hota hai ("Primary Mobile No.")
	// aur parent ledger ka group - isliye wo Sales Accounts ke andar ₹0 ki
	// nakli rows ban jaati thin. Asli ledger row ke paas closing balance hota
	// hai; jab jawab me kahin balance aa hi raha hai, tab bina balance wali
	// row ledger nahi ho sakti. Jis jawab me balance hi nahi, wahan ye rok
	// lagti hi nahi.
	balRows := 0
	hasBal := rowHasBalance
	for _, r := range ledgers {
		if hasBal(r) {
			balRows++
		}
	}
	// Vouchers me jo ledger naam aaye, wahi asli ledgers ka saboot hai.
	VCH_LEDGER_NAMES = map[string]bool{}
	for _, v := range vchRows {
		for k, val := range v {
			kl := strings.ToLower(k)
			if !(strings.Contains(kl, "ledger") || kl == "party" || kl == "partyname") {
				continue
			}
			if n := strings.ToLower(strings.TrimSpace(val)); n != "" && len(n) < 120 {
				VCH_LEDGER_NAMES[n] = true
			}
		}
	}
	seenLed := map[string]bool{}
	partyPlace := map[string]PartyPlace{}
	// 1.159: kaunsa ledger kis primary group par baitha - ginti ke saath.
	placedOn := map[string]int{}
	unplaced := 0
	unplacedGroups := []string{}
	bsTrace := []string{}
	debtorsTallyTotal, debtorsCreditCount, debtorsCreditTotal := 0, 0, 0
	for _, r := range ledgers {
		name := pick(r, "name", "ledgername")
		parent := pick(r, "parent", "parentgroup", "primarygroup")
		if name == "" {
			continue
		}
		primary := primaryOf(parent)
		pl := strings.ToLower(primary)
		if !isLedgerRow(r, balRows) {
			continue
		}
		if k := strings.ToLower(name) + "|" + strings.ToLower(parent); seenLed[k] {
			continue
		} else {
			seenLed[k] = true
		}
		closing := pickNum(r, "closing", "closingbalance", "closingbalanceamount")
		dr, cr := 0, 0
		if closing > 0 {
			dr = ir(closing)
		} else if closing < 0 {
			cr = ir(-closing)
		}
		tb = append(tb, TBRow{Name: name, Group: parent, Dr: dr, Cr: cr})
		// 1.112: party ka state/address, sirf agar Tally khud bheje. Jo nahi
		// bheja, wo khaali rehta hai - jagah ka block tab dikhta hi nahi.
		// 1.203: ledger master me jo mila wo hi - aur jo nahi mila wo khaali
		// rehta hai, taaki screen bata sake ki Tally me hai hi nahi.
		{
			pp := PartyPlace{
				State:     pick(r, "statename", "state", "partystate", "state_name"),
				Address:   pick(r, "address", "address1", "addressline1", "addressline"),
				GSTIN:     pick(r, "partygstin", "gstin", "gstno", "gstnumber", "gstregistrationnumber"),
				City:      pick(r, "city", "partycity", "town"),
				Pincode:   pick(r, "pincode", "pin", "pincode_no"),
				StateCode: pick(r, "statecode", "state_code", "gststatecode"),
				Phone:     pick(r, "ledgermobile", "mobile", "mobileno", "ledgerphone", "phone", "phoneno"),
				Contact:   pick(r, "ledgercontact", "contactperson", "contact"),
				Email:     pick(r, "email", "ledgeremail", "emailid"),
			}
			if pp.State != "" || pp.Address != "" || pp.GSTIN != "" || pp.City != "" || pp.Pincode != "" || pp.StateCode != "" ||
				pp.Phone != "" || pp.Contact != "" || pp.Email != "" {
				partyPlace[name] = pp
			}
		}
		// 1.320: Sundry Debtors ke neeche har ledger ka SIGNED closing - yahi
		// Tally ka apna total hai. Credit par baithi party isme se ghatati hai,
		// jud nahi jaati.
		if inGroupChain(parent, "sundry debtors") {
			debtorsTallyTotal += ir(closing)
			if closing < 0 {
				debtorsCreditCount++
				debtorsCreditTotal += -ir(closing)
			}
		}
		abs := ir(closing)
		if abs < 0 {
			abs = -abs
		}
		cbYes, cbRoute := cashBankVerdict(name, parent)
		if cbRoute == "name fallback" {
			logSync(fmt.Sprintf("Bank screen: %s taken as cash/bank by its name - its group %q was not in Tally's group list", name, parent))
		}
		if !cbYes && (strings.Contains(strings.ToLower(name), "bank") || strings.Contains(strings.ToLower(name), "cash")) {
			logSync(fmt.Sprintf("Bank screen: %s is NOT counted as cash/bank - its group %q is not a bank group", name, parent))
		}
		switch {
		case cbYes:
			cashBank = append(cashBank, NameAmt{Name: name, Amount: ir(closing), Exact: closing})
			// 1.198: opening aur closing dono usi ledger row se, jahan Tally ne
			// bheje. List aur detail ek hi read se padhein - do jagah do figure
			// nahi.
			// 1.228: "Tally ne opening bheja hi nahi" aur "opening 0 hai" do
			// alag baatein hain. Pehle dono yahan 0 ban jaate the, aur Bank
			// screen ek jhootha "Opening Rs 0.00 Dr" dikhati thi.
			opTxt, opSent := openingForRow(r)
			op := num(opTxt)
			// 1.198: yahan KACCHA closing jaata hai - sign flip Bank screen
			// khud lagata hai (ledgerrange.go). Bina iske flip wale book me
			// closing do baar palat kar ulti taraf chala jaata.
			rawClose := closing
			if v, ok := SIGN_RAW_CLOSING[name]; ok {
				rawClose = v
			}
			CASHBANK_OC[name] = [2]float64{op, rawClose}
			if opSent {
				CASHBANK_HAS_OP[name] = true
			}
		// 1.156: group ka naam bilkul "Sundry Debtors" hona zaroori nahi -
		// Rajiv ke yahan party uske apne sub-group ke neeche baithti hai.
		// Ab poori chain dekhi jaati hai, wahi tarah jisse cash/bank.
		case inGroupChain(parent, "sundry debtors") && len(recRows) == 0:
			// 1.320: pehle yahan ABSOLUTE value jaati thi, isliye credit par
			// baithi party (advance, ya ulta balance) receivables me JUD jaati
			// thi. Rajiv ke book par yahi 76.52 lakh ko 1.13 crore bana raha
			// tha. Ab wahi signed figure jaata hai jo Tally ne bheja.
			debtorsFB = append(debtorsFB, debtorsFallbackParty(name, closing))
		case inGroupChain(parent, "sundry creditors") && len(payRows) == 0:
			creditorsFB = append(creditorsFB, Party{Name: name, Dr: false, Total: abs, B030: abs, Bills: []BillEntry{}})
		// 1.159: group ka naam bilkul Tally ka primary group hona zaroori nahi.
		// Chain par chadh kar primary group dekha jaata hai.
		case pl == "sales accounts":
			salesLed = append(salesLed, NameAmt{Name: name, Amount: abs})
			plLedgers++
			placedOn[primary]++
		case pl == "purchase accounts":
			purchLed = append(purchLed, NameAmt{Name: name, Amount: abs})
			plLedgers++
			placedOn[primary]++
		case pl == "direct expenses" || pl == "indirect expenses":
			// expMap ki chaabi display naam se hai (totalDirect/totalIndirect
			// usi naam se padhte hain), isliye primary ka asli case rakha jaata
			// hai - lowercase kar diya to jod 0 ho jaata tha.
			key := primary
			if key == "" {
				key = parent
			}
			expMap[key] = append(expMap[key], NameAmt{Name: name, Amount: abs})
			plLedgers++
			placedOn[primary]++
		case strings.Contains(pl, "income"):
			incomeLines = append(incomeLines, NameAmt{Name: name, Amount: abs})
			plLedgers++
			placedOn[primary]++
		}
	}
	sort.Slice(cashBank, func(i, j int) bool { return cashBank[i].Amount > cashBank[j].Amount })

	// ---- outstanding ----
	var debtors, creditors Outstanding
	if len(recRows) > 0 {
		debtors = buildOutstanding(recRows, today)
		debtors.Basis = "bills"
	} else {
		debtors = Outstanding{Ageing: map[string]int{"b0_30": 0, "b31_60": 0, "b61_90": 0, "b90p": 0}, Parties: debtorsFB}
		for _, p := range debtorsFB {
			debtors.Total += p.Total
			debtors.Ageing["b0_30"] += p.Total
		}
	}
	if len(payRows) > 0 {
		creditors = buildOutstanding(payRows, today)
	} else {
		creditors = Outstanding{Ageing: map[string]int{"b0_30": 0, "b31_60": 0, "b61_90": 0, "b90p": 0}, Parties: creditorsFB}
		for _, p := range creditorsFB {
			creditors.Total += p.Total
			creditors.Ageing["b0_30"] += p.Total
		}
	}

	// 1.175: dono taraf wahi group niyam.
	debtors = keepOutstandingGroup(debtors, "sundry debtors")
	creditors = keepOutstandingGroup(creditors, "sundry creditors")
	// 1.321: party ka baaki Tally ke ledger closing se; bill sirf umar batate hain.
	debtors = matchLedgerBalances(debtors, ledgers, "sundry debtors", true, today)
	creditors = matchLedgerBalances(creditors, ledgers, "sundry creditors", false, today)

	// 1.320: screen par Tally ka apna total saath dikhaya jaata hai - jod aur
	// Tally ke closing total ka farak, aur us farak me credit-balance parties
	// ka hissa. Isse "1.13 crore" aur "76.52 lakh" wahi screen par samjhate hain.
	debtors.TallyTotal = debtorsTallyTotal
	debtors.CreditCount = debtorsCreditCount
	debtors.CreditTotal = debtorsCreditTotal

	// 1.162: Outstanding ke bill-wise rows desktop screen tak pahunchte hain.
	// Pehle ye rows banti thin aur screen unhe padhti hi nahi thi - wo apna
	// jod vouchers se dobara banati thi. Isliye Tally ka bill data bekaar
	// pada rehta tha.
	bw := false
	for _, p := range debtors.Parties {
		if len(p.Bills) > 0 {
			bw = true
		}
	}
	for _, p := range creditors.Parties {
		if len(p.Bills) > 0 {
			bw = true
		}
	}
	dash["outstanding"] = map[string]interface{}{
		"debtors":   debtors,
		"creditors": creditors,
		"billwise":  bw,
		"note":      OUTSTANDING_NOTE,
	}

	// ---- vouchers: monthly + recent ----
	type ym struct{ y, m int }
	salesM := map[ym]float64{}
	purchM := map[ym]float64{}
	type rv struct {
		VchRow
		d time.Time
	}
	var recent []rv
	for _, r := range vchRows {
		d, ok := tdate(pick(r, "date", "voucherdate"))
		if !ok {
			continue
		}
		amt := pickNum(r, "amount", "voucheramount")
		if amt < 0 {
			amt = -amt
		}
		if amt == 0 {
			continue
		}
		typ := strings.ToLower(pick(r, "type", "vouchertypename", "vchtype"))
		k := ym{d.Year(), int(d.Month())}
		// 1.95: mahine ka jod type ke naam se nahi, usi andaze se jisse
		// dashboard ginta hai. Uske voucher "GST INVOICE" aur "InterState
		// Purchase" hote hain, seedhe "sales"/"purchase" nahi - isliye phone ke
		// month-wise jod aur "recent" list khaali rehte the.
		view := inferView(typ)
		switch view {
		case "sales":
			salesM[k] += amt
		case "purchase":
			purchM[k] += amt
		}
		// 1.228: pehle sirf sales/purchase/journal is list me aate the, isliye
		// receipts, payments aur delivery notes gayab rehte the - aur screen ka
		// title phir bhi "every voucher Tally sent" kehta tha. Ab har voucher
		// aata hai; list 25 ki hai, aur wahi 25 screen par likha bhi jaata hai.
		recent = append(recent, rv{VchRow{
			Type:    pick(r, "type", "vouchertypename", "vchtype"),
			No:      pick(r, "no", "vouchernumber"),
			Date:    d.Format("02-Jan-2006"),
			DateISO: d.Format("2006-01-02"),
			Party:   pick(r, "party", "partyledgername", "ledgername"),
			Amount:  ir(amt),
			// 1.302: the recent list now carries the voucher's own lines, so the
			// phone's amount check has something to compare on a recent-only sync.
			Ledgers: vLinesOf(r),
			Items:   vItemsOf(r),
		}, d})
	}
	mkMonthly := func(m map[ym]float64) []MonthAmt {
		var keys []ym
		for k := range m {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			if keys[i].y != keys[j].y {
				return keys[i].y < keys[j].y
			}
			return keys[i].m < keys[j].m
		})
		out := []MonthAmt{}
		for _, k := range keys {
			out = append(out, MonthAmt{Month: fmt.Sprintf("%s %d", MONTHS[k.m-1], k.y), Amount: ir(m[k])})
		}
		return out
	}
	salesMonthly := mkMonthly(salesM)
	purchMonthly := mkMonthly(purchM)
	sort.Slice(recent, func(i, j int) bool { return recent[i].d.After(recent[j].d) })
	var recentOut []VchRow
	for i, r := range recent {
		if i >= 25 {
			break
		}
		recentOut = append(recentOut, r.VchRow)
	}
	if recentOut == nil {
		recentOut = []VchRow{}
	}
	// 1.228: kitne voucher the aur kitne is list me - screen dono bataye.
	RECENT_TOTAL = len(recent)

	// ---- stock ----
	// 1.129: Stock Summary DSP envelope me aata hai, generic rows me nahi.
	// Generic parse khaali ho to raw reply se seedha padho.
	if len(stockRows) == 0 {
		if dsp := stockRowsFromRaw(); len(dsp) > 0 {
			stockRows = dsp
			logSync(fmt.Sprintf("Stock: read %d items from Tally's own stock reply", len(dsp)))
		}
	}
	var stock []StockRow
	for _, r := range stockRows {
		v := pickNum(r, "value", "closingvalue", "amount")
		if v < 0 {
			v = -v
		}
		if v == 0 {
			continue
		}
		_, unit := dspQtyNum(pick(r, "qty", "closingbalance", "closingqty"))
		if u := pick(r, "unit", "baseunits", "unitname"); u != "" {
			unit = u
		}
		stock = append(stock, StockRow{
			Item:    pick(r, "item", "stockitemname", "name"),
			Qty:     pick(r, "qty", "closingbalance", "closingqty"),
			Rate:    ir(pickNum(r, "rate", "closingrate")),
			Value:   ir(v),
			Group:   pick(r, "group", "parent", "stockgroup", "stockgroupname"),
			Unit:    unit,
			Opening: pick(r, "openingbalance", "openingqty", "openingvalue", "opbal"),
		})
	}
	sort.Slice(stock, func(i, j int) bool { return stock[i].Value > stock[j].Value })
	// 1.198: har item ke saath uska Tally group. Stock Summary apne aap group
	// nahi bhejti, isliye Tally ki apni stock list se naam ke hisaab se bhara
	// jaata hai - jis item ka group wahan nahi mila, wo khaali rehta hai.
	if len(stock) > 0 {
		if gm := stockGroupMap(); len(gm) > 0 {
			filled := 0
			for i := range stock {
				if strings.TrimSpace(stock[i].Group) != "" {
					continue
				}
				if g := gm[strings.ToLower(strings.TrimSpace(stock[i].Item))]; g != "" {
					stock[i].Group = g
					filled++
				}
			}
			if filled > 0 {
				logSync(fmt.Sprintf("Stock: group added to %d of %d items from Tally's stock list", filled, len(stock)))
			}
		}
	}
	// 1.198: pehle 50 par chup-chaap kat diya jaata tha, aur total un hi rows ka
	// jod hota hai jo screen par hain - to kata hua item total se bhi bahar
	// chala jaata. Ab poori list jaati hai: koi item na chhutey, aur total
	// har item ka ho.
	if stock == nil {
		stock = []StockRow{}
	}

	// ---- pnl ----
	sumNA := func(a []NameAmt) int {
		s := 0
		for _, x := range a {
			s += x.Amount
		}
		return s
	}
	totalSales := sumNA(salesLed)
	totalPurch := sumNA(purchLed)
	totalDirect := sumNA(expMap["Direct Expenses"])
	totalIndirect := sumNA(expMap["Indirect Expenses"])
	otherIncome := sumNA(incomeLines)
	gross := totalSales + otherIncome - totalPurch - totalDirect
	net := gross - totalIndirect
	pnlIncome := []NameAmt{}
	if totalSales > 0 {
		pnlIncome = append(pnlIncome, NameAmt{Name: "Sales Accounts", Amount: totalSales})
	}
	pnlIncome = append(pnlIncome, incomeLines...)
	pnlExpense := []NameAmt{}
	if totalPurch > 0 {
		pnlExpense = append(pnlExpense, NameAmt{Name: "Purchase Accounts", Amount: totalPurch})
	}
	pnlExpense = append(pnlExpense, NameAmt{Name: "Direct Expenses", Amount: totalDirect}, NameAmt{Name: "Indirect Expenses", Amount: totalIndirect})

	// ---- expenses ----
	var expGroups []ExpGroup
	var gnames []string
	for g := range expMap {
		gnames = append(gnames, g)
	}
	sort.Strings(gnames)
	for _, g := range gnames {
		expGroups = append(expGroups, ExpGroup{Group: g, Ledgers: expMap[g]})
	}
	if expGroups == nil {
		expGroups = []ExpGroup{}
	}

	// ---- balance sheet (approx) ----
	// 1.172: Tally ke primary group ke naam. Pehle sirf kuch naam the, isliye
	// "Loans (Liability)", "Branch/Divisions", "Suspense A/c", "Misc. Expenses
	// (Asset)" aur "Profit & Loss A/c" me baithe ledger chup-chaap chhoot jaate
	// the - dono taraf ka antar wahi banta tha.
	liabGroups := map[string]bool{"capital account": true, "reserves & surplus": true, "secured loans": true,
		"unsecured loans": true, "current liabilities": true, "sundry creditors": true, "duties & taxes": true,
		"provisions": true, "loans (liability)": true, "branch/divisions": true, "suspense a/c": true,
		"profit & loss a/c": true, "profit and loss a/c": true}
	assetGroups := map[string]bool{"fixed assets": true, "investments": true, "current assets": true,
		"stock-in-hand": true, "sundry debtors": true, "cash-in-hand": true, "bank accounts": true,
		"deposits (asset)": true, "loans & advances (asset)": true, "misc. expenses (asset)": true}
	// 1.172: balance sheet paise tak - pehle rupee me round hota tha, isliye
	// 1,24,710.90 jaisa antar sheet par 1,24,711 ban jata tha aur asli antar
	// dikhta hi nahi tha.
	liabMap := map[string]float64{}
	assetMap := map[string]float64{}
	bsOn := map[string]int{}
	/* 1.182: balance sheet ko Tally ke apne group ke hisaab se do taraf -
	   group ka total aur uske andar ke ledger. Har figure Tally ka apna
	   closing balance hai; sirf jod humara hai, aur screen par likha hai. */
	bsGroups := map[string]map[string]*BSGroup{}
	/* 1.182: balance sheet ke liye har ledger apne Tally group ke saath, signed.
	   Dr = dhan (asset), Cr = dena (liability). Isi se dono screen ek hi
	   statement banati hain. */
	bsLedgerRows := []BSLedger{}
	for _, r := range ledgers {
		name := pick(r, "name", "ledgername")
		if name == "" {
			continue
		}
		// 1.159: chain par chadh kar primary group - Rajiv ke apne group naam
		// yahan tak pahunchte hain, warna dono taraf kuch nahi ginta tha.
		rawGroup := pick(r, "parent", "parentgroup", "primarygroup")
		pl := strings.ToLower(primaryOf(rawGroup))
		// 1.172: har ledger ki asli group aur uski jagah - sirf pehle 40,
		// taaki poore saal ke sync me log na bhare. Isse hisab ki asli group
		// naam milte hain, andaza nahi lagana padta.
		if len(bsTrace) < 40 {
			side := "skipped"
			if liabGroups[pl] {
				side = "liabilities"
			} else if assetGroups[pl] {
				side = "assets"
			}
			cb := "cashbank no"
			if isCashBankGroup(rawGroup) || strings.Contains(strings.ToLower(name), "bank") || strings.Contains(strings.ToLower(name), "cash") {
				cb = "cashbank YES"
			}
			if a, _, ok := balOf(pick(r, "closingbalance", "closing_balance", "balance")); ok {
				bsTrace = append(bsTrace, fmt.Sprintf("BS ledger: %s | group %q | primary %q | %s | %.2f | %s", name, rawGroup, pl, side, a, cb))
			} else {
				bsTrace = append(bsTrace, fmt.Sprintf("BS ledger: %s | group %q | primary %q | %s | no balance | %s", name, rawGroup, pl, side, cb))
			}
		}
		if !liabGroups[pl] && !assetGroups[pl] {
			unplaced++
			if len(unplacedGroups) < 12 {
				seen := false
				for _, g := range unplacedGroups {
					if g == pl {
						seen = true
					}
				}
				if !seen {
					unplacedGroups = append(unplacedGroups, pl)
				}
			}
			continue
		}
		// 1.132: side balance se aata hai, group se nahi. Pehle abs() lagta tha,
		// isliye bank ka credit (overdraft) assets par chala jaata tha aur dono
		// taraf kabhi nahi milte the. Debit = assets, credit = liabilities.
		amt, dr, ok := balOf(pick(r, "closingbalance", "closing_balance", "balance"))
		if !ok || amt == 0 {
			continue
		}
		side := "liabilities"
		if dr {
			side = "assets"
			assetMap[name] += math.Round(amt*100) / 100
		} else {
			liabMap[name] += math.Round(amt*100) / 100
		}
		grp := strings.TrimSpace(rawGroup)
		if grp == "" {
			grp = "No group in Tally"
		}
		if bsGroups[side] == nil {
			bsGroups[side] = map[string]*BSGroup{}
		}
		g := bsGroups[side][grp]
		if g == nil {
			g = &BSGroup{Group: grp}
			bsGroups[side][grp] = g
		}
		g.Total += math.Round(amt*100) / 100
		g.Ledgers = append(g.Ledgers, NameAmtPaise{Name: name, Amount: math.Round(amt*100) / 100})
		bsLedgerRows = append(bsLedgerRows, BSLedger{
			Name: name, Group: grp, Primary: strings.TrimSpace(pl),
			Amount: math.Round(amt*100) / 100, Dr: dr,
		})
		bsOn[pl]++
	}
	bsLedgers := len(liabMap) + len(assetMap)
	// 1.159: agli baar ek screenshot hi bata dega ki ledger kis primary group
	// par baitha - isliye dono taraf ki ginti log me likhi jaati hai.
	logSync(fmt.Sprintf("Balances: %d ledgers placed on a primary group for the statements - %s", bsLedgers, primaryList(bsOn)))
	for _, t := range bsTrace {
		logSync(t)
	}
	if unplaced > 0 {
		logSync(fmt.Sprintf("Balances: %d ledgers carry a balance but no group on the balance sheet side - they are left out of it: %s",
			unplaced, strings.Join(unplacedGroups, ", ")))
	}
	if len(placedOn) > 0 {
		logSync(fmt.Sprintf("Balances: P&L took %d ledgers - %s", plLedgers, primaryList(placedOn)))
	}
	// 1.132: phone ka balance sheet bhi wahi ek ledger set padhta hai jo PC ki
	// screens padhti hain. Pehle wo apna alag jod banata tha, isliye phone aur
	// PC do alag balance sheet dikha sakte the. Ab ek hi set, ek hi taraf.
	// 1.132: ledger set dash ke "books" hisse me rehta hai (booksPayload ka
	// jawab), dash ke upar nahi. Pehle galat jagah dekha ja raha tha.
	var bsSet interface{}
	if v, ok := dash["ledger_set"]; ok {
		bsSet = v
	}
	if bsSet == nil {
		if b, ok := dash["books"].(map[string]interface{}); ok {
			bsSet = b["ledger_set"]
		}
	}
	var setRows []map[string]interface{}
	switch sv := bsSet.(type) {
	case []map[string]interface{}:
		setRows = sv
	case []interface{}:
		for _, r := range sv {
			if m, ok := r.(map[string]interface{}); ok {
				setRows = append(setRows, m)
			}
		}
	}
	if len(setRows) > 0 {
		lm := map[string]float64{}
		am := map[string]float64{}
		for _, r := range setRows {
			if hb, _ := r["has_balance"].(bool); !hb {
				continue
			}
			name, _ := r["name"].(string)
			if name == "" {
				continue
			}
			// 1.132: P&L ke ledger balance sheet me nahi jaate - PC ka
			// Schedule III bhi unhe bahar rakhta hai aur unka farq "period ka
			// profit" likh kar dikhata hai. Phone wahi do figure dikhaye.
			grp, _ := r["group"].(string)
			// 1.159: group ka naam bilkul Tally ka primary hona zaroori nahi -
			// chain par chadh kar primary dekha jaata hai, warna Rajiv ke apne
			// group naam wale P&L ledger balance sheet me ghus jaate hain.
			switch strings.ToLower(primaryOf(grp)) {
			case "sales accounts", "purchase accounts", "direct expenses", "indirect expenses", "direct incomes", "indirect incomes":
				continue
			}
			dr, _ := r["dr"].(float64)
			cr, _ := r["cr"].(float64)
			if dr > 0 {
				am[name] = math.Round(dr*100) / 100
			} else if cr > 0 {
				lm[name] = math.Round(cr*100) / 100
			}
		}
		if len(lm)+len(am) > 0 {
			liabMap, assetMap = lm, am
			bsLedgers = len(lm) + len(am)
			BS_FROM = "ledger_set"
		}
	}
	collapsePaise := func(m map[string]float64) []NameAmtPaise {
		var out []NameAmtPaise
		for k, v := range m {
			out = append(out, NameAmtPaise{k, math.Round(v*100) / 100})
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Amount > out[j].Amount })
		if len(out) > 15 {
			out = out[:15]
		}
		if out == nil {
			out = []NameAmtPaise{}
		}
		return out
	}

	if tb == nil {
		tb = []TBRow{}
	}
	if salesLed == nil {
		salesLed = []NameAmt{}
	}
	if cashBank == nil {
		cashBank = []NameAmt{}
	}

	anyBills := func(o Outstanding) bool {
		for _, p := range o.Parties {
			if len(p.Bills) > 0 {
				return true
			}
		}
		return false
	}
	billwise := anyBills(debtors) || anyBills(creditors)

	debtorsFrom := "from Tally's closing balances"
	if len(recRows) > 0 {
		debtorsFrom = "from Tally's receivables report"
	}
	creditorsFrom := "from Tally's closing balances"
	if len(payRows) > 0 {
		creditorsFrom = "from Tally's payables report"
	}

	vouchersFull, withLines, withUdf := buildVouchers(vchRows)
	now := time.Now().Format("2006-01-02 15:04")
	finYear := ""
	if booksFrom != "" {
		// 1.96: taareekh wahi shakal me jo baaki app me hai (YYYYMMDD nahi).
		if d, ok := tdate(booksFrom); ok {
			finYear = "Books from " + d.Format("02-Jan-2006")
		} else {
			finYear = "Books from " + booksFrom
		}
	}

	// 4:49pm: side ko minus se nahi, saaf label se bhejo. Har account ka
	// magnitude wahi jo Tally ne bheja, aur uska Dr/Cr alag field me. Total
	// bhi wahi tarah. Phone aur PC dono isi ko padhte hain.
	type cbRow struct {
		Name   string  `json:"name"`
		Amount int     `json:"amount"`
		Side   string  `json:"side"`
		Exact  float64 `json:"exact"`
	}
	var cbRows []cbRow
	total := 0
	totalExact := 0.0
	for _, a := range cashBank {
		side := "Dr"
		amt := a.Amount
		ex := a.Exact
		if ex == 0 && amt != 0 {
			ex = float64(amt)
		}
		if ex < 0 {
			side, amt, ex = "Cr", -amt, -ex
		}
		cbRows = append(cbRows, cbRow{Name: a.Name, Amount: amt, Side: side, Exact: ex})
		total += a.Amount
		totalExact += a.Exact
	}
	totSide, totAmt := "Dr", total
	totExact := totalExact
	if totExact == 0 && total != 0 {
		totExact = float64(total)
	}
	if total < 0 || totExact < 0 {
		totSide, totAmt, totExact = "Cr", -total, -totExact
	}

	// 1.233: chaar column wala Trial Balance, aur wahi Rajiv ka niyam openings
	// screen par bhi - dono ek hi jagah se, taaki do tarah ka hisaab na ho.
	tb4Out := buildTB4(TALLY_REPORT.Groups, ledgers, vouchersFull)
	// 1.235: opening ki ginti screen par dikhne wale rows se - Tally ke Trial
	// Balance export se aayi opening bhi gini jaati hai, warna screen "koi
	// opening nahi" likh deti jabki column bhara hua hota.
	{
		sent, total := 0, 0
		for _, g := range tb4Out.Lines {
			for _, c := range g.Children {
				total++
				if c.Opening != nil && !c.OpeningNotSent {
					sent++
				}
			}
		}
		tb4Out.OpeningsSent, tb4Out.OpeningsTotal = sent, total
		tb4Out.OpeningsNote = ""
		if total > 0 && sent < total {
			if sent == 0 {
				_, _, tb4Out.OpeningsNote = tb4OpeningCount(ledgers, OPENING_ATTEMPTS)
			} else {
				tb4Out.OpeningsNote = "Tally sent an opening for " + itoa(sent) + " of the " + itoa(total) + " ledgers on this screen; the rest carry none"
			}
		}
	}
	openRowsOut := openingRowsForDisplay(ledgers)
	attachOpeningChecks(openRowsOut, tb4Out)
	// Screen bookData() se padhti hai, aur wo dash ke "books" hissa hai - to
	// wahan bhi wahi ek copy jaati hai (do jagah do figure na bane).
	if b, ok := dash["books"].(map[string]interface{}); ok {
		b["trial_balance_4col"] = tb4Out
		b["ledger_openings"] = openRowsOut
	}

	data := map[string]interface{}{
		"app_name":        APP_NAME,
		"cash_bank_rows":  cbRows,
		"cash_bank_total": map[string]interface{}{"amount": totAmt, "side": totSide, "exact": totExact},
		"company":         company,
		"is_sample":       false,
		"generated_at":    now,
		"fin_year":        finYear,
		"snapshot_id":     fmt.Sprintf("SNAP-%s", time.Now().Format("20060102-150405")),
		"sales_monthly":   salesMonthly,
		// 1.407: sync period se pehle ke 12 mahine, sirf tooltip ki tulna ke liye.
		"sales_monthly_prev": SALES_MONTHLY_PREV,
		// 1.439: pichhla saal Tally se - sales, purchase, cash+bank aur (groups
		// mile to) profit, mahine-war. Jo mahina Tally ne nahi bheja wo list me
		// hi nahi, aur Note wajah batata hai.
		"prev_year": PREV_YEAR,
		// 1.442: har party ki local credit limit (naam saaf karke key). Phone ko
		// yahi se milti hai; purane build ise ignore karte hain.
		"credit_limits":     loadCreditLimits().Limits,
		"sales_by_ledger":   salesLed,
		"purchases_monthly": purchMonthly,
		"debtors":           debtors,
		"creditors":         creditors,
		// 10:45pm: har ledger ka opening, jaisa Tally ne bheja. Yahi saved copy
		// me jaata hai aur phone ko bhi milta hai - doosri jagah se nahi.
		"ledger_openings":      openRowsOut,
		"cash_bank":            cashBank,
		"cash_bank_open_close": cashBankOpenClose(),
		// 7:12pm: raw opening/closing bhi save - Tally band hone par bank
		// screen inhi se chalti hai (seedCashBankFromSaved).
		"cash_bank_oc_raw":   cashBankRawRows(),
		"balance_source":     BALANCE_SOURCE,
		"balance_sign_fixed": BALANCE_SIGN_FIXED,
		"balance_sign_note":  BALANCE_SIGN_NOTE,
		"balance_probe":      BALANCE_PROBE,
		"balance_diag":       BAL_DIAG,
		"expenses":           expGroups,
		"stock":              stock,
		"pnl":                map[string]interface{}{"income": pnlIncome, "expense": pnlExpense, "gross_profit": gross, "net_profit": net},
		"pnl_read":           plLedgers > 0,
		"balance_sheet_read": bsLedgers > 0,
		"bs_assets_read":     len(assetMap) > 0,
		"bs_liab_read":       len(liabMap) > 0,
		"ledgers_read":       len(ledgers),
		"ledger_rows_seen":   LEDGER_ROWS_SEEN,
		"ledger_fields":      LEDGER_FIELD_COUNT,
		"ledger_groups_read": len(LEDGER_PARENT),
		"ledger_groups_note": LEDGER_PARENT_NOTE,
		"ledger_groups_from": LEDGER_GROUP_FROM,
		"debtors_from":       debtorsFrom,
		// 1.189: kaun si party kis taraf hai, aur kyun hataayi gayi - phone par
		// bhi wahi line dikhe.
		"outstanding_notes": OUTSTANDING_NOTE,
		"billwise":          billwise,
		"creditors_from":    creditorsFrom,
		"balance_sheet":     map[string]interface{}{"liabilities": collapsePaise(liabMap), "assets": collapsePaise(assetMap), "from": BS_FROM},
		"bs_ledgers":        bsLedgerRows,
		"bs_groups": map[string]interface{}{
			"assets":      bsGroupList("assets", bsGroups["assets"]),
			"liabilities": bsGroupList("liabilities", bsGroups["liabilities"]),
		},
		// 1.57: stock ka opening/closing Tally se - vouchers se jod kar nahi.
		"stock_tally":   stockBalancesFromSync(got["Stock Summary"]),
		"trial_balance": tb,
		// 1.233: chaar column wala Trial Balance - group, unke ledger, aur har
		// figure ke saath uska source. Screen isi ko padhti hai.
		"trial_balance_4col":  tb4Out,
		"tally_report":        TALLY_REPORT,
		"recent_vouchers":     recentOut,
		"recent_total":        RECENT_TOTAL,
		"vouchers":            vouchersFull,
		"vouchers_count":      len(vouchersFull),
		"vouchers_with_lines": withLines,
		"vouchers_with_udf":   withUdf,
		"dash":                dash,
		"party_place":         mergedPartyPlace(partyPlace),
	}

	// 1.367: "Aaj ka haal" - PC aur phone dono yahi padhte hain.
	if bk, ok := dash["books"].(map[string]interface{}); ok {
		if rows, ok := bk["vouchers"].([]bookRow); ok {
			if td := buildToday(rows, cashBank, debtors, creditors, todayTally()); td != nil {
				data["today"] = td
			}
		}
	}
	// 1.369: "Agle 30 din" - Tally ki bill due date se aana/jaana.
	if fc := buildForecast(debtors, creditors, cashBank, todayTally()); fc != nil {
		data["forecast"] = fc
	}

	// 1.196: phone par bill ko invoice format me share karne ke liye - PC hi
	// poora invoice model banata hai, phone sirf chhaapta hai.
	if inv := phoneInvoices(data); len(inv) > 0 {
		data["invoices"] = inv
	}
	if pr := phoneInvoiceProfile(); pr != nil {
		data["invoice_profile"] = pr
	}
	// 1.308: invoice ka format us company ka faisla hai - phone ko wahi dikhta
	// hai jo PC par hai, aur badalna ho to phone PC se badalwata hai.
	{
		pf := loadSpiceProfile()
		data["invoice_format"] = pf.InvFormat
		data["invoice_company"] = pf.Company
	}

	RESULT_DATA = data
	// 1.303: keep the list of UDF names Tally itself has sent, so no name is
	// ever invented and an entry that needs one can be told the truth.
	if err := udfRegistryMergeFromCensus(); err != nil {
		logSync("UDF registry could not be saved: " + err.Error())
	}
	dataGen.Add(1)
	// 1.95: sync ke baad chup-chaap cloud par snapshot (agar on hai). App yahan
	// rukta nahi - ye peeche chalta hai.
	fbPushAsync()
	prog("Data ready, writing the file", 90)
	blob, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	// Cloud publish isi plain payload ko lock karke bhejta hai, taaki jo file
	// PC par likhi gayi wahi cloud par jaaye. (Ye variable console build me bhi
	// chahiye, isliye yahan declare hai.)
	CLOUD_PLAIN = blob

	dir := filepath.Join(BASE_DIR, PRIVATE_DIR)
	os.MkdirAll(dir, 0755)

	var outPath string
	if encrypted {
		enc, err := encryptJSON(blob, password)
		if err != nil {
			return err
		}
		outPath = filepath.Join(dir, "hisab-data.enc.json")
		if err := writeFileAtomic(outPath, enc); err != nil {
			return err
		}
	} else {
		outPath = filepath.Join(dir, OUT_FILE)
		if err := writeFileAtomic(outPath, blob); err != nil {
			return err
		}
	}

	// Cache: agli baar sirf aakhri date ke baad ke din poochhne ke liye.
	// Walk beech me ruka ho to LastDate aage nahi badhta, taaki chhoote din
	// agle run me phir maange jaayein.
	if INC_WALK_OK || INC_SKIP {
		old, hadOld := loadVCache()
		last := ""
		if hadOld && sameCompany(old.Company, company) {
			last = old.LastDate
		}
		if INC_WALK_OK {
			// Poora sync: LastDate naye set se hi bane, purane se nahi. Warna
			// clean-up ke baad chhoote din dobara kabhi nahi maange jaate.
			m := maxVoucherYMD(vchRows)
			if SYNC_MODE == "full" || m > last {
				last = m
			}
		}
		// "Sirf jo badla" view ke liye is run ka farak. Pehli baar sab kuch naya
		// hai, isliye purana set khaali maana jaata hai.
		prev := old.Vouchers
		if !hadOld {
			prev = nil
		}
		added, changed, removed := diffVouchers(prev, vchRows)
		saveChangeRecord(SYNC_MODE, added, changed, removed)
		if cerr := saveVCache(vcache{Company: company, PeriodFrom: booksFrom, PeriodTo: TO_DATE,
			LastDate: last, Vouchers: vchRows}); cerr != nil {
			logSync("Voucher cache could not be saved: " + cerr.Error())
		}
	}

	if stopMsg != "" {
		say()
		say("Stopped: " + stopMsg)
		return errors.New(stopMsg)
	}
	// 1.147: group read ki line har sync me honi chahiye. Pehle wo kisi bhi
	// raaste par chup ho sakti thi (sync beech me ruk jaye, to uske pehle ka
	// code hi nahi chalta) - aur phir uske bare me kuch bhi pata nahi chalta
	// tha. Ab line na mile to yahan likh di jaati hai ki nahi chali.
	ensureGroupsLine()
	// Har request ka record: data file ke paas, aur diagnostics box me bhi.
	logPath := filepath.Join(dir, "sync-requests.log")
	var lb strings.Builder
	fmt.Fprintf(&lb, "Munimji - sync at %s\nCompany: %s\nPeriod: %s to %s\n\n",
		time.Now().Format("2006-01-02 15:04:05"), CUR_COMPANY, FROM_DATE, TO_DATE)
	for _, l := range SYNC_LOG {
		lb.WriteString(l + "\n")
	}
	lb.WriteString("\n--- raw answers ---\n")
	for _, l := range SYNC_RAW {
		lb.WriteString(l + "\n")
	}
	os.WriteFile(logPath, []byte(lb.String()), 0644)

	cloudAfterSync()
	snapAfterSync()
	say()
	say("[DONE] Private data file written:")
	say("  " + outPath)
	if encrypted {
		say("  (ENCRYPTED: nobody can open it without the password)")
	}
	say()
	say("Ab:")
	say("  1. Ye file phone me laao (cable / khud ko WhatsApp / private Drive).")
	say("  2. Phone me Munimji app kholo > 'Import data file' > ye file chuno.")
	say("  3. Data is saved only on the phone; it is never uploaded.")
	say()
	say("IMPORTANT: never upload this file to GitHub.")
	say("Port 9000 ko internet pe KABHI mat kholo (na forward, na tunnel).")
	prog("Done", 100)
	if len(errs) > 0 {
		say()
		say("Kuch parts fail hue (data ka wo hissa khaali dikhega):")
		for _, e := range errs {
			say("  -", e)
		}
		say("Send this message to Instinct; it will be fixed.")
	}
	return nil
}

// ---------- entries import (phone se PC) ----------
type Entry struct {
	ID        string  `json:"id"`
	Type      string  `json:"type"` // receipt | payment | sales
	Date      string  `json:"date"` // yyyy-mm-dd
	Party     string  `json:"party"`
	Amount    float64 `json:"amount"`
	Narration string  `json:"narration"`
	ToLedger  string  `json:"to_ledger"` // cash/bank ledger, optional
}
type Batch struct {
	BatchID   string  `json:"batch_id"`
	CreatedAt string  `json:"created_at"`
	Entries   []Entry `json:"entries"`
}

func voucherXML(e Entry, defCash, defSales string) string {
	d := strings.ReplaceAll(e.Date, "-", "")
	nar := xesc(e.Narration)
	if nar == "" {
		nar = "Munimji se"
	}
	party := xesc(e.Party)
	var vchType, l1, l2 string
	var amt1, amt2 float64
	switch strings.ToLower(e.Type) {
	case "receipt":
		vchType = "Receipt"
		l1 = defCash
		if e.ToLedger != "" {
			l1 = xesc(e.ToLedger)
		}
		l2 = party
		amt1 = -e.Amount // l1 debit
		amt2 = e.Amount
	case "payment":
		vchType = "Payment"
		l1 = party
		l2 = defCash
		if e.ToLedger != "" {
			l2 = xesc(e.ToLedger)
		}
		amt1 = -e.Amount // party debit
		amt2 = e.Amount
	case "sales":
		vchType = "Sales"
		l1 = party
		l2 = defSales
		amt1 = -e.Amount // party debit
		amt2 = e.Amount
	default:
		return ""
	}
	return fmt.Sprintf(`<VOUCHER VCHTYPE="%s" ACTION="Create"><DATE>%s</DATE><NARRATION>%s</NARRATION><VOUCHERTYPENAME>%s</VOUCHERTYPENAME><PARTYLEDGERNAME>%s</PARTYLEDGERNAME><ALLLEDGERENTRIES.LIST><LEDGERNAME>%s</LEDGERNAME><ISDEEMEDPOSITIVE>Yes</ISDEEMEDPOSITIVE><AMOUNT>%.2f</AMOUNT></ALLLEDGERENTRIES.LIST><ALLLEDGERENTRIES.LIST><LEDGERNAME>%s</LEDGERNAME><ISDEEMEDPOSITIVE>No</ISDEEMEDPOSITIVE><AMOUNT>%.2f</AMOUNT></ALLLEDGERENTRIES.LIST></VOUCHER>`,
		vchType, d, nar, vchType, party, l1, amt1, l2, amt2)
}

func importRequestXML(entries []Entry, defCash, defSales string) string {
	var msgs string
	for _, e := range entries {
		v := voucherXML(e, defCash, defSales)
		if v == "" {
			continue
		}
		msgs += "<TALLYMESSAGE xmlns:UDF=\"TallyUDF\">" + v + "</TALLYMESSAGE>"
	}
	return `<ENVELOPE><HEADER><TALLYREQUEST>Import Data</TALLYREQUEST></HEADER><BODY><IMPORTDATA><REQUESTDESC><REPORTNAME>Vouchers</REPORTNAME><STATICVARIABLES><SVCURRENTCOMPANY></SVCURRENTCOMPANY></STATICVARIABLES></REQUESTDESC><REQUESTDATA>` + msgs + `</REQUESTDATA></IMPORTDATA></BODY></ENVELOPE>`
}

func parseImportResult(resp string) (created, errors int, errMsgs []string) {
	// 1.100: Tally ke jawab me control characters aate hain - sanitize ke baad.
	root, err := parseTallyXML(resp)
	if err != nil {
		return 0, 0, []string{"the reply could not be parsed"}
	}
	var walk func(n *Node)
	walk = func(n *Node) {
		switch strings.ToUpper(n.Name) {
		case "CREATED":
			created += int(num(n.Text))
		case "ERRORS":
			errors += int(num(n.Text))
		case "LINEERROR":
			if t := strings.TrimSpace(n.Text); t != "" {
				errMsgs = append(errMsgs, t)
			}
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	walk(root)
	return
}

var stdinReader = bufio.NewReader(os.Stdin)

func readLine(r *bufio.Reader, prompt string) string {
	fmt.Print(prompt)
	s, _ := r.ReadString('\n')
	return strings.TrimSpace(s)
}

func importEntries() {
	r := stdinReader
	dir := filepath.Join(BASE_DIR, PRIVATE_DIR)

	// entries file dhundo
	var candidates []string
	for _, d := range []string{dir, BASE_DIR} {
		matches, _ := filepath.Glob(filepath.Join(d, "hisab-entries-*.json*"))
		candidates = append(candidates, matches...)
	}
	if len(candidates) == 0 {
		say("No entries file found.")
		say("Phone app se 'Export for Tally' karke bani file (hisab-entries-...json)")
		say("is folder me rakho:")
		say("  " + dir)
		return
	}
	say("Entries file(s) found:")
	for i, c := range candidates {
		sayf("  %d. %s\n", i+1, filepath.Base(c))
	}
	pick := 0
	if len(candidates) > 1 {
		ans := readLine(r, "Which file should I open? Type the number: ")
		n, err := strconv.Atoi(ans)
		if err != nil || n < 1 || n > len(candidates) {
			say("Wrong number.")
			return
		}
		pick = n - 1
	}
	path := candidates[pick]
	raw, err := os.ReadFile(path)
	if err != nil {
		say("Could not open the file:", err)
		return
	}

	var batch Batch
	if err := json.Unmarshal(raw, &batch); err != nil || batch.BatchID == "" {
		// shayad encrypted hai
		say("This file looks ENCRYPTED.")
		pass := readLine(r, "Type the password (the one set on the phone): ")
		plain, derr := decryptJSON(raw, pass)
		if derr != nil {
			say("[ERROR]", derr)
			return
		}
		if err := json.Unmarshal(plain, &batch); err != nil || batch.BatchID == "" {
			say("[ERROR] decrypted, but it does not look like an entries file.")
			return
		}
	}

	say()
	sayf("Batch: %s (%s)\n", batch.BatchID, batch.CreatedAt)
	sayf("Entries: %d\n", len(batch.Entries))
	say(strings.Repeat("-", 56))
	amt := func(f float64) string { return fmt.Sprintf("%.2f", f) }
	for i, e := range batch.Entries {
		sayf("%2d. %-8s | %s | %-25s | Rs %s\n    %s\n", i+1, strings.ToUpper(e.Type), e.Date, e.Party, amt(e.Amount), e.Narration)
	}
	say(strings.Repeat("-", 56))

	// pehle se imported?
	batchesPath := filepath.Join(dir, BATCHES_FILE)
	imported := map[string]interface{}{}
	if b, err := os.ReadFile(batchesPath); err == nil {
		json.Unmarshal(b, &imported)
	}
	if _, dup := imported[batch.BatchID]; dup {
		say("IMPORTANT: this batch was ALREADY sent to Tally before.")
		ans := readLine(r, "Send it again? Duplicate entries will be created. (FORCE / Enter=skip): ")
		if ans != "FORCE" {
			say("Skipped. Nothing was done.")
			return
		}
	}

	defCash := readLine(r, "Cash/Bank ledger name exactly as in Tally [Cash]: ")
	if defCash == "" {
		defCash = "Cash"
	}
	defSales := readLine(r, "Sales ledger ka naam [Sales]: ")
	if defSales == "" {
		defSales = "Sales"
	}

	say()
	say("ZAROORI: aage badhne se pehle Tally me is company ka BACKUP lo.")
	say("(Gateway of Tally > Company Info > Backup)")
	say("First time? Try it in a TEST company.")
	ans := readLine(r, "Backup done and the entries above are correct? Type YES to write them into Tally: ")
	if ans != "YES" {
		say("Stopped. Nothing was written to Tally.")
		return
	}

	// Tally ko bhejo (batch-wise, taake error mile to pata chale)
	say("Sending to Tally...")
	totalCreated := 0
	var failed []string
	for i, e := range batch.Entries {
		req := importRequestXML([]Entry{e}, defCash, defSales)
		resp, err := tallyPost(req)
		if err != nil {
			say("[ERROR] Could not connect to Tally:", err)
			say("Is Tally open? Is a company open? Is server mode on?")
			return
		}
		created, errsN, msgs := parseImportResult(resp)
		if created == 1 {
			totalCreated++
			sayf("  [OK] %d/%d %s Rs %.2f\n", i+1, len(batch.Entries), e.Type, e.Amount)
		} else {
			failed = append(failed, fmt.Sprintf("%d. %s %s Rs %.2f", i+1, e.Type, e.Date, e.Amount))
			sayf("  [FAIL] %d/%d %s\n", i+1, len(batch.Entries), e.Type)
			for _, m := range msgs {
				say("         Tally:", m)
			}
			if len(msgs) == 0 {
				say("         Tally reply:", firstChars(resp, 300))
			}
			_ = errsN
		}
	}

	say()
	sayf("Result: %d entries created in Tally, %d failed.\n", totalCreated, len(failed))
	if totalCreated > 0 && len(failed) == 0 {
		imported[batch.BatchID] = map[string]string{"imported_at": time.Now().Format("2006-01-02 15:04"), "count": fmt.Sprintf("%d", totalCreated)}
		b, _ := json.MarshalIndent(imported, "", "  ")
		os.WriteFile(batchesPath, b, 0644)
		say("The batch is recorded as imported (it will not be sent again).")
	}
	if len(failed) > 0 {
		say("Fail hui entries:")
		for _, f := range failed {
			say("  " + f)
		}
		say("Ye message Instinct ko bhej do.")
	}
	say("Now open Day Book in Tally and check the entries.")
}

// writeFileAtomic: pehle .tmp me likho, phir rename. Bijli jaaye ya app band
// ho jaye to purani poori file bachi rehti hai, aadhi-adhoori nahi.
func writeFileAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ---- voucher detail: poori voucher, lines aur UDF ke saath ----
// Ye wahi data hai jo Tally ne bheja; kuch bhi anumaan se nahi bharti.
type VLine struct {
	Name   string  `json:"name"`
	Amount float64 `json:"amount"`
	Dr     bool    `json:"dr"`
}
type VItem struct {
	Item    string  `json:"item"`
	Qty     string  `json:"qty"`
	Rate    float64 `json:"rate"`
	Amount  float64 `json:"amount"`
	Godown  string  `json:"godown,omitempty"`
	Udf     string  `json:"udf,omitempty"`
	HSN     string  `json:"hsn,omitempty"`
	GST     string  `json:"gst,omitempty"`
	GSTFrom string  `json:"gst_from,omitempty"` // rate kahan se aaya
	Desc    string  `json:"desc,omitempty"`
	Bags    []Bag   `json:"bags,omitempty"` // bori number + uska vajan, jaisa type kiya
}

// Bag: ek bori. Number Tally ke apne field se, vajan uske apne field se.
// Kabhi joda nahi jaata, kabhi number khud nahi banaya jaata.
type Bag struct {
	No     string `json:"no,omitempty"`
	Weight string `json:"weight"`
}

// WeightBlock: bill par chhapte chaar wajan field, aur ek cross-check jo
// hum khud karte hain (gross - less total) taaki dono me farak chhup na jaye.
type WeightBlock struct {
	Gross          string            `json:"gross,omitempty"`            // SHGRANDTOTAL
	LessPerBag     string            `json:"less_per_bag,omitempty"`     // SHWEIGHTLESS
	LessTotal      string            `json:"less_total,omitempty"`       // SHWEIGHTLESST
	Nett           string            `json:"nett,omitempty"`             // VMETERTOTAL
	GrossMinusLess string            `json:"gross_minus_less,omitempty"` // humara hisaab
	Agrees         bool              `json:"agrees"`                     // dono barabar
	CheckKnown     bool              `json:"check_known"`                // dono the to compare hua
	BagCount       int               `json:"bag_count,omitempty"`
	BagsLine       string            `json:"bags_line,omitempty"` // ek line, bill ke kram me
	BagsNote       string            `json:"bags_note,omitempty"` // jab line na ban sake
	BagsSum        string            `json:"bags_sum,omitempty"`  // humara jod
	BagsSumAgrees  bool              `json:"bags_sum_agrees"`     // jod = gross
	BagsSumChecked bool              `json:"bags_sum_checked"`    //
	Sources        map[string]string `json:"sources,omitempty"`
}
type VoucherFull struct {
	Type      string            `json:"type"`
	No        string            `json:"no"`
	Date      string            `json:"date"`
	DateISO   string            `json:"date_iso"`
	Party     string            `json:"party"`
	Narration string            `json:"narration,omitempty"`
	Amount    float64           `json:"amount"`
	Ledgers   []VLine           `json:"ledgers,omitempty"`
	Items     []VItem           `json:"items,omitempty"`
	Udf       map[string]string `json:"udf,omitempty"`
	UdfRaw    string            `json:"udf_raw,omitempty"` // jaisa file me likha hai, kram me
	Fields    map[string]string `json:"fields,omitempty"`
	Computed  map[string]string `json:"computed,omitempty"`
	Weight    *WeightBlock      `json:"weight,omitempty"`
	Bill      []BillRow         `json:"bill,omitempty"`
	Bank      []VBank           `json:"bank,omitempty"`  // 1.417: Tally ki bank allocation
	Money     *bool             `json:"money,omitempty"` // 1.57: paisa hilata hai ya nahi
	// 1.199: amount kahan se aaya - "tally", "party", "sides", ya khaali.
	// Screen isi se apna shabd chunti hai; bina iske label jhooth bol sakta hai.
	AmountSrc string `json:"_amount_src,omitempty"`
}

func splitLines(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// vLinesOf / vItemsOf: ek voucher row ki apni lines, usi tab-separated shape
// se jisme Tally ne bheji thi. buildVouchers aur recent list dono yahi use karte
// hain, taaki dono jagah ek hi line kabhi do tarah se na padi jaaye.
func vLinesOf(r map[string]string) []VLine {
	var out []VLine
	for _, ln := range splitLines(r["_ledgers"]) {
		f := strings.Split(ln, "\t")
		if len(f) < 3 {
			continue
		}
		out = append(out, VLine{Name: f[0], Amount: parseF(f[1]), Dr: f[2] == "D"})
	}
	return out
}

// VBank: 1.417 - bank line par Tally ne jo bheja: transaction type, transfer
// mode, instrument no. aur date. Screen mode isi se dikhati hai, narration se nahi.
type VBank struct {
	Ledger string `json:"ledger"`
	Type   string `json:"type,omitempty"`
	Mode   string `json:"mode,omitempty"`
	No     string `json:"no,omitempty"`
	Date   string `json:"date,omitempty"`
}

func vBankOf(r map[string]string) []VBank {
	var out []VBank
	for _, ln := range splitLines(r["_bank"]) {
		f := strings.Split(ln, "\t")
		if len(f) < 5 || f[0] == "" {
			continue
		}
		out = append(out, VBank{Ledger: f[0], Type: f[1], Mode: f[2], No: f[3], Date: f[4]})
	}
	return out
}

func vItemsOf(r map[string]string) []VItem {
	var out []VItem
	for _, ln := range splitLines(r["_items"]) {
		f := strings.Split(ln, "\t")
		if len(f) < 4 {
			continue
		}
		it := VItem{Item: f[0], Qty: f[1], Rate: parseF(f[2]), Amount: parseF(f[3])}
		if len(f) > 4 {
			it.Godown = f[4]
		}
		if len(f) > 5 {
			it.Udf = f[5]
		}
		if len(f) > 6 {
			for _, kv := range strings.Split(f[6], ";") {
				kvp := strings.SplitN(kv, "=", 2)
				if len(kvp) != 2 {
					continue
				}
				switch kvp[0] {
				case "HSN":
					it.HSN = kvp[1]
				case "GST":
					it.GST = kvp[1]
				case "DESC":
					it.Desc = kvp[1]
				}
			}
		}
		it.Bags = bagsOf(it.Udf)
		out = append(out, it)
	}
	return out
}

func buildVouchers(rows []map[string]string) (out []VoucherFull, withLines, withUdf int) {
	for _, r := range rows {
		ds := pick(r, "date", "voucherdate")
		d, ok := tdate(ds)
		if !ok {
			continue
		}
		amt := pickNum(r, "amount", "voucheramount")
		if amt < 0 {
			amt = -amt
		}
		v := VoucherFull{
			Type:      pick(r, "type", "vouchertypename", "vchtype"),
			No:        pick(r, "no", "vouchernumber"),
			Date:      d.Format("02-Jan-2006"),
			DateISO:   d.Format("2006-01-02"),
			Party:     pick(r, "party", "partyledgername", "ledgername"),
			Narration: strings.TrimSpace(pick(r, "narration")),
			Amount:    math.Round(amt*100) / 100,
			AmountSrc: pick(r, "_amount_src", "_amount_from"),
		}
		// 1.190: paisa hilata hai ya nahi - Delivery Note jaisa voucher ledger
		// ko chhoota hi nahi. Phone isi flag se usko party ledger se bahar rakhta
		// hai, warna ek hi maal do baar gina jaata hai.
		{
			mv := isMoneyVoucher(v.Type)
			v.Money = &mv
		}
		v.Ledgers = vLinesOf(r)
		v.Items = vItemsOf(r)
		v.Bank = vBankOf(r)
		v.UdfRaw = r["_udf"]
		for _, ln := range splitLines(r["_udf"]) {
			f := strings.SplitN(ln, "\t", 2)
			if len(f) == 2 && f[0] != "" {
				if v.Udf == nil {
					v.Udf = map[string]string{}
				}
				v.Udf[f[0]] = f[1]
			}
		}
		if len(v.Ledgers) > 0 || len(v.Items) > 0 {
			withLines++
		}
		for _, ln := range splitLines(r["_fields"]) {
			f := strings.SplitN(ln, "\t", 2)
			if len(f) == 2 && f[0] != "" {
				if v.Fields == nil {
					v.Fields = map[string]string{}
				}
				v.Fields[f[0]] = f[1]
			}
		}
		// GST%: jo Tally ne bheja wahi; na bheja ho to CGST/SGST lines se,
		// aur screen par likha jaata hai ki kahan se aaya.
		for i := range v.Items {
			v.Items[i].GST, v.Items[i].GSTFrom = gstForVoucher(&v, v.Items[i])
		}
		v.Weight = weightOf(&v)
		v.Computed = computedFields(&v)
		v.Bill = billOf(&v)
		if len(v.Udf) > 0 {
			withUdf++
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DateISO > out[j].DateISO })
	if len(out) > 20000 {
		out = out[:20000]
	}
	return
}

// computedFields: wahi cheezein jo Tally ne bheji hi nahi, aur hum khud
// nikaal rahe hain. Screen par saaf likha jaata hai ki ye hisaab yahan hua.
func computedFields(v *VoucherFull) map[string]string {
	out := map[string]string{}
	// Dalali: uske TDL ka apna niyam - jis ledger ke naam me "Dalali" ho.
	var dalNames []string
	tot := 0.0
	for _, l := range v.Ledgers {
		if strings.Contains(strings.ToLower(l.Name), "dalali") {
			dalNames = append(dalNames, l.Name)
			tot += math.Abs(l.Amount)
		}
	}
	if len(dalNames) > 0 && tot > 0 {
		out["Dalali (Brokerage)"] = fmt.Sprintf("%s, added up from ledger %s", trimNum(tot), strings.Join(dalNames, ", "))
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func trimNum(f float64) string {
	s := strconv.FormatFloat(f, 'f', 2, 64)
	return s
}

func parseF(s string) float64 {
	var f float64
	fmt.Sscanf(strings.TrimSpace(s), "%f", &f)
	return f
}

// cashBankVerdict: kya yeh ledger cash/bank hai - tarteeb se, taaki naam ka
// fallback galat ledger ko bank na bana de.
//
//  1. chain pata hai (parent Tally ki group list me hai): sirf chain maano.
//     "Bank Charges" Indirect Expenses ke neeche expense hi rehta hai.
//  2. chain hi nahi pata (parent reply me nahi): tab naam dekho - ledger ka
//     apna naam aur parent group ka naam dono.
//  3. chain pata hai aur bank group tak nahi pahunchti: bank nahi.
func cashBankVerdict(name, parent string) (bool, string) {
	p := strings.TrimSpace(parent)
	known := false
	if p != "" {
		if _, ok := GROUP_PARENTS[p]; ok {
			known = true
		} else {
			for k := range GROUP_PARENTS {
				if strings.EqualFold(strings.TrimSpace(k), p) {
					known = true
					break
				}
			}
		}
	}
	if known {
		if isCashBankGroup(p) {
			return true, "group chain"
		}
		return false, ""
	}
	low := strings.ToLower(p + " | " + strings.TrimSpace(name))
	if strings.Contains(low, "bank") || strings.Contains(low, "cash") {
		return true, "name fallback"
	}
	return false, ""
}

// isCashBankGroup: ledger ka group cash/bank hai ya nahi.
//
// 1.108: pehle sirf seedha group dekha jaata tha ("Bank Accounts" ke barabar).
// Jis ledger ka group apna banaya hua sub-group ho (jaise "Kotak" jiska parent
// Bank Accounts hai) wo bank dikhta hi nahi tha. Ab poora chain chadhte hain,
// aur chain na ho to seedhe group ke naam me bank/cash dhoondhte hain.
func isCashBankGroup(group string) bool {
	cur := strings.TrimSpace(group)
	seen := map[string]bool{}
	for i := 0; i < 12 && cur != ""; i++ {
		k := strings.ToLower(cur)
		if seen[k] {
			break
		}
		seen[k] = true
		switch k {
		case "cash-in-hand", "bank accounts", "bank od a/c", "bank o/d a/c", "bank od account":
			return true
		}
		cur = strings.TrimSpace(GROUP_PARENTS[cur])
	}
	// chain nahi mili (ya adhoori): seedhe group ke naam me bank/cash
	g := strings.ToLower(strings.TrimSpace(group))
	return strings.Contains(g, "bank") || strings.Contains(g, "cash")
}

// rowHasBalance: kya is row ke paas Tally ka closing balance field hai.
func rowHasBalance(r map[string]string) bool {
	for _, k := range []string{"closing", "closingbalance", "closingbalanceamount"} {
		if _, ok := r[k]; ok {
			return true
		}
	}
	return false
}

// isLedgerRow: jab Tally ke jawab me kahin closing balance aa raha hai
// (balRows > 0), tab bina balance wali row ledger nahi - wo uske andar ki
// UDF/field row hoti hai, jiska "name" field ka label hota hai. Aise jawab me
// ledger sirf wahi hai jiske paas balance field ho. Jis jawab me balance hi
// nahi aata, wahan ye rok lagti nahi - purana vyavhaar waisa hi rehta hai.
func isLedgerRow(r map[string]string, balRows int) bool {
	// 1.129: pehle jab response me koi balance hi nahi hota tha to HAR row
	// ledger maan li jaati thi - isi se "Primary Mobile No." jaisa field label
	// saat groups ke neeche ledger ban gaya. Ab row ko ledger hone ka saboot
	// chahiye: balance, ya naam vouchers me, ya naam Tally ki group list me.
	if rowHasBalance(r) {
		return true
	}
	name := strings.ToLower(strings.TrimSpace(pick(r, "name", "ledgername")))
	if name == "" {
		return false
	}
	if VCH_LEDGER_NAMES[name] {
		return true
	}
	if _, ok := GROUP_PARENTS[strings.TrimSpace(pick(r, "name", "ledgername"))]; ok {
		return true
	}
	return false
}

// primaryOf: 1.159. Tally me har ledger kisi na kisi PRIMARY group ke neeche
// aata hai - Sales Accounts, Current Assets, Sundry Debtors ... - chahe beech me
// kitne hi apne sub-group hon. Rajiv ke book me group ke naam uske apne hain,
// isliye seedha naam milane se Balance Sheet aur P&L dono khaali reh jaate the.
// Ye function group chain par chadh kar sabse upar wala group lauta deta hai.
func primaryOf(group string) string {
	g := strings.TrimSpace(group)
	if g == "" {
		return ""
	}
	seen := map[string]bool{}
	for i := 0; i < 16; i++ {
		k := strings.ToLower(g)
		if seen[k] {
			break
		}
		seen[k] = true
		p, ok := GROUP_PARENTS[g]
		if !ok {
			for name, pv := range GROUP_PARENTS {
				if strings.EqualFold(strings.TrimSpace(name), g) {
					p, ok = pv, true
					break
				}
			}
		}
		p = strings.TrimSpace(p)
		if !ok || p == "" || strings.EqualFold(p, g) {
			break
		}
		g = p
	}
	return g
}

// primaryList: "Current Assets 120, Sundry Debtors 34" - log ke liye.
func primaryList(m map[string]int) string {
	if len(m) == 0 {
		return "none"
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s %d", k, m[k]))
	}
	return strings.Join(parts, ", ")
}

// inGroupChain: ledger apne group ke neeche hai, ya uske kisi upar wale group
// ke neeche - chain se. Naam bilkul wahi hona zaroori nahi.
func inGroupChain(group, want string) bool {
	want = strings.ToLower(strings.TrimSpace(want))
	cur := strings.TrimSpace(group)
	seen := map[string]bool{}
	for i := 0; i < 12 && cur != ""; i++ {
		k := strings.ToLower(strings.TrimSpace(cur))
		if seen[k] {
			break
		}
		seen[k] = true
		if k == want {
			return true
		}
		cur = strings.TrimSpace(GROUP_PARENTS[cur])
	}
	return false
}
