package main

// 1.99: kaun si window hamari hai.
//
// Browser ka app-window --start-maximized ko ankit kar deta hai, aur jab Edge
// ya Chrome pehle se khula ho to --window-size bhi ankit ho jaata hai - tab
// window apne purane naap par khulti hai, poore screen par nahi. Isliye window
// ban jaane ke baad use seedha maximise karte hain. Us maximise ke liye ye
// chunav wala hissa yahan hai, taaki rig par test ho sake: asli Win32 calls
// window_max_windows.go me hain (wo sirf Windows par chalte hain).

import "strings"

// appWindowTitle: app ke page ka title (ui.html ka <title>). Window milane ka
// doosra raasta yahi hai, jab browser pehle se khula ho.
const appWindowTitle = "MUNIMजी"

type winInfo struct {
	Hwnd    uintptr
	Pid     uint32
	Class   string
	Title   string
	Visible bool
}

// isBrowserChromeWindow: poore browser ka window, app-window nahi. Isme app ka
// page ek tab me ho sakta hai - use maximise nahi karna.
func isBrowserChromeWindow(title string) bool {
	for _, s := range []string{"Google Chrome", "Microsoft Edge", "Chromium", "Brave", "Vivaldi", "Opera"} {
		if strings.Contains(title, s) {
			return true
		}
	}
	return false
}

// pickAppWindow: pehle wahi window jis ka process humne khud shuru kiya (pid),
// warna wahi title jo app ka page rakhta hai. Kuch na mile to false - tab app
// bina maximise khulti hai, kuch aur galat nahi hota.
func pickAppWindow(cands []winInfo, pid uint32, title string) (winInfo, bool) {
	appWin := func(c winInfo) bool {
		if !c.Visible || c.Hwnd == 0 {
			return false
		}
		if c.Class != "Chrome_WidgetWin_1" && c.Class != "Chrome_WidgetWin_0" {
			return false
		}
		return !isBrowserChromeWindow(c.Title)
	}
	if pid != 0 {
		for _, c := range cands {
			if appWin(c) && c.Pid == pid {
				return c, true
			}
		}
	}
	for _, c := range cands {
		if appWin(c) && c.Title == title {
			return c, true
		}
	}
	if title != "" {
		for _, c := range cands {
			if appWin(c) && strings.Contains(c.Title, title) {
				return c, true
			}
		}
	}
	return winInfo{}, false
}
