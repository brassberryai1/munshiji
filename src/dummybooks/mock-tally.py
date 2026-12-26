#!/usr/bin/env python3
"""Dummy books for Munimji - a fake Tally on port 9000 with known answers.

This is a test fixture, not part of the program. It answers the same Tally
envelopes the real TallyPrime answers, with a small books set whose every
figure is written down in ANSWERS.md before the app runs.

    python3 dummybooks/mock-tally.py            # listens on 127.0.0.1:9000
    MOCK_OPEN=withheld python3 dummybooks/mock-tally.py
        same books, but the bank ledger's opening balance is not sent, so the
        worked-back path can be checked: the opening must come out at 2,50,000.

Nothing here is anybody's real data.
"""

import os
import re
import sys
from http.server import BaseHTTPRequestHandler, HTTPServer

PORT = int(os.environ.get("MOCK_PORT", "9000"))
COMPANY = "Sample Traders"
PERIOD_FROM, PERIOD_TO = "20260401", "20270331"
MOCK_OPEN = os.environ.get("MOCK_OPEN", "normal")   # normal | withheld | closing_only
MOCK_GROUPS = os.environ.get("MOCK_GROUPS", "sent")  # sent | none | orphan | root
# 1.139 ka teesra fixture: ek server jo period ka khayal hi nahi karta aur
# period ke bahar ke voucher bhi bhej deta hai. "outside" par Day Book saare
# voucher deta hai, chahe date range kuch bhi maango.
MOCK_EXTRA = os.environ.get("MOCK_EXTRA", "")  # "" | outside
MOCK_UDF = os.environ.get("MOCK_UDF", "")      # "" | 1 - voucher UDFs in the reply
# 1.142: teen gandhe jawab jo asli TallyPrime deta hai aur jo parser todte hain
# (TallyHub ke test_offline.py se liye, apna architecture nahi):
#   enc  - jawab UTF-16LE BOM me
#   ctl  - value me &#4; (control character) - XML me ye illegal hai
#   nest - UDF list ke andar UDF: <UDF:VMETER.LIST><UDF:VMETER>50</UDF:VMETER></UDF:VMETER.LIST>
#   unset- UDF bheja gaya par bhara nahi (khaali, aur apne hi naam ke saath)
MOCK_NASTY = os.environ.get("MOCK_NASTY", "")  # "" | enc | ctl | nest | unset (comma)
# 1.143: ek bada book - SMALL_BOOK_LEDGERS (500) se zyada ledger. Isse wo
# branch chalti hai jahan collection ka closing balance chhoda jaata hai.
MOCK_BIGBOOK = int(os.environ.get("MOCK_BIGBOOK", "0"))  # 0 = as it is
# 1.143: Trial Balance export ka jawab khaali - wahi haal jisme app collection
# ke closing balance par jaata hai, aur jahan bade book ki shart lagti hai.
MOCK_NO_TB = os.environ.get("MOCK_NO_TB", "")  # "" | 1
# 1.146: Rajiv ke PC wali shakal - Trial Balance export sirf upar ke group
# deta hai, ledger nahi (222 ledger, 10 row). Register khaali jawab dete hain.
MOCK_SHORT_TB = os.environ.get("MOCK_SHORT_TB", "")  # "" | 1
MOCK_SIGN = os.environ.get("MOCK_SIGN", "")            # "" | cr (closing balance credit-plus)
MOCK_ROW_AMT = os.environ.get("MOCK_ROW_AMT","")  # balance: row me balance, voucher amount nahi
MOCK_VCH_LINES = os.environ.get("MOCK_VCH_LINES", "")  # "" | 1 (Day Book: one row per ledger line)
MOCK_NO_REG = os.environ.get("MOCK_NO_REG", "")      # "" | 1
# 1.160: Rajiv ke PC wali shakal - kuch ledgers ka PARENT bulk jawab me aata hi
# nahi. Inhe sirf naam se poochne par milta hai.
MOCK_PARENT_OMIT = os.environ.get("MOCK_PARENT_OMIT", "")  # "" | 1
# 1.160: asli Tally ka built-in List of Accounts sirf naam deta hai, balance
# nahi. Isi wajah se asli PC par balances khaali aate the aur dummy book par
# bhare hue - mock built-in me balance daal deta tha.
MOCK_BUILTIN_NO_BAL = os.environ.get("MOCK_BUILTIN_NO_BAL", "")  # "" | 1
# 1.162: Tally ki Outstanding report bill-wise jawab deti hai ya nahi.
MOCK_BILLS = os.environ.get("MOCK_BILLS", "")  # "" | 1
OMIT_PARENT = {"Ungrouped A", "Ungrouped B", "Ungrouped C", "Debtor Two", "Rent"}

# ---------------------------------------------------------------- ledgers
# Ledgers, their group, and their OPENING balance (Dr positive, Cr negative).
# Closings are worked out from the opening plus the vouchers below, so the
# books reconcile by construction and the Balance Sheet and Trial Balance have
# answers that can be checked by hand.
# name, group ("" = Tally sends no group for it), opening
OPENINGS = [
    ("Capital Account", "Capital Account", None),      # None = the balancing figure
    ("Fixed Assets", "Fixed Assets", 2076250.00),
    ("Sample Bank", "Bank Accounts", 250000.00),
    ("Cash", "Cash-in-Hand", 25000.00),
    ("Debtor One", "Sundry Debtors", 439000.00),
    ("Debtor Two", "Sundry Debtors", 166750.00),
    ("Creditor One", "Sundry Creditors", -1600000.00),
    ("Creditor Two", "Sundry Creditors", -500000.00),
    ("CGST", "Duties & Taxes", 0.0),
    ("SGST", "Duties & Taxes", 0.0),
    ("Sales Accounts", "Sales Accounts", 0.0),
    ("Purchase Accounts", "Purchase Accounts", 0.0),
    ("Rent", "Indirect Expenses", 0.0),
    ("Stock-in-Hand", "Stock-in-Hand", 37000.00),
    ("Ungrouped A", "", 5000.00),
    ("Ungrouped B", "", 3000.00),
    ("Ungrouped C", "", -2000.00),
]

# 1.159: ek book jisme har ledger apne hi naam ke sub-group ke neeche baithta
# hai - Rajiv ke PC wali shakal. Sub-group ka parent asli Tally primary group
# hai, isliye chain par chadh kar primary milna chahiye.
MOCK_CUSTOM_GROUPS = os.environ.get("MOCK_CUSTOM_GROUPS", "")  # "" | 1
CUSTOM = {
    "Capital Account": ("Punji Khata", "Capital Account"),
    "Fixed Assets": ("Dukan ka Samaan", "Fixed Assets"),
    "Bank Accounts": ("Bank Ka Paisa", "Bank Accounts"),
    "Cash-in-Hand": ("Galla", "Cash-in-Hand"),
    "Sundry Debtors": ("Party Khata", "Sundry Debtors"),
    "Stock-in-Hand": ("Maal", "Stock-in-Hand"),
    "Sundry Creditors": ("Karigar Khata", "Sundry Creditors"),
    "Duties & Taxes": ("Sarkari Tax", "Duties & Taxes"),
    "Sales Accounts": ("Bikri", "Sales Accounts"),
    "Purchase Accounts": ("Kharid", "Purchase Accounts"),
    "Indirect Expenses": ("Ghar Kharcha", "Indirect Expenses"),
}

GROUPS = [
    ("Capital Account", " "),
    ("Fixed Assets", " "),
    ("Bank Accounts", "Current Assets"),
    ("Cash-in-Hand", "Current Assets"),
    ("Sundry Debtors", "Current Assets"),
    ("Stock-in-Hand", "Current Assets"),
    ("Sundry Creditors", "Current Liabilities"),
    ("Duties & Taxes", "Current Liabilities"),
    ("Sales Accounts", " "),
    ("Purchase Accounts", " "),
    ("Current Assets", " "),
    ("Current Liabilities", " "),
    ("Indirect Expenses", " "),
]

# name, date, voucher type, [(ledger, amount, Dr?)], [(item, qty, unit, rate, value)]
VOUCHERS = [
    ("RCT/001", "20260402", "Receipt", [("Sample Bank", 400000.00, True), ("Debtor One", 400000.00, False)], [], "Debtor One"),
    ("RCT/002", "20260405", "Receipt", [("Sample Bank", 200000.00, True), ("Debtor Two", 200000.00, False)], [], "Debtor Two"),
    ("RCT/003", "20260408", "Receipt", [("Sample Bank", 60000.00, True), ("Debtor One", 60000.00, False)], [], "Debtor One"),
    ("RCT/004", "20260410", "Receipt", [("Cash", 40000.00, True), ("Debtor Two", 40000.00, False)], [], "Debtor Two"),
    ("PMT/001", "20260412", "Payment", [("Creditor One", 1500000.00, True), ("Sample Bank", 1500000.00, False)], [], "Creditor One"),
    ("PMT/002", "20260415", "Payment", [("Creditor Two", 480000.00, True), ("Sample Bank", 480000.00, False)], [], "Creditor Two"),
    ("PMT/003", "20260418", "Payment", [("Rent", 12000.00, True), ("Cash", 12000.00, False)], [], ""),
    ("INV/001", "20260420", "GST INVOICE",
     [("Debtor One", 105000.00, True), ("Sales Accounts", 100000.00, False),
      ("CGST", 2500.00, False), ("SGST", 2500.00, False)],
     [("Sample Item A", "100", "BAG", 1000.00, 100000.00)]),
    ("INV/002", "20260422", "GST INVOICE",
     [("Debtor Two", 89250.00, True), ("Sales Accounts", 85000.00, False),
      ("CGST", 2125.00, False), ("SGST", 2125.00, False)],
     [("Sample Item A", "85", "BAG", 1000.00, 85000.00)]),
    ("PUR/001", "20260424", "Purchase",
     [("Purchase Accounts", 121000.00, True), ("Creditor One", 121000.00, False)], []),
]

def _movements():
    mv = {n: 0.0 for n, _, _ in OPENINGS}
    for v in VOUCHERS:
        for name, amount, dr in v[3]:
            mv[name] = mv.get(name, 0.0) + (amount if dr else -amount)
    return mv


def _books():
    """(name, group, opening, closing) for every ledger, closings reconciled."""
    mv = _movements()
    rows, balancing = [], 0.0
    for name, group, opening in OPENINGS:
        if opening is None:
            continue
        rows.append((name, group, opening, opening + mv.get(name, 0.0)))
        balancing -= opening + mv.get(name, 0.0)
    out = []
    for name, group, opening in OPENINGS:
        if opening is None:
            out.append((name, group, balancing, balancing))
            continue
        for r in rows:
            if r[0] == name:
                out.append(r)
                break
    return out


LEDGERS = _books()

if MOCK_BIGBOOK > len(LEDGERS):
    # Balance 0 wale padding ledger - sirf ginti badhane ke liye, koi figure
    # nahi badalta (0.00 ka asar kisi jod par nahi).
    _pad = [("Pad Ledger %03d" % i, "Sundry Debtors", 0.0, 0.0)
            for i in range(1, MOCK_BIGBOOK - len(LEDGERS) + 1)]
    LEDGERS = LEDGERS + _pad


if os.environ.get("MOCK_BS"):
    # 1.172 ka fixture: ek ledger Tally ke asli primary group "Loans
    # (Liability)" me (credit), aur uska doosra taraf "Loans & Advances
    # (Asset)" me (debit). Purani list me "loans (liability)" ka naam hi nahi
    # tha, isliye udhaar chhoot jata tha aur sheet 1,24,710.90 se bigad jati thi.
    LEDGERS = LEDGERS + [
        ("HDFC Term Loan", "Loans (Liability)", 0.0, -124710.90),
        ("Advance to Supplier", "Loans & Advances (Asset)", 0.0, 124710.90),
    ]

STOCK = [("Sample Item A", "100.00 BAG", 250.00, 25000.00),
         ("Sample Item B", "40.00 BAG", 300.00, 12000.00)]


def esc(s):
    return (str(s).replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")
            .replace('"', "&quot;"))


def env(body):
    return ('<ENVELOPE><HEADER><VERSION>1</VERSION><STATUS>1</STATUS></HEADER>'
            '<BODY><DATA><TALLYMESSAGE xmlns:UDF="TallyUDF">' + body +
            '</TALLYMESSAGE></DATA></BODY></ENVELOPE>')


def coll(rows):
    return env("".join(rows))


def _fmt(v):
    return ("%.2f Cr" % -v) if v < 0 else ("%.2f Dr" % v)


def ledgers_collection(with_balances=True, with_groups=True):
    """The ledger list: name, group, and Tally's own opening and closing."""
    rows = []
    for name, group, opening, closing in LEDGERS:
        if MOCK_GROUPS == "root" and name == "Fixed Assets":
            # 1.139 ka fixture: parent bilkul root ka nishan hai ("Primary").
            # Ise khaali karna hai, aur unresolved nahi kehna hai.
            group = "Primary"
        if MOCK_CUSTOM_GROUPS and group in CUSTOM:
            group = CUSTOM[group][0]
        if MOCK_PARENT_OMIT and name in OMIT_PARENT:
            group = ""
        g = ("<PARENT>%s</PARENT>" % esc(group)) if (group and with_groups) else ""
        o = c = ""
        if with_balances:
            # MOCK_SIGN=cr: wahi book, par closing balance credit-plus bheja
            # gaya - jaisa Rajiv ke Tally ne 19 Dec ko bheja tha. App ko ise
            # khud pehchan kar theek karna hai (signs.go).
            _signed = -closing if MOCK_SIGN == "cr" else closing
            c = "<CLOSINGBALANCE>%s</CLOSINGBALANCE>" % _fmt(_signed)
            if not (name == "Sample Bank" and MOCK_OPEN == "withheld"):
                o = "<OPENINGBALANCE>%s</OPENINGBALANCE>" % _fmt(opening)
        extra = ""
        if MOCK_NASTY and "ent" in MOCK_NASTY and name == "Ungrouped A":
            # naam me numeric entity: apostrophe aur ek control character.
            name = "Ungrouped&#39;s A&#4;"
        if MOCK_NASTY:
            if "ctl" in MOCK_NASTY and name == "Debtor One":
                # city me control character ka entity - asli Tally ise bhejta hai
                extra = "<EIBuyercityname>Ahmedabad&#4;</EIBuyercityname>"
            if "unset" in MOCK_NASTY and name == "Debtor Two":
                # UDF bheja gaya par bhara nahi - Tally apna hi naam bhej deta hai
                extra = "<EIBuyercityname>EIBuyercityname</EIBuyercityname>"
        rows.append('<LEDGER NAME="%s" RESERVEDNAME="">%s%s%s%s</LEDGER>' % (esc(name), g, o, c, extra))
    return coll(rows)


def voucher_xml(no, date, vtype, lines, items, party=""):
    body = ['<VOUCHER REMOTEID="dummy-%s" VCHTYPE="%s" ACTION="Create">' % (no.replace("/", "-"), esc(vtype)),
            "<DATE>%s</DATE>" % date,
            "<NARRATION>%s</NARRATION>" % esc(vtype),
            "<VOUCHERTYPENAME>%s</VOUCHERTYPENAME>" % esc(vtype),
            "<VOUCHERNUMBER>%s</VOUCHERNUMBER>" % esc(no),
            "<PARTYLEDGERNAME>%s</PARTYLEDGERNAME>" % esc(party or lines[0][0]),
            "<PERSISTEDVIEW>Accounting Voucher View</PERSISTEDVIEW>"]
    if MOCK_NASTY and "nest" in MOCK_NASTY:
        body.append('<UDF:VMETER.LIST DESC="`Vmeter`"><UDF:VMETER>50.00</UDF:VMETER></UDF:VMETER.LIST>')
        body.append('<UDF:VMETER.LIST DESC="`Vmeter`"><UDF:VMETER>50.00</UDF:VMETER></UDF:VMETER.LIST>')
    if MOCK_NASTY and "unset" in MOCK_NASTY:
        body.append("<UDF:VCHSalesmanName></UDF:VCHSalesmanName>")
    if MOCK_UDF == "desc":
        # 1.145: Rajiv ke reply wali shakal - value maujood, naam ke aage .DESC.
        body.append("<UDF:VCHSALESMANNAME.DESC>Ramesh Dalal</UDF:VCHSALESMANNAME.DESC>")
        body.append("<UDF:TDLFREIGHT.DESC>740.00</UDF:TDLFREIGHT.DESC>")
        body.append("<UDF:SHGRANDTOTAL.DESC>100.00</UDF:SHGRANDTOTAL.DESC>")
    if MOCK_UDF == "1":
        # 1.141: Rajiv ke apne TDL ke field, usi shakal me jis me Tally bhejta
        # hai. Voucher-level broker, freight, transport aur destination.
        body.append("<UDF:VCHSalesmanName>Ramesh Dalal</UDF:VCHSalesmanName>")
        body.append("<UDF:TDLFREIGHT>740.00</UDF:TDLFREIGHT>")
        body.append("<BASICSHIPPEDBY>Bombay Transport</BASICSHIPPEDBY>")
        body.append("<BASICFINALDESTINATION>Surat</BASICFINALDESTINATION>")
        # 1.442: transport ke baaki chaar field bhi - LR, e-way bill, gaadi,
        # transporter ID. Demo data, asli kitaab nahi.
        body.append("<LRNO>LR-4471</LRNO>")
        body.append("<EWAYBILLNO>731104982211</EWAYBILLNO>")
        body.append("<VEHICLENUMBER>DL01AB1234</VEHICLENUMBER>")
        body.append("<TRANSPORTERID>07AAACB1234C1Z5</TRANSPORTERID>")
    if MOCK_ROW_AMT == "balance":
        # 1.172: Rajiv ke Tally me register ki row me voucher ka amount nahi,
        # party ka chalta balance aata hai (51 receipts = 41,48,52,536 jab
        # poora book 2,83,23,144.86 ka hai). Is shakal ko pakadne ke liye.
        body.append("<AMOUNT>4148525.36</AMOUNT>")
    for name, amount, dr in lines:
        body.append('<ALLLEDGERENTRIES.LIST><LEDGERNAME>%s</LEDGERNAME>'
                    '<ISDEEMEDPOSITIVE>%s</ISDEEMEDPOSITIVE><AMOUNT>%s%.2f</AMOUNT>'
                    '</ALLLEDGERENTRIES.LIST>' % (esc(name), "Yes" if dr else "No", "-" if dr else "", amount))
    for item, qty, unit, rate, value in items:
        body.append('<INVENTORYENTRIES.LIST><STOCKITEMNAME>%s</STOCKITEMNAME>'
                    '<ISDEEMEDPOSITIVE>No</ISDEEMEDPOSITIVE><AMOUNT>%.2f</AMOUNT>'
                    '<ACTUALQTY>%s %s</ACTUALQTY><RATE>%.2f/%s</RATE>'
                    '</INVENTORYENTRIES.LIST>' % (esc(item), value, qty, unit, rate, unit))
    body.append("</VOUCHER>")
    return "".join(body)


def daybook(from_ymd, to_ymd):
    rows = []
    for v in VOUCHERS:
        no, date, vtype, lines, items = v[0], v[1], v[2], v[3], v[4]
        party = v[5] if len(v) > 5 else ""
        if from_ymd and date < from_ymd:
            continue
        if to_ymd and date > to_ymd:
            continue
        if MOCK_VCH_LINES:
            # Rajiv ke Tally wali shakal: Day Book ek voucher ki ek row nahi,
            # har ledger line ki alag row deta hai. App ko ek hi voucher ek hi
            # baar ginna hai (dedup.go), warna Receipts ka jod poore book ke
            # jod se bada ho jaata hai.
            for _ln in lines:
                rows.append(voucher_xml(no, date, vtype, lines, items, party))
        else:
            rows.append(voucher_xml(no, date, vtype, lines, items, party))
    if MOCK_EXTRA == "outside":
        # 1.139 ka teesra fixture: ek server jo range ka khayal nahi karta aur
        # jo bhi maanga jaye, uske saath do period ke bahar ke voucher bhi
        # bhej deta hai. App ko inhe apne dam par girana hai.
        rows.append(voucher_xml("OLD/001", "20260315", "Receipt",
                                [("Sample Bank", 99000.00, True), ("Debtor One", 99000.00, False)], [], "Debtor One"))
        rows.append(voucher_xml("NEW/001", "20270510", "Receipt",
                                [("Sample Bank", 77000.00, True), ("Debtor One", 77000.00, False)], [], "Debtor One"))
    return env("".join(rows))


def register(vtypes, from_ymd, to_ymd):
    rows = []
    for v in VOUCHERS:
        no, date, vtype, lines, items = v[0], v[1], v[2], v[3], v[4]
        party = v[5] if len(v) > 5 else ""
        if vtype not in vtypes:
            continue
        if from_ymd and date < from_ymd:
            continue
        if to_ymd and date > to_ymd:
            continue
        rows.append(voucher_xml(no, date, vtype, lines, items, party))
    return env("".join(rows))


def dsp_rows(rows):
    """Tally's report display shape: name block, then amount block."""
    out = []
    for name, amount in rows:
        out.append('<DSPACCINFO><DSPACCNAME><DSPDISPNAME>%s</DSPDISPNAME></DSPACCNAME>'
                   '<DSPINFO><DSPCLAMT>%.2f</DSPCLAMT></DSPINFO></DSPACCINFO>' % (esc(name), amount))
    return ('<ENVELOPE><HEADER><VERSION>1</VERSION><STATUS>1</STATUS></HEADER><BODY><DATA>' +
            "".join(out) + '</DATA></BODY></ENVELOPE>')


def stock_summary():
    out = []
    for name, qty, rate, value in STOCK:
        out.append('<DSPACCINFO><DSPACCNAME><DSPDISPNAME>%s</DSPDISPNAME></DSPACCNAME>'
                   '<DSPSTKINFO><DSPSTKCL><DSPCLQTY>%s</DSPCLQTY><DSPCLRATE>%.2f</DSPCLRATE>'
                   '<DSPCLAMTA>%.2f</DSPCLAMTA></DSPSTKCL></DSPSTKINFO></DSPACCINFO>'
                   % (esc(name), qty, rate, value))
    return ('<ENVELOPE><HEADER><VERSION>1</VERSION><STATUS>1</STATUS></HEADER><BODY><DATA>' +
            "".join(out) + '</DATA></BODY></ENVELOPE>')


def company_xml():
    return ('<ENVELOPE><HEADER><VERSION>1</VERSION><STATUS>1</STATUS></HEADER><BODY><DATA><COLLECTION>'
            '<COMPANY NAME="%s"><NAME>%s</NAME><STARTINGFROM>%s</STARTINGFROM>'
            '<ENDINGAT>%s</ENDINGAT></COMPANY></COLLECTION></DATA></BODY></ENVELOPE>'
            % (esc(COMPANY), esc(COMPANY), PERIOD_FROM, PERIOD_TO))


MONTHS = {"jan": "01", "feb": "02", "mar": "03", "apr": "04", "may": "05", "jun": "06",
          "jul": "07", "aug": "08", "sep": "09", "oct": "10", "nov": "11", "dec": "12"}


def tdate(text):
    """Tally sends dates as 1-Apr-2026; also accept 20260401."""
    t = str(text).strip()
    m = re.match(r"(\d{1,2})-([A-Za-z]{3})-(\d{4})", t)
    if m and m.group(2).lower() in MONTHS:
        return m.group(3) + MONTHS[m.group(2).lower()] + m.group(1).zfill(2)
    d = re.sub(r"[^0-9]", "", t)
    return d[:8] if len(d) >= 8 else ""


def ymd(text):
    m = re.search(r"<SV(FROM|TO|CURRENT)DATE[^>]*>([^<]*)</SV", text, re.I)
    if not m:
        return ""
    d = re.sub(r"[^0-9]", "", m.group(2))
    return d[:8] if len(d) >= 8 else ""



def tb_rows(rows):
    """Trial Balance export ki asli shakal: DSPACCNAME/DSPDISPNAME aur
    DSPCLDRAMT/DSPCLCRAMT (jo hamara parser padhta hai)."""
    out = []
    for name, amt in rows:
        dr = amt if amt >= 0 else 0.0
        cr = -amt if amt < 0 else 0.0
        out.append('<DSPACCINFO><DSPACCNAME><DSPDISPNAME>%s</DSPDISPNAME></DSPACCNAME>'
                   '<DSPINFO><DSPCLDRAMTA>%.2f</DSPCLDRAMTA><DSPCLCRAMTA>%.2f</DSPCLCRAMTA></DSPINFO></DSPACCINFO>'
                   % (esc(name), dr, cr))
    return ('<ENVELOPE><HEADER><VERSION>1</VERSION><STATUS>1</STATUS></HEADER><BODY><DATA>'
            + "".join(out) + '</DATA></BODY></ENVELOPE>')


def group_rows(with_balance=False):
    """GROUP blocks. with_balance adds CLOSINGBALANCE, the way Tally answers a
    Group collection that asks for it: the sum of the ledgers sitting directly
    under that group. A fixture figure, written down in ANSWERS.md."""
    gs = GROUPS
    if MOCK_CUSTOM_GROUPS:
        gs = [(sub, par) for sub, par in CUSTOM.values()]
        prim = []
        for sub, par in CUSTOM.values():
            for n, p in GROUPS:
                if n == par and (par, p) not in prim:
                    prim.append((par, p))
        gs = gs + prim
    if MOCK_GROUPS == "orphan":
        # 1.139 ka fixture: ledger ne group "Indirect Expenses" bheja, par
        # Tally ki group list me wo group hi nahi - yani unresolved.
        gs = [(n, p) for n, p in GROUPS if n != "Indirect Expenses"]
    out = []
    for n, par in gs:
        close = ""
        if with_balance:
            tot = sum(c for nm, g, o, c in LEDGERS if g == n)
            close = "<CLOSINGBALANCE>%s</CLOSINGBALANCE>" % _fmt(tot)
        out.append('<GROUP NAME="%s"><PARENT>%s</PARENT>%s</GROUP>' % (esc(n), esc(par), close))
    return coll(out)


def is_fetch_collection(body, typ):
    """1.140: a COLLECTION defined in the request with this TYPE, whatever it
    is called - the shape the working tools send (COLLECTION + FETCH)."""
    low = body.lower()
    return ("<collection" in low and ("<type>%s</type>" % typ.lower()) in low
            and "<fetch>" in low)


def answer(body):
    low = body.lower()
    nm = ""
    m = re.search(r"<ID>([^<]*)</ID>", body, re.I)
    if m:
        nm = m.group(1).strip()
    key = nm.replace(" ", "").lower()
    is_coll = "<TYPE>Collection</TYPE>" in body or "<TYPE>COLLECTION</TYPE>" in body
    f, t = "", ""
    mf = re.search(r"<SVFROMDATE[^>]*>([^<]*)</SVFROMDATE>", body, re.I)
    mt = re.search(r"<SVTODATE[^>]*>([^<]*)</SVTODATE>", body, re.I)
    mc = re.search(r"<SVCURRENTDATE[^>]*>([^<]*)</SVCURRENTDATE>", body, re.I)
    if mf:
        f = tdate(mf.group(1))
    if mt:
        t = tdate(mt.group(1))
    if not t and mc:
        t = tdate(mc.group(1))
    if not f and mc:
        f = t

    if MOCK_NO_TB and key.replace(" ", "").lower() in ("trialbalance",):
        return env("")
    if key == "ledger" and not is_coll:
        # 1.160: ek ledger ka poora record - PARENT ke saath.
        mln = re.search(r"<LEDGERNAME>([^<]*)</LEDGERNAME>", body, re.I)
        want = (mln.group(1).strip() if mln else "")
        for name, group, opening, closing in LEDGERS:
            if name.lower() == want.lower():
                return env('<LEDGER NAME="%s" RESERVEDNAME=""><PARENT>%s</PARENT>'
                           '<CLOSINGBALANCE>%s</CLOSINGBALANCE></LEDGER>'
                           % (esc(name), esc(group), _fmt(closing)))
        return env("")
    if key == "listofcompanies":
        return company_xml()
    # 1.140: COLLECTION + FETCH - naam koi bhi ho, TYPE se pehchano.
    if is_fetch_collection(body, "Group"):
        return group_rows(with_balance=("<CLOSINGBALANCE" in body.upper() or "ClosingBalance" in body))
    if is_fetch_collection(body, "Ledger"):
        # 1.160: FETCH me ClosingBalance maanga gaya hai to balance bhi do -
        # asli Tally isi tarah deta hai. Na maanga ho to sirf naam.
        # MOCK_BS: asli Tally closing balance deta hai chahe FETCH me field ka
        # naam alag likha ho - Balance Sheet ko kabhi bharne hi nahi diya, wahi
        # gap yahan band hota hai.
        want_bal = ("ClosingBalance" in body) or bool(os.environ.get("MOCK_BS"))
        return ledgers_collection(with_balances=want_bal, with_groups=(MOCK_GROUPS != "none"))
    if key == "listofgroups":
        gs = GROUPS
        if MOCK_GROUPS == "orphan":
            # 1.139 ka fixture: ledger ne group "Indirect Expenses" bheja, par
            # Tally ki group list me wo group hi nahi - yani unresolved.
            gs = [(n, p) for n, p in GROUPS if n != "Indirect Expenses"]
        return coll(['<GROUP NAME="%s"><PARENT>%s</PARENT></GROUP>' % (esc(n), esc(p)) for n, p in gs])
    if key in ("listofledgers", "listofaccounts"):
        # 1.160: asli Tally ka built-in "List of Accounts" sirf naam deta hai.
        return ledgers_collection(with_balances=(not MOCK_BUILTIN_NO_BAL), with_groups=(MOCK_GROUPS != "none"))
    if key == "listofvouchertypes":
        return coll(['<VOUCHERTYPE NAME="%s"/>' % esc(v) for v in
                     ["Receipt", "Payment", "GST INVOICE", "Purchase"]])
    if key == "listofstockitems":
        return coll(['<STOCKITEM NAME="%s"><PARENT>Sample Group</PARENT><BASEUNITS>BAG</BASEUNITS></STOCKITEM>'
                     % esc(n) for n, _, _, _ in STOCK])
    if key == "listofstockgroups":
        return coll(['<STOCKGROUP NAME="Sample Group"><PARENT>Primary</PARENT></STOCKGROUP>'])
    if key == "listofunits":
        return coll(['<UNIT NAME="BAG"><SYMBOL>BAG</SYMBOL></UNIT>'])
    if key == "daybook" or (is_coll and key == "daybook"):
        return daybook(f, t)
    if key in ("salesregister", "salesregisterparty"):
        return register({"GST INVOICE"}, f, t)
    if key in ("purchaseregister", "purchaseregisterparty"):
        return register({"Purchase"}, f, t)
    if key == "ledgervouchers":
        return env("")
    if MOCK_SHORT_TB and key == "trialbalance":
        # Sirf chaar group, apne jod ke saath - jaisa Tally ka report summary
        # deta hai. Ledger wali poori list nahi.
        out = []
        for g, _p in GROUPS[:4]:
            tot = sum(c for _n, gg, _o, c in LEDGERS if gg == g)
            out.append((g, tot))
        return tb_rows(out)
    if MOCK_NO_REG and key in ("salesregister", "purchaseregister", "salesregisterparty", "purchaseregisterparty"):
        return env("")
    if key == "trialbalance":
        # LEDGERS ke chaar hisse hain: naam, group, opening, closing. Closing ka
        # nishaan hi taraf batata hai (Dr positive, Cr negative) - wahi Tally ka
        # riwaz hai. Pehle galti se opening uthaya ja raha tha aur har row
        # ulti ho jaati thi.
        return dsp_rows([(n, c) for n, _, _o, c in LEDGERS])
    if key in ("billsreceivable", "billspayable"):
        # 1.162: Tally ki apni Outstanding report - BILLFIXED (party, bill, date)
        # aur BILLCL (baaki rakam). Debtors ke liye teen bill, ek purana.
        if MOCK_BILLS:
            debtor = (key == "billsreceivable")
            if debtor:
                bills = [("Debtor One", "INV-101", "01-Oct-26", 50000.0),
                         ("Debtor One", "INV-118", "20-Nov-26", 24000.0),
                         ("Debtor One", "INV-130", "10-Dec-26", 10000.0),
                         ("Debtor Two", "INV-129", "12-Dec-26", 16000.0)]
            else:
                # 1.427: do bill - ek 45 din se purana (MSME alert ke liye),
                # jod wahi 2,21,000.00. ANSWERS.md me jawab likhe hain.
                bills = [("Creditor One", "PUR-70", "01-Oct-26", 100000.0),
                         ("Creditor One", "PUR-77", "15-Nov-26", 121000.0)]
            out = []
            for party, ref, dt, amt in bills:
                out.append('<BILLFIXED><BILLDATE>%s</BILLDATE><BILLREF>%s</BILLREF>'
                           '<BILLPARTY>%s</BILLPARTY></BILLFIXED><BILLCL>%.2f</BILLCL>'
                           % (dt, esc(ref), esc(party), amt))
            return env("".join(out))
        return env("")
    if key in ("groupsummary", "balancesheet"):
        return dsp_rows([(n, c) for n, _, _o, c in LEDGERS])
    if key == "stocksummary":
        return stock_summary()
    return env("")


class Handler(BaseHTTPRequestHandler):
    def do_POST(self):
        n = int(self.headers.get("Content-Length", "0"))
        body = self.rfile.read(n).decode("utf-8", "replace")
        out = answer(body)
        data = out.encode("utf-8")
        ctype = "text/xml; charset=utf-8"
        if MOCK_NASTY and "enc" in MOCK_NASTY and "<ID>List of Companies</ID>" in body:
            # 1.142: kuch Tally versions company collection UTF-16LE BOM me dete hain
            data = out.encode("utf-16")
            ctype = "text/xml; charset=utf-16"
        self.send_response(200)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def log_message(self, fmt, *args):
        pass


if __name__ == "__main__":
    srv = HTTPServer(("127.0.0.1", PORT), Handler)
    sys.stderr.write("dummy Tally on %d, company %s, mode %s\n" % (PORT, COMPANY, MOCK_OPEN))
    srv.serve_forever()
