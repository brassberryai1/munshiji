# PENDING.md - the one pending list for Munshiji

## Reported by the owner - do first
- [ ] **Charts do not respond to touch** (25 Dec 2026): tapping a bar / candle / chart point on mobile shows nothing. Phone page charts and the PC dashboard on a touch screen should show the same tooltip as mouse hover (month, amount, change vs last month and vs same month last year) on tap, and open the month on a second tap. Check `src/phone/index.html` (barsHTML, h172lines, Profit trend) and `src/ui.html` (hoverCols, #dtip: hover-only today).
- [ ] **Phone parity for the PC dashboard features**: last-year comparison on Cash & Bank and Profit trend on the phone (1.408 added it only to Monthly sales), and Profit trend month tap opening that month's Sales like the PC (1.406).

**Every AI (Claude, Codex, Gemini, Copilot, Cursor, Hark) reads this first, at the start of every session.**
Owner's rule: every screen feature or fix goes to **both PC and phone** in the same release (AGENTS.md section 0).
Show the owner the "Next up" items and ask which one to do before changing any code (see `AGENTS.md` section 0).
At the end of a session, update this file in the same push: tick what you finished (with commit + version),
move new work in, and write "Where the last session stopped".

Last updated: 25 Dec 2026, after 1.408 (8b7730a). Older handoff issues: #2, #3, #4, #5, #6, #7, #8.

## Where the last session stopped
After 1.408. Done that session: previous-year sales feed (`sales_monthly_prev`, 1.407) and the
last-year line on the phone's Monthly sales (1.408). Nothing half-written was committed.

## Next up (MunimJi AI feature blueprint)

Stage 1 - no outside cost
- [ ] **Credit limit & overdue warning** - not started. On party pick in New Sales Invoice: outstanding + oldest due days; red banner when closing > credit limit or oldest due > 45 days. Settings: alert days 30/45/60, mode Warn Only / Block Entry (Admin PIN).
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
