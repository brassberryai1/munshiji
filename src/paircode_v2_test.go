package main

// 1.455 (owner's list, item 7): naya lifafa PBKDF2 se band hota hai. Ye test
// asli Web Crypto (Node) se bana hua lifafa kholta hai - yani phone aur PC ki
// recipe bilkul ek jaisi hai - aur ulta bhi dekhta hai: galat code se na khule,
// aur purana lifafa (bina "v2:") waise hi khula rahe.

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

// phone ke lockEntry() ne banaya hua v2 lifafa: salt 16 bayt, PBKDF2-SHA256
// 1,20,000 baar, AES-GCM 256, nonce 12 bayt, aur "v2:<salt>:<nonce+ct>".
const phoneV2Blob = "v2:CQgHBgUEAwIBERITFBUWFw:AQIDBAUGBwgJCgsMaPWic5/8zBZbUDbagTChp14r4g9W73wzJdLrgaszK+gvHaP0jlcKDQ8mclV+vg4FRNb8FsQFAqHLI8BUaLefzYe1lWysJ+mLorNVXeZ9HinKn4QG1+LOSG0T6x73F7eXJ+VY7P6hVKIyfHglJPLjkDIpXaQ0KG1rGsFR2/lPH3lUzHc8FJQnnMJpqrv22b89htWZbL1XyJ5pHA9/60J+ngUTAqdIPWlV/bRZrloxt+7dwNQANhZmrCIQY8XAO4yiAIzp49wtogglLwWMxSWKvLyTv2PCMaqoyChtc/AnEcp0r3MuVL99G9KVPK4m0UKp7BnMmo6Jf6kbbaZGlnZIsbXc1fqz50tWcWC83Z6D0fFQF08XzUSBJLb1f18uV3EJtDiZtN4YLmIWQnPQjhE8c760d4u7kg/uBhh+wlS9IbKr6GnE6pAAc8f2EsnK+VXup3qhNWZr0KK/gDQIGGDrAL6tH1tFytGnc6nCZhqr63osTPaGwgwJfCfC0x719XerO4L5UruHB2cpTTvutG4N51Pu3vJeoUD1CTGHHBIgob2zQVwLo1M="

func TestEntryV2FromPhoneOpensOnPC(t *testing.T) {
	st.mu.Lock()
	oldKey := st.settings.SyncKey
	st.settings.SyncKey = "" // code hi lifafe ki chaabi thi
	st.mu.Unlock()
	defer func() {
		st.mu.Lock()
		st.settings.SyncKey = oldKey
		st.mu.Unlock()
	}()
	pairCodeOverride = "ABCDEFGHJK"
	defer func() { pairCodeOverride = "" }()
	st.mu.Lock()
	oldCode, oldList := st.settings.PairCode, st.settings.PairCodes
	st.settings.PairCode, st.settings.PairCodes = "", nil
	st.mu.Unlock()
	defer func() {
		st.mu.Lock()
		st.settings.PairCode, st.settings.PairCodes = oldCode, oldList
		st.mu.Unlock()
	}()

	plain, err := decryptPairBlob(phoneV2Blob)
	if err != nil {
		t.Fatalf("v2 lifafa nahi khula: %v", err)
	}
	var m map[string]interface{}
	if err := json.Unmarshal(plain, &m); err != nil {
		t.Fatalf("khula hua data JSON nahi hai: %v", err)
	}
	e := phoneEntryFromPairMap(m)
	if e.Party != "Test Party" || e.Amount != 1234.5 {
		t.Fatalf("v2 lifafe se galat entry nikli: party %q rakam %v", e.Party, e.Amount)
	}
	if len(e.Lines) != 3 || e.Lines[0].Label != "Party name" {
		t.Fatalf("v2 lifafe ki lines theek nahi aayin: %+v", e.Lines)
	}
}

func TestEntryV2WithUnknownCodeDoesNotOpen(t *testing.T) {
	st.mu.Lock()
	oldKey := st.settings.SyncKey
	st.settings.SyncKey = ""
	oldCode, oldList := st.settings.PairCode, st.settings.PairCodes
	st.settings.PairCode, st.settings.PairCodes = "", nil
	st.mu.Unlock()
	defer func() {
		st.mu.Lock()
		st.settings.SyncKey = oldKey
		st.settings.PairCode, st.settings.PairCodes = oldCode, oldList
		st.mu.Unlock()
	}()
	pairCodeOverride = "ZZZZZZZZZZ"
	defer func() { pairCodeOverride = "" }()
	if _, err := decryptPairBlob(phoneV2Blob); err == nil {
		t.Fatal("anjeer code ne v2 lifafa khol diya")
	}
}

// PC ki taraf ki recipe se hi band karke kholna - dono taraf ek hi hisaab.
func TestEntryV2RecipeRoundTrip(t *testing.T) {
	secret := []byte("ABCDEFGHJK")
	salt := []byte("sixteen-byte-salt-value-0001"[:16])
	key := entryKeyV2(secret, salt)
	if len(key) != 32 {
		t.Fatalf("PBKDF2 se 32 bayt chahiye the, mile %d", len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, 12)
	ct := g.Seal(nil, nonce, []byte(`{"p":"Round Trip"}`), nil)
	blob := entryV2Prefix + base64.RawURLEncoding.EncodeToString(salt) + ":" +
		base64.StdEncoding.EncodeToString(append(append([]byte{}, nonce...), ct...))
	st.mu.Lock()
	oldKey := st.settings.SyncKey
	st.settings.SyncKey = ""
	st.mu.Unlock()
	defer func() {
		st.mu.Lock()
		st.settings.SyncKey = oldKey
		st.mu.Unlock()
	}()
	pairCodeOverride = "ABCDEFGHJK"
	defer func() { pairCodeOverride = "" }()
	plain, err := decryptPairBlob(blob)
	if err != nil {
		t.Fatalf("apna hi banaya v2 lifafa nahi khula: %v", err)
	}
	if !strings.Contains(string(plain), "Round Trip") {
		t.Fatalf("andar ka data galat: %s", string(plain))
	}
}
