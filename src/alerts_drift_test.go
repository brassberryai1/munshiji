package main

// 1.419: GST due + Cash & payments alerts. alGstDue / alCash / alGstText PC
// (ui.html) aur phone (phone/index.html) me same hain - ye test dono copies
// node me ek hi sample par chalata hai aur tareekhen bhi jaanchta hai.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const alertsProbe = `
var out = [];
[[2026,11,25],[2026,0,5],[2026,0,11],[2026,0,12],[2026,1,20],[2026,1,21]].forEach(function(d){
  out.push(alGstText(alGstDue(new Date(d[0], d[1], d[2], 15, 30))));
});
function c(td, at){ var r = alCash(td, at); return [r.low, r.big, r.cash, r.paid, r.paid_n].join("|"); }
out.push(c({cash_bank: 40000, today: {payments: 120000, payments_n: 2}}, 100000));
out.push(c({cash_bank: 250000, today: {payments: 0}}, 100000));
out.push(c({today: {payments: 60000, payments_n: 1}}, 50000));
out.push(c(null, 100000));
out.push(alCashChip(50000) + " " + alCashChip(100000) + " " + alCashChip(500000));
process.stdout.write(JSON.stringify(out));
`

func runAlerts(t *testing.T, node, page string) []string {
	t.Helper()
	b, err := os.ReadFile(page)
	if err != nil {
		t.Fatalf("%s: %v", page, err)
	}
	src := string(b)
	js := "var AL_CASH_OPTS = [50000, 100000, 500000];\n"
	for _, f := range []string{"alGstDue", "alCash", "alCashChip", "alGstText"} {
		body := jsFunc(src, f)
		if body == "" {
			t.Fatalf("%s: %s not found", page, f)
		}
		js += body + "\n"
	}
	p := filepath.Join(t.TempDir(), "al.js")
	if err := os.WriteFile(p, []byte(js+alertsProbe), 0o600); err != nil {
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

func TestAlertsSameOnPCAndPhone(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	pc := runAlerts(t, node, "ui.html")
	ph := runAlerts(t, node, filepath.Join("phone", "index.html"))
	want := []string{
		"GSTR-1 for Dec 2026: 11 Jan 2027, in 17 days; GSTR-3B for Dec 2026: 20 Jan 2027, in 26 days",
		"GSTR-1 for Dec 2025: 11 Jan 2026, in 6 days; GSTR-3B for Dec 2025: 20 Jan 2026, in 15 days",
		"GSTR-1 for Dec 2025: 11 Jan 2026, today; GSTR-3B for Dec 2025: 20 Jan 2026, in 9 days",
		"GSTR-3B for Dec 2025: 20 Jan 2026, in 8 days; GSTR-1 for Jan 2026: 11 Feb 2026, in 30 days",
		"GSTR-3B for Jan 2026: 20 Feb 2026, today; GSTR-1 for Feb 2026: 11 Mar 2026, in 19 days",
		"GSTR-1 for Feb 2026: 11 Mar 2026, in 18 days; GSTR-3B for Feb 2026: 20 Mar 2026, in 27 days",
		"true|true|40000|120000|2",
		"false|false|250000|0|0",
		"false|true||60000|1",
		"false|false||0|0",
		"50k 1L 5L",
	}
	if len(pc) != len(want) || len(ph) != len(want) {
		t.Fatalf("got %d (PC) and %d (phone) results, want %d", len(pc), len(ph), len(want))
	}
	for i := range want {
		if pc[i] != ph[i] {
			t.Errorf("row %d: PC %q, phone %q - the two copies drifted", i, pc[i], ph[i])
		}
		if pc[i] != want[i] {
			t.Errorf("row %d: got %q, want %q", i, pc[i], want[i])
		}
	}
}
