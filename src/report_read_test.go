package main

// 1.321: report screen se seedha Tally se report padhna - sync ke bina bhi
// Closing Stock aaye. Fixture ek nakli Tally hai jo wahi shakal bhejta hai jo
// Rajiv ka Tally bhejta hai (rajivTB / rajivPL, 1.149 ke test se).

import (
	"net"
	"strings"
	"testing"
)

func TestReadReportNowBringsClosingStockWithoutSync(t *testing.T) {
	stop := stubTally(t, func(body string) string {
		low := strings.ToLower(body)
		if strings.Contains(low, "profit") || strings.Contains(low, "plreport") || strings.Contains(low, "plamt") {
			return rajivPL
		}
		if strings.Contains(low, "ledger") {
			return "<ENVELOPE></ENVELOPE>"
		}
		return tbXML(rajivTB)
	})
	defer stop()

	oldRaw, oldRep := TB_RAW, TALLY_REPORT
	defer func() { TB_RAW, TALLY_REPORT = oldRaw, oldRep }()
	// jis PC ne sync hi nahi kiya - kuch bhi saved nahi
	TB_RAW = ""
	TALLY_REPORT = TallyReport{}

	rep, err := readReportNow()
	if err != nil {
		t.Fatalf("readReportNow: %v", err)
	}
	if !rep.OK {
		t.Fatalf("report not OK: %+v", rep.Notes)
	}
	if !rep.StockRead {
		t.Fatalf("stock was not read from Tally's P&L")
	}
	if !near149(rep.ClosingStock, 6411098.28) {
		t.Fatalf("closing stock = %v, want 6411098.28", rep.ClosingStock)
	}
	if !near149(rep.OpeningStock, 6224951.55) {
		t.Fatalf("opening stock = %v, want 6224951.55", rep.OpeningStock)
	}
	// aur wahi report TALLY_REPORT me bhi baith jaati hai, taaki screen use kare
	if !TALLY_REPORT.OK || !near149(TALLY_REPORT.ClosingStock, 6411098.28) {
		t.Fatalf("TALLY_REPORT was not set from the live read")
	}
}

func TestReadReportNowSaysSoWhenTallyIsNotThere(t *testing.T) {
	if ln, err := net.Listen("tcp", "127.0.0.1:9000"); err != nil {
		t.Skipf("port 9000 is busy (%v) - mock Tally band karke chalao", err)
	} else {
		ln.Close()
	}
	oldRaw, oldRep := TB_RAW, TALLY_REPORT
	defer func() { TB_RAW, TALLY_REPORT = oldRaw, oldRep }()
	TB_RAW = ""
	TALLY_REPORT = TallyReport{}
	// port 9000 par koi Tally nahi
	if _, err := readReportNow(); err == nil {
		t.Fatalf("expected an error when Tally does not answer")
	} else if !strings.Contains(err.Error(), "Tally did not answer") {
		t.Fatalf("error must say Tally did not answer, got: %v", err)
	}
}
