package osh

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// The implementing rules of RA 11058 were rewritten. Department Order 252-25
// took effect on 16 May 2025 in place of Department Order 198-18, and this tool
// went on pointing at 198-18 until 22 December 2026. So everything an operator
// read off "the standard" carries the order it was read from, and a figure read
// from the wrong one for the day in question is DRAFT until somebody checks it.
//
// This tool does not know which figures 252-25 changed, and does not say.
//
// Text of the order (scan, 110 pages): https://www.alburolaw.com/department-order-no-252-25-revised-implementing-rules-and-regulations-of-republic-act-no-1058-entitled-an-act-strengthening-compliance-with-occupational-safety-and-health-standards-and-providing/
// Section 49 supersedes DO 198-18. Section 50 starts the new rules fifteen days
// after publication in two newspapers, and gives no date. Section 47 applies
// them to pending inspections and cases; it says nothing about reports on
// earlier accidents, so measuring those by the old window is this tool's reading.
// Effective date: https://leglobal.law/2025/06/24/philippines-stricter-rules-safer-workplaces-tightening-of-occupational-safety-and-health-standards-under-do-252-25-or-the-revised-implementing-rules-and-regulations-of-r-a-no-11058/

// Order names the implementing rules a figure was read from.
type Order string

const (
	OrderFormer  Order = "DO 198-18"
	OrderCurrent Order = "DO 252-25"
)

// OrderCurrentFrom is the first day DO 252-25 applied.
var OrderCurrentFrom = NewDate(2025, time.May, 16)

// OrderOn is the order in force on a day. No day means today's rules.
func OrderOn(day Date) Order {
	if !day.Zero() && day.Before(OrderCurrentFrom) {
		return OrderFormer
	}
	return OrderCurrent
}

var (
	citesCurrent = regexp.MustCompile(`\b252\b`)
	citesFormer  = regexp.MustCompile(`\b198\b`)
)

// orderOf reads the order out of the operator's own citation, and falls back to
// the one given where the citation names neither.
func orderOf(source string, otherwise Order) Order {
	switch {
	case citesCurrent.MatchString(source):
		return OrderCurrent
	case citesFormer.MatchString(source):
		return OrderFormer
	}
	return otherwise
}

// orderSaved is the order for something being saved now. Saving again under the
// same citation is not reading the new order, so it keeps the order it had.
func orderSaved(source, sourceBefore string, before Order) Order {
	otherwise := OrderCurrent
	if before != "" && strings.TrimSpace(source) == strings.TrimSpace(sourceBefore) {
		otherwise = before
	}
	return orderOf(source, otherwise)
}

// checkedAgain is the citation after the operator has checked an old figure
// against the current order. The old citation stays in front of it.
func checkedAgain(source string, on Date) string {
	note := fmt.Sprintf("checked again against %s on %s", OrderCurrent, on)
	source = strings.TrimSpace(source)
	if source == "" {
		return note
	}
	if room := MaxTextLen - len(note) - 2; len(source) > room {
		source = strings.ToValidUTF8(source[:room], "")
	}
	return source + "; " + note
}

// Former is what a figure was while DO 198-18 was in force, kept when the
// operator records the current one so that an accident from before 16 May 2025
// is still measured against the window that applied to it.
type Former struct {
	Value       int    `json:"value"`
	Choice      string `json:"choice,omitempty"`
	Source      string `json:"source"`
	Confirmed   bool   `json:"confirmed"`
	ConfirmedOn Date   `json:"confirmedOn"`
	ConfirmedBy string `json:"confirmedBy"`
}

// On is the figures as they stood on a day: each one's DO 198-18 value where the
// day is before 16 May 2025 and there is one.
func (p Params) On(day Date) Params {
	if OrderOn(day) == OrderCurrent {
		return p
	}
	out := Params{Items: make([]Param, len(p.Items)), Table: p.Table}
	for i, item := range p.Items {
		item.wanted = OrderFormer
		if was := item.Former; was != nil {
			item.Value, item.Choice, item.Source = was.Value, was.Choice, was.Source
			item.Confirmed, item.ConfirmedOn, item.ConfirmedBy = was.Confirmed, was.ConfirmedOn, was.ConfirmedBy
			item.Order = OrderFormer
		}
		out.Items[i] = item
	}
	return out
}

// WrongOrder reports a figure that was confirmed, but against an order that is
// not the one in force on the day being asked about.
func (p Param) WrongOrder() bool {
	wanted := p.wanted
	if wanted == "" {
		wanted = OrderCurrent
	}
	return p.Statutory && p.Confirmed && p.Order != wanted
}

// wrongOrderSays is the warning that goes with it.
func wrongOrderSays(read Order) string {
	if read == OrderCurrent {
		return fmt.Sprintf("read from %s, which was not in force before %s", OrderCurrent, OrderCurrentFrom)
	}
	return fmt.Sprintf("read from %s, which %s replaced on %s: CHECK IT AGAIN", OrderFormer, OrderCurrent, OrderCurrentFrom)
}

// The things on a register that are read off the standard.
const (
	CheckFigure  = "figure"
	CheckTable   = "table"
	CheckRisk    = "risk"
	CheckSection = "section"
)

// Outdated is one thing the operator confirmed against DO 198-18 and has not
// yet checked against DO 252-25.
type Outdated struct {
	Kind   string `json:"kind"`
	Key    string `json:"key"`
	What   string `json:"what"`
	Source string `json:"source"`
}

// Outdated lists everything on the register still resting on DO 198-18.
func (r *Register) Outdated() []Outdated {
	out := []Outdated{}
	for _, item := range r.Params.Items {
		if item.WrongOrder() {
			out = append(out, Outdated{CheckFigure, item.Key, item.Label + ": " + item.Shown(), item.Source})
		}
	}
	if table := r.Params.Table; table.WrongOrder() {
		out = append(out, Outdated{CheckTable, "", fmt.Sprintf("Requirement table: %d row(s)", len(table.Bands)), table.Source})
	}
	if e := r.Establishment; e.WrongOrder() {
		out = append(out, Outdated{CheckRisk, "", "Risk classification: " + e.RiskClass, e.RiskSource})
	}
	for _, section := range r.Program.Sections {
		if section.WrongOrder() {
			out = append(out, Outdated{CheckSection, section.Key, "OSH programme section: " + section.Heading, section.Source})
		}
	}
	return out
}

// CheckAgain records that the operator has checked one outdated thing against
// DO 252-25 and it still stands. The figure itself does not change; a figure
// that is different under the new order is typed in where it always was.
func (r *Register) CheckAgain(kind, key string, on Date) error {
	switch kind {
	case CheckFigure:
		for i := range r.Params.Items {
			if item := &r.Params.Items[i]; item.Key == key && item.WrongOrder() {
				item.keepFormer()
				item.Source, item.Order, item.ConfirmedOn = checkedAgain(item.Source, on), OrderCurrent, on
				return nil
			}
		}
	case CheckTable:
		if table := &r.Params.Table; table.WrongOrder() {
			table.Source, table.Order, table.ConfirmedOn = checkedAgain(table.Source, on), OrderCurrent, on
			return nil
		}
	case CheckRisk:
		if e := &r.Establishment; e.WrongOrder() {
			e.RiskSource, e.RiskOrder = checkedAgain(e.RiskSource, on), OrderCurrent
			r.Normalise()
			return nil
		}
	case CheckSection:
		for i := range r.Program.Sections {
			if section := &r.Program.Sections[i]; section.Key == key && section.WrongOrder() {
				section.Source, section.Order = checkedAgain(section.Source, on), OrderCurrent
				return nil
			}
		}
	}
	return fmt.Errorf("there is nothing called %s %q waiting to be checked against %s", kind, key, OrderCurrent)
}

// CSHPNote is for a shop that also builds or installs on site. The programme in
// this tool is not that document.
//
// https://newswav.com/article/dole-streamlines-construction-safety-compliance-with-online-filing-A2603_3LCFZ4 (4 March 2026)
// https://www.dailyguardian.com.ph/blog/dole-takes-construction-safety-applications-online (21 May 2026)
const CSHPNote = "Do you also build or install on a site? Then this programme is not enough. " +
	"Construction work needs its own Construction Safety and Health Program (CSHP), and since March 2026 (DOLE Labor Advisory 03-26) " +
	"it is filed online with DOLE, free of charge, before any construction starts. " +
	"Once DOLE has acknowledged it: print it, brief the workers and post it on the site. This tool does not write or file a CSHP."
