//go:build write

package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"testing"
)

// 1.356: phone ab sync key se band karta hai. PC ko wahi kholna chahiye, aur
// code badalne se kuch nahi tootna chahiye.
func sealWithKey(t *testing.T, key []byte, plain string) string {
	t.Helper()
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, 12)
	rand.Read(nonce)
	ct := g.Seal(nil, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(append(nonce, ct...))
}

func TestEntrySealedWithTheSyncKeyOpensOnThePC(t *testing.T) {
	harkSetup(t)
	key := syncKeyBytes()
	if len(key) != 32 {
		t.Fatalf("fixture key is %d bytes", len(key))
	}
	blob := sealWithKey(t, key, `{"id":"k1","party":"X Traders","amount":500}`)
	plain, err := decryptPairBlob(blob)
	if err != nil {
		t.Fatalf("an entry sealed with the PC's own sync key does not open: %v", err)
	}
	if len(plain) == 0 {
		t.Fatalf("opened nothing")
	}
	// and it must NOT open on another PC's key
	other := make([]byte, 32)
	rand.Read(other)
	blob2 := sealWithKey(t, other, `{"id":"k2"}`)
	if _, err := decryptPairBlob(blob2); err == nil {
		t.Fatalf("an entry sealed with a stranger's key opened")
	}
}

func TestChangingTheCodeDoesNotLockOutThePhone(t *testing.T) {
	harkSetup(t)
	key := syncKeyBytes()
	blob := sealWithKey(t, key, `{"id":"k3","party":"X","amount":10}`)
	st.mu.Lock()
	st.settings.PairCode = "brandnew99" // the owner changes the code
	saveSettingsFile(st.settings)
	st.mu.Unlock()
	if _, err := decryptPairBlob(blob); err != nil {
		t.Fatalf("changing the code broke an entry sealed with the sync key: %v", err)
	}
}

func TestPairCheckIsAFingerprintNotTheCode(t *testing.T) {
	a, b := pairCheck("ABCD1234"), pairCheck("abcd1234")
	if a != b {
		t.Fatalf("the same code gives two fingerprints")
	}
	if a == pairCheck("ABCD1235") {
		t.Fatalf("two different codes give the same fingerprint")
	}
	if len(a) != 64 {
		t.Fatalf("fingerprint is %d chars", len(a))
	}
	if a == "ABCD1234" {
		t.Fatalf("the fingerprint is the code itself")
	}
}
