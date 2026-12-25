//go:build !console

package main

// 1.97: phone ka page Firebase Hosting par, sirf service-account key se.
//
// GitHub ka raasta hat gaya: na repo, na token, na Pages branch, na
// Authorized domains ka step. Firebase khud <project>.web.app ko apne
// auth ke liye pehle se allowed rakhta hai.
//
// Google ka document kiya hua flow (Deploy to your site using the Hosting
// REST API) hi chalaya jaata hai:
//  1. sites.list -> default site hai ya nahi; nahi to sites.create
//  2. versions.create
//  3. har file ko gzip karke SHA256 -> versions.populateFiles
//  4. jo hashes maange jaayein unhe uploadUrl par PUT
//  5. versions.patch status=FINALIZED
//  6. releases.create
//
// Har failure Google ke apne shabdon me wapas jaata hai.

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const hostingAPI = "https://firebasehosting.googleapis.com/v1beta1"
const hostingScopes = "https://www.googleapis.com/auth/firebase.hosting https://www.googleapis.com/auth/cloud-platform"

type hostFile struct {
	path string // "/index.html"
	gz   []byte
	hash string
	raw  bool // true = gzip nahi, jaisa hai waisa (exe, version.json)
}

func hostSiteID() string {
	st.mu.Lock()
	site := strings.TrimSpace(st.settings.HostSite)
	proj := strings.TrimSpace(st.settings.FBProject)
	st.mu.Unlock()
	if site != "" {
		return site
	}
	if proj != "" {
		return proj
	}
	cfg, _ := fbEffective()
	return cfg["projectId"]
}

// hostToken: usi key file se, bas Hosting ke scope ke saath.
func hostToken(k fbKey) (string, error) { return fbAccessTokenScoped(k, hostingScopes) }

func hostDo(tok, method, url string, body []byte, ctype string) ([]byte, int, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, url, rd)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	resp, err := (&http.Client{Timeout: 90 * time.Second}).Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("Google could not be reached. Check the internet on this PC")
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return rb, resp.StatusCode, nil
}

// hostGoogleErr: Google ka apna message, aam aadmi ke liye ek line me.
func hostGoogleErr(code int, body []byte) string {
	var e struct {
		Error struct {
			Message string `json:"message"`
			Status  string `json:"status"`
			Details []struct {
				Type   string `json:"@type"`
				Reason string `json:"reason"`
			} `json:"details"`
		} `json:"error"`
	}
	msg := ""
	if json.Unmarshal(body, &e) == nil {
		msg = strings.TrimSpace(e.Error.Message)
	}
	low := strings.ToLower(string(body))
	switch {
	case code == 403 && strings.Contains(low, "has not been used in project"), code == 403 && strings.Contains(low, "it is disabled"):
		return "Google says the Firebase Hosting API is not switched on for this project. " + msg
	case code == 403:
		return "Google refused this key for publishing the page. The service account may need the Firebase Hosting Admin role. Google said: " + msg
	case code == 401:
		return "Google did not accept the key. " + msg
	case code == 404:
		return "Google could not find that project or site. Check the project id in Settings > Phone and cloud. " + msg
	case code == 409:
		return "Google said the site is busy with another deploy. Try again in a minute. " + msg
	case code >= 500:
		return "Google had a problem on its side. Try again in a little while. " + msg
	}
	if msg == "" {
		msg = strings.TrimSpace(string(body))
		// 1.152: pehle 300 akshar par kat jaata tha - "content must be
		// gzipped 1.50 per" jaise aadhe vaakya se kuch pata nahi chalta.
		if len(msg) > 900 {
			msg = msg[:900] + " ..."
		}
	}
	return fmt.Sprintf("Google said no (%d). %s", code, msg)
}

// hostFiles: phone ka page, usi shakal me jo GitHub par jaata tha, plus
// wahi config jo PC page me daalta hai.
func hostFiles() ([]hostFile, error) {
	// 1.97: yahi poori list hai - aur bas yahi. Koi folder walk nahi, koi
	// pattern nahi. Sirf page, uska code aur icons. data.js jaan-boojh kar
	// nahi hai: wo nakli sample company ka data file hai, aur public page par
	// data file ka koi kaam nahi. Na key file, na private folder, na profile,
	// na koi snapshot - ye function sirf app ke andar ke embedded page ko
	// padhta hai.
	names := []string{"index.html", "drive.js", "manifest.webmanifest", "sw.js", "icon-192.png", "icon-512.png", "cover.jpg", "intro.webp", "munimji-themes.css", "munimji-themes.js"}
	out := []hostFile{}
	for _, n := range names {
		b, err := phoneFS.ReadFile("phone/" + n)
		if err != nil {
			continue
		}
		if n == "index.html" {
			b = phonePageBytes(b)
			b = injectFBConfig(b)
		}
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		zw.Write(b)
		zw.Close()
		gz := buf.Bytes()
		// 1.154: Firebase ke apne docs: pehle file gzip karo, phir USI
		// compressed file ka SHA256 lo. (1.152 me yahi sahi tha; galti
		// Content-Encoding header ki thi - Google body ko pehle khol deta
		// hai, phir hash milta nahi.)
		sum := sha256.Sum256(gz)
		out = append(out, hostFile{path: "/" + n, gz: gz, hash: hex.EncodeToString(sum[:])})
	}
	// 1.150: yahan se exe hata diya. 1.127 se jo exe chal raha tha wahi
	// upload hota tha, taaki phone se seedha download ho - par Google ka
	// Spark plan executable file leta hi nahi: "Executable files are
	// forbidden on the Spark billing plan", aur poora publish 400 par ruk
	// jaata tha. Ab sirf page ki apni files jaati hain.
	ver := []byte(`{"version":"` + AppVersion + `","build":"` + BuildTag + `","at":"` +
		time.Now().Format("2006-01-02 15:04") + `"}` + "\n")
	// 1.152: ye file bhi gzip hokar jaati hai. Firebase ka populateFiles raw
	// content leta hi nahi - "content must be gzipped" - aur isi ek file ki
	// wajah se poora publish 400 par ruk raha tha.
	var vbuf bytes.Buffer
	vzw, _ := gzip.NewWriterLevel(&vbuf, gzip.BestCompression)
	vzw.Write(ver)
	vzw.Close()
	vgz := vbuf.Bytes()
	vsum := sha256.Sum256(vgz)
	out = append(out, hostFile{path: "/version.json", gz: vgz, hash: hex.EncodeToString(vsum[:])})
	if len(out) == 0 {
		return nil, fmt.Errorf("the phone page files could not be read from the app")
	}
	return out, nil
}

// hostEnsureSite: default site, warna bana do. Returns siteID, url.
func hostEnsureSite(tok, project string) (string, string, error) {
	u := hostingAPI + "/projects/" + project + "/sites"
	rb, code, err := hostDo(tok, "GET", u, nil, "")
	if err != nil {
		return "", "", err
	}
	if code/100 != 2 {
		return "", "", fmt.Errorf("%s", hostGoogleErr(code, rb))
	}
	var list struct {
		Sites []struct {
			Name       string `json:"name"`
			DefaultURL string `json:"defaultUrl"`
			Type       string `json:"type"`
		} `json:"sites"`
	}
	json.Unmarshal(rb, &list)
	for _, s := range list.Sites {
		if s.Type == "DEFAULT_SITE" {
			id := s.Name[strings.LastIndex(s.Name, "/")+1:]
			url := s.DefaultURL
			if url == "" {
				url = "https://" + id + ".web.app"
			}
			return id, url, nil
		}
	}
	// koi default site nahi - project id se bana do
	siteID := hostSiteID()
	rb2, code2, err := hostDo(tok, "POST", u+"?siteId="+siteID, []byte("{}"), "application/json")
	if err != nil {
		return "", "", err
	}
	if code2/100 != 2 {
		return "", "", fmt.Errorf("%s", hostGoogleErr(code2, rb2))
	}
	var created struct {
		DefaultURL string `json:"defaultUrl"`
	}
	json.Unmarshal(rb2, &created)
	url := created.DefaultURL
	if url == "" {
		url = "https://" + siteID + ".web.app"
	}
	return siteID, url, nil
}

// hostDeploy: poora deploy. Success par public URL.
// hostAllowed: wahi files jo publish par ja sakti hain - ek allowlist, filter
// nahi. Isse bahar kuch bhi ho to upload shuru hone se pehle ruk jaata hai.
var hostAllowed = map[string]bool{
	"/index.html":           true,
	"/drive.js":             true,
	"/manifest.webmanifest": true,
	"/sw.js":                true,
	"/icon-192.png":         true,
	"/icon-512.png":         true,
	"/cover.jpg":            true,
	"/intro.webp":           true,
	"/version.json":         true,
	"/munimji-themes.css":   true,
	"/munimji-themes.js":    true,
}

// hostCheck: upload se pehle list dekho. Kuch anjaan mila to naam lekar ruko -
// Google ka error aane ka intezaar na karo.
func hostCheck(files []hostFile) error {
	for _, f := range files {
		if !hostAllowed[f.path] {
			return fmt.Errorf("refusing to publish: %s is not part of the phone page, so it was not sent", f.path)
		}
	}
	if len(files) == 0 {
		return fmt.Errorf("refusing to publish: there are no page files to send")
	}
	return nil
}

func hostDeploy() (string, string, error) {
	k, err := fbLoadKey()
	if err != nil {
		return "", "", err
	}
	cfg, _ := fbEffective()
	project := strings.TrimSpace(cfg["projectId"])
	if project == "" {
		return "", "", fmt.Errorf("no project id is set. Fill it in Settings > Phone and cloud")
	}
	files, err := hostFiles()
	if err != nil {
		return "", "", err
	}
	// 1.150: upload shuru karne se pehle hi list jaanch lo. Yahan rukna Google
	// se 400 sunne se behtar hai - aur message wahi file ka naam leta hai.
	if err := hostCheck(files); err != nil {
		return "", "", err
	}
	tok, err := hostToken(k)
	if err != nil {
		return "", "", err
	}
	site, siteURL, err := hostEnsureSite(tok, project)
	if err != nil {
		return "", "", err
	}
	// 1) version banao
	body, _ := json.Marshal(map[string]interface{}{
		"config": map[string]interface{}{
			"headers": []map[string]interface{}{
				{"glob": "**", "headers": map[string]string{"Cache-Control": "max-age=300"}},
			},
		},
	})
	rb, code, err := hostDo(tok, "POST", hostingAPI+"/sites/"+site+"/versions", body, "application/json")
	if err != nil {
		return "", "", err
	}
	if code/100 != 2 {
		return "", "", fmt.Errorf("%s", hostGoogleErr(code, rb))
	}
	var ver struct {
		Name string `json:"name"`
	}
	json.Unmarshal(rb, &ver)
	if ver.Name == "" {
		return "", "", fmt.Errorf("Google did not return a version for the deploy")
	}
	verURL := hostingAPI + "/" + ver.Name
	// 2) file hashes
	fmap := map[string]string{}
	for _, f := range files {
		fmap[f.path] = f.hash
	}
	body, _ = json.Marshal(map[string]interface{}{"files": fmap})
	rb, code, err = hostDo(tok, "POST", verURL+":populateFiles", body, "application/json")
	if err != nil {
		return "", "", err
	}
	if code/100 != 2 {
		return "", "", fmt.Errorf("%s", hostGoogleErr(code, rb))
	}
	var pop struct {
		UploadURL            string   `json:"uploadUrl"`
		UploadRequiredHashes []string `json:"uploadRequiredHashes"`
	}
	json.Unmarshal(rb, &pop)
	// 3) jo maanga gaya hai wahi upload karo
	byHash := map[string]hostFile{}
	for _, f := range files {
		byHash[f.hash] = f
	}
	for _, h := range pop.UploadRequiredHashes {
		f, ok := byHash[h]
		if !ok {
			continue
		}
		// 1.154: koi Content-Encoding header nahi. Body gzip hai, bas -
		// header lagate hi Google use khol deta hai aur phir "content must
		// be gzipped" kehta hai.
		rb2, code2, err := hostDo(tok, "PUT", pop.UploadURL+"/"+h, f.gz, "application/octet-stream")
		if err != nil {
			return "", "", err
		}
		if code2/100 != 2 {
			return "", "", fmt.Errorf("%s", hostGoogleErr(code2, rb2))
		}
	}
	// 4) finalize
	body, _ = json.Marshal(map[string]string{"status": "FINALIZED"})
	rb, code, err = hostDo(tok, "PATCH", verURL+"?update_mask=status", body, "application/json")
	if err != nil {
		return "", "", err
	}
	if code/100 != 2 {
		return "", "", fmt.Errorf("%s", hostGoogleErr(code, rb))
	}
	// 5) release
	rel := hostingAPI + "/sites/" + site + "/releases?versionName=" + ver.Name
	rb, code, err = hostDo(tok, "POST", rel, []byte("{}"), "application/json")
	if err != nil {
		return "", "", err
	}
	if code/100 != 2 {
		return "", "", fmt.Errorf("%s", hostGoogleErr(code, rb))
	}
	// 1.98: nateeje me wahi list jo sach me gayi - naam aur bheja gaya size.
	// "Published" akela kaafi nahi: usse pata nahi chalta ki kya gaya.
	parts := make([]string, 0, len(files))
	for _, f := range files {
		parts = append(parts, strings.TrimPrefix(f.path, "/")+" "+hostSize(len(f.gz)))
	}
	return siteURL, strings.Join(parts, ", "), nil
}

// hostSize: bytes ko aam aadmi ke size me.
func hostSize(n int) string {
	if n >= 1024*1024 {
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
	if n >= 1024 {
		return fmt.Sprintf("%.0f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%d bytes", n)
}

func hostNote(ok bool, msg string, url string) {
	st.mu.Lock()
	st.settings.HostLastOK = ok
	st.settings.HostLastMsg = msg
	st.settings.HostLastAt = time.Now().Format("02 Jan, 15:04")
	if ok && url != "" {
		st.settings.HostURL = url
	}
	s := st.settings
	st.mu.Unlock()
	saveSettingsFile(s)
}

func hostHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == "POST" {
		var in struct {
			Action string `json:"action"`
		}
		json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&in)
		if in.Action == "deploy" {
			url, list, err := hostDeploy()
			if err != nil {
				hostNote(false, err.Error(), "")
				writeJSON(w, map[string]interface{}{"ok": false, "error": err.Error()})
				return
			}
			msg := "The phone page is live at " + url + ". Files sent: " + list + "."
			hostNote(true, msg, url)
			writeJSON(w, map[string]interface{}{"ok": true, "url": url, "message": msg, "files": list})
			return
		}
	}
	st.mu.Lock()
	s := st.settings
	st.mu.Unlock()
	writeJSON(w, map[string]interface{}{
		"site": hostSiteID(), "url": s.HostURL,
		"last_at": s.HostLastAt, "last_ok": s.HostLastOK, "last_msg": s.HostLastMsg,
		"key_there": func() bool { _, err := os.Stat(fbKeyPath()); return err == nil }(),
	})
}

// 1.112: page khud apne aap publish ho jaaye. Har start par ek hi baar dekha
// jaata hai: agar is build ka page pehle hi ja chuka hai (record me likha hai)
// to kuch nahi hota - na network, na publish. Agar live page ka build is build
// se alag hai, tab ek baar publish hota hai aur log me ek line aati hai.
// Fail ho to chup-chaap nahi: wajah log me jaati hai, aur manual button wahi
// rehta hai.
var rePageBuild = regexp.MustCompile(`BUILD:([0-9]+\.[0-9]+)`)

type pageRec struct {
	Build string `json:"build"`
	OK    bool   `json:"ok"`
	At    string `json:"at"`
	Msg   string `json:"msg,omitempty"`
}

func pageRecPath() string { return filepath.Join(privateDir(), "phone-page.json") }

func loadPageRec() (pageRec, bool) {
	var r pageRec
	b, err := os.ReadFile(pageRecPath())
	if err != nil {
		return r, false
	}
	if json.Unmarshal(b, &r) != nil {
		return r, false
	}
	return r, r.Build != ""
}

func savePageRec(r pageRec) {
	b, _ := json.MarshalIndent(r, "", "  ")
	writeFileAtomic(pageRecPath(), b)
}

// pageBuild: app ke andar ke page ka build marker.
func pageBuild() string {
	b, err := phoneFS.ReadFile("phone/index.html")
	if err != nil {
		return ""
	}
	if m := rePageBuild.FindSubmatch(b); m != nil {
		return string(m[1])
	}
	return ""
}

// deployedBuild: live site se page padho aur uska build marker nikalo.
func deployedBuild(url string) (string, error) {
	u := strings.TrimSuffix(strings.TrimSpace(url), "/") + "/index.html?b=" + itoa(int(time.Now().Unix()))
	c := &http.Client{Timeout: 15 * time.Second}
	resp, err := c.Get(u)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return "", fmt.Errorf("the live page answered %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	m := rePageBuild.FindSubmatch(b)
	if m == nil {
		return "", fmt.Errorf("the live page carries no build number")
	}
	return string(m[1]), nil
}

// pageAction: kya karna hai - "skip" ya "publish". Sirf yahi faisla hai.
func pageAction(local, deployed string, rec pageRec, haveRec bool) string {
	if local == "" {
		return "skip"
	}
	if haveRec && rec.Build == local {
		return "skip" // is build ke liye ek hi baar
	}
	if deployed == local {
		return "skip" // live page wahi hai
	}
	return "publish"
}

func pageURL() string {
	st.mu.Lock()
	u := strings.TrimSpace(st.settings.HostURL)
	st.mu.Unlock()
	if u != "" {
		return u
	}
	if site := hostSiteID(); site != "" {
		return "https://" + site + ".web.app"
	}
	return ""
}

func autoHostCheck() {
	defer func() { recover() }()
	if _, err := os.Stat(fbKeyPath()); err != nil {
		return // key nahi hai: kuch nahi, chup
	}
	local := pageBuild()
	if local == "" {
		return
	}
	rec, have := loadPageRec()
	if pageAction(local, "", rec, have) == "skip" {
		return
	}
	url := pageURL()
	if url == "" {
		logSync("Phone page: no site URL known yet, so nothing was published. Press Publish the phone page once.")
		return
	}
	dep, err := deployedBuild(url)
	if err != nil {
		logSync("Phone page: the live page could not be read (" + err.Error() + "), so nothing was published this time.")
		return
	}
	if pageAction(local, dep, rec, have) == "skip" {
		savePageRec(pageRec{Build: local, OK: true, At: nowStamp(), Msg: "already live"})
		return
	}
	site, list, derr := hostDeploy()
	if derr != nil {
		savePageRec(pageRec{Build: local, OK: false, At: nowStamp(), Msg: derr.Error()})
		hostNote(false, "Automatic phone page update failed: "+derr.Error(), "")
		logSync("Phone page update failed: " + derr.Error() + " The manual button in Settings still works.")
		return
	}
	savePageRec(pageRec{Build: local, OK: true, At: nowStamp(), Msg: site})
	hostNote(true, "Phone page updated to "+local+" by itself. Files sent: "+list+".", site)
	logSync("Phone page updated to " + local + " at " + site + " (" + list + ")")
}

// hostUnused keeps path imported for future per-file rules.
var _ = path.Base
