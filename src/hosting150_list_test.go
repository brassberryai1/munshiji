package main

// 1.150: jo list Google tak jaati hai, wahi yahan print hoti hai. Ye wahi
// proof hai jo publish ke waqt banti hai - bas network ke bina.

import (
	"sort"
	"strings"
	"testing"
)

func TestPublishListSentToGoogle(t *testing.T) {
	files, err := hostFiles()
	if err != nil {
		t.Fatal(err)
	}
	if err := hostCheck(files); err != nil {
		t.Fatalf("the publish would stop on this PC: %v", err)
	}
	var paths []string
	for _, f := range files {
		paths = append(paths, f.path)
	}
	sort.Strings(paths)
	t.Logf("the publish sends %d paths: %s", len(paths), strings.Join(paths, " "))
	for _, p := range paths {
		if strings.HasSuffix(strings.ToLower(p), ".exe") {
			t.Fatalf("an exe is still in the list: %s", p)
		}
	}
	if len(paths) != 11 {
		t.Fatalf("expected 11 paths, got %d", len(paths))
	}
}
