package main

// 1.230: Tally ne bheja hua opening ledger row tak pahunchta hai - parser se
// le kar opening rows tak, teeno jagah.

import "testing"

func TestOpeningTravelsFromTheReplyToTheRow(t *testing.T) {
	xml := `<ENVELOPE><BODY><DATA><TALLYMESSAGE>
<LEDGER NAME="Sample Bank"><PARENT>Bank Accounts</PARENT><OPENINGBALANCE>439000.00 Dr</OPENINGBALANCE><CLOSINGBALANCE>-1070000.00</CLOSINGBALANCE></LEDGER>
<LEDGER NAME="Capital Account"><PARENT>Capital Account</PARENT><OPENINGBALANCE>-900000.00</OPENINGBALANCE><CLOSINGBALANCE>-900000.00</CLOSINGBALANCE></LEDGER>
<LEDGER NAME="No Opening Here"><PARENT>Current Assets</PARENT><CLOSINGBALANCE>500.00</CLOSINGBALANCE></LEDGER>
</TALLYMESSAGE></DATA></BODY></ENVELOPE>`
	bals := parseLedgerBalances(xml)
	if len(bals) != 3 {
		t.Fatalf("parsed %d ledgers", len(bals))
	}
	if bals[0].Opening != "439000.00 Dr" {
		t.Fatalf("the parser dropped the opening it read: %q", bals[0].Opening)
	}
	if bals[2].Opening != "" {
		t.Fatalf("a ledger Tally sent no opening for got one anyway: %q", bals[2].Opening)
	}
	rows := balancesAsLedgerRows(bals)
	if rows[0]["openingbalance"] != "439000.00 Dr" {
		t.Fatalf("the opening never reached the ledger row: %v", rows[0])
	}
	if _, ok := rows[2]["openingbalance"]; ok {
		t.Fatalf("a row with no opening got an empty one instead of none: %v", rows[2])
	}
	or := ledgerOpeningRows(rows)
	byName := map[string]OpeningRow{}
	for _, o := range or {
		byName[o.Name] = o
	}
	if !byName["Sample Bank"].Found || byName["Sample Bank"].Side != "Dr" || byName["Sample Bank"].Opening != 439000 {
		t.Fatalf("opening row is wrong: %+v", byName["Sample Bank"])
	}
	if byName["Capital Account"].Side != "Cr" {
		t.Fatalf("a credit opening is shown as %q", byName["Capital Account"].Side)
	}
	if byName["No Opening Here"].Found {
		t.Fatalf("a ledger with no opening was marked found: %+v", byName["No Opening Here"])
	}
	if byName["Sample Bank"].Group != "Bank Accounts" {
		t.Fatalf("the group was lost on the opening row: %q", byName["Sample Bank"].Group)
	}
}
