//go:build !console

package main

// companybank.go - invoice ke bank details kis company ke hain.
//
// Do jagah se aate hain:
//  1. Tally jo khud jaanta hai: bank ka naam, A/c number, IFSC, branch, GSTIN.
//     Ye usi collection raaste se padha jaata hai jo masters ke liye chalta hai.
//  2. Jo Tally me nahi hota - UPI ID, logo, signature, FSSAI - wo uske bhare
//     hue profile me, aur wo profile company ke naam se bandha hota hai.
//
// Rule: Tally ka jawab hamesha jeetta hai. Tally ne kuch nahi bheja to profile
// ka likha hua. Dono khaali to khaali - kisi doosri company ka yaad rakha hua
// number kabhi nahi.
//
// Ye sirf padhta hai. Tally me kuch likha nahi jaata.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type companyBankDetails struct {
	Company   string `json:"company"`
	Bank      string `json:"bank"`
	ACNo      string `json:"ac_no"`
	Branch    string `json:"branch"`
	IFSC      string `json:"ifsc"`
	GSTIN     string `json:"gstin"`
	FromTally bool   `json:"from_tally"`
	Route     string `json:"route"`
	ReadAt    string `json:"read_at"`
	Note      string `json:"note,omitempty"`
}

func companyBankDir() string { return filepath.Join(privateDir(), "company-bank") }

// slugOf: company ke naam ka file-safe roop. "Spice House" -> "spice-house".
func slugOf(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = "company"
	}
	return out
}

func companyBankPath(company string) string {
	return filepath.Join(companyBankDir(), slugOf(company)+".json")
}

func companyFetchXML(company, name, typeName, fetch string) string {
	sv := "<STATICVARIABLES><SVEXPORTFORMAT>$$SysName:XML</SVEXPORTFORMAT>"
	if company != "" {
		sv += "<SVCURRENTCOMPANY>" + xesc(company) + "</SVCURRENTCOMPANY>"
	}
	sv += "</STATICVARIABLES>"
	return `<ENVELOPE>
<HEADER><VERSION>1</VERSION><TALLYREQUEST>Export</TALLYREQUEST><TYPE>Collection</TYPE><ID>` + name + `</ID></HEADER>
<BODY><DESC>` + sv + `
<TDL><TDLMESSAGE>
<COLLECTION NAME="` + name + `" ISMODIFY="No">
<TYPE>` + typeName + `</TYPE>
<FETCH>` + fetch + `</FETCH>
</COLLECTION>
</TDLMESSAGE></TDL></DESC></BODY></ENVELOPE>`
}

var bankTagRes = map[string]*regexp.Regexp{}

func xmlUnesc(s string) string {
	return strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&apos;", "'").Replace(s)
}

// tagAny: jo bhi naam Tally ne bheja ho, usi ka pehla khaali-na-ho aisa value.
// Tally ki field ke naam version se version badalte hain, isliye har jagah
// naam ki list di jaati hai.
func tagAny(x string, names ...string) string {
	for _, n := range names {
		re, ok := bankTagRes[n]
		if !ok {
			re = regexp.MustCompile(`(?is)<` + n + `(?:\s[^>]*)?>\s*(?:<!\[CDATA\[)?\s*([^<]*?)\s*(?:\]\]>)?\s*</` + n + `>`)
			bankTagRes[n] = re
		}
		if m := re.FindStringSubmatch(x); m != nil {
			if v := strings.TrimSpace(xmlUnesc(m[1])); v != "" {
				return v
			}
		}
	}
	return ""
}

func bankFieldsOf(x string) companyBankDetails {
	return companyBankDetails{
		Bank:   tagAny(x, "BANKNAME", "BANK", "BANKNAMES", "BANKACCOUNTNAME"),
		ACNo:   tagAny(x, "BANKACCOUNTNUMBER", "ACCOUNTNUMBER", "ACNO", "BANKACNO"),
		IFSC:   tagAny(x, "IFSCCODE", "IFSC", "BANKIFSC"),
		Branch: tagAny(x, "BRANCHNAME", "BANKBRANCH", "BRANCH"),
		GSTIN:  tagAny(x, "PARTYGSTIN", "GSTIN", "GSTREGISTRATIONNUMBER"),
	}
}

func (d companyBankDetails) empty() bool {
	return d.Bank == "" && d.ACNo == "" && d.IFSC == "" && d.Branch == ""
}

// fetchCompanyBankFromTally: do raaste, kram se. Pehla jo poora jawab de, wahi.
// Ek se zyada bank ledger mile aur unke numbers alag hon to koi chunav nahi -
// wo company "Tally ne saaf nahi bataya" kehlati hai, aur profile chalti hai.
func fetchCompanyBankFromTally(company string) (companyBankDetails, error) {
	out := companyBankDetails{Company: company}
	if isOffline() {
		out.Note = "Tally is not answering on port 9000"
		return out, nil
	}
	// 1. Company object - jo TallyPrime company par bank details rakhta hai.
	raw, err := tallyPostTimeout(companyFetchXML(company, "MunshiCompanyBank", "Company",
		"Name,BankName,BankAccountNumber,IFSC,BankBranch,BranchName,GSTIN,PartyGSTIN"), "text/xml", 6*time.Second)
	if err == nil {
		clean, _ := sanitizeXML(raw)
		if d := bankFieldsOf(clean); !d.empty() {
			d.Company, d.FromTally, d.Route = company, true, "company"
			d.GSTIN = firstNonEmpty(d.GSTIN, out.GSTIN)
			return d, nil
		}
	}
	// 2. Bank ledger - jahan Tally me bank ka A/c aur IFSC aam taur par hote hain.
	raw2, err2 := tallyPostTimeout(companyFetchXML(company, "MunshiBankLedgers", "Ledger",
		"Name,Parent,BankAccountNumber,IFSC,BankName,BranchName"), "text/xml", 6*time.Second)
	if err2 == nil {
		clean2, _ := sanitizeXML(raw2)
		d, n := bankFromLedgerXML(clean2)
		if n == 1 {
			d.Company, d.FromTally, d.Route = company, true, "bank-ledger"
			return d, nil
		}
		if n > 1 {
			out.Note = "Tally has more than one bank account in this company, so none was picked"
			return out, nil
		}
	}
	if err != nil && err2 != nil {
		out.Note = firstChars(err.Error(), 120)
	}
	return out, nil
}

func readCompanyBankCache(company string) companyBankDetails {
	var d companyBankDetails
	if raw, err := os.ReadFile(companyBankPath(company)); err == nil {
		_ = json.Unmarshal(raw, &d)
	}
	return d
}

func saveCompanyBankCache(d companyBankDetails) {
	if d.Company == "" || !d.FromTally {
		return
	}
	_ = os.MkdirAll(companyBankDir(), 0o755)
	if b, err := json.MarshalIndent(d, "", "  "); err == nil {
		_ = os.WriteFile(companyBankPath(d.Company), b, 0o644)
	}
}

// refreshCompanyBank: har sync ke baad. Tally ka jawab hi sach hai, isliye
// cache usi se badalta hai. Tally kuch na bheje to purana cache waisa hi
// rehta hai - par wo sirf usi company ka, aur wo bhi tab jab Tally jawab na de.
func refreshCompanyBank(company string) companyBankDetails {
	if strings.TrimSpace(company) == "" {
		return companyBankDetails{}
	}
	d, _ := fetchCompanyBankFromTally(company)
	if d.FromTally {
		d.ReadAt = time.Now().Format(time.RFC3339)
		saveCompanyBankCache(d)
		return d
	}
	return d
}

// applyCompanyBank: invoice ka profile Tally ke bataye hue bank details ke
// saath mila deta hai. Tally ka jawab pehle, phir uske bhare hue profile ka.
// Dono khaali to khaali hi chhapta hai - koi purana number nahi.
func applyCompanyBank(pr *spiceProfile) {
	if pr == nil {
		return
	}
	bank, acno, branch, ifsc, gstin, _ := bankForInvoice(*pr)
	pr.Bank, pr.ACNo, pr.Branch, pr.IFSC = bank, acno, branch, ifsc
	if gstin != "" {
		pr.GSTIN = gstin
	}
}

// bankFromLedgerXML: bank ledger wale jawab me se ek hi account nikle to wahi.
// Ek se zyada alag accounts hon to koi chunav nahi - ginti lauta di jaati hai.
func bankFromLedgerXML(clean string) (companyBankDetails, int) {
	var found []companyBankDetails
	seen := map[string]bool{}
	for _, blk := range strings.Split(clean, "<LEDGER ") {
		if !strings.Contains(blk, "<") {
			continue
		}
		d := bankFieldsOf(blk)
		if d.ACNo == "" && d.IFSC == "" {
			continue
		}
		key := strings.ToLower(d.ACNo + "|" + d.IFSC)
		if seen[key] {
			continue
		}
		seen[key] = true
		found = append(found, d)
	}
	if len(found) == 1 {
		return found[0], 1
	}
	return companyBankDetails{}, len(found)
}

// bankForInvoice: invoice chhapte waqt. Pehle Tally se poocho (wo company jo
// abhi khuli hai), na mile to usi company ka aakhri padha hua, warna profile.
// Lautata hai: bank, acno, branch, ifsc, gstin, aur "kahan se aaya".
func bankForInvoice(pr spiceProfile) (bank, acno, branch, ifsc, gstin, source string) {
	company := lastKnownCompany()
	t := companyBankDetails{}
	if company != "" {
		if live, _ := fetchCompanyBankFromTally(company); live.FromTally {
			t = live
			t.ReadAt = time.Now().Format(time.RFC3339)
			saveCompanyBankCache(t)
		} else if c := readCompanyBankCache(company); c.FromTally && c.Company == company {
			t = c
		}
	}
	bank = firstNonEmpty(t.Bank, pr.Bank)
	acno = firstNonEmpty(t.ACNo, pr.ACNo)
	branch = firstNonEmpty(t.Branch, pr.Branch)
	ifsc = firstNonEmpty(t.IFSC, pr.IFSC)
	gstin = firstNonEmpty(t.GSTIN, pr.GSTIN)
	switch {
	case t.FromTally:
		source = "tally"
	case bank != "" || acno != "" || ifsc != "" || branch != "":
		source = "profile"
	}
	return
}
