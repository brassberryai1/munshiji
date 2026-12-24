package main

import "testing"

func TestBuildForecast(t *testing.T) {
	deb := Outstanding{Basis: "bills", Parties: []Party{
		{Name: "A", Total: 1000, Bills: []BillEntry{
			{Bill: "S1", Amount: 600, DueDate: "26-Dec-2026"}, // week 1
			{Bill: "S2", Amount: 400, DueDate: "10-Dec-2026"}, // overdue 14 d
		}},
		{Name: "B", Total: 900, Bills: []BillEntry{
			{Bill: "S3", Amount: 500, DueDate: "20270123"},    // day 30 -> last week
			{Bill: "S4", Amount: 300, DueDate: "28-Feb-2027"}, // later
			{Bill: "On account", Amount: 100},                 // no due date
		}},
		{Name: "C", Total: 250}, // party-wise only, no bills
		{Name: "D", Total: 0, Bills: []BillEntry{{Bill: "S5", Amount: 0, DueDate: "26-Dec-2026"}}}, // Nil
	}}
	cred := Outstanding{Parties: []Party{
		{Name: "X", Total: 2000, Bills: []BillEntry{{Bill: "P1", Amount: 2000, DueDate: "02-Jan-2027"}}}, // week 2
	}}
	cb := []NameAmt{{Name: "Cash", Amount: 1000, Exact: 1000}, {Name: "Bank", Amount: 500, Exact: 500.5}}
	fc := buildForecast(deb, cred, cb, "20261224")
	in := fc["in"].(fcSide)
	out := fc["out"].(fcSide)
	if in.Next30 != 1100 || in.Next30N != 2 || in.Overdue != 400 || in.Later != 300 || in.NoDue != 350 || in.NoDueN != 2 {
		t.Fatalf("in wrong: %+v", in)
	}
	if out.Next30 != 2000 || out.Next30N != 1 {
		t.Fatalf("out wrong: %+v", out)
	}
	if in.OverdueTop[0].DaysOut != 14 || in.Upcoming[0].Bill != "S1" || in.Upcoming[1].Bill != "S3" {
		t.Fatalf("lists wrong: %+v %+v", in.Upcoming, in.OverdueTop)
	}
	w := fc["weeks"].([]fcWeek)
	if len(w) != 4 || w[0].In != 600 || w[1].Out != 2000 || w[3].In != 500 || w[3].To != "20270123" {
		t.Fatalf("weeks wrong: %+v", w)
	}
	if w[0].Closing != 2100.5 || w[1].Closing != 100.5 || w[3].Closing != 600.5 {
		t.Fatalf("running closing wrong: %+v", w)
	}
	if fc["closing"] != 600.5 || fc["net"] != -900.0 || fc["has_due_dates"] != true {
		t.Fatalf("totals: closing %v net %v", fc["closing"], fc["net"])
	}

	// Koi due date nahi: forecast "khaali" kehta hai, 0 nahi gadhta.
	fc2 := buildForecast(Outstanding{Parties: []Party{{Name: "C", Total: 250}}}, Outstanding{}, nil, "20261224")
	if fc2["has_due_dates"] != false {
		t.Fatalf("has_due_dates should be false")
	}
	if _, ok := fc2["closing"]; ok {
		t.Fatalf("closing must be absent without cash/bank")
	}
	if fc2["weeks"].([]fcWeek)[0].Closing != 0 {
		t.Fatalf("no closing without cash/bank")
	}
}
