//go:build !console

package main

// 1.95: phone se aayi entries cloud ke raaste.
//
// Jab phone dukaan ke bahar hota hai to wo PC tak nahi pahunch sakta. Aisa
// waqt me entry cloud me "pending" bankar baithti hai, aur PC jab bhi sync
// karta hai (ya inbox kholta hai) use utha kar apni approval list me daal
// deta hai. PC hi decide karta hai - Tally me kuch bhi apne aap nahi jaata.
// Owner ke reject karne par kaaran wahin cloud me wapas likha jaata hai,
// taaki phone par dikhe.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type fbDoc struct {
	Name   string                     `json:"name"`
	Fields map[string]json.RawMessage `json:"fields"`
}

func fbFieldStr(d fbDoc, k string) string {
	raw, ok := d.Fields[k]
	if !ok {
		return ""
	}
	var v struct {
		StringValue *string  `json:"stringValue"`
		DoubleValue *float64 `json:"doubleValue"`
		IntValue    *string  `json:"integerValue"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return ""
	}
	if v.StringValue != nil {
		return *v.StringValue
	}
	if v.DoubleValue != nil {
		return fmt.Sprintf("%v", *v.DoubleValue)
	}
	if v.IntValue != nil {
		return *v.IntValue
	}
	return ""
}

func fbFieldNum(d fbDoc, k string) float64 {
	var v struct {
		DoubleValue  *float64 `json:"doubleValue"`
		IntegerValue *string  `json:"integerValue"`
	}
	raw, ok := d.Fields[k]
	if !ok {
		return 0
	}
	if json.Unmarshal(raw, &v) != nil {
		return 0
	}
	if v.DoubleValue != nil {
		return *v.DoubleValue
	}
	if v.IntegerValue != nil {
		var f float64
		fmt.Sscanf(*v.IntegerValue, "%g", &f)
		return f
	}
	return 0
}

func fbDocID(name string) string {
	if i := strings.LastIndex(name, "/"); i >= 0 {
		return name[i+1:]
	}
	return name
}

// fbListPending: cloud me jo entries abhi bhi "pending" hain.
//
// 1.317: pehle ye ek hi request thi - pageSize=100, koi order, koi agla
// page nahi. Firestore documents ko naam ke kram me deta hai aur 100 par rok
// deta hai, isliye ek baar collection 100 se badh gayi to nayi entries us
// window se bahar reh jaati thin - PC ki nazar "kuch nahi mila" kehti thi
// jabki entry cloud me thi. Ab poora collection page-dar-page padha jaata
// hai, aur jitne documents dekhe wo ginti bhi wapas aati hai.
func fbListPending(tok, project string) ([]fbDoc, error) {
	// 1.355: pehle poora collection padha jaata tha - har 30 second me 3,600
	// documents tak, chahe ek bhi entry waiting na ho. Ab Firestore se seedha
	// wahi documents maange jaate hain jo abhi pending hain: quota sirf unhi ka
	// lagta hai. Query fail ho (index, purana server) to neeche wala poora
	// raasta waise hi chalta hai - kuch bhi chhoota nahi.
	if docs, seen, err := fbQueryPending(tok, project); err == nil {
		rxSeenSet(seen)
		return docs, nil
	} else {
		logSync("Cloud: the pending-only query did not work (" + err.Error() + "), so the whole list was read instead")
	}
	keep := []fbDoc{}
	token := ""
	seen := 0
	for page := 0; page < 12; page++ {
		u := fbCollURL(project, "entries") + "?pageSize=300"
		if token != "" {
			u += "&pageToken=" + url.QueryEscape(token)
		}
		req, err := http.NewRequest("GET", u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
		if err != nil {
			return nil, fmt.Errorf("the cloud could not be reached: %v", err)
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if resp.StatusCode == 404 {
			rxSeenSet(seen)
			return keep, nil // abhi koi entry nahi
		}
		if resp.StatusCode/100 != 2 {
			return nil, fmt.Errorf("the cloud refused the list: %s", strings.TrimSpace(string(b)))
		}
		var out struct {
			Documents     []fbDoc `json:"documents"`
			NextPageToken string  `json:"nextPageToken"`
		}
		if err := json.Unmarshal(b, &out); err != nil {
			return nil, fmt.Errorf("the cloud sent something unexpected")
		}
		for _, d := range out.Documents {
			seen++
			switch fbFieldStr(d, "status") {
			case "pending", "edit_pending", "delete_pending":
				// 1.260: phone se aaya edit ya delete bhi isi raaste aata hai -
				// dukaan ke bahar se bhi, WiFi ki zaroorat nahi.
				keep = append(keep, d)
			}
		}
		token = out.NextPageToken
		if token == "" || len(out.Documents) == 0 {
			break
		}
	}
	rxSeenSet(seen)
	return keep, nil
}

// fbPatchEntry: us entry par haal likhna (in_pc, rejected + kaaran).
func fbPatchEntry(tok, project, id string, fields map[string]string) error {
	fs := map[string]interface{}{}
	for k, v := range fields {
		fs[k] = map[string]string{"stringValue": v}
	}
	body, _ := json.Marshal(map[string]interface{}{"fields": fs})
	// updateMask ke bina PATCH poora document badal deta hai; isliye sirf
	// likhe hue field bheje jaate hain aur baaki chune hue field bachte hain.
	keys := []string{}
	for k := range fields {
		keys = append(keys, "updateMask.fieldPaths="+k)
	}
	u := fbDocURL(project, "entries/"+id) + "?" + strings.Join(keys, "&")
	req, err := http.NewRequest("PATCH", u, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return fmt.Errorf("the cloud could not be reached: %v", err)
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("the cloud refused it: %s", strings.TrimSpace(string(rb)))
	}
	return nil
}

// 1.338: ek hi entry cloud me do baar padi ho - ek purane code se band (jo
// khulti nahi), ek naye code se (jo khul gayi). Purana document usi entry ka
// bacha hua tukda hai. Use "superseded" likh kar chhod diya jaata hai, warna
// screen hamesha kehti rehti hai ki kuch khula nahi, jabki wo entry inbox me
// padi hoti hai. Pehchan: entry ka likhne ka waqt aur device - dono documents
// me ek hi hote hain, kyunki wo entry ke apne field hain, envelope ke nahi.
func phoneEntryKey(typedAt, device string) string {
	t := strings.TrimSpace(typedAt)
	if t == "" {
		return ""
	}
	return t + "|" + strings.TrimSpace(device)
}

func inboxEntryKeys() map[string]bool {
	out := map[string]bool{}
	phoneInboxMu.Lock()
	in := loadPhoneInboxLocked()
	phoneInboxMu.Unlock()
	for _, e := range in.Entries {
		if k := phoneEntryKey(e.TypedAt, e.Device); k != "" {
			out[k] = true
		}
	}
	return out
}

// fbPullEntries: pending entries inbox me. Jitni aayi, utni batata hai.
func fbPullEntries() (int, error) {
	st.mu.Lock()
	on := st.settings.FBOn
	st.mu.Unlock()
	if !on {
		return 0, nil
	}
	k, err := fbLoadKey()
	if err != nil {
		return 0, err
	}
	tok, err := fbAccessToken(k)
	if err != nil {
		return 0, err
	}
	docs, err := fbListPending(tok, k.ProjectID)
	if err != nil {
		return 0, err
	}
	// 1.316: har look par ginti naye sire se - jo abhi khol nahi paaye, wahi
	// screen par dikhein.
	rxUnopenedReset()
	taken := inboxEntryKeys()
	type stuckDoc struct{ id, typedAt, device, reason string }
	stuck := []stuckDoc{}
	n := 0
	for _, d := range docs {
		id := fbDocID(d.Name)
		// 1.260: phone ne edit ya delete bheja hai (band lifafe me).
		if st := fbFieldStr(d, "status"); st == "edit_pending" || st == "delete_pending" {
			blob := fbFieldStr(d, "blob")
			if blob == "" {
				fbPatchEntry(tok, k.ProjectID, id, map[string]string{"status": "applied_" + st, "note": "the phone sent no sealed change"})
				continue
			}
			plain, derr := decryptPairBlob(blob)
			if derr != nil {
				logSync("Cloud change " + id + ": " + derr.Error())
				stuck = append(stuck, stuckDoc{id: id, typedAt: fbFieldStr(d, "created_at"), device: fbFieldStr(d, "device"), reason: derr.Error()})
				continue
			}
			var m map[string]interface{}
			if json.Unmarshal(plain, &m) != nil {
				logSync("Cloud change " + id + ": the opened envelope was not readable")
				continue
			}
			target := "fb-" + str(m["entry_id"])
			// 1.351: edit apni entry se pehle aa jaye to use abhi "applied"
			// mat likho - pehle yahi edit chupchaap kho jaata tha. Agli look
			// par entry mil jayegi aur edit usi par lagegi.
			if _, ok := phoneEntryByID(target); !ok {
				continue
			}
			out := applyPhoneChange(st, target, m)
			note := ""
			if out != nil {
				if b, _ := out["message"].(string); b != "" {
					note = b
				}
			}
			fbPatchEntry(tok, k.ProjectID, id, map[string]string{
				"status": "applied_" + st, "pc_at": nowStamp(), "note": note,
			})
			if okv, _ := out["ok"].(bool); okv {
				n++
				say("Phone change applied from the cloud:", st, note)
			}
			continue
		}
		var lines []phoneLine
		if raw := fbFieldStr(d, "lines"); raw != "" {
			json.Unmarshal([]byte(raw), &lines)
		}
		// 1.204: phone entry ko band lifafe me bhejta hai. Kholna yahin hota
		// hai; khol na sake to entry inbox me nahi jaati - adhoora data nahi.
		if blob := fbFieldStr(d, "blob"); blob != "" {
			plain, derr := decryptPairBlob(blob)
			if derr != nil {
				logSync("Cloud entry " + id + ": " + derr.Error())
				stuck = append(stuck, stuckDoc{id: id, typedAt: fbFieldStr(d, "created_at"), device: fbFieldStr(d, "device"), reason: derr.Error()})
				continue
			}
			var m map[string]interface{}
			if json.Unmarshal(plain, &m) != nil {
				logSync("Cloud entry " + id + ": the opened envelope was not readable")
				continue
			}
			pe := phoneEntryFromPairMap(m)
			if k := phoneEntryKey(pe.TypedAt, pe.Device); k != "" {
				taken[k] = true
			}
			pe.ID = "fb-" + id
			pe.From = "phone"
			pe.ReceivedAt = nowStamp()
			pe.Source = "cloud"
			pe.How = "cloud"
			pe.CloudDoc = id
			fresh, err := addPhoneEntry(pe)
			if err != nil {
				return n, err
			}
			fbPatchEntry(tok, k.ProjectID, id, map[string]string{
				"status": "in_pc", "pc_at": nowStamp(),
			})
			if fresh {
				n++
				say("Phone entry from the cloud (locked envelope):", pe.Type, pe.Party)
				autoWriteEntry(pe)
			}
			continue
		}
		typedAt := fbFieldStr(d, "created_at")
		if typedAt == "" {
			typedAt = nowStamp()
		}
		if k := phoneEntryKey(fbFieldStr(d, "created_at"), fbFieldStr(d, "device")); k != "" {
			taken[k] = true
		}
		e := phoneEntry{
			ID: "fb-" + id, From: "phone", TypedBy: fbFieldStr(d, "typed_by"),
			TypedAt: typedAt, ReceivedAt: nowStamp(),
			Device: strings.TrimSpace(fbFieldStr(d, "device")),
			// Source cloud hai - inbox par saaf dikhe ki ye dukaan ke bahar se
			// aayi thi, PC ke WiFi se nahi.
			Source: "cloud", How: "cloud",
			Type: fbFieldStr(d, "type"), TypeKey: fbFieldStr(d, "type_key"),
			Date: fbFieldStr(d, "date"), Party: fbFieldStr(d, "party"),
			Amount: fbFieldNum(d, "amount"), Narration: fbFieldStr(d, "narration"),
			Lines: lines, CloudDoc: id,
		}
		// 1.184: phone par chune gaye bill (Tally ke khule bill) aur on-account hissa.
		if rawBills := fbFieldStr(d, "bills"); rawBills != "" {
			var bl []phoneBill
			if json.Unmarshal([]byte(rawBills), &bl) == nil {
				e.Bills = bl
			}
		}
		e.BillTotal = fbFieldNum(d, "bill_total")
		e.OnAccount = fbFieldNum(d, "on_account")
		// 1.186: cash ya bank, aur bank ka instrument + number.
		e.Through = fbFieldStr(d, "through")
		e.BankLedger = fbFieldStr(d, "bank_ledger")
		e.Instrument = fbFieldStr(d, "instrument")
		e.InstrumentRef = fbFieldStr(d, "instrument_ref")
		e.InstrumentDate = fbFieldStr(d, "instrument_date")
		fresh, err := addPhoneEntry(e)
		if err != nil {
			return n, err
		}
		// Cloud par nishaan, taaki agli baar phir se inbox me na aaye.
		fbPatchEntry(tok, k.ProjectID, id, map[string]string{
			"status": "in_pc", "pc_at": nowStamp(),
		})
		if fresh {
			n++
			say("Phone entry from the cloud:", e.Type, e.Party)
			autoWriteEntry(e)
		}
	}
	// Jo khul nahi paaye: agar wahi entry (likhne ka waqt + device) is PC par
	// pahunch chuki hai, to ye purana tukda hai - cloud par nishaan lagta hai
	// aur ginti me nahi aata. Warna wahi ginti screen par jaati hai.
	for _, s := range stuck {
		if key := phoneEntryKey(s.typedAt, s.device); key != "" && taken[key] {
			fbPatchEntry(tok, k.ProjectID, s.id, map[string]string{
				"status": "superseded", "pc_at": nowStamp(),
				"note": "the same entry is already on this PC; this older copy was left behind",
			})
			logSync("Cloud entry " + s.id + ": the same entry is already on this PC - the older copy was marked superseded")
			continue
		}
		rxUnopenedAdd(s.reason)
	}
	if n > 0 {
		fbNote(true, fmt.Sprintf("took %d phone %s from the cloud", n, plural2(n, "entry", "entries")))
	}
	return n, nil
}

// fbPushEntryState: PC par jo hua (rad / theek kiya / likh diya) wo cloud par
// wapas, taaki phone par wahi dikhe.
func fbPushEntryState(docID string, fields map[string]string) {
	if strings.TrimSpace(docID) == "" {
		return
	}
	st.mu.Lock()
	on := st.settings.FBOn
	st.mu.Unlock()
	if !on {
		return
	}
	go func() {
		defer func() { recover() }()
		k, err := fbLoadKey()
		if err != nil {
			return
		}
		tok, err := fbAccessToken(k)
		if err != nil {
			return
		}
		fbPatchEntry(tok, k.ProjectID, docID, fields)
	}()
}

func plural2(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// fbQueryPending: sirf wo documents jo abhi pending hain (pending, edit_pending,
// delete_pending). Ye ek hi request hai, koi page nahi, aur jo nahi mila uska
// koi read nahi.
func fbQueryPending(tok, project string) ([]fbDoc, int, error) {
	q := `{"structuredQuery":{"from":[{"collectionId":"entries"}],` +
		`"where":{"fieldFilter":{"field":{"fieldPath":"status"},"op":"IN",` +
		`"value":{"arrayValue":{"values":[{"stringValue":"pending"},{"stringValue":"edit_pending"},{"stringValue":"delete_pending"}]}}}},` +
		`"limit":300}}`
	// wahi base jo list ka raasta use karta hai (test rig isse badalta hai)
	u := FirestoreAPI + "/projects/" + url.PathEscape(project) + "/databases/(default)/documents:runQuery"
	req, err := http.NewRequest("POST", u, strings.NewReader(q))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("the cloud could not be reached: %v", err)
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return nil, 0, fmt.Errorf("the pending-only query was refused: %s", strings.TrimSpace(string(b)))
	}
	var rows []struct {
		Document *fbDoc `json:"document"`
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		return nil, 0, fmt.Errorf("the cloud sent something unexpected")
	}
	keep := []fbDoc{}
	seen := 0
	for _, r := range rows {
		if r.Document == nil {
			continue // a readTime-only row: the query matched nothing more
		}
		seen++
		keep = append(keep, *r.Document)
	}
	return keep, seen, nil
}
