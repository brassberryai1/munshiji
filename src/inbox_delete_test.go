//go:build !console

package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

// 1.393: "Entries that came from the phone" card ka Delete. Entry list se
// hatni chahiye (read-only aur write dono build me), aur record ?all=1 me
// "deleted on this PC" ke saath bacha rahe.
func inboxIDs(t *testing.T, all bool) map[string]phoneEntry {
	t.Helper()
	url := "/api/phone/inbox"
	if all {
		url += "?all=1"
	}
	rec := httptest.NewRecorder()
	phoneInboxHandler(rec, httptest.NewRequest("GET", url, nil))
	var out struct {
		Entries []phoneEntry `json:"entries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("inbox answer is not JSON: %v: %s", err, rec.Body.String())
	}
	m := map[string]phoneEntry{}
	for _, e := range out.Entries {
		m[e.ID] = e
	}
	return m
}

func removeViaHandler(t *testing.T, id string) map[string]interface{} {
	t.Helper()
	rec := httptest.NewRecorder()
	removeEntryHandler(rec, httptest.NewRequest("POST", "/api/write/remove", strings.NewReader(`{"entry_id":"`+id+`"}`)))
	var out map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("remove answer is not JSON: %v: %s", err, rec.Body.String())
	}
	return out
}

func TestInboxDeleteHidesEntryAndKeepsRecord(t *testing.T) {
	withDataDir(t)

	keep := phoneEntry{ID: "ph-keep-1", Type: "Payment", Date: "2026-11-26", Party: "Malabar Spices", Amount: 176400, Through: "bank"}
	drop := phoneEntry{ID: "ph-drop-1", Type: "Purchase", Date: "2026-12-25", Party: "Abubakar Aadambhai", Amount: 55383, Through: "credit"}
	for _, e := range []phoneEntry{keep, drop} {
		if _, err := addPhoneEntry(e); err != nil {
			t.Fatalf("add %s: %v", e.ID, err)
		}
	}
	if got := inboxIDs(t, false); len(got) != 2 {
		t.Fatalf("%d open entries before delete, want 2", len(got))
	}

	out := removeViaHandler(t, drop.ID)
	if ok, _ := out["ok"].(bool); !ok {
		t.Fatalf("delete refused: %v", out)
	}
	open := inboxIDs(t, false)
	if _, still := open[drop.ID]; still {
		t.Fatal("the deleted entry is still in the open list - Delete would look like it did nothing")
	}
	if _, ok := open[keep.ID]; !ok {
		t.Fatal("Delete took away an entry it was not asked to")
	}
	all := inboxIDs(t, true)
	d, ok := all[drop.ID]
	if !ok {
		t.Fatal("the record of the deleted entry is gone from the Received tab")
	}
	if !d.RemovedOnPC || d.RemovedAtPC == "" {
		t.Fatalf("the record does not say it was deleted on this PC: %+v", d)
	}
}

func TestInboxDeleteUnknownEntryRefused(t *testing.T) {
	withDataDir(t)

	out := removeViaHandler(t, "ph-not-there")
	if ok, _ := out["ok"].(bool); ok {
		t.Fatalf("deleting an entry that is not there said ok: %v", out)
	}
	if msg, _ := out["message"].(string); msg == "" {
		t.Fatal("refusal has no message - the screen would show nothing")
	}
}
