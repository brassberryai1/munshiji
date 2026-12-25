//go:build !console

package main

// 1.95: phone ke liye cloud - Firebase Firestore.
//
// PC hi sach ka ghar hai: Tally yahin se padha jaata hai. Cloud sirf ek
// relay hai - sync ke baad ek snapshot wahan jaata hai, taaki phone dukaan
// ke bahar se bhi wahi figures dekh sake. Jab PC band ho to phone purana
// snapshot dikhata hai aur saaf likhta hai ki ye aakhri sync ke hain.
//
// Do cheezein is file me:
//  1. service account ki JSON key se OAuth token (RS256 JWT) - Go ke apne
//     crypto se, koi package nahi.
//  2. snapshot likhna/padhna Firestore REST se. Poora snapshot ek hi string
//     field me JSON bankar jaata hai - isse type mapping ka jhanjhat nahi
//     rehta aur phone seedha JSON.parse kar leta hai.

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const fbScope = "https://www.googleapis.com/auth/datastore"

// fbDefaultCfg: Rajiv ke apne Firebase project (MUNSHIJI, Spark) ka web
// config. Ye chhupane wali cheez nahi hai - web config har us page me hota
// hai jo Firebase use karta hai; asli taala Firestore ke rules me hai, jo
// sirf uske apne Google account ko padhne deta hai. Settings me kuch aur
// bhara jaaye to wahi chalta hai, ye sirf shuruaati value hai.
var fbDefaultCfg = map[string]string{
	"apiKey":            "", // SOURCE PACKAGE: config removed from this copy
	"authDomain":        "",
	"projectId":         "",
	"storageBucket":     "",
	"messagingSenderId": "",
	"appId":             "",
}

// fbEffective: settings me jo bhara hai wo, warna built-in default.
func fbEffective() (map[string]string, bool) {
	st.mu.Lock()
	s := st.settings
	st.mu.Unlock()
	out := map[string]string{}
	for k, v := range fbDefaultCfg {
		out[k] = v
	}
	fromDefaults := true
	if strings.TrimSpace(s.FBProject) != "" || strings.TrimSpace(s.FBApiKey) != "" {
		fromDefaults = false
		if p := strings.TrimSpace(s.FBProject); p != "" {
			out["projectId"] = p
		}
		if k := strings.TrimSpace(s.FBApiKey); k != "" {
			out["apiKey"] = k
		}
		if a := strings.TrimSpace(s.FBAuthDomain); a != "" {
			out["authDomain"] = a
		}
		if a := strings.TrimSpace(s.FBAppID); a != "" {
			out["appId"] = a
		}
		if m := strings.TrimSpace(s.FBSenderID); m != "" {
			out["messagingSenderId"] = m
		}
	}
	return out, fromDefaults
}

type fbKey struct {
	ProjectID   string `json:"project_id"`
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
	TokenURI    string `json:"token_uri"`
}

// fbKeyPath: key file usi private folder me rehti hai jahan baaki private
// cheezein - build ke andar kabhi nahi.
func fbKeyPath() string {
	st.mu.Lock()
	p := strings.TrimSpace(st.settings.FBKeyPath)
	st.mu.Unlock()
	if p != "" {
		return p
	}
	return filepath.Join(privateDir(), "firebase-key.json")
}

func fbLoadKey() (fbKey, error) {
	var k fbKey
	b, err := os.ReadFile(fbKeyPath())
	if err != nil {
		return k, fmt.Errorf("the key file was not found at %s", fbKeyPath())
	}
	if err := json.Unmarshal(b, &k); err != nil {
		return k, fmt.Errorf("that file is not a service account key")
	}
	if k.ClientEmail == "" || k.PrivateKey == "" {
		return k, fmt.Errorf("that key file has no client_email or private_key")
	}
	if k.TokenURI == "" {
		k.TokenURI = "https://oauth2.googleapis.com/token"
	}
	return k, nil
}

func b64url(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// fbAccessToken: JWT banao, sign karo, Google se access token lo.
func fbAccessToken(k fbKey) (string, error) { return fbAccessTokenScoped(k, fbScope) }

// fbAccessTokenScoped: wahi JWT, par scope chun kar (Hosting ke liye alag).
func fbAccessTokenScoped(k fbKey, scope string) (string, error) {
	block, _ := pem.Decode([]byte(k.PrivateKey))
	if block == nil {
		return "", fmt.Errorf("the private key in the file could not be read")
	}
	var rk *rsa.PrivateKey
	if pk, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		var ok bool
		rk, ok = pk.(*rsa.PrivateKey)
		if !ok {
			return "", fmt.Errorf("the key is not an RSA key")
		}
	} else if pk2, err2 := x509.ParsePKCS1PrivateKey(block.Bytes); err2 == nil {
		rk = pk2
	} else {
		return "", fmt.Errorf("the private key could not be parsed")
	}

	now := time.Now().Unix()
	head := map[string]string{"alg": "RS256", "typ": "JWT"}
	claims := map[string]interface{}{
		"iss":   k.ClientEmail,
		"scope": scope,
		"aud":   k.TokenURI,
		"iat":   now,
		"exp":   now + 3600,
	}
	hb, _ := json.Marshal(head)
	cb, _ := json.Marshal(claims)
	signing := b64url(hb) + "." + b64url(cb)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, rk, crypto.SHA256, sum[:])
	if err != nil {
		return "", fmt.Errorf("the request could not be signed")
	}
	form := url.Values{}
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:jwt-bearer")
	form.Set("assertion", signing+"."+b64url(sig))
	cli := &http.Client{Timeout: 15 * time.Second}
	resp, err := cli.PostForm(k.TokenURI, form)
	if err != nil {
		return "", fmt.Errorf("Google could not be reached: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("Google refused the key: %s", strings.TrimSpace(string(body)))
	}
	var out struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.AccessToken == "" {
		return "", fmt.Errorf("Google's answer had no access token")
	}
	return out.AccessToken, nil
}

// fbDocURL: books/latest jaisa document.
// FirestoreAPI: asli Firestore. Test rig ise HISAB_FIRESTORE_API se badalta hai,
// taaki PC jo likhta hai wahi dikhe jo asli cloud par jaata - bina asli account
// chhue. Default wahi hai jo hamesha se tha.
var FirestoreAPI = "https://firestore.googleapis.com/v1"

func init() {
	if v := os.Getenv("HISAB_FIRESTORE_API"); v != "" {
		FirestoreAPI = strings.TrimRight(v, "/")
	}
}

func fbDocURL(project, path string) string {
	return FirestoreAPI + "/projects/" + url.PathEscape(project) +
		"/databases/(default)/documents/" + path
}

// fbCollURL: poora collection, jaise entries.
func fbCollURL(project, coll string) string {
	return FirestoreAPI + "/projects/" + url.PathEscape(project) +
		"/databases/(default)/documents/" + coll
}

// fbPutStrings: ek document me sirf string fields likhna.
func fbPutStrings(token, project, path string, fields map[string]string) error {
	fs := map[string]interface{}{}
	for k, v := range fields {
		fs[k] = map[string]string{"stringValue": v}
	}
	body, _ := json.Marshal(map[string]interface{}{"fields": fs})
	req, err := http.NewRequest("PATCH", fbDocURL(project, path), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	cli := &http.Client{Timeout: 15 * time.Second}
	resp, err := cli.Do(req)
	if err != nil {
		return fmt.Errorf("the cloud could not be reached: %v", err)
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("the cloud refused it: %s", strings.TrimSpace(string(rb)))
	}
	return nil
}

// fbSnapshot: phone ko utna hi jaata hai jitna wo dikhata hai. Jo andar ki
// jaanch hai (probes, read-flags, file paths) wo kabhi nahi jaati.
var fbStripKeys = []string{
	"balance_probe", "balance_diag", "balance_source", "bs_assets_read", "bs_liab_read",
	"ledgers_read", "pnl_read", "creditors_from", "debtors_from",
}

func fbSnapshot() ([]byte, string, error) {
	var payload map[string]interface{}
	if RESULT_DATA != nil {
		b, _ := json.Marshal(RESULT_DATA)
		json.Unmarshal(b, &payload)
	} else {
		b, err := os.ReadFile(filepath.Join(privateDir(), OUT_FILE))
		if err != nil {
			return nil, "", fmt.Errorf("no synced data yet")
		}
		if err := json.Unmarshal(b, &payload); err != nil {
			return nil, "", fmt.Errorf("the saved data could not be read")
		}
	}
	if payload == nil {
		return nil, "", fmt.Errorf("no synced data yet")
	}
	for _, k := range fbStripKeys {
		delete(payload, k)
	}
	// phone ko batao ki ye kab ka hai
	stamp := time.Now().Format("02-Jan-2006 15:04")
	if g := asStr(payload["generated_at"]); g != "" {
		stamp = g
	}
	payload["cloud_sent_at"] = time.Now().Format("02-Jan-2006 15:04")
	payload["cloud_source"] = "PC"
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, "", err
	}
	return raw, stamp, nil
}

// 1.122: ek document 1 MiB se bada nahi ho sakta, aur ek field 1,048,487
// bytes se bada nahi. Badi books par snapshot us seema ko chhoo leta tha, to
// ab snapshot tukdon me jaata hai: pehle tukde, phir manifest. Manifest hi
// commit hai - tukde likhte waqt fail ho jaye to purana manifest jaisa tha
// waisa rehta hai, aur phone purana poora snapshot hi padhta rahega.
// fbPushDeadline: poore bhejne ki hadd. Isse zyada na rukna.
const fbPushDeadline = 60 * time.Second

// errPushTimeout: saaf jawab, jab cloud 60 second tak kuch na kahe.
var errPushTimeout = fmt.Errorf("The cloud did not answer within 60 seconds, so the send was stopped. Nothing was confirmed as sent. Check the internet on this PC, then press Test the key - it uses the same path with a tiny note, so it tells you whether the key and the internet work at all.")

// runBounded: f chalao, par d se zyada intezaar nahi. Network ka koi bhi
// call app ko band darwaze par nahi rok sakta.
func runBounded(d time.Duration, f func() error) error {
	done := make(chan error, 1)
	go func() { done <- f() }()
	select {
	case err := <-done:
		return err
	case <-time.After(d):
		return errPushTimeout
	}
}

const (
	fbChunkBytes = 700000 // ek tukde me itne bytes se zyada nahi
	fbInlineMax  = 900000 // itna chhota snapshot seedha manifest me hi chala jaye
)

// fbSplit: raw ko max-max bytes ke tukdon me todta hai, par sirf rune ki
// seema par - aadhe akshar par kaat diya to phone ka JSON.parse fail hota.
func fbSplit(raw []byte, max int) []string {
	var out []string
	for len(raw) > 0 {
		n := max
		if n >= len(raw) {
			out = append(out, string(raw))
			break
		}
		for n < len(raw) && raw[n]&0xC0 == 0x80 { // UTF-8 continuation byte
			n++
		}
		out = append(out, string(raw[:n]))
		raw = raw[n:]
	}
	return out
}

// fbPush: snapshot cloud par. Yahi sync ke baad chalta hai.
func fbPush() error {
	st.mu.Lock()
	on := st.settings.FBOn
	st.mu.Unlock()
	if !on {
		return fmt.Errorf("cloud is switched off")
	}
	k, err := fbLoadKey()
	if err != nil {
		fbNote(false, err.Error())
		return err
	}
	raw, stamp, err := fbSnapshot()
	if err != nil {
		fbNote(false, err.Error())
		return err
	}
	tok, err := fbAccessToken(k)
	if err != nil {
		fbNote(false, err.Error())
		return err
	}
	gen := strconv.FormatInt(time.Now().UnixNano(), 36)
	var chunks []string
	if len(raw) > fbInlineMax {
		chunks = fbSplit(raw, fbChunkBytes)
	}
	// Tukde pehle. Yahan fail hua to manifest chhua hi nahi jaata.
	for i, c := range chunks {
		if err := fbPutStrings(tok, k.ProjectID, "books/latest/chunks/"+strconv.Itoa(i), map[string]string{
			"gen": gen, "i": strconv.Itoa(i), "data": c,
		}); err != nil {
			fbNote(false, err.Error())
			return err
		}
	}
	// 1.123: manifest me ginti bhi, taaki phone/console se saaf pata chale
	// ki jo books gayi hain wo poori hain ya nahi.
	var meta struct {
		Vouchers     []interface{} `json:"vouchers"`
		TrialBalance []interface{} `json:"trial_balance"`
		Debtors      struct {
			Parties []interface{} `json:"parties"`
		} `json:"debtors"`
		Creditors struct {
			Parties []interface{} `json:"parties"`
		} `json:"creditors"`
	}
	json.Unmarshal(raw, &meta)
	fields := map[string]string{
		"json":      "",
		"chunks":    strconv.Itoa(len(chunks)),
		"gen":       gen,
		"bytes":     strconv.Itoa(len(raw)),
		"vouchers":  strconv.Itoa(len(meta.Vouchers)),
		"ledgers":   strconv.Itoa(len(meta.TrialBalance)),
		"synced_at": stamp,
		"version":   AppVersion,
		// 1.231: kaun-kaun se hisse is snapshot me hain, aur poora hai ya
		// nahi. Phone inhi par faisla karta hai ki naya generation le ya
		// pichhla poora hi dikhaye.
		"sections": fbSectionsOf(raw),
		"complete": "1",
		// 1.356: code ki jagah sirf uska nishaan. Phone isse dekh leta hai ki
		// pairing wahi hai; kholne ke liye uske paas apni sync key hai jo usne
		// ek baar pairing par li thi. Document me aisa kuch nahi jaata jisse
		// koi entry khul sake.
		"pair_check": pairCheck(phoneCode()),
	}
	if len(chunks) == 0 {
		fields["json"] = string(raw)
	}
	// Manifest sabse aakhir - yahi commit hai.
	if err := fbPutStrings(tok, k.ProjectID, "books/latest", fields); err != nil {
		fbNote(false, err.Error())
		return err
	}
	// 1.157: "ledgers" yahan trial_balance ki ginti hai - poori ledger list
	// nahi. Usi se "0 ledgers" likha ja raha tha jabki snapshot me 222 ledger
	// rows thi. Ab teen alag ginti: voucher, ledger row, aur unme se kitne ke
	// paas balance hai - taaki agli baar line khud bata de kahan kami hai.
	note := "sent " + stamp + " - " + strconv.Itoa(len(meta.Vouchers)) + " vouchers, " +
		strconv.Itoa(len(meta.TrialBalance)) + " ledger rows, " +
		strconv.Itoa(len(meta.Debtors.Parties)+len(meta.Creditors.Parties)) + " parties, " +
		strconv.Itoa(len(raw)) + " bytes"
	if len(chunks) > 0 {
		note += ", " + strconv.Itoa(len(chunks)) + " parts"
	}
	fbNote(true, note)
	return nil
}

// fbWritePairCode: PC apna abhi ka code books/latest me likhta hai - sirf wahi
// ek field, updateMask ke saath, taaki manifest ka baaki hissa waisa hi rahe.
// Document pehle se na ho to kuch nahi likha jaata: pehla poora push khud hi is
// field ke saath jaata hai, aur aadha-adhoora document phone ko nahi dikhana.
func fbWritePairCode() error {
	st.mu.Lock()
	on := st.settings.FBOn
	st.mu.Unlock()
	if !on {
		return nil
	}
	// 1.356: nishaan usi code ka jo phone ke paas hai (PC par dikhne wala
	// code), taaki mel na khane ka matlab ho "is PC ka code badal gaya".
	code := phoneCode()
	if code == "" {
		return nil
	}
	k, err := fbLoadKey()
	if err != nil {
		return err
	}
	tok, err := fbAccessToken(k)
	if err != nil {
		return err
	}
	cli := &http.Client{Timeout: 20 * time.Second}
	req, err := http.NewRequest("GET", fbDocURL(k.ProjectID, "books/latest"), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := cli.Do(req)
	if err != nil {
		return fmt.Errorf("the cloud could not be reached: %v", err)
	}
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	if resp.StatusCode == 404 {
		return nil
	}
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("the cloud refused the look: %s", resp.Status)
	}
	// 1.356: code ki jagah uska nishaan (pair_check). Document me aisa kuch
	// nahi rehta jisse koi entry khul sake. Purana pair_code field bhi isi
	// patch me hata diya jaata hai - updateMask me naam ho aur body me field na
	// ho, to Firestore use delete kar deta hai.
	body, _ := json.Marshal(map[string]interface{}{"fields": map[string]interface{}{
		"pair_check": map[string]string{"stringValue": pairCheck(code)},
	}})
	req2, err := http.NewRequest("PATCH", fbDocURL(k.ProjectID, "books/latest")+"?updateMask.fieldPaths=pair_check&updateMask.fieldPaths=pair_code", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req2.Header.Set("Authorization", "Bearer "+tok)
	req2.Header.Set("Content-Type", "application/json")
	resp2, err := cli.Do(req2)
	if err != nil {
		return fmt.Errorf("the cloud could not be reached: %v", err)
	}
	defer resp2.Body.Close()
	rb, _ := io.ReadAll(io.LimitReader(resp2.Body, 1<<20))
	if resp2.StatusCode/100 != 2 {
		return fmt.Errorf("the cloud refused the code: %s", strings.TrimSpace(string(rb)))
	}
	return nil
}

// fbPairCodeLoop: app khulte hi ek baar, phir har 15 minute - code badla ho to
// phone ko mil jaaye.
func fbPairCodeLoop() {
	once := func() {
		defer func() { recover() }()
		if err := fbWritePairCode(); err != nil {
			logSync("Cloud: the pairing code could not be put in the cloud - " + err.Error())
		}
	}
	once()
	for {
		time.Sleep(15 * time.Minute)
		once()
	}
}

// fbSectionsOf: snapshot me kaun-kaun se hisse hain, comma se. Phone isi
// list se "ye hissa is copy me nahi hai" likhta hai - chhupata nahi.
func fbSectionsOf(raw []byte) string {
	var m map[string]interface{}
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	want := []string{"dash", "trial_balance", "ledger_openings", "vouchers", "recent_vouchers",
		"balance_sheet", "pnl", "cash_bank", "cash_bank_open_close", "parties", "stock"}
	var have []string
	for _, k := range want {
		if v, ok := m[k]; ok && v != nil {
			have = append(have, k)
		}
	}
	return strings.Join(have, ",")
}

func fbNote(ok bool, msg string) {
	st.mu.Lock()
	st.settings.FBLastOK = ok
	st.settings.FBLastMsg = msg
	st.settings.FBLastAt = time.Now().Format("02-Jan-2006 15:04")
	s := st.settings
	st.mu.Unlock()
	saveSettingsFile(s)
}

// fbPushAsync: sync ke baad chup-chaap, app ko rok kar nahi.
func fbPushAsync() {
	st.mu.Lock()
	on := st.settings.FBOn
	hold := st.settings.FBHold
	st.mu.Unlock()
	// 1.231: sync ke baad bhejna pehle jaisa chalta rahega. Sirf tab rukta hai
	// jab woh khud roke (fb_hold). Snapshot wala bhejna isse alag hai.
	if !on || hold {
		return
	}
	go func() {
		defer func() { recover() }()
		// Pehle phone ki nayi entries uthao, phir snapshot bhejo - taaki jo
		// abhi aaya wahi phone ko wapas dikhe.
		fbPullEntries()
		fbPush()
	}()
}

// fbHandler: /api/fb - state, test aur push.
func fbHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == "POST" {
		var in struct {
			Action     string `json:"action"`
			On         bool   `json:"on"`
			Hold       bool   `json:"hold"`
			Project    string `json:"project"`
			APIKey     string `json:"api_key"`
			AuthDomain string `json:"auth_domain"`
			AppID      string `json:"app_id"`
			SenderID   string `json:"sender_id"`
			KeyPath    string `json:"key_path"`
		}
		json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&in)
		switch in.Action {
		case "save":
			st.mu.Lock()
			s := st.settings
			s.FBHold = in.Hold
			s.FBProject = strings.TrimSpace(in.Project)
			s.FBApiKey = strings.TrimSpace(in.APIKey)
			s.FBAuthDomain = strings.TrimSpace(in.AuthDomain)
			s.FBAppID = strings.TrimSpace(in.AppID)
			s.FBSenderID = strings.TrimSpace(in.SenderID)
			s.FBKeyPath = strings.TrimSpace(in.KeyPath)
			// Cloud on sirf tab jab project aur key dono ho - warna phone ko
			// khaali jagah se figures aane ka waada ho jaata.
			want := in.On
			eff, _ := fbEffective()
			if want && (strings.TrimSpace(eff["projectId"]) == "" || strings.TrimSpace(eff["apiKey"]) == "") {
				st.mu.Unlock()
				writeJSON(w, map[string]interface{}{"ok": false, "saved": false,
					"error": "Fill in the project id and the web API key first. Without them the phone cannot sign in."})
				return
			}
			s.FBOn = want
			st.settings = s
			st.mu.Unlock()
			saveSettingsFile(s)
			writeJSON(w, map[string]interface{}{"ok": true, "saved": true})
			return
		case "test":
			k, err := fbLoadKey()
			if err != nil {
				writeJSON(w, map[string]interface{}{"ok": false, "error": err.Error()})
				return
			}
			tok, err := fbAccessToken(k)
			if err != nil {
				writeJSON(w, map[string]interface{}{"ok": false, "error": err.Error()})
				return
			}
			if err := fbPutStrings(tok, k.ProjectID, "books/test", map[string]string{
				"at": time.Now().Format("02-Jan-2006 15:04"), "version": AppVersion,
			}); err != nil {
				writeJSON(w, map[string]interface{}{"ok": false, "error": err.Error()})
				return
			}
			writeJSON(w, map[string]interface{}{"ok": true, "project": k.ProjectID,
				"message": "The key works. A test note reached the cloud in project " + k.ProjectID + "."})
			return
		case "publish_page":
			msg, err := fbPublishPage()
			if err != nil {
				writeJSON(w, map[string]interface{}{"ok": false, "error": err.Error()})
				return
			}
			writeJSON(w, map[string]interface{}{"ok": true, "message": msg})
			return
		case "push":
			// 1.202: send ka apna deadline. Har request par timeout tha, par
			// poore bhejne par koi nahi - isliye ek atki hui connection par
			// button ghanton "Sending..." par baitha reh sakta tha, bina ek
			// shabd bole. Ab 60 second me ya jawab aata hai ya saaf error.
			if err := runBounded(fbPushDeadline, fbPush); err != nil {
				fbNote(false, err.Error())
				writeJSON(w, map[string]interface{}{"ok": false, "error": err.Error()})
				return
			}
			writeJSON(w, map[string]interface{}{"ok": true, "message": "Sent."})
			return
		}
	}
	st.mu.Lock()
	s := st.settings
	st.mu.Unlock()
	keyThere := false
	if _, err := os.Stat(fbKeyPath()); err == nil {
		keyThere = true
	}
	eff, fromDefaults := fbEffective()
	// 1.241: PC kis naam se cloud me likhta hai - wahi email screen par, taaki
	// phone ke account se milaya ja sake bina kisi fail hone ka intezaar.
	keyEmail := ""
	if k, err := fbLoadKey(); err == nil {
		keyEmail = k.ClientEmail
	}
	writeJSON(w, map[string]interface{}{
		"on": s.FBOn, "project": eff["projectId"], "api_key": eff["apiKey"],
		"auth_domain": eff["authDomain"], "app_id": eff["appId"], "sender_id": eff["messagingSenderId"],
		"key_path": fbKeyPath(), "key_there": keyThere, "key_email": keyEmail, "from_defaults": fromDefaults,
		"last_at": s.FBLastAt, "last_ok": s.FBLastOK, "last_msg": s.FBLastMsg,
	})
}

// fbWebConfigJSON: phone page ko sirf itna chahiye. Web API key public hoti
// hai - asli taala Firestore ke rules me hai.
func fbWebConfigJSON() string {
	cfg, _ := fbEffective()
	if strings.TrimSpace(cfg["projectId"]) == "" || strings.TrimSpace(cfg["apiKey"]) == "" {
		return ""
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return ""
	}
	return string(b)
}

// fbPageFiles: Pages par jaane wali files, usi naam se jo PC par hain.
var fbPageFiles = []string{
	"index.html", "data.js", "drive.js", "manifest.webmanifest", "sw.js",
	"icon-192.png", "icon-512.png",
}

// ghPutFile: ek file GitHub par likhna (nayi ho ya purani, dono).
func ghPutFile(token, owner, repo, branch, path string, content []byte, message string) error {
	sha := ""
	gu := "https://api.github.com/repos/" + owner + "/" + repo + "/contents/" + path + "?ref=" + branch
	req, err := http.NewRequest("GET", gu, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "Hisab-Sync")
	resp, err := (&http.Client{Timeout: 45 * time.Second}).Do(req)
	if err != nil {
		return fmt.Errorf("could not reach GitHub. Check the internet connection on this PC.")
	}
	rb, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	if resp.StatusCode == 200 {
		var gc struct {
			SHA string `json:"sha"`
		}
		json.Unmarshal(rb, &gc)
		sha = gc.SHA
	} else if resp.StatusCode != 404 {
		return fmt.Errorf("%s", ghPlain(resp.StatusCode, string(rb)))
	}
	body := map[string]interface{}{
		"message": message,
		"content": base64.StdEncoding.EncodeToString(content),
		"branch":  branch,
	}
	if sha != "" {
		body["sha"] = sha
	}
	jb, _ := json.Marshal(body)
	pu := "https://api.github.com/repos/" + owner + "/" + repo + "/contents/" + path
	req2, err := http.NewRequest("PUT", pu, bytes.NewReader(jb))
	if err != nil {
		return err
	}
	req2.Header.Set("Authorization", "Bearer "+token)
	req2.Header.Set("Accept", "application/vnd.github+json")
	req2.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req2.Header.Set("User-Agent", "Hisab-Sync")
	req2.Header.Set("Content-Type", "application/json")
	resp2, err := (&http.Client{Timeout: 60 * time.Second}).Do(req2)
	if err != nil {
		return fmt.Errorf("could not reach GitHub. Check the internet connection on this PC.")
	}
	defer resp2.Body.Close()
	rb2, _ := io.ReadAll(io.LimitReader(resp2.Body, 1<<20))
	if resp2.StatusCode != 200 && resp2.StatusCode != 201 {
		return fmt.Errorf("%s", ghPlain(resp2.StatusCode, string(rb2)))
	}
	return nil
}

// fbPublishPage: phone ka page GitHub Pages par, taaki dukaan ke bahar se
// khul sake. Page me koi figure nahi hota - figures cloud se aate hain aur
// sirf owner ka account unhe padh sakta hai.
func fbPublishPage() (string, error) {
	st.mu.Lock()
	s := st.settings
	st.mu.Unlock()
	if strings.TrimSpace(s.CloudOwner) == "" || strings.TrimSpace(s.CloudRepo) == "" {
		return "", fmt.Errorf("Fill in the GitHub user name and the repo name in the GitHub card above first.")
	}
	if fbWebConfigJSON() == "" {
		return "", fmt.Errorf("The cloud config is missing. Fill in the project id and the web API key first.")
	}
	sec, ok := loadCloudSecrets()
	if !ok || sec.Token == "" {
		return "", fmt.Errorf("No GitHub token saved yet. Put it in the GitHub card above and press Save there.")
	}
	branch := strings.TrimSpace(s.CloudBranch)
	if branch == "" {
		branch = "main"
	}
	owner := strings.TrimSpace(s.CloudOwner)
	repo := strings.TrimSpace(s.CloudRepo)
	done := 0
	for _, name := range fbPageFiles {
		b, err := phoneFS.ReadFile("phone/" + name)
		if err != nil {
			continue
		}
		if name == "index.html" {
			b = phonePageBytes(b)
			b = injectFBConfig(b)
		}
		if err := ghPutFile(sec.Token, owner, repo, branch, name, b, "Munimji phone page "+AppVersion); err != nil {
			return "", fmt.Errorf("%s: %v", name, err)
		}
		done++
	}
	// 1.170: publish apni hi exe host par rakhta hai, phir update.json likhta
	// hai - dono ek hi press me, isliye feed kabhi peeche nahi chhoot sakta.
	// 1.419: exe ab GitHub Release "v<version>" ki asset hai, repo me commit nahi.
	exeURL, exeSHA, exeNote := "", "", ""
	var exeSize int64
	if exePath, err := os.Executable(); err == nil {
		if b, err := os.ReadFile(exePath); err == nil && len(b) > 0 {
			name := "Munshi-" + AppVersion + ".exe"
			if u, err := ghPutReleaseAsset(sec.Token, owner, repo, branch, "v"+AppVersion, name, b); err != nil {
				exeNote = "the program could not be put on GitHub Releases: " + firstChars(err.Error(), 120)
			} else {
				exeURL = u
				exeSize = int64(len(b))
				if sum, err := fileSHA256(exePath); err == nil {
					exeSHA = sum
				}
			}
		}
	}
	if exeURL == "" {
		exeURL = strings.TrimSpace(s.CloudUpdateZip)
		exeSHA = strings.TrimSpace(s.CloudUpdateSHA)
	}
	man := map[string]interface{}{
		"version":      AppVersion,
		"exe_url":      exeURL,
		"zip_url":      "",
		"sha256":       exeSHA,
		"published_at": nowStamp(),
	}
	if exeSize > 0 {
		man["size"] = exeSize
	}
	mb, _ := json.MarshalIndent(man, "", "  ")
	if err := ghPutFile(sec.Token, owner, repo, branch, "update.json", mb, "Munimji update feed "+AppVersion); err != nil {
		return "", fmt.Errorf("update.json: %v", err)
	}
	url := "https://" + strings.ToLower(owner) + ".github.io/" + strings.ToLower(repo) + "/"
	msg := fmt.Sprintf("Sent %d files and the update feed (version %s). Your phone page is %s (Pages takes a minute or two the first time).", done, AppVersion, url)
	if exeURL != "" {
		msg += " This build's own program is on GitHub Releases too, so the next update installs itself."
	}
	if exeNote != "" {
		msg += " " + exeNote
	}
	return msg, nil
}
