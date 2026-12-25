package main

// 1.263: Excel (.xlsx) statement padhna - PC par hi, koi service nahi.
//
// .xlsx ek zip hai jis me XML hota hai: shared strings, styles aur sheet.
// Hum usi ko padhte hain aur rows ko CSV jaisi grid me badal kar wahi
// parseStatementGrid chalate hain jo CSV ke liye chalta hai - ek hi parser,
// do raaste nahi.
//
// Niyam:
//  - tareekh asli date cell se aati hai (Excel serial), text se nahi.
//  - rakam waisi hi jaisi cell me hai; kuch jodha nahi jaata.
//  - jo samajh na aaye, wo khaali - galat number nahi.

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
)

const xlsxMaxPart = 64 << 20 // ek part 64MB se bada nahi

// xlsxSheets: zip ke andar ke parts, naam se.
type xlsxZip struct {
	files map[string][]byte
}

func openXLSX(data []byte) (*xlsxZip, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	z := &xlsxZip{files: map[string][]byte{}}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(io.LimitReader(rc, xlsxMaxPart))
		rc.Close()
		if err != nil {
			return nil, err
		}
		z.files[strings.TrimPrefix(f.Name, "/")] = b
	}
	return z, nil
}

func (z *xlsxZip) get(name string) []byte { return z.files[name] }

// --- shared strings -------------------------------------------------------

type xlsxSI struct {
	T []string `xml:"t"`
	R []struct {
		T string `xml:"t"`
	} `xml:"r"`
}

func (z *xlsxZip) sharedStrings() []string {
	b := z.get("xl/sharedStrings.xml")
	if b == nil {
		return nil
	}
	var sst struct {
		SI []xlsxSI `xml:"si"`
	}
	if err := xml.Unmarshal(b, &sst); err != nil {
		return nil
	}
	out := make([]string, 0, len(sst.SI))
	for _, si := range sst.SI {
		var sb strings.Builder
		for _, t := range si.T {
			sb.WriteString(t)
		}
		for _, r := range si.R {
			sb.WriteString(r.T)
		}
		out = append(out, sb.String())
	}
	return out
}

// --- styles: kaun sa cell date hai ---------------------------------------

type xlsxStyles struct {
	dateXF map[int]bool // cellXfs index -> date
}

func (z *xlsxZip) styles() xlsxStyles {
	st := xlsxStyles{dateXF: map[int]bool{}}
	b := z.get("xl/styles.xml")
	if b == nil {
		return st
	}
	var s struct {
		NumFmts []struct {
			ID   int    `xml:"numFmtId,attr"`
			Code string `xml:"formatCode,attr"`
		} `xml:"numFmts>numFmt"`
		CellXfs []struct {
			NumFmtID int `xml:"numFmtId,attr"`
		} `xml:"cellXfs>xf"`
	}
	if err := xml.Unmarshal(b, &s); err != nil {
		return st
	}
	builtinDate := map[int]bool{14: true, 15: true, 16: true, 17: true, 18: true, 19: true, 20: true, 21: true, 22: true, 45: true, 46: true, 47: true}
	custom := map[int]bool{}
	for _, nf := range s.NumFmts {
		custom[nf.ID] = looksLikeDateFormat(nf.Code)
	}
	for i, xf := range s.CellXfs {
		if builtinDate[xf.NumFmtID] || custom[xf.NumFmtID] {
			st.dateXF[i] = true
		}
	}
	return st
}

// looksLikeDateFormat: "dd-mm-yyyy", "d/m/yy", "mmm-yy" haan; "0.00", "#,##0"
// nahi. Quoted text aur [colour] hata kar dekhte hain.
func looksLikeDateFormat(code string) bool {
	c := strings.ToLower(code)
	for {
		i := strings.IndexByte(c, '[')
		if i < 0 {
			break
		}
		j := strings.IndexByte(c[i:], ']')
		if j < 0 {
			c = c[:i]
			break
		}
		c = c[:i] + c[i+j+1:]
	}
	for {
		i := strings.IndexByte(c, '"')
		if i < 0 {
			break
		}
		j := strings.IndexByte(c[i+1:], '"')
		if j < 0 {
			c = c[:i]
			break
		}
		c = c[:i] + c[i+1+j+1:]
	}
	c = strings.ReplaceAll(c, `\`, "")
	if strings.ContainsAny(c, "0123456789") && !strings.ContainsAny(c, "dy") {
		return false
	}
	return strings.ContainsAny(c, "dy") || strings.Contains(c, "mmm")
}

// --- sheet --------------------------------------------------------------

// xlsxCell: ek cell ki value.
type xlsxCell struct {
	col    int
	text   string
	isDate bool
	date   string // yyyy-mm-dd jab isDate
}

// excelSerialDate: Excel ka din 1 = 1900-01-01, aur Excel ne 1900 ko leap
// maan liya tha; 1899-12-30 se ginti theek baithti hai.
func excelSerialDate(f float64) string {
	if f <= 0 {
		return ""
	}
	days := int(math.Floor(f))
	t := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).AddDate(0, 0, days)
	if t.Year() < 1900 || t.Year() > 2100 {
		return ""
	}
	return t.Format("2006-01-02")
}

// colIndex: "A1" -> 0, "AB12" -> 27.
func colIndex(ref string) int {
	n := 0
	for i := 0; i < len(ref); i++ {
		c := ref[i]
		if c >= 'A' && c <= 'Z' {
			n = n*26 + int(c-'A'+1)
		} else if c >= 'a' && c <= 'z' {
			n = n*26 + int(c-'a'+1)
		} else {
			break
		}
	}
	return n - 1
}

func formatCellNumber(f float64) string {
	if math.Trunc(f) == f && math.Abs(f) < 1e15 {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'f', 2, 64)
}

// sheetRows: pehli sheet ko grid me. Har row me column index ke hisaab se
// cell rakhe jaate hain (khaali columns bhi, taaki tarteeb na bigde).
func (z *xlsxZip) sheetRows() ([][]string, error) {
	name := z.firstSheetPath()
	b := z.get(name)
	if b == nil {
		return nil, fmt.Errorf("this workbook has no readable sheet inside it")
	}
	ss := z.sharedStrings()
	st := z.styles()

	type rowOut map[int]string
	rows := []rowOut{}
	var cur rowOut
	var curIdx = -1

	dec := xml.NewDecoder(bytes.NewReader(b))
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "row":
			r := se.Attr
			idx := -1
			for _, a := range r {
				if a.Name.Local == "r" {
					if v, e := strconv.Atoi(a.Value); e == nil {
						idx = v - 1
					}
				}
			}
			if idx < 0 {
				idx = curIdx + 1
			}
			for len(rows) <= idx {
				rows = append(rows, rowOut{})
			}
			cur = rows[idx]
			curIdx = idx
		case "c":
			if cur == nil {
				continue
			}
			var ref, typ string
			style := -1
			for _, a := range se.Attr {
				switch a.Name.Local {
				case "r":
					ref = a.Value
				case "t":
					typ = a.Value
				case "s":
					if v, e := strconv.Atoi(a.Value); e == nil {
						style = v
					}
				}
			}
			cell, err := readXLSXCell(dec, se, typ, style, ss, st)
			if err != nil {
				return nil, err
			}
			col := colIndex(ref)
			if col < 0 {
				col = len(cur)
			}
			cur[col] = cell
		}
	}
	// grid
	maxCol := -1
	for _, r := range rows {
		for c := range r {
			if c > maxCol {
				maxCol = c
			}
		}
	}
	out := make([][]string, 0, len(rows))
	for _, r := range rows {
		line := make([]string, maxCol+1)
		for c, v := range r {
			if c <= maxCol {
				line[c] = v
			}
		}
		out = append(out, line)
	}
	return out, nil
}

// readXLSXCell: ek <c> element padho aur text nikaalo.
func readXLSXCell(dec *xml.Decoder, se xml.StartElement, typ string, style int, ss []string, st xlsxStyles) (string, error) {
	var raw string    // <v>
	var inline string // <is><t>
	depth := 1
	var inIS bool
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if t.Name.Local == "is" {
				inIS = true
			}
			if t.Name.Local == "t" && inIS {
				var s string
				if err := dec.DecodeElement(&s, &t); err == nil {
					inline += s
				}
				depth--
			}
		case xml.EndElement:
			depth--
			if t.Name.Local == "is" {
				inIS = false
			}
		case xml.CharData:
			raw += string(t)
		}
	}
	raw = strings.TrimSpace(raw)
	switch typ {
	case "s":
		if i, err := strconv.Atoi(raw); err == nil && i >= 0 && i < len(ss) {
			return ss[i], nil
		}
		return "", nil
	case "inlineStr":
		return strings.TrimSpace(inline), nil
	case "str", "e":
		return raw, nil
	case "b":
		if raw == "1" {
			return "TRUE", nil
		}
		return "FALSE", nil
	}
	if raw == "" {
		return "", nil
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return raw, nil
	}
	if st.dateXF[style] {
		if d := excelSerialDate(f); d != "" {
			return d, nil
		}
	}
	return formatCellNumber(f), nil
}

// firstSheetPath: workbook.xml + rels se pehli sheet ka asli naam.
func (z *xlsxZip) firstSheetPath() string {
	const fallback = "xl/worksheets/sheet1.xml"
	wb := z.get("xl/workbook.xml")
	if wb == nil {
		return fallback
	}
	var w struct {
		Sheets []struct {
			RID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := xml.Unmarshal(wb, &w); err != nil || len(w.Sheets) == 0 {
		return fallback
	}
	rid := w.Sheets[0].RID
	rels := z.get("xl/_rels/workbook.xml.rels")
	if rels == nil {
		return fallback
	}
	var rl struct {
		Rels []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if err := xml.Unmarshal(rels, &rl); err != nil {
		return fallback
	}
	for _, r := range rl.Rels {
		if r.ID == rid && r.Target != "" {
			t := r.Target
			if strings.HasPrefix(t, "/") {
				return strings.TrimPrefix(t, "/")
			}
			return path.Clean(path.Join("xl", t))
		}
	}
	return fallback
}

// parseStatementXLSX: .xlsx ko padho aur wahi grid parser chalao jo CSV par.
func parseStatementXLSX(data []byte) stmtResult {
	z, err := openXLSX(data)
	if err != nil {
		return stmtResult{Kind: "xlsx", Note: "This file is not a readable Excel workbook (it may be the old .xls format). Nothing was read."}
	}
	rows, err := z.sheetRows()
	if err != nil {
		return stmtResult{Kind: "xlsx", Note: "The sheet inside this Excel file could not be read. Nothing was read."}
	}
	if len(rows) == 0 {
		return stmtResult{Kind: "xlsx", Note: "The first sheet of this Excel file is empty."}
	}
	res := parseStatementGrid(rows, "xlsx")
	names := make([]string, 0, 1)
	names = append(names, "the first sheet")
	sort.Strings(names)
	return res
}
