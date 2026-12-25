//go:build !console

package main

// 1.196: phone par bill ko Spice House invoice ke format me share karna.
//
// Phone koi figure khud nahi jodta. PC hi poora invoice model banata hai -
// wahi spVoucher jo /print/spice chhaapta hai - aur phone payload me daal
// deta hai. Phone sirf utaarta hai.
//
// Profile (naam, GSTIN, FSSAI, bank, terms, logo, sign, QR) bhi isi payload me
// jaata hai, aur sirf tab jab wo PC par bhara hua ho. Tasveerein chhapai ke
// naap tak chhoti ki jaati hain - poori file nahi jaati.

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// shrink: seedha box-filter chhota karna (koi bahari package nahi).
func shrink(src image.Image, maxW int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return src
	}
	if maxW <= 0 || w <= maxW {
		return src
	}
	nh := h * maxW / w
	if nh < 1 {
		nh = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, maxW, nh))
	for y := 0; y < nh; y++ {
		for x := 0; x < maxW; x++ {
			dst.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
		}
	}
	for y := 0; y < nh; y++ {
		y0 := b.Min.Y + y*h/nh
		y1 := b.Min.Y + (y+1)*h/nh
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < maxW; x++ {
			x0 := b.Min.X + x*w/maxW
			x1 := b.Min.X + (x+1)*w/maxW
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var rr, gg, bb, aa, n uint64
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					r, g, bl, a := src.At(xx, yy).RGBA()
					rr += uint64(r)
					gg += uint64(g)
					bb += uint64(bl)
					aa += uint64(a)
					n++
				}
			}
			if n == 0 {
				continue
			}
			// safed kaagaz par - JPEG paardarshi nahi hota
			a := aa / n
			if a == 0 {
				dst.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
				continue
			}
			dst.SetRGBA(x, y, color.RGBA{
				R: uint8((rr / n * 0xffff / a) >> 8),
				G: uint8((gg / n * 0xffff / a) >> 8),
				B: uint8((bb / n * 0xffff / a) >> 8),
				A: 255,
			})
		}
	}
	return dst
}

// imageJPEGURI: PNG ko chhapai ke naap tak chhota karke JPEG data URI.
func imageJPEGURI(path string, maxW int, quality int) (string, int, int) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, 0
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return "", 0, 0
	}
	img = shrink(img, maxW)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		return "", 0, 0
	}
	bb := img.Bounds()
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), bb.Dx(), bb.Dy()
}

// phoneInvoiceProfile: invoice ka apna hissa phone ke liye. Khaali profile
// bhejne ka koi matlab nahi - tab nil.
func phoneInvoiceProfile() map[string]interface{} {
	pr := loadSpiceProfile()
	applyCompanyBank(&pr)
	if strings.TrimSpace(pr.Name) == "" && strings.TrimSpace(pr.Logo) == "" && strings.TrimSpace(pr.GSTIN) == "" {
		return nil
	}
	d := spiceDirFor(pr.Company)
	out := map[string]interface{}{
		"name": pr.Name, "address": pr.Address, "phone1": pr.Phone1, "phone2": pr.Phone2,
		"fssai": pr.FSSAI, "gstin": pr.GSTIN, "email": pr.Email,
		"bank": pr.Bank, "ac_no": pr.ACNo, "branch": pr.Branch, "ifsc": pr.IFSC, "upi": pr.UPI,
		"terms": pr.Terms, "declaration": pr.Decl, "jurisdiction": pr.Juris,
		"format": pr.InvFormat,
	}
	// Logo A4 par 43% chaudai chhapta hai - 85mm. 200dpi par ~670px kaafi hai.
	put := func(key, file string, maxW, q int) {
		if uri, w, h := imageJPEGURI(filepath.Join(d, file), maxW, q); uri != "" {
			out[key] = uri
			out[key+"_w"] = w
			out[key+"_h"] = h
		}
	}
	put("logo", "logo.png", 700, 84)
	put("sign", "sign.png", 420, 84)
	put("for", "for.png", 420, 84)
	put("ribbon", "ribbon.png", 1400, 82)
	// QR scan hona chahiye, isliye usko dobara compress nahi karte.
	out["qr"] = pr.QR
	return out
}

// spiceTermsLines: /print/spice par jo terms chhapte hain, wahi - template me
// hardcoded hain (invoice_spice.go), Settings ke terms wahan nahi aate.
var spiceTermsLines = []string{
	"1. Payment to be made by A/c Payee's Cheque / DD only, Payable at Ahmedabad",
	"2. Payment should be made within 7 days from the date of invoice",
	"3. Interest @24 % per annum will be charged after due date",
}

// moneySigned: charge row jaisa - ulta figure "(-)" ke saath.
func moneySigned(v float64) string {
	if v < 0 {
		return "(-)" + inr(-v)
	}
	return inr(v)
}

// invoiceModel: ek voucher ka poora invoice, phone ke padhne layak shakal me.
// Har figure wahi hai jo /print/spice chhaapta hai - dono ek hi spVoucher se,
// aur har rakam apne chhape hue roop me bhi jaati hai, taaki phone kuch jode na.
// declLines: declaration wahi jo page chhaapta hai - har line "* " ke saath.
func declLines(pr spiceProfile) []string {
	out := make([]string, 0, len(pr.Decl))
	for _, ln := range pr.Decl {
		out = append(out, "* "+ln)
	}
	return out
}

func invoiceModel(v spVoucher, closingRupees int, hasClosing bool) map[string]interface{} {
	items := make([]map[string]interface{}, 0, len(v.Items))
	for _, it := range v.Items {
		// 10:38pm: bags pehle ginti (string) tha, isliye PC ka bill - jo isi
		// field se bori ki list padhta hai - kabhi wazan nahi chhaap paaya.
		// Ab dono: bags = [{no, weight}] aur bags_count = ginti.
		bags := make([]map[string]interface{}, 0, len(it.Weights))
		for i, w := range it.Weights {
			bags = append(bags, map[string]interface{}{"no": strconv.Itoa(i + 1), "weight": w})
		}
		count := strings.TrimSpace(it.Bags)
		if count == "" && len(it.Weights) > 0 {
			count = strconv.Itoa(len(it.Weights))
		}
		items = append(items, map[string]interface{}{
			"bags": bags, "bags_count": count, "name": it.Name, "hsn": it.HSN,
			"gst": gstText(it.GST), "nett": nettCell(v, it), "rate": rateCell(it),
			"gross": inr(it.Gross),
		})
	}

	// charges: wahi kram aur wahi label jo template chhaapta hai, aur sirf
	// tab jab wo charge us voucher par ho. Round Off sirf jab sach me farq ho.
	chargeOf := func(want ...string) (float64, bool) {
		for _, lbl := range v.ChargeOrder {
			low := strings.ToLower(lbl)
			for _, w := range want {
				if strings.Contains(low, w) {
					return v.Charges[lbl], true
				}
			}
		}
		return 0, false
	}
	charges := []map[string]interface{}{}
	addCharge := func(label string, want ...string) {
		if val, ok := chargeOf(want...); ok {
			charges = append(charges, map[string]interface{}{"label": label, "amount": moneySigned(val)})
		}
	}
	addCharge("Packing Charges", "packing")
	addCharge("Labour Charges", "labour")
	addCharge("Dalali (Brokerage)", "dalali", "brokerage")
	addCharge("CGST", "cgst")
	addCharge("SGST", "sgst")
	addCharge("IGST", "igst")
	if val, ok := chargeOf("round off"); ok && val != 0 {
		charges = append(charges, map[string]interface{}{"label": "Round Off", "amount": moneySigned(val)})
	}

	// HSN table - IGST wala voucher ek hi tax group dikhata hai, baaki do.
	hsn := []map[string]interface{}{}
	if v.IGST > 0 {
		taxableAll := 0.0
		for _, r := range v.HSNRows {
			taxableAll += numAny(r.Taxable)
		}
		rate := ""
		if taxableAll > 0 {
			rate = fmt.Sprintf("%.2f%%", round2(v.IGST*100/taxableAll))
		}
		var done float64
		for i, r := range v.HSNRows {
			var amt float64
			if i == len(v.HSNRows)-1 || taxableAll <= 0 {
				amt = round2(v.IGST - done)
			} else {
				amt = round2(v.IGST * numAny(r.Taxable) / taxableAll)
			}
			done += amt
			hsn = append(hsn, map[string]interface{}{
				"hsn": r.HSN, "taxable": r.Taxable, "cg_rate": rate, "cg_amt": inr(amt),
				"sg_rate": "", "sg_amt": "", "total": inr(amt),
			})
		}
		hsn = append(hsn, map[string]interface{}{
			"hsn": "Total", "taxable": inr(v.Taxable), "cg_rate": "", "cg_amt": inr(v.IGST),
			"sg_rate": "", "sg_amt": "", "total": inr(v.IGST), "bold": true,
		})
	} else {
		taxableTotal, cgTotal, sgTotal, taxTotal := 0.0, 0.0, 0.0, 0.0
		for _, r := range v.HSNRows {
			taxableTotal += numAny(r.Taxable)
			cgTotal += numAny(r.CGAmt)
			sgTotal += numAny(r.SGAmt)
			taxTotal += num(r.CGAmt) + num(r.SGAmt)
		}
		if taxableTotal == 0 {
			taxableTotal = v.Taxable
		}
		if v.Tax > 0 {
			taxTotal = v.Tax
		}
		for _, r := range v.HSNRows {
			hsn = append(hsn, map[string]interface{}{
				"hsn": r.HSN, "taxable": r.Taxable, "cg_rate": r.CGRate, "cg_amt": r.CGAmt,
				"sg_rate": r.SGRate, "sg_amt": r.SGAmt, "total": r.Total,
			})
		}
		hsn = append(hsn, map[string]interface{}{
			"hsn": "Total", "taxable": inr(taxableTotal), "cg_rate": "", "cg_amt": inr(cgTotal),
			"sg_rate": "", "sg_amt": inr(sgTotal), "total": inr(taxTotal), "bold": true,
		})
	}

	// party box aur daayen ka column - jo field khaali hai wo khaali hi rahega.
	// City/State aur GSTIN/State Code ek hi row me do hisse - jaisa page par hai.
	left := []map[string]interface{}{
		{"label": "Billed To :", "value": ""},
		{"label": "Buyer :", "value": v.Party},
		{"label": "Address :", "value": v.Address},
		{"label": "City :", "value": v.City, "label2": "State :", "value2": v.State},
		{"label": "GSTIN No :", "value": v.PGSTIN, "label2": "State Code :", "value2": stateCode(v.PGSTIN)},
		{"label": "Broker Name:", "value": v.Broker},
	}
	right := []map[string]interface{}{
		{"label": "Reference :", "value": v.Ref},
		{"label": "Invoice No :", "value": v.No, "label2": "Date :", "value2": v.Date},
		{"label": "Challan No :", "value": v.Challan},
		{"label": "Due Date :", "value": v.Due, "label2": "L.R No :", "value2": v.LR},
		{"label": "E-Way Bill No. :", "value": v.EWay},
		{"label": "Transport :", "value": v.Transport},
		{"label": "Destination :", "value": v.Dest},
	}

	return map[string]interface{}{
		"no": v.No, "date": v.Date, "type": v.Type, "party": v.Party,
		"items": items, "charges": charges, "hsn": hsn,
		"left": left, "right": right,
		"subtotal": inr(v.SubTotal), "total": inr(v.Total),
		"taxable": inr(v.Taxable), "tax": inr(v.Tax),
		"cgst": inr(v.CGST), "sgst": inr(v.SGST), "igst": inr(v.IGST),
		// 6:33pm: chhote bill par due date. Wahi field jo poora bill chhaapta hai
		// (v.Due = Tally ki "due date"), aur khaali ho to phone use chhod deta hai.
		"due":   dueDisplay(v.Due),
		"words": amountInWords(v.Total),
		// Bill-wise: Tally ne is bill ka closing bheja ho to teen line -
		// bill amount, received, balance. Received hamara apna hisaab hai
		// (bill amount - Tally ka closing) aur screen par wahi likha hai.
		"bill_closing_found": hasClosing,
		"bill_closing":       inr(float64(closingRupees)),
		"bill_received":      inr(float64(int(math.Round(v.Total)) - closingRupees)),
		"terms":              spiceTermsLines,
		"declaration":        declLines(loadSpiceProfile()),
		"gross_wt":           v.GrossWt, "less_wt": v.LessWt, "nett_wt": v.NettWt,
		"igst_mode": v.IGST > 0,
	}
}

// dueDisplay: Tally due date aath ank me bhejta hai (20260520). Compact bill
// par wahi tareekh padhne layak shakal me. Kuch aur shakal ho to jaisi hai
// waisi hi - apne aap se tareekh nahi banate.
func dueDisplay(d string) string {
	d = strings.TrimSpace(d)
	if len(d) != 8 {
		return d
	}
	for _, c := range d {
		if c < '0' || c > '9' {
			return d
		}
	}
	if t, err := time.Parse("20060102", d); err == nil {
		return t.Format("02-Jan-2006")
	}
	return d
}

// billClosingFor: Tally ki bill-wise (Outstanding) list me is bill ka closing.
// Wahi ank jo Outstanding screen dikhati hai - yahan kuch joda ya ghataya nahi
// jaata. Bill list me na ho to found=false: phir compact bill sirf bill amount
// chhaapta hai, khaali "0 received" nahi.
func billClosingFor(data map[string]interface{}, no string) (int, bool) {
	want := strings.ToUpper(strings.TrimSpace(no))
	if want == "" {
		return 0, false
	}
	scan := func(v interface{}) (int, bool) {
		var o Outstanding
		switch x := v.(type) {
		case Outstanding:
			o = x
		case *Outstanding:
			if x == nil {
				return 0, false
			}
			o = *x
		case map[string]interface{}:
			b, err := json.Marshal(x)
			if err != nil || json.Unmarshal(b, &o) != nil {
				return 0, false
			}
		default:
			return 0, false
		}
		for _, p := range o.Parties {
			for _, bl := range p.Bills {
				if strings.ToUpper(strings.TrimSpace(bl.Bill)) == want {
					return bl.Amount, true
				}
			}
		}
		return 0, false
	}
	if c, ok := scan(data["debtors"]); ok {
		return c, true
	}
	return scan(data["creditors"])
}

// phoneInvoices: har us voucher ka invoice jise chhaapne layak data mila hai.
func phoneInvoices(data map[string]interface{}) map[string]interface{} {
	out := map[string]interface{}{}
	for _, m := range spiceVoucherMaps(data) {
		v := spiceVoucherFrom(m)
		no := strings.TrimSpace(v.No)
		if no == "" || len(v.Items) == 0 {
			continue // bina item line wale bill par invoice nahi banta
		}
		// 6:38pm: Tally ki bill-wise list me is bill ka closing - wahi ank jo
		// Outstanding screen padhti hai. Nahi mila to phone sirf bill amount
		// chhaapta hai (khaali "0 received" nahi).
		closing, has := billClosingFor(data, no)
		out[no] = invoiceModel(v, closing, has)
	}
	return out
}
