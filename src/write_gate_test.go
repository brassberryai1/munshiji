//go:build write

package main

// write_gate_test.go - test company ka darwaza.
//
// Guide ka sabse bada niyam: import pehle test company me, phir live me.
// Tally import ko wapas karna aasan nahi hota, isliye ye darwaza har write par
// lagta hai - button, auto aur Rs 1 test, teenon.

import "testing"

func gateFixture(t *testing.T) (writeLedgerFileT, func()) {
	t.Helper()
	st.mu.Lock()
	old := st.settings.TestCompany
	st.mu.Unlock()
	cleanup := func() {
		st.mu.Lock()
		st.settings.TestCompany = old
		st.mu.Unlock()
	}
	led := writeLedgerFileT{TestCompany: "Spice House Test", TestEntry: "t1", Entries: []writtenVoucher{{
		EntryID: "t1", VoucherNo: "1", Type: "Receipt", Date: "2026-12-10", Party: "Rs 1 test",
		Amount: 1, Company: "Spice House Test", How: "test", Confirmed: "daybook", State: "written",
	}}}
	return led, cleanup
}

func TestWriteGateNeedsTestCompany(t *testing.T) {
	led, done := gateFixture(t)
	defer done()
	st.mu.Lock()
	st.settings.TestCompany = ""
	st.mu.Unlock()
	if err := writeGate("button", "Spice House (New) 2023-2026", led); err == nil {
		t.Fatal("a write was allowed with no test company set")
	}
	if err := writeGate("test", "Spice House Test", led); err == nil {
		t.Fatal("the Rs 1 test was allowed with no test company set")
	}
}

func TestWriteGateRefusesLiveBeforeTheTest(t *testing.T) {
	led, done := gateFixture(t)
	defer done()
	// journal me Rs 1 test hai hi nahi
	empty := writeLedgerFileT{TestCompany: led.TestCompany}
	if empty.tested() {
		t.Fatal("an empty journal counted as tested")
	}
	if err := writeGate("button", "Spice House (New) 2023-2026", empty); err == nil {
		t.Fatal("a live write was allowed before any test-company voucher")
	}
	if err := writeGate("auto", "Spice House (New) 2023-2026", empty); err == nil {
		t.Fatal("the automatic route was allowed before any test-company voucher")
	}
}

func TestWriteGateTestOnlyIntoTestCompany(t *testing.T) {
	led, done := gateFixture(t)
	defer done()
	st.mu.Lock()
	st.settings.TestCompany = led.TestCompany
	st.mu.Unlock()
	if err := writeGate("test", "Spice House (New) 2023-2026", led); err == nil {
		t.Fatal("the Rs 1 test was allowed into the live company")
	}
	if err := writeGate("test", "Spice House Test", led); err != nil {
		t.Fatalf("the Rs 1 test was refused in the test company: %v", err)
	}
}

func TestWriteGateLiveAfterTheTest(t *testing.T) {
	led, done := gateFixture(t)
	defer done()
	st.mu.Lock()
	st.settings.TestCompany = led.TestCompany
	st.mu.Unlock()
	if !led.tested() {
		t.Fatal("a Day Book confirmed Rs 1 voucher in the test company did not count as tested")
	}
	if err := writeGate("button", "Spice House (New) 2023-2026", led); err != nil {
		t.Fatalf("a live write after the test was refused: %v", err)
	}
	// aur test company me asli entry kabhi nahi
	if err := writeGate("button", "Spice House Test", led); err == nil {
		t.Fatal("a real entry was allowed into the test company")
	}
}

// Rs 1 test sirf tab khulta hai jab wo Day Book se confirm ho - sirf bhejne se nahi.
func TestTestedNeedsDayBook(t *testing.T) {
	led, done := gateFixture(t)
	defer done()
	led.Entries[0].Confirmed = "tally"
	if led.tested() {
		t.Fatal("a Rs 1 voucher that was only sent, not seen in the Day Book, opened the lock")
	}
	led.Entries[0].Confirmed = "daybook"
	led.Entries[0].Amount = 100
	if led.tested() {
		t.Fatal("a Rs 100 voucher counted as the Rs 1 test")
	}
}
