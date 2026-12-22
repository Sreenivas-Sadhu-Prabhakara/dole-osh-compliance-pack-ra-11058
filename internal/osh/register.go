package osh

import (
	"fmt"
	"sort"
	"strings"
)

// Register is everything the tool holds for one establishment: the figures the
// operator recorded, the people, the training certificates, the hazard
// register, the append-only ledger of accidents and committee meetings, and
// the OSH programme template.
//
// It holds employment records, training records, medical examination dates and
// accident records. All of that is sensitive personal data about identified
// people. It lives in one JSON file on the operator's own machine, written
// owner-readable only, and this tool makes no outbound network call of any
// kind. The README names exactly who can read that file.
type Register struct {
	Establishment Establishment `json:"establishment"`
	Params        Params        `json:"params"`
	Workers       []Worker      `json:"workers"`
	Certificates  []Certificate `json:"certificates"`
	Hazards       []Hazard      `json:"hazards"`
	ClearAreas    []ClearArea   `json:"clearAreas"`
	Ledger        Ledger        `json:"ledger"`
	Program       Program       `json:"program"`
	// AnnualFilings records the day the annual medical and exposure report for
	// a year was filed, keyed by the year it covers. A year absent from the
	// map means NOT FILED AS FAR AS THIS TOOL KNOWS.
	AnnualFilings map[int]Date `json:"annualFilings"`
}

// Establishment is who the register is about.
type Establishment struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	// RiskClass is one of RiskClasses, or empty for not recorded. This tool
	// does not classify an establishment and holds no list of which activities
	// fall in which class; the operator classifies their own from their own
	// copy of the standard and records where they read it.
	RiskClass  string `json:"riskClass"`
	RiskSource string `json:"riskSource"`
	// RiskConfirmed records that the classification was checked against the
	// standard's own list.
	RiskConfirmed bool   `json:"riskConfirmed"`
	Note          string `json:"note"`
	// RiskOrder is the department order the class was read from; see orders.go.
	RiskOrder Order `json:"riskOrder,omitempty"`
}

// WrongOrder reports a classification confirmed against the replaced order.
func (e Establishment) WrongOrder() bool { return e.RiskConfirmed && e.RiskOrder != OrderCurrent }

// New starts an empty register: no figures confirmed, no thresholds recorded,
// the programme template shipped empty and unverified.
func New() *Register {
	reg := &Register{
		Params:        NewParams(),
		Workers:       []Worker{},
		Certificates:  []Certificate{},
		Hazards:       []Hazard{},
		ClearAreas:    []ClearArea{},
		Ledger:        Ledger{Entries: []Entry{}},
		Program:       Program{Sections: NewProgramTemplate()},
		AnnualFilings: map[int]Date{},
	}
	return reg
}

// Normalise repairs a register loaded from disk.
func (r *Register) Normalise() {
	r.Params.Normalise()
	r.Ledger.Normalise()
	NormaliseProgram(&r.Program)
	if r.Workers == nil {
		r.Workers = []Worker{}
	}
	if r.Certificates == nil {
		r.Certificates = []Certificate{}
	}
	if r.Hazards == nil {
		r.Hazards = []Hazard{}
	}
	if r.ClearAreas == nil {
		r.ClearAreas = []ClearArea{}
	}
	if r.AnnualFilings == nil {
		r.AnnualFilings = map[int]Date{}
	}
	r.Establishment.Name = clip(r.Establishment.Name, 200)
	r.Establishment.Address = clip(r.Establishment.Address, MaxTextLen)
	r.Establishment.RiskSource = clip(r.Establishment.RiskSource, MaxTextLen)
	r.Establishment.Note = clip(r.Establishment.Note, MaxTextLen)
	r.Establishment.RiskClass = strings.ToLower(strings.TrimSpace(r.Establishment.RiskClass))
	if r.Establishment.RiskClass != "" && !containsFold(RiskClasses, r.Establishment.RiskClass) {
		r.Establishment.RiskClass = ""
	}
	if r.Establishment.RiskClass == "" {
		r.Establishment.RiskConfirmed = false
		r.Establishment.RiskOrder = ""
	} else if r.Establishment.RiskOrder == "" {
		r.Establishment.RiskOrder = orderOf(r.Establishment.RiskSource, OrderFormer)
	}
	// The programme's copy of the establishment details follows the
	// register's, so a rendered document cannot disagree with the screen. The
	// register is the one place these are held.
	r.Program.Establishment = r.Establishment.Name
	r.Program.Address = r.Establishment.Address
	r.Program.RiskClass = r.Establishment.RiskClass
	r.Program.RiskSource = r.Establishment.RiskSource
	r.Program.riskWrongOrder = r.Establishment.WrongOrder()
	sort.SliceStable(r.Workers, func(i, j int) bool { return r.Workers[i].Code < r.Workers[j].Code })
}

// SetEstablishment records who the register is about.
func (r *Register) SetEstablishment(e Establishment) error {
	e.RiskClass = strings.ToLower(strings.TrimSpace(e.RiskClass))
	if e.RiskClass != "" && !containsFold(RiskClasses, e.RiskClass) {
		return fmt.Errorf("%q is not one of the risk classifications (%s)", e.RiskClass, strings.Join(RiskClasses, ", "))
	}
	if e.RiskConfirmed && e.RiskClass == "" {
		return fmt.Errorf("a classification cannot be confirmed before one is recorded")
	}
	if e.RiskConfirmed && strings.TrimSpace(e.RiskSource) == "" {
		return fmt.Errorf("the risk classification cannot be confirmed without saying where you read which class this establishment falls in")
	}
	e.RiskOrder = ""
	if e.RiskClass != "" {
		e.RiskOrder = orderSaved(e.RiskSource, r.Establishment.RiskSource, r.Establishment.RiskOrder)
	}
	r.Establishment = e
	r.Normalise()
	return nil
}

// PutWorker adds or replaces a worker by code.
func (r *Register) PutWorker(w Worker) (Worker, error) {
	if err := w.Validate(); err != nil {
		return Worker{}, err
	}
	for i := range r.Workers {
		if r.Workers[i].Code == w.Code {
			r.Workers[i] = w
			return w, nil
		}
	}
	if len(r.Workers) >= MaxWorkers {
		return Worker{}, fmt.Errorf("the register holds %d workers, which is this tool's limit", MaxWorkers)
	}
	r.Workers = append(r.Workers, w)
	sort.SliceStable(r.Workers, func(i, j int) bool { return r.Workers[i].Code < r.Workers[j].Code })
	return w, nil
}

// RemoveWorker takes a worker off the register. Their accident entries stay in
// the ledger: the ledger is append-only and a record of an injury does not stop
// being a record because the person left.
func (r *Register) RemoveWorker(code string) error {
	for i := range r.Workers {
		if r.Workers[i].Code != code {
			continue
		}
		r.Workers = append(r.Workers[:i], r.Workers[i+1:]...)
		return nil
	}
	return fmt.Errorf("no worker with the code %q is on the register", code)
}

// PutCertificate adds or replaces a certificate by reference and worker.
func (r *Register) PutCertificate(c Certificate) (Certificate, error) {
	if err := c.Validate(); err != nil {
		return Certificate{}, err
	}
	known := false
	for _, w := range r.Workers {
		if w.Code == c.WorkerCode {
			known = true
			break
		}
	}
	if !known {
		return Certificate{}, fmt.Errorf("no worker with the code %q is on the register, so this certificate would belong to nobody", c.WorkerCode)
	}
	for i := range r.Certificates {
		if r.Certificates[i].WorkerCode == c.WorkerCode && strings.EqualFold(r.Certificates[i].Ref, c.Ref) && strings.EqualFold(r.Certificates[i].Tier, c.Tier) {
			r.Certificates[i] = c
			return c, nil
		}
	}
	r.Certificates = append(r.Certificates, c)
	return c, nil
}

// RemoveCertificate drops a certificate. A training certificate is a copy of a
// piece of paper the worker holds, not a legally significant register entry of
// its own, so correcting a mistyped one by replacing it is right; the accident
// and committee records are the append-only ones.
func (r *Register) RemoveCertificate(workerCode, ref, tier string) error {
	for i := range r.Certificates {
		if r.Certificates[i].WorkerCode == workerCode && strings.EqualFold(r.Certificates[i].Ref, ref) && strings.EqualFold(r.Certificates[i].Tier, tier) {
			r.Certificates = append(r.Certificates[:i], r.Certificates[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("no certificate %q for worker %q at tier %q", ref, workerCode, tier)
}

// PutHazard adds or replaces a hazard by reference.
func (r *Register) PutHazard(h Hazard) (Hazard, error) {
	if err := h.Validate(); err != nil {
		return Hazard{}, err
	}
	if h.Ref == "" {
		h.Ref = fmt.Sprintf("H%03d", len(r.Hazards)+1)
	}
	for i := range r.Hazards {
		if strings.EqualFold(r.Hazards[i].Ref, h.Ref) {
			r.Hazards[i] = h
			return h, nil
		}
	}
	r.Hazards = append(r.Hazards, h)
	return h, nil
}

// RemoveHazard drops a hazard from the register.
func (r *Register) RemoveHazard(ref string) error {
	for i := range r.Hazards {
		if strings.EqualFold(r.Hazards[i].Ref, ref) {
			r.Hazards = append(r.Hazards[:i], r.Hazards[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("no hazard with the reference %q", ref)
}

// PutClearArea records a positive nothing-found finding for an area.
func (r *Register) PutClearArea(c ClearArea) (ClearArea, error) {
	if err := c.Validate(); err != nil {
		return ClearArea{}, err
	}
	for i := range r.ClearAreas {
		if strings.EqualFold(r.ClearAreas[i].Area, c.Area) {
			r.ClearAreas[i] = c
			return c, nil
		}
	}
	r.ClearAreas = append(r.ClearAreas, c)
	return c, nil
}

// SetAnnualFiling records the day the annual report for a year was filed, or
// clears it. Clearing it restores "not filed as far as this tool knows", which
// is the honest state and not an empty cell.
func (r *Register) SetAnnualFiling(year int, filedOn Date, today Date) error {
	if year < 1900 || year > 2200 {
		return fmt.Errorf("%d is not a year this tool will record a filing for", year)
	}
	if filedOn.Zero() {
		delete(r.AnnualFilings, year)
		return nil
	}
	if filedOn.After(today) {
		return fmt.Errorf("a report cannot be recorded as filed on %s, which has not happened yet", filedOn)
	}
	r.AnnualFilings[year] = filedOn
	return nil
}

// AnnualFiledOn is the day the annual report for a year was filed, or the zero
// date for a year with no filing recorded.
func (r *Register) AnnualFiledOn(year int) Date {
	if r.AnnualFilings == nil {
		return Date{}
	}
	return r.AnnualFilings[year]
}

// RequirementSetOn is the requirement set for a day.
func (r *Register) RequirementSetOn(asOf Date) RequirementSet {
	set := Requirements(r.Workers, r.Establishment.RiskClass, asOf, r.Params)
	// The classification itself is a figure like any other: an unconfirmed one
	// leaves the set DRAFT, and the set says so.
	if r.Establishment.RiskClass != "" && !r.Establishment.RiskConfirmed {
		set.Basis.Draft = true
		set.Basis.Rests = append(set.Basis.Rests,
			fmt.Sprintf("Risk classification: %s, NOT CONFIRMED against the standard's own list of activities", r.Establishment.RiskClass))
	} else if r.Establishment.WrongOrder() {
		set.Basis.Draft = true
		set.Basis.Rests = append(set.Basis.Rests,
			fmt.Sprintf("Risk classification: %s, %s", r.Establishment.RiskClass, wrongOrderSays(r.Establishment.RiskOrder)))
	} else if r.Establishment.RiskConfirmed {
		set.Basis.Rests = append(set.Basis.Rests,
			fmt.Sprintf("Risk classification: %s, confirmed against %s", r.Establishment.RiskClass, sourceOr(r.Establishment.RiskSource)))
	}
	if set.Basis.Draft && !strings.HasPrefix(set.Headline, "DRAFT") && set.Known {
		set.Headline = "DRAFT — " + set.Headline
	}
	return set
}

// Overview is the one screen an operator opens the tool on. Every roll-up on
// it keeps recorded, not-recorded and not-applicable apart, and the headline
// never reads as "all clear" while anything is unrecorded or unconfirmed.
type Overview struct {
	AsOf        Date           `json:"asOf"`
	Headcount   Headcount      `json:"headcount"`
	Requirement RequirementSet `json:"requirement"`
	Training    TrainingBoard  `json:"training"`
	Hazards     HazardBoard    `json:"hazards"`
	Alerts      AlertBoard     `json:"alerts"`
	Programme   ProgramStatus  `json:"programme"`
	// Unconfirmed lists the statutory figures still missing or unconfirmed.
	Unconfirmed []Param `json:"unconfirmed"`
	// Draft is true while any figure behind any answer on this screen is
	// unconfirmed. The interface stamps the whole screen.
	Draft bool `json:"draft"`
	// Headline and Gaps are the honest summary.
	Headline string   `json:"headline"`
	Gaps     []string `json:"gaps"`
}

// Summarise builds the overview for a day.
func (r *Register) Summarise(asOf Date) Overview {
	out := Overview{AsOf: asOf, Gaps: []string{}}
	out.Headcount = CountOn(r.Workers, asOf)
	out.Requirement = r.RequirementSetOn(asOf)
	out.Training = BuildTrainingBoard(r.Workers, r.Certificates, out.Requirement.Tiers, asOf, r.Params)
	out.Hazards = BuildHazardBoard(r.Hazards, r.ClearAreas, r.Workers, asOf, r.Params)
	out.Alerts = BuildAlertBoard(r, asOf)
	out.Programme = r.Program.Status()
	out.Unconfirmed = r.Params.Unconfirmed()
	if out.Unconfirmed == nil {
		out.Unconfirmed = []Param{}
	}
	out.Draft = out.Requirement.Draft() || len(out.Unconfirmed) > 0 || r.Params.Table.Blocks()

	if !out.Requirement.Known {
		out.Gaps = append(out.Gaps, "What is required of this shop is NOT RECORDED: "+out.Requirement.Headline)
	}
	if len(out.Unconfirmed) > 0 {
		names := make([]string, 0, len(out.Unconfirmed))
		for _, item := range out.Unconfirmed {
			names = append(names, item.Label)
		}
		out.Gaps = append(out.Gaps, fmt.Sprintf("%d figure(s) missing or unconfirmed against the rules in force: %s. Everything derived from them is stamped DRAFT.", len(names), strings.Join(names, "; ")))
	}
	if r.Establishment.RiskClass == "" {
		out.Gaps = append(out.Gaps, "The establishment's risk classification is not recorded, and every threshold in the standards keys off it.")
	}
	if out.Training.Tally.NotRecorded > 0 {
		out.Gaps = append(out.Gaps, out.Training.Says)
	}
	if out.Hazards.Tally.Total() == 0 && len(r.ClearAreas) == 0 {
		out.Gaps = append(out.Gaps, out.Hazards.Says)
	} else if out.Hazards.Tally.NotRecorded > 0 {
		out.Gaps = append(out.Gaps, fmt.Sprintf("%d hazard(s) are written down with no assessment against them.", out.Hazards.Tally.NotRecorded))
	}
	if out.Alerts.Unknown > 0 {
		out.Gaps = append(out.Gaps, fmt.Sprintf("%d dated obligation(s) this tool cannot answer, because a window or a record is missing.", out.Alerts.Unknown))
	}
	if out.Programme.Tally.NotRecorded > 0 || out.Programme.Unverified > 0 {
		out.Gaps = append(out.Gaps, "OSH programme template: "+out.Programme.Headline+".")
	}
	if len(r.Workers) == 0 {
		out.Gaps = append(out.Gaps, "No workers on the register. Every threshold in the standards is counted from the worker count, so with none recorded this tool can say nothing about any of them.")
	}

	switch {
	case len(out.Gaps) > 0:
		out.Headline = fmt.Sprintf("%d thing(s) this tool cannot stand behind. Read them before you rely on anything else on this screen.", len(out.Gaps))
	default:
		out.Headline = "Every figure in this tool has been confirmed against your own copy of the standard and every roll-up is complete. That is this tool's whole test. It is not a finding that this shop is compliant — nothing in this tool can make that finding."
	}
	return out
}

// ---------- exports ----------
//
// An export is a file that leaves this tool and may end up in an email, a
// shared folder or a printout. No worker's name and no worker identifier goes
// into a filename: the files are named for what they are, and the worker code —
// the shop's own payroll reference, not a government number — is the only
// identifier inside them.

// ExportName is the filename for an export. It takes no argument from the
// record on purpose: a filename built from a worker's name or code is an
// identifier that travels in a directory listing, an email subject and a backup
// index, where nobody expects to find one.
func ExportName(kind string) (string, error) {
	switch kind {
	case "training", "hazards", "accidents", "meetings", "parameters":
		return "osh-" + kind + ".csv", nil
	default:
		return "", fmt.Errorf("%q is not an export this tool writes", kind)
	}
}

// CSVRows renders an export as rows, ready for encoding/csv. The first row is
// the header. Every export's first data consideration is the same: a blank cell
// means not recorded, and each export says so in its own notes column rather
// than leaving the reader to guess.
func (r *Register) CSVRows(kind string, asOf Date) ([][]string, error) {
	switch kind {
	case "training":
		rows := [][]string{{"worker code", "tier", "state", "certificate ref", "hours", "issued", "expires", "days left", "days since expiry", "draft", "says"}}
		for _, tier := range r.RequirementSetOn(asOf).Tiers {
			for _, row := range BuildTrainingBoard(r.Workers, r.Certificates, []string{tier}, asOf, r.Params).Rows {
				record := []string{row.WorkerCode, row.Tier, string(row.Presence), "", "", "", "", "", "", "", row.Says}
				if row.Cert != nil {
					record[3] = row.Cert.Ref
					record[4] = fmt.Sprint(row.Cert.Hours)
					record[5] = row.Cert.IssuedOn.String()
					record[6] = row.Cert.ExpiresOn.String()
					if row.Cert.State != CertExpired && row.Cert.State != CertExpiryNotRecorded && row.Cert.State != CertNoExpiry {
						record[7] = fmt.Sprint(row.Cert.DaysLeft)
					}
					if row.Cert.State == CertExpired {
						record[8] = fmt.Sprint(row.Cert.DaysElapsed)
					}
					record[9] = draftWord(row.Cert.Basis.Draft)
				}
				rows = append(rows, record)
			}
		}
		return rows, nil

	case "hazards":
		rows := [][]string{{"ref", "area", "hazard", "state", "assessed on", "assessed by", "likelihood", "severity", "score", "review due", "days overdue", "controls", "says"}}
		board := BuildHazardBoard(r.Hazards, r.ClearAreas, r.Workers, asOf, r.Params)
		for _, view := range board.Rows {
			score, likelihood, severity := "", "", ""
			if view.Assessed() {
				score = fmt.Sprint(view.Score)
				likelihood = fmt.Sprint(view.Likelihood)
				severity = fmt.Sprint(view.Severity)
			}
			overdue := ""
			if view.Overdue > 0 {
				overdue = fmt.Sprint(view.Overdue)
			}
			controls := view.Controls
			if view.ControlsNotApplicable {
				controls = "recorded as needing none: " + view.ControlsNAReason
			}
			rows = append(rows, []string{view.Ref, view.Area, view.Description, string(view.Presence),
				view.AssessedOn.String(), view.AssessedBy, likelihood, severity, score,
				view.ReviewDue.String(), overdue, controls, view.Says})
		}
		for _, clear := range board.Clear {
			rows = append(rows, []string{"", clear.Area, "(assessed, nothing found)", string(Recorded),
				clear.AssessedOn.String(), clear.AssessedBy, "", "", "", "", "", clear.Method,
				"a positive finding of nothing found, made by " + clear.AssessedBy + " on " + clear.AssessedOn.String()})
		}
		return rows, nil

	case "accidents":
		rows := [][]string{{"entry", "recorded at", "supersedes", "ref", "occurred on", "worker code", "area", "category", "days lost", "reported on", "report ref", "deadline", "deadline state", "draft", "says"}}
		for _, entry := range r.Ledger.Current(KindAccident) {
			accident := entry.Accident
			if accident == nil {
				continue
			}
			alert := WAIRDeadline(*accident, asOf, r.Params)
			supersedes := ""
			if entry.Supersedes != 0 {
				supersedes = fmt.Sprint(entry.Supersedes)
			}
			rows = append(rows, []string{fmt.Sprint(entry.Seq), entry.RecordedAt.Format("2006-01-02T15:04:05Z"), supersedes,
				accident.Ref, accident.OccurredOn.String(), accident.WorkerCode, accident.Area, accident.Category,
				fmt.Sprint(accident.DaysLost), accident.ReportedOn.String(), accident.ReportRef,
				alert.Due.String(), string(alert.Level), draftWord(alert.Draft()), alert.Says})
		}
		return rows, nil

	case "meetings":
		rows := [][]string{{"entry", "recorded at", "supersedes", "ref", "held on", "present", "minutes filed", "agenda"}}
		for _, entry := range r.Ledger.Current(KindMeeting) {
			meeting := entry.Meeting
			if meeting == nil {
				continue
			}
			supersedes := ""
			if entry.Supersedes != 0 {
				supersedes = fmt.Sprint(entry.Supersedes)
			}
			filed := "NOT RECORDED"
			if meeting.MinutesFiled {
				filed = "yes"
			}
			rows = append(rows, []string{fmt.Sprint(entry.Seq), entry.RecordedAt.Format("2006-01-02T15:04:05Z"), supersedes,
				meeting.Ref, meeting.HeldOn.String(), strings.Join(meeting.Present, " "), filed, meeting.Agenda})
		}
		return rows, nil

	case "parameters":
		rows := [][]string{{"key", "figure", "value", "unit", "from the standards", "confirmed", "confirmed on", "confirmed by", "source", "used for", "read from"}}
		for _, item := range r.Params.Items {
			rows = append(rows, []string{item.Key, item.Label, item.Shown(), string(item.Unit),
				yesNo(item.Statutory), yesNo(item.Confirmed), item.ConfirmedOn.String(), item.ConfirmedBy, item.Source, item.Why, string(item.Order)})
		}
		for i, band := range r.Params.Table.Bands {
			rows = append(rows, []string{fmt.Sprintf("table.row.%d", i+1), band.Range() + " at " + classOrAny(band.RiskClass) + " risk",
				fmt.Sprintf("%d safety officer(s), %d first-aider(s), %d committee member(s), tier %q",
					band.SafetyOfficers, band.FirstAiders, band.CommitteeMembers, band.TrainingTier),
				"row", "yes", yesNo(r.Params.Table.Confirmed), r.Params.Table.ConfirmedOn.String(),
				r.Params.Table.ConfirmedBy, r.Params.Table.Source, band.Note, string(r.Params.Table.Order)})
		}
		return rows, nil
	}
	return nil, fmt.Errorf("%q is not an export this tool writes", kind)
}

func draftWord(draft bool) string {
	if draft {
		return "DRAFT"
	}
	return ""
}

func yesNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}
