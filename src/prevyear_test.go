package main

import "testing"

// 1.407: pichhle saal ki sales sirf period se pehle ke 12 mahino se banti hai.
func TestPrevYearSalesMonthly(t *testing.T) {
	rows := []map[string]string{
		{"date": "20250415", "type": "Sales", "amount": "-1000"},
		{"date": "20250420", "type": "Sales", "amount": "500"},
		{"date": "20260310", "type": "Sales", "amount": "200"},
		{"date": "20250501", "type": "Purchase", "amount": "900"}, // sales nahi
		{"date": "20250331", "type": "Sales", "amount": "700"},    // 12 mahine se pehle
		{"date": "20260401", "type": "Sales", "amount": "800"},    // is period ka
		{"date": "bad", "type": "Sales", "amount": "50"},
	}
	got := prevYearSalesMonthly(rows, "20260401")
	want := []MonthAmt{{Month: "Apr 2025", Amount: 1500}, {Month: "Mar 2026", Amount: 200}}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("row %d: got %v, want %v", i, got[i], want[i])
		}
	}
}

func TestPrevYearSalesMonthlyBadFrom(t *testing.T) {
	rows := []map[string]string{{"date": "20250415", "type": "Sales", "amount": "100"}}
	for _, from := range []string{"", "2026", "abcdefgh"} {
		if got := prevYearSalesMonthly(rows, from); got == nil || len(got) != 0 {
			t.Fatalf("from %q: want empty non-nil list, got %v", from, got)
		}
	}
	if got := prevYearSalesMonthly(nil, "20260401"); got == nil || len(got) != 0 {
		t.Fatalf("no rows: want empty non-nil list, got %v", got)
	}
}
