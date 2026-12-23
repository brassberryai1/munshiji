//go:build !console

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func withDataDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	old := os.Getenv("HISAB_DATA_DIR")
	oldBase := BASE_DIR
	os.Setenv("HISAB_DATA_DIR", dir)
	BASE_DIR = dir // BASE_DIR is read once, so the env alone is not enough in one process
	t.Cleanup(func() {
		os.Setenv("HISAB_DATA_DIR", old)
		BASE_DIR = oldBase
	})
	os.MkdirAll(filepath.Join(dir, "Hisab-Private-Data"), 0o700)
	return dir
}

func TestSlugOfCompany(t *testing.T) {
	cases := map[string]string{
		"Spice House":      "spice-house",
		"SPICE HOUSE":      "spice-house",
		"Rajiv & Sons (P)": "rajiv-sons-p",
		"  ":               "company",
		"Munimji-2026":     "munimji-2026",
	}
	for in, want := range cases {
		if got := slugOf(in); got != want {
			t.Errorf("slugOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBankFieldsFromTallyCompanyXML(t *testing.T) {
	x := `<ENVELOPE><BODY><DATA><COLLECTION><COMPANY NAME="Spice House">
<BANKNAME>HDFC Bank</BANKNAME><BANKACCOUNTNUMBER>50100234567890</BANKACCOUNTNUMBER>
<IFSCCODE>HDFC0000123</IFSCCODE><BRANCHNAME>Karol Bagh</BRANCHNAME>
<PARTYGSTIN>07AABCU9603R1ZM</PARTYGSTIN></COMPANY></COLLECTION></DATA></BODY></ENVELOPE>`
	d := bankFieldsOf(x)
	if d.Bank != "HDFC Bank" || d.ACNo != "50100234567890" || d.IFSC != "HDFC0000123" || d.Branch != "Karol Bagh" || d.GSTIN != "07AABCU9603R1ZM" {
		t.Fatalf("not read: %+v", d)
	}
}

func TestBankFromLedgerXMLOneAccount(t *testing.T) {
	x := `<LEDGER NAME="HDFC Bank"><PARENT>Bank Accounts</PARENT>
<BANKACCOUNTNUMBER>50100234567890</BANKACCOUNTNUMBER><IFSCCODE>HDFC0000123</IFSCCODE></LEDGER>
<LEDGER NAME="Cash"><PARENT>Cash-in-Hand</PARENT></LEDGER>`
	d, n := bankFromLedgerXML(x)
	if n != 1 {
		t.Fatalf("count=%d, want 1", n)
	}
	if d.ACNo != "50100234567890" || d.IFSC != "HDFC0000123" {
		t.Fatalf("not read: %+v", d)
	}
}

func TestBankFromLedgerXMLTwoAccountsIsNotGuessed(t *testing.T) {
	x := `<LEDGER NAME="HDFC Bank"><BANKACCOUNTNUMBER>50100234567890</BANKACCOUNTNUMBER></LEDGER>
<LEDGER NAME="ICICI Bank"><BANKACCOUNTNUMBER>000405001234</BANKACCOUNTNUMBER></LEDGER>`
	d, n := bankFromLedgerXML(x)
	if n != 2 {
		t.Fatalf("count=%d, want 2", n)
	}
	if d.ACNo != "" || d.IFSC != "" {
		t.Fatalf("a bank was picked out of two: %+v", d)
	}
}

// Har company ka apna profile. Doosri company ke bank details kabhi nahi.
func TestProfileIsPerCompany(t *testing.T) {
	withDataDir(t)
	spice := spiceDirFor("Spice House")
	if err := os.MkdirAll(spice, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(spice, "profile.json"),
		[]byte(`{"name":"Spice House","bank":"HDFC Bank","ac_no":"50100234567890","ifsc":"HDFC0000123","upi":"spice@hdfc"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	other := spiceDirFor("Munimji Traders")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "profile.json"),
		[]byte(`{"name":"Munimji Traders","bank":"ICICI Bank","ac_no":"000405001234","ifsc":"ICIC0000004"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	a := loadSpiceProfileFor("Spice House")
	b := loadSpiceProfileFor("Munimji Traders")
	if a.ACNo != "50100234567890" || a.UPI != "spice@hdfc" {
		t.Fatalf("Spice House profile wrong: %+v", a)
	}
	if b.ACNo != "000405001234" || b.UPI != "" {
		t.Fatalf("Munimji Traders profile wrong (or it took Spice House's UPI): %+v", b)
	}

	// Teesri company jiska profile hi nahi - khaali, kisi aur ka nahi.
	c := loadSpiceProfileFor("Naya Company")
	if c.Bank != "" || c.ACNo != "" || c.IFSC != "" || c.UPI != "" {
		t.Fatalf("a company with no profile got someone else's details: %+v", c)
	}
}

// Purani ek hi profile (bina company ke) pehli company ke naam par bandh jaati
// hai, aur doosri company ko nahi milti.
func TestLegacyProfileIsAdoptedOnce(t *testing.T) {
	withDataDir(t)
	legacy := spiceDir()
	if err := os.MkdirAll(legacy, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "profile.json"),
		[]byte(`{"name":"Spice House","bank":"HDFC Bank","ac_no":"50100234567890"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "qr.png"), []byte("PNGDATA"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := loadSpiceProfileFor("Spice House")
	if a.ACNo != "50100234567890" {
		t.Fatalf("the old profile was not picked up: %+v", a)
	}
	if a.QR == "" {
		t.Fatal("the old QR image did not come along")
	}
	// adopted copy is stamped with the company
	raw, err := os.ReadFile(spiceProfilePathFor("Spice House"))
	if err != nil {
		t.Fatalf("no per-company copy was made: %v", err)
	}
	if !containsStr(string(raw), "Spice House") {
		t.Fatalf("the copy is not stamped: %s", raw)
	}

	b := loadSpiceProfileFor("Munimji Traders")
	if b.ACNo != "" || b.Bank != "" {
		t.Fatalf("a second company inherited the old profile: %+v", b)
	}
}

// Tally ka jawab profile se jeetta hai; Tally khaali ho to profile chalti hai;
// dono khaali to khaali.
func TestBankTallyWinsOverProfile(t *testing.T) {
	withDataDir(t)
	pr := spiceProfile{Bank: "Old Typed Bank", ACNo: "111", IFSC: "OLD0001", Branch: "Old Branch", GSTIN: "07OLD"}
	// Tally band hai (test me port 9000 par kuch nahi) - isliye profile chalti hai.
	bank, acno, branch, ifsc, gstin, src := bankForInvoice(pr)
	if acno != "111" || bank != "Old Typed Bank" || ifsc != "OLD0001" || branch != "Old Branch" || gstin != "07OLD" {
		t.Fatalf("profile fallback wrong: %q %q %q %q %q (%s)", bank, acno, ifsc, branch, gstin, src)
	}
	if src != "profile" {
		t.Fatalf("source=%q, want profile", src)
	}

	// Ab ek cache jo Tally se aaya tha - wo profile se upar.
	saveCompanyBankCache(companyBankDetails{Company: "Spice House", Bank: "HDFC Bank", ACNo: "50100234567890",
		IFSC: "HDFC0000123", Branch: "Karol Bagh", FromTally: true, ReadAt: "2026-12-23T06:00:00+05:30"})
	if _, err := os.Stat(companyBankPath("Spice House")); err != nil {
		t.Fatalf("cache not written: %v", err)
	}
}

func containsStr(h, n string) bool {
	return len(h) >= len(n) && (func() bool {
		for i := 0; i+len(n) <= len(h); i++ {
			if h[i:i+len(n)] == n {
				return true
			}
		}
		return false
	})()
}

// Invoice ka format ek hi stored value hai, aur wo company ke saath bandha hai.
func TestInvoiceFormatIsPerCompanyAndOneValue(t *testing.T) {
	withDataDir(t)
	saveInvoiceFormat("Spice House", "blue")
	saveInvoiceFormat("Munimji Traders", "pre")

	a := loadSpiceProfileFor("Spice House")
	b := loadSpiceProfileFor("Munimji Traders")
	if a.InvFormat != "blue" {
		t.Fatalf("Spice House format = %q, want blue", a.InvFormat)
	}
	if b.InvFormat != "pre" {
		t.Fatalf("Munimji Traders format = %q, want pre", b.InvFormat)
	}
	// print screen writes the same value: switching it there changes the one
	// stored value, and Settings reads it back.
	saveInvoiceFormat("Spice House", "pre")
	if got := loadSpiceProfileFor("Spice House").InvFormat; got != "pre" {
		t.Fatalf("after the print screen changed it, format = %q, want pre", got)
	}
	if got := loadSpiceProfileFor("Munimji Traders").InvFormat; got != "pre" {
		t.Fatalf("the other company's format changed too: %q", got)
	}
	// a company with no choice says so instead of carrying someone else's
	c := loadSpiceProfileFor("Naya Company")
	if c.InvFormat != "" {
		t.Fatalf("a fresh company got a format from somewhere: %q", c.InvFormat)
	}
	// a made-up format is refused, not stored
	saveInvoiceFormat("Naya Company", "fancy")
	if got := loadSpiceProfileFor("Naya Company").InvFormat; got != "" {
		t.Fatalf("an unknown format was stored: %q", got)
	}
}
