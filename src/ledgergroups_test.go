package main

// 1.131: ODBC se ledger ka parent - TDL ke bina. Fake answer se test, kyunki
// asli Tally sirf uske PC par hai.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeODBC(t *testing.T, body string) {
	t.Helper()
	f := filepath.Join(t.TempDir(), "odbc.json")
	if err := os.WriteFile(f, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HISAB_ODBC_FAKE", f)
}

func TestLedgerParentsFromODBC(t *testing.T) {
	fakeODBC(t, `{"dsns":["TallyODBC64_9000"],"answers":{
		"SELECT $Name, $Parent FROM Ledger":{"ok":true,"count":2,"rows":[
			{"$Name":"Kotak Mahindra Bank","$Parent":"Bank Accounts"},
			{"$Name":"Aditya Enterprise","$Parent":"Sundry Debtors"}]}}}`)
	g, n, note := readLedgerParentsODBC()
	if note != "" {
		t.Fatalf("note should be empty, got %q", note)
	}
	if n != 2 {
		t.Fatalf("want 2 ledgers with a group, got %d", n)
	}
	if g["kotak mahindra bank"] != "Bank Accounts" {
		t.Fatalf("Kotak came back as %q", g["kotak mahindra bank"])
	}
}

func TestLedgerParentsODBCError(t *testing.T) {
	fakeODBC(t, `{"dsns":["TallyODBC64_9000"],"answers":{
		"SELECT $Name, $Parent FROM Ledger":{"ok":false,"error":"Table Ledger not found"}}}`)
	g, n, note := readLedgerParentsODBC()
	if n != 0 || len(g) != 0 {
		t.Fatalf("a failed query must give nothing, got %d", n)
	}
	if !strings.Contains(note, "Table Ledger not found") {
		t.Fatalf("the error must reach the screen, got %q", note)
	}
}

func TestLedgerParentsODBCNoParentColumn(t *testing.T) {
	fakeODBC(t, `{"dsns":["TallyODBC64_9000"],"answers":{
		"SELECT $Name, $Parent FROM Ledger":{"ok":true,"count":1,"rows":[{"$Name":"Kotak Mahindra Bank"}]}}}`)
	if _, n, note := readLedgerParentsODBC(); n != 0 || !strings.Contains(note, "none carried a parent") {
		t.Fatalf("rows without a parent must be reported, got n=%d note=%q", n, note)
	}
}
