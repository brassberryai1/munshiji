package main

// 1.108: Tally ki List of Groups - group ka apna parent.
//
// Balance Sheet Schedule III heads par tabhi ban sakti hai jab pata ho ki
// ledger kis group me hai AUR wo group kis group ke neeche hai. Ledger ka
// direct group to List of Accounts se pehle se aata hai; group ka parent
// isi list se aata hai.
//
// Guard: ek hi koshish. Pre-send check fail, Tally ka error, "Unknown
// Request", khaali jawab - har haal me chhod diya jaata hai aur sync waisa
// hi chalta rehta hai. Koi retry nahi, koi loop nahi.

import (
	"regexp"
	"strings"
	"time"
)

var (
	GROUP_PARENTS    = map[string]string{}
	GROUP_CHAIN_NOTE = ""
)

var reGroupNameAttr = regexp.MustCompile(`(?i)\bNAME="([^"]*)"`)

// readGroupChainOnce: group -> parent. rows count aur note lautaata hai.
func readGroupChainOnce() (map[string]string, int, string) {
	body := builtinColl("List of Groups")
	if err := validateTallyRequest(body); err != nil {
		return nil, 0, "the group request did not pass the pre-send check, so it was not sent: " + firstChars(err.Error(), 140)
	}
	resp, err := tallyPostQuiet(body, "text/xml", 15*time.Second)
	if err != nil {
		return nil, 0, "Tally did not answer the group list: " + firstChars(err.Error(), 140)
	}
	if strings.TrimSpace(resp) == "" {
		return nil, 0, "Tally sent an empty answer for the group list"
	}
	low := strings.ToLower(resp)
	if strings.Contains(low, "unknown request") || strings.Contains(low, "could not find") || strings.Contains(low, "no such") {
		return nil, 0, "Tally did not accept the group collection: " + firstChars(strings.Join(strings.Fields(stripTags(resp)), " "), 160)
	}
	out := map[string]string{}
	for _, blk := range tagBlocks(resp, "GROUP") {
		name := ""
		if m := reGroupNameAttr.FindStringSubmatch(blk); len(m) == 2 {
			name = strings.TrimSpace(unescapeXML(m[1]))
		}
		if name == "" {
			name = strings.TrimSpace(unescapeXML(tagVal(blk, "NAME")))
		}
		parent := strings.TrimSpace(unescapeXML(tagVal(blk, "PARENT")))
		if parentIsRoot(parent) {
			parent = ""
		}
		// 1.139: upar wale group (jinka koi parent nahi) bhi list me rehte
		// hain, khaali parent ke saath. Pehle wo chhoot jaate the, aur phir
		// har ledger ka group - jo aisa hi ek top-level group hai - "list me
		// nahi mila" lagta tha.
		if name == "" {
			continue
		}
		out[name] = parent
	}
	if len(out) == 0 {
		return nil, 0, "the group list came back without a group and its parent in any row"
	}
	return out, len(out), ""
}
