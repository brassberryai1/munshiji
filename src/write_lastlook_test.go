//go:build write

package main

import (
	"strings"
	"testing"
)

// 1.258/1.339: bhejne se pehle aakhri nazar - par sirf us par jo insaan ne
// likha hai. Document ka version (EditedAt), cloud ka nishaan, device - in par
// nahi: phone jab wahi entry dobara band karke bhejta hai to wo badalte hain
// aur pehle write hamesha ruk jaata tha.
func TestEntryChangedSince(t *testing.T) {
	base := phoneEntry{ID: "ph-1", Type: "Payment", Party: "Debtor One", Date: "2026-12-19", Amount: 15000,
		Through: "bank", BankLedger: "Sample Bank", Narration: "UPI", EditedAt: "t1", CloudDoc: "abc"}

	if why := entryChangedSince(base, base); why != "" {
		t.Fatalf("an unchanged entry was refused: %q", why)
	}
	removed := base
	removed.RemovedOnPC = true
	if why := entryChangedSince(base, removed); why == "" {
		t.Fatal("an entry deleted while being written was not stopped")
	}
	// Ye pehle rok deta tha - wahi jaal. Ab nahi rokta.
	reSealed := base
	reSealed.EditedAt = "t2"
	reSealed.CloudDoc = "xyz"
	reSealed.ReceivedAt = "23 Dec, 18:24"
	reSealed.TypedAt = "2026-12-19T10:00:00.000Z"
	if why := entryChangedSince(base, reSealed); why != "" {
		t.Fatalf("a re-seal with the same details must not block the write: %q", why)
	}
	// Wahi taareekh, doosri shakal - bhi nahi rokta.
	sameDay := base
	sameDay.Date = "19 Dec 2026"
	if why := entryChangedSince(base, sameDay); why != "" {
		t.Fatalf("the same day in another shape must not block the write: %q", why)
	}
	money := base
	money.Amount = 12000
	if why := entryChangedSince(base, money); !strings.Contains(why, "amount") {
		t.Fatalf("an amount change must be stopped and named, got %q", why)
	}
	party := base
	party.Party = "Debtor Two"
	if why := entryChangedSince(base, party); !strings.Contains(why, "party") {
		t.Fatalf("a party change must be stopped and named, got %q", why)
	}
	day := base
	day.Date = "2026-12-20"
	if why := entryChangedSince(base, day); !strings.Contains(why, "date") {
		t.Fatalf("a date change must be stopped and named, got %q", why)
	}
}

// 1.339: re-seal ke baad bhi entry wahi hai - write chalta hai aur voucher
// inbox wali taaza copy se banta hai.
func TestSameDayShapes(t *testing.T) {
	cases := [][2]string{
		{"2026-11-01", "01 Nov 2026"},
		{"2026-11-01", "1 Nov 2026"},
		{"2026-11-01", "01-11-2026"},
		{"2026-11-03", "03/11/2026"},
		{"2026-11-01", "2026-11-01"},
	}
	for _, c := range cases {
		if !sameDayStr(c[0], c[1]) {
			t.Fatalf("%q and %q should be the same day", c[0], c[1])
		}
	}
	if sameDayStr("2026-11-01", "2026-11-02") {
		t.Fatal("different days must not compare equal")
	}
}

// 1.364: cash entry ka bank ledger dono taraf khaali hota hai. sameName() do
// khaali naam ko alag maanta hai, isliye har cash entry "badal gayi" kehkar
// ruk jaati thi aur Tally me kuch nahi jaata tha.
func TestCashEntryIsNotTreatedAsChanged(t *testing.T) {
	base := phoneEntry{ID: "e1", Type: "Receipt", TypeKey: "receipt", Date: "2026-04-24",
		Party: "Debtor One", Amount: 650, Through: "cash", BankLedger: ""}
	if why := entryChangedSince(base, base); why != "" {
		t.Fatalf("a cash entry is reported as changed: %s", why)
	}
	withBank := base
	withBank.BankLedger = "Sample Bank"
	if why := entryChangedSince(withBank, base); why == "" {
		t.Fatal("a bank ledger appearing is not reported")
	}
}
