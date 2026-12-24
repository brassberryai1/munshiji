package main

// daybookfix.go - Day Book ka proven raasta (v21b se, 9 Dec 2026).
//
// Rajiv ke TallyPrime par Day Book report SVFROMDATE/SVTODATE ignore karti hai
// aur hamesha Tally ki current date deti hai. Lekin SVCURRENTDATE dekar ek din
// maangne par wahi din milta hai. Isliye:
//   1. ek din ka probe - Tally ne date maani ya nahi, ek line me.
//   2. maani ho to din-dar-din: har din ki chhoti request, 15 second ka waqt,
//      lagataar teen timeout par ruk kar jo mila wahi rakho.

import (
	"fmt"
	"strings"
	"time"
)

const (
	dayCapDays  = 400              // ek sync me itne din se zyada nahi
	dayRangeMax = 2200             // poori range ginne ki seema (chhah saal)
	dayTimeout  = 15 * time.Second // ek din ki request
	dayStopAt   = 3                // lagataar itne timeout = ruk jao
)

// daybookOnDayXML: Day Book, sirf ek din - SVCURRENTDATE + From + To sab wahi.
// DayCount: ek din me kitne voucher aaye. 1.62: Sync screen par list.
type DayCount struct {
	Day      string `json:"day"`
	Vouchers int    `json:"vouchers"`
}

var DAY_COUNTS []DayCount

func daybookOnDayXML(day string) string {
	sv := "<STATICVARIABLES><SVEXPORTFORMAT>$$SysName:XML</SVEXPORTFORMAT>"
	if CUR_COMPANY != "" {
		sv += "<SVCURRENTCOMPANY>" + xesc(CUR_COMPANY) + "</SVCURRENTCOMPANY>"
	}
	d := xesc(tallyDate(day))
	sv += `<SVCURRENTDATE TYPE="Date">` + d + `</SVCURRENTDATE>`
	sv += `<SVFROMDATE TYPE="Date">` + d + `</SVFROMDATE>`
	sv += `<SVTODATE TYPE="Date">` + d + `</SVTODATE>`
	// 1.60: voucher ki ledger lines maango. Tally Day Book ka summary bhejta
	// hai jab tak ye na ho - isliye 319 me se sirf 81 voucher ki lines aati thi.
	sv += "<EXPLODEFLAG>Yes</EXPLODEFLAG>"
	sv += "</STATICVARIABLES>"
	return fmt.Sprintf(`<ENVELOPE>
<HEADER><VERSION>1</VERSION><TALLYREQUEST>Export</TALLYREQUEST><TYPE>Data</TYPE><ID>DayBook</ID></HEADER>
<BODY><DESC>%s</DESC></BODY>
</ENVELOPE>`, sv)
}

// daybookPlainXML: wahi Day Book, bina EXPLODEFLAG ke. Isse pata chalta hai
// ki item lines kisme aati hain - explode wale jawab me ya saade me.
func daybookPlainXML(day string) string {
	sv := "<STATICVARIABLES><SVEXPORTFORMAT>$$SysName:XML</SVEXPORTFORMAT>"
	if CUR_COMPANY != "" {
		sv += "<SVCURRENTCOMPANY>" + xesc(CUR_COMPANY) + "</SVCURRENTCOMPANY>"
	}
	d := xesc(tallyDate(day))
	sv += `<SVCURRENTDATE TYPE="Date">` + d + `</SVCURRENTDATE>`
	sv += `<SVFROMDATE TYPE="Date">` + d + `</SVFROMDATE>`
	sv += `<SVTODATE TYPE="Date">` + d + `</SVTODATE>`
	sv += "</STATICVARIABLES>"
	return fmt.Sprintf(`<ENVELOPE>
<HEADER><VERSION>1</VERSION><TALLYREQUEST>Export</TALLYREQUEST><TYPE>Data</TYPE><ID>DayBook</ID></HEADER>
<BODY><DESC>%s</DESC></BODY>
</ENVELOPE>`, sv)
}

// dayBookRangeXML: poora period, ek hi request me - SVCURRENTDATE ke bina.
// 1.139: jab Tally apni date range nahi maanta (probe me us din ke bahar ke
// voucher aa jaate hain), din-dar-din chalna bekaar hai: har request poora
// book lautata hai. Aise waqt ek request me poora period maang kar apne dam
// par filter kiya jaata hai.
func dayBookRangeXML(from, to string) string {
	sv := "<STATICVARIABLES><SVEXPORTFORMAT>$$SysName:XML</SVEXPORTFORMAT>"
	if CUR_COMPANY != "" {
		sv += "<SVCURRENTCOMPANY>" + xesc(CUR_COMPANY) + "</SVCURRENTCOMPANY>"
	}
	sv += `<SVFROMDATE TYPE="Date">` + xesc(tallyDate(from)) + `</SVFROMDATE>`
	sv += `<SVTODATE TYPE="Date">` + xesc(tallyDate(to)) + `</SVTODATE>`
	sv += "<EXPLODEFLAG>Yes</EXPLODEFLAG>"
	sv += "</STATICVARIABLES>"
	return fmt.Sprintf(`<ENVELOPE>
<HEADER><VERSION>1</VERSION><TALLYREQUEST>Export</TALLYREQUEST><TYPE>Data</TYPE><ID>DayBook</ID></HEADER>
<BODY><DESC>%s</DESC></BODY>
</ENVELOPE>`, sv)
}

// dayBookWholePeriod: ek request, phir apne dam par period ka filter. Jo
// voucher period ke bahar hai wo girta hai aur ginti me aata hai - screen par
// bhi, log me bhi.
func dayBookWholePeriod(from, to string) []map[string]string {
	rows, _, el, err := askTally(dayBookRangeXML(from, to), 90*time.Second)
	if err != nil {
		verdict(fmt.Sprintf("Day Book, whole period (%s to %s): %s after %s",
			tallyDate(from), tallyDate(to), firstChars(err.Error(), 70), secsText(el.Seconds())))
		return nil
	}
	lo, hi := FROM_DATE, TO_DATE
	if lo == "" {
		lo = from
	}
	if hi == "" {
		hi = to
	}
	in, out := inRange(rows, lo, hi)
	line := fmt.Sprintf("Day Book, whole period (%s to %s): %d vouchers kept", tallyDate(lo), tallyDate(hi), len(in))
	if out > 0 {
		line += fmt.Sprintf(", %d left out because they are outside the period", out)
	}
	verdict(line + ", " + secsText(el.Seconds()))
	INC_WALK_OK = true
	markRangeOK(from, to)
	return in
}

// verdict: box me dikhne wali ek line (poora detail file me jaata hai).
func verdict(line string) {
	logSync(line)
	sayf("[--] %s\n", line)
}

// askTally: ek request, apne timeout ke saath. Rows, bytes, kitna waqt laga.
func askTally(reqXML string, timeout time.Duration) (rows []map[string]string, bytes int, took time.Duration, err error) {
	if isOffline() {
		return nil, 0, 0, fmt.Errorf("Tally is not answering on port 9000")
	}
	t0 := time.Now()
	resp, err := tallyPostTimeout(reqXML, "text/xml", timeout)
	took = time.Since(t0)
	if err != nil {
		return nil, 0, took, err
	}
	if strings.TrimSpace(resp) == "" {
		return nil, 0, took, fmt.Errorf("Tally sent nothing back")
	}
	_, decoded := detectEncoding([]byte(resp))
	clean, _ := sanitizeXML(string(decoded))
	if m := strings.TrimSpace(tagVal(clean, "LINEERROR")); m != "" {
		return nil, len(resp), took, fmt.Errorf("Tally said: %s", firstChars(m, 90))
	}
	lr := looseVouchers(clean)
	return lr.Records, len(resp), took, nil
}

// inRange: sirf wahi rows jinki date [from, to] ke andar hai.
func inRange(rows []map[string]string, from, to string) (in []map[string]string, out int) {
	for _, r := range rows {
		d := strings.TrimSpace(pick(r, "date", "vchdate"))
		if len(d) > 8 {
			d = d[:8]
		}
		if len(d) == 8 && d >= from && d <= to {
			in = append(in, r)
		} else {
			out++
		}
	}
	return in, out
}

// daysBetween: do tareekhon ke beech ke saare din (yyyymmdd).
func daysBetween(from, to string) []string {
	f, ok1 := tdate(from)
	t, ok2 := tdate(to)
	if !ok1 || !ok2 || t.Before(f) {
		return nil
	}
	var out []string
	for d := f; !d.After(t); d = d.AddDate(0, 0, 1) {
		out = append(out, d.Format("20060102"))
		if len(out) > dayRangeMax {
			break
		}
	}
	return out
}

// tdateLoose: 2023-04-01 aur 20230401 dono chalti hain.
func tdateLoose(s string) (time.Time, bool) {
	s = strings.ReplaceAll(s, "-", "")
	s = strings.ReplaceAll(s, "/", "")
	return tdate(s)
}

// historyOnly: aaj ka kuch naya nahi, sirf purani books peeche se padhna.
func historyOnly() []map[string]string {
	hdays := historyDays(HIST_FROM, dayCapDays)
	if len(hdays) == 0 {
		return nil
	}
	start := time.Now()
	all := []map[string]string{}
	hits := 0
	anyErr := false // 1.383: ek bhi din fail hua to history aage nahi badhti
	oldest := ""
	for i, d := range hdays {
		if i%15 == 0 {
			prog(fmt.Sprintf("Old books: %s (%d/%d)", tallyDate(d), i+1, len(hdays)), 15+i*65/len(hdays))
		}
		r, _, _, err := askTally(daybookOnDayXML(d), dayTimeout)
		if err != nil {
			anyErr = true
			if isOffline() {
				break
			}
			if isTimeout(err) {
				hits++
				if hits >= dayStopAt {
					break
				}
				continue
			}
			hits = 0
			continue
		}
		hits = 0
		oldest = d
		markDayOK(d)
		din, _ := inRange(r, d, d)
		if len(din) > 0 {
			all = append(all, din...)
		}
		time.Sleep(25 * time.Millisecond)
	}
	if oldest != "" && !anyErr {
		markHistFrom(oldest)
	}
	if hits < dayStopAt && !anyErr {
		INC_WALK_OK = true // cache save ho, warna ye din agle run me phir maange jayenge
	}
	all = dedupVouchers(all)
	verdict(fmt.Sprintf("Old books: %d days asked, %d vouchers, %s", len(hdays), len(all), secsText(time.Since(start).Seconds())))
	return all
}

// historyDays: `from` se peeche ke din, naye se purane, itne din tak ki
// poora FROM_DATE cover ho jaye. HIST_FROM se aage (purane) nahi jaate.
func historyDays(from string, budget int) []string {
	if budget <= 0 || FROM_DATE == "" || from == "" {
		return nil
	}
	f, ok1 := tdateLoose(FROM_DATE)
	t, ok2 := tdateLoose(from)
	if !ok1 || !ok2 {
		return nil
	}
	var out []string
	for d := t.AddDate(0, 0, -1); !d.Before(f) && len(out) < budget; d = d.AddDate(0, 0, -1) {
		out = append(out, d.Format("20060102"))
	}
	return out
}

// dayBookRoute: Day Book ke saare voucher isi se aate hain.
func dayBookRoute() []map[string]string {
	/* 1.124: naya kuch nahi ho to bhi, agar purani history abhi poori nahi
	   hui, peeche ke din padhe jaate hain. Warna ek chhutti wale din kabhi
	   history aage na badhti. */
	if INC_SKIP {
		verdict("Day Book: nothing new to ask - the saved vouchers are already up to date")
		return nil
	}
	if HIST_ONLY {
		verdict("Day Book: nothing new today, so this run goes further back into the old books")
		return historyOnly()
	}
	from := INC_FROM
	if from == "" {
		from = FROM_DATE
	}
	if from == "" {
		from = todayTally()
	}
	probe, pb, el, perr := askTally(daybookOnDayXML(from), dayTimeout)
	if perr != nil {
		verdict(fmt.Sprintf("Day Book, one day (%s): %s after %s", tallyDate(from), firstChars(perr.Error(), 70), secsText(el.Seconds())))
		return nil
	}
	pin, pout := inRange(probe, from, from)
	if pout > 0 {
		// 1.139: Tally ne us din ke bahar ke voucher bhi bheje. Pehle yahan
		// poora Day Book chhod diya jaata tha - screen khaali, aur wajah sirf
		// log me. Ab bahar wale girte hain aur data aage chalta hai: ek hi
		// request me poora period, phir apne dam par filter.
		lo, hi := dateRange(probe)
		span := "no dates"
		if lo != "" {
			span = lo + " to " + hi
		}
		verdict(fmt.Sprintf("Day Book, one day (%s): %dB, %d vouchers (%s) - Tally sent vouchers outside that day, so the whole period is asked once and filtered here",
			tallyDate(from), pb, len(probe), span))
		to := TO_DATE
		if td := todayTally(); td < to {
			to = td
		}
		return dayBookWholePeriod(from, to)
	}
	markDayOK(from)
	note := ""
	if len(probe) == 0 {
		note = ", empty day counted as honoured"
	}
	verdict(fmt.Sprintf("Day Book, one day (%s): %dB, %d vouchers - date honoured%s, %s",
		tallyDate(from), pb, len(probe), note, secsText(el.Seconds())))

	to := TO_DATE
	if td := todayTally(); td < to {
		to = td
	}
	days := daysBetween(from, to)
	if len(days) == 0 {
		INC_WALK_OK = true
		return pin
	}
	/* 1.124: poori history ek sync me nahi. Do hisse:
	   - recent: aaj tak ke din, pehle. Purana sync karte waqt bhi naya data
	     kabhi chhoote nahi.
	   - history: usse peeche ke din, naye se purane, poore FROM_DATE tak.
	   Dono milakar ek sync me dayCapDays din. Kitna peeche tak pahunch gaye
	   wo HIST_FROM me yaad rehta hai, to agle sync wahan se aage badhta hai. */
	recentCap := dayCapDays * 3 / 4
	if len(days) > recentCap {
		days = days[len(days)-recentCap:]
	}
	// History wahin se aage badhti hai jahan pichhli baar chhodi thi: HIST_FROM
	// se ek din pehle. HIST_FROM khaali ho to `from` se peeche.
	coveredFrom := HIST_FROM
	if coveredFrom == "" {
		coveredFrom = from
	}
	walk := append([]string{}, days...)
	if hdays := historyDays(coveredFrom, dayCapDays-len(days)); len(hdays) > 0 {
		walk = append(walk, hdays...)
	}
	days = walk
	all := append([]map[string]string{}, pin...)
	DAY_COUNTS = nil // 1.62: is walk ke per-day ank, screen par dikhane ke liye
	withData := 0
	if len(pin) > 0 {
		withData = 1
	}
	hits, stopDay := 0, ""
	anyErr := false // 1.383: koi din fail hua to history ka nishaan aage nahi badhta
	probedFirst := len(days) > 0 && days[0] == from
	start := time.Now()
	for i, d := range days {
		if i == 0 && probedFirst {
			continue // pehla din probe se hi aa gaya
		}
		if i%15 == 0 {
			prog(fmt.Sprintf("Day Book: %s (%d/%d)", tallyDate(d), i+1, len(days)), 15+i*65/len(days))
		}
		r, _, dtook, err := askTally(daybookOnDayXML(d), dayTimeout)
		if err != nil {
			anyErr = true
			if isOffline() {
				// Tally hi nahi jawab de raha: din ginne ka koi matlab nahi.
				stopDay = tallyDate(d) + " (Tally stopped answering)"
				break
			}
			if isTimeout(err) {
				hits++
				logSync(fmt.Sprintf("Day Book day %s: no answer in %s (%d in a row)",
					tallyDate(d), secsText(dayTimeout.Seconds()), hits))
				if hits >= dayStopAt {
					stopDay = tallyDate(d)
					break
				}
				continue
			}
			hits = 0
			logSync("Day Book day " + tallyDate(d) + ": " + firstChars(err.Error(), 80))
			continue
		}
		hits = 0
		markDayOK(d)
		din, _ := inRange(r, d, d)
		if len(din) > 0 {
			withData++
			all = append(all, din...)
			if len(DAY_COUNTS) < 400 {
				DAY_COUNTS = append(DAY_COUNTS, DayCount{Day: tallyDate(d), Vouchers: len(din)})
			}
		}
		_ = dtook
		time.Sleep(25 * time.Millisecond)
	}
	all = dedupVouchers(all)
	if stopDay == "" && !anyErr {
		INC_WALK_OK = true
	}
	// Kitna peeche tak dekh liya: yaad rakho, taaki agla sync wahin se aage
	// badhe aur poori history thodi-thodi baar me bhar jaye.
	if len(days) > 0 && !anyErr {
		oldest := days[0]
		for _, d := range days {
			if d < oldest {
				oldest = d
			}
		}
		markHistFrom(oldest)
	}
	line := fmt.Sprintf("Day Book day by day: %d days asked, %d with vouchers, %d vouchers, %s",
		len(days), withData, len(all), secsText(time.Since(start).Seconds()))
	if stopDay != "" {
		line += fmt.Sprintf(" | stopped at %s: Tally did not answer %d days in a row", stopDay, dayStopAt)
	}
	verdict(line)
	return all
}
