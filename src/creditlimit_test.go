package main

// 1.442: party ki local credit limit. Limit set ho to bill ke baad ka baki
// uske saamne rakha jaata hai; limit na ho to screen saaf kehti hai ki limit
// set nahi hai - 0 dikha kar "limit 0" nahi banaya jaata.

import (
	"os"
	"testing"
)

func TestCreditLimitSaveAndKey(t *testing.T) {
	dir := lockTestSetup(t)
	cl := loadCreditLimits()
	if len(cl.Limits) != 0 {
		t.Fatalf("a fresh book already has limits: %+v", cl.Limits)
	}
	cl.Limits[creditKey("  Debtor   One ")] = 50000
	if err := saveCreditLimits(cl); err != nil {
		t.Fatal(err)
	}
	back := loadCreditLimits()
	if v, ok := creditLimitOf(back, "debtor one"); !ok || v != 50000 {
		t.Fatalf("the limit did not come back: %v %v", v, ok)
	}
	if _, ok := creditLimitOf(back, "Debtor Two"); ok {
		t.Fatal("a party with no limit reported one")
	}
	fi, err := os.Stat(dir + "/credit-limits.json")
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("credit-limits.json is %v (%v), want 0600", fi.Mode().Perm(), err)
	}
}

func TestCreditCheck(t *testing.T) {
	// limit hi nahi
	none := creditCheck(0, false, 20000, 10000)
	if none["warn"] != false || none["limit_set"] != false {
		t.Fatalf("without a limit it warned: %+v", none)
	}
	if none["note"] == "" {
		t.Fatal("without a limit there is no note saying so")
	}
	// limit ke andar
	ok := creditCheck(100000, true, 20000, 10000)
	if ok["warn"] != false || ok["after"].(float64) != 30000 {
		t.Fatalf("a bill inside the limit warned: %+v", ok)
	}
	// limit se aage
	over := creditCheck(25000, true, 20000, 10000)
	if over["warn"] != true || over["over"].(float64) != 5000 {
		t.Fatalf("a bill past the limit did not warn: %+v", over)
	}
	// limit 0 = koi kharidari nahi
	zero := creditCheck(0, true, 0, 100)
	if zero["warn"] != true {
		t.Fatalf("a limit of 0 did not stop a bill: %+v", zero)
	}
	// bilkul seema par - warning nahi
	edge := creditCheck(30000, true, 20000, 10000)
	if edge["warn"] != false {
		t.Fatalf("a bill exactly at the limit warned: %+v", edge)
	}
}

func TestCreditLimitsHandlerRoundTrip(t *testing.T) {
	lockTestSetup(t)
	w := lockPost(t, creditLimitsHandler, map[string]interface{}{"party": "Debtor One", "limit": 75000}, "127.0.0.1:5000")
	if w.Code != 200 {
		t.Fatalf("saving a limit failed: %d %s", w.Code, w.Body.String())
	}
	if v, ok := creditLimitOf(loadCreditLimits(), "debtor one"); !ok || v != 75000 {
		t.Fatalf("the saved limit is %v %v", v, ok)
	}
	// hataana
	w = lockPost(t, creditLimitsHandler, map[string]interface{}{"party": "Debtor One"}, "127.0.0.1:5000")
	if w.Code != 200 {
		t.Fatalf("removing a limit failed: %d", w.Code)
	}
	if _, ok := creditLimitOf(loadCreditLimits(), "debtor one"); ok {
		t.Fatal("the limit was not removed")
	}
	// negative limit mana
	w = lockPost(t, creditLimitsHandler, map[string]interface{}{"party": "X", "limit": -5}, "127.0.0.1:5000")
	if w.Code != 400 {
		t.Fatalf("a negative limit was accepted: %d", w.Code)
	}
}
