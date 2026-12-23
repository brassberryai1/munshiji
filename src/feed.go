package main

// feed.go - update feed jo publish ke saath hi banti hai.
//
// 4:59pm: Rajiv ne kaha "exe auto update ka karo, har baar download" - aur
// asli dikkat yeh thi ki update.json kahin banti hi nahi thi, to app purani
// Drive file (1.94) padhta rehta tha. Ab feed wahi likhta hai jo build cut
// karta hai: version, exe ka pura address, sha256 aur size - ek hi file me,
// taaki version aur exe kabhi alag na ho jaayein.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Feed jahan se padhi jaati hai. Repo public hai aur Pages usi repo ki root
// serve karta hai, isliye ek hi file dono jagah se milti hai.
const (
	updateFeedSite = "https://brassberryai1.github.io/munshiji/"
	updateExeName  = "Munshi-latest.exe"
	updateFeedName = "update.json"
)

// writeUpdateFeed: exe ke saath update.json likho. exe ka sha256 khud file se
// nikaal kar likha jaata hai, haath se nahi - isliye feed aur exe alag nahi
// ho sakte.
func writeUpdateFeed(exePath, version, notes string) (string, error) {
	st, err := os.Stat(exePath)
	if err != nil {
		return "", fmt.Errorf("the build to publish is not there: %v", err)
	}
	sum, err := fileSHA256(exePath)
	if err != nil {
		return "", err
	}
	m := updManifest{
		Version: version,
		ExeURL:  updateFeedSite + updateExeName,
		SHA256:  sum,
		Size:    st.Size(),
		Notes:   notes,
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return "", err
	}
	out := filepath.Join(filepath.Dir(exePath), updateFeedName)
	if err := os.WriteFile(out, append(b, '\n'), 0644); err != nil {
		return "", err
	}
	return out, nil
}

// argValue / hasArg: chhote CLI helpers, --feed ke liye.
func hasArg(name string) bool {
	for _, a := range os.Args[1:] {
		if a == name {
			return true
		}
	}
	return false
}

func argValue(name string) string {
	for i, a := range os.Args[1:] {
		if a == name && i+2 <= len(os.Args[1:]) {
			return os.Args[i+2]
		}
		if strings.HasPrefix(a, name+"=") {
			return strings.TrimPrefix(a, name+"=")
		}
	}
	return ""
}
