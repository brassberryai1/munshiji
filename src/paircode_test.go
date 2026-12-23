package main

// 1.204: phone aur PC ki chaabi ek hi honi chahiye. Ye test phone ki taraf se
// (Node/Web Crypto, wahi SHA-256 aur AES-GCM) band kiya hua lifafa kholta hai -
// yani dono taraf ka hisaab bilkul ek jaisa hai.

import (
	"encoding/json"
	"testing"
)

func TestPairBlobFromPhoneOpensOnPC(t *testing.T) {
	pairCodeOverride = "ABCDEFGHJK"
	defer func() { pairCodeOverride = "" }()

	const blob = "xaUDPmpRrwUl93Rj15CcjbxVAP/QyZiBm86jiwY2ntq9bxNhGQ7488U7dO/ZzmbQV4ncrSV//Z/cImEWnshgirTdFRarZY59Dm6Bp785pieD68XTzMpS3bCMdI9t0J3TTWe6vVE96U95pXL3dgG9p4vadLO6V5VydMI5cRoUYoEGj/Ez1l/R/0bLDZlOtQAsF4GzZq3+Z+V+D2YE5el7MtcQyr1vEOUv0UKImIGK2lD+CcQvTMIy4ate0cNJpPdSJ8iZURIJR0IoJ8ufOG/JjRRC+/4iMLUsb+C2wXVlWoE7DNacMHXZVxqKD7t8H7c4qH5vp2JXpczGitPDV826JP2eDai9fcJ/FG7lEIuSycNf2ROD4+9JiFHkgf9U+rUVoBuW/OxFbqB+Qcle8aCeSv+fnSAGtGwAHPeR56Pc3ApUNYyT4Y/1cetIGN/JBXlh+cimfd4="
	plain, err := decryptPairBlob(blob)
	if err != nil {
		t.Fatalf("phone ka lifafa nahi khula: %v", err)
	}
	var m map[string]interface{}
	if err := json.Unmarshal(plain, &m); err != nil {
		t.Fatalf("khula hua data JSON nahi hai: %v", err)
	}
	e := phoneEntryFromPairMap(m)
	if e.Party != "Test Party" {
		t.Errorf("party %q chahiye thi, mili %q", "Test Party", e.Party)
	}
	if e.Amount != 1234.5 {
		t.Errorf("rakam 1234.5 chahiye thi, mili %v", e.Amount)
	}
	if e.Type != "Receipt" || e.Date != "2026-12-21" {
		t.Errorf("type/date galat: %q %q", e.Type, e.Date)
	}
	if len(e.Lines) != 3 || e.Lines[1].Label != "Party name" {
		t.Errorf("lines theek nahi aayin: %+v", e.Lines)
	}
}

func TestWrongCodeDoesNotOpen(t *testing.T) {
	pairCodeOverride = "ZZZZZZZZZZ"
	defer func() { pairCodeOverride = "" }()
	// 1.333: PC ab apne purane codes bhi aazmaata hai (jo kisi entry ko khol chuke).
	// Is test ka matlab wahi hai: jo code is PC ne kabhi nahi rakha, usse lifafa na
	// khule. To yaad rakhe hue codes yahan saaf - warna pichla test apna code chhod
	// jaata hai aur ye test usi ko khol deta hai.
	st.mu.Lock()
	oldCode, oldList := st.settings.PairCode, st.settings.PairCodes
	st.settings.PairCode, st.settings.PairCodes = "", nil
	st.mu.Unlock()
	defer func() {
		st.mu.Lock()
		st.settings.PairCode, st.settings.PairCodes = oldCode, oldList
		st.mu.Unlock()
	}()
	const blob = "xaUDPmpRrwUl93Rj15CcjbxVAP/QyZiBm86jiwY2ntq9bxNhGQ7488U7dO/ZzmbQV4ncrSV//Z/cImEWnshgirTdFRarZY59Dm6Bp785pieD68XTzMpS3bCMdI9t0J3TTWe6vVE96U95pXL3dgG9p4vadLO6V5VydMI5cRoUYoEGj/Ez1l/R/0bLDZlOtQAsF4GzZq3+Z+V+D2YE5el7MtcQyr1vEOUv0UKImIGK2lD+CcQvTMIy4ate0cNJpPdSJ8iZURIJR0IoJ8ufOG/JjRRC+/4iMLUsb+C2wXVlWoE7DNacMHXZVxqKD7t8H7c4qH5vp2JXpczGitPDV826JP2eDai9fcJ/FG7lEIuSycNf2ROD4+9JiFHkgf9U+rUVoBuW/OxFbqB+Qcle8aCeSv+fnSAGtGwAHPeR56Pc3ApUNYyT4Y/1cetIGN/JBXlh+cimfd4="
	if _, err := decryptPairBlob(blob); err == nil {
		t.Fatal("galat code par lifafa khul gaya - aisa nahi hona chahiye")
	}
}

func TestPairCodeIsStableAndReadable(t *testing.T) {
	pairCodeOverride = ""
	st.settings.SyncKey = "dGVzdC1rZXktZm9yLXBhaXJpbmctb25seS0wMDAwMDA="
	c1, c2 := pairCode(), pairCode()
	if c1 == "" || c1 != c2 {
		t.Fatalf("code stable nahi: %q %q", c1, c2)
	}
	if len(c1) != 10 {
		t.Errorf("code ki lambai 10 honi chahiye, mili %d", len(c1))
	}
	for _, r := range c1 {
		if !((r >= 'A' && r <= 'Z') || (r >= '2' && r <= '9')) {
			t.Errorf("code me ajeeb akhar: %q", string(r))
		}
	}
}

// 1.333: agar phone ne entry purane 4 ank wale code se band ki thi, to PC use bhi
// aazmaata hai - aur jo code chal jaaye use yaad rakhta hai.
func TestPairBlobOpensWithAnOlderCodeThePCHasHeld(t *testing.T) {
	pairCodeOverride = "ZZZZZZZZZZ"
	defer func() { pairCodeOverride = "" }()
	st.mu.Lock()
	oldCode, oldList := st.settings.PairCode, st.settings.PairCodes
	st.settings.PairCode = "ABCDEFGHJK" // wahi code jisse upar wala lifafa band hai
	st.settings.PairCodes = nil
	st.mu.Unlock()
	defer func() {
		st.mu.Lock()
		st.settings.PairCode, st.settings.PairCodes = oldCode, oldList
		st.mu.Unlock()
	}()
	const blob = "xaUDPmpRrwUl93Rj15CcjbxVAP/QyZiBm86jiwY2ntq9bxNhGQ7488U7dO/ZzmbQV4ncrSV//Z/cImEWnshgirTdFRarZY59Dm6Bp785pieD68XTzMpS3bCMdI9t0J3TTWe6vVE96U95pXL3dgG9p4vadLO6V5VydMI5cRoUYoEGj/Ez1l/R/0bLDZlOtQAsF4GzZq3+Z+V+D2YE5el7MtcQyr1vEOUv0UKImIGK2lD+CcQvTMIy4ate0cNJpPdSJ8iZURIJR0IoJ8ufOG/JjRRC+/4iMLUsb+C2wXVlWoE7DNacMHXZVxqKD7t8H7c4qH5vp2JXpczGitPDV826JP2eDai9fcJ/FG7lEIuSycNf2ROD4+9JiFHkgf9U+rUVoBuW/OxFbqB+Qcle8aCeSv+fnSAGtGwAHPeR56Pc3ApUNYyT4Y/1cetIGN/JBXlh+cimfd4="
	plain, err := decryptPairBlob(blob)
	if err != nil {
		t.Fatalf("purane code se band lifafa nahi khula: %v", err)
	}
	if len(plain) == 0 {
		t.Fatal("lifafa khula par khaali")
	}
	st.mu.Lock()
	kept := len(st.settings.PairCodes)
	st.mu.Unlock()
	if kept == 0 {
		t.Error("jo code chal gaya wo yaad nahi rakha gaya")
	}
}
