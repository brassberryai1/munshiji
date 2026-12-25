package main

import "testing"

// 1.404: party ka sampark (phone, contact, email) Tally se aata hai, aur jo
// Rajiv likhe wo Tally ke upar chalta hai - source har field ke saath.
func TestMergePartyPlaceContact(t *testing.T) {
	saved := PARTY_INFO
	defer func() { PARTY_INFO = saved }()

	PARTY_INFO = map[string]PartyInfo{}
	got := mergePartyPlace("Shree Laxmi Cardmom Co.", PartyPlace{Phone: "9800000000", Contact: "Ramesh", GSTIN: "24AAAAA0000A1Z5"})
	if got.Phone != "9800000000" || got.Src["phone"] != "tally" {
		t.Fatalf("phone from Tally: got %q src %q", got.Phone, got.Src["phone"])
	}
	if got.Contact != "Ramesh" || got.Src["contact"] != "tally" {
		t.Fatalf("contact from Tally: got %q src %q", got.Contact, got.Src["contact"])
	}
	if got.Email != "" {
		t.Fatalf("email: Tally sent none, want empty, got %q", got.Email)
	}
	if got.StateCode != "24" || got.Src["state_code"] != "gstin" {
		t.Fatalf("state code from GSTIN: got %q src %q", got.StateCode, got.Src["state_code"])
	}

	PARTY_INFO = map[string]PartyInfo{"shree laxmi cardmom co.": {Phone: "9811111111", Email: "a@b.in"}}
	got = mergePartyPlace("Shree Laxmi Cardmom Co.", PartyPlace{Phone: "9800000000"})
	if got.Phone != "9811111111" || got.Src["phone"] != "you" {
		t.Fatalf("typed phone should win: got %q src %q", got.Phone, got.Src["phone"])
	}
	if got.Email != "a@b.in" || got.Src["email"] != "you" {
		t.Fatalf("typed email: got %q src %q", got.Email, got.Src["email"])
	}
}
