package main

// 1.221: "Save Tally reply" - ek press me jo Tally se poochha jaata hai, uska
// poora jawab ek folder me. Isi se pata chalta hai ki uski Tally opening,
// stock, group tree aur trial balance me se kya-kya bhejti hai.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type savedReply struct {
	file    string
	what    string
	request string
	bytes   int
	note    string
}

// latestVoucherDay: saved books me sabse aakhri voucher ka din. Na mile to
// aaj. Ye seedha saved data file se padha jaata hai, taaki read-only build me
// bhi chale.
func latestVoucherDay() string {
	raw, err := os.ReadFile(filepath.Join(privateDir(), "hisab-data.json"))
	if err == nil {
		var m struct {
			RecentVouchers []struct {
				DateISO string `json:"date_iso"`
				Date    string `json:"date"`
			} `json:"recent_vouchers"`
			Vouchers []struct {
				DateISO string `json:"date_iso"`
				Date    string `json:"date"`
			} `json:"vouchers"`
		}
		if json.Unmarshal(raw, &m) == nil {
			best := ""
			note := func(iso, human string) {
				d := ymd(iso)
				if len(d) != 8 {
					d = ymd(human)
				}
				if len(d) == 8 && d > best {
					best = d
				}
			}
			for _, v := range m.RecentVouchers {
				note(v.DateISO, v.Date)
			}
			for _, v := range m.Vouchers {
				note(v.DateISO, v.Date)
			}
			if len(best) == 8 {
				return best
			}
		}
	}
	return time.Now().Format("20060102")
}

// daybookInventoryNote: ek line jo seedha batati hai ki is Day Book jawab me
// vouchers ki item lines aayi hain ya nahi - phone ke invoice ka poora sawaal
// yahi hai.
func daybookInventoryNote(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "Day Book reply could not be read back."
	}
	s := string(raw)
	vch := strings.Count(strings.ToUpper(s), "<VOUCHER")
	inv := strings.Count(strings.ToUpper(s), "INVENTORYENTRIES.LIST")
	led := strings.Count(strings.ToUpper(s), "ALLLEDGERENTRIES.LIST")
	items := strings.Count(strings.ToUpper(s), "<STOCKITEMNAME")
	return fmt.Sprintf("Day Book reply: %d voucher tags, %d ledger lines, %d inventory-entry lists, %d stock item names.", vch, led, inv, items)
}

// saveTallyReplies: paanch sawaal, paanch file, ek header jo batata hai kya
// poochha gaya aur kya aaya. Return: folder ka poora path.
func saveTallyReplies() (string, error) {
	stamp := time.Now().Format("20060102-150405")
	dir := filepath.Join(BASE_DIR, PRIVATE_DIR, "Tally-Replies", stamp)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	asks := []struct {
		file string
		what string
		req  string
	}{
		{"1-ledgers-documented.xml", "Ledger list, Tally's documented shape (BELONGSTO Yes, NATIVEMETHOD Name/Parent/OpeningBalance/ClosingBalance)", collExportDoc("Ledgers", "Ledger", []string{"Name", "Parent", "OpeningBalance", "ClosingBalance"})},
		{"2-ledgers-native.xml", "Ledger list, NATIVEMETHOD shape", collExportNative("HisabLedgerBalances", "Ledger", []string{"Name", "Parent", "OpeningBalance", "ClosingBalance"})},
		{"3-ledgers-fetch.xml", "Ledger list, FETCH shape with uppercase field names", collExport("HisabLedgerBalances", "Ledger", "NAME,PARENT,OPENINGBALANCE,CLOSINGBALANCE")},
		{"4-stock-items-documented.xml", "Stock items, documented shape (Name, Parent, BaseUnits, OpeningBalance, OpeningRate, OpeningValue, ClosingBalance, ClosingValue)", collExportDoc("StockItems", "StockItem", []string{"Name", "Parent", "BaseUnits", "OpeningBalance", "OpeningRate", "OpeningValue", "ClosingBalance", "ClosingValue"})},
		{"5-stock-items-fetch.xml", "Stock items, FETCH shape", collExport("HisabStockItems", "StockItem", "NAME,PARENT,BASEUNITS,OPENINGBALANCE,OPENINGRATE,OPENINGVALUE,CLOSINGBALANCE,CLOSINGVALUE")},
		{"6-groups-documented.xml", "Group tree, documented shape", collExportDoc("Groups", "Group", []string{"Name", "Parent"})},
		{"7-groups-fetch.xml", "Group tree, FETCH shape", collExport("HisabGroups", "Group", "NAME,PARENT")},
		{"8-trial-balance.xml", "Trial Balance export", trialBalanceRequest()},
		{"12-ledgers-json.txt", "Ledger list, native JSON reply (TallyPrime 7.x, SVEXPORTFORMAT JSon)", ledgerJsonRequest()},
		{"11-ledgers-fetchlist.xml", "Ledger object export with OPENINGBALANCE in the FETCHLIST", ledgerFetchListRequest()},
		{"9-ledgers-all-fields.xml", "Every ledger field at once (TYPE masters, NATIVEMETHOD *)", collExportDoc("Masters", "masters", []string{"*"})},
		{"10-stock-items-all-fields.xml", "Every stock item field at once (TYPE masters, NATIVEMETHOD *)", mastersTypedRequest("StockItem")},
		// 1.248: Day Book ka asli jawab - usme voucher ki item lines aati hain
		// ya nahi, yahi phone ke invoice ka sawaal hai. Aaj ka din, aur (agar
		// pata ho) sabse aakhri voucher ka din.
		{"13-daybook-lastvoucher.xml", "Day Book for the day of the newest voucher in the last sync, exploded - does a voucher carry AllInventoryEntries?", daybookOnDayXML(latestVoucherDay())},
		{"14-daybook-lastvoucher-plain.xml", "The same day again, plain (no EXPLODEFLAG) - to compare what each shape carries", daybookPlainXML(latestVoucherDay())},
		{"15-daybook-today.xml", "Day Book for today, exploded", daybookOnDayXML(time.Now().Format("20060102"))},
	}
	var got []savedReply
	for _, a := range asks {
		resp, err := tallyPostQuiet(a.req, "text/xml; charset=utf-8", 3*time.Minute)
		note := ""
		if err != nil {
			note = "Tally did not answer: " + firstChars(err.Error(), 160)
			resp = ""
		}
		if strings.TrimSpace(resp) == "" && note == "" {
			note = "Tally answered with an empty body"
		}
		if resp != "" {
			if err := os.WriteFile(filepath.Join(dir, a.file), []byte(resp), 0644); err != nil {
				return dir, err
			}
			// Bade jawab ka ek chhota roop bhi - sirf wahi tags jo kaam ke hain.
			if len(resp) > 200*1024 {
				os.WriteFile(filepath.Join(dir, strings.TrimSuffix(a.file, ".xml")+"-small.txt"), []byte(slimTallyReply(resp)), 0644)
			}
		}
		got = append(got, savedReply{file: a.file, what: a.what, request: a.req, bytes: len(resp), note: note})
	}
	// Header: kya poochha, kya aaya, aur sync log.
	var b strings.Builder
	fmt.Fprintf(&b, "Munimji %s - Tally reply saved %s\n", AppVersion, time.Now().Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&b, "Company: %s\nFolder: %s\n\n", CUR_COMPANY, dir)
	b.WriteString("WHAT WAS ASKED, AND WHAT CAME BACK\n")
	for _, g := range got {
		fmt.Fprintf(&b, "\n--- %s\nWhat: %s\nReply: %d bytes", g.file, g.what, g.bytes)
		if g.note != "" {
			b.WriteString("  (" + g.note + ")")
		}
		b.WriteString("\n")
		if g.bytes > 0 {
			low := strings.ToLower(g.file)
			if strings.Contains(low, "json") {
				b.WriteString("JSON reply: " + jsonFieldsSeen(g.file, dir) + "\n")
			} else if strings.Contains(low, "ledger") || strings.Contains(low, "stock") || strings.Contains(low, "group") {
				b.WriteString("Opening fields Tally actually sent: " + openingFieldsSeen(g.request, g.file, dir) + "\n")
			} else if strings.Contains(low, "daybook") {
				b.WriteString(daybookInventoryNote(filepath.Join(dir, g.file)) + "\n")
			}
		}
	}
	// 1.227: poore book ka hisaab - opening Dr vs Cr, closing Dr vs Cr.
	b.WriteString("\n\nRECONCILIATION ACROSS THE BOOK\n")
	if rec, err := reconFromFile(filepath.Join(dir, "1-ledgers-documented.xml")); err == nil && rec != "" {
		b.WriteString(rec)
	} else {
		b.WriteString("No ledger reply to reconcile in this run.\n")
	}
	b.WriteString("\nWHAT THE APP LAST SAID ABOUT OPENINGS AND BALANCES (sync log)\n")
	for _, l := range SYNC_LOG {
		b.WriteString("  " + l + "\n")
	}
	b.WriteString("\nHOW TO SEND THIS\n")
	b.WriteString("Attach the files from this folder, or send the -small.txt ones if the folder is too big.\n")
	if err := os.WriteFile(filepath.Join(dir, "00-WHAT-WAS-ASKED.txt"), []byte(b.String()), 0644); err != nil {
		return dir, err
	}
	// Ek chhoti manifest bhi, taaki app khud list dikha sake.
	if js, err := json.MarshalIndent(got, "", "  "); err == nil {
		os.WriteFile(filepath.Join(dir, "manifest.json"), js, 0644)
	}
	return dir, nil
}

// openingFieldsSeen: reply ki file me kaun-kaun se opening/balance tag aaye.
func openingFieldsSeen(_ string, file, dir string) string {
	raw, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil {
		return "reply not readable"
	}
	low := strings.ToLower(string(raw))
	var found []string
	for _, tag := range []string{"openingbalance", "openingvalue", "closingbalance", "closingvalue", "openingqty", "parent"} {
		if strings.Contains(low, "<"+tag) {
			found = append(found, tag)
		}
	}
	if len(found) == 0 {
		return "none - Tally sent no opening or balance field in this reply"
	}
	return strings.Join(found, ", ")
}

// reconFromFile: ek ledger reply se poore book ka hisaab.
func reconFromFile(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	open, close, _ := parseLedgerReply(string(raw))
	if len(open) == 0 && len(close) == 0 {
		return "Tally sent no ledger with an opening or a closing in this reply.\n", nil
	}
	var oDr, oCr, cDr, cCr float64
	var noSide int
	for _, v := range open {
		amt, side, ok := parseOpening(v)
		if !ok {
			continue
		}
		switch side {
		case "Dr":
			oDr += amt
		case "Cr":
			oCr += amt
		default:
			noSide++
		}
	}
	for _, v := range close {
		amt, side, ok := parseOpening(v)
		if !ok {
			continue
		}
		switch side {
		case "Dr":
			cDr += amt
		case "Cr":
			cCr += amt
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Ledgers with an opening: %d, with a closing: %d\n", len(open), len(close))
	fmt.Fprintf(&b, "Opening total: Dr %.2f  Cr %.2f  (difference %.2f)\n", oDr, oCr, oDr-oCr)
	fmt.Fprintf(&b, "Closing total: Dr %.2f  Cr %.2f  (difference %.2f)\n", cDr, cCr, cDr-cCr)
	if noSide > 0 {
		fmt.Fprintf(&b, "%d openings came without a Dr/Cr side - those are shown as side not sent, never guessed.\n", noSide)
	}
	b.WriteString("If the opening Dr and Cr totals do not balance, Tally did not send an opening for every ledger.\n")
	return b.String(), nil
}

// jsonFieldsSeen: JSON jawab me kaun-kaun se opening field aaye, aur pehla
// ledger ka example - taaki header padh kar hi pata chale.
func jsonFieldsSeen(file, dir string) string {
	raw, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil {
		return "reply not readable"
	}
	low := strings.ToLower(string(raw))
	var found []string
	for _, k := range []string{"openingbalance", "opening_balance", "closingbalance", "closing_balance", "parent"} {
		if strings.Contains(low, k) {
			found = append(found, k)
		}
	}
	if len(found) == 0 {
		return "no opening or balance field in the JSON reply; first 200 characters: " + firstChars(strings.TrimSpace(string(raw)), 200)
	}
	return strings.Join(found, ", ") + " (full reply in this file)"
}

// mastersTypedRequest: masters collection ek type ke liye - har field ek saath.
func mastersTypedRequest(typ string) string {
	return collExportDoc("Masters", typ, []string{"*"})
}

// slimTallyReply: bade jawab me se sirf kaam ki lines - naam, parent aur
// har balance/opening wala tag.
func slimTallyReply(resp string) string {
	var out strings.Builder
	for _, line := range strings.Split(resp, "\n") {
		l := strings.ToLower(line)
		if strings.Contains(l, "name") || strings.Contains(l, "parent") ||
			strings.Contains(l, "balance") || strings.Contains(l, "opening") ||
			strings.Contains(l, "closing") || strings.Contains(l, "amount") {
			out.WriteString(strings.TrimSpace(line) + "\n")
		}
	}
	if out.Len() == 0 {
		return firstChars(resp, 4000)
	}
	return out.String()
}
