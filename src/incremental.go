// incremental.go - "pehli baar poora, uske baad sirf naya" sync.
//
// Poore saal ko din-dar-din dobara nahi kheenchna: jo vouchers ek baar aa gaye
// wo voucher-cache.json me rehte hain, aur agli baar sirf aakhri date ke baad
// ke din poochhe jaate hain. Sab kuch usi PC par rehta hai.

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Ek run ke liye plan. syncHandler/autoSyncLoop inhe set karte hain.
var (
	INC_FROM    string // Day Book walk yahan se shuru; khaali = FROM_DATE (poora)
	INC_SKIP    bool   // sach = Day Book bilkul mat poochho (kuch naya nahi)
	INC_WALK_OK bool   // day-by-day walk bina ruke poora chala
	SYNC_FULL   bool   // is baar poora sync (user ne khud chaha)
	SYNC_MODE   = "incremental"
	CACHE_USED  int    // purane vouchers cache se
	HIST_FROM   string // itne din tak (yyyymmdd) purani books padh li hain
	HIST_ONLY   bool   // is run me sirf purani books padhni hain
	// 1.367: is run me Tally ne jin dinon ka Day Book jawab diya (khaali din
	// bhi). Merge me in dinon ke purane saved vouchers hata kar naye rakhe
	// jaate hain - taaki badli entry naye amount ke saath aaye aur Tally se
	// delete hui entry app se bhi hat jaaye.
	INC_DAYS_OK = map[string]bool{}
)

// Incremental sync har baar itne peeche tak dobara padhta hai: pichhle mahine
// ki 1 tarikh se, par kam se kam incLookbackMin din. Peeche ki date me daali,
// badli ya delete hui entry isi khidki me pakdi jaati hai (GST ka mahina bhi).
const incLookbackMin = 35

// Isse purani khidki ke liye: auto sync itne din me ek baar khud poora sync
// chalata hai.
const autoFullEveryDays = 7

// markDayOK: is din ka Day Book jawab aaya (khaali ho to bhi).
func markDayOK(day string) {
	if day != "" {
		INC_DAYS_OK[day] = true
	}
}

// markRangeOK: from..to (yyyymmdd) ke saare din.
func markRangeOK(from, to string) {
	f, ok1 := tdate(from)
	t, ok2 := tdate(to)
	if !ok1 || !ok2 {
		return
	}
	for d, n := f, 0; !d.After(t) && n < dayRangeMax; d, n = d.AddDate(0, 0, 1), n+1 {
		INC_DAYS_OK[d.Format("20060102")] = true
	}
}

// lookbackStart: incremental sync kis din se dobara padhe.
func lookbackStart(today string) string {
	t, ok := tdate(today)
	if !ok {
		return ""
	}
	start := time.Date(t.Year(), t.Month()-1, 1, 0, 0, 0, 0, time.UTC)
	if min := t.AddDate(0, 0, -(incLookbackMin - 1)); min.Before(start) {
		start = min
	}
	return start.Format("20060102")
}

// dueAutoFull: auto sync ko is baar poora sync chalana chahiye?
func dueAutoFull(lastFullYMD, today string) bool {
	lf, ok1 := tdate(lastFullYMD)
	t, ok2 := tdate(today)
	if !ok1 || !ok2 {
		return true
	}
	return t.Sub(lf) >= autoFullEveryDays*24*time.Hour
}

// markHistFrom: history ka nishaan settings me. Sirf peeche jaata hai, aage
// nahi - jo ek baar padh liya wo dobara nahi maanga jaata.
func markHistFrom(day string) {
	if day == "" {
		return
	}
	if HIST_FROM != "" && day >= HIST_FROM {
		return
	}
	HIST_FROM = day
	st.mu.Lock()
	st.settings.HistFrom = day
	s := st.settings
	st.mu.Unlock()
	saveSettingsFile(s)
}

type vcache struct {
	Company    string              `json:"company"`
	PeriodFrom string              `json:"period_from"`
	PeriodTo   string              `json:"period_to"`
	LastDate   string              `json:"last_date"` // yyyymmdd
	SavedAt    string              `json:"saved_at"`
	Vouchers   []map[string]string `json:"vouchers"`
}

func vcachePath() string { return filepath.Join(BASE_DIR, PRIVATE_DIR, "voucher-cache.json") }

func loadVCache() (vcache, bool) {
	var c vcache
	b, err := os.ReadFile(vcachePath())
	if err != nil {
		return c, false
	}
	if json.Unmarshal(b, &c) != nil {
		return c, false
	}
	if c.Vouchers == nil {
		c.Vouchers = []map[string]string{}
	}
	return c, true
}

func saveVCache(c vcache) error {
	c.SavedAt = time.Now().Format("2006-01-02 15:04")
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	os.MkdirAll(filepath.Dir(vcachePath()), 0755)
	return writeFileAtomic(vcachePath(), b)
}

// planRun: is run me Day Book kis din se poochhna hai.
// Poora sync, ya cache kisi doosri company ka, to shuru se.
// 1.367: pehle sirf aakhri saved date ke baad ke din poochhe jaate the, to
// peeche ki date ki nayi entry, badla amount aur delete hui entry kabhi nahi
// aati thi. Ab har incremental sync lookbackStart se aaj tak dobara padhta hai.
func planRun(mode, company string) (walkFrom string, skip bool) {
	c, ok := loadVCache()
	if mode == "full" || !ok || len(c.Vouchers) == 0 || !sameCompany(c.Company, company) {
		return "", false
	}
	today := todayTally()
	from := lookbackStart(today)
	last := c.LastDate
	if last == "" {
		last = maxVoucherYMD(c.Vouchers)
	}
	if nx := nextDay(last); nx != "" && nx < from {
		// Kaafi din se sync nahi hua: aakhri saved din ke baad se padho.
		from = nx
	}
	if FROM_DATE != "" && from < FROM_DATE {
		from = FROM_DATE
	}
	if from == "" || from > today || (TO_DATE != "" && from > TO_DATE) {
		return "", true
	}
	return from, false
}

func sameCompany(a, b string) bool {
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	if a == "" || b == "" {
		// 1.383: dono khaali ho to hi ek maano. Ek khaali aur ek bhara hua
		// do alag company hain - pehle yahan har khaali naam cache ko apna
		// maan leta tha, isliye doosri company ka data pehli me ghus jaata tha.
		return a == "" && b == ""
	}
	return strings.EqualFold(a, b)
}

// nextDay: "20261205" -> "20261206"
func nextDay(ymd string) string {
	t, ok := tdate(ymd)
	if !ok {
		return ""
	}
	return t.AddDate(0, 0, 1).Format("20060102")
}

// maxVoucherYMD: rows me sabse nayi date.
func maxVoucherYMD(rows []map[string]string) string {
	max := ""
	for _, r := range rows {
		d := ymdOfVoucher(r)
		if d > max {
			max = d
		}
	}
	return max
}

func ymdOfVoucher(r map[string]string) string {
	for _, k := range []string{"date", "voucherdate"} {
		if v, ok := r[k]; ok && v != "" {
			if d := ymdOnly(v); d != "" {
				return d
			}
			if t, ok := tdate(v); ok {
				return t.Format("20060102")
			}
		}
	}
	return ""
}

// changeRecord: is run me kya naya ya badla. "Sirf jo badla" view isi se banta
// hai - screen compare se nahi. File me rehta hai, isliye restart ke baad bhi
// wahi dikhta hai.
type changeRecord struct {
	At       string              `json:"at"`
	Mode     string              `json:"mode"`
	Added    int                 `json:"added"`
	Changed  int                 `json:"changed"`
	Removed  int                 `json:"removed"`
	Total    float64             `json:"total"`
	Vouchers []map[string]string `json:"vouchers"`
	Note     string              `json:"note"`
}

func changePath() string { return filepath.Join(BASE_DIR, PRIVATE_DIR, "last-changes.json") }

func changeKey(r map[string]string) string {
	// 1.383: Tally ki apni pehchan ho to wahi; warna type aur amount bhi
	// shaamil hain, taaki ek hi din/number/party par Receipt aur Payment
	// ek hi change na dikhein.
	if id := voucherIdentity(r); id != "" {
		return "id|" + id
	}
	return strings.Join([]string{pick(r, "date"), pick(r, "vouchernumber"), pick(r, "partyledgername"), pick(r, "vouchertypename", "vouchertype"), pick(r, "amount")}, "|")
}

func sameRow(a, b map[string]string) bool {
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	for k, v := range b {
		if a[k] != v {
			return false
		}
	}
	return true
}

// diffVouchers: purane set se naya set. Naya = naya voucher; badla = usi
// voucher me kuch badal gaya (amount, narration, party).
func diffVouchers(prev, now []map[string]string) (added, changed, removed []map[string]string) {
	pm := map[string]map[string]string{}
	for _, r := range prev {
		pm[changeKey(r)] = r
	}
	seen := map[string]bool{}
	for _, r := range now {
		k := changeKey(r)
		seen[k] = true
		if old, ok := pm[k]; !ok {
			added = append(added, r)
		} else if !sameRow(old, r) {
			changed = append(changed, r)
		}
	}
	// Tally se delete hue vouchers: jo din is run me dobara padhe gaye unme
	// (1.367 se incremental me bhi) wo naye set me nahi hote.
	for k, old := range pm {
		if !seen[k] {
			removed = append(removed, old)
		}
	}
	return added, changed, removed
}

// Is run me kitne naye aur kitne badle - history ke liye. Sync ke shuru me
// reset hota hai, isliye pichhle run ke aankde agli baar nahi chipakte.
var LAST_ADDED, LAST_CHANGED int
var LAST_MODE string

func resetChangeCounts() { LAST_ADDED, LAST_CHANGED, LAST_MODE = 0, 0, "" }

func saveChangeRecord(mode string, added, changed, removed []map[string]string) {
	LAST_ADDED, LAST_CHANGED, LAST_MODE = len(added), len(changed), mode
	rec := changeRecord{
		At:       time.Now().Format("2006-01-02 15:04"),
		Mode:     mode,
		Added:    len(added),
		Changed:  len(changed),
		Removed:  len(removed),
		Vouchers: append(append([]map[string]string{}, added...), changed...),
	}
	for _, r := range rec.Vouchers {
		rec.Total += amtOf(pick(r, "amount"))
	}
	if rec.Vouchers == nil {
		rec.Vouchers = []map[string]string{}
	}
	if rec.Added == 0 && rec.Changed == 0 && rec.Removed == 0 {
		rec.Note = "nothing new in this sync"
	}
	if rec.Removed > 0 {
		rec.Note = itoa(rec.Removed) + " vouchers are no longer in Tally and were taken out of the books"
	}
	if b, err := json.Marshal(rec); err == nil {
		saveFileAtomic(changePath(), b)
	}
}

func saveFileAtomic(path string, b []byte) {
	os.MkdirAll(filepath.Dir(path), 0755)
	writeFileAtomic(path, b)
}

// mergeCache: purane vouchers + is run me aaye naye, ek hi list.
// ymdOnly: "2026-04-01" ya "20260401" -> "20260401" (server.go ka ymd
// console build me nahi hota, isliye yahan apna).
func ymdOnly(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 10 && strings.Contains(v, "-") {
		return strings.ReplaceAll(v[:10], "-", "")
	}
	if len(v) == 8 {
		return v
	}
	return ""
}

func mergeCache(c vcache, fresh []map[string]string) []map[string]string {
	all := make([]map[string]string, 0, len(c.Vouchers)+len(fresh))
	// 1.367: jin dinon ka Day Book is run me aaya, unke purane vouchers hatao.
	// Un dinon ka sach sirf naya jawab hai - badli entry ka naya amount, aur
	// delete hui entry gayab. Jo din nahi padhe gaye, unke saved vouchers waise
	// hi rehte hain.
	for _, r := range c.Vouchers {
		if d := ymdOfVoucher(r); d != "" && INC_DAYS_OK[d] {
			continue
		}
		all = append(all, r)
	}
	all = append(all, fresh...)
	return dedupVouchers(all)
}
