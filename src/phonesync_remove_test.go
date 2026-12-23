//go:build write

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// 1.255: PC par hatayi gayi entry ka nishaan agle sync par bacha rahe. Phone
// wahi id dobara bhejta hai; wo entry pehle se maujood hai, isliye "naya" nahi
// hai - aur us par "deleted on this PC" likha rehta hai, "waiting" nahi.
func TestRemovedEntryStaysRemovedAfterAnotherSync(t *testing.T) {
	dir := t.TempDir()
	old := os.Getenv("HISAB_DATA_DIR")
	os.Setenv("HISAB_DATA_DIR", dir)
	defer os.Setenv("HISAB_DATA_DIR", old)
	os.MkdirAll(filepath.Join(dir, "Hisab-Private-Data"), 0700)

	e := phoneEntry{ID: "ph-old-1", Type: "Receipt", Date: "2026-12-18", Party: "Murli Manhor", Amount: 500, Through: "cash"}
	if fresh, err := addPhoneEntry(e); err != nil || !fresh {
		t.Fatalf("first add: fresh=%v err=%v", fresh, err)
	}
	in := loadPhoneInbox()
	in.Entries[0].RemovedOnPC = true
	in.Entries[0].RemovedAtPC = "22 Dec 2026, 4:31 pm"
	if err := savePhoneInbox(in); err != nil {
		t.Fatal(err)
	}
	// the phone sends the same entry again on the next sync
	fresh, err := addPhoneEntry(e)
	if err != nil {
		t.Fatal(err)
	}
	if fresh {
		t.Fatal("the same id came back as a new entry - the deletion would be undone by the next sync")
	}
	in = loadPhoneInbox()
	if len(in.Entries) != 1 {
		t.Fatalf("%d entries in the inbox, want 1", len(in.Entries))
	}
	if !in.Entries[0].RemovedOnPC || in.Entries[0].RemovedAtPC == "" {
		t.Fatal("the tombstone was lost on the next sync")
	}
	// phoneWriteStatus journal padhta hai; yahan sirf yahi dekhna hai ki
	// hataya hua nishaan phone ko "waiting" nahi dikhata.
	if !in.Entries[0].RemovedOnPC {
		t.Fatal("the entry is no longer marked removed")
	}
	phoneWriteStatus(in.Entries)
	if in.Entries[0].WriteStatus != "removed_pc" {
		t.Fatalf("state is %q, want removed_pc - the phone would offer it again", in.Entries[0].WriteStatus)
	}
}
