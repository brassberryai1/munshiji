package main

import (
	"os"
	"strings"
	"testing"
)

func withTempData(t *testing.T) {
	t.Helper()
	old := BASE_DIR
	dir := t.TempDir()
	BASE_DIR = dir
	t.Cleanup(func() {
		BASE_DIR = old
		os.Remove(auditPath())
	})
}

// The log keeps what was shown, in order, with the XML's own hash and size.
func TestAuditAppendAndTail(t *testing.T) {
	withTempData(t)
	xml := `<ENVELOPE><BODY><VOUCHER VCHTYPE="Sales"></VOUCHER></BODY></ENVELOPE>`
	for i := 0; i < 3; i++ {
		if err := auditAppend(auditRec{Kind: "shown_in_queue", Entry: "e1", VchType: "Sales", No: "GS/1",
			Bytes: len(xml), SHA256: auditHash(xml)}); err != nil {
			t.Fatalf("append %d: %v", i, err)
		}
	}
	got := auditTail(0)
	if len(got) != 3 {
		t.Fatalf("want 3 records, got %d", len(got))
	}
	if got[0].SHA256 != auditHash(xml) || got[0].Bytes != len(xml) {
		t.Fatalf("record lost the XML's identity: %+v", got[0])
	}
	if got[0].At == "" || got[0].BuildAt == "" {
		t.Fatalf("record has no time or build: %+v", got[0])
	}
	tail := auditTail(2)
	if len(tail) != 2 {
		t.Fatalf("tail(2) gave %d", len(tail))
	}
}

// A half-written last line must not hide the lines before it.
func TestAuditSkipsBrokenLine(t *testing.T) {
	withTempData(t)
	if err := auditAppend(auditRec{Kind: "shown_in_queue", Entry: "a"}); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(auditPath(), os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(`{"kind":"sent_to_tally","entry":"b` + "\n")
	f.Close()
	if err := auditAppend(auditRec{Kind: "sent_to_tally", Entry: "c"}); err != nil {
		t.Fatal(err)
	}
	got := auditTail(0)
	if len(got) != 2 {
		t.Fatalf("want 2 readable records, got %d: %+v", len(got), got)
	}
	if got[1].Entry != "c" {
		t.Fatalf("newest record is not the last one written: %+v", got)
	}
}

// The queue is polled; the same XML must be logged once, not every few seconds.
func TestAuditOncePerXML(t *testing.T) {
	withTempData(t)
	auditSeenMu.Lock()
	auditSeen = map[string]bool{}
	auditSeenMu.Unlock()
	rec := auditRec{Kind: "shown_in_queue", Entry: "e9", SHA256: "abc", Bytes: 10}
	for i := 0; i < 5; i++ {
		auditOnce(rec)
	}
	if n := len(auditTail(0)); n != 1 {
		t.Fatalf("want 1 line for one XML, got %d", n)
	}
	rec2 := rec
	rec2.SHA256 = "def"
	auditOnce(rec2)
	if n := len(auditTail(0)); n != 2 {
		t.Fatalf("a changed XML must be its own line, got %d", n)
	}
}

// The log is plain text the owner can open: one JSON object per line.
func TestAuditFileIsLinePerRecord(t *testing.T) {
	withTempData(t)
	auditAppend(auditRec{Kind: "shown_in_queue", Entry: "x"})
	auditAppend(auditRec{Kind: "shown_in_queue", Entry: "y"})
	raw, err := os.ReadFile(auditPath())
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 {
		t.Fatalf("want 2 lines, got %d", len(lines))
	}
	if !strings.HasPrefix(lines[0], "{") || !strings.HasSuffix(lines[0], "}") {
		t.Fatalf("not a JSON object per line: %q", lines[0])
	}
}
