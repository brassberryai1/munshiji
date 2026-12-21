
## 1.203 (in progress, no exe yet)
Done in source, `go build` OK, NOT shipped:
- bill-wise drill-down (mdShowOutParty): his header "Balance to be received against bill"
  (creditor side "Balance to be paid against bill" - parent approved the mirror), Amount =
  invoice amount from the bill's voucher, balance Nil/partly/full, City + Broker with source
  tags, days, reconciliation line. Screenshot /downloads/shots179/203-billwise.png.
- Go buildOutstanding keeps zero-amount bills (zeroBills map) so a settled bill can read Nil.
- ui.html tallyRows keeps 0-amount bills.
- partyinfo.go: party-info.json in privateDir, /api/party/info GET/POST, PartyPlace gains
  City/Pincode/StateCode/Broker/Src, mergedPartyPlace() merges Tally ledger master + typed.
- diag.go: ADDRESS leaf join (all address lines, not last only).
- billPanel: BILLED TO block from Tally master + typed overrides + source tags + "not in Tally"
  + inline "Party details" editor (wireBillParty, saves once per party).
- dark theme: .billpanel forced white paper/dark ink in every mode; .fmtpick readable.
- two-tone CSS for preview (band, two box shades, tinted item header, total band) - NOT yet
  reviewed on screen; print page (invoice_spice.go spiceInvoiceHTMLFor) not mirrored yet.
- phone/index.html: h172money no longer prints "Cr" for a negative (was reading as crore);
  ledger detail opening now Tally's own (D.cash_bank_open_close -> led.opening), never worked
  back; mismatch guard hides the running balance and prints all four figures with sources.

Open / next:
1. Verify bank detail on fixture MOCK_KOTAK3=1 (opening 600051.58 Dr, Dr 4744980.36,
   Cr 3610426.00, closing 1734605.94) - phonecheck.js needs D exposed (D is module-scoped;
   use the rendered HTML instead).
2. Two decimals everywhere: shared formatters ui.html inr() and phone inr(); exceptions:
   counts, quantities, rates, percentages. Parent's rule, whole app.
3. City column: show city only, never fall back to address.
4. Sales page's own 5-column bill list needs City/Broker/Days too.
5. Popup must overlay the list, not reflow it (party names wrapping into slivers).
6. Header width: "Balance to be received against bill" must sit on two clean lines; DAYS visible.
7. Bank monthly report (one row per month, opening/dr/cr/closing, total row, must chain).
8. False "New version v2.0" banner - find what it compares; clear after update.
9. Two-tone invoice + print-page parity (both formats), then screenshots.

## 1.203 progress (2:24pm)
PROVEN on fixture:
- Bank opening = Tally's own; guard opening+Dr-Cr=closing; running balance ends on closing
  (Kotak: 6,00,051.58 Dr / 47,44,980.36 / 36,10,426.00 / 17,34,605.94 Dr). Shot 203-bank.png.
- Monthly report: 3-month chain Apr->May->Jun carries, total row agrees (18,04,606.84).
- Phone two decimals (inr rewritten), no "Cr" as minus, minus sign for negatives. Shot 203-phone-dash.png.
- Update banner: equality -> "newer" comparison + must be this app's page (title marker);
  BUILD bumped to 1.203 in phone/index.html. Logic checked, live 3-way proof pending publish.
STILL OPEN:
- bill-wise layout: header 2 lines, DAYS clipped, popup overlay (CSS added, not re-shot)
- City column city-only (code changed, not re-shot); Sales page 5-col list needs City/Broker/Days
- two-tone invoice in preview + print page parity (invoice_spice.go spiceInvoiceHTMLFor)
- voucher preview dark-mode + party-details screenshots
Fixtures: MOCK_KOTAK3=1 (his Kotak numbers), MOCK_MONTHS=1 (Apr/May/Jun), MOCK_PAID=1+MOCK_BILLS=2
(bill-wise: Nil / partial / unpaid), MOCK_PARTYINFO=1 (ledger master address/state/PIN/GSTIN).
Scripts: /tmp/bank203.js, /tmp/phoneshot2.js, /tmp/shots203.js, /tmp/verify_billwise203.js.
Phone pairing: /phone -> type code from /api/phone/info into the input -> click Connect.

## 1.203 SHIPPED 2:51pm
exe /downloads/Munshi-1.203.exe 12,374,528 bytes
sha256 65685b655bb44d34b92edb77586d5ea1e78214606b95478fd849b1d189ca5d02
Drive https://drive.google.com/file/d/1NYun-Z8NVY9S_JUDA-3KImqKEC2-2wQ9/view
round-trip hash matched. AppVersion bumped to 1.203 in build.go (that was the missed step).
Phone zip Munshi-phone-1.203.zip 676,253 bytes sha256 1556cfcb... (phone BUILD marker 1.203).
NOTE: an earlier upload (1kzYUzy...) carries 1.202 in the chip - superseded, do not hand out.

OWED / NEXT (1.204):
1. Guard failing-case screenshot (fixture flag MOCK_BADCLOSE=1 exists; run must be redone - the
   mock patch now sits after LEDGERS = _books()).
2. In-app voucher preview screenshot in dark mode (paper). Harness problem: #detailCard stays
   display:none after opening a bill on the Sales page; openVoucherInner + mdSyncSplit + forcing
   ancestors visible did not reveal it. Find the real container (Day Book screen) instead.
3. Phone->PC automatic pickup (key handshake -> decrypt -> pending inbox), posting side untouched.
4. Sync page rebuild (Arya layout) - new structure, not a restyle.
5. Settings > Phone entries: cards are moved by arrangePhoneEntries() into #pgrpPhone/#pgrpTally;
   groups + headings in place, shot taken. Cards remain declared in the Settings accordion in HTML.

## 1.204 (in progress)
Done + proven:
- paircode.go: pair code from SyncKey (10 chars, no 0/O/1/I), AES-GCM key = SHA256("munimji-phone-inbox|"+code),
  decryptPairBlob, /api/phone/paircode, phoneEntryFromPairMap, pairInboxLoop (30s, only when FBOn).
- fbentries.go fbPullEntries: doc with "blob" -> decrypt -> phoneEntry -> same inbox; wrong code -> logged, not filed.
- ui.html: "Pair your phone" card in #tab-pending group 1 (id pairCloudCode - NOT pairCode, the dashboard
  already owns that id), loadPairCode + 4s retry.
- phone/index.html: pair card at top of openEntries, pairCodeGet/Set, lockEntry (AES-GCM), fbAddEntry
  encrypts when paired and falls back to fbAddEntryPlain when not.
- Tests: paircode_test.go (Node-made envelope opens on PC, wrong code fails, code stable) - go test passes.
NOT proven: live phone -> Firebase -> PC pickup (needs published page + his sign-in).
Next: Sync page rebuild (Arya layout), then the two 1.203 proofs already shot (guard + dark preview, both sent).
