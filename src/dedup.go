package main

// dedup.go - ek voucher ek hi baar.
//
// 1.172: Tally ka Day Book do shaklon me aata hai - har voucher ki ek row, ya
// har ledger line ki alag row. Doosri shakal me ek hi voucher teen baar gina
// jaata tha, aur tab Receipts ka jod poore book ke jod se bada ho jaata tha
// (Rajiv ke PC par 41,48,52,536 receipts jab sab 370 voucher ka jod
// 2,83,23,144.86 tha). Yahi wo galti hai jo "number jo apne aap se bada ho"
// dikhti hai.
//
// Pehchan: date + voucher number + type. Jis row me number hi nahi, wo alag
// row maani jaati hai - bina pehchan ke do rows ko ek maan lena us se bura hai.

import "strings"

var VCH_DEDUP int

// voucherIdentity: Tally ki apni pehchaan, agar usne bheji ho. GUID pehle
// (naam badalne par bhi wahi rehta hai), phir ALTERID. Na ho to khaali - aur
// tab date|number|type hi pehchan hai.
func voucherIdentity(r map[string]string) string {
	if g := strings.TrimSpace(pick(r, "guid", "voucherguid")); g != "" {
		return "guid:" + strings.ToLower(g)
	}
	if a := strings.TrimSpace(pick(r, "alterid", "voucheralterid")); a != "" && a != "0" {
		return "alter:" + a
	}
	return ""
}

func dedupDayBook(rows []map[string]string) ([]map[string]string, int) {
	before := len(rows)
	rows = dedupVouchers(rows)
	if len(rows) < 2 {
		return rows, 0
	}
	seen := map[string]bool{}
	out := make([]map[string]string, 0, len(rows))
	dropped := 0
	for _, r := range rows {
		no := strings.TrimSpace(pick(r, "vouchernumber", "voucher_number", "vno"))
		// 1.228: jahan Tally ne apni pehchaan (GUID / ALTERID) bheji ho, wahi
		// pehchan hai - date, number aur type ka jod do voucher ko ek maan
		// sakta hai jabki wo do hain (ek hi din, ek hi number).
		if id := voucherIdentity(r); id != "" {
			key := "id|" + id
			if seen[key] {
				dropped++
				continue
			}
			seen[key] = true
			out = append(out, r)
			continue
		}
		if no == "" {
			out = append(out, r)
			continue
		}
		key := strings.ToLower(strings.TrimSpace(pick(r, "date", "voucherdate"))) + "|" +
			strings.ToLower(no) + "|" +
			strings.ToLower(strings.TrimSpace(pick(r, "vouchertypename", "vouchertype", "type")))
		if seen[key] {
			dropped++
			continue
		}
		seen[key] = true
		out = append(out, r)
	}
	VCH_DEDUP = before - len(out)
	return out, VCH_DEDUP
}
