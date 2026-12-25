//go:build write

package main

import (
	"net/http/httptest"
	"os"
	"testing"
)

// The queue answers, and the first time it shows a voucher's XML the audit log
// gets one line for it - not one line per poll.
func TestQueueHandlerWritesAuditOnce(t *testing.T) {
	withTempData(t)
	auditSeenMu.Lock()
	auditSeen = map[string]bool{}
	auditSeenMu.Unlock()
	os.MkdirAll(privateDir(), 0755)
	e := entryFor("Sales")
	in := phoneInbox{Entries: []phoneEntry{e}}
	if err := savePhoneInbox(in); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		w := httptest.NewRecorder()
		queueHandler(w, httptest.NewRequest("GET", "/api/queue", nil))
		if w.Code != 200 {
			t.Fatalf("queue answered %d: %s", w.Code, w.Body.String())
		}
	}
	recs := auditTail(0)
	if len(recs) != 1 {
		t.Fatalf("want one audit line for one XML across three polls, got %d", len(recs))
	}
	if recs[0].Kind != "shown_in_queue" || recs[0].Entry != e.ID || recs[0].SHA256 == "" {
		t.Fatalf("audit line is not what was shown: %+v", recs[0])
	}
	if recs[0].WriteOn {
		t.Fatalf("the audit line must say the write path was off")
	}
}
