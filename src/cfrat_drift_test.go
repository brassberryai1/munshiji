package main

// 1.441: cash flow aur ratios - PC aur phone par ek hi hisaab. Dono copies ka
// jawab bilkul ek hona chahiye, aur jo figure Tally ne nahi bheja wo blank -
// 0 nahi.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const cfProbe = `
var vs = [
  {type:"Receipt", date_iso:"2026-04-02", amount:400000},
  {type:"Payment", date_iso:"2026-04-12", amount:1500000},
  {type:"Receipt", date_iso:"2026-05-05", amount:200000},
  {type:"Sales", date_iso:"2026-04-10", amount:999999},
  {type:"Payment", date_iso:"2026-04-20", amount:-250}];
var rows = cfMonthRows(vs);
var out = [rows.length + "|" + rows.map(function(r){ return r.month + ":" + r.in + "/" + r.out + "/" + r.net; }).join(" ")];
var t = cfTotals(rows);
out.push(t.in + "|" + t.out + "|" + t.net);
var dash = {debtors:100000, creditors:241000, cash_bank:[{name:"Cash", amount:53000}, {name:"Bank", amount:-1070000}],
  stock:[{value:25000},{value:12000}], pnl:{income:[{name:"Sales Accounts", amount:185000}],
  expense:[{name:"Purchase Accounts", amount:121000}], net_profit:52000}};
ratioRows(dash).forEach(function(r){ out.push(r.name + "|" + (r.value===null?"null":Math.round(r.value*100)/100) + "|" + cfRatioText(r) + "|" + r.note); });
var empty = ratioRows({});
out.push(empty.map(function(r){ return (r.value===null?"null":"set"); }).join(","));
out.push(cfRatioText({name:"Debtors days", value:196.6}) + "|" + cfRatioText({name:"Gross margin", value:34.59}) + "|" + cfRatioText({name:"Current ratio", value:1.234}));
process.stdout.write(JSON.stringify(out));
`

var cfFuncs = []string{"yoyNum", "cfInr", "cfMonthRows", "cfTotals", "cfNumOf", "cfSumList", "ratioRows", "cfRatioText"}

func runCF(t *testing.T, node, page string) []string {
	t.Helper()
	b, err := os.ReadFile(page)
	if err != nil {
		t.Fatalf("%s: %v", page, err)
	}
	src := string(b)
	js := "var YOY_MONTHS = [\"Jan\",\"Feb\",\"Mar\",\"Apr\",\"May\",\"Jun\",\"Jul\",\"Aug\",\"Sep\",\"Oct\",\"Nov\",\"Dec\"];\n"
	for _, f := range cfFuncs {
		body := jsFunc(src, f)
		if body == "" {
			t.Fatalf("%s: %s not found", page, f)
		}
		js += body + "\n"
	}
	p := filepath.Join(t.TempDir(), "cf.js")
	if err := os.WriteFile(p, []byte(js+cfProbe), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, p).CombinedOutput()
	if err != nil {
		t.Fatalf("%s: node failed: %v\n%s", page, err, out)
	}
	var got []string
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("%s: unreadable output %q", page, out)
	}
	return got
}

func TestCashFlowAndRatiosSameOnPCAndPhone(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	pc := runCF(t, node, "ui.html")
	ph := runCF(t, node, filepath.Join("phone", "index.html"))
	want := []string{
		"2|Apr 2026:400000/1500250/-1100250 May 2026:200000/0/200000",
		"600000|1500250|-900250",
		// debtors 100000 + cash 53000 (overdrawn bank liabilities me) + stock 37000 = 190000; CL = 241000+1070000 = 1311000
		"Current ratio|0.14|0.14|Cash and bank is overdrawn by \u20b910,70,000.00, so that is counted with what you owe.",
		"Quick ratio|0.12|0.12|Cash and bank is overdrawn by \u20b910,70,000.00, so that is counted with what you owe.",
		"Debtors days|197.3|197 days|",
		"Creditors days|726.98|727 days|",
		"Gross margin|34.59|34.6%|",
		"Net margin|28.11|28.1%|",
		"Stock turnover|3.27|3.27|",
		"null,null,null,null,null,null,null",
		"197 days|34.6%|1.23",
	}
	for name, got := range map[string][]string{"PC": pc, "phone": ph} {
		if len(got) != len(want) {
			t.Fatalf("%s: got %d results, want %d: %q", name, len(got), len(want), got)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%s result %d:\n got %q\nwant %q", name, i, got[i], want[i])
			}
		}
	}
}
