package main

// 1.439: pichhle saal se tulna (sales, cash & bank, profit). Yahan wahi
// function PC (ui.html) aur phone (phone/index.html) dono se nikalkar node me
// chalaya jaata hai - dono ka jawab bilkul ek hona chahiye.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const yoyProbe = `
var prev = {from:"20250401", to:"20260331", source:"tally", asked:true, note:"",
  months:[
    {month:"Apr 2025", sales:1000, purchase:600, cash_in:300, cash_out:100, expense:100, profit:300, has_profit:true},
    {month:"May 2025", sales:2000, purchase:500, cash_in:0, cash_out:0, expense:0, profit:0, has_profit:false},
    {month:"Jun 2025", sales:0, purchase:0, cash_in:50, cash_out:0, expense:0, profit:0, has_profit:true}]};
var thisSales = [{month:"Apr 2026", amount:1500}, {month:"May 2026", amount:1000}];
var thisCash = [{month:"Apr 2026", in:400, out:150}];
var y = yoyRows(prev, thisSales, thisCash);
var out = [[y.months, y.hasSalesThis, y.hasCashThis, y.hasProfit, y.source].join("|")];
y.rows.forEach(function(r){
  out.push([r.month, r.thisMonth, r.salesLast, (r.salesThis===null?"null":r.salesThis), yoyPct(r.salesThis, r.salesLast),
    r.cashInLast, r.cashOutLast, (r.cashInThis===null?"null":r.cashInThis), (r.cashOutThis===null?"null":r.cashOutThis),
    r.hasProfitLast, r.profitLast].join("|"));
});
out.push(yoyShift("Apr 2025", 1) + " " + yoyShift("Dec 2024", 1) + " " + (yoyShift("nope", 1) === ""));
out.push(yoyPct(150, 0) + "|" + yoyPct(null, 100) + "|" + yoyPct(50, 100) + "|" + yoyPct(100, 100));
out.push(JSON.stringify(yoySplit("Apr 2025")) + "|" + JSON.stringify(yoySplit("2026-04")));
var empty = yoyRows(null, [], []);
out.push([empty.months, empty.rows.length, empty.note === ""].join("|"));
process.stdout.write(JSON.stringify(out));
`

var yoyFuncs = []string{"yoyNum", "yoySplit", "yoyShift", "yoyPct", "yoyRows"}

func runYoY(t *testing.T, node, page string) []string {
	t.Helper()
	b, err := os.ReadFile(page)
	if err != nil {
		t.Fatalf("%s: %v", page, err)
	}
	src := string(b)
	js := "var YOY_MONTHS = [\"Jan\",\"Feb\",\"Mar\",\"Apr\",\"May\",\"Jun\",\"Jul\",\"Aug\",\"Sep\",\"Oct\",\"Nov\",\"Dec\"];\n"
	for _, f := range yoyFuncs {
		body := jsFunc(src, f)
		if body == "" {
			t.Fatalf("%s: %s not found", page, f)
		}
		js += body + "\n"
	}
	p := filepath.Join(t.TempDir(), "yoy.js")
	if err := os.WriteFile(p, []byte(js+yoyProbe), 0o600); err != nil {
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

func TestYoYSameOnPCAndPhone(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	pc := runYoY(t, node, "ui.html")
	ph := runYoY(t, node, filepath.Join("phone", "index.html"))
	want := []string{
		"3|true|true|true|tally",
		// Apr: is saal 1500, pichhle saal 1000 -> +50%
		"Apr 2025|Apr 2026|1000|1500|+50%|300|100|400|150|true|300",
		// May: is saal ka cash nahi aaya -> null (0 nahi)
		"May 2025|May 2026|2000|1000|-50%|0|0|null|null|false|0",
		// Jun: is saal ka sales nahi aaya -> null
		"Jun 2025|Jun 2026|0|null||50|0|null|null|true|0",
		"Apr 2026 Dec 2025 true",
		"||-50%|+0%",
		`{"m":3,"y":2025}|null`,
		"0|0|true",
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
