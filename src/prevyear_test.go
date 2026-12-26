package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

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

// 1.439: pichhla saal Tally ki apni rows se - mahine-war jod.
func TestPrevYearAggregate(t *testing.T) {
	rows := []map[string]string{
		{"date": "20250410", "type": "Sales", "amount": "1000"},
		{"date": "20250420", "type": "Sales", "amount": "500"},
		{"date": "20250415", "type": "Purchase", "amount": "700"},
		{"date": "20250416", "type": "Receipt", "amount": "300"},
		{"date": "20250417", "type": "Payment", "amount": "200", "ledger": "Rent"},
		{"date": "20250502", "type": "Sales", "amount": "900"},
		// period se bahar - kabhi nahi ginna
		{"date": "20240331", "type": "Sales", "amount": "9999"},
		{"date": "20260401", "type": "Sales", "amount": "8888"},
	}
	got := prevYearAggregate(rows, "20250401", "20260331", map[string]string{"Rent": "Indirect Expenses"})
	if len(got.Months) != 2 {
		t.Fatalf("months = %d, want 2: %+v", len(got.Months), got.Months)
	}
	apr := got.Months[0]
	if apr.Month != "Apr 2025" || apr.Sales != 1500 || apr.Purchase != 700 || apr.CashIn != 300 || apr.CashOut != 200 {
		t.Fatalf("April is wrong: %+v", apr)
	}
	if !apr.HasProfit || apr.Expense != 200 || apr.Profit != 600 {
		t.Fatalf("April profit is wrong: %+v", apr)
	}
	if may := got.Months[1]; may.Sales != 900 {
		t.Fatalf("May sales = %v", may.Sales)
	}
	// groups na hon to profit nahi, aur note wahi kehta hai
	noGroups := prevYearAggregate(rows, "20250401", "20260331", nil)
	if noGroups.Months[0].HasProfit {
		t.Fatal("profit was shown without the ledger groups")
	}
	if !strings.Contains(noGroups.Note, "ledger groups") {
		t.Fatalf("the note does not say why profit is missing: %q", noGroups.Note)
	}
	// khaali reply - note, koi mahina nahi
	empty := prevYearAggregate(nil, "20250401", "20260331", nil)
	if len(empty.Months) != 0 || empty.Note == "" {
		t.Fatalf("an empty reply did not say so: %+v", empty)
	}
	// galat taareekh - saaf note
	bad := prevYearAggregate(rows, "nope", "20260331", nil)
	if len(bad.Months) != 0 || bad.Note == "" {
		t.Fatalf("a bad date did not say so: %+v", bad)
	}
}

func TestPrevYearRange(t *testing.T) {
	f, to, ok := prevYearRange("20260401")
	if !ok || f != "20250401" || to != "20260331" {
		t.Fatalf("prevYearRange = %q %q %v", f, to, ok)
	}
	if _, _, ok := prevYearRange(""); ok {
		t.Fatal("an empty date was accepted")
	}
}

// 1.439: din me ek hi baar Tally se poochho - cache wahi 24 ghante laut'ta hai.
func TestPrevYearCache(t *testing.T) {
	lockTestSetup(t)
	pv := PrevYear{From: "20250401", To: "20260331", Source: "tally", Asked: true,
		Months: []PrevMonth{{Month: "Apr 2025", Sales: 1000}}}
	prevYearSaveCache(pv)
	got, ok := prevYearCached("20260331")
	if !ok || len(got.Months) != 1 || got.Months[0].Sales != 1000 {
		t.Fatalf("the cache did not come back: %v %+v", ok, got)
	}
	// doosre period ke liye ye cache nahi chalta
	if _, ok := prevYearCached("20270331"); ok {
		t.Fatal("a cache for another period was used")
	}
	// purana cache (24 ghante se zyada) nahi chalta
	p := prevYearCachePath()
	b, _ := os.ReadFile(p)
	var c prevYearCache
	_ = json.Unmarshal(b, &c)
	c.SavedAt = time.Now().Add(-25 * time.Hour).Format(time.RFC3339)
	bb, _ := json.MarshalIndent(c, "", " ")
	_ = os.WriteFile(p, bb, 0o600)
	if _, ok := prevYearCached("20260331"); ok {
		t.Fatal("a cache older than a day was used")
	}
}
