//go:build write

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func writeLegacyProfile(t *testing.T, company string) {
	t.Helper()
	if err := os.MkdirAll(spiceDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"name":"Spice House","bank":"HDFC Bank","ac_no":"50100234567890","company":"` + company + `"}`
	if err := os.WriteFile(filepath.Join(spiceDir(), "profile.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Naam badla: Tally me ab sirf naya naam hai, purana nahi. Profile saath aana chahiye.
func TestProfileFollowsARenamedCompany(t *testing.T) {
	withDataDir(t)
	writeLegacyProfile(t, "Spice House")
	saveCompanyList([]string{"Spice House (New)"})
	p := loadSpiceProfileFor("Spice House (New)")
	if p.ACNo != "50100234567890" {
		t.Fatalf("rename ke baad profile nahi aaya: %+v", p)
	}
}

// Doosri company: purana naam abhi bhi Tally me hai, to profile usse nahi milna chahiye.
func TestSecondCompanyDoesNotInheritTheProfile(t *testing.T) {
	withDataDir(t)
	writeLegacyProfile(t, "Spice House")
	saveCompanyList([]string{"Spice House", "Munimji Traders"})
	p := loadSpiceProfileFor("Munimji Traders")
	if p.ACNo != "" || p.Bank != "" {
		t.Fatalf("doosri company ko purana profile mil gaya: %+v", p)
	}
}

// Jis case ne 15:58 par pakda: pehle adopt, phir teesri company maange.
func TestAdoptedProfileIsNotHandedToALaterCompany(t *testing.T) {
	withDataDir(t)
	writeLegacyProfile(t, "Spice House")
	saveCompanyList([]string{"Spice House"})
	if a := loadSpiceProfileFor("Spice House"); a.ACNo != "50100234567890" {
		t.Fatalf("pehli company ne profile nahi liya: %+v", a)
	}
	saveCompanyList([]string{"Spice House", "Munimji Traders"})
	if b := loadSpiceProfileFor("Munimji Traders"); b.ACNo != "" {
		t.Fatalf("baad me aayi company ko profile mil gaya: %+v", b)
	}
}
