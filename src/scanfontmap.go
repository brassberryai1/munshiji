package main

// 1.264: kuch PDFs ke ToUnicode CMap me kuch glyph codes chhoot jaate hain
// (Kotak statement me G aur K gayab ho jaate the: "NISARG" -> "NISAR").
// Us waqt PDF ke andar hi embed font (FontFile2) se glyph -> character ka
// naksha bana lete hain: font ke cmap table ko ulta padh kar.

import (
	"bytes"
	"encoding/binary"
	"strings"
)

// gidToRune: embedded TrueType font ke cmap se ulta naksha (glyph id -> rune).
func gidToRune(ttf []byte) map[uint16]rune {
	out := map[uint16]rune{}
	if len(ttf) < 12 {
		return out
	}
	numTables := int(binary.BigEndian.Uint16(ttf[4:6]))
	if numTables <= 0 || numTables > 64 {
		return out
	}
	cmapOff := -1
	for i := 0; i < numTables; i++ {
		rec := 12 + i*16
		if rec+16 > len(ttf) {
			break
		}
		tag := string(ttf[rec : rec+4])
		off := int(binary.BigEndian.Uint32(ttf[rec+8 : rec+12]))
		if tag == "cmap" {
			cmapOff = off
		}
	}
	if cmapOff < 0 || cmapOff+4 > len(ttf) {
		return out
	}
	n := int(binary.BigEndian.Uint16(ttf[cmapOff+2 : cmapOff+4]))
	for i := 0; i < n; i++ {
		rec := cmapOff + 4 + i*8
		if rec+8 > len(ttf) {
			break
		}
		sub := cmapOff + int(binary.BigEndian.Uint32(ttf[rec+4:rec+8]))
		if sub+2 > len(ttf) {
			continue
		}
		switch binary.BigEndian.Uint16(ttf[sub : sub+2]) {
		case 4:
			readCmap4(ttf, sub, out)
		case 12:
			readCmap12(ttf, sub, out)
		}
	}
	return out
}

func readCmap4(b []byte, off int, out map[uint16]rune) {
	if off+14 > len(b) {
		return
	}
	segX2 := int(binary.BigEndian.Uint16(b[off+6 : off+8]))
	seg := segX2 / 2
	if seg == 0 || seg > 20000 {
		return
	}
	base := off + 14
	endO := base
	startO := endO + segX2 + 2
	deltaO := startO + segX2
	rangeO := deltaO + segX2
	if rangeO+segX2 > len(b) {
		return
	}
	for i := 0; i < seg; i++ {
		end := int(binary.BigEndian.Uint16(b[endO+i*2:]))
		start := int(binary.BigEndian.Uint16(b[startO+i*2:]))
		delta := int(int16(binary.BigEndian.Uint16(b[deltaO+i*2:])))
		ro := int(binary.BigEndian.Uint16(b[rangeO+i*2:]))
		if start > end || end-start > 0xFFFF {
			continue
		}
		for c := start; c <= end; c++ {
			var gid int
			if ro == 0 {
				gid = (c + delta) & 0xFFFF
			} else {
				gi := rangeO + i*2 + ro + (c-start)*2
				if gi+2 > len(b) {
					continue
				}
				g := int(binary.BigEndian.Uint16(b[gi:]))
				if g == 0 {
					continue
				}
				gid = (g + delta) & 0xFFFF
			}
			if gid > 0 && gid <= 0xFFFF {
				if _, ok := out[uint16(gid)]; !ok {
					out[uint16(gid)] = rune(c)
				}
			}
		}
	}
}

func readCmap12(b []byte, off int, out map[uint16]rune) {
	if off+16 > len(b) {
		return
	}
	groups := int(binary.BigEndian.Uint32(b[off+12 : off+16]))
	if groups <= 0 || groups > 100000 {
		return
	}
	for i := 0; i < groups; i++ {
		rec := off + 16 + i*12
		if rec+12 > len(b) {
			return
		}
		start := binary.BigEndian.Uint32(b[rec : rec+4])
		end := binary.BigEndian.Uint32(b[rec+4 : rec+8])
		gid := binary.BigEndian.Uint32(b[rec+8 : rec+12])
		if end < start || end-start > 0xFFFF {
			continue
		}
		for c := start; c <= end; c++ {
			g := gid + (c - start)
			if g > 0xFFFF {
				continue
			}
			if _, ok := out[uint16(g)]; !ok {
				out[uint16(g)] = rune(c)
			}
		}
	}
}

// fontProgramFor: font object se uske embedded TrueType program tak.
func fontProgramFor(objs map[int][]byte, blk []byte) []byte {
	ref := func(src []byte, key string) int {
		i := bytes.Index(src, []byte(key))
		if i < 0 {
			return -1
		}
		rest := src[i+len(key):]
		// "/DescendantFonts[38 0 R]" - bracket aur space hata do
		rest = bytes.TrimLeft(rest, " \t\r\n[")
		if m := reIndirect.FindSubmatch(rest); m != nil {
			n := 0
			for _, c := range m[1] {
				n = n*10 + int(c-'0')
			}
			return n
		}
		return -1
	}
	desc := ref(blk, "/FontDescriptor")
	if desc < 0 {
		if d := ref(blk, "/DescendantFonts"); d >= 0 {
			if cb, ok := objs[d]; ok {
				desc = ref(cb, "/FontDescriptor")
			}
		}
	}
	if desc < 0 {
		return nil
	}
	db, ok := objs[desc]
	if !ok {
		return nil
	}
	ff := ref(db, "/FontFile2")
	if ff < 0 {
		return nil
	}
	fb, ok := objs[ff]
	if !ok {
		return nil
	}
	if d := objStreamData(fb); d != nil {
		return d
	}
	if bytes.HasPrefix(fb, []byte("\x00\x01\x00\x00")) || bytes.HasPrefix(fb, []byte("true")) || bytes.HasPrefix(fb, []byte("OTTO")) {
		return fb
	}
	return nil
}

// looksLikeGlyphCodes: kya yeh text 2-byte glyph codes jaisa hai (zyada tar
// bytes zero/control) - tabhi font naksha dekhna faayda deta hai.
func looksLikeGlyphCodes(s string) bool {
	if len(s) < 4 {
		return false
	}
	zero := strings.Count(s, "\x00")
	return zero*4 >= len(s)
}
