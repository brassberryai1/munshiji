//go:build write

package main

import "testing"

// 1.258: ek entry, ek sach - dono taraf se hatayi ja sake, aur baad wala jeete.
func TestRemovalSide(t *testing.T) {
	if side, _ := removalSide(phoneEntry{}); side != "" {
		t.Fatalf("a live entry reports a removal: %q", side)
	}
	pc := phoneEntry{RemovedOnPC: true, RemovedAtPC: "22 Dec 2026, 4:00 pm"}
	if side, _ := removalSide(pc); side != "pc" {
		t.Fatalf("deleted on the PC reports %q", side)
	}
	ph := phoneEntry{RemovedOnPhone: true, RemovedAtPhone: "22 Dec 2026, 5:00 pm"}
	if side, _ := removalSide(ph); side != "phone" {
		t.Fatalf("deleted on the phone reports %q", side)
	}
	both := phoneEntry{RemovedOnPC: true, RemovedAtPC: "22 Dec 2026, 4:00 pm", RemovedOnPhone: true, RemovedAtPhone: "22 Dec 2026, 5:00 pm"}
	if side, when := removalSide(both); side != "phone" || when != "22 Dec 2026, 5:00 pm" {
		t.Fatalf("the later deliberate action did not win: %q %q", side, when)
	}
	both.RemovedAtPC, both.RemovedAtPhone = "22 Dec 2026, 6:00 pm", "22 Dec 2026, 5:00 pm"
	if side, _ := removalSide(both); side != "pc" {
		t.Fatalf("the later action on the PC did not win: %q", side)
	}
}
