package main

// 1.433: Face ID / fingerprint (WebAuthn) ka test. Yahan asli jaanch hai:
// attestationObject se public key nikalna (CBOR), aur assertion ka ECDSA
// signature. Browser ki zaroorat nahi - test apni chaabi banata hai, apna
// authData banata hai, aur apna signature deta hai. Jo cheez galat honi chahiye
// (galat signature, UV flag ke bina, doosra rpId, purana challenge) wo pakdi
// jaati hai.

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
)

// ---------- test ke liye chhota CBOR encoder ----------

func cborEnc(v interface{}) []byte {
	var b bytes.Buffer
	head := func(mt byte, n uint64) {
		switch {
		case n < 24:
			b.WriteByte(mt<<5 | byte(n))
		case n < 256:
			b.WriteByte(mt<<5 | 24)
			b.WriteByte(byte(n))
		case n < 65536:
			b.WriteByte(mt<<5 | 25)
			var x [2]byte
			binary.BigEndian.PutUint16(x[:], uint16(n))
			b.Write(x[:])
		default:
			b.WriteByte(mt<<5 | 26)
			var x [4]byte
			binary.BigEndian.PutUint32(x[:], uint32(n))
			b.Write(x[:])
		}
	}
	switch t := v.(type) {
	case int:
		if t < 0 {
			head(1, uint64(-1-t))
		} else {
			head(0, uint64(t))
		}
	case uint64:
		head(0, t)
	case string:
		head(3, uint64(len(t)))
		b.WriteString(t)
	case []byte:
		head(2, uint64(len(t)))
		b.Write(t)
	case []interface{}:
		head(4, uint64(len(t)))
		for _, x := range t {
			b.Write(cborEnc(x))
		}
	case map[string]interface{}:
		// keys text ("1", "-1") - decoder unhe wahi text rakhta hai
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		head(5, uint64(len(t)))
		for _, k := range keys {
			b.Write(cborEnc(k))
			b.Write(cborEnc(t[k]))
		}
	}
	return b.Bytes()
}

func coseKeyFor(t *testing.T, priv *ecdsa.PrivateKey) []byte {
	t.Helper()
	return cborEnc(map[string]interface{}{
		"1":  int(2),
		"3":  int(-7),
		"-1": int(1),
		"-2": priv.PublicKey.X.FillBytes(make([]byte, 32)),
		"-3": priv.PublicKey.Y.FillBytes(make([]byte, 32)),
	})
}

func makeAuthData(rpID string, flags byte, count uint32, credID, cose []byte) []byte {
	var b bytes.Buffer
	b.Write(sha256Sum([]byte(rpID)))
	b.WriteByte(flags)
	var sc [4]byte
	binary.BigEndian.PutUint32(sc[:], count)
	b.Write(sc[:])
	if flags&flagAT != 0 {
		b.Write(make([]byte, 16)) // aaguid
		var n [2]byte
		binary.BigEndian.PutUint16(n[:], uint16(len(credID)))
		b.Write(n[:])
		b.Write(credID)
		b.Write(cose)
	}
	return b.Bytes()
}

func TestCBORReadsCOSEKey(t *testing.T) {
	priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	cose := coseKeyFor(t, priv)
	pub, err := coseECDSA(cose)
	if err != nil {
		t.Fatalf("COSE key not read: %v", err)
	}
	if pub.X.Cmp(priv.PublicKey.X) != 0 || pub.Y.Cmp(priv.PublicKey.Y) != 0 {
		t.Fatal("the public key came back wrong")
	}
	bad := cborEnc(map[string]interface{}{"1": int(2), "3": int(-8), "-1": int(1),
		"-2": priv.PublicKey.X.FillBytes(make([]byte, 32)), "-3": priv.PublicKey.Y.FillBytes(make([]byte, 32))})
	if _, err := coseECDSA(bad); err == nil {
		t.Fatal("an RS256 key was accepted")
	}
}

func TestAssertionChecks(t *testing.T) {
	priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	pub := &priv.PublicKey
	cd := []byte(`{"type":"webauthn.get","challenge":"abc","origin":"http://localhost:8090"}`)
	ch := sha256Sum(cd)
	ad := parseMust(t, makeAuthData("localhost", flagUP|flagUV, 7, nil, nil))
	h := sha256.New()
	h.Write(ad.RPIDHash)
	h.Write([]byte{ad.Flags})
	h.Write([]byte{0, 0, 0, 7})
	h.Write(ch)
	sig, err := ecdsa.SignASN1(rand.Reader, priv, h.Sum(nil))
	if err != nil {
		t.Fatal(err)
	}
	if err := lockVerifyAssertion(pub, "localhost", ad, ch, sig); err != nil {
		t.Fatalf("a good signature was refused: %v", err)
	}
	// galat signature
	bad := append([]byte{}, sig...)
	bad[len(bad)-1] ^= 0xff
	if err := lockVerifyAssertion(pub, "localhost", ad, ch, bad); err == nil {
		t.Fatal("a tampered signature was accepted")
	}
	// UV flag ke bina
	ad2 := parseMust(t, makeAuthData("localhost", flagUP, 7, nil, nil))
	if err := lockVerifyAssertion(pub, "localhost", ad2, ch, sig); err == nil {
		t.Fatal("an assertion without user verification was accepted")
	}
	// doosra rpId
	if err := lockVerifyAssertion(pub, "127.0.0.1", ad, ch, sig); err == nil {
		t.Fatal("an assertion for another address was accepted")
	}
}

// lockPostHost: PC ka request - RemoteAddr loopback, Host localhost (WebAuthn
// ka RP ID localhost hi chalta hai).
func lockPostHost(t *testing.T, h http.HandlerFunc, body interface{}, host string) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(body)
	r := httptest.NewRequest("POST", "/api/lock/bio", bytes.NewReader(b))
	r.RemoteAddr = "127.0.0.1:50000"
	r.Host = host
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func parseMust(t *testing.T, b []byte) authData {
	t.Helper()
	ad, err := parseAuthData(b)
	if err != nil {
		t.Fatalf("authData not parsed: %v", err)
	}
	return ad
}

func TestAuthDataCarriesCredential(t *testing.T) {
	priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	cose := coseKeyFor(t, priv)
	cred := []byte("credential-123")
	ad := parseMust(t, makeAuthData("localhost", flagUP|flagUV|flagAT, 1, cred, cose))
	if !bytes.Equal(ad.CredID, cred) {
		t.Fatalf("credential id came back as %q", ad.CredID)
	}
	if _, err := coseECDSA(ad.COSEKey); err != nil {
		t.Fatalf("the key inside authData was not read: %v", err)
	}
}

// poora raasta: register (attestation) -> assert (unlock), dono handler se.
func TestWebAuthnRegisterThenUnlock(t *testing.T) {
	lockTestSetup(t)
	priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	cred := []byte("cred-abc-123")
	pc := "localhost:8090"

	// begin
	w := lockPostHost(t, lockBioBeginHandler, map[string]string{"kind": "register"}, pc)
	if w.Code != 200 {
		t.Fatalf("begin failed: %d %s", w.Code, w.Body.String())
	}
	chal, _ := lockBody(t, w)["challenge"].(string)
	if chal == "" {
		t.Fatal("no challenge")
	}
	// finish: attestation object banaiye
	authData := makeAuthData("localhost", flagUP|flagUV|flagAT, 1, cred, coseKeyFor(t, priv))
	att := cborEnc(map[string]interface{}{
		"fmt":      "none",
		"attStmt":  map[string]interface{}{},
		"authData": authData,
	})
	cd := `{"type":"webauthn.create","challenge":"` + chal + `","origin":"http://localhost:8090"}`
	w = lockPostHost(t, lockBioFinishHandler, map[string]interface{}{
		"kind": "register", "label": "This PC",
		"client_data": base64.RawURLEncoding.EncodeToString([]byte(cd)),
		"attestation": base64.RawURLEncoding.EncodeToString(att),
	}, pc)
	if w.Code != 200 {
		t.Fatalf("register finish failed: %d %s", w.Code, w.Body.String())
	}
	lf := loadLockFile()
	if !lf.Enabled || len(lf.Bio) != 1 {
		t.Fatalf("the credential was not saved: %+v", lf)
	}
	if lf.Bio[0].ID != base64.RawURLEncoding.EncodeToString(cred) {
		t.Fatalf("credential id saved as %q", lf.Bio[0].ID)
	}

	// assert begin
	w = lockPostHost(t, lockBioBeginHandler, map[string]string{"kind": "assert"}, pc)
	if w.Code != 200 {
		t.Fatalf("assert begin failed: %d %s", w.Code, w.Body.String())
	}
	chal2, _ := lockBody(t, w)["challenge"].(string)
	ad2 := makeAuthData("localhost", flagUP|flagUV, 2, nil, nil)
	cd2 := []byte(`{"type":"webauthn.get","challenge":"` + chal2 + `","origin":"http://localhost:8090"}`)
	h := sha256.New()
	h.Write(ad2[:32])
	h.Write([]byte{ad2[32]})
	h.Write(ad2[33:37])
	h.Write(sha256Sum(cd2))
	sig, _ := ecdsa.SignASN1(rand.Reader, priv, h.Sum(nil))
	w = lockPostHost(t, lockBioFinishHandler, map[string]interface{}{
		"kind": "assert", "id": base64.RawURLEncoding.EncodeToString(cred),
		"client_data": base64.RawURLEncoding.EncodeToString(cd2),
		"auth_data":   base64.RawURLEncoding.EncodeToString(ad2),
		"signature":   base64.RawURLEncoding.EncodeToString(sig),
	}, pc)
	if w.Code != 200 {
		t.Fatalf("unlock with a good signature failed: %d %s", w.Code, w.Body.String())
	}
	if tok, _ := lockBody(t, w)["token"].(string); tok == "" {
		t.Fatal("no token after biometric unlock")
	}

	// wahi assertion dobara - challenge ek hi baar chalta hai
	w = lockPostHost(t, lockBioFinishHandler, map[string]interface{}{
		"kind": "assert", "id": base64.RawURLEncoding.EncodeToString(cred),
		"client_data": base64.RawURLEncoding.EncodeToString(cd2),
		"auth_data":   base64.RawURLEncoding.EncodeToString(ad2),
		"signature":   base64.RawURLEncoding.EncodeToString(sig),
	}, pc)
	if w.Code == 200 {
		t.Fatal("a replayed assertion unlocked the app")
	}

	// galat origin
	w = lockPostHost(t, lockBioBeginHandler, map[string]string{"kind": "assert"}, pc)
	chal3, _ := lockBody(t, w)["challenge"].(string)
	cd3 := []byte(`{"type":"webauthn.get","challenge":"` + chal3 + `","origin":"http://evil.example"}`)
	w = lockPostHost(t, lockBioFinishHandler, map[string]interface{}{
		"kind": "assert", "id": base64.RawURLEncoding.EncodeToString(cred),
		"client_data": base64.RawURLEncoding.EncodeToString(cd3),
		"auth_data":   base64.RawURLEncoding.EncodeToString(ad2),
		"signature":   base64.RawURLEncoding.EncodeToString(sig),
	}, pc)
	if w.Code == 200 {
		t.Fatal("an answer from another origin was accepted")
	}
}

func TestWebAuthnRefusesIPAddressAndPhone(t *testing.T) {
	lockTestSetup(t)
	w := lockPostHost(t, lockBioBeginHandler, map[string]string{"kind": "register"}, "127.0.0.1:8090")
	if w.Code != 400 {
		t.Fatalf("an IP address was accepted as RP ID: %d %s", w.Code, w.Body.String())
	}
	if !strings.Contains(lockBody(t, w)["error"].(string), "localhost") {
		t.Fatalf("the error does not say what to do: %v", lockBody(t, w)["error"])
	}
	// phone se biometric set nahi hota
	w = lockPostHost(t, lockBioBeginHandler, map[string]string{"kind": "register"}, "192.168.1.44:5000")
	if w.Code != 403 && w.Code != 400 {
		t.Fatalf("the phone could start biometric setup: %d", w.Code)
	}
}

func TestChallengeIsSingleUse(t *testing.T) {
	lockTestSetup(t)
	chal, err := lockNewChallenge("assert", "abc")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := lockTakeChallenge(chal, "assert"); !ok {
		t.Fatal("a fresh challenge was refused")
	}
	if _, ok := lockTakeChallenge(chal, "assert"); ok {
		t.Fatal("the same challenge was accepted twice")
	}
	chal2, _ := lockNewChallenge("register", "")
	if _, ok := lockTakeChallenge(chal2, "assert"); ok {
		t.Fatal("a register challenge was accepted as an assert")
	}
}

// bada key: P-256 ka public key sahi bytes me
func TestPubKeyBytes(t *testing.T) {
	priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	x := priv.PublicKey.X.FillBytes(make([]byte, 32))
	if len(x) != 32 || new(big.Int).SetBytes(x).Cmp(priv.PublicKey.X) != 0 {
		t.Fatal("public key bytes are wrong")
	}
}
