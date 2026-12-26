package main

// 1.434: staff roles (card F, piece 2). Yahan asli sawaal ye hai ki permission
// server par lagti hai ya nahi: Salesman ka role token /api/dashboard par 403
// khata hai, bhale hi URL haath se likha jaaye. Owner (koi role token nahi) par
// kuch nahi badalta.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func rolePost(t *testing.T, h http.HandlerFunc, body interface{}, remote, tok string) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(body)
	r := httptest.NewRequest("POST", "/api/roles/x", bytes.NewReader(b))
	r.RemoteAddr = remote
	if tok != "" {
		r.Header.Set("X-Munji-Role", tok)
	}
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func roleAdd(t *testing.T, name, kind, pin string, perms rolePerms) string {
	t.Helper()
	w := rolePost(t, roleAddHandler, map[string]interface{}{"name": name, "kind": kind, "pin": pin, "perms": perms}, "127.0.0.1:5000", "")
	if w.Code != 200 {
		t.Fatalf("adding %s failed: %d %s", name, w.Code, w.Body.String())
	}
	id, _ := lockBody(t, w)["id"].(string)
	return id
}

func roleSignin(t *testing.T, id, pin string) (string, *httptest.ResponseRecorder) {
	t.Helper()
	w := rolePost(t, roleSigninHandler, map[string]string{"id": id, "pin": pin}, "127.0.0.1:5000", "")
	tok := ""
	if w.Code == 200 {
		tok, _ = lockBody(t, w)["token"].(string)
	}
	return tok, w
}

func TestRolesGateTheMoneyScreens(t *testing.T) {
	lockTestSetup(t)
	roleClearAll()
	acc := roleAdd(t, "Meena", "accountant", "2468", rolePerms{ViewPnL: true, ViewBank: true})
	sman := roleAdd(t, "Suresh", "salesman", "1357", rolePerms{Parties: []string{"Debtor One"}})
	if acc == "" || sman == "" {
		t.Fatal("roles were not added")
	}
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	gated := roleGate(inner)
	get := func(path, tok string) int {
		r := httptest.NewRequest("GET", path, nil)
		r.RemoteAddr = "127.0.0.1:5000"
		if tok != "" {
			r.Header.Set("X-Munji-Role", tok)
		}
		w := httptest.NewRecorder()
		gated.ServeHTTP(w, r)
		return w.Code
	}
	// owner - koi role token nahi
	for _, p := range []string{"/api/dashboard", "/api/bank/months", "/api/write/entry"} {
		if c := get(p, ""); c != 200 {
			t.Fatalf("the owner was blocked from %s: %d", p, c)
		}
	}
	accTok, _ := roleSignin(t, acc, "2468")
	smanTok, _ := roleSignin(t, sman, "1357")
	if accTok == "" || smanTok == "" {
		t.Fatal("role sign-in gave no token")
	}
	// accountant: P&L aur bank khula, queue band
	if c := get("/api/dashboard", accTok); c != 200 {
		t.Fatalf("the accountant was blocked from the dashboard: %d", c)
	}
	if c := get("/api/bank/months", accTok); c != 200 {
		t.Fatalf("the accountant was blocked from the bank: %d", c)
	}
	if c := get("/api/write/entry", accTok); c != 403 {
		t.Fatalf("the accountant could reach the write queue: %d", c)
	}
	// salesman: sab band
	for _, p := range []string{"/api/dashboard", "/api/tb", "/api/bank/months", "/api/write/entry", "/api/queue"} {
		if c := get(p, smanTok); c != 403 {
			t.Fatalf("the salesman reached %s: %d", p, c)
		}
	}
	// poora book (phone ka data / snapshot) role ko nahi milta
	for _, p := range []string{"/api/phone/data", "/api/snapshot", "/api/export.xlsx"} {
		if c := get(p, smanTok); c != 403 {
			t.Fatalf("a role got the whole book from %s: %d", p, c)
		}
	}
	// jo rule me hi nahi hai wo khula rehta hai (jaise vouchers padhna)
	if c := get("/api/vouchers", smanTok); c != 200 {
		t.Fatalf("a route without a permission rule was blocked: %d", c)
	}
}

func TestRoleTokenOpensTheLockButNotThePerms(t *testing.T) {
	lockTestSetup(t)
	roleClearAll()
	id := roleAdd(t, "Suresh", "salesman", "1357", rolePerms{})
	if w := lockPost(t, lockSetupHandler, map[string]string{"kind": "pin", "secret": "9999"}, "127.0.0.1:5000"); w.Code != 200 {
		t.Fatal("lock setup failed")
	}
	tok, _ := roleSignin(t, id, "1357")
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	full := lockGate(roleGate(inner))
	call := func(path, rtok string) int {
		r := httptest.NewRequest("GET", path, nil)
		r.RemoteAddr = "127.0.0.1:5000"
		r.Header.Set("X-Munji-Role", rtok)
		w := httptest.NewRecorder()
		full.ServeHTTP(w, r)
		return w.Code
	}
	if c := call("/api/sync/state", tok); c != 200 {
		t.Fatalf("a role session did not open the lock: %d", c)
	}
	if c := call("/api/dashboard", tok); c != 403 {
		t.Fatalf("a salesman role reached the dashboard: %d", c)
	}
	if c := call("/api/sync/state", ""); c != 423 {
		t.Fatalf("without any token the lock did not hold: %d", c)
	}
}

func TestRoleCannotChangeRoles(t *testing.T) {
	lockTestSetup(t)
	roleClearAll()
	id := roleAdd(t, "Suresh", "salesman", "1357", rolePerms{})
	tok, _ := roleSignin(t, id, "1357")
	w := rolePost(t, roleAddHandler, map[string]interface{}{"name": "Boss", "kind": "owner", "pin": "1111"}, "127.0.0.1:5000", tok)
	if w.Code != 403 {
		t.Fatalf("a role added another role: %d %s", w.Code, w.Body.String())
	}
	// phone se bhi nahi
	w = rolePost(t, roleAddHandler, map[string]interface{}{"name": "Boss2", "kind": "ca", "pin": "1111"}, "192.168.1.44:5000", "")
	if w.Code != 403 {
		t.Fatalf("the phone added a role: %d", w.Code)
	}
}

func TestRoleWrongPINCountsTowardsLockout(t *testing.T) {
	lockTestSetup(t)
	roleClearAll()
	id := roleAdd(t, "Suresh", "salesman", "1357", rolePerms{})
	for i := 0; i < 4; i++ {
		_, w := roleSignin(t, id, "0000")
		if w.Code != 401 {
			t.Fatalf("wrong role PIN %d gave %d", i+1, w.Code)
		}
	}
	_, w := roleSignin(t, id, "0000")
	if w.Code != 423 {
		t.Fatalf("the fifth wrong role PIN gave %d, want 423", w.Code)
	}
	if _, w := roleSignin(t, id, "1357"); w.Code != 423 {
		t.Fatalf("the right PIN worked during the penalty: %d", w.Code)
	}
}

func TestRolePartyFilter(t *testing.T) {
	rec := roleRec{Name: "Suresh", Perms: rolePerms{Parties: []string{"Debtor One", "  debtor   two "}}}
	for _, p := range []string{"Debtor One", "debtor two", "DEBTOR TWO"} {
		if !rolePartyAllowed(rec, p) {
			t.Fatalf("%q was filtered out", p)
		}
	}
	for _, p := range []string{"Creditor One", "Debtor Three", ""} {
		if rolePartyAllowed(rec, p) {
			t.Fatalf("%q got through the party filter", p)
		}
	}
	open := roleRec{Name: "Meena", Perms: rolePerms{}}
	if !rolePartyAllowed(open, "anyone") {
		t.Fatal("a role with no party list should see everyone")
	}
}

func TestRoleRemoveKillsSessions(t *testing.T) {
	lockTestSetup(t)
	roleClearAll()
	id := roleAdd(t, "Suresh", "salesman", "1357", rolePerms{})
	tok, _ := roleSignin(t, id, "1357")
	if tok == "" {
		t.Fatal("no token")
	}
	w := rolePost(t, roleRemoveHandler, map[string]string{"id": id}, "127.0.0.1:5000", "")
	if w.Code != 200 {
		t.Fatalf("remove failed: %d", w.Code)
	}
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	r := httptest.NewRequest("GET", "/api/vouchers", nil)
	r.RemoteAddr = "127.0.0.1:5000"
	r.Header.Set("X-Munji-Role", tok)
	rec := httptest.NewRecorder()
	roleGate(inner).ServeHTTP(rec, r)
	// token ab bekaar hai -> roleOf false -> owner jaisa (par session clear ho gaya)
	if rec.Code != 200 {
		t.Fatalf("after removing the role the old token behaved oddly: %d", rec.Code)
	}
	if _, ok := roleOf(r); ok {
		t.Fatal("the removed role's token still works")
	}
	if rf := loadRoles(); len(rf.Roles) != 0 {
		t.Fatalf("the role was not removed: %+v", rf.Roles)
	}
}

func TestRolesFileIsPrivateAndHashed(t *testing.T) {
	dir := lockTestSetup(t)
	roleClearAll()
	roleAdd(t, "Suresh", "salesman", "1357", rolePerms{})
	b := mustRead(t, dir+"/roles.json")
	if strings.Contains(string(b), "1357") {
		t.Fatal("the role PIN is in roles.json in plain")
	}
	if !strings.Contains(string(b), "pbkdf2-sha256") {
		t.Fatalf("roles.json does not carry a hash: %s", b)
	}
}
