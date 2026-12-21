package main

import "testing"

// 1.129: Stock Summary ka DSP shape - naamo, qty (unit andar), rate, amount.
// Sample apna hai, kisi ki books ka nahi.
func TestStockFromDSP(t *testing.T) {
	raw := []byte(`<ENVELOPE>
 <DSPACCNAME><DSPDISPNAME>Sample Item A</DSPDISPNAME></DSPACCNAME>
 <DSPSTKINFO><DSPSTKCL>
  <DSPCLQTY>120.50 KGS</DSPCLQTY><DSPCLRATE>300.00</DSPCLRATE><DSPCLAMTA>-36150.00</DSPCLAMTA>
 </DSPSTKCL></DSPSTKINFO>
 <DSPACCNAME><DSPDISPNAME>Sample Item B</DSPDISPNAME></DSPACCNAME>
 <DSPSTKINFO><DSPSTKCL>
  <DSPCLQTY>-5.00 KGS</DSPCLQTY><DSPCLRATE>250.00</DSPCLRATE><DSPCLAMTA>1250.00</DSPCLAMTA>
 </DSPSTKCL></DSPSTKINFO>
</ENVELOPE>`)
	rows := stockFromDSP(raw)
	if len(rows) != 2 {
		t.Fatalf("expected 2 items, got %d", len(rows))
	}
	if rows[0]["item"] != "Sample Item A" || rows[0]["amount"] != "-36150.00" {
		t.Fatalf("first row not read: %v", rows[0])
	}
	n, unit := dspQtyNum(rows[0]["qty"])
	if n != 120.5 || unit != "KGS" {
		t.Fatalf("quantity not read: %q -> %v %q", rows[0]["qty"], n, unit)
	}
	if rows[1]["item"] != "Sample Item B" {
		t.Fatalf("second row not read: %v", rows[1])
	}
}

// 1.172: diagnostics ka text item ka naam nahi ban sakta. Rajiv ke phone par
// item ka naam "reply head: <DSPACCNAME> <DSPDISPNAME>Black Pepper" ban gaya
// tha, kyunki parser SYNC_RAW padh raha tha - aur SYNC_RAW me diagnostics hai.
func TestStockDSPRejectsDiagnosticText(t *testing.T) {
	diag := []byte("Stock Summary: reply [Export+Data+ID, dates with type]: 752 bytes, encoding utf-8, " +
		"saved as last-reply-data.xml reply head: <ENVELOPE> <DSPACCNAME> <DSPDISPNAME>Black Pepper")
	if rows := stockFromDSP(diag); len(rows) != 0 {
		t.Fatalf("diagnostic text became stock rows: %v", rows)
	}
}

// 1.172: teen item ka jawab teen rows de, naam saaf, aur jod teeno ka.
func TestStockDSPReadsEveryItem(t *testing.T) {
	xml := `<ENVELOPE><BODY><DATA>
<DSPACCINFO><DSPACCNAME><DSPDISPNAME>Black Pepper</DSPDISPNAME></DSPACCNAME>
<DSPSTKINFO><DSPSTKCL><DSPCLQTY>8310.10 KGS</DSPCLQTY><DSPCLRATE>683.00</DSPCLRATE><DSPCLAMTA>5674533.30</DSPCLAMTA></DSPSTKCL></DSPSTKINFO></DSPACCINFO>
<DSPACCINFO><DSPACCNAME><DSPDISPNAME>Turmeric</DSPDISPNAME></DSPACCNAME>
<DSPSTKINFO><DSPSTKCL><DSPCLQTY>100.00 KGS</DSPCLQTY><DSPCLRATE>100.00</DSPCLRATE><DSPCLAMTA>10000.00</DSPCLAMTA></DSPSTKCL></DSPSTKINFO></DSPACCINFO>
<DSPACCINFO><DSPACCNAME><DSPDISPNAME>Red Chilli</DSPDISPNAME></DSPACCNAME>
<DSPSTKINFO><DSPSTKCL><DSPCLQTY>50.00 KGS</DSPCLQTY><DSPCLRATE>200.00</DSPCLRATE><DSPCLAMTA>10000.00</DSPCLAMTA></DSPSTKCL></DSPSTKINFO></DSPACCINFO>
</DATA></BODY></ENVELOPE>`
	rows := stockFromDSP([]byte(xml))
	if len(rows) != 3 {
		t.Fatalf("expected 3 items, got %d: %v", len(rows), rows)
	}
	for i, want := range []string{"Black Pepper", "Turmeric", "Red Chilli"} {
		if rows[i]["item"] != want {
			t.Fatalf("row %d item = %q, want %q", i, rows[i]["item"], want)
		}
	}
}
