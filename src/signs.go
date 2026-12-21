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
)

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

// detectSignConvention: rows me se closing balance padh kar batata hai ki sign
// ka matlab kya hai. Kabhi guess nahi: jab tak teen se zyada family apni ulti
// taraf na dikhein, jawab "pata nahi" hai.
func detectSignConvention(ledgers []map[string]string) (conv string, agree, total int, why string) {
	perFamily := map[string][2]int{} // name -> [agree, total]
	for _, r := range ledgers {
		name := pick(r, "name", "ledgername")
		if name == "" {
			continue
		}
		v := pickNum(r, "closing", "closingbalance", "closingbalanceamount")
		if v == 0 {
			continue
		}
		// Family pehle group ke apne naam se, phir uske primary se. Group
		// chain wale book me "Sundry Debtors" ka primary "Current Assets" ho
		// jaata hai - aur tab family ka naam kho jaata hai.
		parent := pick(r, "parent", "parentgroup", "primarygroup")
		fam, wantDr, ok := signFamilyOf(parent)
		if !ok {
			fam, wantDr, ok = signFamilyOf(primaryOf(parent))
		}
		if !ok {
			continue
		}
		c := perFamily[fam]
		c[1]++
		isDr := v > 0
		if isDr == wantDr {
			c[0]++
		}
		perFamily[fam] = c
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
	if totalAll < 5 || fams < 3 {
		return signDrPositive, agreeAll, totalAll,
			"too few ledgers in Tally's own groups to tell which side the sign means, so the balances are read as Tally's usual (debit plus)"
	}
	// har family ulti, aur poore book me 80% se zyada ulti
	allOpposite := true
	for _, c := range perFamily {
		if c[1] > 0 && c[0]*5 > c[1] {
			allOpposite = false
			break
		}
	}
	if allOpposite && agreeAll*5 <= totalAll {
		return signCrPositive, agreeAll, totalAll,
			"every one of Tally's own group families (sales, purchase, debtors, creditors) sits on the side opposite to the one its account closes on"
	}
	return signDrPositive, agreeAll, totalAll,
		"the group families agree with Tally's usual convention (debit plus)"
}

// applySignConvention: agar sign ka matlab ulta hai to poore book ka closing
// ek hi jagah palat do - data par, screen par nahi.
func applySignConvention(ledgers []map[string]string) (flipped bool, note string) {
	// 3:17pm, Rajiv ka faisla: jo side Tally ne bheja hai wahi dikhao, label ke
	// saath. Guess karke palatna band. Ek number chupchap ulti taraf ho, usse
	// behtar hai dash. Purana detection neeche bacha hai, par flip nahi hota.
	conv, agree, total, why := detectSignConvention(ledgers)
	if conv != "" {
		return false, fmt.Sprintf("Sign: shown as Tally sent it (%d of %d ledgers on their closing side - %s). Nothing is flipped.", agree, total, why)
	}
	return false, "Sign: shown as Tally sent it. Nothing is flipped."
	// 1.198: Tally ki har ledger line par ISDEEMEDPOSITIVE likha hota hai, aur
	// document ke hisaab se debit line ka amount negative hota hai. Ye saboot
	// poore book ke vote se pehle dekha jata hai - ek ajeeb ledger flip ko
	// rok nahi sakta. Vote cross-check rehta hai.
	if SIGN_LINE_DOC+SIGN_LINE_INV >= 5 {
		if SIGN_LINE_INV > SIGN_LINE_DOC {
			return flipAll(ledgers, fmt.Sprintf("Sign: %d of %d debit lines carried a positive amount, which is the inverted shape Tally's own documentation describes the other way round - decided on the lines themselves, not on a whole-book vote.", SIGN_LINE_INV, SIGN_LINE_DOC+SIGN_LINE_INV))
		}
		return false, fmt.Sprintf("Sign: %d of %d debit lines carried a negative amount, as Tally's own documentation describes - the balances are already on the right side.", SIGN_LINE_DOC, SIGN_LINE_DOC+SIGN_LINE_INV)
	}
	if conv != signCrPositive {
		return false, fmt.Sprintf("Sign: %d of %d ledgers in Tally's own groups already sit on the side their account closes on - %s.", agree, total, why)
	}
	return flipAll(ledgers, fmt.Sprintf("Sign: only %d of %d ledgers in Tally's own groups sat on the side their account closes on - %s. So this book's balances came credit-plus.", agree, total, why))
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
	fams, agree, total := 0, 0, 0
	perFam := map[string][2]int{}
	for _, g := range groups {
		fam, wantDr, ok := signFamilyOf(g.Name)
		if !ok {
			continue
		}
		if g.Dr == 0 && g.Cr == 0 {
			continue
		}
		c := perFam[fam]
		c[1]++
		isDr := g.Dr > g.Cr
		if isDr == wantDr {
			c[0]++
		}
		perFam[fam] = c
	}
	for _, c := range perFam {
		if c[1] == 0 {
			continue
		}
		fams++
		agree += c[0]
		total += c[1]
	}
	if fams < 3 || total < 3 {
		return false, ""
	}
	for _, c := range perFam {
		if c[1] > 0 && c[0]*5 > c[1] {
			return false, ""
		}
	}
	if agree*5 > total {
		return false, ""
	}
	for i := range groups {
		groups[i].Dr, groups[i].Cr = groups[i].Cr, groups[i].Dr
		for j := range groups[i].Children {
			groups[i].Children[j].Dr, groups[i].Children[j].Cr = groups[i].Children[j].Cr, groups[i].Children[j].Dr
		}
	}
	return true, fmt.Sprintf("Sign: Tally's own report lines came credit-plus too (only %d of %d groups sat on the side their account closes on), so every Dr and Cr in the report layout was turned around once.", agree, total)
}
