package osh

import (
	"fmt"
	"sort"
	"strings"
)

// The hazard and risk register.
//
// An empty hazard register is the single most dangerous screen this tool could
// draw, because the obvious way to draw it — a green panel reading "no risks" —
// is a lie in the shape of a reassurance. An empty register means NO
// ASSESSMENT HAS BEEN RECORDED. A workplace that was assessed and found to
// have no significant risk is a different claim, it is a claim somebody made
// on a date, and this tool will only show it when somebody has actually
// recorded it as such.
//
// So the register holds three things apart: hazards recorded with an
// assessment, hazards recorded with no assessment yet, and areas explicitly
// recorded as assessed-and-nothing-found by a named person on a date.

// Hazard is one entry in the register.
type Hazard struct {
	Ref         string `json:"ref"`
	Area        string `json:"area"`
	Description string `json:"hazard"`
	// AssessedOn is the day the assessment was made. Zero means NO ASSESSMENT
	// RECORDED for this hazard — the hazard has been written down, nothing
	// more.
	AssessedOn Date   `json:"assessedOn"`
	AssessedBy string `json:"assessedBy"`
	// Likelihood and Severity are the operator's own scale, 1 to 5. Zero means
	// not recorded, which is why there is no score either.
	Likelihood int `json:"likelihood"`
	Severity   int `json:"severity"`
	// Controls is what is in place. ControlsNotApplicable, with a reason,
	// records a deliberate decision that none is needed.
	Controls              string `json:"controls"`
	ControlsNotApplicable bool   `json:"controlsNotApplicable"`
	ControlsNAReason      string `json:"controlsNAReason"`
	// ClosedOn records that the hazard has been eliminated. Zero means open.
	ClosedOn Date   `json:"closedOn"`
	Note     string `json:"note"`
}

// MaxScale is the top of the likelihood and severity scale.
const MaxScale = 5

// Validate checks a hazard before it goes on the register.
func (h *Hazard) Validate() error {
	h.Ref = clip(h.Ref, 120)
	h.Area = clip(h.Area, 200)
	h.Description = clip(h.Description, MaxTextLen)
	h.AssessedBy = clip(h.AssessedBy, 200)
	h.Controls = clip(h.Controls, MaxTextLen)
	h.ControlsNAReason = clip(h.ControlsNAReason, MaxTextLen)
	h.Note = clip(h.Note, MaxTextLen)
	if h.Area == "" {
		return fmt.Errorf("a hazard needs the area or process it is in")
	}
	if h.Description == "" {
		return fmt.Errorf("a hazard needs saying what the hazard is")
	}
	for name, n := range map[string]int{"likelihood": h.Likelihood, "severity": h.Severity} {
		if n < 0 || n > MaxScale {
			return fmt.Errorf("%s %d is outside the 1 to %d scale (use 0 for not recorded)", name, n, MaxScale)
		}
	}
	if !h.AssessedOn.Zero() && (h.Likelihood == 0 || h.Severity == 0) {
		return fmt.Errorf("hazard %s: an assessment dated %s with no likelihood or severity recorded is not an assessment — record both, or clear the assessment date", refOr(h.Ref), h.AssessedOn)
	}
	if (h.Likelihood > 0 || h.Severity > 0) && h.AssessedOn.Zero() {
		return fmt.Errorf("hazard %s: a likelihood or severity with no assessment date cannot be placed in time — record the day it was assessed", refOr(h.Ref))
	}
	if h.ControlsNotApplicable && strings.TrimSpace(h.ControlsNAReason) == "" {
		return fmt.Errorf("hazard %s: recording that no control is needed takes a reason", refOr(h.Ref))
	}
	if h.ControlsNotApplicable && h.Controls != "" {
		return fmt.Errorf("hazard %s: it cannot both have controls in place and need none", refOr(h.Ref))
	}
	if !h.ClosedOn.Zero() && !h.AssessedOn.Zero() && h.ClosedOn.Before(h.AssessedOn) {
		return fmt.Errorf("hazard %s: closed on %s, before it was assessed on %s", refOr(h.Ref), h.ClosedOn, h.AssessedOn)
	}
	return nil
}

// Assessed reports whether this hazard carries an assessment.
func (h Hazard) Assessed() bool { return !h.AssessedOn.Zero() && h.Likelihood > 0 && h.Severity > 0 }

// Score is likelihood times severity, and -1 when there is no assessment to
// score. A caller that prints -1 as a number has a bug; the callers here print
// the sentence from HazardView instead.
func (h Hazard) Score() int {
	if !h.Assessed() {
		return -1
	}
	return h.Likelihood * h.Severity
}

// ClearArea records that an area was assessed and nothing was found. It is a
// positive claim with a date and a person against it, and it is the only way a
// "nothing found" ever appears in this tool.
type ClearArea struct {
	Area       string `json:"area"`
	AssessedOn Date   `json:"assessedOn"`
	AssessedBy string `json:"assessedBy"`
	Method     string `json:"method"`
	Note       string `json:"note"`
}

// Validate checks a clear-area claim.
func (c *ClearArea) Validate() error {
	c.Area = clip(c.Area, 200)
	c.AssessedBy = clip(c.AssessedBy, 200)
	c.Method = clip(c.Method, MaxTextLen)
	c.Note = clip(c.Note, MaxTextLen)
	switch {
	case c.Area == "":
		return fmt.Errorf("which area was assessed?")
	case c.AssessedOn.Zero():
		return fmt.Errorf("area %q: a finding of nothing-found needs the day it was made — otherwise it is not a finding, it is an absence of one", c.Area)
	case c.AssessedBy == "":
		return fmt.Errorf("area %q: a finding of nothing-found needs the name of whoever made it", c.Area)
	}
	return nil
}

// HazardView is one hazard as the register shows it.
type HazardView struct {
	Hazard
	Presence Presence `json:"presence"`
	// Score is the risk score, or -1 where there is no assessment.
	Score int `json:"score"`
	// ReviewDue is worked out from the assessment date and the review interval
	// the operator recorded. Zero where either is missing.
	ReviewDue Date `json:"reviewDue"`
	// Overdue is how many days past the review date, 0 when not overdue.
	Overdue int    `json:"overdue"`
	Says    string `json:"says"`
	Basis   Basis  `json:"basis"`
}

// ViewHazard works out where one hazard stands on a day.
func ViewHazard(h Hazard, asOf Date, params Params) HazardView {
	months := params.Int(KeyRiskReviewMonths)
	view := HazardView{Hazard: h, Score: h.Score()}
	view.Basis = params.BasisFor(KeyRiskReviewMonths)

	switch {
	case h.ControlsNotApplicable && !h.Assessed():
		view.Presence = NotApplicable
		view.Says = "recorded as needing no control, and carrying no assessment: " + h.ControlsNAReason
	case !h.Assessed():
		view.Presence = NotRecorded
		view.Says = "written down, NOT ASSESSED. No likelihood, no severity, no date. This row records that somebody noticed a hazard, and nothing more."
	default:
		view.Presence = Recorded
		view.Says = fmt.Sprintf("assessed %s by %s: likelihood %d x severity %d = %d on your own scale",
			h.AssessedOn, personOr(h.AssessedBy), h.Likelihood, h.Severity, view.Score)
		if months > 0 {
			view.ReviewDue = AddMonths(h.AssessedOn, months)
			if view.ReviewDue.Before(asOf) {
				view.Overdue = DaysBetween(view.ReviewDue, asOf)
				view.Says += fmt.Sprintf(". Review was due %s, %s ago.", view.ReviewDue, Days(view.Overdue))
			} else {
				view.Says += fmt.Sprintf(". Next review %s, in %s.", view.ReviewDue, Days(DaysBetween(asOf, view.ReviewDue)))
			}
		} else {
			view.Says += ". How often the assessment is reviewed is not recorded, so no review date has been worked out — this tool is not telling you the review is not due."
		}
	}
	if !h.ClosedOn.Zero() {
		view.Says += fmt.Sprintf(" Closed %s.", h.ClosedOn)
	}
	return view
}

func personOr(name string) string {
	if strings.TrimSpace(name) == "" {
		return "somebody whose name was not recorded"
	}
	return name
}

// HazardBoard is the whole register rolled up, with "not assessed" as its own
// visible category.
type HazardBoard struct {
	AsOf  Date         `json:"asOf"`
	Rows  []HazardView `json:"rows"`
	Clear []ClearArea  `json:"clear"`
	Tally Tally        `json:"tally"`
	// OverdueReviews counts assessed hazards past their review date.
	OverdueReviews int `json:"overdueReviews"`
	// LastAssessment is the most recent assessment date anywhere on the
	// register. Zero when there is none at all.
	LastAssessment Date `json:"lastAssessment"`
	// HiredSinceAssessment lists workers who started after the last assessment
	// on the register — people the assessment on file never looked at.
	HiredSinceAssessment []string `json:"hiredSinceAssessment"`
	// AreasWithoutAssessment lists areas named by a worker or a hazard that
	// carry neither an assessment nor a nothing-found finding.
	AreasWithoutAssessment []string `json:"areasWithoutAssessment"`
	Headline               string   `json:"headline"`
	Says                   string   `json:"says"`
	Basis                  Basis    `json:"basis"`
}

// BuildHazardBoard rolls the register up for a day.
func BuildHazardBoard(hazards []Hazard, clear []ClearArea, workers []Worker, asOf Date, params Params) HazardBoard {
	board := HazardBoard{
		AsOf:                   asOf,
		Rows:                   []HazardView{},
		Clear:                  clear,
		HiredSinceAssessment:   []string{},
		AreasWithoutAssessment: []string{},
	}
	if board.Clear == nil {
		board.Clear = []ClearArea{}
	}
	board.Basis = params.BasisFor(KeyRiskReviewMonths)

	assessedAreas := map[string]bool{}
	namedAreas := map[string]bool{}
	for _, h := range hazards {
		view := ViewHazard(h, asOf, params)
		board.Rows = append(board.Rows, view)
		board.Tally.Count(view.Presence)
		if view.Overdue > 0 {
			board.OverdueReviews++
		}
		if h.Assessed() && (board.LastAssessment.Zero() || h.AssessedOn.After(board.LastAssessment)) {
			board.LastAssessment = h.AssessedOn
		}
		key := strings.ToLower(h.Area)
		namedAreas[key] = true
		if h.Assessed() {
			assessedAreas[key] = true
		}
	}
	for _, c := range board.Clear {
		key := strings.ToLower(c.Area)
		namedAreas[key] = true
		assessedAreas[key] = true
		if board.LastAssessment.Zero() || c.AssessedOn.After(board.LastAssessment) {
			board.LastAssessment = c.AssessedOn
		}
	}
	for _, w := range workers {
		if strings.TrimSpace(w.Area) != "" && w.ActiveOn(asOf) {
			namedAreas[strings.ToLower(w.Area)] = true
		}
	}
	for area := range namedAreas {
		if !assessedAreas[area] {
			board.AreasWithoutAssessment = append(board.AreasWithoutAssessment, area)
		}
	}
	sort.Strings(board.AreasWithoutAssessment)

	// Workers hired since the last assessment: people the assessment on file
	// never saw, which is the quiet way a good register goes stale.
	if !board.LastAssessment.Zero() {
		for _, w := range workers {
			if w.ActiveOn(asOf) && !w.HiredOn.Zero() && w.HiredOn.After(board.LastAssessment) {
				board.HiredSinceAssessment = append(board.HiredSinceAssessment, w.Code)
			}
		}
		sort.Strings(board.HiredSinceAssessment)
	}

	sort.SliceStable(board.Rows, func(i, j int) bool {
		// Unassessed first — they are the gap, and a gap outranks a score.
		if board.Rows[i].Presence != board.Rows[j].Presence {
			return board.Rows[i].Presence == NotRecorded
		}
		return board.Rows[i].Score > board.Rows[j].Score
	})

	switch {
	case len(hazards) == 0 && len(board.Clear) == 0:
		board.Headline = "NO RISK ASSESSMENT RECORDED"
		board.Says = "The hazard and risk register is empty. This tool holds no assessment for this workplace. THAT IS NOT A FINDING THAT THERE ARE NO RISKS — it is the absence of an assessment. " +
			ActName + " and " + DOName + " require a periodic hazard identification and risk assessment; an empty register is what an inspector would see as none."
	case board.Tally.Recorded == 0:
		board.Headline = "HAZARDS WRITTEN DOWN, NONE ASSESSED"
		board.Says = fmt.Sprintf("%d hazard(s) are on the register and not one of them carries an assessment. Writing a hazard down is not assessing it.", board.Tally.Total())
	default:
		board.Headline = fmt.Sprintf("%d assessed, %d not assessed, %d recorded as not applicable", board.Tally.Recorded, board.Tally.NotRecorded, board.Tally.NotApplicable)
		board.Says = board.Tally.Says("hazards")
	}
	if len(board.HiredSinceAssessment) > 0 {
		board.Says += fmt.Sprintf(" %d worker(s) started after the last assessment on the register (%s) and were not in the workplace it looked at: %s.",
			len(board.HiredSinceAssessment), board.LastAssessment, strings.Join(board.HiredSinceAssessment, ", "))
	}
	if len(board.AreasWithoutAssessment) > 0 {
		board.Says += fmt.Sprintf(" %d area(s) named somewhere in this tool carry neither an assessment nor a recorded nothing-found finding: %s.",
			len(board.AreasWithoutAssessment), strings.Join(board.AreasWithoutAssessment, ", "))
	}
	return board
}
