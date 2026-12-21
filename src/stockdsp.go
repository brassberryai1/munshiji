package main

// 1.129: Stock Summary ka asli jawab DSP envelope me aata hai, voucher wale
// shape me nahi:
//
//   <DSPACCNAME><DSPDISPNAME>Black Pepper</DSPDISPNAME></DSPACCNAME>
//   <DSPSTKINFO><DSPSTKCL>
//     <DSPCLQTY>7960.10 KGS</DSPCLQTY>
//     <DSPCLRATE>677.94</DSPCLRATE>
//     <DSPCLAMTA>-5396452.67</DSPCLAMTA>
//   </DSPSTKCL></DSPSTKINFO>
//
// Isliye generic row parser ise stock nahi samajhta. Ye function seedha isi
// shape ko padhta hai: naam DSPDISPNAME se, qty/rate/amount DSPCL* se. Qty me
// unit value ke andar hi aata hai, aur amount negative ho sakta hai - dono
// yahan sambhale jaate hain.

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	dspNameRe = regexp.MustCompile(`(?is)<DSPDISPNAME>(.*?)</DSPDISPNAME>`)
	dspQtyRe  = regexp.MustCompile(`(?is)<DSPCLQTY>(.*?)</DSPCLQTY>`)
	dspRateRe = regexp.MustCompile(`(?is)<DSPCLRATE>(.*?)</DSPCLRATE>`)
	dspAmtRe  = regexp.MustCompile(`(?is)<DSPCLAMTA>(.*?)</DSPCLAMTA>`)
)

// stockFromDSP: DSP envelope se stock rows. Kuch na mile to nil.
func stockFromDSP(raw []byte) []map[string]string {
	if len(raw) == 0 || !strings.Contains(strings.ToUpper(string(raw)), "DSPACCNAME") {
		return nil
	}
	// 1.172: diagnostics ka text kabhi item ka naam nahi ban sakta. Jo blob
	// "reply [" ya "reply head:" jaisa diagnostic lagta hai, wo reject.
	head := string(raw)
	if i := strings.Index(head, "DSPACCNAME"); i > 400 {
		head = head[:400]
	}
	if strings.Contains(head, "reply head:") || strings.Contains(head, "reply [") {
		return nil
	}
	names := dspNameRe.FindAllStringSubmatch(string(raw), -1)
	if len(names) == 0 {
		return nil
	}
	qtys := dspQtyRe.FindAllStringSubmatch(string(raw), -1)
	rates := dspRateRe.FindAllStringSubmatch(string(raw), -1)
	amts := dspAmtRe.FindAllStringSubmatch(string(raw), -1)
	var out []map[string]string
	for i, m := range names {
		name := strings.TrimSpace(m[1])
		if name == "" {
			continue
		}
		r := map[string]string{"item": name}
		if i < len(qtys) {
			r["qty"] = strings.TrimSpace(qtys[i][1])
		}
		if i < len(rates) {
			r["rate"] = strings.TrimSpace(rates[i][1])
		}
		if i < len(amts) {
			r["amount"] = strings.TrimSpace(amts[i][1])
		}
		out = append(out, r)
	}
	return out
}

// stockRowsFromRaw: sync ke rakhe hue raw replies me se Stock Summary wala
// jawab nikaal ke DSP shape se padhna.
func stockRowsFromRaw() []map[string]string {
	// 1.172: pehle asli jawab - proven.go me Stock Summary ka clean XML.
	if STOCK_REPLY_XML != "" {
		if rows := stockFromDSP([]byte(STOCK_REPLY_XML)); len(rows) > 0 {
			return rows
		}
	}
	for _, blk := range SYNC_RAW {
		if strings.HasPrefix(blk, "Stock Summary:") {
			if rows := stockFromDSP([]byte(strings.TrimPrefix(blk, "Stock Summary:"))); len(rows) > 0 {
				return rows
			}
		}
	}
	return nil
}

// dspQtyNum: "7960.10 KGS" -> 7960.10, unit alag.
func dspQtyNum(v string) (float64, string) {
	f := strings.Fields(strings.TrimSpace(v))
	if len(f) == 0 {
		return 0, ""
	}
	n, _ := strconv.ParseFloat(strings.Trim(f[0], ","), 64)
	unit := ""
	if len(f) > 1 {
		unit = f[1]
	}
	return n, unit
}
