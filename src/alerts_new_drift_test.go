package main

// 1.427: teen naye alert rows - MSME 45 din (Sec 43B(h)), overdue bill ka
// byaaj, aur stock reorder level. alMsme / alInterest / alReorder aur unke
// text PC (ui.html) aur phone (phone/index.html) me hoo-ba-hoo same hain - ye
// test dono copies node me chalata hai: theek hisaab, kuch bhi set na hone ki
// haalat (failure path), aur bina tareekh / bina qty / future due date wale
// edge cases.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const alNewProbe = `
function lmAmt(n){ return Number(n).toLocaleString("en-IN",{minimumFractionDigits:2,maximumFractionDigits:2}); }
var out = {};
/* 1. MSME: do bill 45+ din (ek 50 din, ek 60), ek 40 din (nearly), ek bina
   tareekh (unknown), aur ek supplier jise MSME nahi bataya. */
var creds = [
  {name:"Creditor One", bills:[
    {no:"PUR-70", date:"01-Oct-2026", iso:"2026-10-01", due:"", days:86, amt:221000},
    {no:"PUR-77", date:"15-Nov-2026", iso:"2026-11-15", due:"15-Dec-2026", days:41, amt:100000},
    {no:"PUR-80", date:"10-Dec-2026", iso:"2026-12-10", due:"", days:16, amt:50000}]},
  {name:"Creditor Two", bills:[{no:"PUR-81", date:"01-Dec-2026", iso:"2026-12-01", due:"", days:25, amt:20000}]}
];
var ms = alMsme(creds, ["creditor one"], 45, 30);
out.msme = [ms.past, ms.nearly, ms.unknown, ms.total, ms.bills.map(function(b){ return b.no+":"+b.days; }).join(","),
            ms.unmarked.map(function(x){ return x.name+":"+x.open; }).join(",")].join(" / ");
out.msmeText = alMsmeText(ms);
/* 2. Byaaj: 18% saalana. PUR-77 ki Tally due date 15-Dec (11 din late),
   PUR-70 ki koi due date nahi - credit days 30 se 01-Oct+30 = 31-Oct (56 din
   late). PUR-80 ki due date 10-Jan-2027 = future, is liye byaaj nahi. */
var it = alInterest(creds, 18, "2026-12-26", 30);
out.int = [it.n, it.total.toFixed(2), it.noDue, it.rows.map(function(r){ return r.no+":"+r.late+":"+r.interest.toFixed(2)+":"+r.basis; }).join(",")].join(" / ");
out.intText = alInterestText(it);
/* 3. Reorder: "12 KGS" 12 (level 15 = neeche), "1,234.50 PCS" 1234.5 (level
   1000 = upar), "5.00" 5 (level 5 = barabar, ginti me), "abc" qty nahi padhi,
   aur ek item jiska level hi nahi. */
var items = [{item:"Rice", qty:"12 KGS", value:12000}, {item:"Wheat", qty:"1,234.50 PCS", value:5000},
             {item:"Dal", qty:"5.00", value:800}, {item:"Odd", qty:"abc", value:0}, {item:"Salt", qty:"2 BAGS", value:100}];
var ro = alReorder(items, {Rice:15, Wheat:1000, Dal:5, Odd:3});
out.reorder = [ro.n, ro.rows.map(function(r){ return r.item+":"+r.qtyNum+"/"+r.level; }).join(","), ro.noLevel, ro.unread.join(","), ro.value].join(" / ");
out.reorderText = alReorderText(ro);
/* 4. failure path: kuch bhi set nahi */
var ms0 = alMsme(creds, [], 45, 30), it0 = alInterest(creds, 0, "2026-12-26", 0), ro0 = alReorder(items, {});
out.empty = [ms0.past, ms0.nearly, ms0.unmarked.length, it0.n, it0.total, ro0.n, ro0.noLevel].join(" / ");
out.emptyText = alMsmeText(ms0) + " | " + alInterestText(it0) + " | " + alReorderText(ro0);
/* 5. edge: bina due date aur bina credit days wala byaaj, aur mahine ke din */
var it1 = alInterest([{name:"X", bills:[{no:"B1", date:"01-Oct-2026", iso:"2026-10-01", due:"", days:86, amt:100000}]}], 12, "2026-12-26", 0);
out.noDue = [it1.n, it1.noDue, alInterestText(it1)].join(" / ");
out.late = [alLateDays(20260131, 20260301), alLateDays(20261226, 20261226), alLateDays(20261231, 20260101)].join(",");
/* 6. sync ke asli bill row me "iso" nahi hota - sirf date "01-Oct-2026" */
var it2 = alInterest([{name:"Y", bills:[{no:"B2", date:"01-Oct-2026", due:"", days:86, amt:100000}]}], 12, "2026-12-26", 30);
out.noIso = [it2.n, it2.rows.length ? it2.rows[0].late : 0, it2.rows.length ? it2.rows[0].basis : "", it2.rows.length ? it2.rows[0].interest.toFixed(2) : ""].join(" / ");
process.stdout.write(JSON.stringify(out));
`

func runAlNew(t *testing.T, node, page string) map[string]string {
	t.Helper()
	b, err := os.ReadFile(page)
	if err != nil {
		t.Fatalf("%s: %v", page, err)
	}
	src := string(b)
	js := "var AL_MSME_DAYS = 45, AL_MSME_SOON = 30, AL_INT_RATES = [0, 12, 18, 24];\n"
	for _, f := range []string{"alQtyNum", "alDayNum", "alMsme", "alMsmeText", "alInterest", "alLateDays", "alInterestText", "alReorder", "alReorderText"} {
		body := jsFunc(src, f)
		if body == "" {
			t.Fatalf("%s: %s not found", page, f)
		}
		js += body + "\n"
	}
	p := filepath.Join(t.TempDir(), "alnew.js")
	if err := os.WriteFile(p, []byte(js+alNewProbe), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, p).CombinedOutput()
	if err != nil {
		t.Fatalf("%s: node failed: %v\n%s", page, err, out)
	}
	var got map[string]string
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("%s: unreadable output %q", page, out)
	}
	return got
}

func TestNewAlertsSameOnPCAndPhone(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	for name, page := range map[string]string{"PC": "ui.html", "phone": filepath.Join("phone", "index.html")} {
		got := runAlNew(t, node, page)
		// 86 din wala 45+ (past), 41 din wala 30+ (nearly), 16 din wala kuch nahi;
		// bina tareekh wala bill unknown; "Creditor Two" MSME nahi bataya.
		if got["msme"] != "1 / 1 / 0 / 221000 / PUR-70:86 / Creditor Two:20000" {
			t.Errorf("%s msme: %q", name, got["msme"])
		}
		if !strings.Contains(got["msmeText"], "1 bill at 45+ days, 2,21,000.00: Creditor One PUR-70 (86d)") ||
			!strings.Contains(got["msmeText"], "1 reaching 45 days in 15 days") {
			t.Errorf("%s msmeText: %q", name, got["msmeText"])
		}
		// 18%: PUR-70 56 din late (31-Oct se), PUR-77 11 din late (15-Dec se);
		// 221000*18%*56/365 = 6102.58, 100000*18%*11/365 = 542.47
		if got["int"] != "2 / 6645.70 / 0 / PUR-70:56:6103.23:bill date + 30 days,PUR-77:11:542.47:Tally's due date" {
			t.Errorf("%s int: %q", name, got["int"])
		}
		if !strings.Contains(got["intText"], "2 bills late, interest 6,645.70 at 18% a year") ||
			!strings.Contains(got["intText"], "not added to any total") {
			t.Errorf("%s intText: %q", name, got["intText"])
		}
		// Rice 12 <= 15, Dal 5 <= 5; Wheat 1234.5 > 1000; Odd ki qty nahi padhi; Salt ka level nahi
		if got["reorder"] != "2 / Rice:12/15,Dal:5/5 / 1 / Odd / 12800" {
			t.Errorf("%s reorder: %q", name, got["reorder"])
		}
		if !strings.Contains(got["reorderText"], "2 items at or below the level (12,800.00 on the shelf): Rice 12 KGS (level 15), Dal 5.00 (level 5)") ||
			!strings.Contains(got["reorderText"], "Qty not read for Odd, so those are not counted") {
			t.Errorf("%s reorderText: %q", name, got["reorderText"])
		}
		// failure path: kuch set nahi - koi jhoota figure nahi
		if got["empty"] != "0 / 0 / 2 / 0 / 0 / 0 / 5" {
			t.Errorf("%s empty: %q", name, got["empty"])
		}
		if !strings.HasPrefix(got["emptyText"], "No MSME supplier bill at or past 45 days. | No rate set, so no interest is worked out.") ||
			!strings.Contains(got["emptyText"], "5 items has no level set") {
			t.Errorf("%s emptyText: %q", name, got["emptyText"])
		}
		// edge: due date nahi aur credit days 0 -> byaaj nahi, saaf wajah
		if got["noDue"] != "0 / 1 / No bill is past its due date; 1 bill has no due date or credit days, so no interest can be worked out." {
			t.Errorf("%s noDue: %q", name, got["noDue"])
		}
		// 31-Jan se 01-Mar = 29 din (2026 non-leap), same din = 0, ulta = -364
		if got["noIso"] != "1 / 56 / bill date + 30 days / 1841.10" {
			t.Errorf("%s noIso: %q", name, got["noIso"])
		}
		if got["late"] != "29,0,-364" {
			t.Errorf("%s late: %q", name, got["late"])
		}
	}
}
