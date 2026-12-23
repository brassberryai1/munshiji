package main

// signs.go - closing balance ka sign kis taraf ka hai, ye book khud batati hai.
//
// 19 Dec 2026: Rajiv ke phone par har ledger ulti taraf dikha - Sales Debit me,
// Purchase Credit me, Debtors Credit me, Creditors Debit me. Ek-ek ledger galat
// nahi tha; poora book ek hi convention par galat padha ja raha tha. Tally ke
// apne jawab ka sign ek hi hota hai, par wo har build/company me ek jaisa nahi
// aata: kisi jawab me debit plus hota hai, kisi me credit plus.
//
// Isliye sign par bharosa karne ke bajaye yahan Tally ke apne groups se poocha
// jaata hai - Sales ka khaata Credit par band hota hai, Purchase ka Debit par,
// Sundry Debtors Debit par, Sundry Creditors Credit par. Agar chaaron family
// apni ulti taraf dikhein, to sign ka matlab ulta hai, aur poore book ka sign
// ek hi jagah palat diya jaata hai - screen par nahi, data par, taaki har
// screen (Trial Balance, Ledger, Party, Balance Sheet, P&L) ek hi baat kahe.
//
// Jab tak pakka saboot na mile, kuch nahi badla jaata. Jo shak ho, wo note me
// likha jaata hai - andaaze se sign palatna us se bada nuksan hai.

import (
	"fmt"
	"strings"
)

const (
	signDrPositive = "dr_positive" // Tally ka aam: debit plus, credit minus
	signCrPositive = "cr_positive" // ulta: credit plus, debit minus
	signUnknown    = "unknown"     // saboot hi kaafi nahi - side nahi batayi jaati
)

// 1.228: ek hi faisla, poore book ka. Pehle do jagah do faisle the - report ki
// group lines par ek (3 group / 3 row) aur ledger list par doosra (5 ledger /
// 3 family). Ek palat sakta tha aur doosra nahi, aur tab Trial Balance / BS /
// P&L ek taraf aur ledger screens doosri taraf dikhati thin. Ab ek hi ginti,
// ek hi threshold, aur jo saboot pehle aata hai wahi poore book ka faisla karta
// hai - baad ka saboot use badalta nahi.
const (
	signNeedRows     = 4
	signNeedFamilies = 3
)

// BOOK_SIGN: is sync ka ek hi sign faisla. Khaali = abhi tay nahi hua.
var BOOK_SIGN string
var BOOK_SIGN_AGREE, BOOK_SIGN_TOTAL int
var BOOK_SIGN_WHY string

type signVote struct {
	family string
	wantDr bool
	isDr   bool
}

// signDecide: votes se ek hi jawab - dr_positive, cr_positive, ya unknown.
func signDecide(votes []signVote) (string, int, int, string) {
	perFamily := map[string][2]int{} // name -> [agree, total]
	for _, v := range votes {
		c := perFamily[v.family]
		c[1]++
		if v.isDr == v.wantDr {
			c[0]++
		}
		perFamily[v.family] = c
	}
	fams, agreeAll, totalAll := 0, 0, 0
	for _, c := range perFamily {
		if c[1] == 0 {
			continue
		}
		fams++
		agreeAll += c[0]
		totalAll += c[1]
	}
	if totalAll < signNeedRows || fams < signNeedFamilies {
		return signUnknown, agreeAll, totalAll,
			fmt.Sprintf("only %d balances in %d of Tally's own group families could be placed, which is too few to tell which side the sign means", totalAll, fams)
	}
	// 1.321: zyada-tar family ulti, aur poore book me 80% se zyada balance ulte.
	// Pehle HAR family ka ulta hona zaroori tha. Spice House me Indirect
	// Expenses ke khaate (Round Off, Labour, Packing) sach me Credit par hain -
	// us ek family ne faisla rok diya aur poori book ulti rah gayi.
	opposite := 0
	for _, c := range perFamily {
		if c[0]*2 < c[1] {
			opposite++
		}
	}
	if opposite*2 > fams && agreeAll*5 <= totalAll {
		return signCrPositive, agreeAll, totalAll,
			"every one of Tally's own group families (sales, purchase, debtors, creditors) sits on the side opposite to the one its account closes on"
	}
	return signDrPositive, agreeAll, totalAll,
		"the group families agree with Tally's usual convention (debit plus)"
}

// resetBookSign: har sync ke shuru me - ek sync, ek faisla.
func resetBookSign() {
	BOOK_SIGN, BOOK_SIGN_AGREE, BOOK_SIGN_TOTAL, BOOK_SIGN_WHY = "", 0, 0, ""
}

// bookSign: pehla saboot hi faisla. Ek baar tay hone par doosra saboot use
// nahi badalta, warna do screen do baat keh sakti hain.
func bookSign(votes []signVote) (string, int, int, string) {
	if BOOK_SIGN != "" {
		return BOOK_SIGN, BOOK_SIGN_AGREE, BOOK_SIGN_TOTAL, BOOK_SIGN_WHY
	}
	conv, agree, total, why := signDecide(votes)
	BOOK_SIGN, BOOK_SIGN_AGREE, BOOK_SIGN_TOTAL, BOOK_SIGN_WHY = conv, agree, total, why
	return conv, agree, total, why
}

// ledgerSignVotes: ledger rows se vote. Family pehle group ke apne naam se,
// phir uske primary se.
func ledgerSignVotes(ledgers []map[string]string) []signVote {
	var votes []signVote
	for _, r := range ledgers {
		name := pick(r, "name", "ledgername")
		if name == "" {
			continue
		}
		v := pickNum(r, "closing", "closingbalance", "closingbalanceamount")
		if v == 0 {
			continue
		}
		parent := pick(r, "parent", "parentgroup", "primarygroup")
		fam, wantDr, ok := signFamilyOf(parent)
		if !ok {
			fam, wantDr, ok = signFamilyOf(primaryOf(parent))
		}
		if !ok {
			continue
		}
		votes = append(votes, signVote{family: fam, wantDr: wantDr, isDr: v > 0})
	}
	return votes
}

// reportSignVotes: Tally ke apne report layout ki group lines se wahi vote.
func reportSignVotes(groups []TallyLine) []signVote {
	var votes []signVote
	for _, g := range groups {
		fam, wantDr, ok := signFamilyOf(g.Name)
		if !ok {
			continue
		}
		if g.Dr == 0 && g.Cr == 0 {
			continue
		}
		votes = append(votes, signVote{family: fam, wantDr: wantDr, isDr: g.Dr > g.Cr})
	}
	return votes
}

// detectSignConvention: rows me se closing balance padh kar batata hai ki sign
// ka matlab kya hai. Kabhi guess nahi.
func detectSignConvention(ledgers []map[string]string) (conv string, agree, total int, why string) {
	return signDecide(ledgerSignVotes(ledgers))
}

// signFamilies: Tally ke primary group, aur unke khaate kis taraf band hote hain.
var signFamilies = []struct {
	Name string
	Dr   bool // true = is family ka balance Debit par hona chahiye
}{
	{"sales accounts", false},
	{"direct incomes", false},
	{"indirect incomes", false},
	{"purchase accounts", true},
	{"direct expenses", true},
	{"indirect expenses", true},
	{"sundry debtors", true},
	{"sundry creditors", false},
}

func signFamilyOf(primary string) (string, bool, bool) {
	p := strings.ToLower(strings.TrimSpace(primary))
	for _, f := range signFamilies {
		if p == f.Name {
			return f.Name, f.Dr, true
		}
	}
	return "", false, false
}

// applySignConvention: agar sign ka matlab ulta hai to poore book ka closing
// ek hi jagah palat do - data par, screen par nahi.
func applySignConvention(ledgers []map[string]string) (flipped bool, note string) {
	// 4:50pm: side Tally ke apne group rules se - sales Cr, purchase Dr,
	// debtors Dr, creditors Cr, bank Dr (OD ke alawa). Saboot saaf ho tabhi
	// palat ta hai. Magnitude kabhi nahi badalta.
	//
	// 1.228: faisla wahi jo report ne liya ho sakta hai - ek hi book, ek hi
	// jawab, chahe saboot ledger list se aaya ho ya report ki lines se.
	conv, agree, total, why := bookSign(ledgerSignVotes(ledgers))
	if conv != signCrPositive {
		if conv == signUnknown {
			return false, fmt.Sprintf("Sign: %s. Every balance is shown exactly as Tally sent it - no side guessed.", why)
		}
		return false, fmt.Sprintf("Sign: %d of %d ledgers sat on the side their group closes on - shown as Tally sent it. %s", agree, total, why)
	}
	return flipAll(ledgers, fmt.Sprintf("Sign: only %d of %d ledgers in Tally's own groups sat on the side their account closes on (sales must be Cr, purchases Dr, debtors Dr, creditors Cr), so Tally sent this book credit-positive. Every balance is shown on its correct side; the amounts are unchanged. %s", agree, total, why))
}

// SIGN_RAW_CLOSING: flip se pehle ka closing, ledger ke naam se. Sirf Bank
// screen ke liye - wo apna flip khud lagata hai (ledgerrange.go), aur use kaccha
// figure chahiye. Warna closing do baar palat kar ulti taraf chala jaata.
var SIGN_RAW_CLOSING = map[string]float64{}

// flipAll: har ledger ka closing balance ek hi baar palta hai.
func flipAll(ledgers []map[string]string, why string) (bool, string) {
	n := 0
	SIGN_RAW_CLOSING = map[string]float64{}
	for _, r := range ledgers {
		name := pick(r, "name", "ledgername")
		for k := range r {
			switch strings.ToLower(strings.TrimSpace(k)) {
			case "closing", "closingbalance", "closingbalanceamount", "closing_balance":
				v := num(r[k])
				if v == 0 {
					continue
				}
				if name != "" {
					SIGN_RAW_CLOSING[name] = v
				}
				r[k] = fmt.Sprintf("%.2f", -v)
				n++
			}
		}
	}
	return true, why + fmt.Sprintf(" The sign of all %d closing balances was turned around once, before any screen read them.", n)
}

// flipTallyLines: Tally ke apne report layout (Trial Balance / Balance Sheet /
// P&L ke group lines) ke liye wahi sawaal. Yahan columns hote hain, par agar
// jawab credit-plus aaya ho to dono column ulte bhar jaate hain - aur tab
// har group ulti taraf chala jaata hai, jaisa 19 Dec ko Rajiv ke desktop
// Trial Balance par dikha.
func flipTallyLines(groups []TallyLine) (bool, string) {
	// 1.228: yahan apna faisla nahi hota - wahi ek faisla jo poore book ka hai
	// (bookSign). Pehle iske apne threshold the (3 group / 3 row) aur ledger
	// screens ke apne (5 ledger / 3 family), isliye ek palat sakta tha aur
	// doosra nahi - aur tab Trial Balance / BS / P&L ek taraf dikhati thin aur
	// ledger screens doosri taraf.
	// 1.321: report ke Dr/Cr alag column hain, ledger ka balance nishaan wala.
	// Dono ka matlab alag hai, isliye report ka saboot ledger ka faisla tay
	// nahi karta - aur ulta bhi nahi.
	conv, agree, total, why := signDecide(reportSignVotes(groups))
	if conv != signCrPositive {
		if conv == signUnknown {
			return false, fmt.Sprintf("Sign: %s. Tally's report lines are shown exactly as Tally sent them - no side guessed.", why)
		}
		return false, ""
	}
	for i := range groups {
		groups[i].Dr, groups[i].Cr = groups[i].Cr, groups[i].Dr
		for j := range groups[i].Children {
			groups[i].Children[j].Dr, groups[i].Children[j].Cr = groups[i].Children[j].Cr, groups[i].Children[j].Dr
		}
	}
	return true, fmt.Sprintf("Sign: Tally sent this book credit-positive (only %d of %d balances sat on the side their account closes on), so every Dr and Cr in the report layout was turned around once - the same single correction the ledger screens use. %s", agree, total, why)
}
