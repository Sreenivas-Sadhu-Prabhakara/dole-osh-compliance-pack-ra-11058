# DOLE OSH Compliance Pack (RA 11058 / DO 252-25)

A working pack for a small Philippine manufacturer or fabrication shop that has to meet
DOLE occupational safety and health standards: what the shop's worker count and risk
classification require, training and certificate expiry, the hazard and risk register, an
append-only ledger of accidents and committee meetings, the reporting deadlines, and a
structured OSH programme template the shop completes.

One Go binary, standard library only, offline. Part of
[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/) — free tools for micro
and small businesses.

**Explainer:** <https://sreenivas-sadhu-prabhakara.github.io/dole-osh-compliance-pack-ra-11058/>

> ## Read this before you read anything else
>
> **This tool states no figure from the standards.** Republic Act No. 11058 and DOLE
> Department Order No. 252, Series of 2025 are real instruments and this tool names them.
> It does not state their numbers — not a worker-count threshold, not a training-hour
> figure, not a reporting window, not a penalty amount, not a per-day fine, not a section
> or rule number. Every figure ships **blank and unconfirmed**. You read it off your own
> copy, type it in, and record where you read it. Until you confirm it, everything derived
> from it is stamped **DRAFT**.
>
> That is deliberate and it is the whole design. A requirement list built from a number
> nobody checked is exactly what makes a shop believe it is compliant when it is not —
> and behind that belief are workers who are not protected.
>
> **It decides nothing and certifies nobody.** It counts days, compares counts against
> figures you supplied, and names the figure behind every answer. It is not a DOLE form,
> not a certification, and not legal advice.

## What it does

**Works out the requirement set from your own thresholds.** RA 11058 and DO 252-25 scale
what a workplace must have by how many workers it has and how its activities are
classified for risk: how many safety officers, how many first-aiders, who sits on the OSH
committee, which training tier each of them holds. You enter the requirement table from
your own copy of the standard — one row per worker-count range per risk classification —
and the tool matches your shop to a row, compares the row against what is on your
register, and says what is short.

It also tells you the thing a bare list cannot: **which threshold you are sitting under**.
Not "you need one safety officer" but "one more worker and the row changes to two, and
here is the boundary in your own table that does it". There is a what-if for the same
question before you take somebody on.

While the table is empty, the tool says **"this tool cannot tell you what is required —
that is this tool being empty, not you being compliant."** It will not fill the table in
for you, and it will not treat an empty table as an absence of requirements.

**Tracks training with certificate expiry.** Each certificate carries the hours printed on
it, the provider, and its own expiry. The board pairs every active worker against every
tier your requirement table names and reports one of three states — and keeps them apart:

- **recorded** — a certificate is on file, with its state (valid, expiring, expired)
- **not recorded** — no certificate on file. *That is a gap in the records. It is not a
  finding that the worker is untrained, and it is not a finding that the training was not
  needed.*
- **not applicable** — somebody recorded that the tier does not apply to this worker, and
  said why. An unexplained exemption is refused.

An expired certificate reads **"EXPIRED on 17 February 2026, 12 days ago"**. It never
reads as zero days left — an expired certificate carries no days-left figure at all. A
certificate is valid through the whole of its expiry date, so the expiry day itself reads
nought days left and is not yet expired; the day after, it is. A certificate with no
expiry date recorded is **"expiry not recorded"** and says the tool cannot tell whether it
is current — which is a different thing from a certificate deliberately recorded as
carrying none, with a reason.

**Keeps the hazard and risk register honestly.** An empty register reads
**"NO RISK ASSESSMENT RECORDED"** and says in as many words that this is *not* a finding
that there are no risks. A hazard written down with no likelihood, severity or date is
**"written down, NOT ASSESSED"** and carries no score — writing a hazard down is not
assessing it. A finding that an area was looked at and nothing was found is a *positive
claim* with a date and a named person against it, recorded separately, and it is the only
way "nothing found" appears anywhere in this tool.

The board also names **workers who started after the last assessment on the register** —
people the assessment on file never looked at — and **areas named somewhere in the tool
that carry neither an assessment nor a nothing-found finding**.

**Keeps accidents and committee meetings in an append-only ledger.** No edit path, no
delete path, no back-dating. A correction is a **new entry** that names the one it
supersedes and says why, and both stay in the ledger forever. Two dates are kept strictly
apart and labelled: the **recorded** time, from this machine's clock when the entry was
written, and the **event** date — what you say happened, which may be in the past and may
not be in the future. Every current view is replayed from the entries; nothing stores a
mutable current state.

**Works out the deadlines, and says when it cannot.** The WAIR filing deadline comes from
two parameters that are yours: how many days the window runs, and whether it counts from
the day the accident happened or from the end of that month. The figure read from the order in
force on the day of the accident is used, and the row names that order. With either missing, the row
reads **"THE FILING DEADLINE CANNOT BE WORKED OUT ... this is not a finding that no report
is due"**. Every alert names the parameter its deadline came from and whether that
parameter has been confirmed. Rows the tool cannot answer sort to the **top** of the
board, because that is the state most easily mistaken for fine.

DO 252-25 also wants a WAIR every month, even when nothing happened, and it wants DOLE told
of an accident within hours, before any written report. **The tool tracks neither.** It says
so on the Deadlines screen and beside each injury, death or dangerous occurrence not yet reported.

**Carries an OSH programme template — not a generated programme.** See below.

## The OSH programme: a template, not a document

RA 11058 and DO 252-25 require a written OSH programme and they specify what it has to
contain. **This tool does not hold that list and will not guess at it.** DO 252-25 comes with
programme templates of its own, Annex A for a micro establishment and Annex B for a small,
medium or large one. Your programme has to follow that template and be submitted to DOLE,
with a copy kept at the workplace. Use this tool to prepare it.

A document generated from a list the tool made up would look finished — headings, the
shop's name at the top, a tidy completion bar — and would be missing whatever the standard
requires that the tool never thought of. The gap would be found at the worst possible
moment.

So the tool ships a **structured template the shop completes**, section by section:

- The headings are **this tool's own working outline**, marked UNVERIFIED, and are *not*
  taken from the standard's list of required contents.
- Each section is marked **SOURCED** only once you have written it and recorded which
  provision you checked it against. A written section that nobody has checked renders
  **UNVERIFIED** on the screen and on the document.
- A section recorded as **not applicable** needs a reason. A section this tool shipped
  cannot be deleted — it is excluded with a reason instead, so the roll-up shows an
  exclusion rather than a hole.
- You add whatever your own copy requires that the outline is missing. That is the point
  of the exercise.

Every rendered copy opens with a banner saying it is not a DOLE-prescribed form, that the
headings are the tool's own, and that you must check it against your own copy before
relying on it. The banner is not optional and the layout lives in exactly one file
(`internal/osh/program.go`). Even a fully completed template says plainly that completion
is this tool's own test and **not** a finding that the programme satisfies the standard.

## Who it's for

Philippine MSME manufacturers, fabrication shops, machine shops and small plants that have
to meet DOLE occupational safety and health standards and have no safety department — the
shops where the person responsible for OSH is also the person running the floor, and where
the requirements are usually learned at an inspection or after an accident.

## The named rules it implements

| Instrument | What this tool does with it | What it does NOT do |
|---|---|---|
| **Republic Act No. 11058** — An Act Strengthening Compliance with Occupational Safety and Health Standards | Named throughout. Its structure drives what the tool tracks: safety officers, an OSH committee with minutes, a written OSH programme, mandatory training, periodic risk assessment, and the mandated reports. | States **no** section number, **no** penalty amount and **no** per-day fine. |
| **DOLE Department Order No. 252, Series of 2025** — the revised implementing rules and regulations of RA 11058, [in force since 16 May 2025](https://leglobal.law/2025/06/24/philippines-stricter-rules-safer-workplaces-tightening-of-occupational-safety-and-health-standards-under-do-252-25-or-the-revised-implementing-rules-and-regulations-of-r-a-no-11058/) in place of Department Order No. 198, Series of 2018. [Scan of the whole order](https://www.alburolaw.com/department-order-no-252-25-revised-implementing-rules-and-regulations-of-republic-act-no-1058-entitled-an-act-strengthening-compliance-with-occupational-safety-and-health-standards-and-providing/) | Named throughout. The requirement table, the training tiers and the reporting windows are the shapes it sets; **you** supply the figures from your own copy. The order sets them trade by trade; a trade with no section of its own uses the one for other establishments of its size. It counts contractors' workers too. | States **no** rule number, **no** threshold, **no** training-hour figure and **no** reporting deadline. The requirement table has no column for the nurse, dentist, physician and clinic the order asks for from certain sizes. |
| **Risk classification (low / medium / high)** | The three classification names the standards work in. The tool keys the requirement table off your classification. | Holds **no** list of which activities fall in which class and does **not** classify your establishment. You classify it from the standard's own list and record where you read it. |
| **Work Accident/Illness Report (WAIR)** | Named. The filing deadline is computed from the window length and count-from day you recorded, and every alert names both. | Invents **no** window length, **no** starting day and **no** form layout. Does **not** track the monthly WAIR or the first notice of an accident. |
| **Annual medical report and annual exposure data** | Named. Two reports, and DO 252-25 gives each its own due day. The tool keeps one date for both, computed from the month and day you recorded: use the earlier one. | Invents **no** due date. |
| **DOLE Labor Advisory No. 03, Series of 2026** — online filing of the Construction Safety and Health Program (CSHP), [announced March 2026](https://newswav.com/article/dole-streamlines-construction-safety-compliance-with-online-filing-A2603_3LCFZ4) | A note on the programme screen and in the programme document: a shop that also builds or installs on a site files a CSHP online with DOLE, free, before any construction starts, then prints it, briefs the workers and posts it. | Does **not** write or file a CSHP. The two news reports we read name different portals for this (`reports.dole.gov.ph`, which DO 252-25 names for the accident and annual reports, and [`cshp.dole.gov.ph`](https://www.dailyguardian.com.ph/blog/dole-takes-construction-safety-applications-online)), so ask your DOLE regional office which one to use. |

Every figure in the table above that the tool uses lives in **one file**,
`internal/osh/params.go`, with its own source note and confirmation. There is no second
copy anywhere, including in the interface.

## If you used this tool before 22 December 2026

It told you to read your figures off DO 198-18, which DO 252-25 had replaced on 16 May 2025. We have
not compared the two orders figure by figure, so the tool does not say which changed. Your records open unchanged. The tool
lists each figure, requirement table, risk classification and programme section you had confirmed, and
stamps what rests on it **DRAFT** until you check it against DO 252-25. If it is the same, one button
records that. If it is different, type the new one in: the old figure is kept, and an accident
before 16 May 2025 is still measured against it. DO 252-25 does not say which window applies to
an earlier accident reported later; that is this tool's reading. A citation that already names 252 is not
asked about. The figures export has one new column, at the end: `read from`.

## Install & run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
# build it once, then run the binary anywhere
go build -o dole-osh-compliance-pack-ra-11058 .
./dole-osh-compliance-pack-ra-11058

# or run it straight from the source directory
go run .

# choose a different port or data file
./dole-osh-compliance-pack-ra-11058 -addr 127.0.0.1:20606 -data ~/osh-records.json

# the checks
gofmt -l .      # must print nothing
go vet ./...
go test ./...
```

Then open <http://127.0.0.1:20606/>. It binds to the loopback address, so it is not
reachable from your network unless you deliberately change `-addr`.

**Start on the Figures and thresholds screen.** Open your own copy of RA 11058 and
DO 252-25, read the numbers off it, type them in, and record where you read each one.
Until you do, the tool will keep telling you it cannot say what is required of you. That
is not a bug to be worked around.

## Who can read your records

**The data file holds sensitive personal data about identified people**: employment
records, training records, medical examination dates and accident records, each linked to
a worker code and, inside the tool, to a name.

- It is **one JSON file** at the path given by `-data`, printed when the tool starts and
  shown in the interface.
- It is written **owner-readable only** (mode `0600`), and written atomically — to a
  temporary file in the same directory, then renamed into place — so an interrupted write
  cannot corrupt what you already had.
- **Exactly who can read it:** any process running as the operating-system user account
  that runs this tool, plus any administrator or `root` on this machine, plus anyone with
  physical access to an unencrypted disk or to your backups of that file. That is the
  whole of the access control. The tool has no accounts, no passwords and no per-user
  permissions, and it does not pretend to.
- If more than one person uses this machine under one account, they can all read it.
  Put it on an account only the people who should see worker medical and accident records
  can log into, and keep the backups of that one file as carefully as you would keep the
  paper.
- **No worker identifier appears in any filename.** Exports are named `osh-training.csv`,
  `osh-hazards.csv`, `osh-accidents.csv`, `osh-meetings.csv` and `osh-parameters.csv`; the
  programme is `osh-programme-template.txt`. A filename travels through directory
  listings, email subjects and backup indexes where nobody expects to find an identifier.
  Inside the files, the **worker code** — your own payroll reference, never a government
  number — is the only identifier. Worker names never leave the tool.
- The tool makes **no outbound network call of any kind**: no account, no telemetry, no
  analytics, no update check, no third-party script or font, and no connection to any
  DOLE system. The interface is embedded in the binary and talks only to the loopback
  address it is served from.
- `.gitignore` excludes `*-data.json` and every CSV. Never commit your records.

## Scope and accuracy — what it does NOT do

- **It does not tell you what RA 11058 or DO 252-25 require.** It does the arithmetic on
  figures you supplied from your own copy. Nothing in this repository is a statement of
  what the standards say.
- **It does not make anyone compliant, certified or eligible**, and it cannot. No output
  of this tool is a finding of compliance, and the tool says so on every screen that could
  be mistaken for one.
- **It states no penalty.** Not an amount, not a per-day figure, not a range. Where
  somebody has told you a number, read the standard.
- **It is not legal advice** and has not been settled by anyone qualified to give it.
- **It generates no official form.** The OSH programme output is this tool's own working
  template and says so on its face. Check it against the current prescribed requirements
  before you rely on it.
- **It does not hold the risk-classification list.** Which activities make an
  establishment low, medium or high risk is in the standards; you classify your own.
- **It does not file anything.** There is no connection to DOLE, no submission, and no
  tracking of a submission beyond the date and reference you type in yourself.
- **It does not check a training provider's accreditation.** Whether a provider is
  DOLE-accredited is a fact about the provider that this tool cannot verify and does not
  claim to.
- **It holds no documents.** No certificate, medical report or minute is uploaded or
  stored. Records carry a *reference* to where the paper is kept, in your own words.
- **It knows only what you typed in.** A worker you did not add, a hazard you did not
  record and an accident you did not enter cannot appear anywhere, and the tool says this
  rather than presenting an empty screen as a clean one.

## A related tool

A sibling Open MSME tool covers the same shape of problem in a different country under a
different Act: the
[PoSH Act Compliance Box](https://sreenivas-sadhu-prabhakara.github.io/posh-act-compliance-box/)
— the Internal Committee of a small Indian employer under the Sexual Harassment of Women
at Workplace (Prevention, Prohibition and Redressal) Act, 2013. India, workplace
harassment, committee composition and statutory clocks. There is no overlap in subject
matter and neither tool reimplements the other.

## Layout

```
main.go                      flags, embedded interface, loopback server
server.go                    stdlib net/http JSON API — no edit or delete route for the ledger
store.go                     one local JSON file, atomic owner-only write
internal/osh/params.go       EVERY figure, in one file, shipped blank and unconfirmed
internal/osh/date.go         calendar-day arithmetic, leap years, clamping
internal/osh/people.go       workers, the three-way Presence, the headcount
internal/osh/training.go     certificate expiry engine and the training board
internal/osh/requirements.go the band lookup, the shortfalls, the threshold crossing
internal/osh/hazards.go      the hazard register and its honest roll-up
internal/osh/ledger.go       the append-only accident and committee ledger
internal/osh/reports.go      deadlines and alerts, each naming its parameter
internal/osh/program.go      THE OSH programme template layout — one file, with its banner
internal/osh/register.go     the whole register, the overview, the exports
web/                         the local interface (embedded in the binary)
docs/                        the GitHub Pages explainer
```

## Licence

MIT. See [LICENSE](LICENSE).
