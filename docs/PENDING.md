# PENDING.md - the one pending list for Munshiji

## Reported by the owner - do first
- [x] **Empty space under the last card on every phone screen** (owner, 26 Dec 2026, screenshots) - done in 1.428, phone only (`src/phone/index.html`, style v1291): `main#view` bottom padding 12px, empty `#foot` hidden. PC has no such gap.
- [ ] **Check 1.428 on a real phone** (both themes; nothing hidden under the bottom bar, + and Theme buttons).
- [x] **Lag: page watchers and timers** (owner, 26 Dec 2026) - done in 1.429, PC and phone (longbox observer), phone only for the chart scan and timers (PC has no such timers).
- [ ] **Check 1.429 on a real PC and phone** (long tables still boxed, charts animate, scan list refreshes).
- [ ] **Shrink intro.webp / icon-512.png** (lossy, needs owner's OK on quality).
- [x] **Remove Aaj ka haal and Agle 30 din cards** (owner, 25 Dec 2026, screenshots) - done in 1.420. Phone home (`src/phone/index.html`): `phTodayHTML` and `phForecastHTML` and their calls removed from both home layouts. PC (`src/ui.html`): `todayCardHTML` / `forecastCardHTML` were already not painted anywhere, so the dead functions were deleted. Go endpoints `today.go` / `forecast.go` stay: the Alerts card (Cash & payments) still reads `today`. Leftover (PC evening-summary handlers without buttons) fixed in 1.425: the buttons are back on the Alerts card.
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
- [x] **Phone parity for the PC dashboard features** - done. 1.409: phone Profit trend got the last-year line and second-tap-opens-Sales. 1.421 (Hark, 25 Dec 2026): phone 1.172 home now has a **Cash & Bank trend** card (`h172CashTrendHTML`, from `atMonths(6)`: received and paid per month, same source as the Atelier home's "Money in and out"), first tap shows the month's figures and change vs last month, second tap opens that month's receipts and payments (`openMonth('money')`). Atelier themes already had the Money in and out card. PC already had the Cash & Bank line (`dtipInit`).
- [ ] **Check 1.421 Cash & Bank trend on a real phone** (1.172 home, i.e. non-Atelier themes; tap twice on a month).

**Every AI (Claude, Codex, Gemini, Copilot, Cursor, Hark) reads this first, at the start of every session.**
Handing work to someone new? `docs/HANDOFF-GUIDE.md` has the eligibility test, the prescribed steps per pending item, and the 4-pass check (demo company `src/dummybooks/mock-tally.py` + `ANSWERS.md`).
Owner's rule: every screen feature or fix goes to **both PC and phone** in the same release (AGENTS.md section 0).
Show the owner the "Next up" items and ask which one to do before changing any code (see `AGENTS.md` section 0).
At the end of a session, update this file in the same push: tick what you finished (with commit + version),
move new work in, and write "Where the last session stopped".

Last updated: 26 Dec 2026, after 1.429. Older handoff issues: #2 to #9.

## Where the last session stopped
After 1.429 (Hark, 26 Dec 2026, ~09:40 IST). 1.428: phone empty space under the last card removed. 1.429 (owner: "lag thik karo"): the long-table helper (PC `src/ui.html` and phone, `longbox` script) no longer re-measures every table/list on every class/style change - it ignores inline style and the chart-animation classes (`data-mjc`, `mjc-*`); phone `mjChartsInView` scan runs once per animation frame instead of per DOM change; phone timers `phModePaint` (2s), `scanPoll` (4s), `ledgerFindTick` (0.7s) skip work while the page is hidden. go vet + both test builds pass; release v1.429 and update.json point at the new exe.
Not done (needs owner's yes): lossy shrink of `intro.webp` (324 KB) and `icon-512.png` (278 KB) - lossless optipng saved only 13 KB; the page itself is 1.16 MB (~410 KB gzipped).
BRS card G (6a6a743, Munimji build) is in both pages, not yet on a screen; its own '1.428 release' line now means the next free version.
Next up, in list order: check 1.428 + 1.429 on a real phone and PC (no blank gap; long tables still get their own scroll box; charts still animate; scan list still refreshes), add leak-check to ci.yml (owner is doing that file), device check of 1.409-1.427, credit limit sync, GSTR-2B CDNRA.

## Next up (MunimJi AI feature blueprint)

Stage 1 - no outside cost
- [ ] **Credit limit & overdue warning** - overdue part done in 1.410 (phone, `src/phone/index.html` `partyDueWarn` / `paintPartyWarn`): on party pick in Sales invoice it shows outstanding + oldest bill days (overdue days when Tally sent due dates, else bill age) and turns red when that is over the alert days (30/45/60, default 45, picked in the banner, key `munimji_due_alert_days`). Warn only. Still pending: credit limit (Tally's ledger CreditLimit is not synced to the phone yet - needs a Go sync change), Block Entry mode (needs Admin PIN from Staff roles). PC has no Sales invoice screen (only Purchase Invoice), so there is no PC side for this banner.
- [x] **Last Selling Price** - phone hint (1.404) + on/off switch in 1.422 (Hark, 25 Dec 2026): "Show last rate to this party" checkbox on the phone Sales bill (`ivLastRate`), saved in key `munimji_lastrate_hint`; turning it off clears the hints at once. No PC side: the PC has no Sales invoice screen.
- [ ] **Check 1.422 last-rate switch on a real phone** (off, reopen the bill: stays off).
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
- [ ] **Data-leak check in CI** - script done after 1.418 (Hark, 25 Dec 2026, db799fe): `scripts/leak-check.sh` fails on a GSTIN, PAN, Indian mobile number, or a tracked `hisab-data*.json`, `*settings*.json`, `.env`, service-account json, key/DB/log file or `private/`; made-up values in `scripts/leak-allow.txt`. Run it by hand before each push for now. **Still pending: add it to `.github/workflows/ci.yml`** as the first step (`working-directory: .`, `run: sh scripts/leak-check.sh`) - refused again 25 Dec 2026 (second Hark token, fine-grained: no Workflows write permission) and 26 Dec 2026 ("Resource not accessible by personal access token"). Fix: give the token Workflows: Read and write, or paste the 3 lines by hand on github.com. Not covered: bank A/c numbers.
- [x] **Phone page in the JS check** - done after 1.418 (Hark, 25 Dec 2026, 40db67a): `checkjs_test.go` now runs `node --check` on every inline script of `src/ui.html` and `src/phone/index.html` (src= blocks skipped), plus a failure-path test.
- [ ] **Bank auto-match (BRS)**: bank statement vs Tally receipts/payments; `bankscan.go` already reads statements. (Same as "Bank auto-match" in Older ideas.)

Medium
- [x] **GST due alerts** - done in 1.419, PC and phone: "GST due" row on the Alerts card, next GSTR-1 (11th) and GSTR-3B (20th) for the previous month with days left, red at 3 days or less (`alGstDue`). Monthly-filer dates only (QRMP differs); Tally does not say whether a return is filed, so it is a reminder.
- [ ] **Check 1.419 alert rows on a real PC and phone** (GST due, Cash & payments, the 50k/1L/5L chips).
- [x] **Big payment / low cash alert** - done in 1.419, PC and phone: "Cash & payments" row (`alCash`): Low cash when Tally closing Cash + Bank is under the limit, Big payment when today's Payments reach it; limit 50k / 1L / 5L, key `munimji_alert_low_cash`, default 1L. `src/alerts_drift_test.go` keeps the PC and phone copies identical.
- [x] **Party statement PDF, one tap + WhatsApp share** (ledger + open bills) - done in 1.426 (HANDOFF-GUIDE card H): PC and phone. `stmtModel` (the bills, the total, the text; no DOM, so `src/stmt_drift_test.go` runs both copies in node), `stmtPages` (A4 portrait pages: header, open bills, ledger, UPI QR, page numbers; long lists break to a new page with the table head repeated), `stmtWaText` and `stmtShare` (share sheet with the PDF attached, else the PDF is saved and wa.me opens with the text). Phone: "Statement PDF" button on the party screen (`openOutstandingParty`) and on the ledger screen (`openLedgerDetail`). PC: `#outStmtPdf` now uses the same shared code (its own ledger stays the separate "Open party ledger" PDF). `phLedgerParts` holds the ledger arithmetic that used to sit inside `openLedgerDetail`, so the screen and the statement cannot drift. Checked on the demo company (mock-tally `MOCK_BILLS=1`): Debtor One, Tally's 3 open bills, 84,000.00, oldest 86 days - same as ANSWERS.md; 520 bills made a 15-page PDF. Not checked: a real Android/iPhone share sheet, and a party with no voucher at all on a screen (the node test covers that case).
- [x] **`lmPart` drift test** - done 9f334d3 (Hark, 25 Dec 2026): `src/lmpart_drift_test.go` runs lmMode + lmPart from both pages in node on 11 sample rows; fails on drift.

Low - cleanup
- [ ] **Daily 9 pm summary on the phone** (sales, receipts, cash, who to chase tomorrow).
- [x] **Remove duplicates** - done 7c1f489 (Hark, 25 Dec 2026): deleted `src/pages/` (old 1.373 phone page copy, unreferenced) and `src/mock-tally.py` (identical to `src/dummybooks/mock-tally.py`).
- [x] **gofmt** `src/reply.go` and `src/main.go` - done 47275c5 (Hark, 25 Dec 2026), formatting only. The other 18 files listed by `gofmt -l` (dash.go, i18n.go, ledgerrange.go, probe.go, scanbank.go and the rest) done after 1.420 (Hark, 25 Dec 2026), formatting only; `gofmt -l src` is now empty.

## Card I from the handoff guide (26 Dec 2026)
- [x] **MSME 45-day payment alert (Sec 43B(h))** - done in 1.427, PC and phone: Alerts row "MSME 45-day payment". Only suppliers he marks as MSME are counted (key `munimji_msme_parties`, set by tapping a supplier chip on the row itself); a bill at 45+ days is "past", 30-44 days is "nearing", a bill with no date is named as not counted. Tally sends no MSME flag, so nothing is assumed - the row says what it counted.
- [x] **Interest on overdue bills** - done in 1.427, PC and phone: rate chips 0/12/18/24% a year (key `munimji_interest_rate`), due date from Tally's own `due_date` when it sent one, else bill date + credit days (key `munimji_credit_days`, default 0 = not worked out). Interest is shown only and added to no total; a bill with neither due date nor credit days is named as not counted.
- [x] **Stock reorder level** - done in 1.427, PC and phone: per-item level set from the row (key `munimji_reorder_levels`); an item at or below its level is listed with its quantity, and a quantity the app cannot read as a number is named as not counted. Tally sends no ReorderLevel.
- [x] Shared pure functions `alMsme` / `alInterest` / `alReorder` (+ text builders, `alQtyNum`, `alDayNum`, `alBillsOf`), identical on both pages, tested by `src/alerts_new_drift_test.go` (happy, nothing-set, no-date, unreadable qty, future due date, month lengths).
- [x] Demo fixtures: `mock-tally.py` now sends Creditor One's 2,21,000.00 as two bills (PUR-70 01-Oct-26 = 86 days, PUR-77 15-Nov-26 = 41 days) so the MSME row has a real 45+ day bill; the expected answers for all three rows are in `src/dummybooks/ANSWERS.md` before the run.
- [x] **Demo company check in the browser (headless Chrome, 26 Dec 2026)** - with Creditor One marked MSME, 18% + 30 credit days and levels 150/50 the three rows read exactly what ANSWERS.md says: MSME "1 bill at 45+ days, 1,00,000.00: Creditor One PUR-70 (86d); 1 reaching 45 days in 15 days"; interest "2 bills late, interest 3,418.03 at 18% a year: PUR-70 (56d late, 2,761.64), PUR-77 (11d late, 656.38)"; reorder "2 items at or below the level (37,000.00 on the shelf)". Same on the PC dashboard and the phone home; no console errors; the dashboard's own totals (receivables 1,00,000.00, payables 2,41,000.00) are unchanged.
- [ ] **Check 1.427 on a real PC and phone** (the browser check above was headless Chrome at 360px and 1366px, not his devices).
- [x] **1.427 exe on GitHub Releases** - done 26 Dec 2026: release v1.427 carries `Munshi-1.427.exe` (sha256 9fd4651e2606b5599a69fdc230ec9109bf2ab362045d72a9437dc56f2056a8ed, 14,766,080 bytes); `update.json` points at it and the exe was downloaded again from its URL with a matching size and sha256.

## Card G from the handoff guide (26 Dec 2026) - bank auto-match (BRS)
- [x] **Shared matcher `brsRows` / `brsVouchers` / `brsMatch` / `brsText`** - added to both pages identically (not yet wired to a screen): amount equal, date within 3 days, cheque/UTR first; statuses matched / amount differs / not in Tally / not in bank, plus "could not read" for a line with no amount or no readable date. Two lines with the same amount on the same date are matched to the nearest and marked "check by hand", never silently. Nothing is written to Tally and no total is touched.
- [x] `src/brs_drift_test.go` - both copies in node: cheque match, UTR match, amount+same-date match, a second identical line with no voucher, a line with an unreadable date, a voucher with no cheque/UTR, an empty statement, and the four date/reference formats.
- [x] Demo statement `src/dummybooks/statement-sample-traders.csv` (five real demo-bank lines + one bank-charges line) with its expected answer written into `ANSWERS.md` first.
- [x] **PC card on the bank-scan screen** - `#brsCard` under `#scanTable` on the Sync Process page. It wraps `window.paintScan`, so every statement the existing reader (`bankscan.go`) reads gets matched as soon as it is read: one row per statement line with date, narration, amount, status and the reason ("same date", "cheque/UTR ...", "amount differs by ...", "no voucher in this bank book for this amount within 3 days", "no statement line for this voucher"), plus a second table "In Tally but not in the statement". Header line: "5 matched, 1 in the statement only, 0 in Tally only". A CSV download and nothing else: no total on the page changes and nothing is written to Tally.
- [x] **Phone screen** - Reports & Books > Outstanding & Receivables > **Bank match (BRS)** (`openBrs`). It reads the small file `brs-last.json` that the PC writes next to `hisab-data.json` (`POST /api/scan/last`, 0600, read back through `GET /api/phone/brs` behind the same pair-code gate as `/api/phone/data`). `hisab-data.json` and everything else the phone syncs keep exactly the shape they had.
  - **What the phone can do**: show the last statement the PC matched - bank name, when it was matched, the counts, every statement line with its status and reason, and the vouchers in Tally with no statement line. It says plainly that it is read-only and that nothing was written to Tally.
  - **What it cannot do**: read a PDF/CSV itself, match, or refresh - matching happens only on the PC, and the phone shows the last one. If the file is missing or unreadable it says "no statement matched yet on the PC" (or that it could not read it) instead of guessing. There is no history: only the last match, overwritten each time. If the book changes after a match, the phone keeps showing the older match with its own "matched on" timestamp.
- [x] **1.430 release** - version bumped in all six places, Windows exe on release v1.430 (sha256 4cee88a9171d69fe17fb3c4f32768aab67dc4d67541409b855af2b1584a67da9, 14798848 bytes), `update.json` and `version.json` set. Note: 1.429 was already published by another session for the "smoother screens" change before this card's screens landed, so this card went out as 1.430 (a superset - it contains the smoother screens too). v1.429 stays as its own tag.
- [ ] **Check the BRS card against two real bank statements** (an SBI and an HDFC CSV or PDF) - only the demo statement `src/dummybooks/statement-sample-traders.csv` has been run here; the two real CSVs the handoff guide names were not available in this session.
- [ ] **Run the BRS match against a real Tally company** - pass 4 of the four passes was not possible here (no live Tally); everything was checked against `src/dummybooks/mock-tally.py`.

## Hark app review, 25 Dec 2026 (owner said add to the list)
Gaps found by reading the code after 1.421. "(same as ...)" means it is already listed above; do it from there.

High - money and control
- [x] **GSTR-2B vs purchase book match** - done in 1.423 (Hark, 25 Dec 2026), PC and phone. PC: new "GSTR-2B vs purchase book" card under the GSTR-1 card (`#g2bCard`); phone: Reports > Tax & GST Reports > "GSTR-2B vs Purchases" (`openG2B`). The 2B JSON is read in the browser (never uploaded); purchases come from the synced vouchers, GSTIN from `party_place` when Tally sent it. Match: supplier bill no. (purchase voucher's Reference field, else voucher no., normalised) + GSTIN; then last number of the bill no. + total within Rs 1 (year written differently); then GSTIN + date + total ("bill no. differs"). Rows: matches / total differs / GST differs / bill no. differs / in 2B not in books (ITC not booked) / in books not in 2B (ITC at risk; only purchases dated in the 2B month). Shows ITC at risk and ITC not booked totals, itcavl=N flagged; CSV download. Shared JS (`g2bRead`, `g2bMatch`, ...) is identical on both pages, `src/g2b_drift_test.go` runs both in node. Not covered yet: CDNR (credit/debit notes) and B2BA (amendments).
- [ ] **Check 1.423 GSTR-2B match with a real 2B JSON from the portal** on PC and phone (field names `rtnprd`, `docdata.b2b[].inv[]` with `inum`/`dt`/`val`/`cgst`/`sgst`/`igst`/`cess`/`itcavl` are from the portal's documented format; confirm on a real download, and that purchases carry the supplier bill no. in Reference).
- [x] **GSTR-2B: credit/debit notes (CDNR) and amendments (B2BA)** - done in 1.424 (Hark, 26 Dec 2026), PC and phone, same shared JS. `g2bRead` now takes a file with B2B, CDNR or B2BA. B2BA: matched by the new bill no., else by the original `oinum` (row says the books still carry the original no.). CDNR: supplier credit note (typ C) is matched to your Debit Note / Purchase Return voucher, supplier debit note (typ D) to a Debit Note, Credit Note or Purchase; credit note in 2B not in books adds to the new "ITC to reverse" total; a Debit Note / Purchase Return in the books for the month with no credit note in 2B is listed (no ITC-at-risk amount). Sales-side credit notes (type with "Sales") are never used. Row shows the document kind (`g2bDocLabel`); CSV has a new "document" column. New helpers `g2bNoteKind`, `g2bDocLabel`, `g2bFind` (the 1.423 matching, pulled out); `src/g2b_drift_test.go` `TestG2BNotesAndAmendments` runs both copies. B2B results are unchanged (1.423 test still passes as is).
- [ ] **Check 1.424 with a real 2B JSON that has CDNR / B2BA** (field names `nt[]` with `ntnum`/`typ`/`dt`/`val`, `b2ba inv[]` with `oinum`/`oidt`/`inum` are from the portal's documented format; confirm on a real download, and that Debit Note vouchers carry the supplier's credit note no. in Reference).
- [ ] **GSTR-2B: amended credit/debit notes (CDNRA)** - not compared yet; the notes line says how many are in the file.
- [ ] **1.424 / 1.425 exe on GitHub Releases** (publish 1.425, the newest) - not done: the Hark session (26 Dec 2026) could not reach uploads.github.com, so no release v1.424 and `update.json` still points to 1.423. The phone page (GitHub Pages) has 1.424. Next person with a normal git/gh setup: build the read-only exe (AGENTS.md section 4), create release v1.424 on the 1.424 commit, upload `Munshi-1.424.exe`, then set `update.json` version/exe_url/sha256/size/notes.
- [ ] **Credit limit from Tally + Block Entry** (same as Stage 1 "Credit limit & overdue warning").
- [ ] **Bank auto-match (BRS)** (same as Hark High list).
- [ ] **Staff roles + Admin PIN** (same as Stage 2).
- [ ] **Scheduled payment reminders** (same as Stage 3 "Scheduled auto reminders").

Medium
- [ ] **MSME 45-day payment alert (Sec 43B(h))** - Alerts row for supplier (MSME) bills near or past 45 days; needs a way to mark a creditor as MSME (Tally's MSME details on the ledger, else a local flag).
- [ ] **Interest on overdue bills** - rate per year (setting), interest per late bill from due date (or bill date + credit days); show on the party screen and in the statement PDF.
- [ ] **Stock reorder level + stock-out alert** - no reorder code yet. Read Tally's ReorderLevel on stock items if sent, else a local level per item; Alerts row for items at/below it.
- [ ] **Quotation > Challan > Invoice** (same as Stage 3 "Order > Challan > Invoice").
- [ ] **Party statement PDF in one tap + WhatsApp** (same as Hark Medium list).
- [ ] **9 pm daily summary on the phone, also when the PC app is closed** (same as Hark Low list / Older ideas).

Later
- [ ] Cost centre P&L, godown-wise stock, batch/expiry (same as Older ideas).
- [ ] Budget vs actual for expenses and sales targets (same as Older ideas).
- [ ] Edit log - which voucher changed, when, by whom (same as Older ideas).
- [ ] Party portal link with UPI Pay button (same as "Needs a decision"; must be hosted privately, never GitHub Pages).
- [ ] Cash Flow and Ratio Analysis reports on PC, matching the phone (same as Older ideas).

Quick wins
- [x] **Last Selling Price on/off switch** - done in 1.422, on the phone Sales bill itself (see Stage 1).
- [x] **Evening summary back as a button on the Alerts card** - done in 1.425 (Hark, 26 Dec 2026). PC (`pcAlertsPaint`): "Evening summary" row with "Send on WhatsApp" (`#eveWa`) and "Remind me at 9 pm" (`#eveNotify`, 9 pm notification while the PC app is open), so the 1.404 handlers have buttons again. Phone (`phAlertsHTML`): same row with "Send on WhatsApp" (`data-phaleve`). No 9 pm reminder on the phone: a closed web page runs no code (that is the separate "9 pm summary when the PC app is closed" item). Text from the new shared `eveText(today, forecast)`, identical on both pages (`src/eve_drift_test.go`); PC `eveSummaryText` now calls it.
- [ ] **Check 1.425 Evening summary row on a real PC and phone** (WhatsApp opens with the text; PC reminder toggles; on the phone check whether "Due tomorrow" shows, i.e. that the phone sync carries `forecast`).
- [ ] **CI leak-check line** (same as Hark High list; needs token with Workflows write).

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
- [ ] GSTR-3B summary (GSTR-2B vs books match done in 1.423)
- [ ] Cash Flow and Ratio Analysis reports on PC
- [ ] Cost centre P&L, godown-wise stock, batch/expiry, reorder level
- [ ] Interest on overdue bills, budget vs actual
- [ ] Edit log (which voucher changed when)
- [ ] Delete duplicate files in munshiji-1.264-trial: index (2), (3), (4).html, sw (2).js, version (2).json, unreferenced Munshi-1.266.exe, and a stray 1-byte file named after the README text. Tried 25 Dec 2026 (Hark): the token only has access to munshiji, GitHub refused the push (403).
