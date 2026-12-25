//go:build !console

package main

// 1.392: company ki apni pehchaan - GSTIN, pata, PAN, state, pincode, email,
// phone, CIN - Tally ke Company master se, EK hi baar, profile me.
//
// Kab chalta hai:
//   - sync khatam hone ke baad, agar is company ka profile abhi Tally se bhara
//     nahi gaya (pehla sync), ya
//   - profile kholne par, jab wo abhi tak bhara nahi gaya (report load nahi hua).
// Ek baar "tally_profile_at" lag gaya to dobara nahi chalta.
// Sirf khaali khaane bharta hai - jo user ne haath se likha, wo kabhi nahi badalta.
// Tally me kuch likha nahi jaata.

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

var companyProfileMu sync.Mutex
var companyProfileTried = map[string]time.Time{}

type tallyCompanyInfo struct {
	Name, Address, State, Pincode, Country, Email, Phone, Mobile, GSTIN, PAN, CIN, TAN string
}

var rePAN = regexp.MustCompile(`\b[A-Z]{5}[0-9]{4}[A-Z]\b`)

func allTags(x, tag string) []string {
	re := regexp.MustCompile(`(?is)<` + tag + `(?:\s[^>]*)?>\s*(?:<!\[CDATA\[)?\s*([^<]*?)\s*(?:\]\]>)?\s*</` + tag + `>`)
	out := []string{}
	for _, m := range re.FindAllStringSubmatch(x, -1) {
		if v := strings.TrimSpace(xmlUnesc(m[1])); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func companyInfoFrom(block string) tallyCompanyInfo {
	c := tallyCompanyInfo{
		Name:    tagAny(block, "NAME", "BASICCOMPANYNAME", "COMPANYNAME"),
		State:   tagAny(block, "STATENAME", "STATE", "PRIORSTATENAME"),
		Pincode: tagAny(block, "PINCODE", "PIN"),
		Country: tagAny(block, "COUNTRYNAME", "COUNTRY"),
		Email:   tagAny(block, "EMAIL", "EMAILID"),
		Phone:   tagAny(block, "PHONENUMBER", "PHONE", "TELEPHONE"),
		Mobile:  tagAny(block, "MOBILENO", "MOBILENUMBER", "MOBILENUMBERS"),
		CIN:     tagAny(block, "CINNUMBER", "CORPORATEIDENTITYNO", "CIN"),
		TAN:     tagAny(block, "TANUMBER", "TANNUMBER", "TAN"),
	}
	c.Address = strings.Join(allTags(block, "ADDRESS"), "\n")
	if g := companyGSTINFrom(block); g != "" {
		c.GSTIN = g
	}
	if p := strings.ToUpper(strings.ReplaceAll(tagAny(block, "INCOMETAXNUMBER", "PANNUMBER", "PAN", "PANIT"), " ", "")); rePAN.MatchString(p) {
		c.PAN = rePAN.FindString(p)
	} else if len(c.GSTIN) == 15 {
		// GSTIN ke 3rd se 12th akshar hi PAN hain - ye niyam hai, andaza nahi.
		c.PAN = c.GSTIN[2:12]
	}
	return c
}

// fetchTallyCompanyInfo: Tally se is company ka master. Company ka naam
// mile tabhi - doosri company ka pata kabhi nahi.
func fetchTallyCompanyInfo(company string) (tallyCompanyInfo, bool) {
	if company == "" || isOffline() {
		return tallyCompanyInfo{}, false
	}
	fetches := []string{
		"Name,Address,StateName,PinCode,CountryName,Email,PhoneNumber,MobileNo,IncomeTaxNumber,GSTRegistrationNumber,GSTIN,CINNumber,TANumber",
		"Name,Address,StateName,PinCode,Email,PhoneNumber,IncomeTaxNumber",
	}
	for _, f := range fetches {
		raw, err := tallyPostTimeout(companyFetchXML(company, "MunshiCompanyProfile", "Company", f), "text/xml", 8*time.Second)
		if err != nil {
			continue
		}
		clean, _ := sanitizeXML(raw)
		blocks := tagBlocks(clean, "COMPANY")
		for _, b := range blocks {
			c := companyInfoFrom(b)
			// <COMPANY NAME="..."> bhi ho sakta hai.
			if c.Name == "" {
				if m := regexp.MustCompile(`(?i)<COMPANY\s+NAME="([^"]*)"`).FindStringSubmatch(b); m != nil {
					c.Name = xmlUnesc(m[1])
				}
			}
			if c.Name != "" && !strings.EqualFold(strings.TrimSpace(c.Name), strings.TrimSpace(company)) {
				continue
			}
			if c.Name == "" && len(blocks) > 1 {
				continue
			}
			if c.Address != "" || c.GSTIN != "" || c.State != "" || c.PAN != "" || c.Email != "" {
				return c, true
			}
		}
	}
	return tallyCompanyInfo{}, false
}

func companyProfileDone(company string) bool {
	b, err := os.ReadFile(spiceProfilePathFor(company))
	if err != nil {
		return false
	}
	m := map[string]interface{}{}
	json.Unmarshal(b, &m)
	return strings.TrimSpace(asStr(m["tally_profile_at"])) != ""
}

// ensureCompanyProfileFromTally: ek hi baar. force=false par agar pehle bhar
// chuka hai to kuch nahi; 10 minute me ek se zyada koshish bhi nahi.
func ensureCompanyProfileFromTally(company string) {
	company = strings.TrimSpace(company)
	if company == "" || demoOn() {
		return
	}
	companyProfileMu.Lock()
	defer companyProfileMu.Unlock()
	if companyProfileDone(company) {
		return
	}
	if t, ok := companyProfileTried[strings.ToLower(company)]; ok && time.Since(t) < 10*time.Minute {
		return
	}
	companyProfileTried[strings.ToLower(company)] = time.Now()
	c, ok := fetchTallyCompanyInfo(company)
	if !ok {
		return
	}
	path := spiceProfilePathFor(company)
	if _, err := os.Stat(path); err != nil {
		adoptLegacyProfile(company)
	}
	out := map[string]interface{}{}
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &out)
	}
	fill := func(k, v string) {
		v = strings.TrimSpace(v)
		if v == "" {
			return
		}
		if strings.TrimSpace(asStr(out[k])) == "" {
			out[k] = v
		}
	}
	fill("name", c.Name)
	fill("address", c.Address)
	fill("state", c.State)
	fill("pincode", c.Pincode)
	fill("country", c.Country)
	fill("email", c.Email)
	fill("phone1", c.Phone)
	if c.Mobile != "" && c.Mobile != c.Phone {
		fill("phone2", c.Mobile)
	}
	fill("gstin", c.GSTIN)
	fill("pan", c.PAN)
	fill("cin", c.CIN)
	fill("tan", c.TAN)
	out["company"] = company
	out["tally_profile_at"] = nowStamp()
	if err := os.MkdirAll(spiceDirFor(company), 0755); err != nil {
		return
	}
	if b, err := json.MarshalIndent(out, "", "  "); err == nil {
		_ = os.WriteFile(path, b, 0644)
	}
	if c.GSTIN != "" && CUR_GSTIN == "" {
		CUR_GSTIN = c.GSTIN
		CUR_GSTIN_FROM_TALLY = true
	}
}
