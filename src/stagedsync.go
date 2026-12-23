package main

// 1.225: poori company ka snapshot - stage ke baad stage, har stage apna
// checkpoint rakhta hai aur apni pichhli achhi copy bachata hai. Ye alag
// raasta hai: isse chalti hui sync ya saved hisab-data.json nahi chhedi
// jaati. Sab kuch sirf padha jaata hai.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type StageState struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Status  string `json:"status"` // waiting / running / done / kept / failed / skipped
	Count   int    `json:"count"`
	Note    string `json:"note,omitempty"`
	Updated string `json:"updated,omitempty"`
	Resumed int    `json:"resumed,omitempty"` // kitni baar dobara chala
}

type StagedRun struct {
	Company string       `json:"company"`
	Started string       `json:"started"`
	Ended   string       `json:"ended,omitempty"`
	Running bool         `json:"running"`
	Stage   int          `json:"stage"`
	Stages  []StageState `json:"stages"`
	Note    string       `json:"note,omitempty"`
}

func firstNonEmpty(v ...string) string {
	for _, x := range v {
		if strings.TrimSpace(x) != "" {
			return x
		}
	}
	return ""
}

var stagedMu sync.Mutex
var STAGED StagedRun

func stagedDir() string  { return filepath.Join(BASE_DIR, PRIVATE_DIR, "StagedSync") }
func stagedPath() string { return filepath.Join(stagedDir(), "run.json") }

var stagedStageNames = []string{
	"1. Groups",
	"2. Ledgers with opening and MasterID",
	"3. Units, stock groups, stock items, godowns",
	"4. Vouchers by date range",
}

// stagedLoad: pichhla run wapas, taaki progress screen khaali na dikhe.
func stagedLoad() {
	b, err := os.ReadFile(stagedPath())
	if err != nil {
		return
	}
	var r StagedRun
	if json.Unmarshal(b, &r) == nil {
		r.Running = false
		STAGED = r
	}
}

func stagedSave() {
	os.MkdirAll(stagedDir(), 0755)
	if b, err := json.MarshalIndent(STAGED, "", "  "); err == nil {
		os.WriteFile(stagedPath(), b, 0644)
	}
}

// 1.226: screen par sirf wahi bhasha jo dukaan wala padhe. Go ka error text
// sirf log file me jaata hai.
func plainReason(raw string) string {
	t := strings.ToLower(raw)
	switch {
	case strings.TrimSpace(raw) == "":
		return "Tally sent nothing back for this stage."
	case strings.Contains(t, "connection refused"), strings.Contains(t, "dial tcp"), strings.Contains(t, "connect:"),
		strings.Contains(t, "port 9000"), strings.Contains(t, "http://127.0.0.1"):
		return "Tally did not answer on port 9000. Open Tally with the company loaded and try again."
	case strings.Contains(t, "timeout"), strings.Contains(t, "timed out"), strings.Contains(t, "deadline"):
		return "Tally did not answer in time. Leave Tally open on the company and try again."
	case strings.Contains(t, "tally se stock"), strings.Contains(t, "nahi aaye"):
		return "Tally did not send its stock list. Open Tally with the company loaded and try again."
	}
	// Pehle se saaf angrezi wali line waisi hi rehne do.
	return raw
}

// fetchGroupsWithNature: group tree + Nature / IsRevenue / IsDeemedPositive.
func fetchGroupsWithNature() (map[string]map[string]string, string) {
	resp, err := tallyPostQuiet(groupsNatureRequest(), "text/xml; charset=utf-8", 30*time.Second)
	if err != nil {
		return nil, "no answer: " + firstChars(err.Error(), 120)
	}
	if strings.TrimSpace(resp) == "" {
		return nil, "empty answer"
	}
	c2, _ := sanitizeXML(resp)
	out := map[string]map[string]string{}
	for _, blk := range tagBlocks(c2, "GROUP") {
		n := strings.TrimSpace(unescapeXML(attrVal(blk, "NAME")))
		if n == "" {
			continue
		}
		out[openingKey(n)] = map[string]string{
			"name":         n,
			"parent":       strings.TrimSpace(unescapeXML(tagVal(blk, "PARENT"))),
			"nature":       strings.TrimSpace(unescapeXML(tagVal(blk, "NATURE"))),
			"isrevenue":    strings.TrimSpace(unescapeXML(tagVal(blk, "ISREVENUE"))),
			"isdeemedpos":  strings.TrimSpace(unescapeXML(tagVal(blk, "ISDEEMEDPOSITIVE"))),
		}
	}
	if len(out) == 0 {
		return nil, "Tally answered without any group"
	}
	return out, ""
}

// whyNoData: Tally se kuch nahi aaya to asli wajah - chup-chaap "data nahi
// aaya" likhne se behtar hai ki saaf batao Tally ne jawab hi nahi diya.
func whyNoData() string {
	_, err := tallyPostQuiet(builtinColl("List of Companies"), "text/xml; charset=utf-8", 8*time.Second)
	if err != nil {
		return "Tally did not answer on port 9000. Open Tally with the company loaded and try again."
	}
	return "Tally answered, but sent nothing for this stage."
}

func stageLogLine(stage int, raw string) {
	if strings.TrimSpace(raw) == "" {
		return
	}
	os.MkdirAll(stagedDir(), 0755)
	f, err := os.OpenFile(filepath.Join(stagedDir(), "stage-notes.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s  stage %d  %s\n", time.Now().Format("2006-01-02 15:04:05"), stage, raw)
}

func stagedSet(i int, status string, count int, note string) {
	stagedMu.Lock()
	defer stagedMu.Unlock()
	if i >= 0 && i < len(STAGED.Stages) {
		s := &STAGED.Stages[i]
		s.Status, s.Count = status, count
		if strings.TrimSpace(note) == "" {
			s.Note = ""
		} else {
			s.Note = plainReason(note)
			stageLogLine(i+1, note)
		}
		s.Updated = time.Now().Format("15:04:05")
	}
	STAGED.Stage = i + 1
	stagedSave()
}

// stageWrite: ek stage ka output. Khaali aaya to purani copy waisi hi rehti
// hai - last good rule, stage ke andar.
func stageWrite(name string, v interface{}) (bool, int) {
	rows := 0
	switch x := v.(type) {
	case []OpeningRow:
		rows = len(x)
	case map[string]string:
		rows = len(x)
	case stockTally:
		rows = len(x.Items)
	case nil:
		rows = 0
	}
	if rows == 0 {
		return false, 0
	}
	os.MkdirAll(stagedDir(), 0755)
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return false, 0
	}
	if err := os.WriteFile(filepath.Join(stagedDir(), name), b, 0644); err != nil {
		return false, 0
	}
	return true, rows
}

// stagedRunAll: chaaron stage, ek ke baad ek. Har stage apne aap chalta hai;
// ek fail ho to baaki rukte nahi, aur screen par wahi likha jaata hai.
func stagedRunAll() {
	if BUSY {
		return
	}
	if isOffline() {
		stagedMu.Lock()
		STAGED.Note = "Tally is not answering, so the snapshot did not start."
		stagedMu.Unlock()
		stagedSave()
		return
	}
	stagedMu.Lock()
	STAGED = StagedRun{Company: CUR_COMPANY, Started: time.Now().Format("2006-01-02 15:04:05"), Running: true, Stage: 1}
	for i, n := range stagedStageNames {
		STAGED.Stages = append(STAGED.Stages, StageState{ID: i + 1, Name: n, Status: "waiting"})
	}
	stagedMu.Unlock()
	stagedSave()

	// Stage 1: groups
	stagedSet(0, "running", 0, "")
	// 1.227: pehle nature wali group read - asset/liability aur income/expense
	// Tally ke apne field se aate hain.
	groupRows, gNote := fetchGroupsWithNature()
	if len(groupRows) > 0 {
		if ok, rows := stageWrite("1-groups-nature.json", groupRows); ok {
			stagedSet(0, "done", rows, "")
		}
	}
	if g, n, note := readLedgerParentsByFetch(); n > 0 {
		if ok, rows := stageWrite("1-groups.json", g); ok {
			stagedSet(0, "done", rows, "")
		} else {
			stagedSet(0, "failed", 0, "Tally sent groups but they could not be saved")
		}
	} else if len(groupRows) == 0 {
		stagedSet(0, "failed", 0, "Tally did not send its group tree. "+firstChars(firstNonEmpty(note, gNote), 200))
	}

	// Stage 2: ledgers with opening + MasterID
	stagedSet(1, "running", 0, "")
	if n := fetchLedgerOpenings(); n > 0 {
		rows := ledgerOpeningRows(nil)
		if ok, cnt := stageWrite("2-ledgers.json", rows); ok {
			ids := 0
			for _, r := range rows {
				if strings.TrimSpace(r.ID) != "" {
					ids++
				}
			}
			if ids > 0 {
				stagedSet(1, "done", cnt, fmt.Sprintf("%d of them carry Tally's MasterID", ids))
			} else {
				stagedSet(1, "done", cnt, "Tally sent no MasterID with these ledgers, so they are matched by name for now.")
			}
		} else {
			stagedSet(1, "failed", 0, "openings came but could not be saved")
		}
	} else {
		stagedSet(1, "failed", 0, whyNoData())
	}

	// Stage 3: stock
	stagedSet(2, "running", 0, "")
	st := readStockBalances()
	if ok, cnt := stageWrite("3-stock.json", st); ok {
		stagedSet(2, "done", cnt, "")
	} else {
		note := st.Note
		if strings.TrimSpace(note) == "" {
			note = "Tally sent no stock items"
		}
		stagedSet(2, "failed", 0, note)
	}

	// Stage 4: vouchers - purani day-book walk hi, apne checkpoint ke saath.
	// HIST_FROM har run ke baad peeche khisakta hai, isliye ye khud resumable
	// hai: agla run wahin se aage chalta hai jahan ye ruka.
	stagedSet(3, "running", 0, "")
	oldHist := HIST_FROM
	rows := historyOnly()
	if ok, cnt := stageWrite("4-vouchers-this-run.json", rows); ok {
		stagedSet(3, "done", cnt, fmt.Sprintf("history now read back to %s", firstNonEmpty(HIST_FROM, oldHist, FROM_DATE)))
	} else {
		stagedSet(3, "failed", 0, whyNoData())
	}

	stagedMu.Lock()
	STAGED.Running = false
	STAGED.Ended = time.Now().Format("2006-01-02 15:04:05")
	done, kept, failed := 0, 0, 0
	for _, s := range STAGED.Stages {
		switch s.Status {
		case "done":
			done++
		case "kept":
			kept++
		default:
			failed++
		}
	}
	STAGED.Note = fmt.Sprintf("%d of %d stages complete, %d kept from earlier, %d not complete", done, len(STAGED.Stages), kept, failed)
	stagedMu.Unlock()
	stagedSave()
}
