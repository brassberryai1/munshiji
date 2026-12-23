//go:build !write

package main

import "net/http"

// read-only build: statement padhta hai, likhta nahi.
func scanWriteHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]interface{}{"ok": false, "refused": true,
		"message": "This copy of Munimji only reads from Tally, so nothing is written from a statement."})
}
