package main

import "testing"

// 1.189: collect list me sirf wahi party jo Tally me debtor taraf hai.
func TestKeepSideUsesTallyGroup(t *testing.T) {
	LEDGER_PARENT = map[string]string{
		"T V H MULKHAND ENTERPRISES, SIRSI": "Sundry Creditors",
		"Ramdev Trading Co., Madhupura":     "Sundry Debtors",
		"Creditor One":                      "Sundry Creditors",
		"Loan From Bank":                    "Secured Loans",
	}
	OUTSTANDING_NOTE = nil
	rows := []map[string]string{
		{"party": "T V H MULKHAND ENTERPRISES, SIRSI", "amount": "229793"},
		{"party": "Ramdev Trading Co., Madhupura", "amount": "84000"},
		{"party": "Unknown Ledger", "amount": "500"},
	}
	got := keepSide(rows, true)
	if len(got) != 2 {
		t.Fatalf("collect side kept %d rows, want 2: %v", len(got), got)
	}
	for _, r := range got {
		if r["party"] == "T V H MULKHAND ENTERPRISES, SIRSI" {
			t.Fatalf("a Sundry Creditor stayed on the collect side")
		}
	}
	found := false
	for _, n := range OUTSTANDING_NOTE {
		if len(n) > 20 && n[:len("T V H MULKHAND")] == "T V H MULKHAND" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the note does not say why it moved: %v", OUTSTANDING_NOTE)
	}
	// the other side keeps it and drops the debtor
	pay := keepSide([]map[string]string{
		{"party": "T V H MULKHAND ENTERPRISES, SIRSI", "amount": "229793"},
		{"party": "Ramdev Trading Co., Madhupura", "amount": "84000"},
		{"party": "Loan From Bank", "amount": "1000"},
	}, false)
	if len(pay) != 2 {
		t.Fatalf("pay side kept %d rows, want 2", len(pay))
	}
	for _, r := range pay {
		if r["party"] == "Ramdev Trading Co., Madhupura" {
			t.Fatalf("a Sundry Debtor stayed on the pay side")
		}
	}
}
