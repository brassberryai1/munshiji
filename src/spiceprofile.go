//go:build !console

package main

// 1.68: invoice ka jo hissa Rajiv ka apna hai - naam, pata, phone, FSSAI,
// GSTIN, bank, terms, declaration, logo, QR, signature - wo kabhi build ke
// andar nahi jaata. Zip me sirf layout ka code hota hai. Ye saari cheezein
// uske PC par privateDir()/spice-invoice/ se padhi jaati hain: details
// settings.json ke "spice_invoice" hisse me, aur teen PNG usi folder me.
// Jo set nahi hai wo khaali chhapta hai - koi banaya hua figure nahi.

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type spiceProfile struct {
	Name    string
	Address string
	Phone1  string
	Phone2  string
	FSSAI   string
	GSTIN   string
	Email   string
	Bank    string
	ACNo    string
	Branch  string
	IFSC    string
	UPI     string
	Terms   []string
	Decl    []string
	Juris   string
	// 1.95: invoice ka format - "full" (letterhead page) ya "pre" (pre-printed
	// paper, upar ki jagah khaali). Dono ek hi voucher se bante hain.
	InvFormat string
	Logo      string
	QR        string
	Sign      string
	ForLine   string
	Ribbon    string
	// Kis company ka profile hai. Company badalne par profile badalta hai -
	// doosri company ke bank details kabhi is bill par nahi.
	Company string
}

func spiceDir() string { return filepath.Join(privateDir(), "spice-invoice") }

func spiceProfilePath() string { return filepath.Join(spiceDir(), "profile.json") }

// spiceDirFor: har company ka apna folder. Company khaali ho to purana wala
// hi raasta (jahan pehle se uski settings hain).
func spiceDirFor(company string) string {
	if strings.TrimSpace(company) == "" {
		return spiceDir()
	}
	return filepath.Join(spiceDir(), "companies", slugOf(company))
}

func spiceProfilePathFor(company string) string {
	return filepath.Join(spiceDirFor(company), "profile.json")
}

func readImageURI(path string) string {
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b)
}

// lines: ek string ko line-break par todkar khaali lines hata deta hai.
func lines(s string) []string {
	var out []string
	for _, ln := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		if t := strings.TrimSpace(ln); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// loadSpiceProfile: jo company abhi khuli hai usi ka profile.
func loadSpiceProfile() spiceProfile { return loadSpiceProfileFor(lastKnownCompany()) }

// adoptLegacyProfile: pehle ek hi profile thi, bina company ke. Pehli baar
// kisi company ke saath padhi jaaye to usi company ke naam par ek copy ban
// jaati hai - purani file waisi hi rehti hai. Uske baad wo profile sirf usi
// company ke liye khulti hai, kisi doosri ke liye nahi.
func adoptLegacyProfile(company string) {
	if strings.TrimSpace(company) == "" {
		return
	}
	raw, err := os.ReadFile(spiceProfilePath())
	if err != nil {
		return
	}
	var all map[string]interface{}
	if json.Unmarshal(raw, &all) != nil || all == nil {
		return
	}
	// 1.368: naam badalne par profile chhoot na jaye. Par sirf tab jab purani
	// company Tally ki aakhri list me na ho - warna wo doosri company hai aur
	// uske bill par pehli company ka bank account kabhi nahi jaana chahiye.
	// List hi nahi pata to bhi chhod do: bina sabooot ke copy nahi.
	if c := strings.TrimSpace(asStr(all["company"])); c != "" && !sameName(c, company) {
		if companyStillOpen(c) || len(knownCompanyNames()) == 0 {
			return
		}
	}
	all["company"] = company
	b, err := json.MarshalIndent(all, "", "  ")
	// 1.383: marshal fail ho to file ko chhedo hi nahi. Pehle yahan nil bytes
	// likh diye jaate the aur profile khaali ho jaati thi.
	if err != nil {
		return
	}
	// Purani file par bhi company likh do. Warna doosri company bhi usi purani
	// file ko apna maan legi - aur uske bill par pehli company ka bank chhap
	// jayega. Ek hi profile, ek hi company.
	_ = os.WriteFile(spiceProfilePath(), b, 0o644)
	dst := spiceDirFor(company)
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dst, "profile.json"), b, 0o644)
	for _, n := range []string{"logo.png", "qr.png", "sign.png", "for.png", "ribbon.png"} {
		if src, err := os.ReadFile(filepath.Join(spiceDir(), n)); err == nil {
			_ = os.WriteFile(filepath.Join(dst, n), src, 0o644)
		}
	}
}

// saveInvoiceFormat: invoice ka format us company ke profile me, wahi ek
// value. Print screen aur Settings dono isi ko likhte hain - do jagah, ek jawab.
func saveInvoiceFormat(company, format string) {
	format = strings.ToLower(strings.TrimSpace(format))
	if format != "" && format != "full" && format != "pre" && format != "blue" {
		return
	}
	path := spiceProfilePathFor(company)
	if company != "" {
		if _, err := os.Stat(path); err != nil {
			adoptLegacyProfile(company)
		}
	}
	out := map[string]interface{}{}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	if out == nil {
		out = map[string]interface{}{}
	}
	if format == "" {
		delete(out, "invoice_format")
	} else {
		out["invoice_format"] = format
	}
	if company != "" {
		out["company"] = company
	}
	if err := os.MkdirAll(spiceDirFor(company), 0o755); err != nil {
		return
	}
	if b, err := json.MarshalIndent(out, "", "  "); err == nil {
		_ = os.WriteFile(path, b, 0o644)
	}
}

func loadSpiceProfileFor(company string) spiceProfile {
	var p spiceProfile
	p.Company = company
	dir := spiceDirFor(company)
	path := spiceProfilePathFor(company)
	if company != "" {
		if _, err := os.Stat(path); err != nil {
			adoptLegacyProfile(company)
		}
	}
	if raw, err := os.ReadFile(path); err == nil {
		var all map[string]interface{}
		if json.Unmarshal(raw, &all) == nil {
			{
				sub := all
				g := func(k string) string { return strings.TrimSpace(asStr(sub[k])) }
				p.Name = g("name")
				p.Address = g("address")
				p.Phone1 = g("phone1")
				p.Phone2 = g("phone2")
				p.FSSAI = g("fssai")
				p.GSTIN = g("gstin")
				p.Email = g("email")
				p.Bank = g("bank")
				p.ACNo = g("ac_no")
				p.Branch = g("branch")
				p.IFSC = g("ifsc")
				p.UPI = g("upi")
				p.Terms = lines(g("terms"))
				p.Decl = lines(g("declaration"))
				p.Juris = g("jurisdiction")
				p.InvFormat = strings.ToLower(g("invoice_format"))
			}
		}
	}
	d := dir
	p.Logo = readImageURI(filepath.Join(d, "logo.png"))
	p.QR = readImageURI(filepath.Join(d, "qr.png"))
	p.Sign = readImageURI(filepath.Join(d, "sign.png"))
	p.ForLine = readImageURI(filepath.Join(d, "for.png"))
	p.Ribbon = readImageURI(filepath.Join(d, "ribbon.png"))
	return p
}
