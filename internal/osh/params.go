package osh

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Every figure this tool counts with lives in this file and nowhere else.
//
// RA 11058 and DOLE DO 252-25 are real instruments and this tool names them.
// What this tool does NOT do is state their numbers from memory. How many
// safety officers a shop needs, how many first-aiders, how many people sit on
// the OSH committee, how many hours of mandatory OSH training each tier runs
// to, how long a training certificate stays valid, how many days there are to
// file a Work Accident/Illness Report, when the annual medical report falls
// due — every one of those is a number in the standards, every one of them
// keys off worker count and risk classification, and every one of them is
// wrong often enough in secondary sources that printing a guess here would be
// worse than printing nothing.
//
// So: each figure ships UNSET and UNCONFIRMED. The operator reads it off their
// own copy of RA 11058 and DO 252-25, types it in, and records where they read
// it. Until they do, anything derived from it is stamped DRAFT and says which
// figure it is waiting on. That is deliberate and it is not a bug: a
// requirement list derived from a number nobody checked is exactly the thing
// that makes a shop believe it is compliant when it is not.
//
// This tool states NO penalty amount, NO per-day fine, NO section or rule
// number and NO training-hour figure. Where you see a number in this tool, you
// or somebody in your shop put it there.

// The named instruments, written once.
const (
	ActName = "Republic Act No. 11058 (An Act Strengthening Compliance with Occupational Safety and Health Standards)"
	DOName  = "DOLE Department Order No. 252, Series of 2025 (the revised implementing rules and regulations of RA 11058, in force since 16 May 2025)"
)

// Unit is what a parameter is counted in. It drives the input the interface
// shows and the words an alert uses, nothing more.
type Unit string

const (
	UnitDays    Unit = "days"
	UnitMonths  Unit = "months"
	UnitYears   Unit = "years"
	UnitHours   Unit = "hours"
	UnitWorkers Unit = "workers"
	UnitMonth   Unit = "month-of-year"
	UnitDayOfMo Unit = "day-of-month"
	UnitChoice  Unit = "choice"
)

// Param is one editable figure: its value, what it is used for, where the
// operator read it, and whether they have confirmed it against the standard.
//
// Value 0 means NOT RECORDED. It never means zero days or zero officers.
type Param struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Unit  Unit   `json:"unit"`
	// Value is the figure, in Unit. Zero means not recorded.
	Value int `json:"value"`
	// Choice is the selected option where Unit is UnitChoice. Empty means not
	// recorded.
	Choice  string   `json:"choice,omitempty"`
	Choices []string `json:"choices,omitempty"`
	// Statutory marks a figure the standards fix, as opposed to one this tool
	// invented for its own convenience. Only a statutory figure blocks: an
	// alert lead of this tool's own choosing is labelled as such and never
	// stamps anything DRAFT.
	Statutory bool `json:"statutory"`
	// Why is what the figure is used for, in the operator's language.
	Why string `json:"why"`
	// Source is the operator's own citation, in their own words — "DO 252-25,
	// printed copy from the DOLE regional office, page 9" is a perfectly good
	// source. This tool never fills it in.
	Source      string `json:"source"`
	Confirmed   bool   `json:"confirmed"`
	ConfirmedOn Date   `json:"confirmedOn"`
	ConfirmedBy string `json:"confirmedBy"`
	// Order is the department order the figure was read from; see orders.go.
	Order Order `json:"order,omitempty"`
	// Former is the DO 198-18 figure this one replaced, if there was one.
	Former *Former `json:"former,omitempty"`

	// wanted is the order in force on the day being asked about, set by On.
	wanted Order
}

// keepFormer puts a DO 198-18 figure aside before the current one replaces it.
func (p *Param) keepFormer() {
	if p.Recorded() && p.Order == OrderFormer {
		p.Former = &Former{p.Value, p.Choice, p.Source, p.Confirmed, p.ConfirmedOn, p.ConfirmedBy}
	}
}

// MarshalJSON sends the derived sentences out with the figure. The interface
// must never compose "confirmed" or "NOT CONFIRMED" for itself — there would
// then be a second copy of the rule, in a language with no tests over it.
func (p Param) MarshalJSON() ([]byte, error) {
	type plain Param // avoids recursing into this method
	return json.Marshal(struct {
		plain
		Says     string `json:"says"`
		Shown    string `json:"shown"`
		Recorded bool   `json:"recorded"`
		Blocks   bool   `json:"blocks"`
		Outdated bool   `json:"outdated"`
	}{plain(p), p.Says(), p.Shown(), p.Recorded(), p.Blocks(), p.WrongOrder()})
}

// Recorded reports whether a figure has been typed in at all.
func (p Param) Recorded() bool {
	if p.Unit == UnitChoice {
		return strings.TrimSpace(p.Choice) != ""
	}
	return p.Value > 0
}

// Blocks reports whether anything derived from this parameter must be stamped
// DRAFT: a statutory figure that is missing, present but unconfirmed, or
// confirmed against an order that was not in force on the day.
func (p Param) Blocks() bool {
	if !p.Statutory {
		return false
	}
	return !p.Recorded() || !p.Confirmed || p.WrongOrder()
}

// Says is the one sentence an alert prints about this figure, so that every
// alert names the parameter it rests on and whether it has been confirmed.
func (p Param) Says() string {
	switch {
	case !p.Recorded():
		return p.Label + ": not recorded in this tool"
	case !p.Confirmed && p.Statutory:
		return fmt.Sprintf("%s: %s, NOT CONFIRMED against the standard", p.Label, p.Shown())
	case !p.Statutory:
		return fmt.Sprintf("%s: %s, this tool's own setting and not a figure from the standards", p.Label, p.Shown())
	case p.WrongOrder():
		return fmt.Sprintf("%s: %s, %s", p.Label, p.Shown(), wrongOrderSays(p.Order))
	default:
		return fmt.Sprintf("%s: %s, confirmed %s against %s", p.Label, p.Shown(), p.ConfirmedOn, sourceOr(p.Source))
	}
}

// Shown renders the value with its unit for display.
func (p Param) Shown() string {
	if !p.Recorded() {
		return "not recorded"
	}
	if p.Unit == UnitChoice {
		return p.Choice
	}
	switch p.Unit {
	case UnitMonth:
		return monthName(p.Value)
	case UnitDayOfMo:
		return fmt.Sprintf("day %d", p.Value)
	default:
		return fmt.Sprintf("%d %s", p.Value, p.Unit)
	}
}

func sourceOr(source string) string {
	if strings.TrimSpace(source) == "" {
		return "a source that was not written down"
	}
	return strings.TrimSpace(source)
}

func monthName(m int) string {
	if m < 1 || m > 12 {
		return "not recorded"
	}
	return NewDate(2000, monthOf(m), 1).Month.String()
}

// The parameter keys. Named constants so a typo is a compile error rather than
// a silently missing figure.
const (
	KeyOfficerTrainingHours = "training.officer.hours"
	KeyWorkerTrainingHours  = "training.worker.hours"
	KeyCertValidityYears    = "training.validity.years"
	KeyWAIRWindowDays       = "report.wair.days"
	KeyWAIRCountFrom        = "report.wair.from"
	KeyAnnualReportMonth    = "report.annual.month"
	KeyAnnualReportDay      = "report.annual.day"
	KeyCommitteeIntervalDay = "committee.interval.days"
	KeyRiskReviewMonths     = "risk.review.months"
	KeyMedicalIntervalMonth = "medical.interval.months"
	KeyAlertLeadDays        = "tool.alert.lead.days"
)

// WAIR count-from options. The standards fix which day the clock starts on;
// this tool does not know which, so the operator picks and records why.
const (
	WAIRFromIncident = "the day the accident or illness happened"
	WAIRFromMonthEnd = "the end of the month the accident or illness happened in"
)

// RiskClasses are the three classifications the standards work in.
// The names are the standards'; which activities fall into which class is the
// standards' own list and this tool does not reproduce it or guess at it. The
// operator classifies their own establishment from their own copy and records
// where they read it.
var RiskClasses = []string{"low", "medium", "high"}

// Band is one row of the requirement table: for a worker count in this range
// at this risk classification, this many safety officers, this many
// first-aiders, this many committee members, and this training tier.
//
// The table ships EMPTY. There is no default row and there will not be one,
// because a default row is a guess at the numbers that decide whether a shop
// is staffed for safety. An empty table means this tool cannot tell you what
// is required — which is exactly what it says, and never "nothing is
// required".
type Band struct {
	MinWorkers int    `json:"minWorkers"`
	MaxWorkers int    `json:"maxWorkers"` // 0 means no upper limit
	RiskClass  string `json:"riskClass"`  // one of RiskClasses, or "" for any

	SafetyOfficers   int    `json:"safetyOfficers"`
	FirstAiders      int    `json:"firstAiders"`
	CommitteeMembers int    `json:"committeeMembers"`
	TrainingTier     string `json:"trainingTier"`
	Note             string `json:"note"`
}

// Covers reports whether a worker count and risk classification fall in this
// band.
func (b Band) Covers(workers int, riskClass string) bool {
	if workers < b.MinWorkers {
		return false
	}
	if b.MaxWorkers > 0 && workers > b.MaxWorkers {
		return false
	}
	if b.RiskClass != "" && !strings.EqualFold(b.RiskClass, riskClass) {
		return false
	}
	return true
}

// Range renders the band's worker range for display and for the sentence that
// explains why a requirement set changed.
func (b Band) Range() string {
	if b.MaxWorkers > 0 {
		return fmt.Sprintf("%d to %d workers", b.MinWorkers, b.MaxWorkers)
	}
	return fmt.Sprintf("%d workers or more", b.MinWorkers)
}

// BandTable is the requirement table with its own source and confirmation, so
// that a table somebody typed from a blog post and a table somebody read off
// the standard are not the same thing to this tool.
type BandTable struct {
	Bands       []Band `json:"bands"`
	Source      string `json:"source"`
	Confirmed   bool   `json:"confirmed"`
	ConfirmedOn Date   `json:"confirmedOn"`
	ConfirmedBy string `json:"confirmedBy"`
	// Order is the department order the table was read from; see orders.go.
	Order Order `json:"order,omitempty"`
}

// WrongOrder reports a table confirmed against the replaced order.
func (t BandTable) WrongOrder() bool { return t.Confirmed && t.Order != OrderCurrent }

// Blocks reports whether anything derived from the table must be stamped
// DRAFT.
func (t BandTable) Blocks() bool { return len(t.Bands) == 0 || !t.Confirmed || t.WrongOrder() }

// MarshalJSON sends the table's own sentence out with it, for the same reason.
func (t BandTable) MarshalJSON() ([]byte, error) {
	type plain BandTable
	return json.Marshal(struct {
		plain
		Says   string `json:"says"`
		Blocks bool   `json:"blocks"`
	}{plain(t), t.Says(), t.Blocks()})
}

// Says is the sentence a requirement set prints about the table it came from.
func (t BandTable) Says() string {
	switch {
	case len(t.Bands) == 0:
		return "Requirement table: EMPTY. No worker-count threshold has been recorded, so this tool cannot say what is required. That is not the same as nothing being required."
	case !t.Confirmed:
		return fmt.Sprintf("Requirement table: %d row(s) recorded, NOT CONFIRMED against the standard", len(t.Bands))
	case t.WrongOrder():
		return fmt.Sprintf("Requirement table: %d row(s), %s", len(t.Bands), wrongOrderSays(t.Order))
	default:
		return fmt.Sprintf("Requirement table: %d row(s), confirmed %s against %s", len(t.Bands), t.ConfirmedOn, sourceOr(t.Source))
	}
}

// Params is every figure in the tool, kept as a list so that the interface, the
// DRAFT stamping and the data file all walk the same set.
type Params struct {
	Items []Param   `json:"items"`
	Table BandTable `json:"table"`
}

// NewParams is the shipped set: every statutory figure unset and unconfirmed,
// and the one figure that is this tool's own convention (how far ahead to warn
// about an expiry) set to something usable and labelled as the tool's own.
func NewParams() Params {
	return Params{
		Items: []Param{
			{
				Key: KeyOfficerTrainingHours, Label: "Mandatory OSH training for a safety officer", Unit: UnitHours,
				Statutory: true,
				Why:       "Checks the hours written on a safety officer's training certificate against the hours the standard requires for their tier.",
			},
			{
				Key: KeyWorkerTrainingHours, Label: "Mandatory OSH orientation for a worker", Unit: UnitHours,
				Statutory: true,
				Why:       "Checks the hours on a worker's orientation record against the hours the standard requires.",
			},
			{
				Key: KeyCertValidityYears, Label: "Validity of a training certificate", Unit: UnitYears,
				Statutory: true,
				Why:       "Fills in an expiry date for a certificate that does not carry one printed on it. A certificate with its own printed expiry always uses that date instead.",
			},
			{
				Key: KeyWAIRWindowDays, Label: "Window to file a Work Accident/Illness Report (WAIR)", Unit: UnitDays,
				Statutory: true,
				Why:       "Works out the filing deadline for every accident on the register. It is not the only report in DO 252-25: see the note on the Deadlines screen.",
			},
			{
				Key: KeyWAIRCountFrom, Label: "The WAIR window counts from", Unit: UnitChoice,
				Choices:   []string{WAIRFromIncident, WAIRFromMonthEnd},
				Statutory: true,
				Why:       "Decides which day the filing clock starts on. A window of the same length gives a different deadline depending on this.",
			},
			{
				Key: KeyAnnualReportMonth, Label: "Annual medical/exposure report due month (the earlier of the two)", Unit: UnitMonth,
				Statutory: true,
				Why:       "Works out when the annual reports covering the previous year fall due. DO 252-25 gives the medical report and the exposure data report a day each: record the earlier one, and file both by then.",
			},
			{
				Key: KeyAnnualReportDay, Label: "Annual medical/exposure report due day of month (the earlier of the two)", Unit: UnitDayOfMo,
				Statutory: true,
				Why:       "The day in that month the earlier of the two annual reports falls due.",
			},
			{
				Key: KeyCommitteeIntervalDay, Label: "Longest gap between OSH committee meetings", Unit: UnitDays,
				Statutory: true,
				Why:       "Works out when the next committee meeting falls due from the last one on the register.",
			},
			{
				Key: KeyRiskReviewMonths, Label: "How often the hazard and risk assessment is reviewed", Unit: UnitMonths,
				Statutory: true,
				Why:       "Works out when each hazard on the register is next due for review.",
			},
			{
				Key: KeyMedicalIntervalMonth, Label: "How often a worker medical examination is repeated", Unit: UnitMonths,
				Statutory: true,
				Why:       "Works out when a worker's next medical examination falls due from the last one recorded.",
			},
			{
				Key: KeyAlertLeadDays, Label: "How far ahead this tool warns about an expiry or a deadline", Unit: UnitDays,
				Value:     60,
				Statutory: false,
				Why:       "This tool's own warning lead. It is not a figure from the standards and changing it changes nothing about what is required of you — only how early this tool raises its hand.",
				Source:    "This tool's own default, chosen so a training course can still be booked.",
			},
		},
		Table: BandTable{Bands: []Band{}},
	}
}

// Find returns a parameter by key.
func (p Params) Find(key string) (Param, bool) {
	for _, item := range p.Items {
		if item.Key == key {
			return item, true
		}
	}
	return Param{}, false
}

// Int is the recorded value of a parameter, or 0 for one that was never
// recorded. Callers must treat 0 as "no figure" and say so; this package never
// substitutes a number of its own.
func (p Params) Int(key string) int {
	item, _ := p.Find(key)
	return item.Value
}

// Str is the recorded choice of a UnitChoice parameter, or "".
func (p Params) Str(key string) string {
	item, _ := p.Find(key)
	return strings.TrimSpace(item.Choice)
}

// MaxParamValue caps every figure so a mistyped one cannot swallow a schedule.
// Ten thousand days is a little over twenty-seven years.
const MaxParamValue = 10000

// Set records a figure and where it was read. Confirming is a separate,
// deliberate act: an operator who types a number without confirming it leaves
// everything derived from it stamped DRAFT, which is the point.
func (p *Params) Set(key string, value int, choice, source string, confirmed bool, confirmedBy string, on Date) error {
	for i := range p.Items {
		if p.Items[i].Key != key {
			continue
		}
		// Worked on a copy: a refused figure must not stay behind and be saved
		// with the next thing.
		item := p.Items[i]
		before := item
		if item.Unit == UnitChoice {
			choice = strings.TrimSpace(choice)
			if choice != "" && !containsFold(item.Choices, choice) {
				return fmt.Errorf("%q is not one of the options for %s", choice, item.Label)
			}
			item.Choice = choice
		} else {
			if value < 0 || value > MaxParamValue {
				return fmt.Errorf("%s: %d is outside the range this tool will accept (0 to %d, where 0 means not recorded)", item.Label, value, MaxParamValue)
			}
			if item.Unit == UnitMonth && value > 12 {
				return fmt.Errorf("%s: %d is not a month", item.Label, value)
			}
			if item.Unit == UnitDayOfMo && value > 31 {
				return fmt.Errorf("%s: %d is not a day of the month", item.Label, value)
			}
			item.Value = value
		}
		item.Source = clip(source, MaxTextLen)
		if confirmed && !item.Recorded() {
			return fmt.Errorf("%s cannot be confirmed before a figure is recorded for it", item.Label)
		}
		if confirmed && strings.TrimSpace(item.Source) == "" {
			return fmt.Errorf("%s cannot be confirmed without saying where the figure was read", item.Label)
		}
		item.Order = ""
		if item.Statutory && item.Recorded() {
			item.Order = orderSaved(item.Source, before.Source, before.Order)
		}
		if item.Order == OrderCurrent {
			before.keepFormer()
			item.Former = before.Former
		}
		item.Confirmed = confirmed
		item.ConfirmedBy = clip(confirmedBy, MaxTextLen)
		if confirmed {
			item.ConfirmedOn = on
		} else {
			item.ConfirmedOn = Date{}
			item.ConfirmedBy = ""
		}
		p.Items[i] = item
		return nil
	}
	return fmt.Errorf("%q is not a figure this tool keeps", key)
}

// MaxBands caps the requirement table.
const MaxBands = 200

// SetTable replaces the requirement table. Rows are sorted by worker floor so
// the interface always shows them in the order a reader expects, and an
// overlapping pair at the same risk classification is refused: two rows that
// both cover twelve workers would make the requirement set depend on row order,
// which nobody could audit.
func (p *Params) SetTable(bands []Band, source string, confirmed bool, confirmedBy string, on Date) error {
	if len(bands) > MaxBands {
		return fmt.Errorf("that is %d rows; this tool keeps at most %d", len(bands), MaxBands)
	}
	cleaned := make([]Band, 0, len(bands))
	for i, band := range bands {
		if band.MinWorkers < 1 {
			return fmt.Errorf("row %d: a worker range starts at 1 or more", i+1)
		}
		if band.MaxWorkers != 0 && band.MaxWorkers < band.MinWorkers {
			return fmt.Errorf("row %d: the range ends at %d, before it starts at %d (use 0 for no upper limit)", i+1, band.MaxWorkers, band.MinWorkers)
		}
		band.RiskClass = strings.ToLower(strings.TrimSpace(band.RiskClass))
		if band.RiskClass != "" && !containsFold(RiskClasses, band.RiskClass) {
			return fmt.Errorf("row %d: %q is not one of the risk classifications (%s), or leave it blank for any", i+1, band.RiskClass, strings.Join(RiskClasses, ", "))
		}
		for _, n := range []int{band.SafetyOfficers, band.FirstAiders, band.CommitteeMembers} {
			if n < 0 || n > MaxParamValue {
				return fmt.Errorf("row %d: %d is outside the range this tool will accept", i+1, n)
			}
		}
		band.TrainingTier = clip(band.TrainingTier, MaxTextLen)
		band.Note = clip(band.Note, MaxTextLen)
		cleaned = append(cleaned, band)
	}
	sort.SliceStable(cleaned, func(i, j int) bool {
		if cleaned[i].RiskClass != cleaned[j].RiskClass {
			return cleaned[i].RiskClass < cleaned[j].RiskClass
		}
		return cleaned[i].MinWorkers < cleaned[j].MinWorkers
	})
	for i := 1; i < len(cleaned); i++ {
		a, b := cleaned[i-1], cleaned[i]
		if a.RiskClass != b.RiskClass {
			continue
		}
		if a.MaxWorkers == 0 || b.MinWorkers <= a.MaxWorkers {
			return fmt.Errorf("two rows both cover %d workers at %s risk; the ranges must not overlap, or the requirement set would depend on which row this tool read first", b.MinWorkers, classOrAny(b.RiskClass))
		}
	}
	if confirmed && len(cleaned) == 0 {
		return fmt.Errorf("an empty requirement table cannot be confirmed")
	}
	if confirmed && strings.TrimSpace(source) == "" {
		return fmt.Errorf("the requirement table cannot be confirmed without saying where it was read")
	}
	p.Table.Bands = cleaned
	source = clip(source, MaxTextLen)
	p.Table.Order = orderSaved(source, p.Table.Source, p.Table.Order)
	p.Table.Source = source
	p.Table.Confirmed = confirmed
	p.Table.ConfirmedBy = clip(confirmedBy, MaxTextLen)
	if confirmed {
		p.Table.ConfirmedOn = on
	} else {
		p.Table.ConfirmedOn = Date{}
		p.Table.ConfirmedBy = ""
	}
	return nil
}

func classOrAny(class string) string {
	if class == "" {
		return "any"
	}
	return class
}

// Normalise repairs a data file written by an older build or edited by hand:
// any parameter this build knows about but the file does not is added unset,
// and any the file carries but this build does not is dropped.
func (p *Params) Normalise() {
	fresh := NewParams()
	merged := make([]Param, 0, len(fresh.Items))
	for _, want := range fresh.Items {
		if have, ok := p.Find(want.Key); ok {
			want.Value = have.Value
			want.Choice = have.Choice
			want.Source = have.Source
			want.Confirmed = have.Confirmed
			want.ConfirmedOn = have.ConfirmedOn
			want.ConfirmedBy = have.ConfirmedBy
			want.Order = have.Order
			want.Former = have.Former
			if want.Unit == UnitChoice && !containsFold(want.Choices, want.Choice) {
				want.Choice = ""
				want.Confirmed = false
			}
			if !want.Recorded() {
				want.Confirmed = false
			}
			// A file from before 22 December 2026 does not say which order a
			// figure was read from. That version pointed at DO 198-18.
			if want.Statutory && want.Recorded() && want.Order == "" {
				want.Order = orderOf(want.Source, OrderFormer)
			}
		}
		merged = append(merged, want)
	}
	p.Items = merged
	if p.Table.Bands == nil {
		p.Table.Bands = []Band{}
	}
	if len(p.Table.Bands) == 0 {
		p.Table.Confirmed = false
	} else if p.Table.Order == "" {
		p.Table.Order = orderOf(p.Table.Source, OrderFormer)
	}
}

// Basis is what every derived answer in this tool carries: the figures it rests
// on, whether any of them is unconfirmed, and the sentences to print. A caller
// that derives a deadline or a requirement list without a Basis is a bug.
type Basis struct {
	// Draft is true when any statutory figure behind this answer is missing or
	// unconfirmed. A Draft answer must be shown stamped DRAFT and must not be
	// filed, posted or relied on at an inspection.
	Draft bool `json:"draft"`
	// Rests lists one sentence per figure, naming it and whether it is
	// confirmed.
	Rests []string `json:"rests"`
	// Missing names the figures that have not been recorded at all, so the
	// interface can send the operator straight to them.
	Missing []string `json:"missing"`
}

// BasisFor builds the Basis for an answer resting on these parameter keys.
func (p Params) BasisFor(keys ...string) Basis {
	basis := Basis{Rests: []string{}, Missing: []string{}}
	for _, key := range keys {
		item, ok := p.Find(key)
		if !ok {
			// A key this build does not know is a programming error, and it
			// surfaces rather than silently narrowing the basis.
			basis.Draft = true
			basis.Rests = append(basis.Rests, "unknown figure "+key+" — this is a bug in the tool, please report it")
			continue
		}
		basis.Rests = append(basis.Rests, item.Says())
		if !item.Recorded() && item.Statutory {
			basis.Missing = append(basis.Missing, item.Label)
		}
		if item.Blocks() {
			basis.Draft = true
		}
	}
	return basis
}

// WithTable adds the requirement table to a Basis.
func (p Params) WithTable(basis Basis) Basis {
	basis.Rests = append(basis.Rests, p.Table.Says())
	if len(p.Table.Bands) == 0 {
		basis.Missing = append(basis.Missing, "the requirement table")
	}
	if p.Table.Blocks() {
		basis.Draft = true
	}
	return basis
}

// Unconfirmed lists every statutory figure still missing or unconfirmed, worst
// first, for the banner the interface shows on every screen.
func (p Params) Unconfirmed() []Param {
	var out []Param
	for _, item := range p.Items {
		if item.Blocks() {
			out = append(out, item)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return !out[i].Recorded() && out[j].Recorded()
	})
	return out
}

func containsFold(list []string, want string) bool {
	for _, item := range list {
		if strings.EqualFold(item, want) {
			return true
		}
	}
	return false
}
