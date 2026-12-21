package main

// 1.152: Firebase ka populateFiles raw content leta hi nahi - har file gzip
// honi chahiye, aur hash bhi gzip bytes ka hona chahiye. Yahi test wahi pakadta
// hai jo Google ne 400 se pakda tha.

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"testing"
)

func TestEveryPublishedFileIsGzipped(t *testing.T) {
	files, err := hostFiles()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if len(f.gz) < 2 || f.gz[0] != 0x1f || f.gz[1] != 0x8b {
			t.Fatalf("%s is not gzip (first bytes %x) - Google refuses it", f.path, f.gz[:2])
		}
		zr, err := gzip.NewReader(bytes.NewReader(f.gz))
		if err != nil {
			t.Fatalf("%s does not open as gzip: %v", f.path, err)
		}
		if _, err := io.ReadAll(zr); err != nil {
			t.Fatalf("%s does not decompress: %v", f.path, err)
		}
		// 1.154: hash gzip kiye hue bytes ka - Firebase ke docs wahi kehte hain.
		zr2, err := gzip.NewReader(bytes.NewReader(f.gz))
		if err != nil {
			t.Fatalf("%s: not gzip: %v", f.path, err)
		}
		raw, err := io.ReadAll(zr2)
		if err != nil {
			t.Fatalf("%s: cannot read back: %v", f.path, err)
		}
		_ = raw
		gzsum := sha256.Sum256(f.gz)
		if hex.EncodeToString(gzsum[:]) != f.hash {
			t.Fatalf("%s: the declared hash is not the SHA-256 of the gzipped bytes", f.path)
		}
	}
}
