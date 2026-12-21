package main

// 1.139 ke teen fixture aur ek jaanch.
//
// Har test haath se likha hua data leta hai - asli Tally sirf Rajiv ke PC par
// hai. Jo yahan saabit hota hai wo sirf itna hai ki hamara code aise jawab ko
// kaise padhta hai; ye nahi ki uska TallyPrime wahi jawab deta hai.

import (
	"strings"
	"testing"
)

// ---- 1. TDL expression: method par ek $, function par $$ ----------------

func TestReportFieldsUseSingleDollar(t *testing.T) {
	req := parentsReportRequest("Ledger")
	fields := tdlSetFields(req)
	if len(fields) == 0 {
		t.Fatal("the report request carries no field at all")
	}
	var hasName bool
	for _, f := range fields {
		// $$ sirf function par: har $$ wala token audit se guzarta hai, aur
		// method ke naam par ek hi $ hona chahiye.
		if p := auditTDL("<SET>" + f + "</SET>"); len(p) > 0 {
			t.Errorf("field %q: %v", f, p)
		}
		if strings.TrimSpace(f) == "$Name" {
			hasName = true
		}
	}
	if !hasName {
		t.Errorf("the name field should be $Name, fields were %q", fields)
	}
	if !strings.Contains(req, "<SET>if $$IsEqual:$Parent:$$SysName:Primary then \"\" else $Parent</SET>") {
		t.Errorf("the parent field should be the expression both working tools use, got %q", fields)
	}
}

func TestTDLAuditCatchesFunctionUsedAsMethod(t *testing.T) {
	bad := `<FIELD NAME="Fld01"><SET>$$Name</SET></FIELD>`
	p := auditTDL(bad)
	if len(p) != 1 || !strings.Contains(p[0], "$$Name") {
		t.Fatalf("$$Name must be caught, got %v", p)
	}
	good := `<FIELD NAME="Fld02"><SET>if $$IsEmpty:$Parent then "" else $Parent</SET></FIELD>`
	if p := auditTDL(good); len(p) != 0 {
		t.Fatalf("a function call with $$ must pass, got %v", p)
	}
}

func TestTDLAuditCatchesMethodUsedAsFunction(t *testing.T) {
	if p := auditTDL(`<SET>$IsEmpty:$Name</SET>`); len(p) != 1 {
		t.Fatalf("a function with one $ must be caught, got %v", p)
	}
}

func TestEveryGeneratorPassesTDLAudit(t *testing.T) {
	fields := []Field{{"Name", "$Name"}, {"Parent", "$Parent"}, {"Closing", "$ClosingBalance"}}
	reqs := map[string]string{
		"parents report (Ledger)": parentsReportRequest("Ledger"),
		"parents report (Group)":  parentsReportRequest("Group"),
		"trial balance":           trialBalanceRequest(),
		"native ledger":           collExportNative("List of Ledgers", "Ledger", []string{"Name", "Parent"}),
		"native group":            collExportNative("List of Groups", "Group", []string{"Name", "Parent"}),
		"built-in collection":     builtinColl("List of Accounts"),
		"collExport":              collExport("X", "Ledger", "Name,Parent"),
		"collExportModify":        collExportModify("List of Ledgers", "Ledger", "Name,Parent"),
		"collExportExportData":    collExportExportData("X", "Ledger", "Name,Parent"),
		"customTDLRequest":        customTDLRequest("MyReport", "MyColl", "Ledger", fields),
		"collectionRequest":       collectionRequest("X", "Ledger", []string{"Name", "Parent"}),
		"dataExport":              dataExport("Day Book", ""),
		"builtinRequest":          builtinRequest("Day Book"),
	}
	for name, req := range reqs {
		if p := auditTDL(req); len(p) > 0 {
			t.Errorf("%s: %v", name, p)
		}
		if err := validateTallyRequest(req); err != nil {
			t.Errorf("%s does not pass the pre-send check: %v", name, err)
		}
	}
}

func TestNativeLedgerRequestAsksOnlyForWhatWeKnow(t *testing.T) {
	req := collExportNative("List of Ledgers", "Ledger", []string{"Name", "Parent"})
	if strings.Contains(req, "_PrimaryGroup") {
		t.Error("the ledger collection must not ask for _PrimaryGroup: it is a Group field, not a Ledger one")
	}
	if !strings.Contains(req, "<NATIVEMETHOD>Parent</NATIVEMETHOD>") {
		t.Error("the ledger collection must ask for Parent")
	}
}

// ---- 2. Parent ka rule: root ka nishan vs unresolved parent -------------

func ledgerRows(pairs ...string) []map[string]string {
	var out []map[string]string
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, map[string]string{"name": pairs[i], "parent": pairs[i+1], "closingbalance": "100.00 Dr"})
	}
	return out
}

func TestRootMarkerIsBlankAndNotUnresolved(t *testing.T) {
	// "Primary" asli root ka nishan hai: use unclassified nahi kehna chahiye.
	groups := map[string]string{"Bank Accounts": "Primary", "Sundry Debtors": "Current Assets"}
	led := ledgerRows("Sample Bank", "Primary", "Debtor One", "Sundry Debtors")
	un := markUnresolvedParents(led, groups)
	if _, bad := un["Sample Bank"]; bad {
		t.Errorf("a root marker must not be reported as unresolved, got %v", un)
	}
	if _, bad := un["Debtor One"]; bad {
		t.Errorf("a parent that is in the group list must not be unresolved, got %v", un)
	}
}

func TestUnresolvedParentKeepsItsText(t *testing.T) {
	groups := map[string]string{"Bank Accounts": "Primary"}
	led := ledgerRows("Kotak Mahindra Bank", "Kotak", "Sample Bank", "Bank Accounts")
	un := markUnresolvedParents(led, groups)
	if un["Kotak Mahindra Bank"] != "Kotak" {
		t.Fatalf("the unresolved parent must be reported with its own text, got %v", un)
	}
	if led[0]["parent"] != "Kotak" {
		t.Fatalf("the ledger must keep the group Tally sent, got %q", led[0]["parent"])
	}
	note := unresolvedNote(un)
	if !strings.Contains(note, "Kotak Mahindra Bank") || !strings.Contains(note, "unclassified") {
		t.Fatalf("the note must name the ledger and say it is unclassified, got %q", note)
	}
	if strings.Contains(note, "Sample Bank") {
		t.Fatalf("the note must not name a resolved ledger, got %q", note)
	}
}

func TestNoGroupListMeansNoUnresolvedClaim(t *testing.T) {
	// Group list hi nahi aayi: tab kuch bhi "unresolved" kehna jhooth hoga.
	led := ledgerRows("Kotak Mahindra Bank", "Kotak")
	if un := markUnresolvedParents(led, map[string]string{}); len(un) != 0 {
		t.Fatalf("without a group list nothing may be called unresolved, got %v", un)
	}
	if n := unresolvedNote(map[string]string{}); n != "" {
		t.Fatalf("no unresolved ledgers means no note, got %q", n)
	}
}

func TestUnresolvedNoteReadsProperlyForOne(t *testing.T) {
	n := unresolvedNote(map[string]string{"A": "X"})
	if !strings.Contains(n, "1 ledger carries") {
		t.Fatalf("one ledger should read '1 ledger carries', got %q", n)
	}
}

// ---- 3. Period ke bahar ka voucher -------------------------------------

func TestOutOfPeriodVoucherIsDropped(t *testing.T) {
	rows := []map[string]string{
		{"date": "20260405", "amount": "1000", "narration": "inside"},
		{"date": "20260420", "amount": "2000", "narration": "inside"},
		{"date": "20260331", "amount": "500", "narration": "before the period"},
		{"date": "20270501", "amount": "700", "narration": "after the period"},
	}
	in, out := inRange(rows, "20260401", "20270331")
	if len(in) != 2 {
		t.Fatalf("want 2 vouchers inside the period, got %d", len(in))
	}
	if out != 2 {
		t.Fatalf("want 2 vouchers dropped and counted, got %d", out)
	}
	for _, r := range in {
		if d := r["date"]; d < "20260401" || d > "20270331" {
			t.Fatalf("a voucher outside the period survived: %s", d)
		}
	}
}

// ---- 4. Bade book me collection ka balance nahi ------------------------

func TestBigBookCollectionBalancesAreNotUsed(t *testing.T) {
	rows := ledgerRows("Sample Bank", "Bank Accounts")
	if !rowHasBalance(rows[0]) {
		t.Fatal("the fixture should carry a closing balance to start with")
	}
	got := namesWithoutBalances(rows)
	if !rowHasBalance(got[0]) {
		t.Error("the row must stay a ledger row (the key stays, only the value goes)")
	}
	if _, _, ok := balOf(got[0]["closingbalance"]); ok {
		t.Error("the balance must not be readable after it is set aside")
	}
	if got[0]["name"] != "Sample Bank" {
		t.Error("the name must survive")
	}
}
