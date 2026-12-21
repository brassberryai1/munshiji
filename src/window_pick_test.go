package main

import "testing"

// TestPickAppWindow: kaun si window maximise karni hai. Galat window maximise
// karna (jaise poora browser) uski mehnat barbaad karta hai, isliye ye chunav
// alag se test hota hai.
func TestPickAppWindow(t *testing.T) {
	cands := []winInfo{
		{Hwnd: 1, Pid: 500, Class: "Chrome_WidgetWin_1", Title: appWindowTitle + " - Google Chrome", Visible: true},
		{Hwnd: 2, Pid: 600, Class: "Chrome_WidgetWin_1", Title: appWindowTitle, Visible: true},
		{Hwnd: 3, Pid: 700, Class: "Notepad", Title: appWindowTitle, Visible: true},
		{Hwnd: 4, Pid: 800, Class: "Chrome_WidgetWin_1", Title: appWindowTitle, Visible: false},
	}
	// apne process ki window pehle
	if w, ok := pickAppWindow(cands, 600, appWindowTitle); !ok || w.Hwnd != 2 {
		t.Fatalf("pid match: got %v %v", w, ok)
	}
	// pid na mile (browser pehle se khula tha) to title se
	if w, ok := pickAppWindow(cands, 999, appWindowTitle); !ok || w.Hwnd != 2 {
		t.Fatalf("title match: got %v %v", w, ok)
	}
	// poora browser window kabhi nahi
	for _, c := range cands {
		if c.Hwnd == 1 {
			if isBrowserChromeWindow(c.Title) != true {
				t.Fatal("a browser window titled the app title was not recognised as a browser window")
			}
		}
	}
	// chhipi hui window, aur doosri class ki window, kabhi nahi
	if _, ok := pickAppWindow([]winInfo{{Hwnd: 4, Pid: 1, Class: "Chrome_WidgetWin_1", Title: appWindowTitle, Visible: false}}, 0, appWindowTitle); ok {
		t.Fatal("a hidden window was picked")
	}
	if _, ok := pickAppWindow([]winInfo{{Hwnd: 3, Pid: 1, Class: "Notepad", Title: appWindowTitle, Visible: true}}, 0, appWindowTitle); ok {
		t.Fatal("a window that is not a browser window was picked")
	}
	if _, ok := pickAppWindow(nil, 0, appWindowTitle); ok {
		t.Fatal("an empty list produced a window")
	}
}
