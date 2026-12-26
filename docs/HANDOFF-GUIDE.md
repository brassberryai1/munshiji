# Munshiji Handoff Guide: बाकी काम, किसे दें, कैसे करें, कैसे जाँचें

यह guide किसी भी नए developer या AI के लिए है। इसमें तीन बातें हैं: (1) यह आदमी काम कर पाएगा या नहीं, उसकी जाँच; (2) हर pending काम के तय (prescribed) steps; (3) हर काम की 4 बार जाँच, demo company पर भी।

---
## 0. क्या यह हो सकता है? हाँ।
- **Demo company repo में ही है:** `src/dummybooks/mock-tally.py` एक नकली Tally है (company "Sample Traders", port 9000)। इसके हर आँकड़े का सही जवाब `src/dummybooks/ANSWERS.md` में पहले से लिखा है। इसलिए हर नतीजा अंदाज़े से नहीं, लिखे हुए जवाब से मिलाया जा सकता है।
  - `python3 src/dummybooks/mock-tally.py`
  - `MOCK_OPEN=withheld` या `MOCK_GROUPS=none` से गड़बड़ वाले हालात भी जाँचे जा सकते हैं।
- **असली Tally, मुफ़्त:** TallyPrime Educational Mode (बिना license) में demo company बनाकर कुछ vouchers डालें और app को उससे जोड़ें। Educational mode में सिर्फ कुछ तारीखों पर entry होती है, पर sync और reports जाँचने के लिए काफ़ी है।
- **Cloud वाली company:** TallyPrime को किसी cloud server (Tally on Cloud / AWS / Windows VPS) पर चलाकर उसकी demo company से जाँच हो सकती है। यह पैसे वाली hosting है, और फैसला owner का है।
- **जिसका sandbox नहीं है:** GST portal का GSTR-2B sandbox नहीं मिलता। इसके लिए portal के format वाली नकली JSON `src/testdata/` में रखें (असली GSTIN नहीं), और आखिर में owner की एक असली 2B file से जाँच करें।

---
## 1. यह आदमी काम कर पाएगा या नहीं (Eligibility Test, लगभग 3 घंटे)
काम देने से पहले ये 6 practical tasks कराएँ। हर task pass/fail है।

| # | Task | Pass तब माना जाएगा जब | क्या परखता है |
|---|------|------------------------|---------------|
| T1 | Repo clone करें, `src/` में `go vet ./...`, `go test ./...`, `go test -tags write ./...` चलाएँ | तीनों हरे हों, और output की screenshot दे | Go setup |
| T2 | `mock-tally.py` चलाकर app को उससे sync करें | Dashboard का Sales और Cash `ANSWERS.md` से बिल्कुल मिलें | Tally sync की समझ |
| T3 | Windows exe बनाएँ (AGENTS.md section 4 की command) | exe खुले और version 1.425 दिखाए | Build |
| T4 | छोटा बदलाव: Alerts card की किसी row का text PC (`src/ui.html`) और phone (`src/phone/index.html`) दोनों में बदलें, फिर `sync-root.sh` चलाएँ | दोनों जगह बदले, root copy भी बदले, tests हरे रहें | PC + phone नियम |
| T5 | `eveText` में जानबूझकर डाला गया एक bug ढूँढें (reviewer डाले, जैसे `days === 1` को `days === 2` करे) | `eve_drift_test.go` चलाकर bug पकड़े और ठीक करे | Debugging, tests |
| T6 | `sh scripts/leak-check.sh` चलाएँ, फिर किसी file में नकली GSTIN डालकर दोबारा चलाएँ | दूसरी बार check fail हो, और वह बताए क्यों | Security की समझ |

**फैसला कैसे करें:**
- 6/6: पूरा काम दिया जा सकता है (A से J तक)।
- 4 या 5 (T1, T2, T4 ज़रूर pass): सिर्फ छोटे काम (A, B, C, H, I)।
- 3 या उससे कम: काम न दें।

**ज़रूरी skills:** Git/GitHub, Go, vanilla JavaScript + HTML/CSS (कोई framework नहीं), Node.js (सिर्फ tests के लिए), Tally (vouchers, ledgers, XML), GST की बुनियादी समझ (GSTR-1/2B/3B, ITC)। काम D और G के लिए Tally XML का अनुभव ज़रूरी है।

---
## 2. नियम जो कभी नहीं टूटते
1. पहले `AGENTS.md`, `docs/PENDING.md` और सबसे नया "Pending after ..." issue पढ़ें। Owner को बताएँ कि अगला काम क्या है और पूछें कि कौन सा करना है।
2. PC (`src/ui.html`) और phone (`src/phone/index.html`) में एक साथ बदलाव करें। Shared JS दोनों pages में हूबहू एक जैसा हो।
3. Phone में बदलाव सिर्फ `src/phone/` में करें, फिर `./src/phone/sync-root.sh` चलाएँ।
4. Token, password, असली GSTIN, PAN, phone नंबर या `hisab-data*.json` कभी commit न करें।
5. Shipped exe read-only build है और Tally में कुछ नहीं लिखता।
6. Exe GitHub Release पर जाता है, git में कभी नहीं।
7. हर release में version इन सब जगह बढ़ाएँ: `src/build.go`, phone page (BUILD comment, `var BUILD`, footer), `src/phone/sw.js`, `src/phone/version.json`, `update.json`।
8. लगभग 90% limit पर नया काम शुरू न करें। सिर्फ tests pass करने वाला code push करें, `PENDING.md` update करें और "Pending after <ver> (<sha>)" issue खोलें।

---
## 3. हर काम का तय तरीका (Prescribed Workflow)
1. **Plan:** issue पर लिखें कि कौन सी files और functions बदलेंगे और कौन सा test जुड़ेगा। Reviewer ठीक कहे, तब शुरू करें।
2. **Pure function पहले:** हिसाब वाला code DOM के बिना अलग function में लिखें (जैसे `g2bMatch`, `eveText`, `alCash`), ताकि node में test हो सके।
3. **Test:** `src/<नाम>_drift_test.go` बनाएँ जो PC और phone दोनों की copy चलाए। उसमें happy path, कम से कम एक failure path (खाली data, खराब file, sync नहीं) और edge case हों।
4. **UI:** PC card और phone screen बनाएँ। Touch पर भी वही हो जो mouse hover पर होता है।
5. **Version bump, फिर `sync-root.sh`।**
6. **4-pass जाँच** (section 4)।
7. **Release:** exe build करें, GitHub Release पर डालें, फिर `update.json` में exe_url, sha256 और size भरें।
8. **Docs:** `PENDING.md` में tick लगाएँ (commit और version के साथ), और "Where the last session stopped" दोबारा लिखें।

---
## 4. चार बार जाँच (4-Pass Verification), हर काम पर ज़रूरी
हर pass का नतीजा issue में screenshot या log के साथ लिखें। एक भी pass fail हो तो पूरा काम दोबारा Pass 1 से जाँचें।

**Pass 1: Automatic (machine)**
- [ ] `go vet ./...` और `go vet -tags write ./...`
- [ ] `go test -count=1 ./...` और `go test -count=1 -tags write ./...`
- [ ] `gofmt -l src` खाली आए
- [ ] Windows build बने
- [ ] `sh scripts/leak-check.sh` में "clean" आए
- [ ] `checkjs_test.go` pass हो (दोनों pages का JS syntax)

**Pass 2: Demo company (mock-tally)**
- [ ] `mock-tally.py` चलाकर sync करें
- [ ] नई screen के आँकड़े `ANSWERS.md` से हाथ से मिलाएँ। नया आँकड़ा हो तो पहले `ANSWERS.md` में सही जवाब लिखें, फिर मिलाएँ
- [ ] गड़बड़ वाले हालात भी चलाएँ: `MOCK_OPEN=withheld`, `MOCK_GROUPS=none`, और sync बीच में बंद करना

**Pass 3: UI और error states (PC + phone)**
- [ ] PC: Chrome और Edge, 1366px और 1920px
- [ ] Phone: Android Chrome, iPhone Safari, 360px चौड़ाई, दोनों themes (1.172 और Atelier)
- [ ] Touch: पहले tap पर आँकड़ा दिखे, दूसरे tap पर screen खुले
- [ ] Error states: sync नहीं हुआ, खाली data, गलत file, इंटरनेट बंद। हर जगह साफ़ message आए, खाली screen या JS error नहीं
- [ ] Browser console में कोई लाल error नहीं
- [ ] Text कटे नहीं, horizontal scroll न हो (जब तक table न हो), ₹ का format सही हो
- [ ] Privacy blur (eye button) नई रकमों पर भी काम करे

**Pass 4: असली Tally + दूसरे व्यक्ति की जाँच**
- [ ] TallyPrime Educational demo company या cloud Tally से fresh sync करें, और 3 आँकड़े Tally की अपनी report से मिलाएँ
- [ ] कोई दूसरा व्यक्ति (reviewer, या दूसरा AI) diff पढ़े और Pass 2 व 3 खुद दोहराए
- [ ] Owner की मंज़ूरी के बाद ही `PENDING.md` में [x] लगे

**Fail होने पर:** bug को issue में steps के साथ लिखें, test में वह case जोड़ें (ताकि वापस न आए), ठीक करें, और Pass 1 से दोबारा शुरू करें।

---
## 5. Pending काम: हर काम का card
हर card में: कितनी skill चाहिए, कौन सी files, steps, error checks, "हो गया" कब माना जाएगा, और कहाँ जाँचना है।

### A. 1.425 exe की GitHub Release (आसान, 30 मिनट)
- **Files:** `update.json`
- **Steps:** `src/` में `GOOS=windows GOARCH=amd64 go build -ldflags="-s -w -H=windowsgui" -o ../Munshi-1.425.exe .` → `gh release create v1.425 ../Munshi-1.425.exe --target <1.425 commit>` → `sha256sum` और size निकालें → `update.json` में version, exe_url, sha256, size और notes भरें
- **Error check:** URL browser में खोलें तो download हो। sha256 मिलाएँ। पुराने 1.423 exe में "Update" दबाएँ तो वह 1.425 पर आ जाए
- **हो गया जब:** पुराना exe खुद update हो जाए
- **जाँच:** Windows PC

### B. CI में leak-check (आसान, 15 मिनट)
- **Files:** `.github/workflows/ci.yml`
- **Steps:** `actions/checkout` के बाद यह step जोड़ें: `name: leak check`, `working-directory: .`, `run: sh scripts/leak-check.sh`
- **जरूरत:** token में Workflows: Read and write, या github.com पर हाथ से edit
- **Error check:** एक test branch पर नकली GSTIN डालें। CI लाल होना चाहिए। फिर branch delete करें
- **हो गया जब:** main पर CI हरा हो और test branch पर लाल

### C. Device checks, 1.409 से 1.425 (QA, 1 दिन)
- **Skill:** manual testing। चाहिए: Windows PC, Android, iPhone, Tally
- **Steps:** `PENDING.md` की हर "Check 1.4xx" line को test case मानें और Pass 3 की checklist से चलाएँ
- **Output:** हर version पर pass/fail वाली table, और fail पर screenshot के साथ issue
- **हो गया जब:** सब pass हों, या हर fail का issue बन चुका हो

### D. Tally से credit limit + Block Entry (कठिन, 2 से 3 दिन)
- **Skill:** Go, Tally XML, JS
- **Files:** `src/main.go` / `src/reply.go` (ledger sync), `src/phone/index.html` (`partyDueWarn`, `paintPartyWarn`), `src/dummybooks/mock-tally.py`, `ANSWERS.md`
- **Steps:**
  1. Live Tally पर एक ledger में credit limit डालें और XML में tag का नाम देखें (`CREDITLIMIT`?)
  2. Go में यह tag पढ़कर sync JSON में party के साथ भेजें
  3. Mock Tally में भी यह tag डालें, और `ANSWERS.md` में सही जवाब लिखें
  4. Phone के Sales bill पर limit पार होते ही लाल warning दिखाएँ
  5. Block Entry सिर्फ काम F (Admin PIN) के बाद करें
- **Error check:** limit 0 हो, tag न आए, या limit negative हो, तीनों हालात में crash न हो और गलत warning न दिखे
- **Test:** Go unit test (नमूना XML के साथ) और JS drift test
- **हो गया जब:** demo company और live Tally दोनों पर warning सही रकम पर दिखे

### E. GSTR-2B: असली file से जाँच + CDNRA (मध्यम, 1 दिन)
- **Skill:** GST (2B JSON format), JS
- **Files:** `src/ui.html`, `src/phone/index.html` (`g2bRead`, `g2bMatch`, `g2bFind`), `src/g2b_drift_test.go`
- **Steps:** `g2bRead` में `cdnra` पढ़ें → CDNR जैसा loop बनाएँ जो पहले नए note नंबर से और फिर `ontnum` से match करे → summary और CSV में दिखाएँ
- **Error check:** खाली cdnra, typ गायब, गलत तारीख, या बहुत बड़ी file (5000+ rows) हो तो भी screen न अटके
- **Test:** नया probe जोड़ें। B2B, CDNR और B2BA के पुराने नतीजे बिल्कुल न बदलें
- **हो गया जब:** owner की असली 2B file पर ITC के totals portal के summary से मिलें

### F. Staff roles + Admin PIN (कठिन, 3 से 4 दिन)
- **Skill:** Go, JS, security की बुनियादी समझ
- **Structure:** roles Owner / Accountant / Salesman / CA। Permissions JSON: `canViewPnL`, `canViewBank`, `canApproveQueue`, `parties[]`
- **PIN:** 4 से 6 अंक, salt + hash करके रखें (plain कभी नहीं), 5 गलत कोशिशों पर 5 मिनट lock
- **Files:** settings वाली file user के PC पर `privateDir()` में (repo में नहीं), हर screen पर permission check, PIN screen PC और phone दोनों पर
- **Error check:** PIN भूल जाए तो owner reset कर सके। Salesman URL बदलकर P&L न खोल सके (server side पर भी check हो)
- **हो गया जब:** हर role से login करके देखा जाए कि हर screen पर सही चीज़ दिखती या छुपती है

### G. Bank auto-match (BRS) (कठिन, 3 दिन)
- **Skill:** Go, bank statement (CSV/PDF) पढ़ना, matching logic
- **Files:** `src/bankscan.go` (पहले से statement पढ़ता है), नया pure matching function, PC card, phone screen
- **Match rules:** रकम बराबर + तारीख ±3 दिन + cheque/UTR नंबर। हर line की status: matched / Tally में नहीं / bank में नहीं / रकम अलग
- **Error check:** दो एक जैसी रकमें एक ही दिन हों, गलत format का statement हो, या statement खाली हो
- **हो गया जब:** dummy statement पर नतीजे `ANSWERS.md` से मिलें और 2 असली banks (SBI, HDFC) के CSV चल जाएँ

### H. Party statement PDF + WhatsApp (मध्यम, 1 दिन)
- **Files:** PC में `outStmtPdf` पहले से है, phone पर वैसा ही बनाएँ
- **Steps:** ledger + खुले bills का PDF → `navigator.share` से भेजें, और वह न हो तो wa.me से
- **Error check:** 0 entries वाली party, 500+ entries (कई pages), हिंदी नाम
- **हो गया जब:** Android और iPhone से PDF WhatsApp पर पहुँच जाए

### I. Alerts: MSME 45 दिन, overdue पर ब्याज, reorder level (मध्यम, हर एक 1 दिन)
- **Files:** `pcAlertsPaint` / `phAlertsHTML`, settings, Go (Tally का MSME data / `ReorderLevel`)
- **Pattern:** `alerts_drift_test.go` (1.419) जैसा रखें
- **हो गया जब:** demo company में जानबूझकर डाले गए 45+ दिन वाले MSME bill और reorder level से नीचे वाला item alert में दिखें

### J. बड़े काम (पहले अलग plan, फिर owner की मंज़ूरी)
- Scheduled reminders (WhatsApp Cloud API / SMTP; खर्च और keys का फैसला owner करें)
- Quotation > Challan > Invoice (write build चाहिए)
- Salesman visit check-in

### K. Owner के फैसले पर रुके काम (बिना "हाँ" के हाथ न लगाएँ)
- Party portal की hosting
- Menu Studio design file (#4)
- Confirm Queue से Tally में लिखना
- Git history से पुरानी exe हटाना (force push)

---
## 6. हर काम के बाद report (issue में यही format)
```
काम: <A-K> | Version: 1.4xx | Commit: <sha>
Pass 1 (automatic): pass/fail + log
Pass 2 (demo company): कौन से आँकड़े मिलाए, नतीजा
Pass 3 (UI): devices की list, screenshots, मिले errors
Pass 4 (असली Tally + reviewer): किसने जाँचा, नतीजा
बाकी / जोखिम:
Owner मंज़ूरी: हाँ / नहीं
```
