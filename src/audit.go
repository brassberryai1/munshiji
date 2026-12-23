package main

// 1.302: the audit log.
//
// One line per voucher XML that this PC showed the owner or handed to Tally,
// in the order it happened, appended to audit-log.jsonl in the app's own data
// folder. It records what was shown and what was sent, never a figure that was
// invented here: the line carries the XML's own SHA-256 and its byte length, so
// a later copy of the same voucher can be compared byte for byte.
//
// It is an append-only file in our own folder. It never talks to Tally and it
// is never rewritten - a log that can be edited is not a log.

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const auditFile = "audit-log.jsonl"

type auditRec struct {
	At      string `json:"at"`       // when, to the second
	Kind    string `json:"kind"`     // shown_in_queue | sent_to_tally | refused
	Entry   string `json:"entry"`    // the phone entry's id, when there is one
	VchType string `json:"vch_type"` // Sales, Receipt, ...
	No      string `json:"no"`
	Party   string `json:"party"`
	Amount  string `json:"amount"`
	Bytes   int    `json:"bytes"`
	SHA256  string `json:"sha256"`
	Refused string `json:"refused,omitempty"` // why it was refused, when it was
	WriteOn bool   `json:"write_on"`          // was the write path on at that moment
	BuildAt string `json:"build"`
	Note    string `json:"note,omitempty"`
	Ledgers int    `json:"ledgers,omitempty"`
	Items   int    `json:"items,omitempty"`
}

var auditMu sync.Mutex

func auditPath() string { return filepath.Join(privateDir(), auditFile) }

func auditHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// auditAppend writes one line. A failure here must never stop the owner's work,
// so it returns the error and the caller decides - the queue keeps answering
// even if the log cannot be written.
func auditAppend(rec auditRec) error {
	auditMu.Lock()
	defer auditMu.Unlock()
	if rec.At == "" {
		rec.At = time.Now().Format("2006-01-02 15:04:05")
	}
	if rec.BuildAt == "" {
		rec.BuildAt = AppVersion
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(privateDir(), 0755); err != nil {
		return err
	}
	f, err := os.OpenFile(auditPath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(append(b, '\n')); err != nil {
		return err
	}
	return f.Sync()
}

// auditTail returns the newest n records, newest last. A line that cannot be
// read is skipped, not fatal: a half-written last line must not hide the rest.
func auditTail(n int) []auditRec {
	auditMu.Lock()
	defer auditMu.Unlock()
	f, err := os.Open(auditPath())
	if err != nil {
		return nil
	}
	defer f.Close()
	var all []auditRec
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var r auditRec
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			continue
		}
		all = append(all, r)
	}
	if n > 0 && len(all) > n {
		all = all[len(all)-n:]
	}
	return all
}

// auditSeen: the queue is polled while the owner looks at a row, so the same
// XML would be logged again every few seconds. One line per entry per XML.
var auditSeenMu sync.Mutex
var auditSeen = map[string]bool{}

func auditOnce(rec auditRec) {
	key := rec.Kind + "|" + rec.Entry + "|" + rec.SHA256
	auditSeenMu.Lock()
	if auditSeen[key] {
		auditSeenMu.Unlock()
		return
	}
	auditSeen[key] = true
	auditSeenMu.Unlock()
	_ = auditAppend(rec)
}
