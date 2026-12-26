package main

// 1.426: party statement (HANDOFF-GUIDE card H) - stmtModel aur stmtWaText PC
// (ui.html) aur phone (phone/index.html) me hoo-ba-hoo same hain. Ye test dono
// copies ko node me chalata hai: theek hisaab, wo party jiske ek bhi voucher
// aur bill nahi (failure path), aur 500+ bills wali party (Hindi naam, paise
// wali rakam, ek NaN bill) - teeno par PC aur phone ka jawab ek hi hona chahiye.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const stmtProbe = `
function lmAmt(n){ return Number(n).toLocaleString("en-IN",{minimumFractionDigits:2,maximumFractionDigits:2}); }
var out = {};
/* 1. theek: do khule bill, ek ki days Tally ne nahi bheji, ek poora paid (0) */
var m1 = stmtModel({party:"Agarwal & Sons", group:"Sundry Debtors", period:"01-04-2026 to 31-03-2027",
  firm:"Spice House", asOf:"26/12/2026", side:"recv", closing:184500,
  bills:[{no:"INV/002", date:"22-04-2026", iso:"2026-04-22", days:8, amt:89250},
         {no:"INV/001", date:"20-04-2026", iso:"2026-04-20", days:null, amt:95250},
         {no:"INV/000", date:"01-04-2026", iso:"2026-04-01", days:40, amt:0}]});
out.ok = [m1.n, m1.total, m1.amount, m1.side, m1.oldest,
          m1.billRows.map(function(b){ return b.no; }).join(","),
          m1.bills.rows[0].join("|"), m1.bills.foot[0].join("|")].join(" / ");
out.okText = stmtWaText(m1);
/* 2. failure: party jiske koi voucher aur koi bill nahi */
var m2 = stmtModel({party:"Ungrouped A", closing:0, bills:[]});
out.empty = [m2.n, m2.total, m2.amount, m2.side, m2.ledger === null, m2.bills.rows.length,
             m2.bills.foot[0].join("|")].join(" / ");
out.emptyText = stmtWaText(m2);
/* 3. edge: 520 bills (kuch paise wali rakam, kuch poore paid), ek NaN, Hindi naam */
var many = [], want = 0;
for(var i=1;i<=520;i++){
  var amt = (i%3===0) ? 1234.56 : (i%7===0 ? 0 : 100+i);
  if(amt > 0.5) want += amt;
  many.push({no:"B"+i, date:"0"+(1+(i%9))+"-04-2026", iso:"2026-04-"+("0"+(1+(i%9))).slice(-2), days:i%90, amt:amt});
}
many.push({no:"BAD", date:"10-04-2026", iso:"2026-04-10", days:"", amt:NaN});
var m3 = stmtModel({party:"\u0936\u094d\u0930\u0940 \u0930\u093e\u092e \u091f\u094d\u0930\u0947\u0921\u093f\u0902\u0917 \u0915\u0902\u092a\u0928\u0940",
  closing:-250000.75, bills:many,
  ledger:{head:["Date","Particulars","Vch Type","Vch No","Debit","Credit","Balance"],
          rows:[["20-04-26","Sales - Rice","GST INVOICE","INV/001","1,05,000.00","","1,05,000.00 Dr"]],
          foot:[["","Total","","","1,05,000.00","",""]]}});
out.many = [m3.n, m3.total.toFixed(2), want.toFixed(2), m3.amount.toFixed(2), m3.side, m3.oldest,
            m3.party, m3.ledger === null ? "no-ledger" : "ledger",
            m3.bills.foot[0][0], m3.bills.foot[0][3]].join(" / ");
out.manyText = stmtWaText(m3);
process.stdout.write(JSON.stringify(out));
`

func runStmt(t *testing.T, node, page string) map[string]string {
	t.Helper()
	b, err := os.ReadFile(page)
	if err != nil {
		t.Fatalf("%s: %v", page, err)
	}
	src := string(b)
	js := ""
	for _, f := range []string{"stmtModel", "stmtWaText"} {
		body := jsFunc(src, f)
		if body == "" {
			t.Fatalf("%s: %s not found", page, f)
		}
		js += body + "\n"
	}
	p := filepath.Join(t.TempDir(), "stmt.js")
	if err := os.WriteFile(p, []byte(js+stmtProbe), 0o600); err != nil {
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

func TestPartyStatementSameOnPCAndPhone(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	// haath se likhe jawab: 89250 + 95250 khule, INV/000 (0) chhoot gaya,
	// sabse purana bill pehle, aur days sirf wahan jahan Tally ne bheji.
	want := map[string]string{
		"ok": "2 / 184500 / 184500 / recv / 8 / INV/001,INV/002 / INV/001|20-04-2026|-|95,250.00 / 2 open bills|||1,84,500.00",
		"okText": "Statement - Agarwal & Sons\nBooks: 01-04-2026 to 31-03-2027\n" +
			"Amount due: Rs 1,84,500.00\n2 open bills, total Rs 1,84,500.00, oldest 8 days\n" +
			"No voucher for this party in this sync.\n" +
			"Spice House\nMade with Munimji from the books in Tally.",
		// ek bhi entry nahi: koi jhoota bill, NaN ya crash nahi
		"empty": "0 / 0 / 0 / recv / true / 0 / 0 open bills|||0.00",
		"emptyText": "Statement - Ungrouped A\nAmount due: Rs 0.00\n" +
			"No open bill in Tally for this party.\nNo voucher for this party in this sync.\n" +
			"Made with Munimji from the books in Tally.",
	}
	for name, page := range map[string]string{"PC": "ui.html", "phone": filepath.Join("phone", "index.html")} {
		got := runStmt(t, node, page)
		for k, w := range want {
			if got[k] != w {
				t.Errorf("%s %s:\n got %q\nwant %q", name, k, got[k], w)
			}
		}
		// 520 bills me se 470 khule (50 poore paid), NaN bill chhoot gaya
		f := strings.Split(got["many"], " / ")
		if len(f) != 10 {
			t.Fatalf("%s many: %d fields: %q", name, len(f), got["many"])
		}
		if f[0] != "470" {
			t.Errorf("%s many n = %s, want 470", name, f[0])
		}
		if f[1] != f[2] {
			t.Errorf("%s many total %s does not match the plain sum %s", name, f[1], f[2])
		}
		if f[3] != "250000.75" || f[4] != "pay" || f[5] != "89" {
			t.Errorf("%s many amount/side/oldest = %s/%s/%s, want 250000.75/pay/89", name, f[3], f[4], f[5])
		}
		if f[6] != "\u0936\u094d\u0930\u0940 \u0930\u093e\u092e \u091f\u094d\u0930\u0947\u0921\u093f\u0902\u0917 \u0915\u0902\u092a\u0928\u0940" {
			t.Errorf("%s many party = %q (Hindi name lost)", name, f[6])
		}
		if f[7] != "ledger" || f[8] != "470 open bills" || strings.ReplaceAll(f[9], ",", "") != f[1] {
			t.Errorf("%s many ledger/foot = %s/%s/%s", name, f[7], f[8], f[9])
		}
		for _, s := range []string{"We owe: Rs 2,50,000.75", "470 open bills", "oldest 89 days", "Statement - \u0936\u094d\u0930\u0940"} {
			if !strings.Contains(got["manyText"], s) {
				t.Errorf("%s manyText missing %q: %q", name, s, got["manyText"])
			}
		}
		if strings.Contains(got["manyText"], "No voucher") {
			t.Errorf("%s manyText says the ledger is empty: %q", name, got["manyText"])
		}
	}
}
