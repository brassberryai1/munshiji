package main

// tb4.go - 1.233: chaar column wala Trial Balance, Tally ki apni shakal me.
//
//   Particulars | Opening Balance | Transactions Debit | Transactions Credit | Closing Balance
//
// Group apne ledger ke saath, ledger group ke neeche. Har figure ke saath ye
// bhi likha jaata hai ki wo kahan se aaya, kyunki is screen par teen alag read
// milte hain:
//
//   opening, closing  Tally ki ledger list se (jo wo khud bhejta hai)
//   debit, credit     is sync ke vouchers se - yani Munimji ka apna jod
//
// Isi liye Rajiv ka niyam yahan asli kaam karta hai: opening + debit - credit
// = closing. Jab Tally ka closing humare jode se nahi milta, line par likha
// jaata hai - aur figure chhua nahi jaata.
//
// Teen cheezein yahan kabhi nahi hoti:
//   - koi figure total milane ke liye badla nahi jaata
//   - jo figure Tally ne nahi bheja wo khaali rehta hai (nil), zero nahi
//   - group ka opening/closing uske ledger ka jod hai, to us line par "mil
//     gaya" nahi likha jaata - jod apne aap me milta hai. Group par jo asli
//     baat likhi jaati hai wo ye hai ki Tally ka apna group closing uske
//     ledger ke jod se milta hai ya nahi.

import (
	"fmt"
	"math"
	"strings"
)

type TB4Line struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"`            // "group" | "ledger" | "ungrouped"
	Group string `json:"group,omitempty"` // ledger ka group
	// Opening aur Closing signed hain (Dr plus, Cr minus) - jod ke liye. Screen
	// par taraf alag field se jaati hai, kabhi minus se nahi.
	Opening     *float64 `json:"opening"`
	OpeningSide string   `json:"opening_side,omitempty"`
	// OpeningNotSent: Tally ki ledger list ne is ledger ka opening bheja hi
	// nahi. Screen "not sent" likhti hai, 0 nahi - par jod ke liye use zero
	// hi maana jaata hai, aur check chalta hai taaki wo baat chhupe nahi.
	OpeningNotSent bool     `json:"opening_not_sent,omitempty"`
	Dr             *float64 `json:"dr"`
	Cr             *float64 `json:"cr"`
	Closing        *float64 `json:"closing"`
	ClosingSide    string   `json:"closing_side,omitempty"`
	// Src: har figure kahan se aaya.
	Src map[string]string `json:"src,omitempty"`
	// Check: Rajiv ka niyam is line par - opening + debit - credit = closing.
	// Milta hai to khaali. Nahi milta to wajah usi ke numbers me.
	Check string `json:"check,omitempty"`
	// Note: group line par Tally ke apne closing aur bachchon ke jod ka farq.
	Note string `json:"note,omitempty"`
	// TallyClosing: group ka apna closing jaisa Tally ke Trial Balance export
	// ne bheja (signed). Sirf milane ke liye, dikhane ke liye nahi.
	TallyClosing *float64  `json:"tally_closing,omitempty"`
	TallySide    string    `json:"tally_side,omitempty"`
	Children     []TB4Line `json:"children,omitempty"`
}

type TB4 struct {
	OK    bool      `json:"ok"`
	From  string    `json:"from,omitempty"`
	To    string    `json:"to,omitempty"`
	Lines []TB4Line `json:"lines"`
	// Basis: beech ke do column kahan se aaye - screen ise apne shabdon me
	// likhti hai, taaki koi figure apna aap ko Tally ka na samjhe.
	Basis       string   `json:"basis,omitempty"`
	OpenTotal   *float64 `json:"open_total"`
	DrTotal     *float64 `json:"dr_total"`
	CrTotal     *float64 `json:"cr_total"`
	CloseTotal  *float64 `json:"close_total"`
	GrandCheck  string   `json:"grand_check,omitempty"`
	TallyDr     *float64 `json:"tally_dr"`
	TallyCr     *float64 `json:"tally_cr"`
	Ties        bool     `json:"ties"`
	Gap         float64  `json:"gap"`
	Note        string   `json:"note,omitempty"`
	Groups      int      `json:"groups"`
	GroupSource string   `json:"group_source,omitempty"`
	// Empty: agar chaar column nahi ban paye to wajah - screen usi ko likhti
	// hai, apne shabdon me andaza nahi lagati.
	Empty string `json:"empty_reason,omitempty"`
	// 1.235: opening ka haal - kitne ledger ka opening aaya, aur na aane par
	// kaun si read khaali laut aayi. Screen isi ko likhti hai.
	OpeningsSent  int    `json:"openings_sent"`
	OpeningsTotal int    `json:"openings_total"`
	OpeningsNote  string `json:"openings_note,omitempty"`
	Ledgers       int    `json:"ledgers"`
	Ungrouped     int    `json:"ungrouped"`
}

func f64(v float64) *float64 { x := v; return &x }

// sumLines: bachchon ka jod, sirf tab jab sab ke paas wo figure ho. Ek bhi
// khaali ho to jod khaali - adhoore se bana total jhooth hota hai.
func sumLines(ls []TB4Line, pick func(TB4Line) *float64) *float64 {
	if len(ls) == 0 {
		return nil
	}
	var s float64
	for _, l := range ls {
		v := pick(l)
		if v == nil {
			return nil
		}
		s += *v
	}
	return f64(round2(s))
}

// sideLabel: taraf ka naam. Zero par kuch nahi - jaisa Tally chhapta hai.
func sideLabel(v float64, side string) string {
	if round2(v) == 0 {
		return ""
	}
	if side == "Cr" || side == "cr" {
		return "Cr"
	}
	if side == "Dr" || side == "dr" {
		return "Dr"
	}
	if v < 0 {
		return "Cr"
	}
	return "Dr"
}

// signedBySide: Dr plus, Cr minus. Figure wahi rehta hai, sirf taraf.
func signedBySide(v float64, side string) float64 {
	if strings.EqualFold(strings.TrimSpace(side), "Cr") {
		return -v
	}
	return v
}

// tbMove: ek ledger ka is period ka debit aur credit, jaisa vouchers ne bheja.
type tbMove struct{ dr, cr float64 }

// tbMovements: is sync ke vouchers se har ledger ka debit aur credit.
// complete=false jab kisi voucher ke lines hi nahi aaye - tab beech ke do
// column khaali chhode jaate hain, kyunki jod adhoora hoga aur wo dikhega
// nahi.
func tbMovements(vouchers []VoucherFull) (map[string]tbMove, bool) {
	m := map[string]tbMove{}
	complete := true
	for _, v := range vouchers {
		if len(v.Ledgers) == 0 {
			complete = false
			continue
		}
		for _, l := range v.Ledgers {
			k := strings.ToLower(strings.TrimSpace(l.Name))
			if k == "" {
				continue
			}
			mm := m[k]
			if l.Dr {
				mm.dr += l.Amount
			} else {
				mm.cr += l.Amount
			}
			m[k] = mm
		}
	}
	return m, complete
}

// tb4Ends: ek ledger ka opening aur closing, ek hi taraf ke faisle se.
// Book ka sign pehle hi tay ho chuka hota hai (signs.go, BALANCE_SIGN_FIXED) -
// opening aur closing dono usi par chalte hain, warna ek line ka opening Cr aur
// closing Dr dikhta hai aur niyam har line par fail hota hai.
func tb4Ends(r map[string]string) (open *float64, openSide string, openNotSent bool, close *float64, closeSide string) {
	// Suffix ("Dr"/"Cr") Tally ka apna dawa hai, aur jab book ka sign palta
	// hua hai (BALANCE_SIGN_FIXED) to wo dawa bhi usi convention me hai -
	// isliye suffix wale figure par book ka faisla chalta hai. Bina suffix
	// wala figure pehle hi app ke convention me signed aata hai (Dr plus), to
	// us par koi flip nahi - warna wahi figure do baar palat jaata hai.
	apply := func(v float64, s string, explicit bool) (float64, string) {
		if !explicit {
			// Bina suffix wala figure pehle hi signed hai (Dr plus) - use
			// waisa hi liya jaata hai.
			return round2(v), sideLabel(v, "")
		}
		if BALANCE_SIGN_FIXED {
			switch s {
			case "Dr":
				s = "Cr"
			case "Cr":
				s = "Dr"
			}
		}
		return round2(signedBySide(v, s)), sideLabel(v, s)
	}
	if raw, ok := openingForRow(r); ok {
		if v, s, explicit, ok2 := parseOpeningEx(raw); ok2 {
			signed, ss := apply(v, s, explicit)
			open, openSide = f64(signed), ss
		}
	}
	if raw := strings.TrimSpace(pick(r, "closingbalance", "closing_balance", "closing")); raw != "" {
		if v, s, explicit, ok2 := parseOpeningEx(raw); ok2 {
			signed, ss := apply(v, s, explicit)
			close, closeSide = f64(signed), ss
		}
	}
	// Tally ki list opening tabhi chhodti hai jab wo zero ho. Closing aaya hai
	// to opening zero hai - par wo baat likhi jaati hai, chhupai nahi jaati.
	if open == nil && close != nil {
		open = f64(0)
		openNotSent = true
	}
	return
}

// tb4OpeningCount: kitne ledger ka opening aaya, aur na aane par kya wajah -
// screen ke shabdon ke liye. Yahan kuch anumaan nahi: jo read khaali laut aayi
// wahi likha jaata hai.
func tb4OpeningCount(ledgers []map[string]string, attempts []string) (sent, total int, note string) {
	total = len(ledgers)
	for _, r := range ledgers {
		if strings.TrimSpace(pick(r, "openingbalance", "opening_balance", "openingbal")) != "" {
			sent++
		}
	}
	if total == 0 {
		return 0, 0, ""
	}
	if sent == 0 {
		note = "Tally sent no opening for any of the " + itoa(total) + " ledgers in this copy"
		if len(attempts) > 0 {
			note += " - the opening read " + strings.Join(attempts, "; ")
		}
		return
	}
	if sent < total {
		note = "Tally sent an opening for " + itoa(sent) + " of the " + itoa(total) + " ledgers in this copy; the rest carry none"
	}
	return
}

// tb4GroupsFromLedgers: jab Tally apne group is export me nahi bhejta, group
// wahi hote hain jo uski ledger list ne bheje. Kuch bhi group ke bahar nahi
// chhootta, aur group ka naam bhi apna nahi banaya jaata.
func tb4GroupsFromLedgers(ledgers []map[string]string) []TallyLine {
	var order []string
	byGroup := map[string][]TallyLine{}
	for _, r := range ledgers {
		n := strings.TrimSpace(pick(r, "name", "ledgername"))
		if n == "" {
			continue
		}
		g := strings.TrimSpace(pick(r, "group", "parent", "parentgroup", "primarygroup"))
		if g == "" {
			g = "Tally sent no group for these ledgers"
		}
		if _, ok := byGroup[g]; !ok {
			order = append(order, g)
		}
		byGroup[g] = append(byGroup[g], TallyLine{Name: n})
	}
	out := make([]TallyLine, 0, len(order))
	for _, g := range order {
		out = append(out, TallyLine{Name: g, Children: byGroup[g]})
	}
	return out
}

// buildTB4: Tally ke Trial Balance export (group aur unke ledger), ledger list
// (opening/closing) aur is sync ke vouchers (debit/credit) se chaar column.
func buildTB4(groups []TallyLine, ledgers []map[string]string, vouchers []VoucherFull) TB4 {
	out := TB4{From: FROM_DATE, To: TO_DATE}
	if len(groups) == 0 && len(ledgers) == 0 {
		out.Empty = "Tally sent no group list and no ledger list in this sync, so there is no line to put in the four columns."
	}
	if len(groups) == 0 {
		// Tally ka Trial Balance export group summary ke roop me nahi aaya.
		// Group uski ledger list se - aur wo baat screen par likhi jaati hai.
		groups = tb4GroupsFromLedgers(ledgers)
		out.GroupSource = "Tally's ledger list"
	} else {
		out.GroupSource = "Tally's Trial Balance export"
	}
	mv, moveOK := tbMovements(vouchers)
	if moveOK {
		out.Basis = "Opening and closing are Tally's own. Debit and credit are Munimji's own, added up from the vouchers in this sync."
	} else {
		out.Basis = "Some vouchers came without their ledger lines, so the debit and credit columns are left blank rather than shown short."
	}
	byName := map[string]map[string]string{}
	for _, r := range ledgers {
		if n := strings.ToLower(strings.TrimSpace(pick(r, "name", "ledgername"))); n != "" {
			byName[n] = r
		}
	}
	seen := map[string]bool{}

	for _, g := range groups {
		line := TB4Line{Name: g.Name, Kind: "group", Src: map[string]string{}}
		for _, c := range g.Children {
			ch := TB4Line{Name: c.Name, Kind: "ledger", Group: g.Name, Src: map[string]string{}}
			k := strings.ToLower(strings.TrimSpace(c.Name))
			seen[k] = true
			r := byName[k]
			if r != nil {
				o, os, ons, c, cs := tb4Ends(r)
				ch.Opening, ch.OpeningSide, ch.OpeningNotSent = o, os, ons
				if o != nil {
					if ons {
						ch.Src["opening"] = "Tally sent no opening"
					} else {
						ch.Src["opening"] = "Tally's ledger list"
					}
				}
				ch.Closing, ch.ClosingSide = c, cs
				if c != nil {
					ch.Src["closing"] = "Tally's ledger list"
				}
			}
			// Tally ke Trial Balance export ne is ledger ka closing bheja ho to
			// wahi - aur wo bhi source me likha jaata hai.
			if ch.Closing == nil && (c.Dr != 0 || c.Cr != 0) {
				net := round2(c.Net())
				ch.Closing = f64(net)
				ch.ClosingSide = sideLabel(net, "")
				ch.Src["closing"] = "Tally's Trial Balance export"
			}
			// 1.235: Tally ke Trial Balance export me agar ledger ke chaaron
			// column aaye hain (uski machine par report "Opening / transacted /
			// Closing Balances" par chhapti hai), to opening wahan se - ek hi
			// read, aur Tally ka apna figure. Warna ledger list aur opening
			// read wala raasta.
			if cols, ok := TB_EXPORT_COLS[k]; ok && cols.complete() {
				ch.Opening, ch.OpeningSide = cols.open, sideLabel(deref(cols.open), "")
				ch.OpeningNotSent = false
				ch.Closing, ch.ClosingSide = cols.close, sideLabel(deref(cols.close), "")
				ch.Src = map[string]string{"opening": "Tally's Trial Balance export", "dr": "Tally's Trial Balance export", "cr": "Tally's Trial Balance export", "closing": "Tally's Trial Balance export"}
				ch.Dr, ch.Cr = cols.dr, cols.cr
				ch.Check = tbLineCheck(ch)
				line.Children = append(line.Children, ch)
				continue
			}
			if moveOK {
				mm := mv[k]
				ch.Dr, ch.Cr = f64(round2(mm.dr)), f64(round2(mm.cr))
				if _, ok := mv[k]; ok {
					ch.Src["dr"] = "vouchers in this sync"
					ch.Src["cr"] = "vouchers in this sync"
				} else {
					ch.Src["dr"] = "no voucher in this sync"
					ch.Src["cr"] = "no voucher in this sync"
				}
			}
			ch.Check = tbLineCheck(ch)
			line.Children = append(line.Children, ch)
		}
		// Group ke apne chaar figure Tally ke export me aaye hon to wahi.
		if cols, ok := TB_EXPORT_COLS[strings.ToLower(strings.TrimSpace(g.Name))]; ok && cols.complete() {
			line.Opening, line.OpeningSide = cols.open, sideLabel(deref(cols.open), "")
			line.Dr, line.Cr = cols.dr, cols.cr
			line.Closing, line.ClosingSide = cols.close, sideLabel(deref(cols.close), "")
			line.Src = map[string]string{"opening": "Tally's Trial Balance export", "dr": "Tally's Trial Balance export", "cr": "Tally's Trial Balance export", "closing": "Tally's Trial Balance export"}
			line.Check = tbLineCheck(line)
		} else if len(line.Children) > 0 {
			if v := sumLines(line.Children, func(l TB4Line) *float64 { return l.Opening }); v != nil {
				line.Opening = v
				line.OpeningSide = sideLabel(*v, "")
				line.Src["opening"] = "sum of ledgers"
			}
			if v := sumLines(line.Children, func(l TB4Line) *float64 { return l.Dr }); v != nil {
				line.Dr = v
				line.Src["dr"] = "sum of ledgers"
			}
			if v := sumLines(line.Children, func(l TB4Line) *float64 { return l.Cr }); v != nil {
				line.Cr = v
				line.Src["cr"] = "sum of ledgers"
			}
			if v := sumLines(line.Children, func(l TB4Line) *float64 { return l.Closing }); v != nil {
				line.Closing = v
				line.ClosingSide = sideLabel(*v, "")
				line.Src["closing"] = "sum of ledgers"
			}
		}
		// Group par asli check: Tally ka apna group closing uske ledger ke jod
		// se milta hai ya nahi. Milta hai to kuch nahi likha jaata.
		if g.Dr != 0 || g.Cr != 0 {
			tc := round2(g.Net())
			line.TallyClosing = f64(tc)
			line.TallySide = sideLabel(tc, "")
			if line.Closing != nil && math.Abs(tc-*line.Closing) > 0.01 {
				line.Note = fmt.Sprintf("Tally's own closing for this group is %s %s, but the ledgers under it add up to %s %s. Both are shown as they came; neither is changed.",
					inrText(math.Abs(tc)), line.TallySide, inrText(math.Abs(*line.Closing)), line.ClosingSide)
			}
		}
		if line.Dr != nil || line.Cr != nil || line.Opening != nil || line.Closing != nil || len(line.Children) > 0 {
			out.Lines = append(out.Lines, line)
		}
	}

	// Jo ledger kisi group ke neeche Tally ne nahi rakha, wo gayab nahi hota.
	var orphan []TB4Line
	for _, r := range ledgers {
		n := strings.ToLower(strings.TrimSpace(pick(r, "name", "ledgername")))
		if n == "" || seen[n] {
			continue
		}
		ch := TB4Line{Name: pick(r, "name", "ledgername"), Kind: "ungrouped", Src: map[string]string{}}
		{
			o, os, ons, c, cs := tb4Ends(r)
			ch.Opening, ch.OpeningSide, ch.OpeningNotSent = o, os, ons
			if o != nil {
				if ons {
					ch.Src["opening"] = "Tally sent no opening"
				} else {
					ch.Src["opening"] = "Tally's ledger list"
				}
			}
			ch.Closing, ch.ClosingSide = c, cs
			if c != nil {
				ch.Src["closing"] = "Tally's ledger list"
			}
		}
		if moveOK {
			mm := mv[n]
			ch.Dr, ch.Cr = f64(round2(mm.dr)), f64(round2(mm.cr))
			ch.Src["dr"], ch.Src["cr"] = "vouchers in this sync", "vouchers in this sync"
		}
		ch.Check = tbLineCheck(ch)
		if ch.Opening != nil || ch.Closing != nil {
			orphan = append(orphan, ch)
		}
	}
	if len(orphan) > 0 {
		line := TB4Line{Name: "Ledgers Tally did not put under a group", Kind: "group", Src: map[string]string{}}
		line.Children = orphan
		if v := sumLines(orphan, func(l TB4Line) *float64 { return l.Opening }); v != nil {
			line.Opening, line.OpeningSide = v, sideLabel(*v, "")
			line.Src["opening"] = "sum of ledgers"
		}
		if v := sumLines(orphan, func(l TB4Line) *float64 { return l.Dr }); v != nil {
			line.Dr = v
			line.Src["dr"] = "sum of ledgers"
		}
		if v := sumLines(orphan, func(l TB4Line) *float64 { return l.Cr }); v != nil {
			line.Cr = v
			line.Src["cr"] = "sum of ledgers"
		}
		if v := sumLines(orphan, func(l TB4Line) *float64 { return l.Closing }); v != nil {
			line.Closing, line.ClosingSide = v, sideLabel(*v, "")
			line.Src["closing"] = "sum of ledgers"
		}
		out.Ungrouped = len(orphan)
		out.Lines = append(out.Lines, line)
	}

	for _, l := range out.Lines {
		out.Groups++
		out.Ledgers += len(l.Children)
	}
	out.OpenTotal = sumLines(out.Lines, func(l TB4Line) *float64 { return l.Opening })
	out.DrTotal = sumLines(out.Lines, func(l TB4Line) *float64 { return l.Dr })
	out.CrTotal = sumLines(out.Lines, func(l TB4Line) *float64 { return l.Cr })
	out.CloseTotal = sumLines(out.Lines, func(l TB4Line) *float64 { return l.Closing })
	out.OK = len(out.Lines) > 0
	if !out.OK && out.Empty == "" {
		out.Empty = "Tally's group list and ledger list both came back empty for the four columns."
	}

	// Grand Total par bhi wahi niyam - aur wo bhi usi ke numbers me.
	grand := TB4Line{Opening: out.OpenTotal, Dr: out.DrTotal, Cr: out.CrTotal, Closing: out.CloseTotal}
	out.GrandCheck = tbLineCheck(grand)

	// Tally ke apne do closing side - sirf ye batane ke liye ki uske do column
	// barabar hain ya nahi.
	if TALLY_REPORT.OK {
		out.TallyDr = f64(round2(TALLY_REPORT.TBDr))
		out.TallyCr = f64(round2(TALLY_REPORT.TBCr))
		out.Gap = round2(*out.TallyDr - *out.TallyCr)
		out.Ties = out.Gap == 0
		if !out.Ties {
			out.Note = fmt.Sprintf("Tally's own closing columns do not tie: debit %s and credit %s differ by %s. Both are shown as Tally sent them.",
				inrText(*out.TallyDr), inrText(*out.TallyCr), inrText(math.Abs(out.Gap)))
		}
	}
	if out.CloseTotal != nil && out.TallyDr != nil && out.TallyCr != nil {
		tallyNet := round2(*out.TallyDr - *out.TallyCr)
		if math.Abs(tallyNet-*out.CloseTotal) > 0.01 {
			add := fmt.Sprintf("The ledgers here close at %s %s, Tally's Trial Balance closes at %s %s. The difference is %s.",
				inrText(math.Abs(*out.CloseTotal)), sideLabel(*out.CloseTotal, ""),
				inrText(math.Abs(tallyNet)), sideLabel(tallyNet, ""), inrText(math.Abs(round2(*out.CloseTotal-tallyNet))))
			if out.Note != "" {
				out.Note += " " + add
			} else {
				out.Note = add
			}
		}
	}
	return out
}

func deref(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

// tbLineCheck: opening + debit - credit closing ke barabar hona chahiye. Jo
// figure nahi bheja gaya, uske liye check nahi hota - us par jhooth likhna
// galat hoga.
func tbLineCheck(l TB4Line) string {
	if l.Opening == nil || l.Dr == nil || l.Cr == nil || l.Closing == nil {
		return ""
	}
	want := round2(*l.Opening + *l.Dr - *l.Cr)
	if want == round2(*l.Closing) {
		return ""
	}
	side := func(v float64) string {
		if v >= 0 {
			return "Dr"
		}
		return "Cr"
	}
	return fmt.Sprintf("Does not reconcile: opening %s %s + debit %s - credit %s gives %s %s, but Tally's closing is %s %s.",
		inrText(math.Abs(*l.Opening)), side(*l.Opening), inrText(*l.Dr), inrText(*l.Cr),
		inrText(math.Abs(want)), side(want), inrText(math.Abs(*l.Closing)), side(*l.Closing))
}

func addSrc(m map[string]string, k, v string) map[string]string {
	if m == nil {
		m = map[string]string{}
	}
	m[k] = v
	return m
}
