package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

// 1.122: snapshot tukdon me - poora wapas judna chahiye, aur koi tukda
// Firestore ki field seema (1,048,487 bytes) se bada nahi hona chahiye.
func TestFBSplitRoundTrip(t *testing.T) {
	cases := [][]byte{
		[]byte(`{"a":1}`),
		[]byte(strings.Repeat("x", fbChunkBytes)),
		[]byte(strings.Repeat("x", fbChunkBytes*3+17)),
		[]byte(strings.Repeat("स्पाइस हाउस ", 200000)), // Hindi: har akshar 3 byte
	}
	for i, raw := range cases {
		chunks := fbSplit(raw, fbChunkBytes)
		if strings.Join(chunks, "") != string(raw) {
			t.Fatalf("case %d: joined chunks differ from the original", i)
		}
		for j, c := range chunks {
			if len(c) > fbChunkBytes {
				t.Fatalf("case %d chunk %d: %d bytes, over the cap", i, j, len(c))
			}
			if !utf8.ValidString(c) {
				t.Fatalf("case %d chunk %d: split in the middle of a character", i, j)
			}
		}
	}
}

// Asli snapshot jaisa: JSON jo 1 MB se bada hai, usse poora wapas bane.
func TestFBSplitBigJSON(t *testing.T) {
	big := map[string]interface{}{}
	rows := []string{}
	for i := 0; i < 60000; i++ {
		rows = append(rows, fmt.Sprintf("Party %d & Co", i))
	}
	big["debtors"] = rows
	big["cloud_sent_at"] = "16-Dec-2026 12:00"
	raw, err := json.Marshal(big)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) <= fbInlineMax {
		t.Fatalf("test payload is only %d bytes, it should exceed the inline limit", len(raw))
	}
	chunks := fbSplit(raw, fbChunkBytes)
	var back map[string]interface{}
	if err := json.Unmarshal([]byte(strings.Join(chunks, "")), &back); err != nil {
		t.Fatalf("rejoined JSON does not parse: %v", err)
	}
	if len(back["debtors"].([]interface{})) != 60000 {
		t.Fatal("rejoined JSON lost rows")
	}
	t.Logf("payload %d bytes in %d parts", len(raw), len(chunks))
}
