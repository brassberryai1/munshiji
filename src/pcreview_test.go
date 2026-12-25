package main

import (
	"strings"
	"testing"
)

func reviewEnv() pcEnv {
	return pcEnv{
		Company:    "Spice House (New) 2023-2026",
		PeriodFrom: "20260401",
		PeriodTo:   "20270331",
		Ledgers: map[string]bool{
			"ramdev traders": true, "sales - local": true, "hdfc bank": true, "cash": true,
		},
		PartyGSTIN:      map[string]string{"ramdev traders": "07ABCDE1234F1Z5"},
		BackupConfirmed: true,
		CashLedger:      "Cash",
	}
}

func entryFor(kind string) phoneEntry {
	return phoneEntry{ID: "e-abc12345", Type: kind, Date: "2026-12-23", Party: "Ramdev Traders",
		Amount: 5000, Through: "bank", BankLedger: "HDFC Bank"}
}

func TestQueueChecksPassOnACompleteEntry(t *testing.T) {
	if !writeBuildForTest {
		t.Skip("needs the write build (-tags write): the read-only build makes no voucher XML")
	}
	row := queueRowFor(entryFor("Sales"), reviewEnv())
	if row.FailCount != 0 || row.WarnCount != 0 || row.Unknown != 0 {
		t.Fatalf("expected a clean row, got fail=%d warn=%d unknown=%d: %+v", row.FailCount, row.WarnCount, row.Unknown, row.Checks)
	}
	// 1.303: eleven now - the bill split against the voucher was added as a
	// warning, and the tab is called "Checks" so no number is claimed twice.
	if len(row.Checks) != 11 {
		t.Fatalf("expected eleven checks, got %d", len(row.Checks))
	}
	if row.XML == "" || row.XMLError != "" {
		t.Fatalf("expected XML, got error %q", row.XMLError)
	}
}

func TestQueueChecksNameAMissingLedger(t *testing.T) {
	env := reviewEnv()
	delete(env.Ledgers, "hdfc bank")
	row := queueRowFor(entryFor("Receipt"), env)
	if row.FailCount != 1 {
		t.Fatalf("expected one failing check, got %d: %+v", row.FailCount, row.Checks)
	}
	for _, c := range row.Checks {
		if c.Status == "fail" && c.Title == "Ledger exists in Tally" {
			if want := "HDFC Bank"; !strings.Contains(c.Detail, want) {
				t.Fatalf("the failing check must name %q, said %q", want, c.Detail)
			}
			return
		}
	}
	t.Fatalf("the ledger check did not fail: %+v", row.Checks)
}

func TestQueueChecksFailOutsideThePeriod(t *testing.T) {
	e := entryFor("Sales")
	e.Date = "2025-12-23"
	row := queueRowFor(e, reviewEnv())
	if row.FailCount == 0 {
		t.Fatalf("a date outside the period must fail: %+v", row.Checks)
	}
}

func TestQueueChecksSayUnknownWhenTallyHasNotSent(t *testing.T) {
	env := pcEnv{Company: "Spice House"}
	row := queueRowFor(entryFor("Sales"), env)
	if row.Unknown == 0 {
		t.Fatalf("with no ledger list and no period, checks must say unknown, not pass: %+v", row.Checks)
	}
}

func TestQueueChecksRefuseAnAlreadyWrittenEntry(t *testing.T) {
	env := reviewEnv()
	env.WrittenIDs = map[string]bool{"e-abc12345": true}
	row := queueRowFor(entryFor("Sales"), env)
	for _, c := range row.Checks {
		if c.Title == "No duplicate reference" && c.Status == "fail" {
			return
		}
	}
	t.Fatalf("an entry already written must fail the duplicate check: %+v", row.Checks)
}

// 1.303: the bill split is compared to the voucher. More than the voucher is a
// warning that names the bills, never a block.
func TestQueueChecksWarnWhenBillsExceedTheVoucher(t *testing.T) {
	e := entryFor("Receipt")
	e.Amount = 1000
	e.Bills = []phoneBill{{Bill: "INV-11", Amount: 700, Type: "Agst Ref"}, {Bill: "INV-12", Amount: 600, Type: "Agst Ref"}}
	row := queueRowFor(e, reviewEnv())
	if row.FailCount != 0 {
		t.Fatalf("a split bigger than the voucher must warn, not fail: %+v", row.Checks)
	}
	if row.WarnCount == 0 {
		t.Fatalf("expected a warning about the split")
	}
	var found bool
	for _, c := range row.Checks {
		if c.Title == "Bill split adds up" {
			found = true
			if c.Status != "warn" {
				t.Fatalf("the split check must warn, got %q", c.Status)
			}
			for _, want := range []string{"INV-11", "INV-12", "1,300"} {
				if !strings.Contains(c.Detail, want) && !strings.Contains(c.Detail, "1300") {
					t.Fatalf("the warning must name %s: %s", want, c.Detail)
				}
			}
		}
	}
	if !found {
		t.Fatal("no bill split check on the row")
	}
}

// A split that fits passes and says the rest goes On Account.
func TestQueueChecksPassWhenBillsFit(t *testing.T) {
	e := entryFor("Receipt")
	e.Amount = 1000
	e.Bills = []phoneBill{{Bill: "INV-11", Amount: 400, Type: "Agst Ref"}}
	row := queueRowFor(e, reviewEnv())
	for _, c := range row.Checks {
		if c.Title == "Bill split adds up" {
			if c.Status != "pass" {
				t.Fatalf("want pass, got %q: %s", c.Status, c.Detail)
			}
			if !strings.Contains(c.Detail, "On Account") {
				t.Fatalf("the pass line must say the rest goes On Account: %s", c.Detail)
			}
			return
		}
	}
	t.Fatal("no bill split check on the row")
}
