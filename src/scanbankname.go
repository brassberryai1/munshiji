package main

// scanbankname.go - statement ke upar wale hisse se bank pehchano. Narration
// nahi padhte: usme saamne wali party ka bank hota hai.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var stmtIFSC = regexp.MustCompile(`(?i)IFSC[^A-Z0-9]{0,4}(?:CODE)?[^A-Z0-9]{0,4}([A-Z]{4})0[A-Z0-9]{6}`)
var stmtDateStart = regexp.MustCompile(`^\s*(\d+\s+)?\d{1,2}[-/ ]([A-Za-z]{3}|\d{1,2})[-/ ]\d{2,4}\b.*\d\.\d{2}`)

var stmtBanks = []struct{ ifsc, name, words string }{
	{"KKBK", "Kotak", "kotak"}, {"HDFC", "HDFC", "hdfc bank"}, {"ICIC", "ICICI", "icici bank"},
	{"SBIN", "State Bank", "state bank of india"}, {"UTIB", "Axis", "axis bank"},
	{"UBIN", "Union", "union bank"}, {"CNRB", "Canara", "canara bank"}, {"BARB", "Baroda", "bank of baroda"},
	{"PUNB", "Punjab National", "punjab national bank"}, {"FDRL", "Federal", "federal bank"},
	{"IDFB", "IDFC", "idfc first"}, {"YESB", "Yes Bank", "yes bank"}, {"INDB", "IndusInd", "indusind bank"},
}

func detectStatementBank(lines []string) string {
	head := []string{}
	for _, l := range lines {
		if len(head) >= 40 || stmtDateStart.MatchString(l) {
			break
		}
		head = append(head, l)
	}
	text := strings.Join(head, "\n")
	if m := stmtIFSC.FindStringSubmatch(text); m != nil {
		for _, b := range stmtBanks {
			if strings.EqualFold(b.ifsc, m[1]) {
				return b.name
			}
		}
	}
	low, found := strings.ToLower(text), ""
	for _, b := range stmtBanks {
		if strings.Contains(low, b.words) {
			if found != "" {
				return "" // do bank ke naam: andaza nahi, poochho
			}
			found = b.name
		}
	}
	return found
}

func statementBankFromFile(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".pdf":
		if lines, err := pdfText(path); err == nil {
			return detectStatementBank(lines)
		}
	case ".csv", ".txt":
		if b, err := os.ReadFile(path); err == nil {
			return detectStatementBank(strings.Split(string(b), "\n"))
		}
	}
	return ""
}
