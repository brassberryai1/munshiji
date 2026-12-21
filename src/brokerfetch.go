package main

// 1.148: Broker ka naam seedha voucher ke apne field se.
//
// Day Book ka export Rajiv ke TDL wale UDF (VCHSalesmanName) hamesha nahi
// bhejta, isliye Brokerage screen par naam nahi aata tha. Yahan ek chhoti
// collection maangi jaati hai - sirf Date, Voucher No, Type, Party aur wahi
// teen field jo uske TDL me hain (Salesman1.txt: VCHSalesmanName,
// MSVCHSalesman; for Dalali.txt: TDLFREIGHT). Jo naam mila wo Day Book ke
// usi voucher par jod diya jaata hai (date + number + type se), aur ek file
// me yaad rehta hai, taaki chhote sync me bhi purane vouchers ka naam na
// jaye. Ek hi koshish; fail ho to sync waisa hi chalta hai aur log me ek line.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const brokerCollName = "MunshiBrokerVouchers"

func brokerFetchRequest() string {
	return collExport(brokerCollName, "Voucher",
		"Date, VoucherNumber, VoucherTypeName, PartyLedgerName, VCHSalesmanName, MSVCHSalesman, TDLFREIGHT")
}

func brokerCachePath() string { return filepath.Join(BASE_DIR, PRIVATE_DIR, "broker-names.json") }

func brokerKey(date, no, typ string) string {
	return ymdOnly(date) + "|" + strings.ToLower(strings.TrimSpace(no)) + "|" + strings.ToLower(strings.TrimSpace(typ))
}

// parseBrokerVouchers: jawab ke har VOUCHER se key -> broker.
func parseBrokerVouchers(resp string) map[string]string {
	out := map[string]string{}
	for _, m := range reVoucherBlock.FindAllStringSubmatch(resp, -1) {
		blk := m[1]
		typ := tagVal(blk, "VOUCHERTYPENAME")
		if typ == "" {
			typ = attrVal(m[0], "VCHTYPE")
		}
		k := brokerKey(tagVal(blk, "DATE"), tagVal(blk, "VOUCHERNUMBER"), typ)
		u := udfLineMap(udfLinesOf(blk))
		name := strings.TrimSpace(u["SALESMANNAME"])
		if name == "" || strings.HasPrefix(k, "|") {
			continue
		}
		out[k] = name
	}
	return out
}

// mergeBrokers: Day Book rows par naam jodo, jahan pehle se nahi hai.
func mergeBrokers(rows []map[string]string, names map[string]string) int {
	n := 0
	for _, r := range rows {
		k := brokerKey(pick(r, "date", "voucherdate"), pick(r, "vouchernumber", "no"), pick(r, "vouchertypename", "type"))
		name := names[k]
		if name == "" {
			continue
		}
		if udfLineMap(r["_udf"])["SALESMANNAME"] != "" {
			continue
		}
		if strings.TrimSpace(r["_udf"]) != "" {
			r["_udf"] += "\n"
		}
		r["_udf"] += "SALESMANNAME\t" + name
		n++
	}
	return n
}

// fetchBrokerNames: sync ke beech ek baar. Saved naam + Tally ke naye.
func fetchBrokerNames(rows []map[string]string) {
	saved := map[string]string{}
	if b, err := os.ReadFile(brokerCachePath()); err == nil {
		json.Unmarshal(b, &saved)
	}
	note := ""
	if IMPORT_FILE == "" && !isOffline() && !BUSY {
		body := brokerFetchRequest()
		if err := validateTallyRequest(body); err != nil {
			note = "not asked (" + firstChars(err.Error(), 80) + ")"
		} else {
			t0 := time.Now()
			resp, err := tallyPostQuiet(body, "text/xml", 45*time.Second)
			switch {
			case err != nil:
				note = "Tally did not answer (" + firstChars(err.Error(), 60) + ")"
			case strings.TrimSpace(tagVal(resp, "LINEERROR")) != "":
				note = "Tally refused: " + firstChars(tagVal(resp, "LINEERROR"), 80)
			default:
				_, decoded := detectEncoding([]byte(resp))
				clean, _ := sanitizeXML(string(decoded))
				got := parseBrokerVouchers(clean)
				for k, v := range got {
					saved[k] = v
				}
				note = fmt.Sprintf("%d vouchers carry a broker name in Tally %s", len(got), secsText(time.Since(t0).Seconds()))
				if len(got) == 0 {
					note += ". If the Broker Report in Tally shows names, open Tally with the Salesman TDL loaded and sync again"
				}
				if b, err := json.Marshal(saved); err == nil {
					os.MkdirAll(filepath.Join(BASE_DIR, PRIVATE_DIR), 0755)
					saveFileAtomic(brokerCachePath(), b)
				}
			}
		}
	} else {
		note = "Tally not asked this time"
	}
	n := mergeBrokers(rows, saved)
	logSync(fmt.Sprintf("Broker names: %s; %d vouchers got their broker from this", note, n))
}

// udfLineMap: "NAAM\tvalue" lines -> map.
func udfLineMap(lines string) map[string]string {
	m := map[string]string{}
	for _, ln := range splitLines(lines) {
		if i := strings.Index(ln, "\t"); i > 0 {
			m[strings.TrimSpace(ln[:i])] = strings.TrimSpace(ln[i+1:])
		}
	}
	return m
}
