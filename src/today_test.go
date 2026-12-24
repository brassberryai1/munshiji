package main

import "testing"

func TestBuildToday(t *testing.T) {
	rows := []bookRow{
		{YMD: "20261224", Bucket: "sales", Amount: 1000, Money: true},
		{YMD: "20261224", Bucket: "bank_receipt", Amount: 400, Money: true},
		{YMD: "20261210", Bucket: "sales", Amount: 2000, Money: true},
		{YMD: "20261110", Bucket: "sales", Amount: 1500, Money: true},
		{YMD: "20261125", Bucket: "sales", Amount: 9999, Money: true}, // pichhle mahine, par 24 ke baad
		{YMD: "20261224", Bucket: "sales", Amount: 777, Money: false}, // money nahi
	}
	cb := []NameAmt{{Name: "Cash", Amount: 5000, Exact: 5000.5}, {Name: "Bank", Amount: -1000, Exact: -1000}}
	td := buildToday(rows, cb, Outstanding{Total: 300}, Outstanding{}, "20261224")
	d := td["today"].(todayBucket)
	if d.Sales != 1000 || d.SalesN != 1 || d.Receipts != 400 {
		t.Fatalf("today wrong: %+v", d)
	}
	m := td["mtd"].(todayBucket)
	p := td["prev_mtd"].(todayBucket)
	if m.Sales != 3000 || p.Sales != 1500 || p.To != "20261124" {
		t.Fatalf("mtd %+v prev %+v", m, p)
	}
	if v := td["change_pct"].(map[string]interface{})["sales"]; v != 100.0 {
		t.Fatalf("change %v", v)
	}
	if td["cash_bank"] != 4000.5 || td["receivables"] != 300 {
		t.Fatalf("cash_bank %v recv %v", td["cash_bank"], td["receivables"])
	}
	if _, ok := td["payables"]; ok {
		t.Fatalf("payables should be absent when nothing came")
	}
	// 31 March: pichhla mahina Feb, uski aakhri tarikh tak.
	td2 := buildToday(nil, nil, Outstanding{}, Outstanding{}, "20270331")
	if td2["prev_mtd"].(todayBucket).To != "20270228" {
		t.Fatalf("feb clamp: %v", td2["prev_mtd"].(todayBucket).To)
	}
}
