package main

// reply.go - Tally ka jawab padhna. Pehle wahi bytes disk par, phir encoding
// theek karna, phir strict parse, aur phir ek dheela fallback - taaki asli
// data chhoot na jaye.

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

// detectEncoding: BOM dekho, aur agar UTF-16 lage to UTF-8 bana do.
func detectEncoding(b []byte) (string, []byte) {
	switch {
	case len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF:
		return "utf-8 with BOM", b[3:]
	case len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE:
		return "utf-16le", utf16ToUTF8(b[2:], binary.LittleEndian)
	case len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF:
		return "utf-16be", utf16ToUTF8(b[2:], binary.BigEndian)
	}
	nul := 0
	n := len(b)
	if n > 4000 {
		n = 4000
	}
	for i := 0; i < n; i++ {
		if b[i] == 0 {
			nul++
		}
	}
	if n > 0 && nul*5 > n {
		return "utf-16le (no BOM)", utf16ToUTF8(b, binary.LittleEndian)
	}
	return "utf-8", b
}

func utf16ToUTF8(b []byte, order binary.ByteOrder) []byte {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		u = append(u, order.Uint16(b[i:]))
	}
	return []byte(string(utf16.Decode(u)))
}

// sanitizeXML: Tally ke jawab ko strict parser ke laayak banao. Tally kabhi
// bina escape wale &, C0 control characters (jaise U+0004) ya galat UTF-8
// bytes bhej deta hai; sab yahin theek hote hain. Gin bhi rakhte hain ki
// kitna saaf karna pada.
type cleanStats struct {
	Controls int
	Amps     int
	BadBytes int
	Refs     int
}

func (c cleanStats) Any() bool {
	return c.Controls+c.Amps+c.BadBytes+c.Refs > 0
}

func (c cleanStats) String() string {
	var p []string
	if c.Controls > 0 {
		p = append(p, fmt.Sprintf("%d control characters removed", c.Controls))
	}
	if c.Refs > 0 {
		p = append(p, fmt.Sprintf("%d bad character codes replaced", c.Refs))
	}
	if c.Amps > 0 {
		p = append(p, fmt.Sprintf("%d bare & escaped", c.Amps))
	}
	if c.BadBytes > 0 {
		p = append(p, "invalid UTF-8 bytes replaced")
	}
	return strings.Join(p, ", ")
}

var reCharRef = regexp.MustCompile(`&#[0-9]+;`)

func sanitizeXML(s string) (string, cleanStats) {
	var st cleanStats
	// Har reply yahan se guzarta hai. Jisme hamara test voucher hai, uski ek
	// copy rakh lo - usi par "Tally ne kya bheja" wala card chalta hai.
	if PROBE_VOUCHER_NO != "" && strings.Contains(s, PROBE_VOUCHER_NO) {
		_ = os.WriteFile(filepath.Join(rawDir(), "last-reply-probe-voucher.xml"), []byte(s), 0644)
	}
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, " ")
		st.BadBytes = 1
	}
	// &#4; jaisa numeric reference bhi illegal character banta hai.
	if strings.Contains(s, "&#") {
		s = reCharRef.ReplaceAllStringFunc(s, func(m string) string {
			n, err := strconv.Atoi(m[2 : len(m)-1])
			if err != nil {
				return m
			}
			if (n < 0x20 && n != 9 && n != 10 && n != 13) || n == 0x7f {
				st.Refs++
				return " "
			}
			return m
		})
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '&' {
			rest := s[i:]
			ok := strings.HasPrefix(rest, "&amp;") || strings.HasPrefix(rest, "&lt;") ||
				strings.HasPrefix(rest, "&gt;") || strings.HasPrefix(rest, "&quot;") ||
				strings.HasPrefix(rest, "&apos;") || strings.HasPrefix(rest, "&#")
			if !ok {
				b.WriteString("&amp;")
				st.Amps++
				continue
			}
		}
		if (c < 0x20 && c != '\n' && c != '\r' && c != '\t') || c == 0x7f {
			st.Controls++
			continue
		}
		b.WriteByte(c)
	}
	return b.String(), st
}

// parseTallyXML: Tally ke jawab ko padhne ka ek hi raasta.
//
// 1.100: Tally ke jawab me control characters aate hain (\x04, \x0b, aur
// &#4; jaisa numeric reference). Go ka strict parser unhe "illegal character"
// keh kar poora jawab chhod deta hai. sanitizeXML inhe hata deta hai - par
// sirf wahi jagah jahan use bulaya jaye, aur kai jagah parseXML seedha raw
// jawab par chal raha tha. Ledger list ka jawab aisa hi ho to ledger ke naam
// khaali aate, aur "master Tally me hai" wala check chupchaap purane saved
// naam par chala jaata. Ab har Tally jawab yahin se guzarta hai.
//
// (Bytes jo Tally ne bheje, wo dumpReply me jyon ke tyon rakhe jaate hain -
// evidence saaf nahi hota, sirf padhne ke liye saaf hota hai.)
func parseTallyXML(resp string) (*Node, error) {
	clean, _ := sanitizeXML(resp)
	root, err := parseXML([]byte(clean))
	if err != nil {
		return nil, err
	}
	return root, nil
}

// dumpReply: jo bytes Tally ne bheje, wahi data file ke paas rakh do.
func dumpReply(form string, b []byte) string {
	dir := filepath.Join(BASE_DIR, PRIVATE_DIR)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return ""
	}
	p := filepath.Join(dir, "last-reply-"+form+".xml")
	if err := os.WriteFile(p, b, 0644); err != nil {
		return ""
	}
	// Jis reply me hamara test voucher hai, uski ek copy alag rakho - usi par
	// "Tally ne kya bheja" wala card chalta hai. Sirf file likhna hai.
	if PROBE_VOUCHER_NO != "" && strings.Contains(string(b), PROBE_VOUCHER_NO) {
		os.WriteFile(filepath.Join(dir, "last-reply-probe-voucher.xml"), b, 0644)
	}
	return filepath.Base(p)
}

var reVoucherBlock = regexp.MustCompile(`(?is)<VOUCHER\b[^>]*>(.*?)</VOUCHER>`)
var reTag = regexp.MustCompile(`(?is)<%s\b[^>]*>([^<]*)</%s>`)
var reAmount = regexp.MustCompile(`(?is)<AMOUNT\b[^>]*>([^<]*)</AMOUNT>`)
var reLedgerName = regexp.MustCompile(`(?is)<LEDGERNAME\b[^>]*>([^<]*)</LEDGERNAME>`)

func tagVal(block, tag string) string {
	re := regexp.MustCompile(fmt.Sprintf(`(?is)<%s\b[^>]*>([^<]*)</%s>`, tag, tag))
	m := re.FindStringSubmatch(block)
	if len(m) < 2 {
		return ""
	}
	return strings.TrimSpace(unescapeXML(m[1]))
}

func unescapeXML(s string) string {
	if s == "" {
		return s
	}
	// 1.142: pehle numeric entity (&#39; &#4; &#x41;), phir naam wali. Kram
	// maayne rakhta hai: "&amp;#39;" asli text hai, use decode nahi karna -
	// aur numeric pehle chalne se wahi hota hai, kyunki usme "&#" hai hi nahi.
	if strings.Contains(s, "&#") {
		s = decodeNumericEntities(s)
	}
	if strings.Contains(s, "&") {
		s = strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&apos;", "'").Replace(s)
	}
	return stripControlChars(s)
}

// decodeNumericEntities: &#39; aur &#x27; ko asli akshar me. Tally ye bhejta
// hai - apostrophe ke liye bhi, aur kabhi control character ke liye bhi
// (&#4;), jo XML me illegal hai par aata hai. Jo samajh na aaye wo jaisa hai
// waisa rehne do.
func decodeNumericEntities(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '&' && i+2 < len(s) && s[i+1] == '#' {
			j := i + 2
			base := 10
			if j < len(s) && (s[j] == 'x' || s[j] == 'X') {
				base = 16
				j++
			}
			k := j
			for k < len(s) && s[k] != ';' {
				k++
			}
			if k < len(s) && k > j {
				if n, err := strconv.ParseInt(s[j:k], base, 32); err == nil && n >= 0 && n <= 0x10FFFF {
					b.WriteRune(rune(n))
					i = k + 1
					continue
				}
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// stripControlChars: XML me jo control character nahi hone chahiye, unhe hata
// do - tab, nayi line aur CR chhod kar. Warna screen par ek anokha nishan
// aata hai aur naam toota dikhta hai.
func stripControlChars(s string) string {
	clean := true
	for i := 0; i < len(s); i++ {
		if c := s[i]; (c < 0x20 && c != '\t' && c != '\n' && c != '\r') || c == 0x7f {
			clean = false
			break
		}
	}
	if clean {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < 0x20 && c != '\t' && c != '\n' && c != '\r') || c == 0x7f {
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// looseResult: dheela reader kya dekha aur kya banaya - dono ginte hain,
// taaki chhoota hua data chup na rahe.
type looseResult struct {
	Records []map[string]string
	Blocks  int // reply me kitne <VOUCHER ...> blocks hain
	Matched int // kitne poore (band ho chuke) block mile
}

// reDSPAccInfo / reDSPAccName: report display shape ke ek row ke tukde.
var reDSPAccInfo = regexp.MustCompile(`(?is)<DSPACCINFO\b`)
var reDSPAccName = regexp.MustCompile(`(?is)<DSPACCNAME>\s*<DSPDISPNAME>(.*?)</DSPDISPNAME>`)

// reDSPDispName: har DSPDISPNAME - pehla account/particulars, doosra column.
var reDSPDispName = regexp.MustCompile(`(?is)<DSPDISPNAME>(.*?)</DSPDISPNAME>`)

// reTallyDate: reply me dikhne wali Tally date, jaise 1-Apr-2026 ya 01-Apr-2026.
var reTallyDate = regexp.MustCompile(`\b\d{1,2}-(?:Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec)-\d{4}\b`)
var reVoucherOpen = regexp.MustCompile(`(?is)<VOUCHER\b`)

// Voucher ke andar ki lines. Ye pehle chhod di jaati thin, isliye voucher
// kholne par sirf total dikhta tha. Ab har line bhi padhi jaati hai.
var reLedgerEntry = regexp.MustCompile(`(?is)<(?:ALL)?LEDGERENTRIES\.LIST\b[^>]*>(.*?)</(?:ALL)?LEDGERENTRIES\.LIST>`)
var reInvEntry = regexp.MustCompile(`(?is)<(?:ALL)?INVENTORYENTRIES\.LIST\b[^>]*>(.*?)</(?:ALL)?INVENTORYENTRIES\.LIST>`)

// kuch Tally builds "ALL" prefix ke bina bhejte hain - dono chalti hain
var reInvEntryOpen = regexp.MustCompile(`(?is)<(?:ALL)?INVENTORYENTRIES\.LIST\b[^>]*>`)
var reLedgerEntryOpen = regexp.MustCompile(`(?is)<(?:ALL)?LEDGERENTRIES\.LIST\b[^>]*>`)
var reLedgerEntryFull = regexp.MustCompile(`(?is)<(?:ALL)?LEDGERENTRIES\.LIST\b[^>]*>.*?</(?:ALL)?LEDGERENTRIES\.LIST>`)

// UDF: Tally ke user-defined field, jaise <UDF:BROKERNAME> ya <UDF:BAGWEIGHT>
var reUDFTag = regexp.MustCompile(`(?is)<UDF:([A-Za-z0-9_. ]+)\b[^>]*>([^<]*)</UDF:[A-Za-z0-9_. ]+>`)
var reLedgerOpen = regexp.MustCompile(`(?is)<LEDGER\b`)

// SIGN_LINE_DOC / SIGN_LINE_INV: kitni debit lines me amount negative tha
// (Tally ke document wali shakal) aur kitni me positive (ulta book).
var SIGN_LINE_DOC, SIGN_LINE_INV int

// AMT_SEEN: ek sync me har top-level AMOUNT kitni baar aaya. Voucher ka asli
// amount ek jaisa baar-baar nahi aata; party ka chalta balance aata hai.
var AMT_SEEN = map[string]int{}

// countTopAmounts: sync ke shuru me ek baar - har voucher block ka top-level
// AMOUNT ginti me daal do.
func countTopAmounts(clean string) {
	for _, m := range reVoucherBlock.FindAllStringSubmatch(clean, -1) {
		if v := voucherOwnAmount(m[1]); v != 0 {
			AMT_SEEN[fmt.Sprintf("%.2f", math.Abs(v))]++
		}
	}
}

// isDrLine: line debit hai ya nahi - ISDEEMEDPOSITIVE se.
func isDrLine(seg string) bool {
	return strings.EqualFold(strings.TrimSpace(unescapeXML(tagVal(seg, "ISDEEMEDPOSITIVE"))), "yes")
}

// voucherOwnAmount: voucher ka apna AMOUNT - ledger entries aur inventory
// entries ke bahar wala. Tally ke apne Sample XML me ye hota hi nahi; jahan
// hota hai wahan yahi sabse bharosemand figure hai.
func voucherOwnAmount(block string) float64 {
	rest := reInvEntry.ReplaceAllString(block, " ")
	rest = reLedgerEntryFull.ReplaceAllString(rest, " ")
	for _, m := range reAmount.FindAllStringSubmatch(rest, -1) {
		if v := amtOf(unescapeXML(strings.TrimSpace(m[1]))); v != 0 {
			return v
		}
	}
	return 0
}

// voucherAmountOf: voucher ka amount, teen tarteeb me, aur har jawab ke saath
// ki figure kahan se aaya. Tally ke apne document (Sample XML) me VOUCHER ke
// neeche AMOUNT hota hi nahi - sirf ledger lines hoti hain, jahan debit line
// ka amount negative hota hai. Isliye:
//
//  1. "tally"  - voucher ka apna AMOUNT (bahar wali line), jahan ho
//  2. "party"  - party ledger line (ISPARTYLEDGER Yes) ka amount
//  3. "sides"  - Dr jod aur Cr jod me se bada
//  4. "none"   - kuch bhi nahi mila: amount khaali, andaza nahi
func voucherAmountOf(block string) (float64, string) {
	own := voucherOwnAmount(block)
	lineAmt, lineSrc := amountFromLines(block)
	repeated := AMT_SEEN[fmt.Sprintf("%.2f", math.Abs(own))] >= 5
	if own != 0 {
		// 1. Lines se milta hai: ye voucher ka apna amount hai, chahe wahi
		// figure kai vouchers par aaye (ek jaisi bikri asli baat hai).
		if lineSrc != "none" && math.Abs(math.Abs(own)-lineAmt) <= 1 {
			return math.Abs(own), "tally"
		}
		// 2. Lines hain par mel nahi - aur kai vouchers par wahi figure:
		// chalta balance. Lines ka figure lo.
		if lineSrc != "none" {
			return lineAmt, lineSrc
		}
		// 3. Lines hi nahi: kai vouchers par wahi figure = chalta balance ki
		// shakal. Aisa figure dikhana galat hoga, isliye amount hi nahi.
		if repeated {
			return 0, "none"
		}
		// 4. Lines nahi, figure dohra nahi raha: Tally ka figure, par
		// "unchecked" - jaanchne ko kuch tha hi nahi.
		return math.Abs(own), "tally-unchecked"
	}
	return lineAmt, lineSrc
}

// finalizeAmounts: poore sync ke rows par ek baar - top-level AMOUNT jo kai
// vouchers par dohra hai aur jiske saath koi ledger line nahi, wo chalta
// balance ki shakal hai; aisa amount hataya jata hai, andaza nahi lagaya.
func finalizeAmounts(rows []map[string]string) (cleared int) {
	count := map[string]int{}
	for _, r := range rows {
		if t := strings.TrimSpace(r["_top_amt"]); t != "" {
			count[t]++
		}
	}
	for _, r := range rows {
		t := strings.TrimSpace(r["_top_amt"])
		if t == "" || count[t] < 5 {
			continue
		}
		if ls := strings.TrimSpace(r["_line_src"]); ls != "none" && ls != "" {
			// Lines hain: unka figure pehle se hi laga hua hai.
			continue
		}
		if r["_amount_src"] == "tally-unchecked" {
			delete(r, "amount")
			r["_amount_src"] = "none"
			cleared++
		}
	}
	return cleared
}

// amountFromLines: party line, warna dono taraf ka bada jod.
func amountFromLines(block string) (float64, string) {
	var drSum, crSum float64
	var party float64
	for _, m := range reLedgerEntry.FindAllStringSubmatch(block, -1) {
		seg := m[1]
		amt := amtOf(unescapeXML(strings.TrimSpace(tagVal(seg, "AMOUNT"))))
		// 1.198: Tally ke document ke hisaab se debit line ISDEEMEDPOSITIVE Yes
		// hoti hai aur uska AMOUNT negative. Ye har line par likha hota hai,
		// isliye poore book ke vote se pehle yahi ginti hoti hai.
		if isDrLine(seg) {
			if amt < 0 {
				SIGN_LINE_DOC++
			} else if amt > 0 {
				SIGN_LINE_INV++
			}
		}
		isParty := strings.EqualFold(strings.TrimSpace(unescapeXML(tagVal(seg, "ISPARTYLEDGER"))), "yes")
		isDr := strings.EqualFold(strings.TrimSpace(unescapeXML(tagVal(seg, "ISDEEMEDPOSITIVE"))), "yes")
		if isParty && party == 0 && amt != 0 {
			party = amt
			if party < 0 {
				party = -party
			}
		}
		if isDr || amt < 0 {
			if amt < 0 {
				drSum += -amt
			} else {
				drSum += amt
			}
		} else {
			crSum += amt
		}
	}
	if party != 0 {
		return party, "party"
	}
	if drSum > 0 || crSum > 0 {
		if drSum > crSum {
			return drSum, "sides"
		}
		return crSum, "sides"
	}
	return 0, "none"
}

// attachEntryLines: strict parse ke rows par bhi voucher ke apne item aur
// ledger lines lagao. 1.172: pehle sirf fallback reader ye lines deta tha,
// isliye strict path se aaya har voucher khaali items ke saath aage jata tha.
//
// 1.228: do galtiyan yahin thi - (a) ye function kabhi call hi nahi hota tha,
// isliye strict parse se aaya har voucher bina ledger lines ke aage jaata tha
// (Bank book khaali, running balance gayab, "no voucher moves this ledger"),
// aur (b) rows number se jodi jaati thin, isliye ek hi number wale do vouchers
// me lines aakhri row par chadh jaati thin. Ab block aur row dono document ki
// tarteeb me hain, to usi tarteeb me jode jaate hain.
func attachEntryLines(rows []map[string]string, clean string) {
	if len(rows) == 0 {
		return
	}
	countTopAmounts(clean)
	blocks := reVoucherBlock.FindAllStringSubmatch(clean, -1)
	if len(blocks) == 0 {
		return
	}
	same := len(blocks) == len(rows)
	byNo := map[string]map[string]string{}
	byNoDate := map[string]map[string]string{}
	if !same {
		for _, r := range rows {
			no := strings.ToLower(strings.TrimSpace(pick(r, "vouchernumber", "no")))
			if no == "" {
				continue
			}
			byNo[no] = r
			byNoDate[no+"|"+strings.TrimSpace(pick(r, "date", "voucherdate"))] = r
		}
	}
	for i, m := range blocks {
		blk := m[1]
		var row map[string]string
		if same {
			row = rows[i]
		} else {
			no := strings.ToLower(strings.TrimSpace(unescapeXML(tagVal(blk, "VOUCHERNUMBER"))))
			dt := strings.TrimSpace(unescapeXML(tagVal(blk, "DATE")))
			if r, ok := byNoDate[no+"|"+dt]; ok {
				row = r
			} else {
				row = byNo[no]
			}
		}
		if row == nil {
			continue
		}
		fillFromVoucherBlock(row, blk)
	}
}

// fillFromVoucherBlock: ek voucher block se row ko wahi cheezein do jo dheela
// reader deta hai, par strict parse ki apni fields chhore bina.
func fillFromVoucherBlock(row map[string]string, blk string) {
	// 1.228: amount hamesha usi tarteeb se - voucher ka apna AMOUNT, phir party
	// line, phir Dr/Cr jod. Pehle strict path par block ka AAKHRI <AMOUNT> leaf
	// amount ban jaata tha, jo Round Off line ka ho sakta hai.
	if amt, src := voucherAmountOf(blk); src != "none" {
		row["amount"] = fmt.Sprintf("%.2f", amt)
		row["_amount_src"] = src
	} else if strings.TrimSpace(row["amount"]) != "" {
		delete(row, "amount")
		row["_amount_src"] = "none"
	}
	if own := voucherOwnAmount(blk); own != 0 {
		row["_top_amt"] = fmt.Sprintf("%.2f", math.Abs(own))
	}
	if la, ls := amountFromLines(blk); ls != "none" {
		row["_line_amt"] = fmt.Sprintf("%.2f", la)
		row["_line_src"] = ls
	}
	if row["_ledgers"] == "" {
		if l := ledgerLinesOf(blk); l != "" {
			row["_ledgers"] = l
		}
	}
	if row["_items"] == "" {
		if it := itemLinesOf(blk); it != "" {
			row["_items"] = it
		}
	}
	if row["_bank"] == "" {
		if bk := bankLinesOf(blk); bk != "" {
			row["_bank"] = bk
		}
	}
	if row["_udf"] == "" {
		if ud := udfLinesOf(blk); ud != "" {
			row["_udf"] = ud
		}
	}
	if row["_fields"] == "" {
		if fl := voucherFieldsOf(blk); fl != "" {
			row["_fields"] = fl
		}
	}
	censusBlock(row["vouchertypename"], blk)
}

// looseVouchers: strict parse fail ho jaye to bhi voucher records nikaalo.
func looseVouchers(s string) looseResult {
	countTopAmounts(s)
	var res looseResult
	res.Blocks = len(reVoucherOpen.FindAllString(s, -1))
	for _, m := range reVoucherBlock.FindAllStringSubmatch(s, -1) {
		res.Matched++
		block := m[1]
		row := map[string]string{}
		for _, t := range []string{"DATE", "VOUCHERTYPENAME", "VOUCHERNUMBER", "PARTYLEDGERNAME", "NARRATION"} {
			if v := tagVal(block, t); v != "" {
				row[strings.ToLower(t)] = v
			}
		}
		party := row["partyledgername"]
		var best float64
		for _, a := range reAmount.FindAllStringSubmatch(block, -1) {
			if v := amtOf(unescapeXML(strings.TrimSpace(a[1]))); v < 0 {
				if -v > best {
					best = -v
				}
			} else if v > best {
				best = v
			}
		}
		if best == 0 {
			for _, a := range reAmount.FindAllStringSubmatch(block, -1) {
				if v := amtOf(unescapeXML(strings.TrimSpace(a[1]))); v != 0 {
					best = v
					break
				}
			}
		}
		// 1.172: pehle voucher ka apna AMOUNT dekha jata hai (jo ledger aur
		// inventory lines ke bahar hota hai). Na mile to sabse bada figure
		// rakha jata hai - par use "guess" likh diya jata hai, taaki aage koi
		// screen use Tally ka amount batakar na dikhaye.
		if amt, src := voucherAmountOf(block); src != "none" {
			row["amount"] = fmt.Sprintf("%.2f", amt)
			row["_amount_src"] = src
		}
		// Guard ko poore sync par chalana hai, ek reply par nahi: Day Book din
		// dar din chalta hai, isliye ginti yahan sirf jama hoti hai aur faisla
		// finalizeAmounts me hota hai (main.go, Day Book ke baad).
		if own := voucherOwnAmount(block); own != 0 {
			row["_top_amt"] = fmt.Sprintf("%.2f", math.Abs(own))
		}
		if la, ls := amountFromLines(block); ls != "none" {
			row["_line_amt"] = fmt.Sprintf("%.2f", la)
			row["_line_src"] = ls
		}
		if party == "" {
			if l := reLedgerName.FindStringSubmatch(block); len(l) == 2 {
				row["partyledgername"] = strings.TrimSpace(unescapeXML(l[1]))
			}
		}
		if led := ledgerLinesOf(block); led != "" {
			row["_ledgers"] = led
		}
		if it := itemLinesOf(block); it != "" {
			row["_items"] = it
		}
		if bk := bankLinesOf(block); bk != "" {
			row["_bank"] = bk
		}
		if ud := udfLinesOf(block); ud != "" {
			row["_udf"] = ud
		}
		if fl := voucherFieldsOf(block); fl != "" {
			row["_fields"] = fl
		}
		censusBlock(row["vouchertypename"], block)
		if len(row) > 0 {
			res.Records = append(res.Records, row)
		}
	}
	return res
}

var reTagOpen = regexp.MustCompile(`<([A-Za-z0-9_.:]+)`)

// tagCensus: reply me kaun-kaun se tags hain aur kitne - isse pata chalta hai
// Tally ne report bheji hai ya kuch aur.
func tagCensus(s string, n int) string {
	counts := map[string]int{}
	for _, m := range reTagOpen.FindAllStringSubmatch(s, -1) {
		counts[strings.ToUpper(m[1])]++
	}
	type kv struct {
		k string
		v int
	}
	list := make([]kv, 0, len(counts))
	for k, v := range counts {
		list = append(list, kv{k, v})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].v != list[j].v {
			return list[i].v > list[j].v
		}
		return list[i].k < list[j].k
	})
	if len(list) > n {
		list = list[:n]
	}
	parts := make([]string, 0, len(list))
	for _, it := range list {
		parts = append(parts, fmt.Sprintf("%s %d", it.k, it.v))
	}
	return strings.Join(parts, ", ")
}

var reEnvelopePrefix = regexp.MustCompile(`(?is)^\s*<ENVELOPE>.*?<BODY>`)

// stripEnvelope: jawab ke shuru ka envelope hata do, taaki asli content dikhe.
func stripEnvelope(s string) string {
	return reEnvelopePrefix.ReplaceAllString(s, "<BODY>")
}

// monthsBetween: FROM_DATE se TO_DATE tak har mahine ka (pehla din, aakhri din).
func monthsBetween(from, to string) [][2]string {
	if len(from) != 8 || len(to) != 8 {
		return nil
	}
	y, mth := 0, 0
	fmt.Sscanf(from[0:4], "%d", &y)
	fmt.Sscanf(from[4:6], "%d", &mth)
	if y == 0 || mth == 0 {
		return nil
	}
	var out [][2]string
	for i := 0; i < 36; i++ {
		if mth < 1 || mth > 12 {
			break
		}
		start := fmt.Sprintf("%04d%02d01", y, mth)
		last := time.Date(y, time.Month(mth)+1, 0, 0, 0, 0, 0, time.UTC).Day()
		end := fmt.Sprintf("%04d%02d%02d", y, mth, last)
		if end < from || start > to {
			mth++
			if mth > 12 {
				mth = 1
				y++
			}
			continue
		}
		if start < from {
			start = from
		}
		if end > to {
			end = to
		}
		out = append(out, [2]string{start, end})
		if end >= to {
			break
		}
		mth++
		if mth > 12 {
			mth = 1
			y++
		}
	}
	return out
}

// dateSpanMonths: reply me jo dates hain wo kitne mahine chhoote hain.
func dateSpanMonths(rows []map[string]string) int {
	lo, hi := "", ""
	for _, r := range rows {
		d := strings.TrimSpace(pick(r, "date", "vchdate"))
		if len(d) != 8 {
			continue
		}
		if lo == "" || d < lo {
			lo = d
		}
		if d > hi {
			hi = d
		}
	}
	if lo == "" {
		return 0
	}
	return len(monthsBetween(lo, hi))
}

// distinctDates: kitne alag-alag voucher dates hain.
func distinctDates(rows []map[string]string) int {
	seen := map[string]bool{}
	for _, r := range rows {
		if d := strings.TrimSpace(pick(r, "date", "vchdate")); d != "" {
			seen[d] = true
		}
	}
	return len(seen)
}

// dedupVouchers: walk me ek voucher do baar na aaye.
func dedupVouchers(rows []map[string]string) []map[string]string {
	// 1.383: pehchan pehle Tally ki apni (GUID / ALTERID). Uske bina
	// date|number|party|amount par group, par merge sirf tab jab type bhi
	// ek ho - warna ek hi din, ek hi number, ek hi party aur ek hi amount
	// wala Receipt aur Payment ek ho jaate the.
	groups := map[string][]int{}
	out := make([]map[string]string, 0, len(rows))
	for _, r := range rows {
		k := voucherIdentity(r)
		if k == "" {
			k = strings.Join([]string{pick(r, "date"), pick(r, "vouchernumber"), pick(r, "partyledgername"), pick(r, "amount")}, "|")
		}
		// 1.59: khaali key par dedupe khatarnak hai. Agar number aur amount
		// dono khaali hain to key ka matlab hi nahi - aise row ko alag rakho.
		// (Isi se ek voucher doosre ka number le leta tha.)
		if pick(r, "vouchernumber") == "" && pick(r, "amount") == "" {
			out = append(out, r)
			continue
		}
		rt := strings.TrimSpace(pick(r, "vouchertypename", "vouchertype"))
		merged := false
		for _, i := range groups[k] {
			ot := strings.TrimSpace(pick(out[i], "vouchertypename", "vouchertype"))
			if !(ot == rt || ot == "" || rt == "") {
				continue
			}
			// Ek hi voucher do baar: jis copy me zyada lines hain wahi rakho.
			// Pehle cache wali copy jeet jaati thi, isliye incremental sync ke
			// baad voucher bina lines ka reh jaata tha.
			if rowLineCount(r) > rowLineCount(out[i]) {
				// type khaali ho to naye record se bhar do
				if ot == "" && rt != "" {
					if _, has := r["vouchertypename"]; has {
						out[i]["vouchertypename"] = r["vouchertypename"]
					} else if _, has := r["vouchertype"]; has {
						out[i]["vouchertype"] = r["vouchertype"]
					}
				}
				out[i] = r
			} else {
				// Sirf line data copy karo - number, date, party, amount kabhi
				// nahi. Warna ek voucher doosre ki pehchaan le leta hai.
				for _, kk := range []string{"_ledgers", "_items", "_bank", "_shape"} {
					if vv, ok := r[kk]; ok && vv != "" {
						if _, has := out[i][kk]; !has {
							out[i][kk] = vv
						}
					}
				}
				// _fields/_udf naam->value hain, isliye key ke hisaab se jodo:
				// purane record me jo field nahi thi wo naye se aa jaye, par
				// kisi doosre voucher ki cheez nahi ghusni chahiye.
				out[i]["_fields"] = unionLines(out[i]["_fields"], r["_fields"])
				out[i]["_udf"] = unionLines(out[i]["_udf"], r["_udf"])
			}
			merged = true
			break
		}
		if merged {
			continue
		}
		groups[k] = append(groups[k], len(out))
		out = append(out, r)
	}
	return out
}

// unionLines: "naam\tvalue" lines ka union, pehla (purana) jeetta hai.
func unionLines(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	seen := map[string]bool{}
	var out []string
	for _, l := range strings.Split(a, "\n") {
		if strings.TrimSpace(l) == "" {
			continue
		}
		seen[strings.SplitN(l, "\t", 2)[0]] = true
		out = append(out, l)
	}
	for _, l := range strings.Split(b, "\n") {
		if strings.TrimSpace(l) == "" {
			continue
		}
		k := strings.SplitN(l, "\t", 2)[0]
		if !seen[k] {
			seen[k] = true
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// rowLineCount: is row me kitni line entries hain (ledger + item).
func rowLineCount(r map[string]string) int {
	n := 0
	for _, k := range []string{"_ledgers", "_items"} {
		if v := strings.TrimSpace(r[k]); v != "" {
			n += len(strings.Split(v, "\n"))
		}
	}
	return n
}

var reDSPInfo = regexp.MustCompile(`(?is)<DSPACCINFO\b`)

// dspRows: Tally ki report display shape (DSPACCINFO/DSPDISPNAME/DSPCLAMT).
// Isme voucher nahi hote, sirf naam aur amount - Trial Balance ke liye kaam ka.
func dspRows(s string) []map[string]string {
	parts := reDSPInfo.Split(s, -1)
	var out []map[string]string
	for i, p := range parts {
		if i == 0 {
			continue
		}
		// 1.142: entity aur control character yahan se saaf hote hain - warna
		// screen par "Ungrouped&#39;s A" jaisa naam aata hai.
		name := strings.TrimSpace(unescapeXML(tagVal(p, "DSPDISPNAME")))
		if name == "" {
			continue
		}
		row := map[string]string{"name": name, "_shape": "dsp"}
		if v := tagVal(p, "DSPCLAMT"); v != "" {
			row["closingbalance"] = v
		} else if v := tagVal(p, "DSPDRAMT"); v != "" {
			row["closingbalance"] = v
		}
		// 1.58: Stock Summary report quantity bhi bhejti hai to use bhi lo.
		for _, t := range []string{"DSPCLQTY", "DSPCLOSINGQTY", "DSPCLOSINGBALANCE"} {
			if v := tagVal(p, t); v != "" {
				row["closingqty"] = v
				break
			}
		}
		for _, t := range []string{"DSPOPQTY", "DSPOPENINGQTY", "DSPOPENINGBALANCE"} {
			if v := tagVal(p, t); v != "" {
				row["openingqty"] = v
				break
			}
		}
		out = append(out, row)
	}
	return out
}

var reCompanyName = regexp.MustCompile(`(?is)<COMPANY\s+NAME="([^"]+)"`)

// companyNames: Tally ne jo companies report ki hain, sab ke naam.
func companyNames(resp string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range reCompanyName.FindAllStringSubmatch(resp, -1) {
		n := strings.TrimSpace(unescapeXML(m[1]))
		if n == "" || seen[strings.ToLower(n)] {
			continue
		}
		seen[strings.ToLower(n)] = true
		out = append(out, n)
	}
	return out
}

// dateSpan: records me sabse pehli aur sabse aakhri voucher date.
func dateSpan(rows []map[string]string) string {
	lo, hi := "", ""
	for _, r := range rows {
		d := strings.TrimSpace(pick(r, "date", "vchdate"))
		if d == "" {
			continue
		}
		if lo == "" || d < lo {
			lo = d
		}
		if d > hi {
			hi = d
		}
	}
	if lo == "" {
		return ""
	}
	return fmt.Sprintf("voucher dates: %s to %s (%d records)", lo, hi, len(rows))
}

// replyHead: pehle 300 characters, ek line me, log ke liye.
func replyHead(s string) string {
	return firstChars(strings.Join(strings.Fields(s), " "), 300)
}

// ledgerLinesOf: voucher ki ledger entries -> "naam\tamount\tD|C" lines.
func ledgerLinesOf(block string) string {
	var out []string
	for _, m := range reLedgerEntry.FindAllStringSubmatch(block, -1) {
		seg := m[1]
		name := strings.TrimSpace(unescapeXML(tagVal(seg, "LEDGERNAME")))
		if name == "" {
			continue
		}
		amt := amtOf(unescapeXML(strings.TrimSpace(tagVal(seg, "AMOUNT"))))
		dr := "C"
		if amt < 0 {
			dr = "D"
		}
		if v := strings.ToLower(strings.TrimSpace(tagVal(seg, "ISDEEMEDPOSITIVE"))); v == "yes" {
			dr = "D"
		}
		// Raqam hamesha absolute; Dr/Cr alag column me. Screen par bhi wahi.
		if amt < 0 {
			amt = -amt
		}
		out = append(out, fmt.Sprintf("%s\t%.2f\t%s", name, amt, dr))
	}
	return strings.Join(out, "\n")
}

// 1.417: bankLinesOf - bank ledger line ki BANKALLOCATIONS: Tally ka apna
// transaction type (Cheque, e-Fund Transfer ...), transfer mode (NEFT/RTGS/
// IMPS), instrument no. aur date. Pehle mode sirf narration se padha jaata
// tha; jo Tally khud bhejta hai wahi pehle. Shape: "ledger\ttype\tmode\tno\tdate".
var reBankAlloc = regexp.MustCompile(`(?is)<BANKALLOCATIONS\.LIST\b[^>]*>(.*?)</BANKALLOCATIONS\.LIST>`)

func bankLinesOf(block string) string {
	var out []string
	for _, m := range reLedgerEntry.FindAllStringSubmatch(block, -1) {
		seg := m[1]
		name := strings.TrimSpace(unescapeXML(tagVal(seg, "LEDGERNAME")))
		if name == "" {
			continue
		}
		for _, b := range reBankAlloc.FindAllStringSubmatch(seg, -1) {
			f := func(t string) string {
				v := strings.TrimSpace(unescapeXML(tagVal(b[1], t)))
				return strings.NewReplacer("\t", " ", "\n", " ").Replace(v)
			}
			typ, mode, no, dt := f("TRANSACTIONTYPE"), f("TRANSFERMODE"), f("INSTRUMENTNUMBER"), f("INSTRUMENTDATE")
			if typ == "" && mode == "" && no == "" {
				continue
			}
			out = append(out, strings.Join([]string{name, typ, mode, no, dt}, "\t"))
		}
	}
	return strings.Join(out, "\n")
}

// itemLinesOf: voucher ki inventory entries -> "item\tqty\trate\tamount\tgodown".
func itemLinesOf(block string) string {
	var out []string
	for _, m := range reInvEntry.FindAllStringSubmatch(block, -1) {
		seg := m[1]
		item := strings.TrimSpace(unescapeXML(tagVal(seg, "STOCKITEMNAME")))
		if item == "" {
			continue
		}
		qty := strings.TrimSpace(unescapeXML(tagVal(seg, "BILLEDQTY")))
		if qty == "" {
			qty = strings.TrimSpace(unescapeXML(tagVal(seg, "ACTUALQTY")))
		}
		rate := amtOf(unescapeXML(strings.TrimSpace(tagVal(seg, "RATE"))))
		amt := amtOf(unescapeXML(strings.TrimSpace(tagVal(seg, "AMOUNT"))))
		godown := strings.TrimSpace(unescapeXML(tagVal(seg, "GODOWNNAME")))
		// line par lage UDF (jaise gross/less/nett ya bori ka vajan)
		ud := []string{}
		for _, u := range reUDFTag.FindAllStringSubmatch(seg, -1) {
			nm := udfName(u[1])
			vv := strings.TrimSpace(unescapeXML(u[2]))
			if nm != "" && vv != "" {
				ud = append(ud, nm+"="+vv)
			}
		}
		// Invoice par jo dikhta hai wahi: HSN, GST%, aur item ki description
		// (usme hi bori ka vajan likha hota hai - jaisa likha hai waisa).
		ex := []string{}
		// Har field ke liye Tally ke kai possible tag naam. Jo mila wahi; na
		// mila to field khaali rehta hai (0 nahi).
		wants := [][2]interface{}{
			{"HSN", []string{"HSNCODE", "HSN", "GSTHSNNAME", "HSNNAME"}},
			{"GST", []string{"GSTTAXRATE", "GSTRATE", "GST RATE", "TAXRATE", "GSTRATEDETAILS"}},
			{"RATE2", []string{"RATE", "ACTUALRATE", "BILLEDRATE"}},
			{"DESC", []string{"DESCRIPTION", "BASICUSERDESCRIPTION", "NARRATION"}},
		}
		for _, w := range wants {
			key := w[0].(string)
			for _, tg := range w[1].([]string) {
				if vv := strings.TrimSpace(unescapeXML(tagVal(seg, tg))); vv != "" {
					if key == "RATE2" {
						if rate == 0 {
							if rv := amtOf(vv); rv != 0 {
								rate = rv
							}
						}
						continue
					}
					ex = append(ex, key+"="+vv)
					break
				}
			}
		}
		out = append(out, fmt.Sprintf("%s\t%s\t%.2f\t%.2f\t%s\t%s\t%s", item, qty, rate, amt, godown, strings.Join(ud, ";"), strings.Join(ex, ";")))
	}
	return strings.Join(out, "\n")
}

// udfName: Tally UDF ke naam ke saath suffix jod deta hai - <UDF:VCHSALESMANNAME.DESC>
// ya <UDF:VMETER.LIST>, aur kabhi attribute ke saath "VCHSALESMANNAME DESC".
// Asli field ka naam pehla hissa hai. 1.145: isi wajah se Rajiv ke vouchers par
// broker ka naam aa kar bhi "no broker" dikh raha tha - value thi, naam alag tha.
func udfName(raw string) string {
	n := strings.TrimSpace(raw)
	for _, suf := range []string{" DESC", " LIST"} {
		if len(n) > len(suf) && strings.EqualFold(n[len(n)-len(suf):], suf) {
			n = strings.TrimSpace(n[:len(n)-len(suf)])
		}
	}
	if i := strings.Index(n, "."); i > 0 {
		n = n[:i]
	}
	return strings.TrimSpace(n)
}

// udfLinesOf: user-defined fields jo Tally ne bheje -> "NAAM\tvalue".
func udfLinesOf(block string) string {
	var out []string
	seen := map[string]bool{}
	raw := map[string]string{}
	// 1.148: jab Tally me TDL load nahi hota (ya export ke waqt naam nahi
	// jaanta), UDF ka naam "_UDF_536871287" jaisa aata hai. Asli pehchaan
	// INDEX (aur TYPE) hai, jo Rajiv ke TDL me likha hai. Pehle index se naam
	// lagao, phir baaki parsing waisi hi.
	block = udfByIndex(block)
	for _, m := range reUDFTag.FindAllStringSubmatch(block, -1) {
		name := udfName(m[1])
		val := strings.TrimSpace(unescapeXML(m[2]))
		if name == "" || val == "" {
			continue
		}
		// 1.141: UDF set na ho to Tally field ka apna system naam bhej deta
		// hai. Wo naam koi value nahi hai.
		if strings.EqualFold(val, name) || strings.EqualFold(val, "Not Applicable") {
			continue
		}
		raw[strings.ToUpper(name)] = val
		seen[strings.ToUpper(name)] = true
		out = append(out, name+"\t"+val)
	}
	// 1.57: broker/salesman Tally me UDF nahi, apna field hota hai - wo
	// <SALESMANNAME> jaisa tag bankar aata hai, UDF: ke bina. Use bhi lo.
	// 1.64: Rajiv ke apne TDL ke field naam - SVCHSalesmanName salesman hai,
	// $$DLFREIGHT freight ki rakam. Naam wahin se, andaza nahi.
	for _, f := range [][2]string{
		// 1.141: Rajiv ke apne TDL (Salesman1.txt) se, shabd-ba-shabd.
		// VCHSalesmanName voucher par type kiya hua broker hai; MSVCHSalesman
		// usi ki copy hai jo register chhapta hai. Isliye yahi do pehle.
		{"VCHSALESMANNAME", "SALESMANNAME"},
		{"MSVCHSALESMAN", "SALESMANNAME"},
		// SalesmanName company/master wala naam hai (Broker Master ka apna
		// field) - voucher par aata hi nahi. Phir bhi peeche rakha hai, aur
		// iske aage jo purane naam hain wo waise hi hain.
		{"SALESMANNAME", "SALESMANNAME"},
		{"VCSALESMANNAME", "SALESMANNAME"},
		{"SALESMAN", "SALESMANNAME"},
		{"SALESMAN_NAME", "SALESMANNAME"},
		{"BROKER", "BROKER"},
		{"BROKERNAME", "BROKERNAME"},
		{"BASICBROKERNAME", "BROKERNAME"},
		// "for Dalali.txt" me field ka naam TDLFREIGHT hai, DLFREIGHT nahi.
		{"TDLFREIGHT", "DLFREIGHT"},
		{"DLFREIGHT", "DLFREIGHT"},
		{"SVCHPARTYLEDGERNAME", "PARTYLEDGERNAME"},
	} {
		if seen[f[1]] {
			continue
		}
		v := strings.TrimSpace(unescapeXML(tagVal(block, f[0])))
		if v == "" {
			// UDF ke roop me aaya ho to wahan se - Tally UDF ko <UDF:NAAM>
			// me bhejta hai, aur naam wahi hota hai jo TDL me hai.
			v = raw[f[0]]
		}
		// 1.141: jab UDF set hi nahi hua hota, Tally uski jagah field ka apna
		// system naam bhej deta hai (Rajiv ke TDL isi liye $$IsSysName se
		// rok lagate hain). Wo naam koi value nahi hai.
		if v == "" || strings.EqualFold(v, f[0]) || strings.EqualFold(v, "Not Applicable") {
			continue
		}
		seen[f[1]] = true
		out = append(out, f[1]+"\t"+v)
	}
	return strings.Join(out, "\n")
}

// voucherFieldsOf: bill par chhapte wahi field - reference, transport,
// destination, e-way bill, L.R no, party GSTIN. Jo Tally ne bheja wahi.
func voucherFieldsOf(block string) string {
	want := [][2]string{
		{"REFERENCE", "Reference"},
		// 1.57: invoice par "Challan No." - DN select karne par Tally yahi
		// bharta hai. Ye tags sirf padhe jaate hain, maange nahi jaate.
		{"CHALLANNUMBER", "Challan no"},
		{"CHALLANNO", "Challan no"},
		{"CHALLAN", "Challan no"},
		{"VOUCHERREFERENCENO", "Reference no"},
		{"DISPATCHTHROUGH", "Transport"},
		// 1.141: spicehouse.txt ke apne field - transport (pre-carriage) aur
		// final destination, jo voucher par hote hain.
		{"BASICSHIPPEDBY", "Transport"},
		{"BASICSHIPPEDBY1", "Transport"},
		{"DESPATCHTHROUGHNAME", "Transport"},
		// 1.63: dispatch block ke apne tag - transport, LR, gaadi ka number
		{"TRANSPORTERNAME", "Transport"},
		// 1.64: TDL ke apne naam jo Rajiv ne bheje
		{"DLFREIGHT", "Freight"},
		{"SVCHPARTYLEDGERNAME", "Party ledger"},
		{"TRANSPORTERID", "Transporter ID"},
		{"LRNO", "L.R no"},
		{"RRNONO", "L.R no"},
		{"VEHICLENUMBER", "Vehicle no"},
		{"BASICFINALDESTINATION", "Destination"},
		{"DESPATCHTDESTNAME", "Destination"},
		{"DESTINATION", "Destination"},
		{"BILLTOPLACE", "Destination"},
		{"BASICBUYERNAME", "Buyer"},
		{"PARTYGSTIN", "Party GSTIN"},
		{"CONSIGNEEGSTIN", "Consignee GSTIN"},
		{"BILLOFSUPPLYSTATE", "State"},
		{"EWAYBILLNO", "E-way bill"},
		{"LRNO", "L.R no"},
		{"DUE_DATE", "Due date"},
		// 6:36pm: Tally apna tag DUEDATE bhejta hai (collection me DueDate
		// maanga jaata hai). Bina is line ke due date kabhi nahi aati thi.
		{"DUEDATE", "Due date"},
	}
	// 1.61: Delivery Note number Tally me Dispatch Details ke tracking numbers
	// me hota hai - na Challan No., na Reference, na UDF.
	var tn []string
	for _, tag := range []string{"TRACKINGNUMBER", "DELIVERYNOTENO", "DELIVERYNOTE"} {
		for _, m := range regexp.MustCompile(`(?is)<`+tag+`(?:\s[^>]*)?>([^<]*)</`+tag+`>`).FindAllStringSubmatch(block, -1) {
			v := strings.TrimSpace(unescapeXML(m[1]))
			if v != "" && !strings.EqualFold(v, "Not Applicable") {
				tn = append(tn, v)
			}
		}
	}
	seen := map[string]bool{}
	var out []string
	if len(tn) > 0 {
		out = append(out, "Delivery note no(s)\t"+strings.Join(tn, ", "))
		seen["Delivery note no(s)"] = true
	}
	for _, w := range want {
		v := strings.TrimSpace(unescapeXML(tagVal(block, w[0])))
		if v == "" || seen[w[1]] {
			continue
		}
		seen[w[1]] = true
		out = append(out, w[1]+"\t"+v)
	}
	return strings.Join(out, "\n")
}

// 1.148: Rajiv ke TDL files ka [System: UDF] - TYPE:INDEX -> field ka naam.
// (Salesman1.txt, for Dalali.txt, spicehouse.txt.) Yahi naam Tally tab
// bhejta hai jab TDL load ho; load na ho to sirf index aata hai.
var udfIndexNames = map[string]string{
	"STRING:375":   "VCHSALESMANNAME",
	"STRING:365":   "MSVCHSALESMAN",
	"AMOUNT:366":   "TDLFREIGHT",
	"AMOUNT:560":   "BROKERAGERATEST",
	"AMOUNT:8758":  "DDINV_BROKERRATE",
	"STRING:1103":  "DESPATCHTHROUGHNAME",
	"STRING:11041": "DESPATCHTDESTNAME",
	"STRING:25111": "BASICSHIPPEDBY",
	"STRING:25112": "BASICSHIPPEDBY1",
	"STRING:25113": "BASICSHIPPEDDEST",
	"STRING:25114": "BASICFINALDESTINATION",
}

var reUDFListIdx = regexp.MustCompile(`(?is)<UDF:(_UDF_[0-9]+)\.LIST\b([^>]*)>`)
var reUDFAnon = regexp.MustCompile(`(?i)_UDF_([0-9]+)\b`)
var reAttrType = regexp.MustCompile(`(?i)\bTYPE="([^"]*)"`)
var reAttrIndex = regexp.MustCompile(`(?i)\bINDEX="([0-9]+)"`)

// udfByIndex: "_UDF_<n>" ko asli naam se badal do, jahan TDL se pata ho.
func udfByIndex(block string) string {
	if !strings.Contains(strings.ToUpper(block), "_UDF_") {
		return block
	}
	repl := map[string]string{}
	// 1. .LIST wrapper par TYPE aur INDEX dono hote hain - sabse pakka.
	for _, m := range reUDFListIdx.FindAllStringSubmatch(block, -1) {
		typ, idx := "", ""
		if t := reAttrType.FindStringSubmatch(m[2]); len(t) == 2 {
			typ = strings.ToUpper(strings.TrimSpace(t[1]))
		}
		if i := reAttrIndex.FindStringSubmatch(m[2]); len(i) == 2 {
			idx = i[1]
		}
		if nm := udfIndexNames[typ+":"+idx]; nm != "" {
			repl[strings.ToUpper(m[1])] = nm
		}
	}
	// 2. wrapper na ho: naam ke number ke neeche ke bits hi index hain
	//    (536871287 = 0x20000000 + 375). Sirf tab jab wo index akela ho.
	for _, m := range reUDFAnon.FindAllStringSubmatch(block, -1) {
		key := "_UDF_" + m[1]
		if _, ok := repl[key]; ok {
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		idx := strconv.Itoa(n & 0xFFFFF)
		hit := ""
		for k, v := range udfIndexNames {
			if strings.HasSuffix(k, ":"+idx) {
				if hit != "" {
					hit = "" // do type ek index par - andaza nahi
					break
				}
				hit = v
			}
		}
		if hit != "" {
			repl[key] = hit
		}
	}
	if len(repl) == 0 {
		return block
	}
	for from, to := range repl {
		re := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(from) + `\b`)
		block = re.ReplaceAllString(block, to)
	}
	return block
}
