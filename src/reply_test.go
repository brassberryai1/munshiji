package main

// reply_test.go - Tally ke jawab ko padhne ka ek hi raasta.
//
// Tally ke jawab me control characters aate hain (\\x04 sabse aam, kabhi
// \\x0b aur &#4; bhi). Go ka parser unhe "illegal character" keh kar poora
// jawab chhod deta hai. Pehle kai jagah parseXML seedha raw jawab par chalta
// tha - ledger list ka jawab aisa hota to ledger ke naam khaali aate aur
// "master Tally me hai" wala check purane saved naam par chupchaap chalta.

import (
	"strings"
	"testing"
)

func TestParseTallyXMLSurvivesControlCharacters(t *testing.T) {
	raw := "<ENVELOPE><BODY><DATA><COLLECTION><LEDGER NAME=\"Cash\">" +
		"<PARENT>Cash-in-Hand</PARENT></LEDGER></COLLECTION></DATA></BODY></ENVELOPE>" +
		"\x04\x00\x0b"
	if _, err := parseXML([]byte(raw)); err == nil {
		t.Log("the strict parser accepted this reply; the test still proves the cleaned path works")
	}
	root, err := parseTallyXML(raw)
	if err != nil {
		t.Fatalf("a reply with a control character was refused: %v", err)
	}
	var found bool
	var walk func(n *Node)
	walk = func(n *Node) {
		if strings.EqualFold(n.Name, "LEDGER") && attrOf(n, "NAME") == "Cash" {
			found = true
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	walk(root)
	if !found {
		t.Fatal("the ledger name did not survive cleaning")
	}
}

func TestParseTallyXMLFixesNumericRefs(t *testing.T) {
	raw := "<ENVELOPE><BODY><DATA><LEDGER NAME=\"Ram &#4; Sons\"></LEDGER></DATA></BODY></ENVELOPE>"
	root, err := parseTallyXML(raw)
	if err != nil {
		t.Fatalf("a reply with &#4; was refused: %v", err)
	}
	var name string
	var walk func(n *Node)
	walk = func(n *Node) {
		if strings.EqualFold(n.Name, "LEDGER") {
			name = attrOf(n, "NAME")
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	walk(root)
	if strings.ContainsRune(name, 4) {
		t.Fatalf("the illegal character is still in the name: %q", name)
	}
	if !strings.Contains(name, "Ram") || !strings.Contains(name, "Sons") {
		t.Fatalf("cleaning lost the name: %q", name)
	}
}
