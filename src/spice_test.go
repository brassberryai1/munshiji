package main

import (
	"testing"
	"time"
)

// Spice House, 23-Dec-2026: Tally ki raw shakal (Debit = minus).
func TestSpiceHouse321(t *testing.T) {
	resetBookSign()
	var led []map[string]string
	LEDGER_PARENT = map[string]string{}
	add := func(n, g, c string) {
		led = append(led, map[string]string{"name": n, "parent": g, "closingbalance": c})
		LEDGER_PARENT[n] = g
	}
	add("Ramdev Trading Co., Madhavpura", "Sundry Debtors", "-2840025.00")
	add("Shree Laxmi Cardmom Co.", "Sundry Debtors", "-2542978.00")
	add("NISARG, Ahmedabad", "Sundry Debtors", "-1355449.00")
	add("Shree Ganesh Gruh Udyog", "Sundry Debtors", "-275050.00")
	add("Murli Manhor", "Sundry Debtors", "-114251.00")
	add("Bharat Traders", "Sundry Debtors", "-111726.00")
	add("Jai Ambe Papad", "Sundry Debtors", "-58809.00")
	add("Rupam", "Sundry Debtors", "-57677.00")
	add("N. V. Enterprise", "Sundry Debtors", "-51758.00")
	add("Amit Kumar", "Sundry Debtors", "-50594.00")
	add("M. U. TRADERS", "Sundry Debtors", "-49059.00")
	add("Parul Papad", "Sundry Debtors", "-43843.00")
	add("Afzal Usman", "Sundry Debtors", "-43349.00")
	add("Aditya Enterprise", "Sundry Debtors", "-25200.00")
	add("Krima", "Sundry Debtors", "-16067.00")
	add("Mapara", "Sundry Debtors", "-15152.00")
	add("Gayatri", "Sundry Debtors", "-1385.00")
	add("Patel Nanjibhai", "Sundry Debtors", "-562.00")
	add("C0", "Sundry Creditors", "4652605.00")
	add("C1", "Sundry Creditors", "1157575.00")
	add("C2", "Sundry Creditors", "37342.00")
	add("C3", "Sundry Creditors", "1663200.00")
	add("C4", "Sundry Creditors", "293580.00")
	add("C5", "Sundry Creditors", "964856.00")
	add("C6", "Sundry Creditors", "285281.00")
	add("C7", "Sundry Creditors", "11680.00")
	add("C8", "Sundry Creditors", "197440.00")
	add("C9", "Sundry Creditors", "3000.00")
	add("C10", "Sundry Creditors", "185377.50")
	add("C11", "Sundry Creditors", "615468.00")
	add("C12", "Sundry Creditors", "241500.00")
	add("C13", "Sundry Creditors", "338858.00")
	add("C14", "Sundry Creditors", "5435.00")
	add("C15", "Sundry Creditors", "7550.00")
	add("S1", "Sales Accounts", "6257258.79")
	add("S2", "Sales Accounts", "3865756.76")
	add("P0", "Purchase Accounts", "-3407285.00")
	add("P1", "Purchase Accounts", "-733025.00")
	add("P2", "Purchase Accounts", "-318327.90")
	add("P3", "Purchase Accounts", "-3799750.00")
	add("P4", "Purchase Accounts", "-339120.00")
	add("Freight", "Direct Expenses", "-211478.00")
	add("Bags", "Direct Expenses", "-31646.00")
	add("Dalali", "Indirect Expenses", "250.00")
	add("Labour", "Indirect Expenses", "3544.50")
	add("Office", "Indirect Expenses", "450.00")
	add("Packing", "Indirect Expenses", "7105.00")
	add("Round", "Indirect Expenses", "7.98")
	add("Travel", "Indirect Expenses", "-457.64")
	add("Cash", "Cash-in-Hand", "-466652.00")
	add("Furniture", "Fixed Assets", "-35000.00")

	// report columns: Indirect Expenses net Credit hai
	flipTallyLines([]TallyLine{{Name: "Sales Accounts", Cr: 1}, {Name: "Purchase Accounts", Dr: 1}, {Name: "Direct Expenses", Dr: 1}, {Name: "Indirect Expenses", Cr: 1}})
	flip, note := applySignConvention(led)
	if !flip {
		t.Fatalf("not flipped: %s", note)
	}
	for _, r := range led {
		if r["name"] == "Cash" && r["closingbalance"] != "466652.00" {
			t.Fatalf("cash %v", r["closingbalance"])
		}
	}
	// bills gross 1.16 crore
	bills := []map[string]string{{"party": "Ramdev Trading Co., Madhavpura", "amount": "6807845", "billdate": "20260101"}}
	for _, p := range [][2]string{{"Shree Laxmi Cardmom Co.", "2552389"}, {"NISARG, Ahmedabad", "2260211"}} {
		bills = append(bills, map[string]string{"party": p[0], "amount": p[1], "billdate": "20260101"})
	}
	today := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	o := matchLedgerBalances(keepOutstandingGroup(buildOutstanding(bills, today), "sundry debtors"), led, "sundry debtors", true, today)
	sum := 0
	for _, v := range o.Ageing {
		sum += v
	}
	if o.Total != 7652934 || sum != 7652934 || len(o.Parties) != 18 || o.CreditCount != 0 {
		t.Fatalf("total %d ageing %d parties %d credit %d", o.Total, sum, len(o.Parties), o.CreditCount)
	}
	_, c, _, ok := parseStockFromPL("<DSPACCNAME><DSPDISPNAME>Less: Closing Stock</DSPDISPNAME></DSPACCNAME><PLAMT><PLSUBAMT>-6411098.28</PLSUBAMT></PLAMT>")
	if !ok || c != 6411098.28 {
		t.Fatalf("closing stock %v %v", c, ok)
	}
}
