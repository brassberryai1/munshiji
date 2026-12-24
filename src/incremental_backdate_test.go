package main

// 1.367: incremental sync ko peeche ki date ki nayi entry, badla amount aur
// Tally se delete hui entry teeno pakadne chahiye. Pehle sirf aakhri saved
// date ke baad ke din poochhe jaate the, to teeno chhoot jaate the.

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeVch struct {
	no, date, party string
	amt             float64
}

type fakeTally struct {
	mu   sync.Mutex
	vchs []fakeVch
}

func (f *fakeTally) set(v []fakeVch) { f.mu.Lock(); f.vchs = v; f.mu.Unlock() }

var reDate = regexp.MustCompile(`(?i)<SV(FROM|TO|CURRENT)DATE[^>]*>([^<]*)</SV`)

func fakeYMD(s string) string {
	t, err := time.Parse("2-Jan-2006", strings.TrimSpace(s))
	if err != nil {
		t, err = time.Parse("20060102", strings.TrimSpace(s))
		if err != nil {
			return ""
		}
	}
	return t.Format("20060102")
}

func (f *fakeTally) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	body := string(b)
	from, to := "", ""
	for _, m := range reDate.FindAllStringSubmatch(body, -1) {
		d := fakeYMD(m[2])
		switch strings.ToUpper(m[1]) {
		case "FROM":
			from = d
		case "TO":
			to = d
		case "CURRENT":
			if from == "" {
				from = d
			}
			if to == "" {
				to = d
			}
		}
	}
	var sb strings.Builder
	sb.WriteString(`<ENVELOPE><HEADER><VERSION>1</VERSION><STATUS>1</STATUS></HEADER><BODY><DATA><TALLYMESSAGE>`)
	if strings.Contains(strings.ToUpper(body), "<ID>DAYBOOK</ID>") {
		f.mu.Lock()
		for _, v := range f.vchs {
			if (from != "" && v.date < from) || (to != "" && v.date > to) {
				continue
			}
			a := strconv.FormatFloat(v.amt, 'f', 2, 64)
			fmt.Fprintf(&sb, `<VOUCHER REMOTEID="t-%s" VCHTYPE="Receipt" ACTION="Create"><DATE>%s</DATE>`+
				`<VOUCHERTYPENAME>Receipt</VOUCHERTYPENAME><VOUCHERNUMBER>%s</VOUCHERNUMBER>`+
				`<PARTYLEDGERNAME>%s</PARTYLEDGERNAME><PERSISTEDVIEW>Accounting Voucher View</PERSISTEDVIEW>`+
				`<ALLLEDGERENTRIES.LIST><LEDGERNAME>Cash</LEDGERNAME><ISDEEMEDPOSITIVE>Yes</ISDEEMEDPOSITIVE><AMOUNT>-%s</AMOUNT></ALLLEDGERENTRIES.LIST>`+
				`<ALLLEDGERENTRIES.LIST><LEDGERNAME>%s</LEDGERNAME><ISDEEMEDPOSITIVE>No</ISDEEMEDPOSITIVE><AMOUNT>%s</AMOUNT></ALLLEDGERENTRIES.LIST>`+
				`</VOUCHER>`, v.no, v.date, v.no, v.party, a, v.party, a)
		}
		f.mu.Unlock()
	}
	sb.WriteString(`</TALLYMESSAGE></DATA></BODY></ENVELOPE>`)
	w.Write([]byte(sb.String()))
}

func ymdDaysAgo(n int) string { return time.Now().AddDate(0, 0, -n).Format("20060102") }

func TestIncrementalCatchesBackdatedEditedDeleted(t *testing.T) {
	dir := t.TempDir()
	oldBase := BASE_DIR
	oldFrom, oldTo, oldHist, oldComp := FROM_DATE, TO_DATE, HIST_FROM, CUR_COMPANY
	BASE_DIR = dir
	ft := &fakeTally{}
	ln, err := net.Listen("tcp", fmt.Sprintf("%s:%d", HOST, PORT))
	if err != nil {
		t.Skipf("port %d busy: %v", PORT, err)
	}
	srv := httptest.NewUnstartedServer(ft)
	srv.Listener.Close()
	srv.Listener = ln
	srv.Start()
	defer srv.Close()
	t.Cleanup(func() {
		BASE_DIR = oldBase
		FROM_DATE, TO_DATE, HIST_FROM, CUR_COMPANY = oldFrom, oldTo, oldHist, oldComp
		SYNC_MODE, INC_FROM, INC_SKIP, HIST_ONLY = "incremental", "", false, false
	})
	FROM_DATE = ymdDaysAgo(60)
	TO_DATE = time.Now().AddDate(0, 3, 0).Format("20060102")
	HIST_FROM = FROM_DATE // purani history pehle hi padhi ja chuki
	CUR_COMPANY = "Test Co"

	// Pehla sync: books 20 se 5 din pehle tak. Aakhri entry aaj se pehle.
	d20, d15, d10, d5 := ymdDaysAgo(20), ymdDaysAgo(15), ymdDaysAgo(10), ymdDaysAgo(5)
	ft.set([]fakeVch{
		{"R1", d20, "Party A", 1000},
		{"R2", d15, "Party B", 2000},
		{"R3", d5, "Party C", 500},
	})
	run := func(mode string) []map[string]string {
		INC_DAYS_OK = map[string]bool{}
		INC_WALK_OK, HIST_ONLY = false, false
		SYNC_MODE = mode
		INC_FROM, INC_SKIP = planRun(mode, CUR_COMPANY)
		if INC_SKIP {
			INC_SKIP, HIST_ONLY, INC_FROM = false, true, ""
		}
		fresh := dedupVouchers(dayBookRoute())
		rows := fresh
		if mode == "incremental" {
			if c, ok := loadVCache(); ok {
				rows = mergeCache(c, fresh)
			}
		}
		if err := saveVCache(vcache{Company: CUR_COMPANY, LastDate: maxVoucherYMD(rows), Vouchers: rows}); err != nil {
			t.Fatal(err)
		}
		return rows
	}
	first := run("full")
	if len(first) != 3 {
		t.Fatalf("full sync: want 3 vouchers, got %d", len(first))
	}

	// Tally me badlav: peeche ki date me nayi entry, R2 ka amount badla, R1 delete.
	ft.set([]fakeVch{
		{"R2", d15, "Party B", 2500},
		{"R4", d10, "Party D", 700},
		{"R3", d5, "Party C", 500},
	})
	got := run("incremental")

	byNo := map[string][]map[string]string{}
	for _, r := range got {
		byNo[pick(r, "vouchernumber")] = append(byNo[pick(r, "vouchernumber")], r)
	}
	if len(byNo["R1"]) != 0 {
		t.Errorf("deleted R1 still in the books")
	}
	if len(byNo["R4"]) != 1 {
		t.Errorf("backdated R4: want 1, got %d", len(byNo["R4"]))
	}
	if len(byNo["R2"]) != 1 {
		t.Fatalf("edited R2: want exactly 1 copy, got %d", len(byNo["R2"]))
	}
	if r2 := byNo["R2"][0]; !strings.Contains(r2["_ledgers"]+pick(r2, "amount"), "2500") {
		t.Errorf("edited R2 kept the old amount: amount=%q ledgers=%q", pick(r2, "amount"), r2["_ledgers"])
	}
	if len(got) != 3 {
		t.Errorf("want 3 vouchers after incremental, got %d", len(got))
	}
}

func TestPlanRunLookback(t *testing.T) {
	if got := lookbackStart("20261224"); got != "20261101" {
		t.Errorf("lookbackStart(24 Dec) = %s, want 20261101", got)
	}
	if got := lookbackStart("20261203"); got != "20261030" {
		t.Errorf("lookbackStart(3 Dec) = %s, want 20261030 (35 days)", got)
	}
	if !dueAutoFull("", "20261224") || !dueAutoFull("20261217", "20261224") || dueAutoFull("20261220", "20261224") {
		t.Errorf("dueAutoFull weekly rule broken")
	}
}
