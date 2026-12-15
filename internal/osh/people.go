package osh

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Presence is the three-way answer this whole tool is built on.
//
// On a safety record there is a difference between a thing that was done, a
// thing that was not done, and a thing nobody wrote down — and the third is
// not the second. A worker with no training record is not an untrained worker;
// they are a worker whose training, if it happened, was never logged. An empty
// hazard register is not a workplace that was assessed and found safe; it is a
// workplace with no assessment on record. A period with no committee meeting
// logged is not a period with no meeting.
//
// Every roll-up in this tool keeps the three apart and shows NotRecorded as its
// own visible category. Nothing here ever folds "not recorded" into a
// reassuring total.
type Presence string

const (
	// Recorded: the tool holds a record of the thing.
	Recorded Presence = "recorded"
	// NotRecorded: the tool holds no record. This is a statement about this
	// tool's contents and about nothing else in the world.
	NotRecorded Presence = "not-recorded"
	// NotApplicable: somebody has deliberately recorded that the requirement
	// does not apply, and said why. An unexplained exemption is not accepted.
	NotApplicable Presence = "not-applicable"
)

// Tally counts a roll-up across the three states. There is no "total done"
// field and there is not going to be one.
type Tally struct {
	Recorded      int `json:"recorded"`
	NotRecorded   int `json:"notRecorded"`
	NotApplicable int `json:"notApplicable"`
}

// Count adds one to the right bucket.
func (t *Tally) Count(p Presence) {
	switch p {
	case Recorded:
		t.Recorded++
	case NotApplicable:
		t.NotApplicable++
	default:
		t.NotRecorded++
	}
}

// Total is every row looked at, whatever its state.
func (t Tally) Total() int { return t.Recorded + t.NotRecorded + t.NotApplicable }

// Says is the sentence a roll-up prints. It never reads as "all clear" while
// anything is unrecorded, and it never reads as "nothing required" when there
// was nothing to look at.
func (t Tally) Says(what string) string {
	switch {
	case t.Total() == 0:
		return fmt.Sprintf("No %s on the register at all. This tool has nothing to report — which is not the same as there being nothing to report.", what)
	case t.NotRecorded > 0:
		return fmt.Sprintf("%d of %d %s NOT RECORDED. Not recorded is not the same as not required, and it is not the same as nothing found.", t.NotRecorded, t.Total(), what)
	case t.NotApplicable == t.Total():
		return fmt.Sprintf("All %d %s recorded as not applicable, each with a reason. Nothing here was assessed; it was excluded.", t.Total(), what)
	default:
		return fmt.Sprintf("%d of %d %s recorded, %d recorded as not applicable. Recorded means this tool holds a record — not that the record is right.", t.Recorded, t.Total(), what, t.NotApplicable)
	}
}

// MaxTextLen caps every free-text field, so a pasted document cannot bloat the
// data file.
const MaxTextLen = 2000

// MaxWorkers caps the register. This is a tool for a small shop.
const MaxWorkers = 5000

func clip(text string, max int) string {
	text = strings.TrimSpace(text)
	if len(text) > max {
		return strings.TrimSpace(text[:max])
	}
	return text
}

func monthOf(m int) time.Month { return time.Month(m) }

// Worker is one person on the shop's payroll.
//
// This holds employment and safety-training facts about a named person, and in
// the accident register it is linked to injuries and illnesses. It is sensitive
// personal data and it never leaves the machine: see the README for who can
// read the data file. Code is what every export and every printed document
// uses; Name is shown only inside the tool, to the person operating it.
type Worker struct {
	// Code is the shop's own worker or payroll code. It is the only identifier
	// that appears in an export, a filename or a printed report.
	Code string `json:"code"`
	Name string `json:"name"`
	Role string `json:"role"`
	Area string `json:"area"`
	// HiredOn is the day they started. Zero means not recorded, and a worker
	// with no start date cannot be counted into or out of a period.
	HiredOn Date `json:"hiredOn"`
	// LeftOn is the day they left, zero while they are still employed.
	LeftOn Date `json:"leftOn"`

	SafetyOfficer bool `json:"safetyOfficer"`
	FirstAider    bool `json:"firstAider"`
	// CommitteeSeat is the seat they hold on the OSH committee, empty if none.
	CommitteeSeat string `json:"committeeSeat"`

	// NotApplicable maps a training tier to the reason it does not apply to
	// this worker. A tier listed here counts as NotApplicable rather than
	// NotRecorded, and only because somebody wrote down why.
	NotApplicable map[string]string `json:"notApplicable,omitempty"`

	// LastMedicalOn is the last medical examination recorded for this worker.
	// Zero means none recorded — never "fit", never "none needed".
	LastMedicalOn Date `json:"lastMedicalOn"`
	// MedicalNotApplicable, with a reason, records a deliberate exclusion.
	MedicalNotApplicable bool   `json:"medicalNotApplicable"`
	MedicalNAReason      string `json:"medicalNAReason"`

	Note string `json:"note"`
}

// Validate checks a worker before it goes on the register.
func (w *Worker) Validate() error {
	w.Code = clip(w.Code, 64)
	if w.Code == "" {
		return fmt.Errorf("a worker needs a code — the shop's own payroll or worker number, which is what exports and printed reports use instead of a name")
	}
	w.Name = clip(w.Name, 200)
	w.Role = clip(w.Role, 200)
	w.Area = clip(w.Area, 200)
	w.CommitteeSeat = clip(w.CommitteeSeat, 200)
	w.Note = clip(w.Note, MaxTextLen)
	w.MedicalNAReason = clip(w.MedicalNAReason, MaxTextLen)
	if w.HiredOn.Zero() {
		return fmt.Errorf("worker %s: the day they started is not recorded, and without it this tool cannot count them into a period or tell whether they were hired after the last risk assessment", w.Code)
	}
	if !w.LeftOn.Zero() && w.LeftOn.Before(w.HiredOn) {
		return fmt.Errorf("worker %s: they left on %s, before they started on %s", w.Code, w.LeftOn, w.HiredOn)
	}
	if w.MedicalNotApplicable && strings.TrimSpace(w.MedicalNAReason) == "" {
		return fmt.Errorf("worker %s: recording a medical examination as not applicable needs a reason — an unexplained exemption reads as a gap, and this tool will not record one", w.Code)
	}
	cleaned := map[string]string{}
	for tier, reason := range w.NotApplicable {
		tier = clip(tier, 200)
		reason = clip(reason, MaxTextLen)
		if tier == "" {
			continue
		}
		if reason == "" {
			return fmt.Errorf("worker %s: recording the %q training as not applicable needs a reason", w.Code, tier)
		}
		cleaned[tier] = reason
	}
	w.NotApplicable = cleaned
	return nil
}

// ActiveOn reports whether the worker was employed on a day. A worker with no
// start date is never counted, because a count that quietly includes people
// whose dates nobody typed in is the wrong count.
func (w Worker) ActiveOn(day Date) bool {
	if w.HiredOn.Zero() || day.Zero() {
		return false
	}
	if w.HiredOn.After(day) {
		return false
	}
	if !w.LeftOn.Zero() && w.LeftOn.Before(day) {
		return false
	}
	return true
}

// MedicalPresence is the three-way state of this worker's medical surveillance
// record on a day, with the sentence to show beside it.
func (w Worker) MedicalPresence(asOf Date, intervalMonths int) (Presence, string, Date) {
	switch {
	case w.MedicalNotApplicable:
		return NotApplicable, "recorded as not applicable: " + w.MedicalNAReason, Date{}
	case w.LastMedicalOn.Zero():
		return NotRecorded, "no medical examination recorded. That is not a finding that none is needed, and it is not a finding that the worker is fit.", Date{}
	case intervalMonths <= 0:
		return Recorded, "last examined " + w.LastMedicalOn.String() + ". How often it repeats is not recorded in this tool, so no next date is worked out.", Date{}
	default:
		due := AddMonths(w.LastMedicalOn, intervalMonths)
		if due.Before(asOf) {
			return Recorded, fmt.Sprintf("last examined %s; the next one was due %s, %s ago", w.LastMedicalOn, due, Days(DaysBetween(due, asOf))), due
		}
		return Recorded, fmt.Sprintf("last examined %s; the next one is due %s, in %s", w.LastMedicalOn, due, Days(DaysBetween(asOf, due))), due
	}
}

// Headcount is the worker count on a day, with the people whose dates make them
// uncountable listed separately rather than dropped in silence.
type Headcount struct {
	AsOf Date `json:"asOf"`
	// Active is the number of workers employed on the day.
	Active int `json:"active"`
	// Uncountable are workers on the register whose start date is missing, so
	// this tool cannot place them in or out of the day. They are not in Active
	// and the interface must show them, because a headcount that is quietly
	// short is the input to every threshold in the tool.
	Uncountable []string `json:"uncountable"`
	// SafetyOfficers, FirstAiders and CommitteeSeats are counted among the
	// active workers only.
	SafetyOfficers int `json:"safetyOfficers"`
	FirstAiders    int `json:"firstAiders"`
	CommitteeSeats int `json:"committeeSeats"`
}

// MarshalJSON sends the headcount's own sentence out with it, so the interface
// never has to compose the "may be short" warning itself.
func (h Headcount) MarshalJSON() ([]byte, error) {
	type plain Headcount
	return json.Marshal(struct {
		plain
		Says string `json:"says"`
	}{plain(h), h.Says()})
}

// Says is the headcount in one sentence, never hiding the uncountable.
func (h Headcount) Says() string {
	if len(h.Uncountable) == 0 {
		return fmt.Sprintf("%d worker(s) employed on %s.", h.Active, h.AsOf)
	}
	return fmt.Sprintf("%d worker(s) employed on %s, plus %d on the register whose start date is not recorded and who are therefore NOT in this count: %s. Every threshold below is worked out from %d, which may be short.",
		h.Active, h.AsOf, len(h.Uncountable), strings.Join(h.Uncountable, ", "), h.Active)
}

// CountOn builds the headcount for a day.
func CountOn(workers []Worker, asOf Date) Headcount {
	out := Headcount{AsOf: asOf, Uncountable: []string{}}
	for _, w := range workers {
		if w.HiredOn.Zero() {
			out.Uncountable = append(out.Uncountable, w.Code)
			continue
		}
		if !w.ActiveOn(asOf) {
			continue
		}
		out.Active++
		if w.SafetyOfficer {
			out.SafetyOfficers++
		}
		if w.FirstAider {
			out.FirstAiders++
		}
		if strings.TrimSpace(w.CommitteeSeat) != "" {
			out.CommitteeSeats++
		}
	}
	sort.Strings(out.Uncountable)
	return out
}
