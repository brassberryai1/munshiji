# PENDING.md - the one pending list for Munshiji

## Reported by the owner - do first
- [x] **Remove Aaj ka haal and Agle 30 din cards** (owner, 25 Dec 2026, screenshots) - done in 1.420. Phone home (`src/phone/index.html`): `phTodayHTML` and `phForecastHTML` and their calls removed from both home layouts. PC (`src/ui.html`): `todayCardHTML` / `forecastCardHTML` were already not painted anywhere, so the dead functions were deleted. Go endpoints `today.go` / `forecast.go` stay: the Alerts card (Cash & payments) still reads `today`. Leftover: PC evening-summary click handlers (`eveWa` / `eveNotify`, 1.404) now have no buttons on screen - decide whether to bring the evening summary back somewhere or delete the handlers.
- [ ] **Check 1.420 phone home on a real phone** (both themes: the two cards are gone, Alerts card still shows).
- [x] **Particulars: only "Sales - item" for GST INVOICE vouchers** (owner, 25 Dec 2026) - done in 1.416, PC and phone (`lmPart`). The 1.412 filter only ran when the voucher type said "Sales"/"Purchase"; a type like "GST INVOICE" fell through and showed the packing / labour / dalali ledgers. Now any type with "invoice" is Sales (Purchase if it says purchase), showing only the item names; no item = just "Sales".
- [x] **Charts animated + party ledger monthly graph** (owner, 25 Dec 2026) - done in 1.415, PC and phone. Animation: charts grow when they scroll into view (phone `mjChartsInView`: Cash by month bars, Monthly sales bars, home Money in and out bars, Receivables donut draws; PC inline script: dashboard `.dbar` bars and `.hbar` bars). Before 1.415 the phone donut/bars animated on screen open while still below the fold, so the owner never saw it. Party ledger: new monthly graph above the statement - debtor = Sales vs Received, creditor = Purchase vs Payment (phone `partyMonthChart` in `openLedgerDetail`, by ledger group; PC `pcPartyMonthChart` in `mdShowParty`, by which side has more money). Tap/hover a month for its figures.
- [ ] **Check 1.415 animations and the party graph on a real PC and phone.**
- [x] **TOP: phone home charts do not open on tap like PC** (owner, 25 Dec 2026) - done in 1.413. Every phone home chart now does first tap = figure, second tap on the same month = open it: Tally dashboard Sales Trend / Purchase Trend (`tdChartBind`, opens that month's Sales / Purchase; a weekly bucket opens its month), Atelier home "Money in and out" bars (`.at-bm.at-hit`, opens that month's receipts and payments via new `openMoneyMonth`), Profit trend (1.409). PC already had this (`dtipInit`), so phone only.
- [ ] **Check 1.413 chart taps on a real iPhone and Android phone** (not run in a browser in the build session).
- [x] **Ledger statement: two layouts + Vch No** (25 Dec 2026) - done in 1.411, PC (`src/ui.html` `mdShowParty`) and phone (`openLedgerDetail`). Switch "Debit | Credit" / "Running balance" above the table (key `munimji_ledger_view`). Running = Date, Particulars, Vch Type, Vch No, Debit, Credit, Balance. Both have a Vch No column. Particulars (`lmPart`): Sales/Purchase - item names (3 + "more"), Receipt/Payment - bank ledger, "Cash Receipt" for cash, mode NEFT/RTGS/IMPS/UPI/Cheque (no.) read from the narration only (Tally's bank-allocation transaction type is not synced yet). PDF header now carries GSTIN, address, contact, phone (`lmInfoLines`). Excel export takes whichever layout is shown. 1.412 (owner): Sales/Purchase particulars show only "Sales - item" / "Purchase - item" - packing, labour, freight, GST, round off lines are left out; with no item it is just "Sales" / "Purchase".
- [ ] **Check 1.411 ledger layouts on a real PC and phone** (not seen in a browser in the build session; phone T layout scrolls sideways at 640px).
- [x] **Payment mode from Tally itself** (owner, 25 Dec 2026) - done in 1.417, PC and phone. Go reads each bank line's BANKALLOCATIONS (TRANSACTIONTYPE, TRANSFERMODE, INSTRUMENTNUMBER, INSTRUMENTDATE; `bankLinesOf` in reply.go) into voucher `bank` (`VBank`, main.go). `lmMode` uses it first: NEFT/RTGS/IMPS/UPI, "Cheque <no.>", else Tally's type (e.g. Inter Bank Transfer); narration only as fallback. Cash Receipt / Cash Payment particulars now carry the voucher number ("Cash Receipt No. 12"). Sales/Purchase keep "Sales - item" / "Purchase - item".
- [ ] **Check 1.417 on a live Tally**: confirm TallyPrime sends TRANSFERMODE for e-Fund Transfer (tag name not seen on a live Tally yet; if absent the screen shows "e-Fund Transfer"), and that the phone shows bank + mode after a fresh sync.
- [x] **Charts do not respond to touch** (25 Dec 2026) - done in 1.409. PC (`src/ui.html` `dtipInit`): on a touch screen the first tap on a bar / chart month shows the same tooltip as mouse hover (month, amount, change vs last month and vs same month last year, "Tap again to open"); a second tap on the same month opens it; a tap elsewhere or a scroll hides it. Phone (`src/phone/index.html` `h172lines`): Profit trend tap shows Sales, Purchases, change vs last month and vs same month last year; `.h172hit` now has `cursor:pointer` so iPhone Safari delivers the tap. Phone Monthly sales bars already opened the month on tap (rows with the amount printed).
- [ ] **Check 1.409 on a real touch PC, an iPhone and an Android phone** (could not be run in a browser in the build session).
- [ ] **Phone parity for the PC dashboard features** - partly done in 1.409: phone Profit trend now has the last-year line and a second tap opens that month's Sales (like PC 1.406). Still pending: the phone home has no Cash & Bank month chart at all, so the PC's Cash & Bank last-year tooltip has nothing to sit on there yet; decide whether to add a small Cash & Bank trend on the phone home.

**Every AI (Claude, Codex, Gemini, Copilot, Cursor, Hark) reads this first, at the start of every session.**
Owner's rule: every screen feature or fix goes to **both PC and phone** in the same release (AGENTS.md section 0).
Show the owner the "Next up" items and ask which one to do before changing any code (see `AGENTS.md` section 0).
At the end of a session, update this file in the same push: tick what you finished (with commit + version),
move new work in, and write "Where the last session stopped".

Last updated: 25 Dec 2026, after 1.420. Older handoff issues: #2 to #9.

## Where the last session stopped
After 1.420 (Hark session, 25 Dec 2026, ~23:15 IST). 1.420 released: Aaj ka haal and Agle 30 din cards removed from the phone home (owner's ask), dead PC copies deleted. Release v1.420 carries Munshi-1.420.exe. Then a `chore:` gofmt of the remaining 18 Go files (no app change). Earlier today 1.419: GST due + Cash & payments alerts. CI leak-check line still blocked (token has no Workflows permission). History rewrite paused by the owner.
Next up, in list order: add leak-check to ci.yml (token with Workflows write, or a manual edit), device check of 1.409-1.419 on a real PC and phone (and a fresh sync on live Tally for 1.417), then credit limit sync (needs a live Tally), then the Last Selling Price PC toggle (decide where it lives), then phone Cash & Bank trend. From the Hark list: Bank auto-match (BRS).

## Next up (MunimJi AI feature blueprint)

Stage 1 - no outside cost
- [ ] **Credit limit & overdue warning** - overdue part done in 1.410 (phone, `src/phone/index.html` `partyDueWarn` / `paintPartyWarn`): on party pick in Sales invoice it shows outstanding + oldest bill days (overdue days when Tally sent due dates, else bill age) and turns red when that is over the alert days (30/45/60, default 45, picked in the banner, key `munimji_due_alert_days`). Warn only. Still pending: credit limit (Tally's ledger CreditLimit is not synced to the phone yet - needs a Go sync change), Block Entry mode (needs Admin PIN from Staff roles). PC has no Sales invoice screen (only Purchase Invoice), so there is no PC side for this banner.
- [ ] **Last Selling Price** - phone hint exists (key `munimji_lastrate_hint`); PC toggle in Settings > Invoice Settings pending.
- [x] **1-click WhatsApp reminder** - done in 1.414: on every Sundry Debtors row. PC (`src/ui.html` Outstanding list): every "owes you" party with a balance gets a WhatsApp button (labelled "Overdue - WhatsApp" when a bill is past due, else "WhatsApp"; before 1.414 only overdue parties had it). Phone (`src/phone/index.html`): green WhatsApp button on every row of Debtors (`openAgeing`) and the Chase list (`openChase`), same `waReminder` text as the home Chase List.
- [ ] **Check 1.414 WhatsApp buttons on a real PC and phone** (row tap still opens the party; button tap only opens WhatsApp).
- [x] Privacy blur (eye button) - PC 77ca306, phone 1.404.

Stage 2 - business control
- [ ] **Staff roles + Admin PIN** - not started. Owner / Accountant / Salesman, permissions JSON (canViewPnL, canViewBank, canApproveQueue), 4-6 digit PIN. Same work as "Staff and CA roles" (salesman sees only his parties, CA sees only reports).
- [x] **Inactive party & dead-stock alerts** (owner, 25 Dec 2026) - done in 1.418, PC and phone. Alerts card on the dashboard: Inactive parties (30/45/60 days, key `munimji_alert_party_days`, default 45) and Dead stock (60/90/120 days, key `munimji_alert_stock_days`, default 90). PC (`src/ui.html` `pcAlertsPaint`, in #dashAlerts, reads /api/insights, days to the last voucher in the sync; tap opens "Dead stock & ageing" at that day count via `MD.insDays`). Phone (`phAlertsHTML` on home, reuses `xrInactiveCustomers` / `xrInactiveItems`, days from today; tap opens the Extra Report at that day count).
- [ ] **Check 1.418 alert card on a real PC and phone** (both themes on phone; chip tap must not open the list).

Stage 3 - automation
- [ ] **Order > Challan > Invoice** - only Pending Sales/Purchase Order reports; Quotation and "Convert to Challan / Invoice" pending.
- [ ] **Scheduled auto reminders** - not started. WhatsApp Cloud API / SMTP; 3 days before, on due date, every 7 days overdue; quiet hours 10:00-19:00; stop on receipt.
- [ ] **Salesman check-in / visit remarks** - not started.

## Hark suggestions, by priority (owner said add them, 25 Dec 2026)
High - do first
- [x] **Exe to GitHub Releases** - done f1abd87 (Hark, 25 Dec 2026): release v1.418 carries `Munshi-1.418.exe`; `update.json` `exe_url` points there; exe removed from git, `*.exe` ignored; AGENTS.md section 4 updated. (a) in-app Cloud publish switched to a Release upload - done 75837db (Hark, 25 Dec 2026): `ghPutReleaseAsset` (src/ghrelease.go) creates/finds release `v<version>`, replaces a same-name asset, update.json gets exe_url + size; goes out with the next app release (token in the app needs Contents: write). Still pending: (b) old exes still sit in git history (~400 MB) - removing them needs a history rewrite + force push, only with the owner's yes.
- [ ] **Data-leak check in CI** - script done after 1.418 (Hark, 25 Dec 2026, db799fe): `scripts/leak-check.sh` fails on a GSTIN, PAN, Indian mobile number, or a tracked `hisab-data*.json`, `*settings*.json`, `.env`, service-account json, key/DB/log file or `private/`; made-up values in `scripts/leak-allow.txt`. Run it by hand before each push for now. **Still pending: add it to `.github/workflows/ci.yml`** as the first step (`working-directory: .`, `run: sh scripts/leak-check.sh`) - refused again 25 Dec 2026 (second Hark token, fine-grained: no Workflows write permission). Fix: give the token Workflows: Read and write, or paste the 3 lines by hand on github.com. Not covered: bank A/c numbers.
- [x] **Phone page in the JS check** - done after 1.418 (Hark, 25 Dec 2026, 40db67a): `checkjs_test.go` now runs `node --check` on every inline script of `src/ui.html` and `src/phone/index.html` (src= blocks skipped), plus a failure-path test.
- [ ] **Bank auto-match (BRS)**: bank statement vs Tally receipts/payments; `bankscan.go` already reads statements. (Same as "Bank auto-match" in Older ideas.)

Medium
- [x] **GST due alerts** - done in 1.419, PC and phone: "GST due" row on the Alerts card, next GSTR-1 (11th) and GSTR-3B (20th) for the previous month with days left, red at 3 days or less (`alGstDue`). Monthly-filer dates only (QRMP differs); Tally does not say whether a return is filed, so it is a reminder.
- [ ] **Check 1.419 alert rows on a real PC and phone** (GST due, Cash & payments, the 50k/1L/5L chips).
- [x] **Big payment / low cash alert** - done in 1.419, PC and phone: "Cash & payments" row (`alCash`): Low cash when Tally closing Cash + Bank is under the limit, Big payment when today's Payments reach it; limit 50k / 1L / 5L, key `munimji_alert_low_cash`, default 1L. `src/alerts_drift_test.go` keeps the PC and phone copies identical.
- [ ] **Party statement PDF, one tap + WhatsApp share** (ledger + open bills).
- [x] **`lmPart` drift test** - done 9f334d3 (Hark, 25 Dec 2026): `src/lmpart_drift_test.go` runs lmMode + lmPart from both pages in node on 11 sample rows; fails on drift.

Low - cleanup
- [ ] **Daily 9 pm summary on the phone** (sales, receipts, cash, who to chase tomorrow).
- [x] **Remove duplicates** - done 7c1f489 (Hark, 25 Dec 2026): deleted `src/pages/` (old 1.373 phone page copy, unreferenced) and `src/mock-tally.py` (identical to `src/dummybooks/mock-tally.py`).
- [x] **gofmt** `src/reply.go` and `src/main.go` - done 47275c5 (Hark, 25 Dec 2026), formatting only. The other 18 files listed by `gofmt -l` (dash.go, i18n.go, ledgerrange.go, probe.go, scanbank.go and the rest) done after 1.420 (Hark, 25 Dec 2026), formatting only; `gofmt -l src` is now empty.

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
- [ ] Delete duplicate files in munshiji-1.264-trial: index (2), (3), (4).html, sw (2).js, version (2).json, unreferenced Munshi-1.266.exe, and a stray 1-byte file named after the README text. Tried 25 Dec 2026 (Hark): the token only has access to munshiji, GitHub refused the push (403).
