package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Nitro/Acrobat jaise PDF: /Resources ka /Font ek indirect dict hai
// ("/Font 17 0 R"), font ke andar /ToUnicode CMap hai, aur page ke beech
// inline image (BI ... ID ... EI) padi hai jiske binary me "(" aur "BT" jaise
// bytes aate hain. Teeno ne milkar reader ko khaali/garbage text deta tha.
func nitroStylePDF() []byte {
	cmap := "/CIDInit /ProcSet findresource begin\n" +
		"begincmap\n" +
		"1 begincodespacerange\n<00> <FF>\nendcodespacerange\n" +
		"5 beginbfchar\n<01> <0047>\n<02> <0052>\n<03> <0045>\n<04> <004E>\n<05> <0020>\nendbfchar\n" +
		"endcmap\nend\n"
	content := "q 1 0 0 1 0 0 cm\n" +
		"BI /W 4 /H 4 /BPC 8 /CS /G ID \x00(1)\x02BT\x03Tj\xff EI\n" +
		"BT /R8 12 Tf 1 0 0 1 40 700 Tm (\x01\x02\x03\x03\x04) Tj ET\n" +
		"BT /R8 12 Tf 1 0 0 1 40 680 Tm (\x01\x02\x03\x03\x04\x05\x01\x02\x03\x03\x04) Tj ET\n" +
		"Q\n"
	objs := []string{
		"1 0 obj\n<</Type /Catalog /Pages 3 0 R>>\nendobj\n",
		"2 0 obj\n<</Length " + strconv.Itoa(len(content)) + ">>\nstream\n" + content + "\nendstream\nendobj\n",
		"3 0 obj\n<</Type /Pages /Kids [4 0 R] /Count 1>>\nendobj\n",
		"4 0 obj\n<</Type /Page /Resources <</Font 17 0 R>> /Parent 3 0 R /Contents 2 0 R>>\nendobj\n",
		"8 0 obj\n<</Type /Font /Subtype /TrueType /BaseFont /ABCDEF+Arial /ToUnicode 9 0 R>>\nendobj\n",
		"9 0 obj\n<</Length " + strconv.Itoa(len(cmap)) + ">>\nstream\n" + cmap + "\nendstream\nendobj\n",
		"17 0 obj\n<</R8 8 0 R>>\nendobj\n",
	}
	return []byte("%PDF-1.4\n" + strings.Join(objs, "") + "trailer\n<</Root 1 0 R>>\n%%EOF\n")
}

func TestPdfReadsIndirectFontWithCMap(t *testing.T) {
	p := filepath.Join(t.TempDir(), "nitro.pdf")
	if err := os.WriteFile(p, nitroStylePDF(), 0o644); err != nil {
		t.Fatal(err)
	}
	lines, err := pdfText(p)
	if err != nil {
		t.Fatalf("pdfText: %v", err)
	}
	all := strings.Join(lines, "\n")
	if !strings.Contains(all, "GREEN") {
		t.Fatalf("CMap decode nahi hua; lines=%q", lines)
	}
	if !strings.Contains(all, "GREEN GREEN") {
		t.Fatalf("inline image ke baad text toota; lines=%q", lines)
	}
	for _, l := range lines {
		if !textLooksReadable(l) {
			t.Fatalf("guard ne apni hi line reject ki: %q", l)
		}
	}
}
