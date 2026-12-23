package main

// scan_pdf.go - 1.59: purchase invoice PDF se text nikaalna.
//
// Sirf born-digital PDF. Jo PDF scanner se bani hai usme text layer hi nahi
// hoti - wahan ye saaf "text nahi mila" kehta hai, andaza nahi lagata.
//
// Koi nayi dependency nahi: zlib Go ke standard library me hai, aur PDF ke
// content stream me text Tj/TJ operators me hi hota hai.

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

type pdfRun struct {
	X, Y float64
	Text string
}

// pdfText: PDF file se text lines (upar se neeche, baayein se daayein).
func pdfText(path string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	fonts := pdfFonts(raw)
	// Page-wise: har page ke /Contents alag, warna invoice aur uske saath
	// chipka e-Way Bill page ek doosre me ghul jaate hain.
	pages := pdfPageStreams(raw)
	if len(pages) == 0 {
		pages = pdfStreams(raw)
	}
	lines := []string{}
	for _, st := range pages {
		if r := groupRuns(textRunsOf(st, fonts)); len(r) > 0 {
			lines = append(lines, r...)
		}
	}
	if len(lines) == 0 {
		return nil, fmt.Errorf("this PDF has no text layer")
	}
	return lines, nil
}

// pdfPageStreams: /Type /Page wale objects ke /Contents streams, page order me.
func pdfPageStreams(b []byte) [][]byte {
	objs := pdfObjects(b)
	type pg struct {
		num  int
		data []byte
	}
	var pgs []pg
	for num, blk := range objs {
		if !bytes.Contains(blk, []byte("/Type /Page")) || bytes.Contains(blk, []byte("/Type /Pages")) {
			continue
		}
		ci := bytes.Index(blk, []byte("/Contents"))
		if ci < 0 {
			continue
		}
		seg := bytes.TrimSpace(blk[ci+len("/Contents"):])
		var refs []int
		if seg[0] == '[' {
			for _, m := range reFontRes.FindAllSubmatch(seg, -1) {
				n, _ := strconv.Atoi(string(m[2]))
				refs = append(refs, n)
			}
		} else if m := reIndirect.FindSubmatch(seg); m != nil {
			n, _ := strconv.Atoi(string(m[1]))
			refs = append(refs, n)
		}
		var data []byte
		for _, r := range refs {
			if cb, ok := objs[r]; ok {
				if d := objStreamData(cb); d != nil {
					data = append(data, d...)
					data = append(data, '\n')
				}
			}
		}
		if len(data) > 0 {
			pgs = append(pgs, pg{num, data})
		}
	}
	sort.Slice(pgs, func(i, j int) bool { return pgs[i].num < pgs[j].num })
	out := make([][]byte, 0, len(pgs))
	for _, p := range pgs {
		out = append(out, p.data)
	}
	return out
}

// pdfStreams: har stream ka data (zlib ho to khol kar, warna jaisa hai).
func pdfStreams(b []byte) [][]byte {
	var out [][]byte
	for {
		i := bytes.Index(b, []byte("stream"))
		if i < 0 {
			break
		}
		j := i + len("stream")
		if j < len(b) && b[j] == '\r' {
			j++
		}
		if j < len(b) && b[j] == '\n' {
			j++
		}
		k := bytes.Index(b[j:], []byte("endstream"))
		if k < 0 {
			break
		}
		data := b[j : j+k]
		if d, err := inflate(data); err == nil {
			out = append(out, d)
		} else if bytes.Contains(data, []byte("BT")) {
			out = append(out, data)
		}
		b = b[j+k+len("endstream"):]
	}
	return out
}

func inflate(b []byte) ([]byte, error) {
	// stream ke aage-peeche CR/LF ho sakta hai
	b = bytes.TrimLeft(b, "\r\n")
	zr, err := zlib.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return io.ReadAll(io.LimitReader(zr, 32<<20))
}

// textRunsOf: ek content stream ke andar BT..ET blocks se (x, y, text).
func textRunsOf(s []byte, fonts map[string]*pdfFont) []pdfRun {
	var runs []pdfRun
	var lineX, lineY float64
	var cur *pdfFont
	text := strings.Builder{}
	flush := func() {
		if t := strings.TrimSpace(text.String()); t != "" {
			runs = append(runs, pdfRun{X: lineX, Y: lineY, Text: t})
		}
		text.Reset()
	}
	decode := func(raw string) string {
		if cur == nil || len(cur.cmap) == 0 {
			return raw
		}
		b := []byte(raw)
		var out strings.Builder
		if cur.two {
			for i := 0; i+1 < len(b); i += 2 {
				code := uint16(b[i])<<8 | uint16(b[i+1])
				if r, ok := cur.cmap[code]; ok {
					out.WriteRune(r)
					continue
				}
				// CMap me nahi mila: embedded font ke cmap se (glyph id -> akshar)
				if cur.gid != nil {
					if r, ok := cur.gid[code]; ok && r >= 32 && r != 0xFFFD {
						out.WriteRune(r)
					}
				}
			}
			// Aadha byte bacha: kuch writers ek akshar alag ek-byte string me
			// bhejte hain (jaise "NISAR" + "G"). Use ek-byte code ki tarah padho.
			if len(b)%2 == 1 {
				c := b[len(b)-1]
				if r, ok := cur.cmap[uint16(c)]; ok {
					out.WriteRune(r)
				} else if c >= 32 {
					out.WriteByte(c)
				}
			}
			return out.String()
		}
		for _, c := range b {
			if r, ok := cur.cmap[uint16(c)]; ok {
				out.WriteRune(r)
			} else {
				out.WriteByte(c)
			}
		}
		return out.String()
	}
	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c == '(':
			// (literal string) - escapes ke saath
			var sb strings.Builder
			depth := 1
			i++
			for i < len(s) && depth > 0 {
				ch := s[i]
				if ch == '\\' && i+1 < len(s) {
					i++
					switch s[i] {
					case 'n':
						sb.WriteByte('\n')
					case 'r':
						sb.WriteByte('\r')
					case 't':
						sb.WriteByte('\t')
					case 'f':
						// \f = form feed (0x0c). Yahi Kotak file me "K" (code 0x000c)
						// hai - ise 'f' likh dene se K aur G gayab ho rahe the.
						sb.WriteByte(0x0c)
					case 'b':
						// \b = backspace (0x08) = "G" (code 0x0008) is file me.
						sb.WriteByte(0x08)
					case '\n', '\r':
						// line continuation: kuch bhi nahi likhna
						continue
					case '(', ')', '\\':
						sb.WriteByte(s[i])
					default:
						if s[i] >= '0' && s[i] <= '7' {
							v := 0
							n := 0
							for n < 3 && i < len(s) && s[i] >= '0' && s[i] <= '7' {
								v = v*8 + int(s[i]-'0')
								i++
								n++
							}
							sb.WriteByte(byte(v))
							continue
						}
						sb.WriteByte(s[i])
					}
					i++
					continue
				}
				if ch == '(' {
					depth++
				} else if ch == ')' {
					depth--
					if depth == 0 {
						i++
						break
					}
				}
				sb.WriteByte(ch)
				i++
			}
			text.WriteString(decode(sb.String()))
			continue
		case c == '<' && i+1 < len(s) && s[i+1] != '<':
			// <hex string>
			j := bytes.IndexByte(s[i:], '>')
			if j < 0 {
				i++
				continue
			}
			hx := strings.ReplaceAll(string(s[i+1:i+j]), " ", "")
			if b, err := hexToString(hx); err == nil {
				text.WriteString(decode(b))
			}
			i += j + 1
			continue
		case c == 'f' && i > 0:
			// "/R8 9.76 Tf" - font chunna
			if m := reTf.FindSubmatch(s[maxInt(0, i-40) : i+2]); m != nil {
				if f, ok := fonts[string(m[1])]; ok {
					cur = f
				}
				// font map me na mile to purana font chalta rahe - warna
				// us font ka text bilkul kachra ban jaata hai
			}
			i++
			continue
		case c == 'T' && i+1 < len(s):
			switch s[i+1] {
			case 'd', 'D':
				// Td/TD: agli line ka offset
				if nums := lastNums(s, i); len(nums) >= 2 {
					lineX += nums[len(nums)-2]
					lineY += nums[len(nums)-1]
				}
			case 'm':
				// Tm: poora matrix - e, f hi position hain
				if nums := lastNums(s, i); len(nums) >= 6 {
					lineX, lineY = nums[len(nums)-2], nums[len(nums)-1]
				}
			case '*':
				lineY -= 12
				lineX = 0
			case 'j', 'J':
				flush()
			case 'f':
				// "Tf": yahan aata hai kyunki 'T' case pehle 'f' ko kha jata hai
				if m := reTf.FindSubmatch(s[maxInt(0, i-40) : i+2]); m != nil {
					if f, ok := fonts[string(m[1])]; ok {
						cur = f
					}
				}
			}
			i += 2
			continue
		case c == 'B' && i+1 < len(s) && s[i+1] == 'I' && (i+2 >= len(s) || s[i+2] == ' ' || s[i+2] == '\n' || s[i+2] == '\r'):
			// inline image: BI ... ID <binary> EI - binary ke andar "(" aur "BT"
			// hote hain, unhe text samajhna poora stream bigaad deta hai.
			if id := bytes.Index(s[i:], []byte("ID")); id > 0 {
				j := i + id + 2
				if j < len(s) && (s[j] == ' ' || s[j] == '\r' || s[j] == '\n') {
					j++
				}
				if ei := bytes.Index(s[j:], []byte("EI")); ei >= 0 {
					i = j + ei + 2
					continue
				}
			}
			i++
			continue
		case c == 'E' && i+1 < len(s) && s[i+1] == 'T':
			flush()
			i += 2
			continue
		case c == 'T' && i+1 < len(s) && s[i+1] == 'J':
			flush()
			i += 2
			continue
		}
		i++
	}
	flush()
	return runs
}

func hexToString(h string) (string, error) {
	if len(h)%2 == 1 {
		h += "0"
	}
	out := make([]byte, 0, len(h)/2)
	for i := 0; i < len(h); i += 2 {
		v, err := strconv.ParseUint(h[i:i+2], 16, 8)
		if err != nil {
			return "", err
		}
		out = append(out, byte(v))
	}
	return string(out), nil
}

// lastNums: operator se pehle likhe aakhri numbers.
func lastNums(s []byte, upto int) []float64 {
	start := upto - 120
	if start < 0 {
		start = 0
	}
	seg := string(s[start:upto])
	fields := strings.FieldsFunc(seg, func(r rune) bool {
		return r == ' ' || r == '\n' || r == '\r' || r == '\t'
	})
	var nums []float64
	for _, f := range fields {
		if v, err := strconv.ParseFloat(strings.TrimSpace(f), 64); err == nil {
			nums = append(nums, v)
		} else {
			nums = nums[:0]
		}
	}
	return nums
}

// groupRuns: ek hi y par likhe tukde ek line; upar se neeche.
func groupRuns(runs []pdfRun) []string {
	sort.SliceStable(runs, func(i, j int) bool {
		if runs[i].Y == runs[j].Y {
			return runs[i].X < runs[j].X
		}
		return runs[i].Y > runs[j].Y
	})
	var lines []string
	var cur []pdfRun
	flushLine := func() {
		if len(cur) == 0 {
			return
		}
		var sb strings.Builder
		prevEnd := 0.0
		for i, r := range cur {
			if i > 0 && r.X-prevEnd > 3 {
				sb.WriteString("  ")
			}
			sb.WriteString(r.Text)
			prevEnd = r.X + float64(len([]rune(r.Text)))*4.5
		}
		t := strings.TrimSpace(sb.String())
		if t != "" {
			lines = append(lines, t)
		}
		cur = cur[:0]
	}
	for _, r := range runs {
		if len(cur) > 0 && absF(cur[0].Y-r.Y) > 2.5 {
			flushLine()
		}
		cur = append(cur, r)
	}
	flushLine()
	// Image stream se aaya kachra hatao: asli text me zyadatar chhape jaane
	// wale akshar hote hain.
	out := lines[:0]
	for _, l := range lines {
		if textLooksReadable(l) {
			out = append(out, l)
		}
	}
	return out
}

// printableRatio: purana, dheela naap. Sirf "control character nahi" dekhta
// tha - box drawing aur private-use glyph bhi isme "printable" gine jaate
// the, isliye glyph-encoded PDF ka kachra paas ho jaata tha.
func printableRatio(s string) float64 {
	if s == "" {
		return 0
	}
	ok := 0
	n := 0
	for _, r := range s {
		n++
		if r >= 32 && r != 127 {
			ok++
		}
	}
	if n == 0 {
		return 0
	}
	return float64(ok) / float64(n)
}

// textLooksReadable: 1.109 - kya ye asli padhne layak text hai?
//
// Glyph-encoded PDF me har akshar ek index hota hai; text nikaalne par box,
// replacement aur private-use characters ki deewar milti hai. Aisa text kabhi
// bill ki tarah dikhaya nahi jaata. Yahan wahi jaanc hoti hai: asli akshar,
// ank, space aur aam punctuation ka hissa kitna hai.
func textLooksReadable(s string) bool {
	t := strings.TrimSpace(s)
	if t == "" {
		return false
	}
	// "(cid:12)" jaisa marker: PDF ka text layer glyph index de raha hai,
	// akshar nahi. Isse bill nahi padha ja sakta.
	if strings.Contains(strings.ToLower(s), "(cid:") {
		return false
	}
	var letters, digits, good, bad, total int
	for _, r := range s {
		total++
		switch {
		case r == '\uFFFD': // replacement character
			bad++
		case r >= 0xE000 && r <= 0xF8FF: // private use - font ka glyph index
			bad++
		case r >= 0x2500 && r <= 0x257F: // box drawing
			bad++
		case r < 32 && r != '\t' && r != '\n' && r != '\r': // control
			bad++
		case unicode.IsLetter(r):
			letters++
			good++
		case unicode.IsDigit(r):
			digits++
			good++
		case unicode.IsSpace(r):
			good++
		case unicode.IsPunct(r) || unicode.IsSymbol(r) || r == '₹' || r == '%' || r == '/' || r == '-':
			good++
		}
	}
	if total == 0 {
		return false
	}
	// Aadha se zyada kachra ho to text nahi hai.
	if float64(bad)/float64(total) > 0.02 {
		return false
	}
	// Asli text me akshar ya ank ki taywaar honi chahiye.
	real := float64(letters+digits) / float64(total)
	if real < 0.35 {
		return false
	}
	return float64(good)/float64(total) >= 0.90
}

// readableFields: har field par wahi jaanc. Jo field paas na ho, wo khaali
// kar diya jaata hai aur uska naam wapas aata hai, taaki screen bata sake.
func readableFields(in map[string]string) (map[string]string, []string) {
	out := map[string]string{}
	var bad []string
	for k, v := range in {
		if strings.TrimSpace(v) == "" {
			out[k] = v
			continue
		}
		if textLooksReadable(v) {
			out[k] = v
			continue
		}
		out[k] = ""
		bad = append(bad, k)
	}
	sort.Strings(bad)
	return out, bad
}

func absF(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// ---------- font CMap: PDF me text glyph codes me hota hai ----------
//
// Zyadatar invoice PDF me font subset hota hai: byte "5" ka matlab glyph 5
// hota hai, ashar "K" nahi. Isliye har font ki apni ToUnicode CMap padhni
// padti hai. Wahi neeche hota hai - koi andaza nahi.

type pdfFont struct {
	gid  map[uint16]rune // embedded font se ulta naksha (missing codes ke liye)
	cmap map[uint16]rune
	two  bool // Type0/Identity-H: 2-byte codes
	name string
}

// pdfObjects: "N 0 obj ... endobj" blocks, object number ke saath.
func pdfObjects(b []byte) map[int][]byte {
	out := map[int][]byte{}
	defer expandObjStreams(out)
	i := 0
	for {
		j := bytes.Index(b[i:], []byte(" obj"))
		if j < 0 {
			break
		}
		j += i
		// "1 0 obj": pehle generation, phir object number
		k := j - 1
		readNum := func() int {
			for k >= 0 && (b[k] == ' ' || b[k] == '\n' || b[k] == '\r') {
				k--
			}
			e := k
			for k >= 0 && b[k] >= '0' && b[k] <= '9' {
				k--
			}
			if e > k {
				v, _ := strconv.Atoi(string(b[k+1 : e+1]))
				return v
			}
			return 0
		}
		readNum() // generation
		num := readNum()
		end := bytes.Index(b[j:], []byte("endobj"))
		if end < 0 {
			break
		}
		if num > 0 {
			out[num] = b[j : j+end]
		}
		i = j + end + len("endobj")
	}
	return out
}

func objStreamData(block []byte) []byte {
	i := bytes.Index(block, []byte("stream"))
	if i < 0 {
		return nil
	}
	j := i + len("stream")
	for j < len(block) && (block[j] == '\r' || block[j] == '\n') {
		j++
	}
	k := bytes.Index(block[j:], []byte("endstream"))
	if k < 0 {
		return nil
	}
	data := block[j : j+k]
	if d, err := inflate(data); err == nil {
		return d
	}
	return data
}

// parseCMap: beginbfchar/beginbfrange se code -> rune.
func parseCMap(b []byte) map[uint16]rune {
	out := map[uint16]rune{}
	s := string(b)
	for {
		i := strings.Index(s, "beginbfchar")
		if i < 0 {
			break
		}
		j := strings.Index(s[i:], "endbfchar")
		if j < 0 {
			break
		}
		body := s[i+len("beginbfchar") : i+j]
		for _, m := range reBfChar.FindAllStringSubmatch(body, -1) {
			src, _ := strconv.ParseUint(m[1], 16, 32)
			dst := decodeUTF16BE(m[2])
			if dst != 0 {
				out[uint16(src)] = dst
			}
		}
		s = s[i+j+len("endbfchar"):]
	}
	s = string(b)
	for {
		i := strings.Index(s, "beginbfrange")
		if i < 0 {
			break
		}
		j := strings.Index(s[i:], "endbfrange")
		if j < 0 {
			break
		}
		body := s[i+len("beginbfrange") : i+j]
		for _, m := range reBfRange.FindAllStringSubmatch(body, -1) {
			lo, _ := strconv.ParseUint(m[1], 16, 32)
			hi, _ := strconv.ParseUint(m[2], 16, 32)
			base := decodeUTF16BE(m[3])
			for c := lo; c <= hi && c-lo < 512; c++ {
				out[uint16(c)] = base + rune(c-lo)
			}
		}
		s = s[i+j+len("endbfrange"):]
	}
	return out
}

func decodeUTF16BE(h string) rune {
	h = strings.TrimSpace(strings.Trim(h, "<>"))
	if len(h) < 4 {
		if len(h) == 2 {
			v, _ := strconv.ParseUint(h, 16, 32)
			return rune(v)
		}
		return 0
	}
	v, err := strconv.ParseUint(h[:4], 16, 32)
	if err != nil {
		return 0
	}
	return rune(v)
}

var reTf = regexp.MustCompile(`/([A-Za-z0-9]+)\s+[0-9.]+\s+Tf`)

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

var (
	reBfChar   = regexp.MustCompile(`<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>`)
	reBfRange  = regexp.MustCompile(`<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>`)
	reFontRes  = regexp.MustCompile(`/([A-Za-z0-9]+)\s+(\d+)\s+0\s+R`)
	reToUni    = regexp.MustCompile(`/ToUnicode\s+(\d+)\s+0\s+R`)
	reIndirect = regexp.MustCompile(`^(\d+)\s+0\s+R`)
)

// pdfFonts: resource name (/R8) -> font ki cmap.
// expandObjStreams: PDF 1.5 ke compressed object streams (/Type/ObjStm) khol
// kar unke andar ke objects map me daal deta hai. Iske bina page aur font
// objects hi nahi milte - aur PDF ka text layer "gayab" lagta hai.
func expandObjStreams(objs map[int][]byte) {
	type stm struct {
		num  int
		data []byte
	}
	var found []stm
	for num, blk := range objs {
		if !bytes.Contains(blk, []byte("/ObjStm")) {
			continue
		}
		data := objStreamData(blk)
		if data == nil {
			continue
		}
		first := -1
		n := 0
		if m := reObjStmFirst.FindSubmatch(blk); m != nil {
			first, _ = strconv.Atoi(string(m[1]))
		}
		if m := reObjStmN.FindSubmatch(blk); m != nil {
			n, _ = strconv.Atoi(string(m[1]))
		}
		if first < 0 || first > len(data) || n <= 0 {
			continue
		}
		found = append(found, stm{num: num, data: data})
		_ = first
	}
	for _, f := range found {
		data := f.data
		first := 0
		if m := reObjStmFirst.FindSubmatch(objs[f.num]); m != nil {
			first, _ = strconv.Atoi(string(m[1]))
		}
		n := 0
		if m := reObjStmN.FindSubmatch(objs[f.num]); m != nil {
			n, _ = strconv.Atoi(string(m[1]))
		}
		if first < 0 || first > len(data) || n <= 0 {
			continue
		}
		// header: n jodi "num offset"
		nums := make([]int, 0, n)
		offs := make([]int, 0, n)
		i := 0
		isSp := func(c byte) bool { return c == 32 || c == 10 || c == 13 || c == 9 }
		for k := 0; k < n && i < len(data); k++ {
			for i < len(data) && isSp(data[i]) {
				i++
			}
			st := i
			for i < len(data) && data[i] >= '0' && data[i] <= '9' {
				i++
			}
			if st == i {
				break
			}
			onum, _ := strconv.Atoi(string(data[st:i]))
			for i < len(data) && isSp(data[i]) {
				i++
			}
			st = i
			for i < len(data) && data[i] >= '0' && data[i] <= '9' {
				i++
			}
			if st == i {
				break
			}
			off, _ := strconv.Atoi(string(data[st:i]))
			nums = append(nums, onum)
			offs = append(offs, off)
		}
		for k := 0; k < len(nums); k++ {
			from := first + offs[k]
			to := len(data)
			if k+1 < len(offs) {
				to = first + offs[k+1]
			}
			if from < 0 || from > len(data) || to > len(data) || to < from {
				continue
			}
			if _, exists := objs[nums[k]]; exists {
				continue
			}
			objs[nums[k]] = bytes.TrimSpace(data[from:to])
		}
	}
}

var (
	reObjStmFirst = regexp.MustCompile(`/First\s+(\d+)`)
	reObjStmN     = regexp.MustCompile(`/N\s+(\d+)`)
)

func pdfFonts(b []byte) map[string]*pdfFont {
	objs := pdfObjects(b)
	// font object -> cmap object
	fontCMap := map[int]map[uint16]rune{}
	twoByte := map[int]bool{}
	for num, blk := range objs {
		if m := reToUni.FindSubmatch(blk); m != nil {
			cm, _ := strconv.Atoi(string(m[1]))
			if cb, ok := objs[cm]; ok {
				data := objStreamData(cb)
				if data == nil {
					data = cb
				}
				fontCMap[num] = parseCMap(data)
				// codespace 4 hex digit = 2-byte codes (Identity-H / CID)
				if bytes.Contains(data, []byte("<0000>")) && bytes.Contains(data, []byte("<FFFF>")) {
					twoByte[num] = true
				}
			}
		}
		if bytes.Contains(blk, []byte("/Type0")) || bytes.Contains(blk, []byte("Identity-H")) {
			twoByte[num] = true
		}
	}
	out := map[string]*pdfFont{}
	for _, blk := range objs {
		fi := bytes.Index(blk, []byte("/Font"))
		if fi < 0 {
			continue
		}
		seg := blk[fi+len("/Font"):]
		// Nitro/Acrobat often write /Font as an indirect reference to a
		// resource dictionary ("/Font 17 0 R"); follow it before parsing.
		if m := reIndirect.FindSubmatch(bytes.TrimSpace(seg)); m != nil &&
			len(bytes.TrimSpace(seg)) > 0 && bytes.HasPrefix(bytes.TrimSpace(seg), m[0]) {
			num, _ := strconv.Atoi(string(m[1]))
			if fb, ok := objs[num]; ok {
				seg = fb
			}
		} else if e := bytes.Index(seg, []byte(">>")); e > 0 {
			seg = seg[:e]
		}
		for _, m := range reFontRes.FindAllSubmatch(seg, -1) {
			name := string(m[1])
			num, _ := strconv.Atoi(string(m[2]))
			if cm, ok := fontCMap[num]; ok {
				f := &pdfFont{cmap: cm, two: twoByte[num]}
				// 1.264: jo codes CMap me nahi hain, unke liye embedded font
				// ka apna naksha - warna G/K jaise akshar gayab ho jaate hain.
				if twoByte[num] {
					if blk, ok := objs[num]; ok {
						if ttf := fontProgramFor(objs, blk); ttf != nil {
							f.gid = gidToRune(ttf)
						}
					}
				}
				f.name = name
				out[name] = f
			}
		}
	}
	return out
}
