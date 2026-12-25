package main

// After 1.418: lmPart / lmMode (ledger Particulars) ki do copies hain - PC
// (ui.html) aur phone (phone/index.html). Owner ka rule: dono par ek jaisa.
// Ye test dono copies ko node me ek hi sample par chalata hai; ek copy badli
// aur doosri nahi, to test fail. Node na ho to skip, fail nahi.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// jsFunc: "function <name>(" se shuru hone wala poora function, braces gin kar.
// Strings / regex ke andar ke braces is code me nahi hain; mile to test
// mismatch par fail hoga, chupke se nahi.
func jsFunc(src, name string) string {
	i := strings.Index(src, "function "+name+"(")
	if i < 0 {
		return ""
	}
	depth, started := 0, false
	for j := i; j < len(src); j++ {
		switch src[j] {
		case '{':
			depth++
			started = true
		case '}':
			depth--
			if started && depth == 0 {
				return src[i : j+1]
			}
		}
	}
	return ""
}

// lmSamples: har shaakh ka ek case - Sales item filter, GST INVOICE, Purchase,
// note, bank mode (Tally allocation aur narration), cheque, cash receipt no.
const lmSamples = `[
 {"type":"Sales","vch":{"items":[{"item":"Rice 25kg"},{"item":"Packing Charges"},{"item":"CGST"},{"item":"Wheat"}]}},
 {"type":"GST INVOICE","vch":{"items":[{"item":"A"},{"item":"B"},{"item":"C"},{"item":"D"},{"item":"a"}]}},
 {"type":"Purchase","vch":{"items":[]}},
 {"type":"Credit Note","vch":{"items":[{"item":"Return lot"}]}},
 {"type":"Receipt","part":"HDFC Bank","vch":{"bank":[{"ledger":"HDFC Bank","type":"e-Fund Transfer","mode":"NEFT"}]}},
 {"type":"Payment","part":"SBI","vch":{"bank":[{"ledger":"SBI","type":"Cheque","no":"004512"}]}},
 {"type":"Receipt","part":"ICICI","vch":{"narration":"recd by chq no. 778899"}},
 {"type":"Receipt","part":"Cash","no":"12","vch":{}},
 {"type":"Payment","vch":{"bank":[{"ledger":"Axis Bank","type":"Inter Bank Transfer"}]}},
 {"type":"Journal","part":"Dalali A/c","vch":{}},
 {"type":"Contra","part":"-","vch":{}}
]`

func runLmPart(t *testing.T, node, page string) []string {
	t.Helper()
	b, err := os.ReadFile(page)
	if err != nil {
		t.Fatalf("%s: %v", page, err)
	}
	src := string(b)
	mode, part := jsFunc(src, "lmMode"), jsFunc(src, "lmPart")
	if mode == "" || part == "" {
		t.Fatalf("%s: lmMode or lmPart not found", page)
	}
	js := mode + "\n" + part + "\nvar rows = " + lmSamples +
		";\nprocess.stdout.write(JSON.stringify(rows.map(lmPart)));\n"
	p := filepath.Join(t.TempDir(), "lm.js")
	if err := os.WriteFile(p, []byte(js), 0o600); err != nil {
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

func TestLmPartSameOnPCAndPhone(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	pc := runLmPart(t, node, "ui.html")
	ph := runLmPart(t, node, filepath.Join("phone", "index.html"))
	want := []string{
		"Sales - Rice 25kg, Wheat",
		"Sales - A, B, C +1 more",
		"Purchase",
		"Credit Note - Return lot",
		"Receipt - HDFC Bank (NEFT)",
		"Payment - SBI (Cheque 004512)",
		"Receipt - ICICI (Cheque 778899)",
		"Cash Receipt No. 12",
		"Payment - Axis Bank (Inter Bank Transfer)",
		"Journal - Dalali A/c",
		"Contra",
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

// Failure path: jsFunc ko na mila function khaali deta hai, aadha nahi.
func TestJsFuncMissing(t *testing.T) {
	if jsFunc("function a(){ return 1; }", "lmPart") != "" {
		t.Fatal("a missing function was found")
	}
	if jsFunc("function lmPart(r){ if(r){ return 1; }", "lmPart") != "" {
		t.Fatal("an unclosed function was returned")
	}
	if got := jsFunc("x; function lmPart(r){ if(r){ return 1; } } y;", "lmPart"); got != "function lmPart(r){ if(r){ return 1; } }" {
		t.Fatalf("got %q", got)
	}
}
