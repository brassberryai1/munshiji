//go:build write

// 1.262: statement ki ticked rows ko Tally me likhna - wahi guarded raasta jo
// phone ki entries ke liye hai. Naya darwaza nahi.

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

type scanWriteRow struct {
	Date           string      `json:"date"`
	Narration      string      `json:"narration"`
	Debit          float64     `json:"debit"`
	Credit         float64     `json:"credit"`
	Balance        float64     `json:"balance"`
	HasBal         bool        `json:"has_balance"`
	Occ            int         `json:"occ"` // isi statement me pehle aisi hi kitni lines
	Party          string      `json:"party"`
	Bills          []phoneBill `json:"bills,omitempty"`
	Instrument     string      `json:"instrument,omitempty"`
	InstrumentRef  string      `json:"instrument_ref,omitempty"`
	InstrumentDate string      `json:"instrument_date,omitempty"`
}

// scanWriteHandler: POST /api/scan/write {bank_ledger, rows:[...]}
func scanWriteHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", 405)
		return
	}
	var body struct {
		BankLedger string         `json:"bank_ledger"`
		Rows       []scanWriteRow `json:"rows"`
		Confirm    string         `json:"confirm"`
		Opening    float64        `json:"opening"`
		HasOpen    bool           `json:"has_opening"`
		Closing    float64        `json:"closing"`
		HasClose   bool           `json:"has_closing"`
		StmtDr     float64        `json:"statement_debit"`
		StmtCr     float64        `json:"statement_credit"`
	}
	json.NewDecoder(io.LimitReader(r.Body, 512<<10)).Decode(&body)
	bank := strings.TrimSpace(body.BankLedger)
	if bank == "" {
		writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
			"message": "Choose the bank ledger from Tally first. Nothing was written."})
		return
	}
	if len(body.Rows) == 0 {
		writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
			"message": "No row was ticked, so nothing was written."})
		return
	}
	// 1.263: pehla real statement preview-only. Jab tak wo khud "GO" na bheje,
	// yahan se ek bhi voucher nahi jaata. Jod Munimji ka hai, statement ka nahi.
	var dr, cr float64
	ticked, noParty := 0, 0
	for _, row := range body.Rows {
		if row.Debit > 0 {
			dr += row.Debit
		}
		if row.Credit > 0 {
			cr += row.Credit
		}
		if strings.TrimSpace(row.Party) == "" {
			noParty++
		}
		ticked++
	}
	if strings.TrimSpace(body.Confirm) != "GO" {
		prev := map[string]interface{}{
			"ok": false, "preview": true, "refused": true,
			"rows": ticked, "debit": dr, "credit": cr, "net": cr - dr,
			"no_party": noParty, "bank_ledger": bank,
			"message": fmt.Sprintf("Preview only, nothing was written. %d rows ticked: debit %s, credit %s. These totals are Munimji's own addition of the rows you ticked, not a figure from the statement.",
				ticked, "₹"+inrText(dr), "₹"+inrText(cr)),
		}
		if body.HasOpen && body.HasClose {
			// Statement ki apni opening aur closing se tulna: saari rows
			// milakar (ticked subset se nahi) - warna jod kabhi nahi milta.
			moved := body.Closing - body.Opening
			allNet := body.StmtCr - body.StmtDr
			prev["opening"] = body.Opening
			prev["closing"] = body.Closing
			prev["reconciles"] = absFloat(moved-allNet) < 0.01
			prev["difference"] = absFloat(moved - allNet)
			prev["statement_debit"] = body.StmtDr
			prev["statement_credit"] = body.StmtCr
		}
		if noParty > 0 {
			prev["message"] = prev["message"].(string) + fmt.Sprintf(" %d ticked row(s) have no party yet - they cannot be written until you choose one.", noParty)
		}
		writeJSON(w, prev)
		return
	}
	out := []map[string]interface{}{}
	written, failed := 0, 0
	for _, row := range body.Rows {
		party := strings.TrimSpace(row.Party)
		if party == "" {
			out = append(out, map[string]interface{}{"ok": false, "message": "No party chosen for this row, so nothing was written."})
			failed++
			continue
		}
		if row.Debit == 0 && row.Credit == 0 {
			out = append(out, map[string]interface{}{"ok": false, "message": "This row has no amount."})
			failed++
			continue
		}
		kind := "Receipt" // money in: bank Dr, party Cr
		amount := row.Credit
		if row.Debit > 0 {
			kind = "Payment" // money out: party Dr, bank Cr
			amount = row.Debit
		}
		e := phoneEntry{
			// id row ki apni pehchaan se - ek hi statement line do baar nahi jaati
			// 1.351: poori hash, katI hui nahi. shortEntryID aakhri 8 akshar
			// rakhta tha, to do alag statement lines ek hi id par gir kar ek
			// doosre ko chupchaap badal deti thin.
			ID:   "scan-" + scanRowHash(scanRowID(row)),
			From: "scan", TypedBy: "this PC", TypedAt: nowStamp(), ReceivedAt: nowStamp(),
			Type: kind, TypeKey: strings.ToLower(kind), Date: row.Date, Party: party,
			Amount: amount, Narration: row.Narration, Through: "bank", BankLedger: bank,
			Source: "scan", How: "pc", Bills: row.Bills,
			Instrument: row.Instrument, InstrumentRef: row.InstrumentRef, InstrumentDate: row.InstrumentDate,
		}
		// 1.352: purane build ne is line ko chhote id ("scan-" + aakhri 8 akshar)
		// se journal me likha tha. Naya id poori hash hai, isliye wo purani entry
		// nahi milti thi aur wahi line dobara Tally me chali jaati. Purana id
		// dekho: mil gaya to dobara mat likho - ya to wo pehle likhi ja chuki
		// hai, ya abhi list me padi hai; dono haal me faisla uske haath me.
		if old, ok := legacyScanEntry(row); ok {
			msg := "This line is already in the list from an earlier import (" + old.ID + "), so it was not written again. Review it there."
			if strings.TrimSpace(old.WrittenVoucher) != "" {
				msg = "This line was already written into Tally as voucher " + old.WrittenVoucher + " from an earlier import, so it was not written again."
			} else if old.Done {
				msg = "This line was already finished in the list from an earlier import, so it was not written again."
			}
			out = append(out, map[string]interface{}{"ok": false, "message": msg})
			failed++
			continue
		}
		if err := putScanEntry(e); err != nil {
			out = append(out, map[string]interface{}{"ok": false, "message": "The row could not be saved: " + err.Error()})
			failed++
			continue
		}
		res := writePhoneEntry(e, "button")
		item := map[string]interface{}{"ok": res.OK, "message": res.Message, "voucher": res.VoucherNo}
		if res.OK {
			written++
		} else {
			failed++
		}
		out = append(out, item)
	}
	writeJSON(w, map[string]interface{}{"ok": failed == 0, "written": written, "failed": failed, "results": out})
}

// scanRowID: ek statement line ki sthir pehchaan - tareekh, rakam, vivaran.
// Isse ek hi line dobara likhne par doosra voucher nahi banta.
func scanRowID(row scanWriteRow) string {
	side := "d"
	amt := row.Debit
	if row.Credit > 0 {
		side, amt = "c", row.Credit
	}
	id := row.Date + "|" + side + "|" + strconvAmt(amt) + "|" + strings.TrimSpace(row.Narration)
	// 1.263: balance aur ginti bhi pehchaan me. Balance se ek hi din ki do
	// milti-julti lines alag rehti hain, aur ginti se bilkul ek jaisi do lines
	// bhi alag rehti hain - warna ek debit chup-chaap gayab ho jaati hai.
	if row.HasBal {
		id += "|" + strconvAmt(row.Balance)
	}
	if row.Occ > 0 {
		id += "|#" + strconv.Itoa(row.Occ)
	}
	return id
}

// scanRowHash: poori line ka chhota, sthir nishaan. shortEntryID se nahi -
// wo naam ko kaat deta hai aur do alag lines ek jaise ho sakti hain.
func scanRowHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])[:16]
}

// absFloat: do rakam ke beech ka farq, bina nishaan.
func absFloat(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// putScanEntry: wahi statement line pehle refuse hui thi aur ab party ya
// reference badla hai to purani (bina likhi) entry badal do - warna likhne
// wala raasta "entry badal gayi" kehkar har baar mana karta.
func putScanEntry(e phoneEntry) error {
	phoneInboxMu.Lock()
	in := loadPhoneInboxLocked()
	for i, old := range in.Entries {
		if old.ID == e.ID {
			var err error
			if old.WrittenVoucher == "" && old.WrittenAt == "" && !old.Done && !old.RemovedOnPC && !old.RemovedOnPhone {
				in.Entries[i] = e
				err = savePhoneInbox(in)
			}
			phoneInboxMu.Unlock()
			return err
		}
	}
	phoneInboxMu.Unlock()
	_, err := addPhoneEntry(e)
	return err
}

// legacyScanEntry: 1.352 - is line ka purana (chhota) id journal me hai kya.
// Pehle har scan row ka id "scan-" + shortEntryID(scanRowID(row)) tha; ab poori
// hash hai. Upgrade ke baad wahi statement dobara import karne par purani entry
// nahi milti thi, isliye row dobara likhi ja sakti thi.
func legacyScanEntry(row scanWriteRow) (phoneEntry, bool) {
	legacy := "scan-" + shortEntryID(scanRowID(row))
	if e, ok := phoneEntryByID(legacy); ok {
		return e, true
	}
	return phoneEntry{}, false
}
