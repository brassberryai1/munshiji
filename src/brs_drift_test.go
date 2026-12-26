package main

// 1.428: bank statement ki line aur Tally ke bank voucher ka milan (BRS, card
// G). brsRows / brsVouchers / brsMatch / brsText PC (ui.html) aur phone
// (phone/index.html) me hoo-ba-hoo same hain - ye test dono copies node me
// chalata hai: theek milan (cheque/UTR se aur rakam+tareekh se), do ek jaisi
// rakam ek hi din (saaf "check by hand"), statement me aisi line jo padhi hi
// nahi gayi, khaali statement, aur wo voucher jiske paas cheque/UTR nahi.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const brsProbe = `
function lmAmt(n){ return Number(n).toLocaleString("en-IN",{minimumFractionDigits:2,maximumFractionDigits:2}); }
var out = {};
/* Statement: 4 lines - NEFT 25000 (voucher me cheque 778899 se match),
   CHQ 004512 12000 (Tally me 12000 par, tareekh 2 din baad), do barabar
   5000 ek hi din, aur ek line jiski tareekh padhi hi nahi gayi. */
var stmt = [
  {line:1, date:"2026-12-10", narration:"NEFT CR HDFC0001234 UTR 123456789012", debit:0, credit:25000},
  {line:2, date:"2026-12-12", narration:"CHQ 004512 PAID", debit:12000, credit:0},
  {line:3, date:"2026-12-15", narration:"UPI/5000/PAYMENT", debit:5000, credit:0},
  {line:4, date:"2026-12-15", narration:"UPI/5000/PAYMENT", debit:5000, credit:0},
  {line:5, date:"not-a-date", narration:"SOMETHING ODD", debit:700, credit:0}
];
/* Tally vouchers is bank book ke: 25000 in (cheque 123456789012 nahi - UTR
   narration me), 12000 out (chq 004512), ek 5000 out, ek 9000 in jiska
   statement me kuch nahi, aur ek 700 out jiske paas cheque/UTR nahi. */
var vch = [
  {no:"RCT/9", date:"10-12-2026", iso:"2026-12-10", amt:25000, dir:"in", ref:"123456789012", mode:"NEFT", party:"Agarwal"},
  {no:"PMT/4", date:"14-12-2026", iso:"2026-12-14", amt:12000, dir:"out", ref:"004512", mode:"Cheque", party:"Sheela"},
  {no:"PMT/5", date:"15-12-2026", iso:"2026-12-15", amt:5000, dir:"out", ref:"", mode:"UPI", party:"Nisarg"},
  {no:"RCT/10", date:"18-12-2026", iso:"2026-12-18", amt:9000, dir:"in", ref:"", mode:"", party:"Someone"},
  {no:"PMT/6", date:"16-12-2026", iso:"2026-12-16", amt:700, dir:"out", ref:"", mode:"Cash", party:"Rent"}
];
var r = brsMatch(brsRows(stmt), vch, {bank:"Sample Bank"});
out.n = [r.n.matched, r.n.differs, r.n.noTally, r.n.noBank, r.n.unread, r.ok].join(" / ");
out.lines = r.lines.map(function(l){ return l.x.line + ":" + l.status + ":" + (l.v ? l.v.x.no : "-"); }).join(",");
out.whys = r.lines.map(function(l){ return l.why; }).join(" | ");
out.vch = r.vch.map(function(v){ return v.x.no + ":" + v.status; }).join(",");
out.text = brsText(r);
/* Khaali statement */
var e = brsMatch(brsRows([]), [], {bank:"X"});
out.empty = [e.n.matched, e.lines.length, e.vch.length, brsText(e)].join(" / ");
/* Statement ki line jisme rakam hi nahi, aur voucher jiska dir galat ho */
var q = brsMatch(brsRows([{line:1, date:"2026-12-10", narration:"OPENING BALANCE", debit:0, credit:0}]), [], {});
out.unread = [q.lines[0].status, q.lines[0].why].join(" / ");
/* brsRef: teen shakal */
out.refs = [brsRef("CHQ 004512"), brsRef("NEFT UTR 1234567890"), brsRef("no number here"), brsRef("UPI-987654321012")].join("|");
/* brsIso: chaar shakal */
out.iso = [brsIso("2026-12-01"), brsIso("01122026"), brsIso("1/12/2026"), brsIso("1-Dec-26"), brsIso("bad")].join("|");
process.stdout.write(JSON.stringify(out));
`

func runBrs(t *testing.T, node, page string) map[string]string {
	t.Helper()
	b, err := os.ReadFile(page)
	if err != nil {
		t.Fatalf("%s: %v", page, err)
	}
	src := string(b)
	js := "var BRS_DAYS = 3;\n"
	for _, f := range []string{"brsKey", "brsIso", "brsDay", "brsRef", "brsRows", "brsVouchers", "brsMatch", "brsStatusText", "brsText", "alLateDays"} {
		body := jsFunc(src, f)
		if body == "" {
			t.Fatalf("%s: %s not found", page, f)
		}
		js += body + "\n"
	}
	p := filepath.Join(t.TempDir(), "brs.js")
	if err := os.WriteFile(p, []byte(js+brsProbe), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, p).CombinedOutput()
	if err != nil {
		t.Fatalf("%s: node failed: %v\n%s", page, err, out)
	}
	var got map[string]string
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("%s: unreadable output %q", page, out)
	}
	return got
}

func TestBankMatchSameOnPCAndPhone(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	for name, page := range map[string]string{"PC": "ui.html", "phone": filepath.Join("phone", "index.html")} {
		got := runBrs(t, node, page)
		// 4 matched (1 UTR, 1 cheque, 2 barabar 5000 me se ek), 1 not in Tally,
		// 1 not in bank, 1 line jo padhi nahi gayi; is liye ok = false.
		if got["n"] != "3 / 0 / 1 / 2 / 1 / false" {
			t.Errorf("%s n: %q", name, got["n"])
		}
		// ek UTR se, ek cheque se, ek rakam+same date se; doosri 5000 line ka
		// koi voucher nahi (ek hi voucher hai), aur bina tareekh wali line
		// "unread" - chhupai nahi gayi.
		if got["lines"] != "1:matched:RCT/9,2:matched:PMT/4,3:matched:PMT/5,4:noTally:-,5:unread:-" {
			t.Errorf("%s lines: %q", name, got["lines"])
		}
		if !strings.Contains(got["whys"], "cheque/UTR 004512") ||
			!strings.Contains(got["whys"], "same date (one side has no cheque/UTR to compare)") {
			t.Errorf("%s whys missing the cheque and date matches: %q", name, got["whys"])
		}
		if !strings.Contains(got["whys"], "no voucher in this bank book for this amount within 3 days") {
			t.Errorf("%s whys missing the honest noTally reason: %q", name, got["whys"])
		}
		if !strings.Contains(got["whys"], "the date could not be read") {
			t.Errorf("%s whys missing the unreadable-date reason: %q", name, got["whys"])
		}
		if got["vch"] != "RCT/9:matched,PMT/4:matched,PMT/5:matched,RCT/10:noBank,PMT/6:noBank" {
			t.Errorf("%s vch: %q", name, got["vch"])
		}
		if !strings.Contains(got["text"], "3 matched, 1 in the statement only, 2 in Tally only") ||
			!strings.Contains(got["text"], "1 line could not be read") {
			t.Errorf("%s text: %q", name, got["text"])
		}
		if !strings.HasPrefix(got["empty"], "0 / 0 / 0 / Nothing to match") {
			t.Errorf("%s empty: %q", name, got["empty"])
		}
		if !strings.HasPrefix(got["unread"], "unread / this line has no amount") {
			t.Errorf("%s unread: %q", name, got["unread"])
		}
		if got["refs"] != "004512|1234567890||987654321012" {
			t.Errorf("%s refs: %q", name, got["refs"])
		}
		if got["iso"] != "2026-12-01|2026-12-01|2026-12-01|2026-12-01|" {
			t.Errorf("%s iso: %q", name, got["iso"])
		}
	}
}
