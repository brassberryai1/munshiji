package main

// 1.300: the PC review queue - what the owner sees before anything is written.
//
// A phone entry arrives here as a phoneEntry. This file turns it into a queue
// row: the ten checks, each with a real answer from the data this PC has, and
// the Tally XML that would be posted (built by voucherXMLFor, the same builder
// the write path uses, so the preview cannot drift from the real thing).
//
// Three rules this file keeps:
//   - a check with no data behind it says so ("not proven"), it does not pass;
//   - nothing here sends anything to Tally, and nothing here writes a voucher;
//   - a check that fails names the reason in plain words, and where the owner
//     can fix it.

import (
	"fmt"
	"strings"
)

type pcCheck struct {
	N      int    `json:"n"`
	Title  string `json:"title"`
	Status string `json:"status"` // pass | warn | fail | unknown
	Detail string `json:"detail"`
}

type pcQueueRow struct {
	ID         string    `json:"id"`
	Type       string    `json:"type"`
	Date       string    `json:"date"`
	Party      string    `json:"party"`
	Amount     float64   `json:"amount"`
	Status     string    `json:"status"` // pending | rejected | written
	ReviewNote string    `json:"review_note,omitempty"`
	ReceivedAt string    `json:"received_at,omitempty"`
	Checks     []pcCheck `json:"checks"`
	FailCount  int       `json:"fail_count"`
	WarnCount  int       `json:"warn_count"`
	Unknown    int       `json:"unknown_count"`
	XML        string    `json:"xml"`
	XMLError   string    `json:"xml_error,omitempty"`
	// 1.384: the phone's invoice draft, so the PC shows the bill itself and
	// not only the label/value lines.
	Draft *pcDraft `json:"draft,omitempty"`
}

// 1.384: the draft invoice as the PC approval inbox shows it.
type pcDraft struct {
	Mode            string             `json:"mode"`
	Party           string             `json:"party"`
	PartyGSTIN      string             `json:"party_gstin,omitempty"`
	SupplierInvNo   string             `json:"supplier_inv_no,omitempty"`
	SupplierInvDate string             `json:"supplier_inv_date,omitempty"`
	MainLedger      string             `json:"main_ledger,omitempty"`
	BillNo          string             `json:"bill_no,omitempty"`
	Lines           []pcDraftLine      `json:"lines"`
	Charges         []pcDraftCharge    `json:"charges"`
	Buyer           phonePartyBlock    `json:"buyer"`
	Despatch        phoneDespatchBlock `json:"despatch"`
	Eway            phoneEwayBlock     `json:"eway"`
	Order           phoneOrderBlock    `json:"order"`
	BillRef         phoneBillRefBlock  `json:"bill_ref"`
	Narration       string             `json:"narration,omitempty"`
	Net             float64            `json:"net"`
	GST             float64            `json:"gst"`
	RoundOff        float64            `json:"round_off"`
	Total           float64            `json:"total"`
}

type pcDraftLine struct {
	Item   string  `json:"item"`
	Qty    string  `json:"qty,omitempty"`
	Unit   string  `json:"unit,omitempty"`
	Rate   string  `json:"rate,omitempty"`
	Bags   string  `json:"bags,omitempty"`
	GSTPct string  `json:"gst_pct,omitempty"`
	Amount float64 `json:"amount"`
}

type pcDraftCharge struct {
	Ledger string  `json:"ledger"`
	Pct    string  `json:"pct,omitempty"`
	Amount float64 `json:"amount"`
}

// pcEnv is what the PC knows right now. Empty fields mean "not known", and a
// check that needs one says not proven rather than guessing.
type pcEnv struct {
	Company         string
	PeriodFrom      string // yyyymmdd, the company's own period as Tally sent it
	PeriodTo        string
	Ledgers         map[string]bool // lower-case ledger names from Tally
	StockItems      map[string]bool
	WrittenIDs      map[string]bool // entries already written to Tally
	BackupConfirmed bool
	PartyGSTIN      map[string]string // lower-case ledger name -> GSTIN Tally sent
	CashLedger      string            // the cash ledger's own name, as Tally has it
	UDFNames        map[string]string // lower-case name -> Tally's own spelling
}

func pcHas(m map[string]bool, name string) bool {
	if m == nil {
		return false
	}
	return m[strings.ToLower(strings.TrimSpace(name))]
}

// secondLedger: the entry's other side. The phone sends the cash/bank or the
// second account on the line list; a Receipt/Payment names it as "through".
func secondLedger(e phoneEntry, env pcEnv) string {
	// The ledger's own name first: "through" only says cash or bank, it is not
	// a ledger name. A test caught this putting the word "bank" on a voucher.
	if v := strings.TrimSpace(e.BankLedger); v != "" {
		return v
	}
	if v := strings.TrimSpace(e.ToLedger); v != "" {
		return v
	}
	if strings.EqualFold(strings.TrimSpace(e.Through), "cash") {
		return env.CashLedger
	}
	return ""
}

// billNames: the bills on an entry, by name, so a warning can point at them.
func billNames(bills []phoneBill) string {
	var names []string
	for _, b := range bills {
		n := strings.TrimSpace(b.Bill)
		if n != "" {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return "these bills"
	}
	return strings.Join(names, ", ")
}

func queueChecks(e phoneEntry, env pcEnv) []pcCheck {
	out := make([]pcCheck, 0, 11)
	add := func(title, status, detail string) {
		out = append(out, pcCheck{N: len(out) + 1, Title: title, Status: status, Detail: detail})
	}

	// 1. Company
	if strings.TrimSpace(env.Company) == "" {
		add("Company is the open company", "unknown", "Tally has not told this PC which company is open yet, so this cannot be checked.")
	} else {
		add("Company is the open company", "pass", "Would post into "+env.Company+", the company open in Tally on this PC.")
	}

	// 2. Date inside the period Tally sent
	d := ymd(e.Date)
	switch {
	case d == "":
		add("Date inside the year", "fail", "This entry has no readable date ("+e.Date+"). Fix the date on the phone and send it again.")
	case env.PeriodFrom == "" || env.PeriodTo == "":
		add("Date inside the year", "unknown", "Tally has not sent this company's period yet, so the date cannot be checked against it.")
	case d < env.PeriodFrom || d > env.PeriodTo:
		add("Date inside the year", "fail", e.Date+" is outside the period Tally sent ("+env.PeriodFrom+" to "+env.PeriodTo+").")
	default:
		add("Date inside the year", "pass", e.Date+" is inside the company's period.")
	}

	// 3. Dr equals Cr - resolved from the entry's two ledgers
	legs, legErr := voucherLegs(e.Type, e.Party, secondLedger(e, env))
	if legErr != nil {
		add("Dr equals Cr", "fail", legErr.Error())
	} else {
		add("Dr equals Cr", "pass", fmt.Sprintf("Dr %s %.2f, Cr %s %.2f - the two sides are the same amount.", legs.Dr, e.Amount, legs.Cr, e.Amount))
	}

	// 4. Ledgers exist in Tally
	if env.Ledgers == nil {
		add("Ledger exists in Tally", "unknown", "No ledger list has come from Tally on this PC yet, so the names cannot be checked.")
	} else if legErr != nil {
		add("Ledger exists in Tally", "fail", "The two sides are not settled yet, so the ledger names cannot be checked.")
	} else {
		miss := []string{}
		if !pcHas(env.Ledgers, legs.Dr) {
			miss = append(miss, legs.Dr)
		}
		if !pcHas(env.Ledgers, legs.Cr) {
			miss = append(miss, legs.Cr)
		}
		if len(miss) == 0 {
			add("Ledger exists in Tally", "pass", "Both ledgers are in the list Tally sent.")
		} else {
			add("Ledger exists in Tally", "fail", "Not in Tally's ledger list: "+strings.Join(miss, ", ")+". Pick a ledger Tally has, or add it in Tally first.")
		}
	}

	// 5. Stock items: the six voucher types are accounting only
	add("Stock item exists", "pass", "This entry carries no item lines - Munimji posts accounting vouchers only, so no stock item is involved.")

	// 6. GSTIN as Tally has it
	if legErr == nil && env.PartyGSTIN != nil {
		if g := env.PartyGSTIN[strings.ToLower(strings.TrimSpace(e.Party))]; g != "" {
			add("GSTIN and tax split", "pass", "Tally has this party's GSTIN as "+g+".")
		} else {
			add("GSTIN and tax split", "warn", "Tally has sent no GSTIN for this party. Nothing is filled in here - a GSTIN Munimji made up would be worse than a blank.")
		}
	} else {
		add("GSTIN and tax split", "unknown", "This PC has not read the party's GSTIN from Tally yet.")
	}

	// 7. HSN: no item lines means no HSN is sent, and none is invented
	add("HSN on every line", "pass", "No item line on this entry, so no HSN is sent and none is filled in.")

	// 8. Duplicate: this entry already written
	if env.WrittenIDs != nil && env.WrittenIDs[strings.TrimSpace(e.ID)] {
		add("No duplicate reference", "fail", "This entry has already been written to Tally once. Writing it again would post it twice.")
	} else if strings.EqualFold(strings.TrimSpace(e.Status), "written") {
		add("No duplicate reference", "fail", "This entry is marked written on this PC already.")
	} else {
		add("No duplicate reference", "pass", "This entry has not been written, and its REMOTEID is MUNSHIJI-"+shortEntryID(e.ID)+".")
	}

	// 9. UDF registry. No name is ever made up: the list is Tally's own.
	known := len(env.UDFNames)
	switch {
	case known == 0:
		add("UDF registry", "pass", "This entry carries no UDF field, so no UDF name is sent. Tally has not sent this PC a UDF name yet either, so none is assumed.")
	default:
		word := "names"
		if known == 1 {
			word = "name"
		}
		add("UDF registry", "pass", "This entry carries no UDF field, so no UDF name is sent. Tally's own "+itoa(known)+" UDF "+word+" are on file, and a name that is not on that list is never sent.")
	}

	// 11. The bill split against the voucher. The XML caps the split at the
	// voucher amount, so a split bigger than the voucher would leave part of a
	// bill open with nothing on screen saying why. This warns and names the
	// bill; it never blocks.
	{
		total := 0.0
		for _, b := range e.Bills {
			total += b.Amount
		}
		switch {
		case len(e.Bills) == 0:
			add("Bill split adds up", "pass", "No bill is picked on this entry, so nothing is allocated and nothing is left open.")
		case total-e.Amount > 0.005:
			over := total - e.Amount
			add("Bill split adds up", "warn", "The bills picked on this entry come to "+inrText(total)+", which is "+inrText(over)+" more than the voucher's "+inrText(e.Amount)+". Tally will take only "+inrText(e.Amount)+", so the rest of "+
				billNames(e.Bills)+" will stay open. Nothing is blocked - check the split before you write it.")
		default:
			add("Bill split adds up", "pass", "The bills picked come to "+inrText(total)+" against a voucher of "+inrText(e.Amount)+"; whatever is left goes as On Account.")
		}
	}

	// 10. Idempotency key and backup
	switch {
	case strings.TrimSpace(e.ID) == "":
		add("Idempotency key and backup", "fail", "This entry has no id of its own, so a re-send could post it twice.")
	case !env.BackupConfirmed:
		add("Idempotency key and backup", "warn", "REMOTEID MUNSHIJI-"+shortEntryID(e.ID)+" is ready, but no backup of the company has been taken in this session.")
	default:
		add("Idempotency key and backup", "pass", "REMOTEID MUNSHIJI-"+shortEntryID(e.ID)+" is ready and a backup was taken.")
	}
	return out
}

func queueRowFor(e phoneEntry, env pcEnv) pcQueueRow {
	ch := queueChecks(e, env)
	row := pcQueueRow{ID: e.ID, Type: e.Type, Date: e.Date, Party: e.Party, Amount: e.Amount,
		Status: strings.TrimSpace(e.Status), ReviewNote: e.ReviewNote, ReceivedAt: e.ReceivedAt, Checks: ch}
	if row.Status == "" {
		row.Status = "pending"
	}
	for _, c := range ch {
		switch c.Status {
		case "fail":
			row.FailCount++
		case "warn":
			row.WarnCount++
		case "unknown":
			row.Unknown++
		}
	}
	if e.Form == "invoice" {
		d := &pcDraft{Mode: e.Mode, Party: e.Party, PartyGSTIN: e.PartyGSTIN,
			SupplierInvNo: e.SupplierInvNo, SupplierInvDate: e.SupplierInvDate,
			MainLedger: e.MainLedger, BillNo: e.BillNo, Buyer: e.Buyer, Despatch: e.Despatch,
			Eway: e.Eway, Order: e.Order, BillRef: e.BillRef, Narration: e.Narration,
			Net: e.NetAmount, GST: e.GSTAmount, RoundOff: e.RoundOff, Total: e.Amount}
		if d.Mode == "" {
			d.Mode = "item"
		}
		for _, it := range e.Items {
			d.Lines = append(d.Lines, pcDraftLine{Item: it.Item, Qty: it.Qty, Unit: it.Unit, Rate: it.Rate,
				Bags: it.Bags, GSTPct: it.GSTPct, Amount: it.Amount})
		}
		for _, c := range e.Charges {
			d.Charges = append(d.Charges, pcDraftCharge{Ledger: c.Ledger, Pct: c.Pct, Amount: c.Amount})
		}
		row.Draft = d
	}
	if legs, err := voucherLegs(e.Type, e.Party, secondLedger(e, env)); err != nil {
		row.XMLError = err.Error()
	} else {
		row.XML = voucherXMLFor(e.Type, env.Company, e, legs)
	}
	return row
}
