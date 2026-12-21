package main

// 1.109: glyph-encoded PDF ka kachra kabhi bill ki tarah na dikhe.

import "testing"

func TestTextLooksReadable(t *testing.T) {
	good := []string{
		"GREEN 134.pdf",
		"Supplier : NISARG, Ahmedabad",
		"Amount 1,24,710.90",
		"Bill No SH/096/26-27 dated 20-Nov-2026",
		"Qty 10 BAG  Rate 1,650.00  Amount 16,500.00",
	}
	for _, s := range good {
		if !textLooksReadable(s) {
			t.Fatalf("readable text was refused: %q", s)
		}
	}
	// Wahi shakal jo photo me thi: box/private-use glyphs, parentheses ke saath
	// numbers, aur replacement characters.
	bad := []string{
		"□□□□□□□□□□□ □□□ □□□□□ □□□□□□□□□ □□□□□□□□□",
		"(cid:12)(cid:34)(cid:56)(cid:78)(cid:90)(cid:11)(cid:22)(cid:33)(cid:44)",
		"\uFFFD\uFFFD\uFFFD\uFFFD\uFFFD\uFFFD\uFFFD\uFFFD\uFFFD\uFFFD",
		"\uE001\uE002\uE003\uE004\uE005\uE006\uE007\uE008\uE009\uE00A",
		"",
	}
	for _, s := range bad {
		if textLooksReadable(s) {
			t.Fatalf("garbage was accepted as text: %q", s)
		}
	}
}

func TestReadableFieldsBlanksBadOnes(t *testing.T) {
	in := map[string]string{
		"supplier": "NISARG",
		"amount":   "16,500.00",
		"party":    "\uE001\uE002\uE003\uE004\uE005\uE006",
	}
	out, bad := readableFields(in)
	if out["supplier"] != "NISARG" || out["amount"] != "16,500.00" {
		t.Fatalf("good fields were changed: %v", out)
	}
	if out["party"] != "" {
		t.Fatalf("bad field was kept: %q", out["party"])
	}
	if len(bad) != 1 || bad[0] != "party" {
		t.Fatalf("bad field not named: %v", bad)
	}
}
