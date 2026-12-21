package main

import "net/http"

// mapping.go - "kaun sa field kahan se aaya".
//
// Guide ka niyam: har import/export ke saath mapping dikhe - source field se
// Tally field tak - taaki Rajiv khud jaanch sake ki app ne kya padha aur kya
// likha. Ye file wahi table rakhti hai. Do hisse hain:
//
//   readMapping()  - Tally ke jawab se app ke field tak (sync, books, balances)
//   lastWriteMapping() - aakhri voucher me jo bheja, wo (sirf write build me)
//
// Tag naam wahi hain jo Tally bhejta hai (uppercase) aur jo app padhta hai
// (lowercase keys). Ye table code se banayi gayi hai, haath se nahi: har line
// ke saath wo jagah likhi hai jahan wo field padhi jaati hai, taaki dono
// alag na ho jayein.

// mapRow: likhe hue voucher ki ek line (write build me journal me jaati hai).
type mapRow struct {
	Source string `json:"source"`
	Tally  string `json:"tally"`
	Value  string `json:"value"`
	Note   string `json:"note,omitempty"`
}

type mappingRow struct {
	Area   string `json:"area"`   // Voucher / Ledger / Stock item / Company
	Source string `json:"source"` // Tally's own tag or attribute
	App    string `json:"app"`    // the field Munimji keeps
	Where  string `json:"where"`  // where it is read, in plain words
	Note   string `json:"note,omitempty"`
}

// readMapping: jo app Tally se padhta hai.
func readMapping() []mappingRow {
	return []mappingRow{
		{"Voucher", "DATE / VCHDATE", "date", "voucher date", "Tally sends one or the other"},
		{"Voucher", "VOUCHERTYPENAME / VCHTYPE", "type", "voucher type as Tally has it", ""},
		{"Voucher", "VOUCHERNUMBER", "no", "voucher number as Tally has it", ""},
		{"Voucher", "PARTYLEDGERNAME / LEDGERNAME", "party", "the party on the voucher", ""},
		{"Voucher", "AMOUNT", "amount", "voucher amount", ""},
		{"Voucher", "NARRATION", "narration", "narration", ""},
		{"Voucher", "ALLLEDGERENTRIES.LIST / LEDGERNAME", "ledgers[].name", "each ledger line", ""},
		{"Voucher", "ALLLEDGERENTRIES.LIST / AMOUNT", "ledgers[].amount", "each ledger line's amount", ""},
		{"Voucher", "GUID / ALTERID", "id / revision", "used to tell one voucher from another and to spot changes", ""},
		{"Ledger", "NAME (attribute or LEDGERNAME)", "ledger name", "the exact name used when writing a voucher", ""},
		{"Ledger", "PARENT / PARENTGROUP", "group", "ledger group", ""},
		{"Ledger", "CLOSINGBALANCE", "closing balance", "closing balance, read as Tally sends it", ""},
		{"Stock item", "NAME / STOCKITEMNAME", "item", "stock item name", ""},
		{"Stock item", "CLOSINGBALANCE / CLOSINGQTY", "qty", "closing quantity", ""},
		{"Company", "NAME / COMPANYNAME", "company", "the company Tally has open", ""},
		{"Company", "STARTINGFROM / ENDINGAT", "period", "the company's period in Tally", ""},
	}
}

// mappingHandler: screen ke liye.
func mappingHandler(w http.ResponseWriter, r *http.Request) {
	rows := readMapping()
	out := map[string]interface{}{"read": rows}
	if wm := lastWriteMapping(); len(wm) > 0 {
		out["last_write"] = wm
	}
	writeJSON(w, out)
}
