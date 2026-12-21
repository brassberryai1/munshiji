package main

// bookscreen_test.go - Receipts aur Payments screen ka niyam.
//
// Screen ka faisla ui.html ke JavaScript me hai, isliye test wahi JavaScript
// chalata hai jo app chalati hai (function ui.html se hi padhe jaate hain, yahan
// nakal nahi likhi gayi). Vouchers dummy books jaisi shakal me hain - wahi
// shakal jo TallyPrime bhejta hai:
//
//   Receipt  = paisa aaya:  Dr bank/cash, Cr party
//   Payment  = paisa gaya:  Dr party,     Cr bank/cash
//   Contra   = bank se cash ya cash se bank, koi party nahi
//
// Niym: in do screen me sirf wahi voucher aata hai jismein asli party ho. Contra,
// bank charges, interest, aur woh voucher jispar party hi nahi - bahar.
// node na ho to test skip hota hai (jaise checkjs_test.go me).

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func uiFunc(html, name string) string {
	i := strings.Index(html, "function "+name+"(")
	if i < 0 {
		return ""
	}
	j := strings.Index(html[i:], "{")
	if j < 0 {
		return ""
	}
	j += i
	depth := 0
	for k := j; k < len(html); k++ {
		switch html[k] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return html[i : k+1]
			}
		}
	}
	return ""
}

const bookscreenHarness = `
const fs = require('fs');
const vm = require('vm');
const screen = fs.readFileSync(process.argv[2], 'utf8');
const dash = JSON.parse(fs.readFileSync(process.argv[3], 'utf8'));
const ctx = { DASH: dash, MD: { book: 'rec' }, console };
vm.createContext(ctx);
vm.runInContext(screen, ctx);
const out = {};
['rec','pay'].forEach(function(bk){
  ctx.MD.book = bk;
  ctx.MD.recPaySkipped = {};
  const rows = ctx.mdVoucherRows(bk);
  out[bk] = rows.map(function(v){ return {no: v.no, party: v.party, amount: v.amount}; });
  out[bk + '_skipped'] = (ctx.MD.recPaySkipped[bk] || {}).n || 0;
});
process.stdout.write(JSON.stringify(out));
`

// bookscreenDash: chhota books set. Har voucher ki shakal wahi hai jo Tally
// bhejta hai; groups sirf un ledgers ke liye bheje gaye hain jo aam taur par
// sync me aate hain, taaki "group nahi aaya" wala raasta bhi chale.
const bookscreenDash = `{
 "dash": {"books": {
   "ledger_groups": {
     "Sample Bank": "Bank Accounts",
     "Cash": "Cash-in-Hand",
     "Debtor One": "Sundry Debtors",
     "Creditor One": "Sundry Creditors",
     "Bank Charges": "Indirect Expenses",
     "Rent": "Indirect Expenses"
   },
   "group_parents": {"Bank Accounts": "Current Assets", "Cash-in-Hand": "Current Assets",
                     "Sundry Debtors": "Current Assets", "Sundry Creditors": "Current Liabilities"}
 }},
 "vouchers": [
  {"no":"RCT/001","date":"02-Apr-2026","date_iso":"2026-04-02","type":"Receipt","party":"Debtor One","amount":400000,
   "ledgers":[{"name":"Sample Bank","amount":400000,"dr":true},{"name":"Debtor One","amount":400000,"dr":false}]},
  {"no":"RCT/002","date":"05-Apr-2026","date_iso":"2026-04-05","type":"Receipt","party":"Debtor Two","amount":200000,
   "ledgers":[{"name":"Sample Bank","amount":200000,"dr":true},{"name":"Debtor Two","amount":200000,"dr":false}]},
  {"no":"CNT/001","date":"26-Apr-2026","date_iso":"2026-04-26","type":"Receipt","party":"Cash","amount":50000,
   "ledgers":[{"name":"Sample Bank","amount":50000,"dr":true},{"name":"Cash","amount":50000,"dr":false}]},
  {"no":"RCT/003","date":"06-Apr-2026","date_iso":"2026-04-06","type":"Receipt","party":"Sample Bank","amount":70000,
   "ledgers":[{"name":"Sample Bank","amount":70000,"dr":true},{"name":"Debtor One","amount":70000,"dr":false}]},
  {"no":"NOP/001","date":"30-Apr-2026","date_iso":"2026-04-30","type":"Receipt","party":"","amount":30000,
   "ledgers":[{"name":"Sample Bank","amount":30000,"dr":true},{"name":"Cash","amount":30000,"dr":false}]},
  {"no":"OFF/001","date":"02-May-2026","date_iso":"2026-05-02","type":"Receipt","party":"Someone Else","amount":9000,
   "ledgers":[{"name":"Sample Bank","amount":9000,"dr":true},{"name":"Debtor One","amount":9000,"dr":false}]},
  {"no":"PMT/001","date":"12-Apr-2026","date_iso":"2026-04-12","type":"Payment","party":"Creditor One","amount":1500000,
   "ledgers":[{"name":"Creditor One","amount":1500000,"dr":true},{"name":"Sample Bank","amount":1500000,"dr":false}]},
  {"no":"PMT/002","date":"18-Apr-2026","date_iso":"2026-04-18","type":"Payment","party":"Rent","amount":12000,
   "ledgers":[{"name":"Rent","amount":12000,"dr":true},{"name":"Cash","amount":12000,"dr":false}]},
  {"no":"CHG/001","date":"28-Apr-2026","date_iso":"2026-04-28","type":"Payment","party":"Bank Charges","amount":500,
   "ledgers":[{"name":"Bank Charges","amount":500,"dr":true},{"name":"Sample Bank","amount":500,"dr":false}]},
  {"no":"NOP/002","date":"01-May-2026","date_iso":"2026-05-01","type":"Payment","party":"","amount":7000,
   "ledgers":[{"name":"Cash","amount":7000,"dr":true},{"name":"Sample Bank","amount":7000,"dr":false}]}
 ]
}`

type bookscreenRow struct {
	No     string  `json:"no"`
	Party  string  `json:"party"`
	Amount float64 `json:"amount"`
}

func TestReceiptsAndPaymentsCarryOnlyPartyVouchers(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not on PATH, so the screen check could not run")
	}
	htmlBytes, err := os.ReadFile("ui.html")
	if err != nil {
		t.Fatalf("ui.html: %v", err)
	}
	html := string(htmlBytes)

	names := []string{"mvRows", "bookData", "mdGroupOf", "mdHeadOf", "mdNameBankish",
		"mdKindOf", "mdCashBankish", "mdIsMoneyVoucher", "mdLineAmount", "mdVoucherRows"}
	var js strings.Builder
	for _, n := range names {
		f := uiFunc(html, n)
		if f == "" {
			t.Fatalf("ui.html me function %s nahi mila - screen ka niyam badal gaya hai, test update karo", n)
		}
		js.WriteString(f)
		js.WriteString("\n")
	}

	dir := t.TempDir()
	screenPath := filepath.Join(dir, "screen.js")
	dashPath := filepath.Join(dir, "dash.json")
	harnessPath := filepath.Join(dir, "run.js")
	if err := os.WriteFile(screenPath, []byte(js.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dashPath, []byte(bookscreenDash), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(harnessPath, []byte(bookscreenHarness), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, harnessPath, screenPath, dashPath).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, string(out))
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("node output is not JSON: %v\n%s", err, string(out))
	}
	var rec, pay []bookscreenRow
	if err := json.Unmarshal(got["rec"], &rec); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(got["pay"], &pay); err != nil {
		t.Fatal(err)
	}

	// Receipts: sirf do asli party receipts. Contra (Cash), bina party wala, aur
	// woh voucher jispar party ka naam hi nahi - teeno bahar.
	wantRec := []string{"RCT/003", "RCT/002", "RCT/001"} // screen navi se purani (date ulti)
	if len(rec) != len(wantRec) {
		t.Fatalf("Receipts me %d row hain, %d chahiye: %+v", len(rec), len(wantRec), rec)
	}
	for i, no := range wantRec {
		if rec[i].No != no {
			t.Fatalf("Receipts row %d: %q aaya, %q chahiye (%+v)", i, rec[i].No, no, rec)
		}
	}
	// Payments: sirf ek asli party payment. Rent (Indirect Expenses), bank
	// charges, contra aur bina party wala - sab bahar.
	if len(pay) != 1 || pay[0].No != "PMT/001" {
		t.Fatalf("Payments me sirf PMT/001 chahiye, aaya: %+v", pay)
	}
	if rec[0].Party != "Debtor One" {
		t.Fatalf("RCT/003 par Tally ne party ke khaane me bank ka naam bheja tha; screen par party Debtor One hona chahiye, aaya %q", rec[1].Party)
	}
	if pay[0].Amount != 1500000 {
		t.Fatalf("PMT/001 ka amount %v, 1500000 chahiye", pay[0].Amount)
	}

	// Har bahar kiye gaya voucher ginti me aana chahiye - chupaya nahi jaata.
	var recSkip, paySkip int
	json.Unmarshal(got["rec_skipped"], &recSkip)
	json.Unmarshal(got["pay_skipped"], &paySkip)
	if recSkip != 3 {
		t.Fatalf("Receipts me 3 voucher bahar hone chahiye (Cash, bina party, party jo voucher par nahi), %d hua", recSkip)
	}
	if paySkip != 3 {
		t.Fatalf("Payments me 3 voucher bahar hone chahiye (Rent, Bank Charges, bina party), %d hua", paySkip)
	}
}
