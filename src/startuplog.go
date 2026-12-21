package main

// 1.151: GUI build ka koi console nahi hota. Isliye jab app shuru hote waqt hi
// ruk jaati thi, screen par kuch bhi nahi aata tha - sirf "exe hi nahi chala".
// Ab har qadam startup.log me turant likha jaata hai, aur rukne wali har jagah
// Windows ka message box bhi khulta hai. Chup exit kahin nahi.

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var startLogMu sync.Mutex

// startupLogPath: log exe ke saath, wahi jagah jahan data folder banta hai.
func startupLogPath() string {
	dir := BASE_DIR
	if dir == "" {
		dir = "."
	}
	return filepath.Join(dir, "startup.log")
}

// startupNote: ek qadam, ek line, usi waqt disk par.
func startupNote(step string) { startupNoteErr(step, nil) }

func startupNoteErr(step string, err error) {
	startLogMu.Lock()
	defer startLogMu.Unlock()
	line := time.Now().Format("2006-01-02 15:04:05") + "  v" + AppVersion + "  " + step
	if err != nil {
		line += "  ->  " + err.Error()
	}
	line += "\n"
	f, e := os.OpenFile(startupLogPath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if e != nil {
		return
	}
	f.WriteString(line)
	f.Sync()
	f.Close()
}

// fatalBox: rukne se pehle - log me line aur screen par box, dono me ek hi baat.
func fatalBox(step string, err error) {
	startupNoteErr(step, err)
	startupNote("stopped here - the line above is the reason")
	msg := step
	if err != nil {
		msg += "\n\n" + err.Error()
	}
	msg += "\n\nThis is written in startup.log beside Munimji."
	showBox("Munimji could not start", msg)
}

// askBox: haan/na wala sawaal. Windows par asli Yes/No box; kahin aur haan.
func askBox(title, text string) bool {
	if yes, ok := askBoxOS(title, text); ok {
		return yes
	}
	fmt.Println(title+":", text, "-> yes")
	return true
}

// showBox: Windows par asli message box, warna terminal par.
func showBox(title, text string) {
	if !showBoxOS(title, text) {
		fmt.Println(title+":", text)
	}
}
