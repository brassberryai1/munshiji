package main

// 1.423: GSTR-2B vs purchase book. g2bRead / g2bMatch aur unke helpers PC
// (ui.html) aur phone (phone/index.html) me same hain - ye test dono copies
// node me ek hi 2B file aur kitaab par chalata hai: har haalat ka ek case
// (match, saal alag likha bill no., agle mahine book hua, total alag, bill no.
// alag, sirf 2B me, sirf kitaab me) aur kharab file ka failure path.
// 1.424: amended bill (naye no. se, purane oinum se, kahin nahi) aur credit /
// debit note (milaan, sirf 2B me = ITC reverse, sirf kitaab me debit note,
// sales ka credit note kabhi nahi) - g2bNotesProbe.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const g2bProbe = `
var doc = g2bRead(JSON.stringify({data:{gstin:"24AAAAA0000A1Z5", rtnprd:"112026", docdata:{b2b:[
 {ctin:"24BBBBB1111B1Z1", trdnm:"Shree Traders", inv:[
   {inum:"ST/26-27/0045", dt:"03-11-2026", val:11800, cgst:900, sgst:900, itcavl:"Y"},
   {inum:"ST/26-27/0046", dt:"05-11-2026", val:5900, cgst:450, sgst:450, itcavl:"Y"}]},
 {ctin:"27CCCCC2222C1Z2", trdnm:"Mumbai Spices", inv:[
   {inum:"MS-9", dt:"10-11-2026", val:21000, igst:1000, itcavl:"N"},
   {inum:"MS-10", dt:"12-11-2026", val:10500, igst:500},
   {inum:"X-1", dt:"14-11-2026", val:2100, igst:100}]}], cdnr:[{ctin:"x"}]}}}));
var vs = [
 {type:"Purchase", no:"1", date_iso:"2026-11-04", party:"Shree Traders", amount:11800, fields:{Reference:"ST/2026-27/45"}, ledgers:[{name:"Input CGST", amount:900}, {name:"Input SGST", amount:900}]},
 {type:"Purchase", no:"2", date_iso:"2026-12-02", party:"Shree Traders", amount:5900, fields:{Reference:"st-26-27-46"}, ledgers:[{name:"CGST", amount:-450}, {name:"SGST", amount:-450}]},
 {type:"Purchase", no:"3", date_iso:"2026-11-11", party:"Mumbai Spices", amount:21500, fields:{Reference:"MS-9"}, ledgers:[{name:"IGST", amount:1000}]},
 {type:"Purchase", no:"4", date_iso:"2026-11-14", party:"Mumbai Spices", amount:2100, fields:{Reference:"MS 11"}, ledgers:[{name:"IGST", amount:100}]},
 {type:"Purchase", no:"5", date_iso:"2026-11-20", party:"Local Kirana", amount:1050, ledgers:[{name:"CGST", amount:25}, {name:"SGST", amount:25}]},
 {type:"Purchase Order", no:"6", date_iso:"2026-11-20", party:"x", amount:1},
 {type:"Sales", no:"7", date_iso:"2026-11-20", party:"y", amount:1}];
var r = g2bMatch(doc, vs, {"Mumbai Spices": {gstin: "27ccccc2222c1z2"}});
var out = [[r.period, r.return_invoices, r.books_invoices, r.matched, r.problems, r.itc_at_risk, r.itc_not_booked].join("|")];
r.rows.forEach(function(x){ out.push(x.status + "|" + x.invoice + "|" + x.why); });
out.push(String(g2bCsv(r).split("\r\n").length));
out.push(g2bRead("nope").error);
out.push(g2bRead('{"data":{"docdata":{}}}').error);
out.push(String(g2bRead('{"data":{"rtnprd":"112026","docdata":{"cdnr":[{"ctin":"a","nt":[{"ntnum":"1"}]}]}}}').cdnr.length));
out.push(g2bRange("022028").to + " " + g2bRange("13x").label + "|" + g2bNorm("INV/0012") + " " + g2bTail("ST/26-27/0045"));
process.stdout.write(JSON.stringify(out));
`

const g2bNotesProbe = `
var doc = g2bRead(JSON.stringify({data:{rtnprd:"112026", docdata:{
 b2ba:[{ctin:"24BBBBB1111B1Z1", trdnm:"Shree Traders", inv:[
   {oinum:"ST-50", oidt:"20-10-2026", inum:"ST-50A", dt:"20-10-2026", val:5900, cgst:450, sgst:450},
   {oinum:"ST-60", oidt:"21-10-2026", inum:"ST-60A", dt:"21-10-2026", val:1180, cgst:90, sgst:90},
   {oinum:"ST-70", inum:"ST-70A", dt:"22-10-2026", val:2360, cgst:180, sgst:180}]}],
 cdnr:[{ctin:"24BBBBB1111B1Z1", trdnm:"Shree Traders", nt:[
   {ntnum:"CN-7", typ:"C", dt:"08-11-2026", val:1180, cgst:90, sgst:90},
   {ntnum:"CN-8", typ:"C", dt:"09-11-2026", val:590, cgst:45, sgst:45},
   {ntnum:"DN-3", typ:"D", dt:"10-11-2026", val:236, cgst:18, sgst:18}]}],
 cdnra:[{ctin:"x", nt:[{ntnum:"1"}]}]}}}));
var vs = [
 {type:"Purchase", no:"10", date_iso:"2026-10-20", party:"Shree Traders", amount:5900, fields:{Reference:"ST-50A"}, ledgers:[{name:"CGST", amount:450}, {name:"SGST", amount:450}]},
 {type:"Purchase", no:"11", date_iso:"2026-10-21", party:"Shree Traders", amount:1000, fields:{Reference:"ST-60"}},
 {type:"Debit Note", no:"D1", date_iso:"2026-11-08", party:"Shree Traders", amount:1180, fields:{Reference:"CN-7"}, ledgers:[{name:"CGST", amount:90}, {name:"SGST", amount:90}]},
 {type:"Purchase Return", no:"D2", date_iso:"2026-11-15", party:"Shree Traders", amount:300},
 {type:"Credit Note", no:"C1", date_iso:"2026-11-10", party:"Shree Traders", amount:236, fields:{Reference:"DN 3"}},
 {type:"Sales Credit Note", no:"S1", date_iso:"2026-11-12", party:"Cust", amount:999},
 {type:"Credit Note", no:"C2", date_iso:"2026-11-12", party:"Cust", amount:50}];
var r = g2bMatch(doc, vs, {"Shree Traders": {gstin: "24BBBBB1111B1Z1"}});
var out = [[r.return_invoices, r.return_amended, r.return_notes, r.books_invoices, r.books_notes, r.matched, r.problems, r.itc_not_booked, r.itc_to_reverse].join("|")];
r.rows.forEach(function(x){ out.push(x.status + "|" + x.doc + "|" + x.invoice + "|" + x.why); });
out.push(r.notes[3]);
out.push(g2bCsv(r).split("\r\n")[1].split(",").slice(0, 2).join("|"));
process.stdout.write(JSON.stringify(out));
`

var g2bFuncs = []string{"g2bNorm", "g2bTail", "g2bRange", "g2bDate", "g2bNum", "g2bR2", "g2bIsPurchase",
	"g2bBillNo", "g2bTaxOf", "g2bRead", "g2bInr", "g2bNoteKind", "g2bDocLabel", "g2bFind", "g2bMatch", "g2bCsv"}

func runG2B(t *testing.T, node, page string) []string {
	t.Helper()
	return runG2BProbe(t, node, page, g2bProbe)
}

func runG2BProbe(t *testing.T, node, page, probe string) []string {
	t.Helper()
	b, err := os.ReadFile(page)
	if err != nil {
		t.Fatalf("%s: %v", page, err)
	}
	src := string(b)
	js := ""
	for _, f := range g2bFuncs {
		body := jsFunc(src, f)
		if body == "" {
			t.Fatalf("%s: %s not found", page, f)
		}
		js += body + "\n"
	}
	js += "var G2B_LABEL = {};\n"
	p := filepath.Join(t.TempDir(), "g2b.js")
	if err := os.WriteFile(p, []byte(js+probe), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, p).CombinedOutput()
	if err != nil {
		t.Fatalf("%s: node failed: %v\n%s", page, err, out)
	}
	var got []string
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("%s: unreadable output %q", page, out)
	}
	return got
}

func TestG2BSameOnPCAndPhone(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	pc := runG2B(t, node, "ui.html")
	ph := runG2B(t, node, filepath.Join("phone", "index.html"))
	want := []string{
		"11-2026|5|4|2|4|50|500",
		"only-books|5|a purchase in the books for 11-2026 that is not in 2B. The supplier may not have filed it yet, so ITC of \u20b950.00 is at risk. No supplier bill number (Reference) on this voucher, so the voucher number was used",
		"only-2b|MS-10|the supplier filed this bill, but no purchase with this bill number is in the synced books; ITC of \u20b9500.00 is waiting to be booked",
		"value-differs|MS-9|bill total in the books is \u20b921,500.00, in 2B \u20b921,000.00; 2B marks it not eligible for ITC",
		"number-differs|X-1|same GSTIN, date and total, but the bill number in the books is MS 11, in 2B X-1",
		"matched|ST/26-27/0045|total and GST both match; bill number written as ST/2026-27/45 in the books",
		"matched|ST/26-27/0046|total and GST both match. Booked on 2026-12-02, outside 11-2026",
		"7",
		"This is not a GSTR-2B JSON file.",
		"The file has no B2B bills, credit/debit notes or amended bills in it. Download the GSTR-2B JSON for the month from the GST portal.",
		"1",
		"2028-02-29 |INV12 45",
	}
	for name, got := range map[string][]string{"PC": pc, "phone": ph} {
		if len(got) != len(want) {
			t.Fatalf("%s: got %d results, want %d: %q", name, len(got), len(want), got)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%s result %d:\n got %q\nwant %q", name, i, got[i], want[i])
			}
		}
	}
}

func TestG2BNotesAndAmendments(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	pc := runG2BProbe(t, node, "ui.html", g2bNotesProbe)
	ph := runG2BProbe(t, node, filepath.Join("phone", "index.html"), g2bNotesProbe)
	want := []string{
		"0|3|3|0|2|3|4|360|90",
		"only-books|purchase-return|D2|Debit note / purchase return in the books for 11-2026 with no matching credit note from the supplier in 2B. The supplier may not have filed it yet. No supplier note number (Reference) on this voucher, so the voucher number was used",
		"only-2b|amended|ST-70A|Amended bill (was ST-70): no purchase with the new or the original bill number is in the synced books; ITC of \u20b9360.00 is waiting to be booked",
		"only-2b|credit-note|CN-8|Credit note from the supplier: no Debit Note / Purchase Return with this number is in the synced books; ITC of \u20b990.00 has to be reversed",
		"value-differs|amended|ST-60A|Amended bill (was ST-60 of 2026-10-21): the books still carry the original bill number; bill total in the books is \u20b91,000.00, in 2B \u20b91,180.00. Booked on 2026-10-21, outside 11-2026",
		"matched|amended|ST-50A|Amended bill (was ST-50 of 2026-10-20): total and GST both match. Booked on 2026-10-20, outside 11-2026",
		"matched|credit-note|CN-7|Credit note from the supplier: total and GST both match",
		"matched|debit-note|DN-3|Debit note from the supplier: total matches; no GST ledger line on the purchase, so the tax split is 2B's",
		"B2B bills, amended bills (B2BA) and credit/debit notes (CDNR) are compared. A supplier's credit note is matched to your Debit Note / Purchase Return voucher; a supplier's debit note to a Debit Note, Credit Note or Purchase voucher. Amended credit/debit notes (1 in this file) are not compared in this version.",
		"only-books|Debit note / purchase return",
	}
	for name, got := range map[string][]string{"PC": pc, "phone": ph} {
		if len(got) != len(want) {
			t.Fatalf("%s: got %d results, want %d: %q", name, len(got), len(want), got)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%s result %d:\n got %q\nwant %q", name, i, got[i], want[i])
			}
		}
	}
}
