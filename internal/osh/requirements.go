package osh

import (
	"fmt"
	"strings"
)

// The requirement set is the whole point of the pack and it is also the most
// dangerous thing in it.
//
// RA 11058 and DO 252-25 scale what a workplace must have by how many workers
// it has and how its activities are classified for risk: how many safety
// officers, how many first-aiders, who sits on the OSH committee, which
// training tier each of them must hold. Those numbers live in the standards.
// This tool does not know them and will not guess them.
//
// What this file does is the arithmetic once the operator has typed the numbers
// in: find the row that covers this shop today, compare it with what is
// actually on the register, say what is short, and — when a worker joins or
// leaves and the count crosses one of the operator's own thresholds — say which
// row it moved to and why the requirement set changed.
//
// Every answer carries its Basis. While the table is unconfirmed, every answer
// is DRAFT.

// Shortfall is one line of the comparison between what the row requires and
// what the register holds.
type Shortfall struct {
	What     string `json:"what"`
	Required int    `json:"required"`
	OnFile   int    `json:"onFile"`
	Short    int    `json:"short"`
	Says     string `json:"says"`
}

// RequirementSet is what this tool can say is required of the shop on a day.
type RequirementSet struct {
	AsOf      Date      `json:"asOf"`
	Headcount Headcount `json:"headcount"`
	RiskClass string    `json:"riskClass"`

	// Matched is the requirement-table row that covers this shop, nil when no
	// row covers it.
	Matched *Band `json:"matched,omitempty"`
	// Known reports whether this tool was able to say anything at all about
	// what is required. False is the shipped state and it is loud.
	Known bool `json:"known"`
	// Headline is the one sentence at the top. When nothing is known it says
	// so in those words and never implies that nothing is required.
	Headline string `json:"headline"`

	Shortfalls []Shortfall `json:"shortfalls"`
	// Tiers are the training tiers the matched row names, which is what the
	// training board pairs workers against.
	Tiers []string `json:"tiers"`
	// Why explains how the row was arrived at and, when a boundary is near,
	// which worker count would move the shop to the next row.
	Why []string `json:"why"`
	// Basis names every figure the set rests on and whether each is confirmed.
	Basis Basis `json:"basis"`
}

// Draft is true while anything the set rests on is unconfirmed. The interface
// must stamp a Draft set and must not let it be printed as the shop's
// requirement list.
func (r RequirementSet) Draft() bool { return r.Basis.Draft }

// Requirements works out the requirement set for a day.
func Requirements(workers []Worker, riskClass string, asOf Date, params Params) RequirementSet {
	head := CountOn(workers, asOf)
	riskClass = strings.ToLower(strings.TrimSpace(riskClass))

	out := RequirementSet{
		AsOf:       asOf,
		Headcount:  head,
		RiskClass:  riskClass,
		Shortfalls: []Shortfall{},
		Tiers:      []string{},
		Why:        []string{},
	}
	out.Basis = params.WithTable(params.BasisFor(KeyOfficerTrainingHours, KeyWorkerTrainingHours))

	if riskClass == "" {
		out.Headline = "RISK CLASSIFICATION NOT RECORDED. " + ActName + " and " + DOName +
			" scale what is required by worker count and by how the establishment's activities are classified for risk. Until the classification is recorded, this tool cannot pick a row, and it will not pick one for you."
		out.Why = append(out.Why, "Which activities fall in which classification is set out in the standards' own list. This tool does not reproduce that list and does not guess at it — classify your own establishment from your own copy and record where you read it.")
		out.Basis.Missing = append(out.Basis.Missing, "the establishment's risk classification")
		out.Basis.Draft = true
		return out
	}
	out.Why = append(out.Why, fmt.Sprintf("Worked out for %s risk, which you recorded for this establishment. This tool did not classify you; it has no list of which activities fall in which class.", riskClass))
	out.Why = append(out.Why, head.Says())

	if len(params.Table.Bands) == 0 {
		out.Headline = "NO REQUIREMENT TABLE RECORDED. This tool holds no worker-count thresholds, so it cannot tell you how many safety officers, first-aiders or committee members are required of a shop with " +
			fmt.Sprintf("%d worker(s) at %s risk. THAT IS THIS TOOL BEING EMPTY, NOT YOU BEING COMPLIANT.", head.Active, riskClass)
		out.Why = append(out.Why, "Open Figures and thresholds, read the numbers off your own copy of "+DOName+", type them in, and record where you read them.")
		return out
	}

	var matched *Band
	for i := range params.Table.Bands {
		if params.Table.Bands[i].Covers(head.Active, riskClass) {
			band := params.Table.Bands[i]
			matched = &band
			break
		}
	}
	if matched == nil {
		out.Headline = fmt.Sprintf("NO ROW IN YOUR REQUIREMENT TABLE COVERS %d worker(s) at %s risk. This tool cannot say what is required. A gap in the table is not an absence of requirements.", head.Active, riskClass)
		out.Why = append(out.Why, fmt.Sprintf("The table has %d row(s) and none of them covers this combination. Add a row that does.", len(params.Table.Bands)))
		out.Basis.Draft = true
		return out
	}

	out.Matched = matched
	out.Known = true
	out.Why = append(out.Why, fmt.Sprintf("Row matched: %s at %s risk.", matched.Range(), classOrAny(matched.RiskClass)))
	if strings.TrimSpace(matched.Note) != "" {
		out.Why = append(out.Why, "Your note on that row: "+matched.Note)
	}

	add := func(what string, required, onFile int) {
		short := required - onFile
		if short < 0 {
			short = 0
		}
		says := fmt.Sprintf("%d required by the row you recorded, %d on the register.", required, onFile)
		if required == 0 {
			says = fmt.Sprintf("the row you recorded puts no figure here, and %d are on the register. A blank in your own table is not a finding that none is required.", onFile)
		} else if short > 0 {
			says += fmt.Sprintf(" SHORT BY %d.", short)
		} else {
			says += " Met, as far as the numbers go — this counts people marked in the register and checks nothing about what they hold."
		}
		out.Shortfalls = append(out.Shortfalls, Shortfall{What: what, Required: required, OnFile: onFile, Short: short, Says: says})
	}
	add("safety officers", matched.SafetyOfficers, head.SafetyOfficers)
	add("first-aiders", matched.FirstAiders, head.FirstAiders)
	add("OSH committee members", matched.CommitteeMembers, head.CommitteeSeats)

	if tier := strings.TrimSpace(matched.TrainingTier); tier != "" {
		for _, part := range strings.Split(tier, ",") {
			if part = strings.TrimSpace(part); part != "" {
				out.Tiers = append(out.Tiers, part)
			}
		}
	}
	if len(out.Tiers) == 0 {
		out.Why = append(out.Why, "The matched row names no training tier, so the training board has nothing to pair workers against. Name the tier on the row for this tool to check training at all.")
	}

	// The threshold the shop is sitting next to. This is the sentence an
	// operator actually needs: not "you need two safety officers" but "one more
	// worker and you need two".
	if next, ok := nextBand(params.Table.Bands, *matched, riskClass); ok {
		out.Why = append(out.Why, fmt.Sprintf("The next row up in your table starts at %d worker(s): %s. At that count the requirement set changes to %d safety officer(s), %d first-aider(s) and %d committee member(s).",
			next.MinWorkers, next.Range(), next.SafetyOfficers, next.FirstAiders, next.CommitteeMembers))
		if matched.MaxWorkers > 0 {
			out.Why = append(out.Why, fmt.Sprintf("You are %d worker(s) inside the current row's ceiling of %d.", matched.MaxWorkers-head.Active, matched.MaxWorkers))
		}
	}

	short := 0
	for _, item := range out.Shortfalls {
		short += item.Short
	}
	switch {
	case short > 0:
		out.Headline = fmt.Sprintf("Short against the row you recorded for %d worker(s) at %s risk.", head.Active, riskClass)
	default:
		out.Headline = fmt.Sprintf("The counts on the register meet the row you recorded for %d worker(s) at %s risk.", head.Active, riskClass)
	}
	if out.Basis.Draft {
		out.Headline = "DRAFT — " + out.Headline + " At least one figure behind it is unconfirmed or was read from rules since replaced, so this is not a requirement list anyone should act on."
	}
	return out
}

// nextBand finds the row above the matched one at the same risk
// classification, used to say which worker count moves the shop up.
func nextBand(bands []Band, matched Band, riskClass string) (Band, bool) {
	best := Band{}
	found := false
	for _, band := range bands {
		if band.RiskClass != "" && !strings.EqualFold(band.RiskClass, riskClass) {
			continue
		}
		if band.MinWorkers <= matched.MinWorkers {
			continue
		}
		if !found || band.MinWorkers < best.MinWorkers {
			best, found = band, true
		}
	}
	return best, found
}

// CrossingNote compares the requirement set at two worker counts and says
// whether crossing between them changes what is required, and why. It is what
// the interface calls when the operator asks "what happens when we take on
// another two people".
type CrossingNote struct {
	From    int      `json:"from"`
	To      int      `json:"to"`
	Changes bool     `json:"changes"`
	Says    string   `json:"says"`
	Detail  []string `json:"detail"`
	Basis   Basis    `json:"basis"`
}

// Crossing answers the "what if" without touching the register.
func Crossing(from, to int, riskClass string, params Params) CrossingNote {
	note := CrossingNote{From: from, To: to, Detail: []string{}}
	note.Basis = params.WithTable(Basis{Rests: []string{}, Missing: []string{}})
	riskClass = strings.ToLower(strings.TrimSpace(riskClass))

	if riskClass == "" {
		note.Says = "Risk classification not recorded, so this tool cannot say what either count requires."
		note.Basis.Draft = true
		return note
	}
	if len(params.Table.Bands) == 0 {
		note.Says = "No requirement table recorded, so this tool cannot say what either count requires. An empty table is not a finding that the counts do not matter."
		note.Basis.Draft = true
		return note
	}

	find := func(n int) (Band, bool) {
		for _, band := range params.Table.Bands {
			if band.Covers(n, riskClass) {
				return band, true
			}
		}
		return Band{}, false
	}
	a, okA := find(from)
	b, okB := find(to)
	switch {
	case !okA && !okB:
		note.Says = fmt.Sprintf("No row in your table covers %d or %d worker(s) at %s risk.", from, to, riskClass)
		note.Basis.Draft = true
		return note
	case !okA:
		note.Changes = true
		note.Says = fmt.Sprintf("No row covers %d worker(s); %d falls in %s.", from, to, b.Range())
		note.Basis.Draft = true
		return note
	case !okB:
		note.Changes = true
		note.Says = fmt.Sprintf("%d worker(s) falls in %s; no row covers %d.", from, a.Range(), to)
		note.Basis.Draft = true
		return note
	}

	if a.MinWorkers == b.MinWorkers && a.MaxWorkers == b.MaxWorkers {
		note.Says = fmt.Sprintf("Both %d and %d worker(s) fall in the same row, %s, so nothing changes.", from, to, a.Range())
		return note
	}
	note.Changes = true
	note.Says = fmt.Sprintf("Going from %d to %d worker(s) crosses a threshold in your own table: out of %s and into %s. The requirement set changes because of that boundary and for no other reason.", from, to, a.Range(), b.Range())
	if a.SafetyOfficers != b.SafetyOfficers {
		note.Detail = append(note.Detail, fmt.Sprintf("safety officers: %d becomes %d", a.SafetyOfficers, b.SafetyOfficers))
	}
	if a.FirstAiders != b.FirstAiders {
		note.Detail = append(note.Detail, fmt.Sprintf("first-aiders: %d becomes %d", a.FirstAiders, b.FirstAiders))
	}
	if a.CommitteeMembers != b.CommitteeMembers {
		note.Detail = append(note.Detail, fmt.Sprintf("OSH committee members: %d becomes %d", a.CommitteeMembers, b.CommitteeMembers))
	}
	if !strings.EqualFold(a.TrainingTier, b.TrainingTier) {
		note.Detail = append(note.Detail, fmt.Sprintf("training tier: %q becomes %q", a.TrainingTier, b.TrainingTier))
	}
	if len(note.Detail) == 0 {
		note.Detail = append(note.Detail, "the two rows carry the same figures, so crossing the boundary changes nothing in practice")
	}
	return note
}
