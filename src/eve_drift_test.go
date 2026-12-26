package main

// 1.425: eveText (shaam ka summary) PC (ui.html) aur phone (phone/index.html)
// me same hai - ye test dono copies node me chalata hai: poora din, kal kuch
// due nahi, forecast hi nahi, aur sync hi nahi (khaali text).

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const eveProbe = `
function inr(n){ return "Rs" + Math.round(n); }
var td = {date_label: "26 Dec", date: "2026-12-26", last_entry: "2026-12-26", cash_bank: -5000,
  today: {sales: 1000, sales_n: 2, receipts: 500, receipts_n: 1, payments: 200, payments_n: 1}};
var fc = {"in": {upcoming: [{party: "A", amount: 300, days: 1}, {party: "B", amount: 9, days: 2}]}, "out": {upcoming: [{party: "C", amount: 70, days: 1}]}};
var out = [eveText(td, fc), eveText(td, {"in": {upcoming: []}}).split("\n")[5], eveText({today: {}, last_entry: "2026-12-20", date: "2026-12-26"}, null).split("\n").slice(4).join("|"), eveText(null, fc)];
process.stdout.write(JSON.stringify(out));
`

func runEve(t *testing.T, node, page string) []string {
	t.Helper()
	b, err := os.ReadFile(page)
	if err != nil {
		t.Fatalf("%s: %v", page, err)
	}
	body := jsFunc(string(b), "eveText")
	if body == "" {
		t.Fatalf("%s: eveText not found", page)
	}
	p := filepath.Join(t.TempDir(), "eve.js")
	if err := os.WriteFile(p, []byte(body+"\n"+eveProbe), 0o600); err != nil {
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

func TestEveTextSameOnPCAndPhone(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	want := []string{
		"Aaj ka summary, 26 Dec\nSales: Rs1000 (2)\nReceived: Rs500 (1)\nPaid: Rs200 (1)\nCash + Bank: Rs5000 Cr\nTo receive tomorrow: Rs300 - A\nTo pay tomorrow: Rs70 - C",
		"Due tomorrow: nothing with a Tally due date",
		"Due tomorrow: not known (no due dates in this sync)|(No entry dated today in Tally yet.)",
		"",
	}
	for name, page := range map[string]string{"PC": "ui.html", "phone": filepath.Join("phone", "index.html")} {
		got := runEve(t, node, page)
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
