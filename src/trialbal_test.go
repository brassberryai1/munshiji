package main

import (
	"strings"
	"testing"
)

// Fixture: Tally ke Trial Balance export ki shakal, haath se likhi. Ye us
// shakal ko test karti hai, ye prove nahi karti ki Rajiv ka TallyPrime bilkul
// yahi bhejta hai - wo sirf uski machine par pata chalega.
const tbFixture = `<ENVELOPE><BODY><DATA><TALLYMESSAGE>
<LEDGER NAME="Sundry Debtors">
 <DSPCLDRAMT><DSPCLDRAMTA>100000.00</DSPCLDRAMTA></DSPCLDRAMT>
 <DSPCLCRAMT><DSPCLCRAMTA>0.00</DSPCLCRAMTA></DSPCLCRAMT>
</LEDGER>
<LEDGER NAME="Sample Bank">
 <DSPCLDRAMT><DSPCLDRAMTA>0.00</DSPCLDRAMTA></DSPCLDRAMT>
 <DSPCLCRAMT><DSPCLCRAMTA>1070000.00</DSPCLCRAMTA></DSPCLCRAMT>
</LEDGER>
<LEDGER NAME="Capital Account">
 <DSPCLDRAMT><DSPCLDRAMTA>0.00</DSPCLDRAMTA></DSPCLDRAMT>
 <DSPCLCRAMT><DSPCLCRAMTA>900000.00</DSPCLCRAMTA></DSPCLCRAMT>
</LEDGER>
</TALLYMESSAGE>
<TALLYMESSAGE><DSPACCNAME><DSPDISPNAME>Cash-in-Hand</DSPDISPNAME></DSPACCNAME><DSPCLDRAMT><DSPCLDRAMTA>53000.00</DSPCLDRAMTA></DSPCLDRAMT></TALLYMESSAGE>
</DATA></BODY></ENVELOPE>`

func TestParseTrialBalance(t *testing.T) {
	rows := parseTrialBalance(tbFixture)
	got := map[string]TBRowOne{}
	for _, r := range rows {
		got[r.Name] = r
	}
	if len(rows) != 4 {
		t.Fatalf("want 4 rows, got %d: %+v", len(rows), rows)
	}
	if r := got["Sundry Debtors"]; r.Amount != 100000 || !r.Dr {
		t.Fatalf("debtors: %+v", r)
	}
	if r := got["Sample Bank"]; r.Amount != 1070000 || r.Dr {
		t.Fatalf("bank should be credit 1070000: %+v", r)
	}
	if r := got["Capital Account"]; r.Amount != 900000 || r.Dr {
		t.Fatalf("capital: %+v", r)
	}
	if r := got["Cash-in-Hand"]; r.Amount != 53000 || !r.Dr {
		t.Fatalf("cash: %+v", r)
	}
}

func TestTrialBalanceRequestShape(t *testing.T) {
	CUR_COMPANY = "Sample Traders"
	FROM_DATE, TO_DATE = "20260401", "20270331"
	req := trialBalanceRequest()
	for _, want := range []string{
		`<TYPE>Data</TYPE>`, `<ID>Trial Balance</ID>`,
		`<SVCURRENTCOMPANY>Sample Traders</SVCURRENTCOMPANY>`,
		`<SVFROMDATE>20260401</SVFROMDATE>`, `<SVTODATE>20270331</SVTODATE>`,
	} {
		if !contains(req, want) {
			t.Fatalf("missing %q in request", want)
		}
	}
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }
