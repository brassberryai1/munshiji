package main

import "testing"

func TestDetectStatementBank(t *testing.T) {
	if g := detectStatementBank([]string{"Account Statement", "IFSC Code : KKBK0000811", "26-11-2026 NEFT UNION BANK 100.00"}); g != "Kotak" {
		t.Fatal(g)
	}
	if g := detectStatementBank([]string{"Statement", "26-11-2026 NEFT/ FEDERAL BANK 1,00,000.00"}); g != "" {
		t.Fatal("narration se bank nahi: " + g)
	}
}
