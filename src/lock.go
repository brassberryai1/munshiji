package main

// 1.432: card F, piece 1 - app lock. Owner ka jawab: "Mobile pin pattern face id
// fingerprint". Isliye phone jaisa lock: 4-6 ank ka PIN, pattern, aur (1.433 me)
// Face ID / fingerprint. PIN aur pattern salt + PBKDF2 hash ke saath privateDir()
// me padte hain, plain kabhi nahi. 5 galat koshishon par 5 minute ka lock.
//
// Sabse zaroori baat: ye lock sirf screen par nahi, server par lagta hai. Lock
// on hone par /api/* ka har raasta 423 deta hai (sirf /api/lock/* chhod kar),
// isliye URL badal kar data nikalna kaam nahi karta.

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	lockIter      = 120000 // PBKDF2-SHA256, ek baar ~40ms
	lockMaxFail   = 5
	lockPenalty   = 5 * time.Minute
	lockSessionID = 12 * time.Hour
	lockCookie    = "mj_lock"
	lockHeader    = "X-Munji-Lock"
)

type lockMethod struct {
	Alg  string `json:"alg"`
	Iter int    `json:"iter"`
	Salt string `json:"salt"`
	Hash string `json:"hash"`
}

type lockCred struct {
	ID    string `json:"id"`
	Alg   string `json:"alg"`
	Pub   string `json:"pub"`
	Label string `json:"label"`
	Added string `json:"added"`
}

type lockFile struct {
	Enabled bool        `json:"enabled"`
	PIN     *lockMethod `json:"pin,omitempty"`
	Pattern *lockMethod `json:"pattern,omitempty"`
	Bio     []lockCred  `json:"bio,omitempty"`
	Fail    int         `json:"fail"`
	Until   string      `json:"until,omitempty"`
	RP      string      `json:"rp,omitempty"`
	Updated string      `json:"updated,omitempty"`
	Log     []string    `json:"log,omitempty"`
}

func lockFilePath() string {
	d := privateDir()
	if d == "" {
		return ""
	}
	return filepath.Join(d, "lock.json")
}

func loadLockFile() lockFile {
	var lf lockFile
	p := lockFilePath()
	if p == "" {
		return lf
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return lf
	}
	if json.Unmarshal(b, &lf) != nil {
		// file kharab hai: kho kar data nahi dena, bas khaali lock maano.
		return lockFile{}
	}
	return lf
}

func saveLockFile(lf lockFile) error {
	p := lockFilePath()
	if p == "" {
		return os.ErrNotExist
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	lf.Updated = time.Now().Format(time.RFC3339)
	b, err := json.MarshalIndent(lf, "", " ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func lockNote(lf *lockFile, s string) {
	lf.Log = append(lf.Log, time.Now().Format("2006-01-02 15:04")+" "+s)
	if len(lf.Log) > 40 {
		lf.Log = lf.Log[len(lf.Log)-40:]
	}
}

// ---------- hashing ----------

func lockHash(secret string) (*lockMethod, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	key, err := pbkdf2.Key(sha256.New, secret, salt, lockIter, 32)
	if err != nil {
		return nil, err
	}
	return &lockMethod{Alg: "pbkdf2-sha256", Iter: lockIter,
		Salt: base64.StdEncoding.EncodeToString(salt),
		Hash: base64.StdEncoding.EncodeToString(key)}, nil
}

func lockVerify(m *lockMethod, secret string) bool {
	if m == nil || secret == "" || m.Hash == "" {
		return false
	}
	salt, err := base64.StdEncoding.DecodeString(m.Salt)
	if err != nil {
		return false
	}
	want, err := base64.StdEncoding.DecodeString(m.Hash)
	if err != nil {
		return false
	}
	iter := m.Iter
	if iter <= 0 {
		iter = lockIter
	}
	got, err := pbkdf2.Key(sha256.New, secret, salt, iter, len(want))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}

// normPIN: 4 se 6 ank. Beech ke space hata dete hain, baaki kuch nahi.
func normPIN(s string) (string, string) {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, " ", "")
	if s == "" {
		return "", "Type a PIN first."
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return "", "The PIN is 4 to 6 digits, nothing else."
		}
	}
	if len(s) < 4 {
		return "", "The PIN needs at least 4 digits."
	}
	if len(s) > 6 {
		return "", "The PIN can be at most 6 digits."
	}
	return s, ""
}

// normPattern: 3x3 grid ke dots 1..9 ke number, jis kram me chhue gaye.
// Kam se kam 4 dot, ek hi dot do baar nahi.
func normPattern(s string) (string, string) {
	s = strings.TrimSpace(s)
	var b strings.Builder
	seen := map[rune]bool{}
	for _, c := range s {
		if c < '1' || c > '9' {
			continue
		}
		if seen[c] {
			return "", "The pattern touches the same dot twice. Draw it again."
		}
		seen[c] = true
		b.WriteRune(c)
	}
	out := b.String()
	if len(out) < 4 {
		return "", "Join at least 4 dots."
	}
	return out, ""
}

// ---------- session (memory only: app band hone par dobara lock) ----------

var lockSess = struct {
	mu    sync.Mutex
	hash  string
	until time.Time
}{}

func lockIssue() (string, time.Time) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", time.Time{}
	}
	tok := hex.EncodeToString(b)
	sum := sha256.Sum256([]byte(tok))
	until := time.Now().Add(lockSessionID)
	lockSess.mu.Lock()
	lockSess.hash = hex.EncodeToString(sum[:])
	lockSess.until = until
	lockSess.mu.Unlock()
	return tok, until
}

func lockClear() {
	lockSess.mu.Lock()
	lockSess.hash = ""
	lockSess.until = time.Time{}
	lockSess.mu.Unlock()
}

func lockTokenOf(r *http.Request) string {
	if t := strings.TrimSpace(r.Header.Get(lockHeader)); t != "" {
		return t
	}
	if t := strings.TrimSpace(r.URL.Query().Get("k")); t != "" {
		return t
	}
	if c, err := r.Cookie(lockCookie); err == nil {
		return strings.TrimSpace(c.Value)
	}
	return ""
}

func lockTokenOK(r *http.Request) bool {
	t := lockTokenOf(r)
	if t == "" {
		return false
	}
	sum := sha256.Sum256([]byte(t))
	lockSess.mu.Lock()
	h, until := lockSess.hash, lockSess.until
	lockSess.mu.Unlock()
	if h == "" || !time.Now().Before(until) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(h), []byte(hex.EncodeToString(sum[:]))) == 1
}

// ---------- galat koshish aur penalty ----------

func lockRetryAfter(lf lockFile) int {
	if lf.Until == "" {
		return 0
	}
	t, err := time.Parse(time.RFC3339, lf.Until)
	if err != nil {
		return 0
	}
	if d := time.Until(t); d > 0 {
		return int(d.Round(time.Second) / time.Second)
	}
	return 0
}

func lockAttemptsLeft(lf lockFile) int {
	if lf.Fail < 0 {
		return lockMaxFail
	}
	n := lockMaxFail - lf.Fail
	if n < 0 {
		return 0
	}
	return n
}

// lockWrong: ek galat koshish darj karo. 5 par 5 minute ka lock.
func lockWrong(lf *lockFile) {
	lf.Fail++
	if lf.Fail >= lockMaxFail {
		lf.Fail = 0
		lf.Until = time.Now().Add(lockPenalty).Format(time.RFC3339)
		lockNote(lf, "5 galat koshish - 5 minute ke liye band")
	}
}

// ---------- helpers ----------

func lockIsPC(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func lockCORS(w http.ResponseWriter, r *http.Request) {
	setCORS(w, r)
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, "+lockHeader)
}

func lockJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func lockCookieSet(w http.ResponseWriter, tok string) {
	http.SetCookie(w, &http.Cookie{Name: lockCookie, Value: tok, Path: "/",
		HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: int(lockSessionID / time.Second)})
}

// ---------- gate ----------

// lockGate: lock on hai aur session nahi khula, to /api/* band. Page aur
// lock ke apne raaste khule rehte hain, warna lock screen dikh hi na sake.
func lockGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lf := loadLockFile()
		if !lf.Enabled {
			next.ServeHTTP(w, r)
			return
		}
		p := r.URL.Path
		/* 1.434: lock screen ko roles ki list aur role sign-in chahiye - ye do
		   raaste bina session khule rehte hain (roleGate phir permissions dekhta hai). */
		if strings.HasPrefix(p, "/api/lock/") || strings.HasPrefix(p, "/api/roles/state") ||
			strings.HasPrefix(p, "/api/roles/signin") || !strings.HasPrefix(p, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		/* 1.434: staff role ka apna session bhi darwaza kholta hai - par uske
		   permissions roleGate lagata hai, jo iske baad chalta hai. */
		if lockTokenOK(r) || roleTokenOK(r) {
			next.ServeHTTP(w, r)
			return
		}
		lockCORS(w, r)
		lockJSON(w, 423, map[string]interface{}{"ok": false, "locked": true,
			"error": "Munimji is locked. Unlock it first."})
	})
}

// ---------- handlers ----------

func lockStateHandler(w http.ResponseWriter, r *http.Request) {
	lockCORS(w, r)
	if r.Method == "OPTIONS" {
		w.WriteHeader(204)
		return
	}
	lf := loadLockFile()
	bio := []map[string]string{}
	for _, c := range lf.Bio {
		bio = append(bio, map[string]string{"id": c.ID, "label": c.Label, "added": c.Added})
	}
	lockJSON(w, 200, map[string]interface{}{
		"ok": true, "enabled": lf.Enabled,
		"has_pin": lf.PIN != nil, "has_pattern": lf.Pattern != nil, "has_bio": len(lf.Bio) > 0,
		"bio": bio, "unlocked": lockTokenOK(r) || roleTokenOK(r), "on_pc": lockIsPC(r),
		"retry_after": lockRetryAfter(lf), "attempts_left": lockAttemptsLeft(lf),
		"tries": lockMaxFail, "penalty_minutes": int(lockPenalty / time.Minute),
		"session_hours": int(lockSessionID / time.Hour),
	})
}

func lockUnlockHandler(w http.ResponseWriter, r *http.Request) {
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
		Kind   string `json:"kind"`
		Secret string `json:"secret"`
		ID     string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "The request could not be read."})
		return
	}
	lf := loadLockFile()
	if !lf.Enabled {
		lockJSON(w, 200, map[string]interface{}{"ok": true, "unlocked": true, "token": ""})
		return
	}
	if ra := lockRetryAfter(lf); ra > 0 {
		mins := (ra + 59) / 60
		lockJSON(w, 423, map[string]interface{}{"ok": false, "locked": true, "retry_after": ra,
			"error": "Too many wrong tries. Try again in " + itoa(mins) + " minute" + lockPlural(mins) + "."})
		return
	}
	ok := false
	switch in.Kind {
	case "pin":
		s, msg := normPIN(in.Secret)
		if msg != "" {
			lockJSON(w, 400, map[string]interface{}{"ok": false, "error": msg})
			return
		}
		ok = lockVerify(lf.PIN, s)
	case "pattern":
		s, msg := normPattern(in.Secret)
		if msg != "" {
			lockJSON(w, 400, map[string]interface{}{"ok": false, "error": msg})
			return
		}
		ok = lockVerify(lf.Pattern, s)
	case "bio":
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "Face ID / fingerprint is not set up on this PC yet."})
		return
	default:
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "Say how you want to unlock: pin or pattern."})
		return
	}
	if !ok {
		lockWrong(&lf)
		_ = saveLockFile(lf)
		left := lockAttemptsLeft(lf)
		if ra := lockRetryAfter(lf); ra > 0 {
			mins := (ra + 59) / 60
			lockJSON(w, 423, map[string]interface{}{"ok": false, "locked": true, "retry_after": ra,
				"error": "Wrong. Locked for " + itoa(mins) + " minute" + lockPlural(mins) + "."})
			return
		}
		lockJSON(w, 401, map[string]interface{}{"ok": false, "error": "Wrong. " + itoa(left) + " tr" + plural2(left, "y", "ies") + " left.", "attempts_left": left})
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

// lockSetupHandler: PIN ya pattern set karna. Sirf PC se, aur agar lock pehle se
// on hai to pehle khula hona chahiye.
func lockSetupHandler(w http.ResponseWriter, r *http.Request) {
	lockCORS(w, r)
	if r.Method == "OPTIONS" {
		w.WriteHeader(204)
		return
	}
	if r.Method != "POST" {
		lockJSON(w, 405, map[string]interface{}{"ok": false, "error": "POST only."})
		return
	}
	if !lockIsPC(r) {
		lockJSON(w, 403, map[string]interface{}{"ok": false, "error": "The app lock is set on the PC. Open Munimji on the PC for this."})
		return
	}
	lf := loadLockFile()
	if lf.Enabled && !lockTokenOK(r) {
		lockJSON(w, 403, map[string]interface{}{"ok": false, "error": "Unlock Munimji on the PC first."})
		return
	}
	var in struct {
		Kind   string `json:"kind"`
		Secret string `json:"secret"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "The request could not be read."})
		return
	}
	var s, msg string
	switch in.Kind {
	case "pin":
		s, msg = normPIN(in.Secret)
	case "pattern":
		s, msg = normPattern(in.Secret)
	default:
		msg = "Choose pin or pattern."
	}
	if msg != "" {
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": msg})
		return
	}
	m, err := lockHash(s)
	if err != nil {
		lockJSON(w, 500, map[string]interface{}{"ok": false, "error": "The lock could not be saved."})
		return
	}
	if in.Kind == "pin" {
		lf.PIN = m
		lockNote(&lf, "PIN set")
	} else {
		lf.Pattern = m
		lockNote(&lf, "pattern set")
	}
	lf.Enabled = true
	lf.Fail = 0
	lf.Until = ""
	if err := saveLockFile(lf); err != nil {
		lockJSON(w, 500, map[string]interface{}{"ok": false, "error": "The lock could not be saved."})
		return
	}
	/* 1.434: jo abhi PC par baitha hai wahi lock laga raha hai - use apne hi
	   lock se bahar nahi karna. Isliye setup apne aap ek session de deta hai. */
	tok, until := lockIssue()
	if lockIsPC(r) {
		lockCookieSet(w, tok)
	}
	lockJSON(w, 200, map[string]interface{}{"ok": true, "enabled": true, "token": tok, "expires": until.Format(time.RFC3339)})
}

// lockRemoveHandler: ek tareeka hatao (pin / pattern / bio), ya poora lock band.
func lockRemoveHandler(w http.ResponseWriter, r *http.Request) {
	lockCORS(w, r)
	if r.Method == "OPTIONS" {
		w.WriteHeader(204)
		return
	}
	if r.Method != "POST" {
		lockJSON(w, 405, map[string]interface{}{"ok": false, "error": "POST only."})
		return
	}
	if !lockIsPC(r) {
		lockJSON(w, 403, map[string]interface{}{"ok": false, "error": "The app lock is changed on the PC. Open Munimji on the PC for this."})
		return
	}
	lf := loadLockFile()
	if lf.Enabled && !lockTokenOK(r) {
		lockJSON(w, 403, map[string]interface{}{"ok": false, "error": "Unlock Munimji on the PC first."})
		return
	}
	var in struct {
		Kind string `json:"kind"`
		ID   string `json:"id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	switch in.Kind {
	case "pin":
		lf.PIN = nil
		lockNote(&lf, "PIN removed")
	case "pattern":
		lf.Pattern = nil
		lockNote(&lf, "pattern removed")
	case "bio":
		kept := []lockCred{}
		for _, c := range lf.Bio {
			if c.ID != in.ID {
				kept = append(kept, c)
			}
		}
		lf.Bio = kept
		lockNote(&lf, "biometric unlock removed")
	case "all":
		lf.PIN = nil
		lf.Pattern = nil
		lf.Bio = nil
		lockNote(&lf, "app lock turned off")
	default:
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "Say what to remove: pin, pattern, bio or all."})
		return
	}
	if lf.PIN == nil && lf.Pattern == nil && len(lf.Bio) == 0 {
		lf.Enabled = false
	}
	if err := saveLockFile(lf); err != nil {
		lockJSON(w, 500, map[string]interface{}{"ok": false, "error": "The change could not be saved."})
		return
	}
	lockJSON(w, 200, map[string]interface{}{"ok": true, "enabled": lf.Enabled,
		"has_pin": lf.PIN != nil, "has_pattern": lf.Pattern != nil, "has_bio": len(lf.Bio) > 0})
}

// lockNowHandler: abhi lock karo (screen par "Lock" button).
func lockNowHandler(w http.ResponseWriter, r *http.Request) {
	lockCORS(w, r)
	if r.Method == "OPTIONS" {
		w.WriteHeader(204)
		return
	}
	lockClear()
	http.SetCookie(w, &http.Cookie{Name: lockCookie, Value: "", Path: "/", MaxAge: -1})
	lockJSON(w, 200, map[string]interface{}{"ok": true, "locked": true})
}

// lockResetHandler: PIN bhool gaye - PC par reset. Ye PC ka maalik hai, isliye
// yahan PIN ke bina bhi khulta hai; phone se kabhi nahi. Har reset file me
// likha jaata hai, taaki baad me pata rahe.
func lockResetHandler(w http.ResponseWriter, r *http.Request) {
	lockCORS(w, r)
	if r.Method == "OPTIONS" {
		w.WriteHeader(204)
		return
	}
	if r.Method != "POST" {
		lockJSON(w, 405, map[string]interface{}{"ok": false, "error": "POST only."})
		return
	}
	if !lockIsPC(r) {
		lockJSON(w, 403, map[string]interface{}{"ok": false, "error": "Only the PC can reset the lock. Ask the owner to do it on the PC."})
		return
	}
	lf := loadLockFile()
	lf.PIN = nil
	lf.Pattern = nil
	lf.Bio = nil
	lf.Enabled = false
	lf.Fail = 0
	lf.Until = ""
	lockNote(&lf, "lock reset on the PC (PIN forgotten)")
	if err := saveLockFile(lf); err != nil {
		lockJSON(w, 500, map[string]interface{}{"ok": false, "error": "The reset could not be saved."})
		return
	}
	lockClear()
	lockJSON(w, 200, map[string]interface{}{"ok": true, "enabled": false,
		"message": "The lock is off now. Set a new PIN or pattern in Settings."})
}

// lockPlural: "minute" + s. Package me plural() pehle se hai par wo "is/are"
// deta hai, isliye yahan apna chhota sa helper.
func lockPlural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
