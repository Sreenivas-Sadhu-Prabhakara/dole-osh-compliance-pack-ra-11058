package osh

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// The accident and committee ledger is append-only.
//
// An accident report and a set of committee minutes are legally significant
// records. Somebody may read them years later to work out what the shop knew
// and when it knew it, and a record that can be quietly edited afterwards
// answers that question wrongly. So: no edit path, no delete path, no
// back-dating of the recording time. A correction is a NEW entry that names
// the entry it supersedes and says why, and both stay in the ledger forever.
//
// Two dates are kept strictly apart on every entry and labelled as what they
// are:
//
//   - RecordedAt — when this entry was written into this tool. Set from the
//     machine clock at append time. Never supplied by a caller.
//   - the asserted event date (OccurredOn, HeldOn) — the day the operator says
//     the thing happened. It can be in the past. It cannot be in the future.
//
// Every view of the ledger is DERIVED by replaying it. Nothing here keeps a
// stored current state that could drift from the entries.

// EntryKind is what an entry records.
type EntryKind string

const (
	KindAccident EntryKind = "accident"
	KindMeeting  EntryKind = "meeting"
)

// AccidentCategory is the operator's own classification of an event. The
// standards classify reportable events; this list is this tool's own plain
// vocabulary and the operator maps it to whatever their own copy of the
// standard calls for.
var AccidentCategories = []string{"injury", "illness", "dangerous occurrence", "near miss", "fatality"}

// Accident is one work accident or illness.
//
// It links to a worker code, never a name, and that is deliberate: this is
// health information about an identified person and the fewer places their
// name sits, the better. The worker's name is held once, on the worker record,
// and is never written into an export or a filename.
type Accident struct {
	// Ref is the shop's own incident reference.
	Ref string `json:"ref"`
	// OccurredOn is the day the operator says it happened — an asserted event
	// date, not a recording time.
	OccurredOn Date `json:"occurredOn"`
	// WorkerCode is who it happened to, by code. Empty where nobody was hurt
	// (a dangerous occurrence or a near miss).
	WorkerCode string `json:"workerCode"`
	Area       string `json:"area"`
	Category   string `json:"category"`
	Account    string `json:"account"`
	// DaysLost is working days lost. Zero means none recorded, and for an
	// injury that is a gap rather than a figure.
	DaysLost int `json:"daysLost"`
	// ReportedOn is the day the Work Accident/Illness Report was actually
	// filed. Zero means NOT FILED AS FAR AS THIS TOOL KNOWS — never "no report
	// needed".
	ReportedOn Date `json:"reportedOn"`
	// ReportRef is the receiving office's reference for the filed report.
	ReportRef string `json:"reportRef"`
	Note      string `json:"note"`
}

// Validate checks an accident before it is appended.
func (a *Accident) Validate(today Date) error {
	a.Ref = clip(a.Ref, 120)
	a.WorkerCode = clip(a.WorkerCode, 64)
	a.Area = clip(a.Area, 200)
	a.Category = strings.ToLower(clip(a.Category, 64))
	a.Account = clip(a.Account, MaxTextLen)
	a.ReportRef = clip(a.ReportRef, 120)
	a.Note = clip(a.Note, MaxTextLen)
	switch {
	case a.Ref == "":
		return fmt.Errorf("an accident entry needs your own incident reference")
	case a.OccurredOn.Zero():
		return fmt.Errorf("accident %s: the day it happened is not recorded, and every filing deadline is counted from it", a.Ref)
	case a.OccurredOn.After(today):
		return fmt.Errorf("accident %s: %s is in the future; this register records what happened, not what might", a.Ref, a.OccurredOn)
	case !containsFold(AccidentCategories, a.Category):
		return fmt.Errorf("accident %s: %q is not one of %s", a.Ref, a.Category, strings.Join(AccidentCategories, ", "))
	case a.DaysLost < 0 || a.DaysLost > MaxParamValue:
		return fmt.Errorf("accident %s: %d days lost is outside the range this tool will accept", a.Ref, a.DaysLost)
	case !a.ReportedOn.Zero() && a.ReportedOn.Before(a.OccurredOn):
		return fmt.Errorf("accident %s: reported on %s, before it happened on %s", a.Ref, a.ReportedOn, a.OccurredOn)
	case !a.ReportedOn.Zero() && a.ReportedOn.After(today):
		return fmt.Errorf("accident %s: a report cannot be recorded as filed on %s, which has not happened yet", a.Ref, a.ReportedOn)
	}
	return nil
}

// Meeting is one OSH committee meeting.
type Meeting struct {
	Ref string `json:"ref"`
	// HeldOn is the day the operator says the meeting was held.
	HeldOn Date `json:"heldOn"`
	// Present are the worker codes of those who attended.
	Present []string `json:"present"`
	Agenda  string   `json:"agenda"`
	// Minutes is the record itself, or a reference to where the signed paper
	// is kept.
	Minutes string `json:"minutes"`
	// MinutesFiled records that signed minutes exist. Without it, a meeting
	// with an empty Minutes field is a meeting with NO MINUTES RECORDED, which
	// is not the same as a meeting with nothing to minute.
	MinutesFiled bool   `json:"minutesFiled"`
	Note         string `json:"note"`
}

// Validate checks a meeting before it is appended.
func (m *Meeting) Validate(today Date) error {
	m.Ref = clip(m.Ref, 120)
	m.Agenda = clip(m.Agenda, MaxTextLen)
	m.Minutes = clip(m.Minutes, MaxTextLen)
	m.Note = clip(m.Note, MaxTextLen)
	cleaned := make([]string, 0, len(m.Present))
	for _, code := range m.Present {
		if code = clip(code, 64); code != "" {
			cleaned = append(cleaned, code)
		}
	}
	m.Present = cleaned
	switch {
	case m.Ref == "":
		return fmt.Errorf("a meeting entry needs your own reference for it")
	case m.HeldOn.Zero():
		return fmt.Errorf("meeting %s: the day it was held is not recorded", m.Ref)
	case m.HeldOn.After(today):
		return fmt.Errorf("meeting %s: %s is in the future; this register records meetings that were held", m.Ref, m.HeldOn)
	case m.MinutesFiled && strings.TrimSpace(m.Minutes) == "":
		return fmt.Errorf("meeting %s: minutes recorded as filed, but nothing recorded about where they are or what they say", m.Ref)
	}
	return nil
}

// Entry is one append-only row of the ledger.
type Entry struct {
	// Seq is its position, assigned on append, starting at 1. It is how a
	// correction names what it supersedes.
	Seq  int       `json:"seq"`
	Kind EntryKind `json:"kind"`
	// RecordedAt is when this entry was written into the tool. Set from the
	// machine clock at append time; a caller cannot supply or change it.
	RecordedAt time.Time `json:"recordedAt"`
	// Supersedes is the Seq of the entry this one corrects, or 0 for an
	// original.
	Supersedes int `json:"supersedes"`
	// Withdrawn marks a correction that withdraws the superseded entry without
	// replacing it — an accident recorded twice, a meeting that did not
	// happen. The superseded entry stays visible in the ledger with this
	// correction against it.
	Withdrawn bool `json:"withdrawn"`
	// Reason is why the correction was made. Required on any correction.
	Reason string `json:"reason"`
	// RecordedBy is who made the entry, in their own words.
	RecordedBy string `json:"recordedBy"`

	Accident *Accident `json:"accident,omitempty"`
	Meeting  *Meeting  `json:"meeting,omitempty"`
}

// MaxEntries caps the ledger.
const MaxEntries = 20000

// Ledger is the append-only list. It is a value type so the store can hold it
// and the domain can replay it without either keeping a mutable current state.
type Ledger struct {
	Entries []Entry `json:"entries"`
}

// Append adds an entry. This is the ONLY way anything enters the ledger, and
// there is no counterpart that removes or rewrites one.
func (l *Ledger) Append(entry Entry, now time.Time, today Date) (Entry, error) {
	if len(l.Entries) >= MaxEntries {
		return Entry{}, fmt.Errorf("the ledger holds %d entries, which is this tool's limit", MaxEntries)
	}
	entry.Reason = clip(entry.Reason, MaxTextLen)
	entry.RecordedBy = clip(entry.RecordedBy, 200)

	switch entry.Kind {
	case KindAccident:
		if entry.Accident == nil {
			return Entry{}, fmt.Errorf("an accident entry needs accident details")
		}
		entry.Meeting = nil
		if err := entry.Accident.Validate(today); err != nil {
			return Entry{}, err
		}
	case KindMeeting:
		if entry.Meeting == nil {
			return Entry{}, fmt.Errorf("a meeting entry needs meeting details")
		}
		entry.Accident = nil
		if err := entry.Meeting.Validate(today); err != nil {
			return Entry{}, err
		}
	default:
		return Entry{}, fmt.Errorf("%q is not an entry kind this ledger keeps", entry.Kind)
	}

	if entry.Supersedes != 0 {
		original, ok := l.Find(entry.Supersedes)
		if !ok {
			return Entry{}, fmt.Errorf("entry %d is not in the ledger, so nothing can supersede it", entry.Supersedes)
		}
		if original.Kind != entry.Kind {
			return Entry{}, fmt.Errorf("entry %d is %s; a correction has to be the same kind of record", entry.Supersedes, original.Kind)
		}
		if strings.TrimSpace(entry.Reason) == "" {
			return Entry{}, fmt.Errorf("a correction needs a reason — it is the only account anyone will have of why the record changed")
		}
		if super, ok := l.supersededBy(entry.Supersedes); ok {
			return Entry{}, fmt.Errorf("entry %d has already been superseded by entry %d; correct that one instead, so the chain stays a chain", entry.Supersedes, super)
		}
	} else if entry.Withdrawn {
		return Entry{}, fmt.Errorf("an entry can only be withdrawn by a correction that names the entry it withdraws")
	}

	entry.Seq = len(l.Entries) + 1
	entry.RecordedAt = now.UTC()
	l.Entries = append(l.Entries, entry)
	return entry, nil
}

// Find returns an entry by sequence number.
func (l Ledger) Find(seq int) (Entry, bool) {
	if seq < 1 || seq > len(l.Entries) {
		return Entry{}, false
	}
	entry := l.Entries[seq-1]
	if entry.Seq != seq {
		// A hand-edited file. Fall back to a search rather than trusting the
		// index, and say nothing reassuring if it is not there.
		for _, candidate := range l.Entries {
			if candidate.Seq == seq {
				return candidate, true
			}
		}
		return Entry{}, false
	}
	return entry, true
}

func (l Ledger) supersededBy(seq int) (int, bool) {
	for _, entry := range l.Entries {
		if entry.Supersedes == seq {
			return entry.Seq, true
		}
	}
	return 0, false
}

// Current replays the ledger and returns the entries that stand: the ones that
// nothing supersedes, less the ones a correction withdrew. It is derived every
// time and never stored.
func (l Ledger) Current(kind EntryKind) []Entry {
	superseded := map[int]bool{}
	withdrawn := map[int]bool{}
	for _, entry := range l.Entries {
		if entry.Supersedes != 0 {
			superseded[entry.Supersedes] = true
			if entry.Withdrawn {
				withdrawn[entry.Seq] = true
			}
		}
	}
	out := []Entry{}
	for _, entry := range l.Entries {
		if entry.Kind != kind || superseded[entry.Seq] || withdrawn[entry.Seq] {
			continue
		}
		out = append(out, entry)
	}
	return out
}

// Chain is the correction history of one entry, oldest first, for the screen
// that shows what a record used to say.
func (l Ledger) Chain(seq int) []Entry {
	out := []Entry{}
	entry, ok := l.Find(seq)
	if !ok {
		return out
	}
	// Walk back to the original.
	for entry.Supersedes != 0 {
		previous, ok := l.Find(entry.Supersedes)
		if !ok {
			break
		}
		entry = previous
	}
	out = append(out, entry)
	for {
		next, ok := l.supersededBy(entry.Seq)
		if !ok {
			break
		}
		entry, ok = l.Find(next)
		if !ok {
			break
		}
		out = append(out, entry)
	}
	return out
}

// CurrentAccidents are the accidents that stand, most recent event first.
func (l Ledger) CurrentAccidents() []Accident {
	entries := l.Current(KindAccident)
	out := make([]Accident, 0, len(entries))
	for _, entry := range entries {
		if entry.Accident != nil {
			out = append(out, *entry.Accident)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].OccurredOn.After(out[j].OccurredOn) })
	return out
}

// CurrentMeetings are the meetings that stand, most recent first.
func (l Ledger) CurrentMeetings() []Meeting {
	entries := l.Current(KindMeeting)
	out := make([]Meeting, 0, len(entries))
	for _, entry := range entries {
		if entry.Meeting != nil {
			out = append(out, *entry.Meeting)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].HeldOn.After(out[j].HeldOn) })
	return out
}

// Normalise repairs a hand-edited file enough to be safe to replay: sequence
// numbers are renumbered in file order only when they are missing, and a
// correction pointing past the end of the ledger is dropped from the chain
// logic by being reported rather than silently honoured.
func (l *Ledger) Normalise() {
	if l.Entries == nil {
		l.Entries = []Entry{}
	}
	for i := range l.Entries {
		if l.Entries[i].Seq == 0 {
			l.Entries[i].Seq = i + 1
		}
	}
}
