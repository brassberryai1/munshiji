//go:build write

package main

// 1.303: the owner's rule - nothing goes into Tally unless he presses the
// button. This file used to prove the automatic path wrote a voucher on its
// own; it now proves the opposite, which is the promise we make him.

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAutoWriteIsGone(t *testing.T) {
	dir := t.TempDir()
	old := BASE_DIR
	BASE_DIR = dir
	defer func() { BASE_DIR = old }()
	os.MkdirAll(filepath.Join(dir, PRIVATE_DIR), 0755)

	// Every switch a person could flip, flipped on: the automatic switch and the
	// button switch. Even so, an entry that arrives must not be written.
	st.mu.Lock()
	st.settings.WriteButton = true
	st.settings.WriteAuto = true
	st.mu.Unlock()

	e := phoneEntry{ID: "auto-gone-01", Type: "receipt", Date: "2026-12-15", Party: "Agarwal & Sons", Amount: 4321.09, Narration: "must not be written"}
	autoWriteEntry(e)

	// Give the old goroutine all the time it could ever want.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if w, ok := alreadyWritten("auto-gone-01"); ok {
			t.Fatalf("an entry was written without the owner pressing the button: %+v", w)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if _, ok := alreadyWritten("auto-gone-01"); ok {
		t.Fatal("an entry was written without the owner pressing the button")
	}
}
