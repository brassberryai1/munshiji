package main

// signs_test.go - sign ka matlab: jo book sahi hai wo waise hi rahe, jo ulta
// aaya wo ek hi jagah theek ho.
//
// 19 Dec 2026 wali shakal: Sales Debit me, Purchase Credit me, Debtors Credit
// me, Creditors Debit me. Wo ek-ek ledger ki galti nahi thi - poora book ulta
// padha ja raha tha.

import (
	"math"
	"strings"
	"testing"
)

func bookWith(mult float64) []map[string]string {
	// mult = 1: Tally ka aam (debit plus). mult = -1: credit plus (Rajiv ka).
	mk := func(name, group string, dr float64) map[string]string {
		return map[string]string{
			"name":           name,
			"parent":         group,
			"closingbalance": fmtFloat(mult * dr),
		}
	}
	return []map[string]string{
		mk("Sales - Black Pepper", "Sales Accounts", -6257259),   // sales = Cr
		mk("Sales - Local", "Sales Accounts", -3865757),
		mk("Purchase - Pinhead", "Purchase Accounts", 3799750),   // purchase = Dr
		mk("Purchase - Black", "Purchase Accounts", 3407285),
		mk("Ramdev Trading Co.", "Sundry Debtors", 2840025),      // debtor = Dr
		mk("Shree Laxmi Cardmom Co.", "Sundry Debtors", 2542978),
		mk("Spice House", "Sundry Creditors", -4652605),          // creditor = Cr
		mk("Kotak Mahindra Bank", "Bank Accounts", 1734606),
	}
}

func fmtFloat(v float64) string {
	return trimNum(v)
}

func TestSignConventionLeavesACorrectBookAlone(t *testing.T) {
	resetBookSign()
	rows := bookWith(1)
	flip, note := applySignConvention(rows)
	if flip {
		t.Fatalf("a book whose sales are already on the credit side was flipped: %s", note)
	}
	if got := num(rows[0]["closingbalance"]); got > 0 {
		t.Fatalf("sales changed side in a correct book: %v", got)
	}
}

// 4:50pm: side Tally ke apne group rules se. Credit-plus book palat jaati hai,
// magnitude wahi rehta hai.
func TestSignConventionTurnsACreditPlusBookAround(t *testing.T) {
	resetBookSign()
	SIGN_LINE_DOC, SIGN_LINE_INV = 0, 0
	rows := bookWith(-1)
	before := make([]float64, len(rows))
	for i := range rows {
		before[i] = num(rows[i]["closingbalance"])
	}
	flip, note := applySignConvention(rows)
	if !flip {
		t.Fatalf("a book with every group on the wrong side was not corrected: %s", note)
	}
	for i := range rows {
		if got := num(rows[i]["closingbalance"]); math.Abs(got+before[i]) > 0.001 {
			t.Fatalf("row %d: magnitude changed, %v became %v", i, before[i], got)
		}
	}
	if !strings.Contains(note, "credit-positive") {
		t.Fatalf("the note does not say what it found: %q", note)
	}
}

func TestSignConventionSaysNothingWhenItCannotTell(t *testing.T) {
	resetBookSign()
	rows := []map[string]string{
		{"name": "Sales A", "parent": "Sales Accounts", "closingbalance": "100.00"},
		{"name": "Sales B", "parent": "Sales Accounts", "closingbalance": "200.00"},
	}
	flip, note := applySignConvention(rows)
	if flip {
		t.Fatalf("flipped on two ledgers of one family: %s", note)
	}
	if num(rows[0]["closingbalance"]) != 100 {
		t.Fatalf("data was changed while it could not be told: %v", rows[0]["closingbalance"])
	}
}
