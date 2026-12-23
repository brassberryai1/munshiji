// 1.300: the six voucher types and their XML, compiled in every build.
//
// This file used to carry //go:build write, because it sat next to the sender.
// The builders here only turn an entry into a string: they cannot send
// anything. The review queue needs the same XML to show the owner what would
// be posted, and two copies of a voucher shape is how a wrong sign gets in.
// The sender itself stays behind the write tag in write.go.
//
// Shapes: one TALLYMESSAGE per voucher, one voucher per HTTP request,
// REMOTEID on every voucher, ISDEEMEDPOSITIVE=Yes on the debit side with a
// NEGATIVE amount, No on the credit side with a positive amount, every name
// escaped.

package main

import (
	"fmt"
	"strings"
)

// sixKinds is the menu, in the order the owner gave. Nothing else goes in it.
var sixKinds = []string{"Sales", "Purchase", "Contra", "Receipt", "Payment", "Journal"}

// vchLegs is a voucher's two sides, already resolved to Tally's own ledger
// names (never a name Munimji made up).
type vchLegs struct {
	Dr string // debit side, ISDEEMEDPOSITIVE=Yes, negative amount
	Cr string // credit side, ISDEEMEDPOSITIVE=No, positive amount
}

// kindOf normalises what the entry calls its type.
func kindOf(s string) string {
	t := strings.ToLower(strings.TrimSpace(s))
	for _, k := range sixKinds {
		if strings.ToLower(k) == t {
			return k
		}
	}
	switch t {
	case "sale":
		return "Sales"
	case "buy":
		return "Purchase"
	}
	return ""
}

// voucherLegs places the two ledgers for one type.
//
// party is the party ledger the owner named (Sales, Purchase, Receipt,
// Payment). other is the second ledger: the sales or purchase ledger, the
// cash/bank ledger, the "from"/"to" account on a Contra, or the credit ledger
// on a Journal. On a Contra the "from" account is party and the "to" account
// is other; on a Journal party is the debit ledger and other the credit ledger.
func voucherLegs(kind, party, other string) (vchLegs, error) {
	k := kindOf(kind)
	if k == "" {
		return vchLegs{}, fmt.Errorf("Munimji writes six types: Sales, Purchase, Contra, Receipt, Payment and Journal. This entry is a %s, so nothing was written", strings.TrimSpace(kind))
	}
	party = strings.TrimSpace(party)
	other = strings.TrimSpace(other)
	if other == "" {
		return vchLegs{}, fmt.Errorf("A %s voucher needs two ledgers. The second one is missing, so nothing was written", strings.ToLower(k))
	}
	// A Contra and a Journal carry no party: both sides are accounts.
	if k == "Contra" || k == "Journal" {
		if party == "" {
			return vchLegs{}, fmt.Errorf("A %s voucher needs two ledgers. The first one is missing, so nothing was written", strings.ToLower(k))
		}
	} else if party == "" {
		return vchLegs{}, fmt.Errorf("A %s voucher needs a party. No party was named, so nothing was written", strings.ToLower(k))
	}
	if strings.EqualFold(party, other) {
		return vchLegs{}, fmt.Errorf("The debit and credit cannot be to the same ledger (%s). Nothing was written", party)
	}
	switch k {
	case "Sales":
		return vchLegs{Dr: party, Cr: other}, nil
	case "Purchase":
		return vchLegs{Dr: other, Cr: party}, nil
	case "Receipt":
		// money comes in: cash/bank Dr, party Cr
		return vchLegs{Dr: other, Cr: party}, nil
	case "Payment":
		// money goes out: party Dr, cash/bank Cr
		return vchLegs{Dr: party, Cr: other}, nil
	case "Contra":
		// from -> to: to Dr, from Cr
		return vchLegs{Dr: other, Cr: party}, nil
	case "Journal":
		return vchLegs{Dr: party, Cr: other}, nil
	}
	return vchLegs{}, fmt.Errorf("This entry is a %s. Munimji writes only the six types in its menu, so nothing was written", kind)
}

// voucherXMLFor builds the import envelope for one voucher of any of the six
// types. Same envelope the real write proved on the owner's own Tally: header
// carries TALLYREQUEST only, company travels inside REQUESTDESC's
// STATICVARIABLES, and one voucher per request.
func voucherXMLFor(kind, company string, e phoneEntry, legs vchLegs) string {
	d := ymd(e.Date)
	nar := strings.TrimSpace(e.Narration)
	tag := shortEntryID(e.ID)
	if nar == "" {
		nar = "Phone entry " + tag
	} else {
		nar = nar + " (phone " + tag + ")"
	}
	k := kindOf(kind)
	if k == "" {
		k = strings.TrimSpace(kind)
	}
	// The REMOTEID prefix is an identifier, not a label: it stays MUNSHIJI so a
	// re-send keeps addressing the same voucher after any rename.
	remote := "MUNSHIJI-" + strings.TrimSpace(e.ID)
	msg := fmt.Sprintf(`<TALLYMESSAGE xmlns:UDF="TallyUDF"><VOUCHER REMOTEID="%s" VCHTYPE="%s" ACTION="Create" OBJVIEW="Accounting Voucher View">`+
		`<DATE>%s</DATE><EFFECTIVEDATE>%s</EFFECTIVEDATE><NARRATION>%s</NARRATION><VOUCHERTYPENAME>%s</VOUCHERTYPENAME>`+
		`<ALLLEDGERENTRIES.LIST><LEDGERNAME>%s</LEDGERNAME><ISDEEMEDPOSITIVE>Yes</ISDEEMEDPOSITIVE><AMOUNT>%.2f</AMOUNT></ALLLEDGERENTRIES.LIST>`+
		`<ALLLEDGERENTRIES.LIST><LEDGERNAME>%s</LEDGERNAME><ISDEEMEDPOSITIVE>No</ISDEEMEDPOSITIVE><AMOUNT>%.2f</AMOUNT></ALLLEDGERENTRIES.LIST>`+
		`</VOUCHER></TALLYMESSAGE>`,
		xesc(remote), xesc(k), d, d, xesc(nar), xesc(k),
		xesc(legs.Dr), -e.Amount, xesc(legs.Cr), e.Amount)
	// A voucher with a party names it, so Tally's Day Book and the party's
	// ledger read the way the owner expects. Contra and Journal have none.
	if k != "Contra" && k != "Journal" && legs.Cr != "" {
		party := legs.Cr
		if k == "Purchase" || k == "Payment" {
			party = legs.Dr
		}
		msg = strings.Replace(msg, "<VOUCHERTYPENAME>", "<PARTYLEDGERNAME>"+xesc(party)+"</PARTYLEDGERNAME><VOUCHERTYPENAME>", 1)
	}
	sv := ""
	if company != "" {
		sv = "<STATICVARIABLES><SVCURRENTCOMPANY>" + xesc(company) + "</SVCURRENTCOMPANY></STATICVARIABLES>"
	}
	return `<ENVELOPE><HEADER><TALLYREQUEST>Import Data</TALLYREQUEST></HEADER>` +
		`<BODY><IMPORTDATA><REQUESTDESC><REPORTNAME>Vouchers</REPORTNAME>` + sv +
		`</REQUESTDESC><REQUESTDATA>` + msg + `</REQUESTDATA></IMPORTDATA></BODY></ENVELOPE>`
}

func shortEntryID(id string) string {
	id = strings.TrimSpace(id)
	if len(id) > 8 {
		return id[len(id)-8:]
	}
	if id == "" {
		return "?"
	}
	return id
}
