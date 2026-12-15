package osh

import (
	"strings"
	"testing"
)

func TestEmptyHazardRegisterIsNoAssessmentNotNoRisks(t *testing.T) {
	board := BuildHazardBoard(nil, nil, nil, MustParseDate("2026-03-01"), NewParams())

	if board.Headline != "NO RISK ASSESSMENT RECORDED" {
		t.Fatalf("headline = %q", board.Headline)
	}
	if !strings.Contains(board.Says, "NOT A FINDING THAT THERE ARE NO RISKS") {
		t.Errorf("an empty register must deny the reassuring reading outright, got %q", board.Says)
	}
	if !strings.Contains(board.Says, "absence of an assessment") {
		t.Errorf("got %q", board.Says)
	}
	if board.Tally.Total() != 0 {
		t.Error("nothing was looked at")
	}
}

func TestAHazardWrittenDownIsNotAHazardAssessed(t *testing.T) {
	hazards := []Hazard{{Ref: "H1", Area: "press shop", Description: "unguarded flywheel"}}
	board := BuildHazardBoard(hazards, nil, nil, MustParseDate("2026-03-01"), NewParams())

	if board.Tally.NotRecorded != 1 || board.Tally.Recorded != 0 {
		t.Fatalf("tally = %+v; a hazard with no assessment belongs in the not-recorded bucket", board.Tally)
	}
	if board.Headline != "HAZARDS WRITTEN DOWN, NONE ASSESSED" {
		t.Fatalf("headline = %q", board.Headline)
	}
	if !strings.Contains(board.Says, "not one of them carries an assessment") {
		t.Errorf("got %q", board.Says)
	}
	if board.Rows[0].Score != -1 {
		t.Error("an unassessed hazard has no score")
	}
	if !strings.Contains(board.Rows[0].Says, "NOT ASSESSED") {
		t.Errorf("got %q", board.Rows[0].Says)
	}
}

func TestAnAssessmentNeedsBothScoresAndADate(t *testing.T) {
	cases := []struct {
		name string
		h    Hazard
	}{
		{"a date with no scores", Hazard{Area: "a", Description: "b", AssessedOn: MustParseDate("2026-01-01")}},
		{"scores with no date", Hazard{Area: "a", Description: "b", Likelihood: 3, Severity: 4}},
		{"a score off the scale", Hazard{Area: "a", Description: "b", AssessedOn: MustParseDate("2026-01-01"), Likelihood: 9, Severity: 4}},
		{"no area", Hazard{Description: "b"}},
		{"no description", Hazard{Area: "a"}},
		{"controls both present and not needed", Hazard{Area: "a", Description: "b", Controls: "guard fitted", ControlsNotApplicable: true, ControlsNAReason: "x"}},
		{"not-needed with no reason", Hazard{Area: "a", Description: "b", ControlsNotApplicable: true}},
		{"closed before assessed", Hazard{Area: "a", Description: "b", AssessedOn: MustParseDate("2026-02-01"), Likelihood: 1, Severity: 1, ClosedOn: MustParseDate("2026-01-01")}},
	}
	for _, c := range cases {
		h := c.h
		if err := h.Validate(); err == nil {
			t.Errorf("%s must be refused", c.name)
		}
	}
	ok := Hazard{Area: "a", Description: "b", AssessedOn: MustParseDate("2026-01-01"), AssessedBy: "me", Likelihood: 3, Severity: 4, Controls: "guard"}
	if err := ok.Validate(); err != nil {
		t.Fatalf("a complete hazard: %v", err)
	}
	if ok.Score() != 12 {
		t.Errorf("Score = %d, want 12", ok.Score())
	}
}

func TestReviewDateIsOnlyWorkedOutFromARecordedInterval(t *testing.T) {
	hazard := Hazard{Ref: "H1", Area: "a", Description: "b", AssessedOn: MustParseDate("2026-01-10"), AssessedBy: "me", Likelihood: 3, Severity: 4}

	// No interval recorded: no review date, and the row says it is not telling
	// the operator the review is not due.
	silent := ViewHazard(hazard, MustParseDate("2026-03-01"), NewParams())
	if !silent.ReviewDue.Zero() {
		t.Error("with no interval recorded there is no review date")
	}
	if !strings.Contains(silent.Says, "not telling you the review is not due") {
		t.Errorf("got %q", silent.Says)
	}

	params := confirmedParams(t, map[string]int{KeyRiskReviewMonths: 12}, nil)
	ahead := ViewHazard(hazard, MustParseDate("2026-03-01"), params)
	if ahead.ReviewDue.String() != "2027-01-10" {
		t.Fatalf("ReviewDue = %s", ahead.ReviewDue)
	}
	if ahead.Overdue != 0 {
		t.Error("not yet overdue")
	}

	behind := ViewHazard(hazard, MustParseDate("2027-02-01"), params)
	if behind.Overdue != 22 {
		t.Errorf("Overdue = %d, want 22", behind.Overdue)
	}
	if !strings.Contains(behind.Says, "22 days ago") {
		t.Errorf("got %q", behind.Says)
	}
}

func TestAWorkerHiredAfterTheLastAssessmentIsNamed(t *testing.T) {
	asOf := MustParseDate("2026-03-01")
	hazards := []Hazard{{Ref: "H1", Area: "press shop", Description: "flywheel",
		AssessedOn: MustParseDate("2025-06-01"), AssessedBy: "me", Likelihood: 3, Severity: 4}}
	workers := []Worker{
		{Code: "OLD", Area: "press shop", HiredOn: MustParseDate("2024-01-01")},
		{Code: "NEW", Area: "press shop", HiredOn: MustParseDate("2025-11-15")},
		{Code: "GONE", Area: "press shop", HiredOn: MustParseDate("2025-12-01"), LeftOn: MustParseDate("2026-01-01")},
	}
	board := BuildHazardBoard(hazards, nil, workers, asOf, confirmedParams(t, map[string]int{KeyRiskReviewMonths: 12}, nil))

	if board.LastAssessment.String() != "2025-06-01" {
		t.Fatalf("LastAssessment = %s", board.LastAssessment)
	}
	if len(board.HiredSinceAssessment) != 1 || board.HiredSinceAssessment[0] != "NEW" {
		t.Fatalf("HiredSinceAssessment = %v; only the worker still employed who started after the assessment", board.HiredSinceAssessment)
	}
	if !strings.Contains(board.Says, "started after the last assessment") {
		t.Errorf("the roll-up must surface it, got %q", board.Says)
	}
}

func TestAreasWithNeitherAnAssessmentNorAFindingAreNamed(t *testing.T) {
	asOf := MustParseDate("2026-03-01")
	hazards := []Hazard{{Ref: "H1", Area: "press shop", Description: "flywheel",
		AssessedOn: MustParseDate("2026-01-01"), AssessedBy: "me", Likelihood: 2, Severity: 2}}
	workers := []Worker{{Code: "W1", Area: "paint booth", HiredOn: MustParseDate("2024-01-01")}}

	board := BuildHazardBoard(hazards, nil, workers, asOf, NewParams())
	if len(board.AreasWithoutAssessment) != 1 || board.AreasWithoutAssessment[0] != "paint booth" {
		t.Fatalf("AreasWithoutAssessment = %v; an area workers are in but nothing covers must surface", board.AreasWithoutAssessment)
	}
	if !strings.Contains(board.Says, "neither an assessment nor a recorded nothing-found finding") {
		t.Errorf("got %q", board.Says)
	}
}

func TestNothingFoundIsAPositiveFindingWithADateAndAName(t *testing.T) {
	cases := []struct {
		name string
		c    ClearArea
	}{
		{"no area", ClearArea{AssessedOn: MustParseDate("2026-01-01"), AssessedBy: "me"}},
		{"no date", ClearArea{Area: "store", AssessedBy: "me"}},
		{"nobody's name", ClearArea{Area: "store", AssessedOn: MustParseDate("2026-01-01")}},
	}
	for _, c := range cases {
		clear := c.c
		if err := clear.Validate(); err == nil {
			t.Errorf("%s must be refused — a finding of nothing-found is a claim somebody made", c.name)
		}
	}

	good := ClearArea{Area: "store", AssessedOn: MustParseDate("2026-01-10"), AssessedBy: "R. Cruz", Method: "walked it with the committee"}
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	board := BuildHazardBoard(nil, []ClearArea{good}, nil, MustParseDate("2026-03-01"), NewParams())
	if board.Headline == "NO RISK ASSESSMENT RECORDED" {
		t.Error("a recorded nothing-found finding is an assessment on record")
	}
	if len(board.AreasWithoutAssessment) != 0 {
		t.Errorf("the area is covered, got %v", board.AreasWithoutAssessment)
	}
	if board.LastAssessment.String() != "2026-01-10" {
		t.Errorf("a nothing-found finding counts as the last assessment, got %s", board.LastAssessment)
	}
}

func TestUnassessedHazardsSortAboveScoredOnes(t *testing.T) {
	hazards := []Hazard{
		{Ref: "SCORED", Area: "a", Description: "x", AssessedOn: MustParseDate("2026-01-01"), AssessedBy: "me", Likelihood: 5, Severity: 5},
		{Ref: "GAP", Area: "b", Description: "y"},
	}
	board := BuildHazardBoard(hazards, nil, nil, MustParseDate("2026-03-01"), NewParams())
	if board.Rows[0].Ref != "GAP" {
		t.Errorf("a gap outranks the worst score, got %q first", board.Rows[0].Ref)
	}
}

func TestControlsRecordedAsNotNeededAreNotApplicableNotMissing(t *testing.T) {
	hazard := Hazard{Ref: "H1", Area: "office", Description: "paper cuts",
		ControlsNotApplicable: true, ControlsNAReason: "assessed as trivial by the committee; no control proposed"}
	view := ViewHazard(hazard, MustParseDate("2026-03-01"), NewParams())
	if view.Presence != NotApplicable {
		t.Fatalf("presence = %s", view.Presence)
	}
	if !strings.Contains(view.Says, "recorded as needing no control") {
		t.Errorf("got %q", view.Says)
	}
}
