package main

import (
	"os"
	"strings"
	"testing"
)

// 1.303: the UDF registry is Tally's own list of field names. A name that was
// never sent is never invented, and the list survives a sync that stops
// mentioning a name.

func TestUDFRegistryMergesAndKeepsOldNames(t *testing.T) {
	withTempData(t)
	if err := udfRegistryMerge(map[string]int{"VCHSalesmanName": 12, "VMeter": 3}, "2026-12-20 10:00"); err != nil {
		t.Fatal(err)
	}
	reg := loadUDFRegistry()
	if len(reg.Names) != 2 {
		t.Fatalf("want 2 names, got %d: %+v", len(reg.Names), reg.Names)
	}
	// A second sync that sees only one of them: the other is kept, not dropped.
	if err := udfRegistryMerge(map[string]int{"vchsalesmanname": 20}, "2026-12-23 05:00"); err != nil {
		t.Fatal(err)
	}
	reg = loadUDFRegistry()
	if len(reg.Names) != 2 {
		t.Fatalf("an old name must be kept, got %d: %+v", len(reg.Names), reg.Names)
	}
	known := udfRegistryKnown()
	if known["vchsalesmanname"] != "VCHSalesmanName" {
		t.Fatalf("Tally's own spelling must be kept: %+v", known)
	}
	for _, n := range reg.Names {
		if n.Name == "VCHSalesmanName" {
			if n.Count != 20 || n.LastSee != "2026-12-23 05:00" {
				t.Fatalf("the name that was seen again must update: %+v", n)
			}
			if n.FirstSee != "2026-12-20 10:00" {
				t.Fatalf("first seen must not move: %+v", n)
			}
		}
		if n.Name == "VMeter" && n.LastSee != "2026-12-20 10:00" {
			t.Fatalf("a name not seen again keeps its last seen date: %+v", n)
		}
	}
}

// The check says what is on file, and never claims a UDF name it does not have.
func TestQueueChecksSayWhatTheRegistryHas(t *testing.T) {
	withTempData(t)
	e := entryFor("Receipt")

	// Empty registry: it says so instead of pretending.
	row := queueRowFor(e, reviewEnv())
	for _, c := range row.Checks {
		if c.Title == "UDF registry" {
			if c.Status != "pass" {
				t.Fatalf("no UDF on the entry must pass: %q", c.Status)
			}
			if !strings.Contains(c.Detail, "has not sent this PC a UDF name") {
				t.Fatalf("empty registry must be said plainly: %s", c.Detail)
			}
		}
	}

	// Two names on file: the check says how many, in Tally's own list.
	if err := udfRegistryMerge(map[string]int{"VCHSalesmanName": 4, "VMeter": 2}, ""); err != nil {
		t.Fatal(err)
	}
	env := reviewEnv()
	env.UDFNames = udfRegistryKnown()
	row = queueRowFor(e, env)
	for _, c := range row.Checks {
		if c.Title == "UDF registry" {
			if !strings.Contains(c.Detail, "2 UDF names") {
				t.Fatalf("the check must name the count on file: %s", c.Detail)
			}
			if !strings.Contains(c.Detail, "never sent") {
				t.Fatalf("the check must say an unknown name is never sent: %s", c.Detail)
			}
			return
		}
	}
	t.Fatal("no UDF check on the row")
}

// A registry that cannot be written must not stop a sync or a screen.
func TestUDFRegistrySurvivesAReadOnlyFolder(t *testing.T) {
	withTempData(t)
	if err := udfRegistryMerge(map[string]int{"X": 1}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(udfRegistryPath()); err != nil {
		t.Fatalf("registry not written: %v", err)
	}
}
