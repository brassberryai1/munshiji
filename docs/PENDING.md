# PENDING.md - the one pending list for Munshiji

## Reported by the owner - do first
- [x] **Charts do not respond to touch** (25 Dec 2026) - done in 1.409. PC (`src/ui.html` `dtipInit`): on a touch screen the first tap on a bar / chart month shows the same tooltip as mouse hover (month, amount, change vs last month and vs same month last year, "Tap again to open"); a second tap on the same month opens it; a tap elsewhere or a scroll hides it. Phone (`src/phone/index.html` `h172lines`): Profit trend tap shows Sales, Purchases, change vs last month and vs same month last year; `.h172hit` now has `cursor:pointer` so iPhone Safari delivers the tap. Phone Monthly sales bars already opened the month on tap (rows with the amount printed).
- [ ] **Check 1.409 on a real touch PC, an iPhone and an Android phone** (could not be run in a browser in the build session).
- [ ] **Phone parity for the PC dashboard features** - partly done in 1.409: phone Profit trend now has the last-year line and a second tap opens that month's Sales (like PC 1.406). Still pending: the phone home has no Cash & Bank month chart at all, so the PC's Cash & Bank last-year tooltip has nothing to sit on there yet; decide whether to add a small Cash & Bank trend on the phone home.

**Every AI (Claude, Codex, Gemini, Copilot, Cursor, Hark) reads this first, at the start of every session.**
Owner's rule: every screen feature or fix goes to **both PC and phone** in the same release (AGENTS.md section 0).
Show the owner the "Next up" items and ask which one to do before changing any code (see `AGENTS.md` section 0).
At the end of a session, update this file in the same push: tick what you finished (with commit + version),
move new work in, and write "Where the last session stopped".

Last updated: 25 Dec 2026, after 1.410. Older handoff issues: #2 to #9.

## Where the last session stopped
After 1.410 (Hark session, 25 Dec 2026). Done: overdue warning on party pick in the phone Sales invoice (see Stage 1 below), released
as 1.410 with a read-only exe. Nothing half-written was committed. Next up: check 1.409 touch + 1.410 banner on a real phone, then
the credit limit part (sync CreditLimit from Tally) or the Last Selling Price toggle.

## Next up (MunimJi AI feature blueprint)

Stage 1 - no outside cost
- [ ] **Credit limit & overdue warning** - overdue part done in 1.410 (phone, `src/phone/index.html` `partyDueWarn` / `paintPartyWarn`): on party pick in Sales invoice it shows outstanding + oldest bill days (overdue days when Tally sent due dates, else bill age) and turns red when that is over the alert days (30/45/60, default 45, picked in the banner, key `munimji_due_alert_days`). Warn only. Still pending: credit limit (Tally's ledger CreditLimit is not synced to the phone yet - needs a Go sync change), Block Entry mode (needs Admin PIN from Staff roles). PC has no Sales invoice screen (only Purchase Invoice), so there is no PC side for this banner.
- [ ] **Last Selling Price** - phone hint exists (key `munimji_lastrate_hint`); PC toggle in Settings > Invoice Settings pending.
- [ ] **1-click WhatsApp reminder** - exists since 1.402; check it is on every Sundry Debtors row.
- [x] Privacy blur (eye button) - PC 77ca306, phone 1.404.

Stage 2 - business control
- [ ] **Staff roles + Admin PIN** - not started. Owner / Accountant / Salesman, permissions JSON (canViewPnL, canViewBank, canApproveQueue), 4-6 digit PIN. Same work as "Staff and CA roles" (salesman sees only his parties, CA sees only reports).
- [ ] **Inactive party & dead-stock alerts** - reports exist (phone Extra Reports 1.394, PC "Dead stock & ageing"); dashboard alert card and day settings (30/45/60, 60/90/120) pending.

Stage 3 - automation
- [ ] **Order > Challan > Invoice** - only Pending Sales/Purchase Order reports; Quotation and "Convert to Challan / Invoice" pending.
- [ ] **Scheduled auto reminders** - not started. WhatsApp Cloud API / SMTP; 3 days before, on due date, every 7 days overdue; quiet hours 10:00-19:00; stop on receipt.
- [ ] **Salesman check-in / visit remarks** - not started.

## Needs a decision from the owner
- [ ] **Party portal link** - one link per customer with ledger, open bills and a Pay button. Decide hosting (Firebase, already in `fbcloud.go`?) and privacy: this repo is public, so per-party data must stay in the owner's cloud, never on GitHub Pages.
- [ ] **Menu Studio redesign** (#4) - design file `munimji_menu_studio_architecture_preview.html` is not in the repo; ask for it first.
- [ ] **Write vouchers to Tally from the Confirm Queue** - needs the write build; big and risky, plan separately.

## Smaller follow-ups
- [ ] Previous-year data read from Tally itself (today `sales_monthly_prev` only uses vouchers already in the sync), then the same comparison for Cash & Bank and Profit trend.
- [ ] Check 1.407 / 1.408 on a real PC and phone.
- [ ] Check whether Tally sends LEDGERMOBILE / LEDGERPHONE / LEDGERCONTACT / EMAIL for the party header (#5).

## Older ideas (from #2 and #3, not re-checked against the code - confirm before starting)
- [ ] Statement PDF / one-tap reminder on the phone; full ledger inside the statement PDF
- [ ] 9 pm summary when the PC app is closed, or on the phone
- [ ] Alerts: big payment, low cash, stock out, GST due
- [ ] Ask in Hindi (voice or typing) for reports
- [ ] Purchase bill photo to entry
- [ ] Bank auto-match (BRS)
- [ ] GSTR-3B summary and GSTR-2B vs books match
- [ ] Cash Flow and Ratio Analysis reports on PC
- [ ] Cost centre P&L, godown-wise stock, batch/expiry, reorder level
- [ ] Interest on overdue bills, budget vs actual
- [ ] Edit log (which voucher changed when)
- [ ] Delete duplicate files in munshiji-1.264-trial: index (2), (3), (4).html, sw (2).js, version (2).json
