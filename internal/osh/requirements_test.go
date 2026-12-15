package osh

import (
	"strings"
	"testing"
)

// shopWith builds a register with n workers all hired well before the test
// date, and the roles asked for.
func shopWith(n, officers, firstAiders, committee int) []Worker {
	workers := make([]Worker, 0, n)
	for i := 0; i < n; i++ {
		w := Worker{Code: codeOf(i), HiredOn: MustParseDate("2024-01-01")}
		if i < officers {
			w.SafetyOfficer = true
		}
		if i < firstAiders {
			w.FirstAider = true
		}
		if i < committee {
			w.CommitteeSeat = "member"
		}
		workers = append(workers, w)
	}
	return workers
}

func codeOf(i int) string {
	return string(rune('A'+i/26)) + string(rune('A'+i%26))
}

// tableOf builds a confirmed requirement table from test rows. These numbers
// are a test's inputs; none of them is a figure from the standards.
func tableOf(t *testing.T, bands []Band) Params {
	t.Helper()
	params := NewParams()
	if err := params.SetTable(bands, "test input, not a figure from the standards", true, "test", MustParseDate("2026-01-01")); err != nil {
		t.Fatalf("SetTable: %v", err)
	}
	for _, key := range []string{KeyOfficerTrainingHours, KeyWorkerTrainingHours} {
		if err := params.Set(key, 8, "", "test input, not a figure from the standards", true, "test", MustParseDate("2026-01-01")); err != nil {
			t.Fatalf("Set(%s): %v", key, err)
		}
	}
	return params
}

func TestNoRiskClassificationStopsTheToolSayingAnything(t *testing.T) {
	params := tableOf(t, []Band{{MinWorkers: 1, MaxWorkers: 20, SafetyOfficers: 1, TrainingTier: "worker orientation"}})
	set := Requirements(shopWith(5, 0, 0, 0), "", MustParseDate("2026-03-01"), params)

	if set.Known {
		t.Fatal("with no classification recorded the tool knows nothing")
	}
	if !strings.Contains(set.Headline, "RISK CLASSIFICATION NOT RECORDED") {
		t.Errorf("got %q", set.Headline)
	}
	if !set.Draft() {
		t.Error("an unanswerable set is DRAFT")
	}
	if len(set.Shortfalls) != 0 {
		t.Error("nothing can be compared against a row that was never picked")
	}
	if !strings.Contains(strings.Join(set.Why, " "), "does not reproduce that list") {
		t.Errorf("the tool must say it holds no classification list, got %v", set.Why)
	}
}

func TestEmptyRequirementTableNeverReadsAsNothingRequired(t *testing.T) {
	set := Requirements(shopWith(12, 0, 0, 0), "low", MustParseDate("2026-03-01"), NewParams())

	if set.Known {
		t.Fatal("an empty table tells the tool nothing")
	}
	if !strings.Contains(set.Headline, "NO REQUIREMENT TABLE RECORDED") {
		t.Errorf("got %q", set.Headline)
	}
	if !strings.Contains(set.Headline, "THIS TOOL BEING EMPTY, NOT YOU BEING COMPLIANT") {
		t.Errorf("the headline must deny the reassuring reading, got %q", set.Headline)
	}
	if !set.Draft() {
		t.Error("DRAFT")
	}
}

func TestNoRowCoveringTheCountIsReportedLoudly(t *testing.T) {
	params := tableOf(t, []Band{{MinWorkers: 1, MaxWorkers: 9, RiskClass: "low", SafetyOfficers: 1}})
	set := Requirements(shopWith(40, 0, 0, 0), "low", MustParseDate("2026-03-01"), params)

	if set.Known {
		t.Fatal("no row covers 40 workers")
	}
	if !strings.Contains(set.Headline, "NO ROW IN YOUR REQUIREMENT TABLE COVERS") {
		t.Errorf("got %q", set.Headline)
	}
	if !strings.Contains(set.Headline, "not an absence of requirements") {
		t.Errorf("a gap in the table must not read as a clean bill, got %q", set.Headline)
	}
}

func TestWorkerCountCrossingAThresholdChangesTheSetAndSaysWhy(t *testing.T) {
	// Two rows the operator typed in. Nine workers falls in the first, ten in
	// the second.
	params := tableOf(t, []Band{
		{MinWorkers: 1, MaxWorkers: 9, RiskClass: "medium", SafetyOfficers: 1, FirstAiders: 1, CommitteeMembers: 0, TrainingTier: "worker orientation"},
		{MinWorkers: 10, MaxWorkers: 50, RiskClass: "medium", SafetyOfficers: 2, FirstAiders: 2, CommitteeMembers: 4, TrainingTier: "worker orientation, safety officer"},
	})
	asOf := MustParseDate("2026-03-01")

	below := Requirements(shopWith(9, 1, 1, 0), "medium", asOf, params)
	above := Requirements(shopWith(10, 1, 1, 0), "medium", asOf, params)

	if !below.Known || !above.Known {
		t.Fatal("both counts fall inside the table")
	}
	if below.Matched.MinWorkers != 1 || above.Matched.MinWorkers != 10 {
		t.Fatalf("rows matched: %d and %d", below.Matched.MinWorkers, above.Matched.MinWorkers)
	}

	// At nine, one officer and one first-aider meets the row.
	for _, item := range below.Shortfalls {
		if item.Short != 0 {
			t.Errorf("at 9 workers nothing should be short, got %+v", item)
		}
	}
	// At ten, the requirement set has changed and the shop is short.
	short := map[string]int{}
	for _, item := range above.Shortfalls {
		short[item.What] = item.Short
	}
	if short["safety officers"] != 1 || short["first-aiders"] != 1 || short["OSH committee members"] != 4 {
		t.Fatalf("at 10 workers the set must change, got %+v", short)
	}
	if len(above.Tiers) != 2 {
		t.Errorf("the upper row names two tiers, got %v", above.Tiers)
	}

	// And the explanation names the boundary that did it.
	why := strings.Join(below.Why, " ")
	if !strings.Contains(why, "next row up in your table starts at 10") {
		t.Errorf("the set must warn about the threshold it is sitting under, got %q", why)
	}
	if !strings.Contains(why, "inside the current row's ceiling of 9") {
		t.Errorf("got %q", why)
	}
}

func TestCrossingExplainsWhatChangesBetweenTwoCounts(t *testing.T) {
	params := tableOf(t, []Band{
		{MinWorkers: 1, MaxWorkers: 9, RiskClass: "high", SafetyOfficers: 1, TrainingTier: "a"},
		{MinWorkers: 10, MaxWorkers: 50, RiskClass: "high", SafetyOfficers: 2, CommitteeMembers: 4, TrainingTier: "b"},
	})

	note := Crossing(8, 12, "high", params)
	if !note.Changes {
		t.Fatal("8 to 12 crosses the boundary")
	}
	if !strings.Contains(note.Says, "crosses a threshold in your own table") {
		t.Errorf("got %q", note.Says)
	}
	detail := strings.Join(note.Detail, "; ")
	if !strings.Contains(detail, "safety officers: 1 becomes 2") || !strings.Contains(detail, "committee members: 0 becomes 4") {
		t.Errorf("the change must be itemised, got %q", detail)
	}
	if !strings.Contains(detail, `training tier: "a" becomes "b"`) {
		t.Errorf("got %q", detail)
	}

	same := Crossing(3, 7, "high", params)
	if same.Changes {
		t.Error("3 and 7 are in the same row")
	}
	if !strings.Contains(same.Says, "nothing changes") {
		t.Errorf("got %q", same.Says)
	}
}

func TestCrossingWithNoTableSaysSoRatherThanNothingChanges(t *testing.T) {
	note := Crossing(5, 500, "low", NewParams())
	if note.Changes {
		t.Error("an empty table cannot show a change")
	}
	if !strings.Contains(note.Says, "not a finding that the counts do not matter") {
		t.Errorf("got %q", note.Says)
	}
	if !note.Basis.Draft {
		t.Error("DRAFT")
	}
	if !strings.Contains(Crossing(5, 500, "", NewParams()).Says, "Risk classification not recorded") {
		t.Error("a missing classification must be reported too")
	}
}

func TestUnconfirmedTableDraftsTheRequirementSet(t *testing.T) {
	params := NewParams()
	// Recorded but NOT confirmed.
	if err := params.SetTable([]Band{{MinWorkers: 1, MaxWorkers: 20, RiskClass: "low", SafetyOfficers: 1, TrainingTier: "t"}},
		"typed from a forum post", false, "", MustParseDate("2026-01-01")); err != nil {
		t.Fatal(err)
	}
	set := Requirements(shopWith(5, 1, 0, 0), "low", MustParseDate("2026-03-01"), params)

	if !set.Known {
		t.Fatal("a row was matched")
	}
	if !set.Draft() {
		t.Fatal("a set resting on an unconfirmed table is DRAFT")
	}
	if !strings.HasPrefix(set.Headline, "DRAFT") {
		t.Errorf("the headline must carry the stamp, got %q", set.Headline)
	}
	if !strings.Contains(set.Headline, "not a requirement list anyone should act on") {
		t.Errorf("got %q", set.Headline)
	}
}

func TestABlankFigureOnARowIsNotAFindingOfNoneRequired(t *testing.T) {
	params := tableOf(t, []Band{{MinWorkers: 1, MaxWorkers: 20, RiskClass: "low", SafetyOfficers: 1, FirstAiders: 0, TrainingTier: "t"}})
	set := Requirements(shopWith(5, 1, 0, 0), "low", MustParseDate("2026-03-01"), params)

	for _, item := range set.Shortfalls {
		if item.What != "first-aiders" {
			continue
		}
		if !strings.Contains(item.Says, "not a finding that none is required") {
			t.Errorf("a blank in the operator's own table must be labelled as a blank, got %q", item.Says)
		}
	}
}

func TestWorkersWithNoStartDateAreNotCountedAndAreNamed(t *testing.T) {
	workers := []Worker{
		{Code: "W1", HiredOn: MustParseDate("2024-01-01")},
		{Code: "W2"}, // no start date
	}
	head := CountOn(workers, MustParseDate("2026-03-01"))
	if head.Active != 1 {
		t.Fatalf("Active = %d, want 1", head.Active)
	}
	if len(head.Uncountable) != 1 || head.Uncountable[0] != "W2" {
		t.Fatalf("Uncountable = %v", head.Uncountable)
	}
	if !strings.Contains(head.Says(), "NOT in this count") || !strings.Contains(head.Says(), "may be short") {
		t.Errorf("a short headcount must say it is short, got %q", head.Says())
	}
}

func TestLeaversDropOutOfTheCountOnTheDayAfterTheyLeave(t *testing.T) {
	w := Worker{Code: "W1", HiredOn: MustParseDate("2024-01-01"), LeftOn: MustParseDate("2026-02-28")}
	if !w.ActiveOn(MustParseDate("2026-02-28")) {
		t.Error("a worker is employed on the day they leave")
	}
	if w.ActiveOn(MustParseDate("2026-03-01")) {
		t.Error("and not the day after")
	}
	if w.ActiveOn(MustParseDate("2023-12-31")) {
		t.Error("nor before they started")
	}
}
