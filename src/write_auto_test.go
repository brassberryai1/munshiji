//go:build write

package main

// TestAutoWrite: automatic raasta - switch on, entry aayi, khud likhi gayi.
// Ye test rig (mock Tally) par chalta hai, port 9000 par.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAutoWrite(t *testing.T) {
	// Rig ke liye: HISAB_TEST_DIR diya ho to wahi folder use karo, taaki mock
	// Tally app ka write journal padh kar "journal ke baad hi bheja" bhi check
	// kar sake. Warna temp folder.
	dir := t.TempDir()
	if d := os.Getenv("HISAB_TEST_DIR"); d != "" {
		os.RemoveAll(d)
		os.MkdirAll(d, 0755)
		dir = d
	}
	old := BASE_DIR
	BASE_DIR = dir
	defer func() { BASE_DIR = old }()
	os.MkdirAll(filepath.Join(dir, PRIVATE_DIR), 0755)
	// data copy from the rig run
	src := "/tmp/w150-data/Hisab-Private-Data"
	for _, f := range []string{"hisab-data.json", "voucher-cache.json", "phone-inbox.json"} {
		b, err := os.ReadFile(filepath.Join(src, f))
		if err != nil {
			t.Skipf("no rig data (%v)", err)
		}
		os.WriteFile(filepath.Join(dir, PRIVATE_DIR, f), b, 0644)
	}
	st.mu.Lock()
	st.settings.WriteButton = true
	st.settings.WriteAuto = true
	st.mu.Unlock()

	// 1.97: automatic writing is locked until a Rs 1 test voucher has been
	// made with the button and confirmed in Tally's own Day Book for this
	// company. That is a real guard in the product, so the test has to set
	// that state up the way a real Rs 1 test would, instead of expecting the
	// lock to be open. Nothing here relaxes an assertion.
	// 1.100: Rs 1 test ab TEST company me hota hai, live company me nahi.
	// Yahan wahi halat bana rahe hain: settings me test company ka naam, aur
	// journal me us company ka Rs 1 voucher jo Day Book se confirm hua.
	testCo := "Spice House Test"
	st.mu.Lock()
	st.settings.TestCompany = testCo
	st.mu.Unlock()
	seed := writeLedgerFileT{
		TestCompany: testCo, TestEntry: "rs1-test-01",
		Entries: []writtenVoucher{{
			EntryID: "rs1-test-01", VoucherNo: "1", Type: "Receipt", Date: "2026-12-10",
			Party: "Rs 1 test", Amount: 1, At: "seed", Company: testCo,
			How: "test", Confirmed: "daybook", State: "written",
		}},
	}
	if raw, err := json.MarshalIndent(seed, "", "  "); err == nil {
		os.WriteFile(writeLedgerPath(), raw, 0644)
	}
	if led, _ := loadWriteLedger(); !led.tested() {
		t.Fatalf("the Rs 1 test record could not be set up, so automatic writing cannot be tested")
	}

	// 1.100: rig data me mock Tally ke 325 voucher hain, aur unme 777 ka
	// receipt 2026-12-10 ko pehle se hai - duplicate check ne sahi rok diya.
	// Test ka amount/date aisa rakha hai jo data me kahin na ho.
	e := phoneEntry{ID: "auto-test-01", Type: "receipt", Date: "2026-12-15", Party: "Agarwal & Sons", Amount: 4321.09, Narration: "auto test"}
	autoWriteEntry(e)

	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if w, ok := alreadyWritten("auto-test-01"); ok {
			if w.How != "auto" {
				t.Fatalf("written but how=%q", w.How)
			}
			t.Logf("auto write ok: voucher %s confirmed by %s", w.VoucherNo, w.Confirmed)
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
	t.Fatal("the automatic path did not write the entry")
}
