# Dummy books: the answers, fixed before the app runs

Company Sample Traders, books 01-04-2026 to 31-03-2027, ten vouchers, all in
April 2026. The closings are worked out in mock-tally.py from the openings plus
the vouchers, so the books reconcile: debits 24,07,250.00, credits 24,07,250.00.

## Ledger closings

| Ledger | Group | Opening | Closing |
| --- | --- | --- | --- |
| Capital Account | Capital Account | 9,00,000.00 Cr | 9,00,000.00 Cr |
| Fixed Assets | Fixed Assets | 20,76,250.00 Dr | 20,76,250.00 Dr |
| Sample Bank | Bank Accounts | 2,50,000.00 Dr | 10,70,000.00 Cr |
| Cash | Cash-in-Hand | 25,000.00 Dr | 53,000.00 Dr |
| Debtor One | Sundry Debtors | 4,39,000.00 Dr | 84,000.00 Dr |
| Debtor Two | Sundry Debtors | 1,66,750.00 Dr | 16,000.00 Dr |
| Creditor One | Sundry Creditors | 16,00,000.00 Cr | 2,21,000.00 Cr |
| Creditor Two | Sundry Creditors | 5,00,000.00 Cr | 20,000.00 Cr |
| CGST | Duties & Taxes | 0 | 4,625.00 Cr |
| SGST | Duties & Taxes | 0 | 4,625.00 Cr |
| Sales Accounts | Sales Accounts | 0 | 1,85,000.00 Cr |
| Purchase Accounts | Purchase Accounts | 0 | 1,21,000.00 Dr |
| Rent | Indirect Expenses | 0 | 12,000.00 Dr |
| Stock-in-Hand | Stock-in-Hand | 37,000.00 Dr | 37,000.00 Dr |
| Ungrouped A | (none) | 5,000.00 Dr | 5,000.00 Dr |
| Ungrouped B | (none) | 3,000.00 Dr | 3,000.00 Dr |
| Ungrouped C | (none) | 2,000.00 Cr | 2,000.00 Cr |

Seventeen ledgers, three with no group.

## Vouchers, all April 2026

RCT/001 02-04 Sample Bank Dr 4,00,000 / Debtor One Cr 4,00,000
RCT/002 05-04 Sample Bank Dr 2,00,000 / Debtor Two Cr 2,00,000
RCT/003 08-04 Sample Bank Dr 60,000 / Debtor One Cr 60,000
RCT/004 10-04 Cash Dr 40,000 / Debtor Two Cr 40,000
PMT/001 12-04 Creditor One Dr 15,00,000 / Sample Bank Cr 15,00,000
PMT/002 15-04 Creditor Two Dr 4,80,000 / Sample Bank Cr 4,80,000
PMT/003 18-04 Rent Dr 12,000 / Cash Cr 12,000
INV/001 20-04 Debtor One Dr 1,05,000 / Sales 1,00,000 / CGST 2,500 / SGST 2,500
INV/002 22-04 Debtor Two Dr 89,250 / Sales 85,000 / CGST 2,125 / SGST 2,125
PUR/001 24-04 Purchase Accounts Dr 1,21,000 / Creditor One Cr 1,21,000

## What each screen must show

| Screen | Expected |
| --- | --- |
| Dashboard, whole books | 10 vouchers, total 30,07,250.00, sales 1,85,000.00, purchase 1,21,000.00, bank receipts 6,60,000.00, payments 19,92,000.00 |
| Dashboard, April 2026 | the same figures, each tile labelled April 2026 |
| Sales | 2 bills, 1,85,000.00 |
| Purchase | 1 bill, 1,21,000.00 |
| Receipts | 2 parties, 4 bills, 7,00,000.00 in all (every receipt here is from a party; the 40,000.00 cash receipt is a party receipt too, so this is not the bank-only 6,60,000.00 of the dashboard tile) |
| Payments | 2 parties, 2 bills, 19,80,000.00 in all (15,00,000.00 to Creditor One and 4,80,000.00 to Creditor Two; the 12,000.00 cash rent payment is left out because its head is not a sundry creditor, and the screen says so) |
| Cash | opening 25,000.00 Dr, in 40,000.00, out 12,000.00, closing 53,000.00 Dr |
| Bank (Sample Bank) | opening 2,50,000.00 Dr, debit 6,60,000.00, credit 19,80,000.00, closing 10,70,000.00 Cr; last running balance equals the closing |
| Bank with MOCK_OPEN=withheld | opening still 2,50,000.00, labelled worked back, closing 10,70,000.00 Cr |
| Stock | 2 items, 25,000.00 + 12,000.00, total 37,000.00 |
| Balance Sheet (Schedule III) | assets 22,74,250.00, liabilities 22,22,250.00, the 52,000.00 difference named as the period's profit; ungrouped 8,000.00 Dr and 2,000.00 Cr in the Unclassified heads; nothing left out |
| Balance Sheet with MOCK_GROUPS=none | the same two totals, everything in the Unclassified heads, and no screen saying nothing was read |
| Profit & Loss | income 1,85,000.00, expense 1,33,000.00 (purchase 1,21,000.00 + rent 12,000.00), profit 52,000.00 |
| Trial Balance | 17 ledgers, debits 24,07,250.00, credits 24,07,250.00 |
| Outstanding | to be received 1,00,000.00 (two debtors), to be paid 2,41,000.00 (two creditors), 3 ledgers named once in the footer as having no head |
| Phone page | sales 1,85,000.00, purchase 1,21,000.00, receivables 1,00,000.00, payables 2,41,000.00, cash 53,000.00, bank 10,70,000.00 Cr |
| Alerts, MSME 45-day (mark Creditor One as MSME) | 1 bill past 45 days: PUR-70, 01-Oct-26, 100,000.00 (86 days on 26 Dec 2026); 1 nearing: PUR-77, 15-Nov-26 (41 days). Creditor Two is not marked, so it is not counted |
| Alerts, overdue interest (rate 18% a year, credit days 30) | 2 bills late, total 3,418.03. PUR-70 100,000.00, 56 days late (01-Oct-26 + 30 = 31-Oct-26) = 2,761.64; PUR-77 121,000.00, 11 days late (15-Nov-26 + 30 = 15-Dec-26) = 656.38. Tally sends no due date for these bills, so both use the credit days. Shown only, added to no total |
| Alerts, stock reorder (level 150 on Sample Item A, 50 on Sample Item B) | 2 items at or below their level: Sample Item A 100.00 BAG (level 150) and Sample Item B 40.00 BAG (level 50), 37,000.00 on the shelf |

| Bank match (BRS) on `statement-sample-traders.csv` against Sample Bank | 5 matched (4,00,000 02-04; 2,00,000 05-04; 60,000 08-04; 15,00,000 12-04; 4,80,000 15-04), 1 line in the statement only (bank charges 250.00 on 20-04), 0 in Tally only, 0 with a different amount. All five match on the amount and the same date; no demo voucher carries a cheque/UTR number, so none matches on a reference. Nothing is written to Tally and no total changes |

The last row counts an item at or below its level: 100.00 <= 150 and 40.00 <= 50, so both are in.
Setting Sample Item A's level to 50 leaves it above (100 > 50) and the row must say 1 item. The
quantities come from Tally's stock summary; a quantity the app cannot read as a number must be
named as not counted, never guessed.

## GSTR-2B amended credit/debit notes (1.431)

| File | Expected |
| --- | --- |
| `gstr2b-sample-cdnra.json` against the demo books (April 2026) | 0 B2B bills in 2B, 2 amended credit/debit notes in 2B, 0 matched, 2 need a look. ITC to reverse 1,800.00: the amended credit note CN-1A (amends CN-1 of 2026-04-10, total 11,800.00, GST 1,800.00) has no Debit Note / Purchase Return in the demo books. ITC in 2B not booked 360.00: the amended debit note DN-1A (amends DN-1 of 2026-04-12, total 2,360.00, GST 360.00) has no voucher in the demo books. Both rows say the original note is not in this file, so only the amended note was compared. The one April purchase (PUR/001, 1,21,000.00) is listed as in the books, not in 2B, with no ITC at risk because Tally sent no GST line on it. Nothing is written to Tally and no total changes |
