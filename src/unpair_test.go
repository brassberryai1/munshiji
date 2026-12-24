//go:build write

package main

import "testing"

// 1.356: "Remove this phone" ka asli asar - purane phone ki band ki hui entry
// is PC par khulti hi nahi, aur naya code bhi purana nahi rehta.
func TestRemovingThePhoneLocksOutTheOldOne(t *testing.T) {
	harkSetup(t)
	oldKey := phoneSyncKey()
	oldShown := phoneCode()
	// purane phone ne is code se ek entry band ki
	oldCode := pairCode() // the code the phone was paired with
	blob := sealForTest(t, oldCode, `{"id":"old-entry","party":"X","amount":10}`)
	if _, err := decryptPairBlob(blob); err != nil {
		t.Fatalf("the fixture envelope does not open before removal: %v", err)
	}
	if _, err := unpairPhone(); err != nil {
		t.Fatalf("remove failed: %v", err)
	}
	if phoneSyncKey() == oldKey {
		t.Fatalf("the key did not change, so the old phone still works")
	}
	if _, err := decryptPairBlob(blob); err == nil {
		t.Fatalf("an entry sealed by the removed phone still opens after removal")
	}
	// 1.357: the code on screen changes as well, so a person who saw the old
	// one cannot pair a phone with it.
	if phoneCode() == oldShown {
		t.Fatalf("the code on screen did not change after removing the phone")
	}
}
