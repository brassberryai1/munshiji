package main

// 1.423: GSTR-2B vs purchase book. g2bRead / g2bMatch aur unke helpers PC
// (ui.html) aur phone (phone/index.html) me same hain - ye test dono copies
// node me ek hi 2B file aur kitaab par chalata hai: har haalat ka ek case
// (match, saal alag likha bill no., agle mahine book hua, total alag, bill no.
// alag, sirf 2B me, sirf kitaab me) aur kharab file ka failure path.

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
out.push(g2bRange("022028").to + " " + g2bRange("13x").label + "|" + g2bNorm("INV/0012") + " " + g2bTail("ST/26-27/0045"));
process.stdout.write(JSON.stringify(out));
`

var g2bFuncs = []string{"g2bNorm", "g2bTail", "g2bRange", "g2bDate", "g2bNum", "g2bR2", "g2bIsPurchase",
	"g2bBillNo", "g2bTaxOf", "g2bRead", "g2bInr", "g2bMatch", "g2bCsv"}

func runG2B(t *testing.T, node, page string) []string {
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
	if err := os.WriteFile(p, []byte(js+g2bProbe), 0o600); err != nil {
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
		"The file has no B2B invoices in it. Download the GSTR-2B JSON for the month from the GST portal.",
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
