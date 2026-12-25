package main

// 1.97: what actually goes up. Prints the exact list, and fails if any
// uploaded file carries a figure that looks like money or a books payload.

import (
	"bytes"
	"compress/gzip"
	"io"
	"regexp"
	"strings"
	"testing"
)

func TestHostUploadContentHasNoFigures(t *testing.T) {
	files, err := hostFiles()
	if err != nil {
		t.Fatalf("hostFiles: %v", err)
	}
	// money as it is printed in this app: a rupee sign, or a "Rs" amount, or a
	// quoted books field such as "amount": 12345
	money := regexp.MustCompile(`(₹\s?[0-9]|\bRs\.?\s?[0-9]{2,}|"(amount|balance|closingbalance|sales_mtd|receivables)"\s*:\s*[0-9])`)
	for _, f := range files {
		// 1.127: exe aur version.json gzip nahi hote - unka apna check neeche.
		if f.raw {
			t.Logf("upload %-24s %7d bytes, sent as it is", f.path, len(f.gz))
			if f.path == "/Munshi.exe" && len(f.gz) < 1<<20 {
				t.Fatalf("the published program is only %d bytes", len(f.gz))
			}
			continue
		}
		zr, err := gzip.NewReader(bytes.NewReader(f.gz))
		if err != nil {
			t.Fatalf("%s: %v", f.path, err)
		}
		raw, _ := io.ReadAll(zr)
		txt := string(raw)
		t.Logf("upload %-24s %7d bytes raw, %6d gzipped", f.path, len(raw), len(f.gz))
		if m := money.FindString(txt); m != "" {
			t.Fatalf("%s carries what looks like a figure (%q) and must not be published", f.path, m)
		}
		// a reference to the sample file in code is fine; a books payload is not
		// a books payload is a JSON object of books fields, not a variable name
		for _, marker := range []string{`"dash":{`, `"dash": {`, `"vouchers":[`, `"vouchers": [`, `"debtors":[`, `"ledger_groups":`} {
			if strings.Contains(txt, marker) {
				t.Fatalf("%s carries a books payload (%s)", f.path, marker)
			}
		}
	}
}

// TestHostListLine: the sentence he will read after pressing Publish.
func TestHostListLine(t *testing.T) {
	files, err := hostFiles()
	if err != nil {
		t.Fatalf("hostFiles: %v", err)
	}
	parts := make([]string, 0, len(files))
	for _, f := range files {
		parts = append(parts, strings.TrimPrefix(f.path, "/")+" "+hostSize(len(f.gz)))
	}
	line := "The phone page is live at https://munshiji-f20b6.web.app. Files sent: " + strings.Join(parts, ", ") + "."
	t.Log(line)
	if strings.Contains(line, "data.js") {
		t.Fatal("the result line names data.js")
	}
	// 1.150: saat page files aur version file - bas. Program ki exe nahi
	// jaati; Google ke free plan par wo 400 deti hai.
	if len(parts) != 11 {
		t.Fatalf("expected 11 files in the line, got %d", len(parts))
	}
	if strings.Contains(line, ".exe") {
		t.Fatalf("the result line names an exe: %s", line)
	}
}
