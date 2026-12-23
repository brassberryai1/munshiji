package main

// 1.300: the review queue endpoint.
//
// It only reads: the entries the phone sent, and what this PC already knows
// from Tally. It answers with one row per entry - the ten checks, the Tally
// XML that would be posted, and the status the owner has given it. Nothing
// here writes, and nothing here talks to Tally.

import (
	"fmt"
	"net/http"
	"strings"
)

// queueEnvFromPC: what this PC knows right now, in the shape the checks want.
// Anything it does not know stays empty, and the checks say "not proven".
func queueEnvFromPC(in phoneInbox) pcEnv {
	env := pcEnv{Company: strings.TrimSpace(CUR_COMPANY), BackupConfirmed: false}
	if f := ymd(FROM_DATE); f != "" {
		env.PeriodFrom = f
	}
	if t := ymd(TO_DATE); t != "" {
		env.PeriodTo = t
	}
	if len(LEDGER_PARENT) > 0 {
		env.Ledgers = make(map[string]bool, len(LEDGER_PARENT))
		for name := range LEDGER_PARENT {
			env.Ledgers[strings.ToLower(strings.TrimSpace(name))] = true
		}
		for name := range VCH_LEDGER_NAMES {
			env.Ledgers[strings.ToLower(strings.TrimSpace(name))] = true
		}
	} else if len(VCH_LEDGER_NAMES) > 0 {
		env.Ledgers = make(map[string]bool, len(VCH_LEDGER_NAMES))
		for name := range VCH_LEDGER_NAMES {
			env.Ledgers[strings.ToLower(strings.TrimSpace(name))] = true
		}
	}
	// The cash ledger's own name: the first ledger whose group Tally calls
	// Cash-in-Hand. No group means no guess.
	for name, group := range LEDGER_PARENT {
		if strings.EqualFold(strings.TrimSpace(group), "Cash-in-Hand") {
			env.CashLedger = strings.TrimSpace(name)
			break
		}
	}
	// Entries already written, so a second write cannot be offered.
	env.WrittenIDs = map[string]bool{}
	for _, e := range in.Entries {
		if strings.EqualFold(strings.TrimSpace(e.WriteStatus), "written") || strings.TrimSpace(e.WrittenAt) != "" {
			env.WrittenIDs[strings.TrimSpace(e.ID)] = true
		}
	}
	// 1.303: the UDF names Tally itself has used, so a check can say what is on
	// file instead of claiming a field it has never seen.
	env.UDFNames = udfRegistryKnown()
	return env
}

func queueHandler(w http.ResponseWriter, r *http.Request) {
	in := loadPhoneInbox()
	env := queueEnvFromPC(in)
	rows := make([]pcQueueRow, 0, len(in.Entries))
	for _, e := range in.Entries {
		if e.RemovedOnPC {
			continue
		}
		row := queueRowFor(e, env)
		rows = append(rows, row)
		// 1.302: the audit log. The first time this PC shows the owner a
		// voucher's XML, that XML is written down - its hash and its size, so a
		// later copy can be compared byte for byte. The queue is polled, so it
		// is written once per entry per XML, not once per request.
		if strings.TrimSpace(row.XML) != "" {
			auditOnce(auditRec{
				Kind: "shown_in_queue", Entry: row.ID, VchType: row.Type,
				No: e.WrittenVoucher, Party: row.Party, Amount: fmt.Sprintf("%.2f", row.Amount),
				Bytes: len(row.XML), SHA256: auditHash(row.XML),
				WriteOn: false,
				Ledgers: len(e.Lines),
			})
		}
	}
	period := ""
	if env.PeriodFrom != "" && env.PeriodTo != "" {
		period = env.PeriodFrom + " to " + env.PeriodTo
	}
	writeJSON(w, map[string]interface{}{
		"rows": rows, "count": len(rows),
		"company": env.Company, "period": period,
		"company_known":    env.Company != "",
		"ledgers_known":    env.Ledgers != nil,
		"backup_confirmed": env.BackupConfirmed,
		"write_enabled":    false,
		"note":             "Read-only. Nothing here writes to Tally: the write path is not in this build.",
	})
}
