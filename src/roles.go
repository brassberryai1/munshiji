package main

// 1.434: card F, piece 2 - staff roles. Owner / Accountant / Salesman / CA.
//
// Owner = jo app lock kholta hai (lock.go). Baaki log roles.json me hote hain:
// apna 4-6 ank PIN (wahi PBKDF2), permissions (canViewPnL, canViewBank,
// canApproveQueue, parties[]) aur ek chhota session (4 ghante).
//
// Permission screen par chhupane se nahi, server par lagti hai: roleGate har
// /api raaste ko permission se jodta hai, isliye URL badal kar P&L kholna kaam
// nahi karta.

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const roleSessionLife = 4 * time.Hour

type rolePerms struct {
	ViewPnL      bool     `json:"canViewPnL"`
	ViewBank     bool     `json:"canViewBank"`
	ApproveQueue bool     `json:"canApproveQueue"`
	Parties      []string `json:"parties"`
}

type roleRec struct {
	ID    string      `json:"id"`
	Name  string      `json:"name"`
	Kind  string      `json:"kind"`
	PIN   *lockMethod `json:"pin,omitempty"`
	Perms rolePerms   `json:"perms"`
	Added string      `json:"added,omitempty"`
}

type rolesFile struct {
	Roles []roleRec `json:"roles"`
}

type roleSess struct {
	role  string
	until time.Time
}

var roleSessions = struct {
	mu sync.Mutex
	m  map[string]roleSess
}{m: map[string]roleSess{}}

func rolesPath() string {
	d := privateDir()
	if d == "" {
		return ""
	}
	return filepath.Join(d, "roles.json")
}

func loadRoles() rolesFile {
	var rf rolesFile
	p := rolesPath()
	if p == "" {
		return rf
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return rf
	}
	if json.Unmarshal(b, &rf) != nil {
		return rolesFile{}
	}
	return rf
}

func saveRoles(rf rolesFile) error {
	p := rolesPath()
	if p == "" {
		return os.ErrNotExist
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(rf, "", " ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func roleByID(rf rolesFile, id string) (roleRec, int) {
	for i, r := range rf.Roles {
		if r.ID == id {
			return r, i
		}
	}
	return roleRec{}, -1
}

func roleKindOK(k string) bool {
	switch strings.ToLower(strings.TrimSpace(k)) {
	case "accountant", "salesman", "ca", "owner":
		return true
	}
	return false
}

// ---------- role tokens ----------

func roleIssue(roleID string) (string, time.Time) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", time.Time{}
	}
	tok := hex.EncodeToString(b)
	sum := sha256.Sum256([]byte(tok))
	until := time.Now().Add(roleSessionLife)
	roleSessions.mu.Lock()
	roleSessions.m[hex.EncodeToString(sum[:])] = roleSess{role: roleID, until: until}
	for k, v := range roleSessions.m {
		if time.Now().After(v.until) {
			delete(roleSessions.m, k)
		}
	}
	roleSessions.mu.Unlock()
	return tok, until
}

func roleTokenOf(r *http.Request) string {
	if t := strings.TrimSpace(r.Header.Get("X-Munji-Role")); t != "" {
		return t
	}
	if t := strings.TrimSpace(r.URL.Query().Get("role")); t != "" {
		return t
	}
	if c, err := r.Cookie("mj_role"); err == nil {
		return strings.TrimSpace(c.Value)
	}
	return ""
}

// roleOf: is request ke saath koi role token hai? (khaali = owner ka session)
func roleOf(r *http.Request) (roleRec, bool) {
	t := roleTokenOf(r)
	if t == "" {
		return roleRec{}, false
	}
	sum := sha256.Sum256([]byte(t))
	roleSessions.mu.Lock()
	ses, ok := roleSessions.m[hex.EncodeToString(sum[:])]
	roleSessions.mu.Unlock()
	if !ok || !time.Now().Before(ses.until) {
		return roleRec{}, false
	}
	rf := loadRoles()
	rec, _ := roleByID(rf, ses.role)
	if rec.ID == "" {
		return roleRec{}, false
	}
	return rec, true
}

func roleTokenOK(r *http.Request) bool {
	_, ok := roleOf(r)
	return ok
}

func roleClearAll() {
	roleSessions.mu.Lock()
	roleSessions.m = map[string]roleSess{}
	roleSessions.mu.Unlock()
}

// ---------- gate ----------

type roleRule struct {
	prefix string
	perm   string // pnl | bank | queue
}

// rolePathRules: kaun sa raasta kis permission ke peeche hai. Sirf wahi raaste
// jinme poora hisaab ya paisa hai; baaki owner ke session par khule rehte hain.
var rolePathRules = []roleRule{
	{"/api/dashboard", "pnl"}, {"/api/tb", "pnl"}, {"/api/insights", "pnl"},
	{"/api/broker-report", "pnl"}, {"/api/balance/tdl", "pnl"}, {"/api/ledger-range", "pnl"},
	{"/api/bank/", "bank"}, {"/api/bankmarks", "bank"}, {"/api/scan/statement", "bank"},
	{"/api/scan/last", "bank"}, {"/api/scan/match", "bank"},
	{"/api/queue", "queue"}, {"/api/pending", "queue"}, {"/api/write/", "queue"},
	{"/api/phone/inbox", "queue"}, {"/api/scan/accept", "queue"}, {"/api/scan/write", "queue"},
}

func roleAllows(rec roleRec, perm string) bool {
	switch perm {
	case "pnl":
		return rec.Perms.ViewPnL
	case "bank":
		return rec.Perms.ViewBank
	case "queue":
		return rec.Perms.ApproveQueue
	}
	return false
}

// roleGate: role token ho to uske permissions; owner (koi role token nahi) ke
// liye kuch nahi badalta.
func roleGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec, isRole := roleOf(r)
		if !isRole {
			next.ServeHTTP(w, r)
			return
		}
		p := r.URL.Path
		// role apna sign-in aur state hamesha padh sakta hai
		if strings.HasPrefix(p, "/api/lock/") || strings.HasPrefix(p, "/api/roles/state") {
			next.ServeHTTP(w, r)
			return
		}
		/* 1.434: poora book ek hi jawab me (phone ka data, snapshot) role
		   session ko abhi nahi - usme P&L, bank aur har party ek saath aati hai.
		   Filter kiya hua payload piece 3 me aayega; tab tak saaf mana. */
		if p == "/api/phone/data" || p == "/api/snapshot" || strings.HasPrefix(p, "/api/export") {
			lockCORS(w, r)
			lockJSON(w, 403, map[string]interface{}{"ok": false, "forbidden": true,
				"error": "The whole book is not open to " + roleLabel(rec) + ". Sign in as the owner for that."})
			return
		}
		for _, rule := range rolePathRules {
			if strings.HasPrefix(p, rule.prefix) {
				if !roleAllows(rec, rule.perm) {
					lockCORS(w, r)
					lockJSON(w, 403, map[string]interface{}{"ok": false, "forbidden": true,
						"error": "This is not open to " + roleLabel(rec) + ". Ask the owner to change the staff permissions."})
					return
				}
				break
			}
		}
		next.ServeHTTP(w, r)
	})
}

func roleLabel(rec roleRec) string {
	if rec.Name != "" {
		return rec.Name
	}
	return "this role"
}

// rolePartyAllowed: parties[] khaali ho to sab (jaisa owner ne choda), warna
// sirf wahi naam. Naam compare case aur extra space ignore karke.
func rolePartyAllowed(rec roleRec, party string) bool {
	if len(rec.Perms.Parties) == 0 {
		return true
	}
	want := strings.ToLower(strings.Join(strings.Fields(party), " "))
	for _, p := range rec.Perms.Parties {
		if strings.ToLower(strings.Join(strings.Fields(p), " ")) == want {
			return true
		}
	}
	return false
}

// ---------- handlers ----------

// roleOwnerOnly: roles badalna sirf PC se aur sirf owner (role token nahi).
func roleOwnerOnly(w http.ResponseWriter, r *http.Request) bool {
	if !lockIsPC(r) {
		lockJSON(w, 403, map[string]interface{}{"ok": false, "error": "Staff roles are set on the PC. Open Munimji on the PC for this."})
		return false
	}
	if _, isRole := roleOf(r); isRole {
		lockJSON(w, 403, map[string]interface{}{"ok": false, "error": "Only the owner can change staff roles."})
		return false
	}
	if lf := loadLockFile(); lf.Enabled && !lockTokenOK(r) {
		lockJSON(w, 403, map[string]interface{}{"ok": false, "error": "Unlock Munimji on the PC first."})
		return false
	}
	return true
}

func roleListHandler(w http.ResponseWriter, r *http.Request) {
	lockCORS(w, r)
	if r.Method == "OPTIONS" {
		w.WriteHeader(204)
		return
	}
	rf := loadRoles()
	out := []map[string]interface{}{}
	for _, x := range rf.Roles {
		out = append(out, map[string]interface{}{"id": x.ID, "name": x.Name, "kind": x.Kind,
			"has_pin": x.PIN != nil, "perms": x.Perms, "added": x.Added})
	}
	lockJSON(w, 200, map[string]interface{}{"ok": true, "roles": out, "owner": true})
}

func roleAddHandler(w http.ResponseWriter, r *http.Request) {
	lockCORS(w, r)
	if r.Method == "OPTIONS" {
		w.WriteHeader(204)
		return
	}
	if r.Method != "POST" {
		lockJSON(w, 405, map[string]interface{}{"ok": false, "error": "POST only."})
		return
	}
	if !roleOwnerOnly(w, r) {
		return
	}
	var in struct {
		Name  string    `json:"name"`
		Kind  string    `json:"kind"`
		PIN   string    `json:"pin"`
		Perms rolePerms `json:"perms"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "The request could not be read."})
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "Give the person a name first."})
		return
	}
	if !roleKindOK(in.Kind) {
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "Choose accountant, salesman or CA."})
		return
	}
	rf := loadRoles()
	for _, x := range rf.Roles {
		if strings.EqualFold(x.Name, in.Name) {
			lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "There is already a " + x.Name + "."})
			return
		}
	}
	var pin *lockMethod
	if strings.TrimSpace(in.PIN) != "" {
		s, msg := normPIN(in.PIN)
		if msg != "" {
			lockJSON(w, 400, map[string]interface{}{"ok": false, "error": msg})
			return
		}
		m, err := lockHash(s)
		if err != nil {
			lockJSON(w, 500, map[string]interface{}{"ok": false, "error": "The PIN could not be saved."})
			return
		}
		pin = m
	}
	id := strings.ToLower(strings.ReplaceAll(in.Name, " ", "-")) + "-" + itoa(len(rf.Roles)+1)
	rec := roleRec{ID: id, Name: in.Name, Kind: strings.ToLower(in.Kind), PIN: pin, Perms: in.Perms,
		Added: time.Now().Format("2006-01-02")}
	if rec.Perms.Parties == nil {
		rec.Perms.Parties = []string{}
	}
	rf.Roles = append(rf.Roles, rec)
	if err := saveRoles(rf); err != nil {
		lockJSON(w, 500, map[string]interface{}{"ok": false, "error": "The staff list could not be saved."})
		return
	}
	lockJSON(w, 200, map[string]interface{}{"ok": true, "id": rec.ID})
}

func roleRemoveHandler(w http.ResponseWriter, r *http.Request) {
	lockCORS(w, r)
	if r.Method == "OPTIONS" {
		w.WriteHeader(204)
		return
	}
	if !roleOwnerOnly(w, r) {
		return
	}
	var in struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	rf := loadRoles()
	_, i := roleByID(rf, in.ID)
	if i < 0 {
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "That person is not in the staff list."})
		return
	}
	rf.Roles = append(rf.Roles[:i], rf.Roles[i+1:]...)
	if err := saveRoles(rf); err != nil {
		lockJSON(w, 500, map[string]interface{}{"ok": false, "error": "The staff list could not be saved."})
		return
	}
	roleClearAll()
	lockJSON(w, 200, map[string]interface{}{"ok": true})
}

func rolePermsHandler(w http.ResponseWriter, r *http.Request) {
	lockCORS(w, r)
	if r.Method == "OPTIONS" {
		w.WriteHeader(204)
		return
	}
	if !roleOwnerOnly(w, r) {
		return
	}
	var in struct {
		ID    string     `json:"id"`
		PIN   string     `json:"pin"`
		Perms *rolePerms `json:"perms"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "The request could not be read."})
		return
	}
	rf := loadRoles()
	rec, i := roleByID(rf, in.ID)
	if i < 0 {
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "That person is not in the staff list."})
		return
	}
	if strings.TrimSpace(in.PIN) != "" {
		s, msg := normPIN(in.PIN)
		if msg != "" {
			lockJSON(w, 400, map[string]interface{}{"ok": false, "error": msg})
			return
		}
		m, err := lockHash(s)
		if err != nil {
			lockJSON(w, 500, map[string]interface{}{"ok": false, "error": "The PIN could not be saved."})
			return
		}
		rec.PIN = m
	}
	if in.Perms != nil {
		rec.Perms = *in.Perms
		if rec.Perms.Parties == nil {
			rec.Perms.Parties = []string{}
		}
	}
	rf.Roles[i] = rec
	if err := saveRoles(rf); err != nil {
		lockJSON(w, 500, map[string]interface{}{"ok": false, "error": "The staff list could not be saved."})
		return
	}
	lockJSON(w, 200, map[string]interface{}{"ok": true})
}

// roleStateHandler: lock screen ke liye - kaun kaun hai (naam aur kind bas).
func roleStateHandler(w http.ResponseWriter, r *http.Request) {
	lockCORS(w, r)
	if r.Method == "OPTIONS" {
		w.WriteHeader(204)
		return
	}
	rf := loadRoles()
	out := []map[string]interface{}{}
	for _, x := range rf.Roles {
		if x.PIN == nil {
			continue
		}
		out = append(out, map[string]interface{}{"id": x.ID, "name": x.Name, "kind": x.Kind})
	}
	me := map[string]interface{}{}
	if rec, ok := roleOf(r); ok {
		me = map[string]interface{}{"id": rec.ID, "name": rec.Name, "kind": rec.Kind, "perms": rec.Perms}
	}
	lockJSON(w, 200, map[string]interface{}{"ok": true, "roles": out, "me": me})
}

// roleSigninHandler: role ke PIN se andar. Lock token ki jagah role token
// milta hai - wahi lockGate kholta hai, par permissions chhoti rehti hain.
func roleSigninHandler(w http.ResponseWriter, r *http.Request) {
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
		ID  string `json:"id"`
		PIN string `json:"pin"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "The request could not be read."})
		return
	}
	lf := loadLockFile()
	if ra := lockRetryAfter(lf); ra > 0 {
		lockJSON(w, 423, map[string]interface{}{"ok": false, "locked": true, "retry_after": ra,
			"error": "Too many wrong tries. Try again in " + itoa((ra+59)/60) + " minute" + lockPlural((ra+59)/60) + "."})
		return
	}
	rf := loadRoles()
	rec, _ := roleByID(rf, in.ID)
	if rec.ID == "" || rec.PIN == nil {
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": "That person is not in the staff list."})
		return
	}
	s, msg := normPIN(in.PIN)
	if msg != "" {
		lockJSON(w, 400, map[string]interface{}{"ok": false, "error": msg})
		return
	}
	if !lockVerify(rec.PIN, s) {
		lockWrong(&lf)
		_ = saveLockFile(lf)
		left := lockAttemptsLeft(lf)
		if ra := lockRetryAfter(lf); ra > 0 {
			lockJSON(w, 423, map[string]interface{}{"ok": false, "locked": true, "retry_after": ra,
				"error": "Wrong. Locked for " + itoa((ra+59)/60) + " minute" + lockPlural((ra+59)/60) + "."})
			return
		}
		lockJSON(w, 401, map[string]interface{}{"ok": false, "error": "Wrong. " + itoa(left) + " tr" + plural2(left, "y", "ies") + " left.", "attempts_left": left})
		return
	}
	lf.Fail = 0
	lf.Until = ""
	_ = saveLockFile(lf)
	tok, until := roleIssue(rec.ID)
	if lockIsPC(r) {
		http.SetCookie(w, &http.Cookie{Name: "mj_role", Value: tok, Path: "/",
			HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: int(roleSessionLife / time.Second)})
	}
	lockJSON(w, 200, map[string]interface{}{"ok": true, "token": tok, "expires": until.Format(time.RFC3339),
		"role": map[string]interface{}{"id": rec.ID, "name": rec.Name, "kind": rec.Kind, "perms": rec.Perms}})
}

// roleSignoutHandler: role ka session khatam.
func roleSignoutHandler(w http.ResponseWriter, r *http.Request) {
	lockCORS(w, r)
	if r.Method == "OPTIONS" {
		w.WriteHeader(204)
		return
	}
	roleClearAll()
	http.SetCookie(w, &http.Cookie{Name: "mj_role", Value: "", Path: "/", MaxAge: -1})
	lockJSON(w, 200, map[string]interface{}{"ok": true})
}
