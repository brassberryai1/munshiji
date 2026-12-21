MUNIMJI 1.157

Read this one page. There is no other document to read.

Munimji shows your Tally books on this PC and on your phone.

THIS BUILD ONLY READS FROM TALLY. It does not create vouchers in Tally. Voucher writing is not in this build yet, so there is no switch for it and nothing to turn on. Every figure you see comes from what Tally already has.

Even so, back up this company in Tally before you start, the way you would before any new tool reads your books. It costs a minute and it is the one thing that cannot be undone.

WHAT IS NEW IN 1.157

- The cloud card's "sent ..." line now counts what it actually counts: vouchers, ledger rows, and parties - it used to call the Trial Balance rows "ledgers", which read as "no ledgers" when the Trial Balance was empty while the ledger list was full.
- The update panel now compares versions as numbers, so 1.169 is correctly newer than 1.161 and 1.168.3 is newer than 1.168. Before, only the first two parts were compared, which is how a panel could say there was nothing to install when there was.
- The update feed file is now written by the same step that publishes the phone page, so the two cannot drift apart again.
- The dashboard carries a money-in-and-out strip under the tiles: one pair of bars per month with a figure, the month named under each. A month with no figure is not drawn, and if there is no figure at all the strip says so in words instead of drawing a flat line.
- The update panel now puts its own program on the host when you publish, and writes the version file beside it, so the next update installs itself from that one press.
- The dashboard fits one screen at both 1366x768 and 1920x1080 with no page scroll, and the long note about Tally no longer prints under it.
- The left menu opens one group at a time and closes the other, with a slow slide rather than a snap, so the menu never grows long.
- Every book screen fills the page: the list takes the whole width until you pick a row, then the bills pane opens beside it. The long note about Tally and your books has moved off the bottom of every screen.
- Every book screen now uses the full width of the page instead of a narrow column down the middle, and the Outstanding ring takes its colour from whichever theme is on.
- Outstanding now opens with a Total Receivables ring: the whole amount in the middle, and Current and Overdue under it. Current is a bill whose due date has not passed, Overdue is one that has. When Tally sends no due date, the ring is one piece and the screen says so instead of splitting the amount by guess.
- Outstanding is laid out as a report page: the party list on the left with a Total row at the top, and the selected party's bills on the right - bill number, date, amount, still open, days. The first party is selected automatically, so the right side is never blank.
- Outstanding now reads Tally's own bill-wise Outstanding report: each party's row carries the bills behind it, with bill number, date and age, and the age columns appear only when those bills add up to the party's closing balance.
- Outstanding now lists one row per party with Tally's own closing balance, only for parties that actually have a balance on that side, and the total at the top is the sum of the rows. The age columns are gone until real bill dates arrive: a party with no bill date used to show its whole balance in the 90+ column, which looked like a real ageing report and was not.
- Closing balances are now asked for in a request that actually contains the balance field. The old request was Tally's built-in "List of Accounts", which returns names only, so on a real Tally the balances came back empty while they looked fine on the test books.
- A ledger whose group does not come back in the bulk answer is now asked for by name, and if Tally still sends no group the app names that ledger on the screen instead of quietly leaving it out.
- Balance Sheet, Profit & Loss and Trial Balance now read your ledgers through their group chain up to Tally's own primary group. Before this, a ledger was only counted if its group was named exactly the way Tally names it, so a book with its own group names showed nothing on those three screens. The sync log now also says which primary group each ledger landed in.
- Phone entries no longer travel through the cloud unless you turn that on. The cloud route carries the party name and amount without a lock, so it is off by default; Phone entries has a "Turn on cloud sending" button and a way to turn it off again. Over your WiFi, or through your own Drive file, nothing changes.
- One row at the top of the phone's home screen, on every theme, that says which copy is being shown. If the page is on an imported file it reads "Sign in to see the live copy" and tapping it signs in with Google; if it is already reading what the PC sends, it reads "Live from your PC" with the time that snapshot was made, and tapping it offers to sign out or forget the copy. Until now a stale imported copy and a live one looked identical on screen.

WHAT IS NEW IN 1.156

- Receivables and Payables are no longer counted only when a party sits directly under "Sundry Debtors" or "Sundry Creditors". On his book the parties sit under their own groups, so the totals came out as a real-looking zero while the Outstanding screen on the PC showed the parties. The count now follows the group chain up, the same way cash and bank are found.
- When stock is missing, the line now says which request came back empty: the Stock Summary report, or the stock list, or both.

WHAT IS NEW IN 1.155

- On the phone, vouchers are now sorted into their screens by what the voucher does - its ledger entries - instead of by the words in its type name. Delivery notes, receipts, payments, freight and journals were being dropped by name, which is why those screens showed nothing. Nothing is dropped now: a voucher whose type is unfamiliar is placed by its lines, and if even that gives no answer it goes to "other" rather than disappearing.
- No screen shows a bare 0 any more. An empty list says which zero it is: "No voucher of this kind came from Tally in this snapshot" or "None in this period, N of this kind are in the snapshot".

WHAT IS NEW IN 1.154

- The publish sends each file compressed, declares the hash of that compressed content, and no longer puts a Content-Encoding header on the upload. That header made Google decompress the file before checking it, which is what produced both "content hash doesn't match content" and "content must be gzipped" in the last two builds.

WHAT IS NEW IN 1.153

- The publish now declares each file's hash the way Google wants it: the SHA-256 of the file's own bytes, with the compressed bytes only as the thing being sent. The previous build declared the hash of the compressed bytes, and Google refused it with "content hash doesn't match content".

WHAT IS NEW IN 1.152

- Publishing the phone page now sends every file compressed, the way Google's Hosting API requires. One small file (version.json) was being sent uncompressed, and that alone made the whole publish fail with "content must be gzipped". If Google refuses anything now, its own message is kept in full instead of being cut at 300 characters.

WHAT IS NEW IN 1.151

- The program now says why it did not start. Every startup step - data folder, settings, the lock on the data folder, the server, the window - is written to startup.log beside the exe as it happens, and a failure puts the same sentence in a Windows message box. Before this, a start-up failure printed to a console that a windowed program does not have, so it looked like nothing happened at all.

WHAT IS NEW IN 1.150

- Publishing the phone page no longer sends Munshi.exe with it. Google's free plan refuses executable files, so every publish since 1.127 failed with a 400 - the button could not work, whatever he did. The upload now carries only the phone page's own files, checked against a fixed list before anything is sent, and if anything unexpected is in the list it stops on this PC and names the file.

WHAT IS NEW IN 1.149

Balance Sheet, Profit & Loss and Trial Balance now follow Tally's own reports (checked against your Spice House (New) screenshots, 1-Apr-26 to 12-Dec-26).

- Debit and credit were the wrong way round for Tally's Trial Balance figures. Tally sends a debit as a minus figure; the app read it as a credit. That is why Capital Account (5,64,987.00 Dr in Tally) showed as Cr, and why Current Assets showed 1,75,37,429.49 Cr - its debit 1,63,52,314.49 and credit 11,85,115.00 added together - instead of 1,51,67,199.49 Dr. Fixed.
- Tally's Trial Balance export carries the main groups (Capital Account, Loans (Liability), Current Liabilities, Fixed Assets, Investments, Current Assets, Sales Accounts, Purchase Accounts, Direct Expenses, Indirect Expenses, Profit & Loss A/c). The app took those groups as ledgers and put them in one list with your parties under "Group not sent by Tally", and Profit & Loss stayed empty. Now they are read as groups and are never mixed with ledgers.
- The three reports now come from those group figures, in Tally's own order (not by size):
  - Trial Balance: each group with its Debit and Credit, and the lines inside it (Duties & Taxes, Sundry Creditors, GST Payable Account ...), Grand Total at the bottom.
  - Profit & Loss A/c: Trading first - Opening Stock, Purchase Accounts, Direct Expenses, Gross Profit c/o against Sales Accounts and Closing Stock - then Gross Profit b/f, Indirect Expenses/Incomes and Nett Profit.
  - Balance Sheet: Liabilities, then Assets. Each group sits on the side its balance belongs to, exactly as Tally does it (in these books Capital Account and Loans (Liability) are debit, so Tally and the app both show them under Assets). Current Assets carries Closing Stock instead of Opening Stock. Profit & Loss A/c shows Opening Balance plus Current Period.
- With your figures the app now gives the same numbers as your Tally: Gross Profit 14,68,530.38, Nett Profit 14,79,430.22, Balance Sheet 1,64,22,137.75 on both sides, Trial Balance 2,69,65,487.30 on both sides. These are in the tests.
- Two more requests go to Tally in a full sync, once each, nothing repeated: the detailed Trial Balance (for the lines inside each group) and Tally's Profit and Loss (only to read Opening Stock and Closing Stock). If either does not answer, the group totals still show and one line at the bottom says what is missing.
- Click any group to see its lines with Debit and Credit; click a ledger line to see its vouchers.
- Nothing else has changed.

WHAT IS NEW IN 1.148

- Brokerage screen: the broker name now comes from the broker field on the voucher itself (VCHSalesmanName from your Salesman TDL). Each sync asks Tally once for just that field on every voucher and puts the name on the matching bill, by date, number and type. Names are remembered on this PC, so a quick sync keeps them.
- The name is also read when Tally sends the field without its name (only its number, 375), which happens when the TDL is not loaded at that moment.
- The sync log has one line: "Broker names: N vouchers carry a broker name in Tally". If it says 0 while Tally's own Broker Report shows names, open Tally with the Salesman TDL loaded and sync again.
- Nothing else has changed.

WHAT IS NEW IN 1.147

- The sync log now always carries a line about the group read, even when the sync stopped before reaching it. Twice today a missing line was read as a missing step; it cannot hide that way again.
- One new line says how many ledgers in the list actually carry a group, and names a few that do not. On his machine 191 of 222 came back with a group, and this line is what settles whether the other 31 are genuinely ungrouped or whether we are losing them.

WHAT IS NEW IN 1.146

- A short Trial Balance export can no longer take the place of the ledger list. On his machine Tally answered the Trial Balance export with 10 rows for a company with 222 ledgers - a summary of the top groups, not the ledgers - and taking that as the book would have shrunk every screen. Now, if the export carries fewer than half the ledgers in the list, the app says so in one line and uses the ledger list's own closing balances instead. The Trial Balance request also asks Tally to explode the report, in case this version will give the ledgers.
- Sales Register and Purchase Register are no longer asked for when the Day Book has already carried the vouchers. On his Tally those two reports answer with nothing (2,928 and 2,936 bytes, no rows), so they cost two requests and two alarming lines every sync for no data. One line now says they were not asked, and why.

WHAT IS NEW IN 1.145

- The broker name now comes through even when Tally sends the field with a suffix. Tally writes some fields as VCHSALESMANNAME.DESC or VMETER.LIST; the app was reading the value but keeping the suffixed name, so it never matched "SalesmanName" and the Brokerage screen said "no broker on this voucher" on every row even though the field had arrived. The suffix is now stripped, so the name is found.
- The GST reconciliation is now clearly B2B only. The B2C summary and HSN summary are not shown in this version, and the card says so in one line, so the screen cannot be read as covering all three.

WHAT IS NEW IN 1.144

- The tab that carried another product's name is now "Ask AI", the wording the blueprint itself uses. The name is gone from the page, from the code behind it and from the busy message that used to name it.

WHAT IS NEW IN 1.143

- A balance with no "Dr" or "Cr" written next to it is now placed by its sign, the way Tally means it: a negative figure is a credit. Before, anything without the word "Cr" was taken as a debit, so a creditor read from Tally's own report could appear on the Balance Sheet as an asset.

WHAT IS NEW IN 1.142

- Names Tally sends with an encoded character in them now come out clean. Tally writes an apostrophe as &#39; and sometimes a control character as &#4;; the app was showing those literally, so a ledger or party called "Ungrouped's A" appeared on the Trial Balance as "Ungrouped&#39;s A&#4;". Both are decoded now, and control characters are dropped.

WHAT IS NEW IN 1.141

- The broker name now comes from the field his own TDL actually fills: VCHSalesmanName, the one typed on the voucher. The register's copy, MSVCHSalesman, is read second. The old list looked for names that appear nowhere in his files, and the one that carries his broker was not in it.
- When Tally sends a field's own system name because the field was never filled, it is no longer taken as a value. His TDL guards against that with $$IsSysName; the app now does the same, so a broker name can no longer print as "VCHSalesmanName".
- Freight is read from TDLFREIGHT, the name in his TDL. The app had been looking for DLFREIGHT.
- Transport and destination on the invoice now come from the voucher's own fields, BasicShippedBy and BasicFinalDestination, which his TDL declares. They were not being read at all.

WHAT IS NEW IN 1.140

- The group list is now asked for the way two working Tally tools ask for it: one collection, type Group, with the field names written plainly - no report, no dollar signs. It also asks for each group's closing balance, which this app had never asked for, and Tally sends it.
- The ledger list gets the same plain collection (Name and Parent) as its first fallback, before the report and before the older request.
- Nothing on the screens changes in this build. The group balances are read and counted in the sync log only, so we find out what his Tally actually sends before any figure is built on them.

WHAT IS NEW IN 1.139

- The group request had a mistake in it, and it is fixed. Tally's own TDL reference says one $ reads a field of the object and two $$ call a function. Our fields were written $$Name and $$_PrimaryGroup, which asks Tally to run a function called Name - and there is no such function. They are now $Name, and the parent condition is the same one two working Tally tools use: if $$IsEqual:$Parent:$$SysName:Primary then "" else $Parent.
- Nothing with a wrong $ or $$ can leave this build now. Every request is checked before it is sent, and a request that would ask Tally for a function that does not exist is stopped, with a line saying which field was wrong.
- The ledger collection no longer asks for _PrimaryGroup. That is a field of a Group, not of a Ledger, and asking a Ledger for something it does not have can empty the whole answer.
- A ledger whose group Tally sent, but which is not in Tally's own group list, is now left unclassified and keeps the group name Tally sent. It is not quietly moved to root. The screen says how many such ledgers there are and names a few of them.
- A group Tally marks as root ("Primary") is still blanked, because that one really is root.
- One line no longer says something the code does not do. Above 500 ledgers the collection's closing balances are set aside and the sync says so; they are not used behind the line's back.

WHAT IS NEW IN 1.138

- Vouchers are now filtered by the period in code as well, not only by Tally. If a register sends a voucher outside the range you picked, it is left out and the sync says how many were left out.

WHAT IS NEW IN 1.137

- Ledger balances are now read from Tally's own Trial Balance report for the period, with a five-minute wait and no retry. A collection that carries closing balances is used only for a small book (under 500 ledgers), because asking a large book for every closing balance can freeze Tally.
- If the Trial Balance report cannot be read, the app says why in one line and falls back exactly as before. No screen shows a zero in place of a figure that was not read.

WHAT IS NEW IN 1.136

- The ledger group is now asked for exactly the way Tally's own Database Loader asks: a small TDL report (TYPE=Data, SVEXPORTFORMAT "XML (Data Interchange)") with a COLLECTION for Ledger carrying Name, the Parent expression `if $$IsEqual:$Parent:$$SysName:Primary then "" else $Parent`, and _PrimaryGroup; the Group collection is read the same way.
- Order of attempts: that report, then the collection request, then ODBC, then the honest no-group view. Each has its own timeout and cannot block a sync.

WHAT IS NEW IN 1.135

- The ledger group is now asked for the way Tally's own Database Loader tool asks for it: the collection request carries Parent and _PrimaryGroup, and the Group collection is read with its parent. When Tally answers that, every report gets its group and the Profit & Loss fills in properly.
- If that request is refused or comes back empty, the app falls back exactly as before: List of Ledgers, then ODBC, then the honest no-group view. Nothing is lost and no screen goes blank.

WHAT IS NEW IN 1.134

- The two Balance Sheet screens now agree. The plain Balance Sheet was netting the ledgers that arrived without a group, which turned 8,000.00 debit and 2,000.00 credit into 6,000.00 of assets and no liability. Those ledgers now sit on their own sides, so both screens read 22,74,250.00 against 22,22,250.00.

WHAT IS NEW IN 1.133

- If Tally sends no ledger group, the reports no longer come up empty. Balance Sheet, Trial Balance, Outstanding, Receipts and Payments now show your ledgers by the side their own balance belongs to, with one line saying the group was not sent.
- No screen says "no balances were read" when the balances were read. Profit & Loss, which cannot be worked out without a group, says exactly that instead of showing a guess.
- The Balance Sheet shows how many ledgers came with a group: "Groups read from Tally: N of M".

WHAT IS NEW IN 1.132

- Sales and Purchases open on Bill wise: one row per bill - bill no, date, party, amount, and how much is still open. Party wise and Month wise are one click away.
- The bill screen now shows only the bill: item lines with bags and weights, then the totals. The ledger-entries table and the raw Tally field table are no longer shown.
- Every amount in the bill totals sits on the right edge of the bill, with the label on the left. Packing and labour charges appear along with CGST, SGST and Round Off, because the lines come from the voucher itself.
- The bag and weight line no longer runs off the edge, so Gross, Less and Net are not clipped and the bill has no sideways scrollbar.
- The phone page's balance sheet puts each ledger on the side its balance belongs to, so a bank overdraft is a liability, not an asset.

WHAT IS NEW IN 1.131

- Every report now reads one ledger list: every ledger Tally sends, with its group and its own closing balance. Before this, a ledger with no vouchers in the month you were looking at disappeared from the Balance Sheet, Profit and Loss and Trial Balance, so a month with few entries emptied them.
- Balance Sheet (Schedule III) puts a bank account with a credit balance where it belongs, under short-term borrowings, instead of adding it to the assets side. That alone was 10,70,000.00 on the test books.
- Outstanding now leads with Tally's own closing balances for the parties, and shows the figure added up from the vouchers beside it with the gap explained, instead of leading with our own sum.
- Words that were doing two jobs now say which figure they are: "Sales bills, incl. GST" on the Dashboard and in the Sales book, "net of GST" on Profit and Loss. No figure changed.
- A month list sits beside the date boxes on the Dashboard, Sales and Bank. Picking a month fills the dates; the dates stay visible so you can always see the range.
- The bank's opening is labelled "Opening (worked back)" when Tally did not send one, and the line under the tiles says what it was worked back from and on which date. That line now sits above the voucher list, where you can see it.
- The Balance Sheet says what Tally actually sent when it cannot place a ledger: the fields that arrived, and what the separate ledger list carried. A ledger that cannot be placed at all goes into a labelled "Unclassified" head on the side its balance falls, so the totals are Tally's own figures and never Rs 0.00 by accident.
- The version numbers are read from the program and the update file. If the update file is older than this copy, the panel says so instead of saying they are the same.
- Nothing on the phone has changed.

WHAT IS NEW IN 1.130

- Every ledger now gets its group from Tally at the point it is read, instead of being guessed later from its name. The sync reads Tally's own ledger list once and takes each ledger's group from it. A ledger that already came with a group keeps it.
- This is the group the Balance Sheet, Receivables, Payables and the bank list all read, so a ledger that arrives with a group lands under its own head instead of in the list at the bottom.
- Where a group still cannot be read, the Balance Sheet now says why on the screen: how many ledgers Tally sent, which fields were in that reply, and what the separate ledger list carried. No guessing and no silent blank page.
- Bank screen: a Closing tile beside the opening and the two range totals. Closing is the opening plus the debits minus the credits for the dates you chose, and it is the same figure the balance column ends on. Where Tally sends its own closing balance for those dates, it is shown beside it and the screen says whether the two agree.
- Bank screen: if Tally sends no opening balance for an account but does send a closing balance, the opening is worked back from it and the tile reads "Opening (worked out)". A dash means Tally sent neither, and the line under the table says so in words.
- The bank and cash tables no longer push the debit, credit and balance columns off the right edge on a narrow window, and the tiles wrap instead of being cut off.
- Nothing on the phone has changed.

WHAT IS NEW IN 1.129

- Closing stock now comes from Tally's own stock reply. TallyPrime sends that report in a different shape from the vouchers, and we were reading the wrong one, which is why the app said Tally did not send stock when it had. It reads the item name, the quantity with its unit, the rate and the amount, and it keeps a negative quantity or a negative value as Tally sent it.
- The ledger list no longer invents ledgers. When Tally's reply carries no closing balances, the app used to accept every row as a ledger, which turned a field label into seven ledgers under seven groups. A row now has to be a ledger: it must carry a balance, or its name must appear in the vouchers, or in Tally's own group list. A real ledger with nothing in the current range still comes through, because its name is in the vouchers.
- Nothing else has changed.

WHAT IS NEW IN 1.128

- A figure Tally did not send is no longer printed as Rs 0. Receivables and Payables show a dash and say "Tally did not send the party balances", the way the stock tile already said "Tally did not send stock". Zero is still shown as zero when Tally really says zero.
- Nothing else has changed.

WHAT IS NEW IN 1.127

- Pressing "Publish the phone page" now also puts this program itself, and a small version file, on your own web address. That means from the next build onward the link you are sent is the program itself: you tap it, it downloads, you run it. No zip, no unzipping, no folder to find.
- The address of the program is your own page address followed by /Munshi.exe, and the version file sits at /version.json.
- Nothing else has changed.

WHAT IS NEW IN 1.126

- The version is written once, not twice: the corner now reads 1.126, not "1.126 · 1.126".
- The Updates panel no longer says "This is the newest version" when it cannot know that. It says what the update file actually holds, and says plainly that new builds arrive as a zip link and that this panel does not install them by itself.
- Nothing else has changed.

WHAT IS NEW IN 1.125

- The Bank screen finds a bank even when Tally sends no group for that ledger. A ledger counts as a bank when Tally's group chain reaches Bank Accounts, when the ledger's own name is a bank's name, or when you mark it yourself. Charges, fees, interest and guarantee ledgers are never taken as banks just because the word appears in their name.
- When Tally sends no group for a ledger, the ledger's own name is also looked up in the group list, because a name like "Kotak Mahindra Bank" is often a group with ledgers under it.
- New on the Bank screen: "Which ledgers are banks". It lists every ledger in the sync with a tick, and a tick is remembered on this PC, so it survives the next sync and the next build. Untick one that was picked wrongly.
- The empty Bank screen keeps its list of near-miss ledgers and now carries a "Mark as bank" button beside each of them.
- Nothing on the phone has changed.

WHAT IS NEW IN 1.124

- The sync now reads the books from the company's own start, not from this financial year. On his company that means from April 2023. A three-year read cannot come in one go, so each sync first brings the recent days and then goes further back into the old books; the next sync carries on from where that one stopped. Nothing already read is asked for again.
- Sales and Purchases get a year row: All years, then each year that is actually in the books. Picking a year re-figures the screen from that year's vouchers only. Years with nothing in them are not offered, so a year can never open empty.
- Sales now lists its bills. Each row is the party, the bill number and the date, and tapping it opens the whole bill: party, number, date, amount, the items with quantity, the ledger lines, and the bill's own fields - HSN, GST%, nett and gross weight, less, bags, rate per kg, CGST, SGST and the invoice total - exactly as Tally sent them.
- Nothing on the PC screens has changed yet; the same year row is the next piece of work there.

WHAT IS NEW IN 1.123

- The "REAL TALLY DATA" banner and the long read-only footer no longer follow you onto every screen. They stay on Home and on Profile, where they say what they need to say. On reports, ledgers, vouchers and settings the line under the app name - company, last sync, books recorded up to - carries it, and the screen is left to the figures.
- The cloud copy now records how much of the books it carries: the number of vouchers, the number of ledgers, the size and the number of parts. If a send ever leaves the books behind, the card says so in one line instead of leaving it to be guessed.
- Nothing on the PC screens has changed.

WHAT IS NEW IN 1.122

- Bigger books can now go to the phone from anywhere. The snapshot used to go up as one document, and one document in that cloud has a hard ceiling; a bigger book would have hit it and stopped. It now goes up in parts, and the phone joins them before it shows anything. The first part is a small manifest that names the parts and carries a stamp, and the parts are written before that manifest, so if anything fails halfway the phone keeps the last complete snapshot instead of showing a mixture.
- Nothing looks different on either screen. Same figures, same time on them.
- Nothing on the PC screens has changed.

WHAT IS NEW IN 1.121

- A new navigation, the same in all four themes. It is a floating dock, not a row of equal tabs: a wide left slab that names the screen you are on and takes you home, then Books, the raised Ask AI button, Reports and Analysis. A thin line slides under the slab you are on, and the slabs fade between states.
- Profile moved to the round button at the top right, so it is one tap from every screen and the dock keeps its four destinations.
- Nothing takes more taps than before. Books (the ledger list) used to be two taps inside Reports and is now one. Home, Reports, Analysis, Ask AI and Profile are all still one tap from anywhere.
- The Audit Paper theme used to have a different bar with a different order; every theme now carries the same navigation, only the skin changes.
- The active line and the Ask AI button now carry each theme's own accent: royal blue in Fintech light, cyan in Executive dark, brass in Classic Tally, ink in Audit Paper. Audit Paper draws a short ink tick under the label instead of a full bar, so it reads as a printed mark and not a broken border.
- The last line of every screen scrolls clear of the dock. Measured on all four themes: the footer sits 52 px above the dock when scrolled to the end.
- Nothing on the PC screens has changed.

WHAT IS NEW IN 1.119

- One fix: two settings rows in the Profile screen showed "&amp;" instead of "&" (Sync Settings & Tally Bridge, Push Notifications & Alerts). Nothing else has changed.

WHAT IS NEW IN 1.118

- The Profile screen is now the drawer from your picture: your name and the company at the top with a green "Tally sync connected" badge and the time of the last sync, then the company switcher with a tick on the company this phone is holding, then Add company, then the three themes as picture previews, then the six settings rows (users and permissions, WhatsApp reminder templates, sync settings, notifications, export reports, support), and at the foot "Logged in as ... v1.118 - Logout". Logout asks before it removes the data from this phone; the PC keeps its own.
- Only one company is in the switcher so far, and the screen says why: the PC sends the company that is open in Tally when it syncs. Open another company in Tally, let it sync once, and it appears in the list.
- Reports & Books now carries a value or a count on every row: net profit against Profit & Loss, the voucher count against Day Book, the ledger count against Ledger Vouchers, the value and voucher count against Sales and Purchase Registers, bills receivable and payable, the ageing buckets, the stock value and how many items are below zero. Each row has its own colour.
- Every row in that list now opens its own screen. Six of them are new in this build: Cash & Fund Flow (money in and out, month by month, from your receipts and payments, plus cash and bank now), Item Movement (what came in and what went out, item by item, from the item lines on the vouchers), Negative Stock (the items Tally itself shows below zero), GSTR-1 Summary (outward supplies month by month), GSTR-3B Summary (output tax, input credit and the net), and HSN / SAC Summary. None of them is a filing and each says so.
- Where a figure is not in the data, the row shows a dash and the screen says plainly why, instead of showing a zero.
- Nothing on the PC screens has changed.

WHAT IS NEW IN 1.117

This build is the restyle you asked for: the same figures, a new shell, built to the two mockups you sent.

- Home, in the light theme, is now the dashboard from your picture: four dated cards (Sales, Receivables, Closing Stock, Payables) each saying as of which date and, where Tally sent the data, how much of it is over 30 days old; the monthly sales bars with the latest month solid and the rest pale; Key Metrics with to collect this week, to pay this week and received this month; and a short Profit & Loss block. A dash means Tally sent no bill due dates for that side in this sync. It is not zero.
- The dark theme is now the Pocket CFO screen: one big receivables figure with the exact rupee underneath and a share-over-30-days badge, a cashflow chart where the months after your books end are drawn dashed and marked as a projection, the four ageing cards (0-30, 31-60, 61-90, 90+), and the Chase List with how old each party's money is and a green WhatsApp button that opens a reminder already written.
- The classic theme is now Trial Balance and Day Book on one screen: the period, This FY and All Ledgers chips, a Dr/Cr View switch that really swaps the two columns, tabs for Trial Balance and Day Book, the group-wise table with a Grand Total, and the plain statement when the two sides do not agree because Tally did not send every ledger.
- Reports & Books is one searchable index: financial statements, books and registers, outstanding and receivables, inventory, tax. Only reports Tally actually sent data for are listed.
- Profile now carries the company, the theme picker with three picture previews, and the settings rows.
- The bottom bar changes with the theme and carries a raised round button in the middle.
- Nothing on the PC screens has changed.

WHAT IS NEW IN 1.116

- A purchase invoice can now be typed on the phone. Supplier (picked from the ledgers Tally sent), bill number, bill date, then the item lines with quantity, unit, rate and amount, and the bill total as you add them. "Keep as draft" keeps it on that phone and sends it to the PC's Phone entries, where it waits for you. Nothing goes into Tally from the phone, and a purchase invoice stays a draft on the PC too - this build does not write purchase vouchers.
- A bill now shows its own lines on the phone: the item lines with quantity and amount, and the ledger lines with Dr and Cr, so the whole bill can be read on the phone and not only its total.
- Text that Tally sends in a form the phone cannot read (old broken characters) now shows as "(not readable)" instead of boxes, so a name is never a guess.
- Nothing on the PC screens has changed, apart from one sentence in Phone entries when a purchase invoice is opened there.

WHAT IS NEW IN 1.115

- Three themes, and each one changes the arrangement, not only the colour. They are switched in the app on the phone and the choice stays on that phone.
  - Fintech light: white cards on a pale page, royal blue figures, roomy spacing.
  - Executive dark: a dark page, one ledger row per figure with a cyan edge, mint for money in.
  - Classic Tally: a dense green-header table, compact rows, no cards at all - the Tally register look.
- Big figures on the Sales and Bank screens now read in lakhs and crores with the exact amount under them, like the home screen.
- Nothing on the PC screens has changed.

WHAT IS NEW IN 1.114

- Every big figure on the phone now reads in lakhs and crores, with the exact rupee amount underneath, so a card is readable at a glance and still exact. Figures use fixed-width digits so they line up.
- The top line now shows the last sync and the date the books are recorded up to, so a part month can never be mistaken for a slow month.
- A warning at the top of the home screen when Tally itself reports stock below zero, naming how many items, with the way to open Stock.
- A "+ Add voucher" button on the home screen opens the entry screen directly.
- New GST summary: output tax on sales and input tax on purchases, split into CGST, SGST, IGST and Cess, with the net - every figure summed from the tax lines Tally itself sent, never worked out from a rate. It says plainly that it is not a return and does not replace Tally's GST reports.
- Nothing on the PC screens has changed.

WHAT IS NEW IN 1.113

- Bank and cash, to the same depth as the rest of the phone: four tiles (in bank and cash, money in this month, money out this month, net this month), the list of every bank and cash account with its balance as Tally has it, and a month-by-month chart of money in and money out built from the bank and cash lines on the vouchers.
- Tapping an account opens that account: its balance, this month in and out, its own month-by-month chart, and the vouchers behind it, each opening its bill.
- The home screen carries a Bank and cash tile that opens the same screen.
- If no bank or cash ledger was found in a sync, the screen says exactly that and does not show a zero.
- Nothing on the PC screens has changed.

WHAT IS NEW IN 1.112

- The phone's home screen is now a pocket dashboard: four tiles - Sales, Receivables, Closing stock, Payables - each with the period it covers and where the figure came from, then key metrics (what is overdue to collect and to pay, what came in this month, what was paid out this month), the profit and loss block, and the trading margin.
- The Sales screen shows net sales, invoice value, GST from Tally's own tax lines, and the number of vouchers, then the monthly bars with the current month marked as a pace, then the top customers with their share. A Customers/Items switch shows where the sales came from either way. Months open when tapped, and the vouchers inside a month open one by one.
- New Chase list: the parties who owe you, oldest money first and then the biggest, so it is clear whom to call first.
- Purchases months open the same way.
- On the PC side, two new things are asked from Tally and used only when Tally sends them: the party's state and address (for a real place block later) and the bill due date on receivables. If Tally does not send them, the screen says so instead of guessing. Nothing is invented.
- The phone page now publishes itself: when a new build's page differs from the one live on your site, the PC updates it in the background on its next start and writes one line in the sync log. The manual button is still there for when that fails.
- Nothing on the PC screens has changed.

WHAT IS NEW IN 1.111

- The phone page now opens your books by itself. Once the phone has signed in to your own Google account and you have typed the phone password once, it finds the locked file your PC published in your Google Drive and opens it. No downloading the file by hand, and nothing of your books is on the internet: the page carries only code, the books travel as one locked file in your own Drive.
- If the phone cannot sign in, there is still "Import a file instead": download the file in the Drive app and choose it here.
- The phone shows its version at the top right of the page, always. When a newer page is published, an "Update" bar appears by itself: "New version vX is ready - tap to update". It never reloads on its own, and it stays out of the way while you are inside an entry or a report.
- The phone's header line no longer says "Read-only", because the phone can now create entries that wait for your confirmation on the PC.
- Nothing on the PC side has changed in this build.

WHAT IS NEW IN 1.110

- New: Purchase Invoice screen, for typing a purchase bill by hand. Every line has item, quantity, unit, rate, amount and the head it will be posted under, plus a "Where from" column that says where each line came from. Lines can be added, corrected or cleared, and the draft stays a draft until you keep it. Nothing goes into Tally in this build.
- A readability guard now runs on every field, on the screen and in the reader behind it. If a piece of text is not proper words - box characters, glyph codes, control bytes - it is not shown as a figure and not saved as one. The field stays blank and says it could not be read, instead of showing a number that was never there.
- The PDF reader was fixed. Bills printed by Nitro or Acrobat-style PDF writers were coming out as a wall of boxes and private-use glyphs; the reader was not following the font table that maps the PDF's character codes to real letters, and it was reading the inside of a pasted image as if it were text. Both are fixed. A bill of that kind now reads in full, and the guard does not fire on it.

WHAT IS NEW IN 1.108

- Bank and cash ledgers are now found through Tally's whole group chain, not only from the ledger's own group. A bank ledger sitting under your own sub-group - for example Kotak Mahindra Bank under a "Kotak Bank" group whose parent is Bank Accounts - now appears in the Bank book. If the chain is not known, the direct group name is checked for the words bank or cash.
- The ledger group list is read from Tally once per sync, with a guard: if Tally does not answer it cleanly, it is dropped for that sync and the rest of the sync carries on untouched. Nothing is retried and nothing else is asked of Tally.
- When no bank ledger can be identified, the Bank screen no longer shows an empty page. It says how many ledgers and groups it had, and it lists the ledgers it saw being debited and credited that it did not count as bank, with the group it saw for each, so the near miss is visible.
- The same group fix repairs the head used on Outstanding, Receipts and Payments: the group map is now read from where the sync actually puts it, so a party's group is found instead of being missed.
- New: Reports > Balance Sheet (Schedule III). Two sides with head totals, every ledger under its Schedule III head, anything that cannot be placed listed with its group instead of guessed, and Download CSV / Print.

WHAT IS NEW IN 1.107

- Brokerage: the broker's name is now looked for in five places, in this order: the Broker Name field, the SalesmanName field (and Salesman, Salesman Name, SVCHSalesmanName, Dalal), the broker's own ledger line on the voucher, the Dalali ledger's own name (for example "Dalali - Ramdev" gives Ramdev), and the narration when a word in it matches a ledger in Tally exactly. Every row and the detail pane say which of these gave the name. If none of them names a broker, the voucher stays in its own group and the screen says so.
- Receipts and Payments: the voucher type is matched by name, not only by one spelling, so Receipt, Receipts, Receipt Vch, Receipt Voucher and Rcpt all count, and so do Payment and Pmt. Receipt Note, Delivery Note and Goods Receipt Note are still left out, because they do not move money.
- When Receipts or Payments is empty, the screen now prints a census: how many vouchers came in the sync, how many of each voucher type, and how many were left out and why. That answers whether the book is truly empty or the vouchers are sitting under a type name Munimji did not recognise.
- Detail tables in the right-hand pane: the amount column no longer sits against the edge, so the numbers have room.

WHAT IS NEW IN 1.106

- Brokerage: the broker's name is now read from the voucher's SalesmanName field as well, and from Salesman, Salesman Name, SVCHSalesmanName and Dalal. If a voucher carries Broker Name, that is used first; SalesmanName is the fallback.
- If the name in that field is also a ledger in Tally, the ledger's own spelling is shown, so the name matches your books.
- The broker's detail pane says which field the name came from, for example "name from the voucher's SALESMANNAME field".
- Where a voucher has a Dalali line and no name in any of those fields, that voucher still sits in its own group, and the pane now lists the fields that did come with those vouchers, so the missing field is visible instead of guessed.
- The Brokerage block no longer appears on Receipts or Payments. It was left over from the Brokerage screen when you moved to another book; every book now starts clean, and the right-hand pane no longer keeps the previous screen's content.
- Receipts and Payments: every row now shows the party, the amount, and the dates of the vouchers behind it.

WHAT IS NEW IN 1.105

- Every head now comes from Tally's own ledger groups - the group each ledger sits under in Tally. Nothing is worked out from the ledger's name. If the sync has not sent a ledger's group, that ledger is left out and the screen says so; it is never guessed into a head.
- Outstanding now holds only sundry debtors and sundry creditors. A bank ledger, a cash ledger, or any other head is not in this list at all. The line under the list says how many ledgers were left out and names them, so you can see that Kotak Mahindra Bank or Cash is missing because it is a bank or cash account, not a party.
- Which half a party sits in now follows its head in Tally, not the Dr/Cr sign. A creditor you paid in advance stays in "Payment to be paid"; a debtor who has paid you in advance stays in "Payment to be received".
- Receipts now shows only those receipts whose party is a sundry debtor in Tally - the party whose payment has come in. Payments shows only those payments whose party is a sundry creditor - the party we have paid. A receipt or payment against a bank or cash ledger is not in either list; the line under the list says how many were left out and names them.
- Parties screen: under each name it now shows the ledger's group from Tally, so a bank or an expense ledger is not mistaken for a party.
- Cash and Bank books find their ledgers from Tally's groups too, not from the word "cash" or "bank" in a name.

WHAT IS NEW IN 1.104

- Bill wise now reads as a bill record, not a number with a caption. Every bill-wise list - Sales, Purchases, and the party drill-down inside Outstanding - shows the same labelled fields in the same order: Bill no, Date, Party, Amount, Still open. In the Outstanding drill-down there is also Days, as before. The party is shown in the drill-down too, even though that list is already one party.
- The totals row stays under the drill-down, and the line "every figure here is added up from the vouchers in this period, nothing else" stays under the Sales and Purchases lists.
- The columns keep their labels in a narrow window as well; on a phone the phone page is the place to look, as before.

WHAT IS NEW IN 1.103

- Receipts and Payments now say which way the money goes. The Receipts screen is headed "Receipts: money received" and the line under it says these are the parties whose payment has come in, against bills you raised - money coming in to you. The Payments screen is headed "Payments: money paid out" and says these are the parties we have paid, against bills they raised - money going out from you.
- Outstanding has two parts inside it: "Payment to be received" (what these parties owe you) and "Payment to be paid" (what you owe them). Each part has its own list, its own total and its own drill-down. A button on the Receipts screen takes you straight to the "to be received" half, and one on Payments takes you to the "to be paid" half.
- Bill wise. The drill-down on Outstanding now shows, for each party: bill number, date, bill amount, how much of it is still open, and how many days old it is, with a totals row that adds up to the party's figure. Sales and Purchases also have a third view, "Bill wise", showing every bill with its date, party, amount and how much is still open.
- Brokerage: where a voucher carries a Dalali line but no broker on the voucher itself, the row now says "no broker on this voucher" instead of leaving the name blank, and the note under it says which field the broker is read from.

WHAT IS NEW IN 1.102

- The GSTR-1 card now covers the whole return, not only the B2B invoices. Under the invoice list there are two more tables from the same file:
  - B2C summary, rate by rate: what the return says at each GST rate against the B2C sales in your books for that month. The books' side is every sale that was not matched to a B2B invoice in the return, grouped by the rate worked out from the invoice's own tax lines; a sale with no GST line sits in its own row called "rate not in the books" rather than being counted as zero.
  - HSN summary: what the return says for each HSN against the HSN written on your own invoices, with the number of invoices and the net weight. An invoice with no HSN filled in is shown as such and never counted as zero.
- The download button now gives one CSV with all three sections in it (B2B, B2C, HSN), each row carrying its status and the reason.

WHAT IS NEW IN 1.101

- GSTR-1 reconciliation, B2B invoices. On the Sync Process page there is a card: choose the GSTR-1 JSON you downloaded from the GST portal for one month, press Compare, and every B2B invoice in that return is put next to the sale in your books. It shows what matches, what differs in total, what differs in tax, what is in your books but not in the return, and what is in the return but not in your books, with a line saying what is different. A button downloads the whole list as a CSV.
- What it does not do yet: the B2C summary and the HSN summary of the same return. Those come in the next build, on the same card.
- Two limits, said plainly. The GSTIN in that table comes from the filed return, because the synced books do not carry a party's GSTIN - the app never fills one in by itself. And the tax in your books is added up from the GST ledger lines on the invoice (CGST, SGST/UTGST, IGST, Cess); where an invoice has no such line the row says the tax is not in the books instead of showing a zero.
- Nothing in this card writes into Tally, and the file you choose stays on this PC.

WHAT IS NEW IN 1.100

- Tally's answers are now cleaned before they are read. Tally sometimes puts an invisible control character at the end of a reply, and the reader used to give up on the whole reply when it did. The worst case was the ledger list: it came back empty and the app quietly used older names from the last sync. Now every reply is cleaned in one place, and a test holds it.
- The ledger name has to be Tally's own. If a name only starts the same ("Agarwal" for "Agarwal & Sons"), the app no longer guesses: it says which name in Tally is the closest and asks for the exact one. A voucher is never written against a name that Tally does not have, and no ledger is ever created from this app.
- Test company first. In Settings there is now a test company: the copy of your company you keep in Tally for the one-voucher check. The Rs 1 receipt goes only into that company, and nothing goes into your live company until that Rs 1 receipt has shown up in Tally's own Day Book. If Tally has the live company open when you press the Rs 1 test, it refuses.
- "What maps to what" on the Sync Process page. One button shows every field read from Tally and the field Munimji keeps it in, plus the mapping of the last voucher written. Nothing is read by a column's position; Tally's own tag name is what is read.

WHAT IS NEW IN 1.99

- The window opens on the whole screen. Before, it opened at a smaller size and you had to maximise it yourself every time. It now takes the full desktop, with the taskbar still visible. Dragging it smaller still works, and closing it with the X still leaves Munimji running in the background, exactly as before.
- An opening cover. A picture fills the whole window when Munimji starts, then it fades away by itself after about a second - or at once if you click it or press any key. It always fills the window: it is cropped at the edges rather than leaving empty bands, and it re-fits itself when you maximise or drag the window to another size.
- The same picture at the top of the left menu, above the menu items, where the small round logo used to be. It is a header there, not a full picture, so it is cropped to that space and the menu below it stays as it was.
- The phone page opens with the same cover, fitted to the phone screen the same way, and it fades on its own.

WHAT IS NEW IN 1.98

- One button publishes the phone page. In Settings > Phone and cloud, "Publish the phone page" puts the page online using the same key file as the cloud relay: no GitHub repo, no token, no Pages step, and no extra Firebase setting. The address it gives is https://<your project>.web.app. If it cannot publish, it says why in Google's own words.
- Several buttons that did nothing now work: Save and Test on the GitHub card, Publish now, Choose folder on the Drive card, and Check for updates. They were sending an empty request; they now send what they should.
- Demo company. A button on the Sync Process page loads a made-up company - a few parties, twenty vouchers, four months of sales and a small bank statement - so you can see every screen, the phone page and the cloud route without touching your own Tally. The phone shows it with a SAMPLE DATA badge. Close it and sync again to bring your own books back.
- Phone from anywhere. Until now the phone worked only on your shop WiFi. Now the PC can send the same figures the phone already shows to your own Google account's cloud space, and the phone opens them from anywhere after you sign in with your own Google account. Only that account can read them; the cloud is a relay, your PC stays the master copy. If the PC is switched off, the phone says "Last sync: ... on your PC" so you always know how old the figures are. Turn it on in Settings > Phone and cloud.
- The phone page is published by Firebase (see above). The page holds no figures at all; they come from your own cloud space after sign-in.
- Entries from outside. An entry typed on the phone away from the WiFi waits in your own cloud space and appears in the same "Entries that came from the phone" list on the PC after the next sync. If you send it back with a reason, the phone shows that reason.
- Scan a bill or a bank statement. Off by default. In Settings > Scanning, paste your own Gemini API key and switch it on. A photo or PDF of a bill, or a bank statement, is sent to Google with your key to be read; we have no server and see nothing. What it reads comes back as a DRAFT that you check and correct. Nothing is added until you press the button, and nothing from a scan is ever written into Tally by itself.

WHAT TO DO

0. Extract this whole folder anywhere you like - Desktop, D: drive, a pen drive. Nothing is installed, nothing goes into Program Files, and there is no setup step. Keep the folder together: Munshi.exe and the phone folder stay side by side.
1. Open Tally. Open your company.
2. Leave Tally open.
3. Double-click Munshi.exe in this folder.
4. Your browser opens by itself. If it does not, look for the Munimji icon near the clock and click it.
5. On the Sync Process page, press "Load companies from Tally".
6. Choose your company. Press "Incremental Sync".
7. Wait until the bar finishes.

HOW TO KNOW IT WORKED

- The four boxes on Sync Process are green and it says "All 4 checks passed".
- The page shows your voucher count and a Last sync time of a few minutes ago.
- The Dashboard shows your figures.

IF SOMETHING LOOKS WRONG

- "Tally is open" is red: Tally is closed. Open Tally, open the company, press "Check again".
- "Port 9000 is answering" is red: Tally is not running on this PC, or another program is holding that port. Close other Tally add-ons and press "Check again".
- "Company loaded" is red: no company is open in Tally. Open the company, then press "Load companies from Tally".
- A figure says "not read": Tally did not send that part. It is not zero. The line under it says what was missing.

THE PHONE

The WiFi page shows books. On the usual http:// PC address, Chrome cannot send entries or make an encrypted file. Use the secure Drive or file page if it is already set up. Entries already saved at the WiFi address stay there for you to read.

1. Keep the phone on the same WiFi as this PC.
2. On the Dashboard, find the Phone card. It shows one line: an address and a 4-digit code.
3. Open that address in the phone browser.
4. Type the 4-digit code once. After that the phone gets the data by itself.

WHAT MUNSHI CANNOT DO

- It does not make entries. No voucher, no receipt, no payment is created from here.
- Entries typed on the phone are saved on this PC as a file. They are not sent to Tally.
- It does not change your books. Nothing in Tally is added, edited or deleted.
- There is no button anywhere in this version that enters anything into Tally. The app no longer has any path that writes a voucher into Tally.
- It cannot show a figure Tally did not send. When something is missing it says "not read" instead of showing a zero.
- It needs Tally open only to fetch new data. To look at what is already saved, Tally can stay closed.

THE FILES IN THIS FOLDER

- Munshi.exe - the program. This is the one to run.
- An older Hisab-Connector.exe may still be in this folder. Leave it where it is. Do not run it.
- phone - the phone page files. Do not open them.
- README-ENGLISH.txt and README-HINDI.txt - this text.

YOUR DATA

- Everything stays on this PC. Nothing goes to any server.
- Your books file keeps its name: hisab-data.json. Your backups keep their names too. Nothing is renamed and nothing is deleted.
- Manual and automatic writing have separate switches. Automatic writing stays locked until the one-time Rs 1 test has passed.
- The Rs 1 test is one button in Settings, under Writing into Tally. The app sends one Rs 1 receipt and then reads Tally’s own Day Book to confirm it. The company, the party and the Cash side come from what Tally returns, so nothing is typed.
- If Tally shows a box, the entry card says so. Answer the box in Tally, then press Check Day Book on the card. The app reads the Day Book and settles it. Nothing is sent twice.

STOPPING IT

- Closing the window does not stop the program. It keeps running in the background and opens again at the next login.
- To stop it, open Settings and press Quit Munimji. Tally can stay open.
- It opens as one copy only. If it is already running and you open it again, the window you already have comes to the front; a second copy does not start.

UPDATING

- When a newer version is ready, an Update button appears at the top of the page. Press it and wait. Munimji closes, replaces itself and opens again.
- No Update button means you already have the newest version. That is not a fault.
- If you are given a zip file instead: close Munimji first, then extract the zip into this folder and say yes when it asks to replace. This is the way to update when the Update button cannot reach the internet.

Version 1.56
