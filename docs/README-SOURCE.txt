MUNIMJI 1.147 - SOURCE PACKAGE

WHAT IS IN THIS ZIP
  Munimji-1.147-source/                     the full source tree that produced 1.147
  Munimji-1.147-source/build/Munshi-1.147.exe
                                             the exact Windows build that was tested,
                                             so it can be run without compiling.
                                             The only compiled file in the zip.

This snapshot was taken at the moment of the build, not reconstructed afterwards.
The tree had not changed between building the exe and copying it here.

HOW TO BUILD
  Windows:  set GOOS=windows & set GOARCH=amd64
            go build -ldflags="-s -w -H=windowsgui" -o Munshi.exe .
  Linux:    go build -o munshi .
  Go 1.26 or newer, no third-party modules (go.mod has no requires).

HOW TO RUN THE TESTS
  go test ./...
  Self-contained: fake Tally replies inside the test files, temporary data folders.
  They never talk to a real Tally and never touch a real book.

WHERE EACH CHANGE LIVES

  Balance guard (1.146)
    main.go      "collectionTooBig" is the 500-ledger rule; the block just above
                 the Trial Balance assignment rejects an export carrying fewer
                 than half the ledgers in the list, logs one line, and keeps the
                 ledger list's own closing balances.
    trialbal.go  namesWithoutBalances, and EXPLODEFLAG on the Trial Balance request.

  Register skip (1.146)
    main.go      inside the reports loop: Sales Register and Purchase Register are
                 not asked for when the Day Book already carried the vouchers.
    proven.go    REG_SKIPPED, so the line is written once per sync.

  Group line can never go missing (1.147)
    proven.go    ensureGroupsLine()
    main.go      called just before the sync log is written.

  Ledger group coverage (1.147)
    main.go      the "N of M ledgers in the list carry a group; without one, for
                 example: ..." line, right after the group fill loop.

  .DESC suffix fix (1.145)
    reply.go     udfName() strips .DESC / .LIST / a trailing " DESC" before a UDF
                 name is used, on voucher fields and item fields.
    ui.html      udfNorm() strips the same suffixes when matching.

  GST v1 scope (1.145)
    ui.html      the GST card's description and the one line saying B2C summary
                 and HSN summary are not covered; the two sections are not drawn.

  Ask AI rename (1.144)
    phone/index.html, README-ENGLISH.txt, README-HINDI.txt, i18n.go, probe.go, server.go

  Earlier, still in this tree
    ledgergroups.go  the group read as a plain COLLECTION with FETCH, the parent
                     expression, parentIsRoot, markUnresolvedParents
    tdlaudit.go      the pre-send check on every TDL expression
    fixtures139_test.go, fetchgroup_test.go, udffields_test.go, udfbill_test.go,
    udfsuffix_test.go, sideof_test.go, entities_test.go   the fixtures
    dummybooks/      the fake Tally and its books, with MOCK_GROUPS, MOCK_EXTRA,
                     MOCK_UDF (including "desc"), MOCK_NASTY, MOCK_BIGBOOK,
                     MOCK_NO_TB, MOCK_SHORT_TB, MOCK_NO_REG

WHAT IS NOT IN THIS ZIP, AND WHY
  - The Firebase web config hardcoded in fbcloud.go (apiKey, authDomain,
    projectId, storageBucket, messagingSenderId, appId). In this zip those are
    empty strings, so it compiles and runs and keeps data on the PC; the cloud
    copy stays off until values are entered in Settings. This is the only
    difference from the tree that built the exe, and it changes no behaviour
    except the cloud default.
  - The user's own invoice details (firm name, address, FSSAI, GSTIN, bank,
    logo, QR, signature): by design never compiled in, read from the data
    folder on the PC at print time.
  - Any real books data. The dummy books use neutral names and their own figures.
  - The compiled binary that sits in my working folder, and a notes file of mine.
