package main

// probe.go - Tally se company list maangne ke kai classic tareeke.
// Har tareeke ka jawab (bytes + text) yaad rakhte hain, taake GUI me
// "See the problem" me asli jawab dikh sake.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf16"
)

// Ek request ka timeout. Tally kabhi kabhi connection khol kar chup
// baithta hai - isliye har request par sakht limit.
var REQ_TIMEOUT = 120 * time.Second

// Tally ka HTTP ek baar me ek hi request leta hai. Isliye sab requests
// ek-ek karke (lock ke saath) bhejte hain.
var tallyMu sync.Mutex

// Jab Tally jawab dena band kar de (busy/stuck), tab ye set hota hai.
var (
	busyMu    sync.Mutex
	busyUntil time.Time
)

// Tally ne port 9000 par connection hi band kar diya (uska XML server
// mar jata hai ya modal khul jata hai).
var (
	offMu    sync.Mutex
	offUntil time.Time
)

const msgClosed = "Tally closed the connection on port 9000. In Tally open Exchange > Data Synchronization: 'TallyPrime act as' = Both or Server, Port = 9000, Enable ODBC = Yes. Then close Tally once and open it again."

func markOffline() {
	offMu.Lock()
	offUntil = time.Now().Add(60 * time.Second)
	offMu.Unlock()
	markBusy()
}

// offlineSecondsAgo: Tally ne kitne second pehle jawab dena band kiya. -1 = band nahi hua.
func offlineSecondsAgo() int {
	offMu.Lock()
	defer offMu.Unlock()
	if offUntil.IsZero() || !time.Now().Before(offUntil) {
		return -1
	}
	return int((60*time.Second - time.Until(offUntil)).Seconds())
}

func isOffline() bool {
	offMu.Lock()
	defer offMu.Unlock()
	return time.Now().Before(offUntil)
}

func offlineWait() int {
	offMu.Lock()
	defer offMu.Unlock()
	d := int(time.Until(offUntil).Seconds())
	if d < 0 {
		d = 0
	}
	return d
}

// isTimeout: Tally ne request li par jawab nahi diya.
func isTimeout(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "Timeout") || strings.Contains(s, "deadline") || strings.Contains(s, "context")
}

func isRefused(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "connection refused") || strings.Contains(s, "actively refused") ||
		strings.Contains(s, "No connection could be made") || strings.Contains(s, "connectex") ||
		strings.Contains(s, "EOF") || strings.Contains(s, "reset by peer") || strings.Contains(s, "wsarecv")
}

func markBusy() {
	busyMu.Lock()
	busyUntil = time.Now().Add(30 * time.Second)
	busyMu.Unlock()
}

func isBusy() bool {
	busyMu.Lock()
	defer busyMu.Unlock()
	return time.Now().Before(busyUntil)
}

func busyWait() int {
	busyMu.Lock()
	defer busyMu.Unlock()
	d := int(time.Until(busyUntil).Seconds())
	if d < 0 {
		d = 0
	}
	return d
}

var (
	lastMu   sync.Mutex
	lastReq  = ""
	lastReqT = time.Time{}
)

func setLastReq(label string) {
	lastMu.Lock()
	lastReq = label
	lastReqT = time.Now()
	lastMu.Unlock()
}

// GUI ko dikhane ke liye: abhi kaunsi request chal rahi hai
func currentReq() (string, int) {
	lastMu.Lock()
	defer lastMu.Unlock()
	if lastReq == "" {
		return "", 0
	}
	return lastReq, int(time.Since(lastReqT).Seconds())
}

func tallyPostCT(body, ct string) (string, error) {
	return tallyPostTimeout(body, ct, REQ_TIMEOUT)
}

// tallyPostTimeout: wahi raasta, par waqt call karne wale ke haath me.
// Day Book din-dar-din 15 second leta hai, badi report 120.
// 7:16pm: sync apne aap ko rok sake - "A sync is already running" me atakna
// band. Har request in do niyamon se guzarti hai: cancel, aur sync ka waqt.
var (
	SYNC_CANCEL    atomic.Bool
	SYNC_DEADLINE  atomic.Int64 // unix nano; 0 = koi seema nahi
	SYNC_LAST_MOVE atomic.Int64 // aakhri baar kuch hila
)

const (
	// Poora sync: 10 minute. Badi company bhi isme aa jaati hai.
	syncHardLimit = 10 * time.Minute
	// Ek request par: 90 second se zyada Tally ka intezaar nahi.
	syncStallLimit = 90 * time.Second
)

// syncBegin: har sync ke shuru me - naya waqt, cancel saaf, heartbeat abhi.
func syncBegin() {
	SYNC_CANCEL.Store(false)
	syncSetStopWhy("")
	SYNC_DEADLINE.Store(time.Now().Add(syncHardLimit).UnixNano())
	SYNC_LAST_MOVE.Store(time.Now().UnixNano())
}

// syncDone: sync khatam - koi seema nahi bachi.
func syncDone() {
	SYNC_DEADLINE.Store(0)
	SYNC_CANCEL.Store(false)
}

// SYNC_STOP_WHY: sync kyun ruka - "aapne Cancel dabaya" ya "Tally 90 second
// chup raha". Error ki kachchi line (context canceled) screen par nahi jaati.
var (
	SYNC_STOP_MU  sync.Mutex
	SYNC_STOP_WHY string
)

func syncSetStopWhy(w string) {
	SYNC_STOP_MU.Lock()
	SYNC_STOP_WHY = w
	SYNC_STOP_MU.Unlock()
}

func syncStopWhy() string {
	SYNC_STOP_MU.Lock()
	defer SYNC_STOP_MU.Unlock()
	return SYNC_STOP_WHY
}

// syncErrText: jo error screen par jaata hai - saaf shabd, kachcha Go nahi.
func syncErrText(err error) string {
	if err == nil {
		return ""
	}
	s := err.Error()
	stopped := strings.Contains(s, "context canceled") || strings.Contains(s, "The sync was stopped") || strings.Contains(s, "time limit")
	if stopped {
		why := syncStopWhy()
		if why == "" {
			why = "it was stopped"
		}
		return "The sync was stopped because " + why + ". Nothing on the PC was changed by it. Press Sync to try again."
	}
	return s
}

func syncGuard() error {
	if SYNC_CANCEL.Load() {
		return errors.New("The sync was stopped. Nothing on the PC was changed by it; press Sync to start again.")
	}
	if d := SYNC_DEADLINE.Load(); d > 0 && time.Now().UnixNano() > d {
		return errors.New("The sync passed its time limit of 10 minutes and stopped itself. Press Sync to try again.")
	}
	return nil
}

func tallyPostTimeout(body, ct string, wait time.Duration) (string, error) {
	// Cancel ya waqt khatam - request jaati hi nahi.
	if err := syncGuard(); err != nil {
		return "", err
	}
	SYNC_LAST_MOVE.Store(time.Now().UnixNano())
	// Screen par sach: Tally ka jawab aane tak "waiting".
	st.mu.Lock()
	if st.running {
		st.step = "Waiting for Tally to answer..."
	}
	st.mu.Unlock()
	tallyMu.Lock()
	defer tallyMu.Unlock()
	if err := validateTallyRequest(body); err != nil {
		return "", fmt.Errorf(T("This request was not sent to Tally (it failed the pre-send check): %v"), err)
	}
	// Har request apna connection: ek atki hui request doosri ko na roke.
	cli := &http.Client{Timeout: wait, Transport: &http.Transport{DisableKeepAlives: true, MaxIdleConns: 0, IdleConnTimeout: time.Second}}
	url := fmt.Sprintf("http://%s:%d", HOST, PORT)
	// 7:19pm: cancel turant lage - atki hui request bhi chhoot jaye.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(200 * time.Millisecond):
				if SYNC_CANCEL.Load() {
					cancel()
					return
				}
			}
		}
	}()
	post := func() (string, error) {
		req, rerr := http.NewRequestWithContext(ctx, "POST", url, strings.NewReader(body))
		if rerr != nil {
			return "", rerr
		}
		req.Header.Set("Content-Type", ct)
		resp, err := cli.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			return "", err
		}
		return decodeTallyBody(b), nil
	}
	out, err := post()
	if err != nil && isRefused(err) {
		// ek chhota dobara prayas, phir Tally band maan lo
		time.Sleep(800 * time.Millisecond)
		out, err = post()
		if err != nil {
			markOffline()
			return "", errors.New(T(msgClosed))
		}
	}
	return out, err
}

// UTF-16LE (BOM ke saath) bhejna - kuch Tally versions isi ko theek padhte hain.
func tallyPostUTF16(body string) (string, error) {
	tallyMu.Lock()
	defer tallyMu.Unlock()
	u := utf16.Encode([]rune(body))
	buf := make([]byte, 0, len(u)*2+2)
	buf = append(buf, 0xFF, 0xFE)
	for _, r := range u {
		buf = append(buf, byte(r), byte(r>>8))
	}
	cli := &http.Client{Timeout: REQ_TIMEOUT}
	resp, err := cli.Post(fmt.Sprintf("http://%s:%d", HOST, PORT), "text/xml; charset=utf-16", strings.NewReader(string(buf)))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	return decodeTallyBody(b), nil
}

// Classic shapes: Header me VERSION + TALLYREQUEST + TYPE + ID.
func classicRequest(id, typ string) string {
	return fmt.Sprintf(`<ENVELOPE>
<HEADER><VERSION>1</VERSION><TALLYREQUEST>Export</TALLYREQUEST><TYPE>%s</TYPE><ID>%s</ID></HEADER>
<BODY><DESC><STATICVARIABLES><SVEXPORTFORMAT>$$SysName:XML</SVEXPORTFORMAT></STATICVARIABLES></DESC></BODY>
</ENVELOPE>`, typ, xesc(id))
}

// TDL-in-request collection (ISMODIFY=No + FETCH)
func tdlFetchRequest(name, typ string, fields []string) string {
	return fmt.Sprintf(`<ENVELOPE>
<HEADER><VERSION>1</VERSION><TALLYREQUEST>Export Data</TALLYREQUEST></HEADER>
<BODY><EXPORTDATA><REQUESTDESC>
<REPORTNAME>%s</REPORTNAME>
%s
<TDL><TDLMESSAGE>
<COLLECTION NAME="%s" ISMODIFY="No"><TYPE>%s</TYPE><FETCH>%s</FETCH></COLLECTION>
</TDLMESSAGE></TDL>
</REQUESTDESC></EXPORTDATA></BODY>
</ENVELOPE>`, name, svBlock(), name, typ, strings.Join(fields, ","))
}

var (
	winMu    sync.Mutex
	winShape = map[string]string{}
)

// Jo shape pehle chal chuki hai, use agli baar sabse pehle try karo.
func shapeOrder(label string, vs []reqVariant) []reqVariant {
	winMu.Lock()
	w := winShape[label]
	winMu.Unlock()
	if w == "" {
		return vs
	}
	out := make([]reqVariant, 0, len(vs))
	for _, v := range vs {
		if v.Name == w {
			out = append(out, v)
		}
	}
	for _, v := range vs {
		if v.Name != w {
			out = append(out, v)
		}
	}
	return out
}

func noteShape(label, name string) {
	winMu.Lock()
	winShape[label] = name
	winMu.Unlock()
}

type probeResult struct {
	Name    string `json:"name"`
	Bytes   int    `json:"bytes"`
	OK      bool   `json:"ok"`
	Company string `json:"company"`
	Raw     string `json:"raw"`
	Err     string `json:"err"`
}

var (
	probeMu    sync.Mutex
	lastProbes []probeResult
	lastProbeT string
)

func companyShapes() []reqVariant {
	// Rajiv ke TallyPrime par sirf collection shape chalta hai: TALLYREQUEST=Export,
	// TYPE=Collection, ID=<Tally ka apna collection naam>. REPORTNAME wali
	// (report) requests wahan "Could not find Report" deti hain, isliye ab
	// sirf yahi ek shape bhejte hain.
	return []reqVariant{
		{"coll-ListOfCompanies", builtinColl("List of Companies")},
		// 1.52: wahi doosra shape jo Books page ke "Load companies from Tally"
		// par chalta hai. detectCompany ke paas sirf pehla tha, isliye jahan
		// collection shape khaali aata hai wahan naam mil hi nahi raha tha -
		// aur data file me "Tally Company" likh diya jaata tha.
		{"data-Companies", dataExport("Companies", "Data")},
	}
}

// Tally ne jawab diya par koi company khuli nahi (sab counts 0)
func looksLikeNoCompany(resp string) bool {
	low := strings.ToLower(resp)
	if strings.Contains(low, "<company>0</company>") || strings.Contains(low, "<companies>0</companies>") {
		return true
	}
	return strings.Contains(low, "no company") || strings.Contains(low, "company not selected")
}

func namesFromResp(resp string) string {
	root, err := parseTallyXML(resp)
	if err != nil {
		return ""
	}
	rows := extractRowsNeed(root, []string{"name", "companyname"})
	for _, r := range rows {
		if n := pick(r, "name", "companyname"); n != "" {
			if FROM_DATE == "" {
				FROM_DATE = pick(r, "startingfrom")
			}
			return n
		}
	}
	return ""
}

// Sab shapes chalao, nateeja yaad rakho. Pehla jo company de, wahi.
// progress: har probe ke baad turant bula lo (GUI live dikhata hai).
// budget: itne second ke baad naye probe band (Tally chup baitha to hang na ho).
func runCompanyProbesProgress(progress func(probeResult), budget time.Duration) (string, []probeResult) {
	probeMu.Lock()
	defer probeMu.Unlock()
	start := time.Now()
	var results []probeResult
	best := ""
	consecTimeout := 0
	shapes := companyShapes()
	for i, sh := range shapes {
		if best != "" {
			break
		}
		if time.Since(start) > budget {
			results = append(results, probeResult{Name: "samay-khatam",
				Err: fmt.Sprintf(T("Tally answered %d of %d shapes; the rest were skipped (timeout per request %s)"), len(shapes), i, REQ_TIMEOUT)})
			if progress != nil {
				progress(results[len(results)-1])
			}
			break
		}
		if isOffline() {
			stop := probeResult{Name: "port-closed", Err: T("Tally closed the connection on port 9000. In Tally open Exchange > Data Synchronization: 'TallyPrime act as' = Both or Server, Port = 9000, Enable ODBC = Yes. Then close Tally once and open it again.")}
			results = append(results, stop)
			if progress != nil {
				progress(stop)
			}
			break
		}
		setLastReq("check: " + sh.Name)
		resp, err := tallyPostCT(sh.XML, "text/xml")
		pr := probeResult{Name: sh.Name}
		if err != nil {
			pr.Err = err.Error()
			results = append(results, pr)
			if progress != nil {
				progress(pr)
			}
			if isOffline() {
				stop := probeResult{Name: "port-closed", Err: T(msgClosed)}
				results = append(results, stop)
				if progress != nil {
					progress(stop)
				}
				break
			}
			// Do baar lagatar jawab hi na aaye to Tally kuch aur hi kar raha hai
			if strings.Contains(err.Error(), "Timeout") || strings.Contains(err.Error(), "deadline") {
				consecTimeout++
				markBusy()
				time.Sleep(1500 * time.Millisecond) // Tally ko saans lene do
				if consecTimeout >= 2 {
					stop := probeResult{Name: "no-reply",
						Err: T("Tally did not answer two requests in a row (waited ") + REQ_TIMEOUT.String() + T(" each). So the check was stopped. Tally is busy: close the other Tally app or the other sync, wait 30 seconds, then press 'Check again'.")}
					results = append(results, stop)
					if progress != nil {
						progress(stop)
					}
					break
				}
			} else {
				consecTimeout = 0
			}
			continue
		}
		consecTimeout = 0
		pr.Bytes = len(resp)
		pr.Raw = firstChars(resp, 300)
		pr.Company = namesFromResp(resp)
		pr.OK = pr.Company != ""
		if pr.OK {
			best = pr.Company
			if names := companyNames(resp); len(names) > 0 {
				COMPANY_LIST = names
			}
			markProven("List of Companies")
			if f, tt := parsePeriod(resp); f != "" {
				PERIOD_FROM, PERIOD_TO = f, tt
			}
		}
		results = append(results, pr)
		if progress != nil {
			progress(pr)
		}
		if !pr.OK && looksLikeNoCompany(resp) {
			stop := probeResult{Name: "no-company-open",
				Err: "Tally is answering, but no company is open. Open a company in Tally (Company > Select), then check again."}
			results = append(results, stop)
			if progress != nil {
				progress(stop)
			}
			break
		}
		low := strings.ToLower(resp)
		if strings.Contains(low, "could not find description") || strings.Contains(low, "error in tdl") {
			stop := probeResult{Name: "tdl-error-stopped",
				Err: T("Tally returned a TDL error. No further request was sent, so Tally does not close.")}
			results = append(results, stop)
			if progress != nil {
				progress(stop)
			}
			break
		}
	}
	lastProbes = results
	lastProbeT = time.Now().Format("15:04:05")
	if best != "" {
		CUR_COMPANY = best
	}
	return best, results
}

// Purana simple wrapper (console ke liye)
func runCompanyProbes() (string, []probeResult) {
	return runCompanyProbesProgress(nil, 25*time.Second)
}

func cachedProbes() ([]probeResult, string) {
	probeMu.Lock()
	defer probeMu.Unlock()
	return lastProbes, lastProbeT
}

// GUI ke "Copy diagnostics" ke liye chhota text.
func diagText() string {
	probes, at := cachedProbes()
	var sb strings.Builder
	fmt.Fprintf(&sb, "Munimji diagnostics (%s)\n", at)
	fmt.Fprintf(&sb, "Tally: %s:%d\n", HOST, PORT)
	if len(SYNC_LOG) > 0 {
		sb.WriteString("\nSync requests (this run):\n")
		for _, l := range SYNC_LOG {
			fmt.Fprintf(&sb, "  %s\n", l)
		}
	}
	sb.WriteString("\n")
	for _, p := range probes {
		fmt.Fprintf(&sb, "- %s: bytes=%d ok=%v company=%q\n", p.Name, p.Bytes, p.OK, p.Company)
		if p.Err != "" {
			fmt.Fprintf(&sb, "  error: %s\n", p.Err)
		}
		if p.Raw != "" {
			fmt.Fprintf(&sb, "  reply: %s\n", strings.ReplaceAll(p.Raw, "\n", " "))
		}
	}
	if DASH_LINE != "" {
		fmt.Fprintf(&sb, "\nLast sync: %s\n", DASH_LINE)
	}
	return sb.String()
}
