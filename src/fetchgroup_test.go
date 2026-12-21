package main

// 1.140: group aur ledger, COLLECTION + FETCH se. Fixtures haath se likhe hue
// hain - asli Tally sirf Rajiv ke PC par hai.

import (
	"strings"
	"testing"
)

const groupFetchReply = `<ENVELOPE><BODY><DATA><COLLECTION>
<GROUP NAME="Bank Accounts"><PARENT>Current Assets</PARENT><CLOSINGBALANCE>1070000.00 Cr</CLOSINGBALANCE></GROUP>
<GROUP NAME="Current Assets"><PARENT>Primary</PARENT><CLOSINGBALANCE>0.00 Dr</CLOSINGBALANCE></GROUP>
<GROUP NAME="Capital Account"><PARENT>Primary</PARENT></GROUP>
<GROUP NAME="Indirect Expenses"><PARENT> </PARENT><CLOSINGBALANCE>12000.00 Dr</CLOSINGBALANCE></GROUP>
</COLLECTION></DATA></BODY></ENVELOPE>`

func TestGroupFetchReply(t *testing.T) {
	parents, closing := parseGroupFetchReply(groupFetchReply)
	if parents["Bank Accounts"] != "Current Assets" {
		t.Fatalf("Bank Accounts came back as %q", parents["Bank Accounts"])
	}
	// "Primary" aur khaali - dono root hain, dono khaali rehte hain.
	if parents["Current Assets"] != "" || parents["Indirect Expenses"] != "" {
		t.Fatalf("a root marker must come back blank, got %q and %q",
			parents["Current Assets"], parents["Indirect Expenses"])
	}
	// Top-level group list me rehta hai - warna har ledger ka group "list me
	// nahi mila" lagta hai.
	if _, ok := parents["Capital Account"]; !ok {
		t.Error("a top-level group must stay in the list")
	}
	if closing["Bank Accounts"] != "1070000.00 Cr" {
		t.Fatalf("the closing balance was not read: %v", closing)
	}
	if _, ok := closing["Capital Account"]; ok {
		t.Error("a group that sent no balance must not get one")
	}
}

func TestLedgerFetchReply(t *testing.T) {
	reply := `<ENVELOPE><BODY><DATA><COLLECTION>
<LEDGER NAME="Sample Bank"><PARENT>Bank Accounts</PARENT></LEDGER>
<LEDGER NAME="Ungrouped A"><PARENT></PARENT></LEDGER>
<LEDGER NAME="Kotak"><PARENT>Primary</PARENT></LEDGER>
</COLLECTION></DATA></BODY></ENVELOPE>`
	m := parseLedgerFetchReply(reply)
	if m["sample bank"] != "Bank Accounts" {
		t.Fatalf("Sample Bank came back as %q", m["sample bank"])
	}
	if _, ok := m["ungrouped a"]; ok {
		t.Error("a ledger with no parent is not a ledger with a group")
	}
	if _, ok := m["kotak"]; ok {
		t.Error("a root marker is not a group name")
	}
}

func TestFetchRequestsAskForWhatWorkingToolsAskFor(t *testing.T) {
	g := groupsByFetchRequest()
	for _, want := range []string{"<TYPE>Group</TYPE>", "Name", "Parent", "Nature",
		"IsRevenue", "IsDeemedPositive", "AffectsGrossProfit", "OpeningBalance", "ClosingBalance"} {
		if !strings.Contains(g, want) {
			t.Errorf("the group fetch request does not ask for %s", want)
		}
	}
	if strings.Contains(g, "<REPORT") {
		t.Error("the group fetch is a collection, not a report - it must not carry a REPORT")
	}
	if p := auditTDL(g); len(p) > 0 {
		t.Errorf("group fetch: %v", p)
	}
	l := ledgerParentsByFetchRequest()
	if !strings.Contains(l, "<TYPE>Ledger</TYPE>") || !strings.Contains(l, "Parent") {
		t.Error("the ledger fetch request must ask a Ledger for Name and Parent")
	}
	if p := auditTDL(l); len(p) > 0 {
		t.Errorf("ledger fetch: %v", p)
	}
	if err := validateTallyRequest(g); err != nil {
		t.Errorf("group fetch does not pass the pre-send check: %v", err)
	}
	if err := validateTallyRequest(l); err != nil {
		t.Errorf("ledger fetch does not pass the pre-send check: %v", err)
	}
}
