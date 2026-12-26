package main

// 1.433: card F, piece 1b - Face ID / fingerprint (WebAuthn) se unlock.
//
// Sirf PC par (localhost secure context hai). Phone ka page LAN par http hai,
// isliye wahan WebAuthn chal hi nahi sakta - wahan PIN/pattern hi rehta hai.
//
// Yahan asli jaanch hoti hai: registration me attestationObject se public key
// nikalte hain (CBOR), aur unlock par assertion ka ECDSA-P256 signature
// authData + sha256(clientDataJSON) par check karte hain. Sirf "browser ne kaha
// ki Face ID ho gaya" par bharosa nahi.

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// ---------- bahut chhota CBOR (jo WebAuthn me aata hai wahi) ----------

type cborErr string

func (e cborErr) Error() string { return string(e) }

// cborParse ek value padhta hai aur baaki bytes lauta deta hai.
func cborParse(b []byte) (interface{}, []byte, error) {
	if len(b) == 0 {
		return nil, nil, cborErr("cbor: khaali")
	}
	mt := b[0] >> 5
	ai := b[0] & 0x1f
	rest := b[1:]
	var val uint64
	switch {
	case ai < 24:
		val = uint64(ai)
	case ai == 24:
		if len(rest) < 1 {
			return nil, nil, cborErr("cbor: chhota")
		}
		val = uint64(rest[0])
		rest = rest[1:]
	case ai == 25:
		if len(rest) < 2 {
			return nil, nil, cborErr("cbor: chhota")
		}
		val = uint64(binary.BigEndian.Uint16(rest))
		rest = rest[2:]
	case ai == 26:
		if len(rest) < 4 {
			return nil, nil, cborErr("cbor: chhota")
		}
		val = uint64(binary.BigEndian.Uint32(rest))
		rest = rest[4:]
	case ai == 27:
		if len(rest) < 8 {
			return nil, nil, cborErr("cbor: chhota")
		}
		val = binary.BigEndian.Uint64(rest)
		rest = rest[8:]
	default:
		return nil, nil, cborErr("cbor: anjaan length")
	}
	switch mt {
	case 0: // unsigned
		return val, rest, nil
	case 1: // negative
		return -1 - int64(val), rest, nil
	case 2, 3: // bytes / text
		if uint64(len(rest)) < val {
			return nil, nil, cborErr("cbor: chhota")
		}
		if mt == 2 {
			out := make([]byte, val)
			copy(out, rest[:val])
			return out, rest[val:], nil
		}
		return string(rest[:val]), rest[val:], nil
	case 4: // array
		arr := make([]interface{}, 0, val)
		for i := uint64(0); i < val; i++ {
			v, r, err := cborParse(rest)
			if err != nil {
				return nil, nil, err
			}
			arr = append(arr, v)
			rest = r
		}
		return arr, rest, nil
	case 5: // map
		m := map[string]interface{}{}
		for i := uint64(0); i < val; i++ {
			k, r, err := cborParse(rest)
			if err != nil {
				return nil, nil, err
			}
			rest = r
			v, r2, err := cborParse(rest)
			if err != nil {
				return nil, nil, err
			}
			rest = r2
			// COSE keys numbers hote hain (1, 3, -1, -2, -3), isliye unhe text
			// bana kar rakhte hain: "1", "-1", ...
			ks, ok := k.(string)
			if !ok {
				ks = fmt.Sprint(k)
			}
			m[ks] = v
		}
		return m, rest, nil
	case 7: // simple / float
		switch ai {
		case 20:
			return false, rest, nil
		case 21:
			return true, rest, nil
		case 22:
			return nil, rest, nil
		}
		return nil, nil, cborErr("cbor: simple value")
	}
	return nil, nil, cborErr("cbor: anjaan type")
}

// cborMap: sirf map chahiye.
func cborMap(b []byte) (map[string]interface{}, error) {
	v, _, err := cborParse(b)
	if err != nil {
		return nil, err
	}
	m, ok := v.(map[string]interface{})
	if !ok {
		return nil, cborErr("cbor: map nahi mila")
	}
	return m, nil
}

// ---------- authenticator data ----------

type authData struct {
	RPIDHash  []byte
	Flags     byte
	SignCount uint32
	CredID    []byte
	COSEKey   []byte
	AAGUID    []byte
}

const (
	flagUP = 0x01 // user present
	flagUV = 0x04 // user verified (Face ID / fingerprint ne haan kaha)
	flagAT = 0x40 // attested credential data included
)

func parseAuthData(b []byte) (authData, error) {
	var ad authData
	if len(b) < 37 {
		return ad, cborErr("authData chhota hai")
	}
	ad.RPIDHash = b[0:32]
	ad.Flags = b[32]
	ad.SignCount = binary.BigEndian.Uint32(b[33:37])
	if ad.Flags&flagAT == 0 {
		return ad, nil
	}
	p := b[37:]
	if len(p) < 18 {
		return ad, cborErr("authData me credential nahi")
	}
	ad.AAGUID = p[0:16]
	n := int(binary.BigEndian.Uint16(p[16:18]))
	p = p[18:]
	if len(p) < n {
		return ad, cborErr("authData me credential id adhoora")
	}
	ad.CredID = p[:n]
	ad.COSEKey = p[n:]
	return ad, nil
}

// coseECDSA: ES256 (alg -7, P-256) public key.
func coseECDSA(cose []byte) (*ecdsa.PublicKey, error) {
	m, err := cborMap(cose)
	if err != nil {
		return nil, err
	}
	alg, _ := m["3"].(int64)
	if alg == 0 {
		if v, ok := m["3"].(uint64); ok {
			alg = int64(v)
		}
	}
	if alg != -7 {
		return nil, cborErr("sirf ES256 (Face ID / fingerprint) chalta hai")
	}
	crv, _ := m["-1"].(int64)
	if v, ok := m["-1"].(uint64); ok && crv == 0 {
		crv = int64(v)
	}
	if crv != 1 {
		return nil, cborErr("sirf P-256 chalta hai")
	}
	xb, _ := m["-2"].([]byte)
	yb, _ := m["-3"].([]byte)
	if len(xb) == 0 || len(yb) == 0 {
		return nil, cborErr("public key adhoori hai")
	}
	return &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(xb), Y: new(big.Int).SetBytes(yb)}, nil
}

// ---------- challenge store (memory) ----------

type lockChallenge struct {
	chal   string
	kind   string // register | assert
	credID string
	until  time.Time
}

var lockChals = struct {
	mu sync.Mutex
	m  map[string]lockChallenge
}{m: map[string]lockChallenge{}}

func lockNewChallenge(kind, credID string) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	chal := base64.RawURLEncoding.EncodeToString(b)
	lockChals.mu.Lock()
	lockChals.m[chal] = lockChallenge{chal: chal, kind: kind, credID: credID, until: time.Now().Add(5 * time.Minute)}
	// purane saaf karo
	for k, v := range lockChals.m {
		if time.Now().After(v.until) {
			delete(lockChals.m, k)
		}
	}
	lockChals.mu.Unlock()
	return chal, nil
}

func lockTakeChallenge(chal, kind string) (lockChallenge, bool) {
	lockChals.mu.Lock()
	defer lockChals.mu.Unlock()
	c, ok := lockChals.m[chal]
	if !ok || c.kind != kind || time.Now().After(c.until) {
		return lockChallenge{}, false
	}
	delete(lockChals.m, chal)
	return c, true
}

// ---------- WebAuthn ke helpers ----------

type lockClientData struct {
	Type      string `json:"type"`
	Challenge string `json:"challenge"`
	Origin    string `json:"origin"`
}

func lockB64Any(s string) ([]byte, error) {
	if b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "=")); err == nil {
		return b, nil
	}
	return base64.StdEncoding.DecodeString(s)
}

// lockRPID: RP ID wahi hona chahiye jo origin ka host ho. IP address WebAuthn me
// chalta nahi, isliye biometric ke liye page localhost par khulna chahiye.
func lockRPID(r *http.Request) string {
	host := r.Host
	if i := strings.LastIndex(host, ":"); i > 0 && !strings.Contains(host[i:], "]") {
		host = host[:i]
	}
	return strings.ToLower(host)
}

func lockOriginOK(cd lockClientData, r *http.Request) bool {
	// origin ka host wahi ho jo request ka host hai (localhost / 127.0.0.1)
	o := strings.ToLower(cd.Origin)
	if o == "" {
		return false
	}
	want := strings.ToLower(r.Host)
	if strings.HasPrefix(o, "http://") {
		o = strings.TrimPrefix(o, "http://")
	} else if strings.HasPrefix(o, "https://") {
		o = strings.TrimPrefix(o, "https://")
	}
	return o == want
}

// lockVerifyAssertion: signature authData || sha256(clientDataJSON) par, aur
// UP + UV dono flags.
func lockVerifyAssertion(pub *ecdsa.PublicKey, rpID string, ad authData, clientHash, sig []byte) error {
	if !bytes.Equal(ad.RPIDHash, sha256Sum([]byte(rpID))) {
		return cborErr("ye credential isi app ke liye nahi hai")
	}
	if ad.Flags&flagUP == 0 || ad.Flags&flagUV == 0 {
		return cborErr("Face ID / fingerprint ne confirm nahi kiya")
	}
	h := sha256.New()
	h.Write(ad.RPIDHash)
	h.Write([]byte{ad.Flags})
	var sc [4]byte
	binary.BigEndian.PutUint32(sc[:], ad.SignCount)
	h.Write(sc[:])
	h.Write(clientHash)
	if !ecdsa.VerifyASN1(pub, h.Sum(nil), sig) {
		return cborErr("signature galat hai")
	}
	return nil
}

func sha256Sum(b []byte) []byte {
	s := sha256.Sum256(b)
	return s[:]
}

// ---------- handlers ----------

// lockBioBeginHandler: registration ya assertion ke liye challenge.
// Registration sirf PC se (naya biometric jodna PC ka kaam hai).
func lockBioBeginHandler(w http.ResponseWriter, r *http.Request) {
	lockCORS(w, r)
	if r.Method == "OPTIONS" {
		w.WriteHeader(204)
		return
	}
	if r.Method != "POST" {
		lockJSON(w, 405, map[string]interface{}{"ok": false, "error": "POST only."})
		return
	}
	var in struct {
		Kind string `json:"kind"` // register | assert
		ID   string `json:"id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	if in.Kind == "" {
		in.Kind = "register"
	}
	lf := loadLockFile()
	rp := lockRPID(r)
	if net.ParseIP(rp) != nil || rp != "localhost" {
		// WebAuthn RP ID ke roop me IP address nahi leta. PC par app
		// 127.0.0.1 se khulta hai, isliye biometric ke liye ek baar
		// http://localhost:<port> par kholna padta hai.
		lockJSON(w, 400, map[string]interface{}{"ok": false,
			"error": "Face ID / fingerprint needs the app opened at http://localhost:" + itoa(APPPORT) + " instead of " + rp + ". Open that address once and try again."})
		return
	}
	switch in.Kind {
	case "register":
		if !lockIsPC(r) {
			lockJSON(w, 403, map[string]interface{}{"ok": false, "error": "Face ID / fingerprint is set up on the PC."})
			return
		}
		if lf.Enabled && !lockTokenOK(r) {
			lockJSON(w, 403, map[string]interface{}{"ok": false, "error": "Unlock Munimji on the PC first."})
			return
		}
		chal, err := lockNewChallenge("register", "")
		if err != nil {
			lockJSON(w, 500, map[string]interface{}{"ok": false, "error": "Could not start."})
			return
		}
		lf.RP = rp
		_ = saveLockFile(lf)
		lockJSON(w, 200, map[string]interface{}{"ok": true, "challenge": chal, "rp_id": rp,
			"rp_name": "Munimji", "user_id": base64.RawURLEncoding.EncodeToString([]byte("munimji-owner")),
			"user_name": "owner", "user_display": "Munimji owner", "timeout": 60000})
	case "assert":
		cred := lockCred{}
		for _, c := range lf.Bio {
			if c.ID == in.ID || in.ID == "" {
				cred = c
				break
			}
		}
		if cred.ID == "" {
			lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "No Face ID / fingerprint is set up."})
			return
		}
		chal, err := lockNewChallenge("assert", cred.ID)
		if err != nil {
			lockJSON(w, 500, map[string]interface{}{"ok": false, "error": "Could not start."})
			return
		}
		lockJSON(w, 200, map[string]interface{}{"ok": true, "challenge": chal, "rp_id": lf.RP,
			"id": cred.ID, "timeout": 60000})
	default:
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "kind must be register or assert."})
	}
}

// lockBioFinishHandler: registration ka jawab (naya credential) ya assertion ka
// jawab (unlock).
func lockBioFinishHandler(w http.ResponseWriter, r *http.Request) {
	lockCORS(w, r)
	if r.Method == "OPTIONS" {
		w.WriteHeader(204)
		return
	}
	if r.Method != "POST" {
		lockJSON(w, 405, map[string]interface{}{"ok": false, "error": "POST only."})
		return
	}
	var in struct {
		Kind        string `json:"kind"`
		ID          string `json:"id"`
		Label       string `json:"label"`
		ClientData  string `json:"client_data"`
		Attestation string `json:"attestation"`
		AuthData    string `json:"auth_data"`
		Signature   string `json:"signature"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "The request could not be read."})
		return
	}
	cdRaw, err := lockB64Any(in.ClientData)
	if err != nil {
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "clientData could not be read."})
		return
	}
	var cd lockClientData
	if json.Unmarshal(cdRaw, &cd) != nil {
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "clientData could not be read."})
		return
	}
	lf := loadLockFile()
	rp := lf.RP
	if rp == "" {
		rp = lockRPID(r)
	}
	if !lockOriginOK(cd, r) {
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "This answer came from another page."})
		return
	}
	if in.Kind == "" {
		in.Kind = "register"
	}
	if in.Kind == "register" {
		if cd.Type != "webauthn.create" {
			lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "That is not a registration answer."})
			return
		}
		if _, ok := lockTakeChallenge(cd.Challenge, "register"); !ok {
			lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "That answer is old. Try again."})
			return
		}
		att, err := lockB64Any(in.Attestation)
		if err != nil {
			lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "attestationObject could not be read."})
			return
		}
		m, err := cborMap(att)
		if err != nil {
			lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "attestationObject could not be read."})
			return
		}
		adRaw, _ := m["authData"].([]byte)
		ad, err := parseAuthData(adRaw)
		if err != nil {
			lockJSON(w, 400, map[string]interface{}{"ok": false, "error": err.Error()})
			return
		}
		if !bytes.Equal(ad.RPIDHash, sha256Sum([]byte(rp))) {
			lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "That credential belongs to another address."})
			return
		}
		if ad.Flags&flagUP == 0 || ad.Flags&flagUV == 0 {
			lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "Face ID / fingerprint did not confirm."})
			return
		}
		if _, err := coseECDSA(ad.COSEKey); err != nil {
			lockJSON(w, 400, map[string]interface{}{"ok": false, "error": err.Error()})
			return
		}
		cred := lockCred{ID: base64.RawURLEncoding.EncodeToString(ad.CredID), Alg: "ES256",
			Pub: base64.RawURLEncoding.EncodeToString(ad.COSEKey), Label: strings.TrimSpace(in.Label),
			Added: time.Now().Format("2006-01-02")}
		if cred.Label == "" {
			cred.Label = "This PC"
		}
		kept := []lockCred{}
		for _, c := range lf.Bio {
			if c.ID != cred.ID {
				kept = append(kept, c)
			}
		}
		lf.Bio = append(kept, cred)
		lf.RP = rp
		lf.Enabled = true
		lockNote(&lf, "Face ID / fingerprint added")
		if err := saveLockFile(lf); err != nil {
			lockJSON(w, 500, map[string]interface{}{"ok": false, "error": "Could not be saved."})
			return
		}
		lockJSON(w, 200, map[string]interface{}{"ok": true, "enabled": true, "id": cred.ID, "label": cred.Label})
		return
	}
	// assert
	if cd.Type != "webauthn.get" {
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "That is not an unlock answer."})
		return
	}
	c, ok := lockTakeChallenge(cd.Challenge, "assert")
	if !ok {
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "That answer is old. Try again."})
		return
	}
	if ra := lockRetryAfter(lf); ra > 0 {
		lockJSON(w, 423, map[string]interface{}{"ok": false, "locked": true, "retry_after": ra,
			"error": "Too many wrong tries. Try again in " + itoa((ra+59)/60) + " minute" + lockPlural((ra+59)/60) + "."})
		return
	}
	var cred lockCred
	for _, x := range lf.Bio {
		if x.ID == c.credID || x.ID == in.ID {
			cred = x
			break
		}
	}
	if cred.ID == "" {
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "That credential is not registered."})
		return
	}
	coseRaw, err := lockB64Any(cred.Pub)
	if err != nil {
		lockJSON(w, 500, map[string]interface{}{"ok": false, "error": "The stored key could not be read."})
		return
	}
	pub, err := coseECDSA(coseRaw)
	if err != nil {
		lockJSON(w, 500, map[string]interface{}{"ok": false, "error": err.Error()})
		return
	}
	adRaw, err := lockB64Any(in.AuthData)
	if err != nil {
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "authData could not be read."})
		return
	}
	ad, err := parseAuthData(adRaw)
	if err != nil {
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": err.Error()})
		return
	}
	sig, err := lockB64Any(in.Signature)
	if err != nil {
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "signature could not be read."})
		return
	}
	if err := lockVerifyAssertion(pub, rp, ad, sha256Sum(cdRaw), sig); err != nil {
		lockWrong(&lf)
		_ = saveLockFile(lf)
		lockJSON(w, 401, map[string]interface{}{"ok": false, "error": err.Error(), "attempts_left": lockAttemptsLeft(lf)})
		return
	}
	lf.Fail = 0
	lf.Until = ""
	_ = saveLockFile(lf)
	tok, until := lockIssue()
	if lockIsPC(r) {
		lockCookieSet(w, tok)
	}
	lockJSON(w, 200, map[string]interface{}{"ok": true, "unlocked": true, "token": tok,
		"expires": until.Format(time.RFC3339)})
}
