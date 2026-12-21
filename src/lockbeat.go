package main

// 1.202: data folder ka lock kabhi Rajiv ko bahar nahi rok sakta.
//
// Pehle: doosri copy lock par hoti thi to seedha "close that window" wala box
// aata tha - aur agar wo copy atki hui ho (jaise cloud bhejne par) to usko
// band karne ka koi raasta screen par nahi tha. Ab lock ke saath ek chhoti
// file rehti hai jisme pid aur dhadkan (heartbeat) likhi hoti hai. Lock na
// mile to usi se pata chalta hai ki holder zinda hai ya atka hua.

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func beatFile(dir string) string { return filepath.Join(dir, "munshi.pid") }

// writeBeat: meri pid aur ab ka waqt. Har 2 second par.
func writeBeat(dir string) {
	_ = os.WriteFile(beatFile(dir),
		[]byte(strconv.Itoa(os.Getpid())+" "+strconv.FormatInt(time.Now().Unix(), 10)), 0644)
}

// readBeat: holder ki pid aur uski aakhri dhadkan.
func readBeat(dir string) (int, time.Time, bool) {
	b, err := os.ReadFile(beatFile(dir))
	if err != nil {
		return 0, time.Time{}, false
	}
	f := strings.Fields(strings.TrimSpace(string(b)))
	if len(f) != 2 {
		return 0, time.Time{}, false
	}
	pid, err1 := strconv.Atoi(f[0])
	sec, err2 := strconv.ParseInt(f[1], 10, 64)
	if err1 != nil || err2 != nil || pid <= 0 {
		return 0, time.Time{}, false
	}
	return pid, time.Unix(sec, 0), true
}

// beatLoop: jab tak app chalti hai, dhadkan likhta rehta hai.
func beatLoop(dir string, stop <-chan struct{}) {
	writeBeat(dir)
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			writeBeat(dir)
		}
	}
}

// clearBeat: apni hi pid likhi ho to mita do - doosri copy ki dhadkan na mite.
func clearBeat(dir string) {
	if pid, _, ok := readBeat(dir); ok && pid == os.Getpid() {
		_ = os.Remove(beatFile(dir))
	}
}
