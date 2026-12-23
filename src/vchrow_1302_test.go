package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// 1.302: the recent list is what the phone sees when the full voucher pull is
// not in the file. It must carry the same date field every screen reads and
// the voucher's own lines, or the amount check has nothing to compare.
func TestRecentRowCarriesDateISOAndLines(t *testing.T) {
	row := map[string]string{
		"type":     "GST INVOICE",
		"no":       "GS/1042",
		"date":     "20261128",
		"party":    "Agarwal & Sons",
		"amount":   "24500",
		"_ledgers": "Agarwal & Sons\t24500\tD\nSales\t20762.71\tC\nOutput CGST\t1868.64\tC\nOutput SGST\t1868.65\tC",
		"_items":   "Steel Rod 12mm\t100\t207.6271\t20762.71\tMain\t\tHSN=7214;GST=18",
	}
	lines := vLinesOf(row)
	if len(lines) != 4 {
		t.Fatalf("ledger lines: want 4, got %d", len(lines))
	}
	if !lines[0].Dr || lines[1].Dr {
		t.Fatalf("side not kept: %+v", lines)
	}
	items := vItemsOf(row)
	if len(items) != 1 || items[0].Item != "Steel Rod 12mm" || items[0].HSN != "7214" {
		t.Fatalf("item lines not read: %+v", items)
	}
	vr := VchRow{Type: "GST INVOICE", No: "GS/1042", Date: "28-Nov-2026", DateISO: "2026-11-28",
		Party: "Agarwal & Sons", Amount: 24500, Ledgers: lines, Items: items}
	b, err := json.Marshal(vr)
	if err != nil {
		t.Fatal(err)
	}
	js := string(b)
	for _, want := range []string{`"date_iso":"2026-11-28"`, `"ledgers":[`, `"items":[`} {
		if !strings.Contains(js, want) {
			t.Fatalf("recent row JSON is missing %s: %s", want, js)
		}
	}
}

// A voucher with no lines must not gain empty ones - the phone reads "no lines"
// as "nothing to compare", and an empty array would read as "compared, agreed".
func TestRecentRowOmitsEmptyLines(t *testing.T) {
	b, err := json.Marshal(VchRow{Type: "Receipt", No: "RE/0881", DateISO: "2026-11-28", Amount: 12000})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "ledgers") || strings.Contains(string(b), "items") {
		t.Fatalf("empty lines should be left out: %s", b)
	}
}

// End to end: the payload the PC actually writes must carry date_iso on every
// recent row, and the lines where the voucher has them.
func TestDemoPayloadRecentRowsCarryDateISO(t *testing.T) {
	d := demoPayload()
	rv, ok := d["recent_vouchers"].([]map[string]interface{})
	if !ok || len(rv) == 0 {
		t.Fatalf("no recent_vouchers in the payload")
	}
	withLines := 0
	for i, r := range rv {
		iso, _ := r["date_iso"].(string)
		if iso == "" || len(iso) != 10 {
			t.Fatalf("row %d has no date_iso: %+v", i, r)
		}
		if _, bad := r["ledgers"]; bad {
			withLines++
		}
	}
	if withLines == 0 {
		t.Fatalf("no recent row carried its ledger lines")
	}
	b, _ := json.Marshal(rv[0])
	t.Logf("first recent row: %s", string(b)[:min(240, len(string(b)))])
}
