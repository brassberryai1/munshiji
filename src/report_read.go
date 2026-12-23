package main

// report_read.go - 1.321: report ko screen se seedha Tally se padhna.

import "net/http"

func reportReadHandler(w http.ResponseWriter, r *http.Request) {
	rep, err := readReportNow()
	out := map[string]interface{}{
		"ok":     rep.OK && err == nil,
		"report": rep,
	}
	if err != nil {
		out["error"] = err.Error()
	}
	writeJSON(w, out)
}
