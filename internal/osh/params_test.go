package osh

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestEveryStatutoryFigureShipsUnsetAndUnconfirmed(t *testing.T) {
	params := NewParams()
	for _, item := range params.Items {
		if !item.Statutory {
			continue
		}
		if item.Recorded() {
			t.Errorf("%s ships with a figure in it (%s); this tool must not state a number from the standards", item.Key, item.Shown())
		}
		if item.Confirmed {
			t.Errorf("%s ships confirmed", item.Key)
		}
		if !item.Blocks() {
			t.Errorf("%s does not block while unset; an answer derived from it would not be stamped DRAFT", item.Key)
		}
	}
	if len(params.Table.Bands) != 0 {
		t.Errorf("the requirement table ships with %d rows; it must ship empty", len(params.Table.Bands))
	}
	if !params.Table.Blocks() {
		t.Error("an empty requirement table must block")
	}
}

func TestTheOnlyPreSetFigureIsThisToolsOwnAndDoesNotBlock(t *testing.T) {
	params := NewParams()
	lead, ok := params.Find(KeyAlertLeadDays)
	if !ok {
		t.Fatal("the alert lead is missing")
	}
	if lead.Statutory {
		t.Error("the alert lead is this tool's own convention and must not be marked statutory")
	}
	if !lead.Recorded() {
		t.Error("the alert lead ships with a usable value")
	}
	if lead.Blocks() {
		t.Error("this tool's own setting must never stamp anything DRAFT")
	}
	if !strings.Contains(lead.Says(), "this tool's own setting") {
		t.Errorf("the sentence must say whose figure it is, got %q", lead.Says())
	}
}

func TestConfirmingNeedsAFigureAndASource(t *testing.T) {
	params := NewParams()
	today := MustParseDate("2026-03-01")

	if err := params.Set(KeyWAIRWindowDays, 0, "", "somewhere", true, "me", today); err == nil {
		t.Error("a figure that has not been recorded cannot be confirmed")
	}
	if err := params.Set(KeyWAIRWindowDays, 30, "", "", true, "me", today); err == nil {
		t.Error("confirming without saying where the figure was read must be refused")
	}
	if err := params.Set(KeyWAIRWindowDays, 30, "", "DO 252-25, my printed copy", true, "me", today); err != nil {
		t.Fatalf("a recorded figure with a source should confirm: %v", err)
	}
	item, _ := params.Find(KeyWAIRWindowDays)
	if !item.Confirmed || item.ConfirmedOn != today || item.ConfirmedBy != "me" {
		t.Fatalf("confirmation not recorded: %+v", item)
	}
	if item.Blocks() {
		t.Error("a confirmed figure must stop blocking")
	}
	if !strings.Contains(item.Says(), "confirmed") {
		t.Errorf("got %q", item.Says())
	}

	// Un-confirming clears the audit fields rather than leaving a stale date.
	if err := params.Set(KeyWAIRWindowDays, 30, "", "DO 252-25, my printed copy", false, "me", today); err != nil {
		t.Fatal(err)
	}
	item, _ = params.Find(KeyWAIRWindowDays)
	if !item.ConfirmedOn.Zero() || item.ConfirmedBy != "" {
		t.Errorf("un-confirming must clear the audit fields, got %+v", item)
	}
}

func TestChoiceParameterRefusesAnUnknownOption(t *testing.T) {
	params := NewParams()
	today := MustParseDate("2026-03-01")
	if err := params.Set(KeyWAIRCountFrom, 0, "whenever we get round to it", "x", false, "", today); err == nil {
		t.Error("an option outside the list must be refused — a select that submits its own label is a real bug class")
	}
	if err := params.Set(KeyWAIRCountFrom, 0, WAIRFromMonthEnd, "DO 252-25, my copy", true, "me", today); err != nil {
		t.Fatal(err)
	}
	if params.Str(KeyWAIRCountFrom) != WAIRFromMonthEnd {
		t.Errorf("got %q", params.Str(KeyWAIRCountFrom))
	}
}

func TestParameterRangeIsCapped(t *testing.T) {
	params := NewParams()
	today := MustParseDate("2026-03-01")
	if err := params.Set(KeyWAIRWindowDays, 999999, "", "x", false, "", today); err == nil {
		t.Error("a mistyped figure must be refused")
	}
	if err := params.Set(KeyAnnualReportMonth, 13, "", "x", false, "", today); err == nil {
		t.Error("13 is not a month")
	}
	if err := params.Set(KeyAnnualReportDay, 32, "", "x", false, "", today); err == nil {
		t.Error("32 is not a day of the month")
	}
	if err := params.Set("not.a.key", 1, "", "x", false, "", today); err == nil {
		t.Error("an unknown key must be refused, not silently ignored")
	}
}

func TestOverlappingBandsAreRefused(t *testing.T) {
	params := NewParams()
	today := MustParseDate("2026-03-01")
	bands := []Band{
		{MinWorkers: 1, MaxWorkers: 20, RiskClass: "low", SafetyOfficers: 1},
		{MinWorkers: 10, MaxWorkers: 50, RiskClass: "low", SafetyOfficers: 2},
	}
	if err := params.SetTable(bands, "my copy", false, "", today); err == nil {
		t.Fatal("two rows covering the same count must be refused — otherwise the requirement set depends on row order")
	}

	// Two open-ended rows at the same class also overlap.
	open := []Band{
		{MinWorkers: 1, RiskClass: "low", SafetyOfficers: 1},
		{MinWorkers: 50, RiskClass: "low", SafetyOfficers: 2},
	}
	if err := params.SetTable(open, "my copy", false, "", today); err == nil {
		t.Fatal("a row with no ceiling swallows every row above it")
	}

	// The same ranges at different classifications are fine.
	split := []Band{
		{MinWorkers: 1, MaxWorkers: 20, RiskClass: "low", SafetyOfficers: 1},
		{MinWorkers: 1, MaxWorkers: 20, RiskClass: "high", SafetyOfficers: 2},
	}
	if err := params.SetTable(split, "my copy", false, "", today); err != nil {
		t.Fatalf("the same range at two classifications is not an overlap: %v", err)
	}
}

func TestBandValidation(t *testing.T) {
	params := NewParams()
	today := MustParseDate("2026-03-01")
	cases := []struct {
		name  string
		bands []Band
	}{
		{"a range starting below one", []Band{{MinWorkers: 0, MaxWorkers: 9}}},
		{"a range ending before it starts", []Band{{MinWorkers: 10, MaxWorkers: 5}}},
		{"an unknown classification", []Band{{MinWorkers: 1, RiskClass: "extreme"}}},
	}
	for _, c := range cases {
		if err := params.SetTable(c.bands, "x", false, "", today); err == nil {
			t.Errorf("%s must be refused", c.name)
		}
	}
	if err := params.SetTable([]Band{}, "x", true, "me", today); err == nil {
		t.Error("an empty table cannot be confirmed")
	}
	if err := params.SetTable([]Band{{MinWorkers: 1, SafetyOfficers: 1}}, "", true, "me", today); err == nil {
		t.Error("the table cannot be confirmed without a source")
	}
}

func TestBandsAreSortedSoTheLookupIsStable(t *testing.T) {
	params := NewParams()
	today := MustParseDate("2026-03-01")
	err := params.SetTable([]Band{
		{MinWorkers: 21, MaxWorkers: 50, RiskClass: "low", SafetyOfficers: 2},
		{MinWorkers: 1, MaxWorkers: 20, RiskClass: "low", SafetyOfficers: 1},
	}, "my copy", false, "", today)
	if err != nil {
		t.Fatal(err)
	}
	if params.Table.Bands[0].MinWorkers != 1 {
		t.Errorf("rows must come back in worker order, got %+v", params.Table.Bands)
	}
}

func TestBasisNamesEveryFigureAndDraftsOnAnyUnconfirmedOne(t *testing.T) {
	params := NewParams()
	today := MustParseDate("2026-03-01")
	if err := params.Set(KeyWAIRWindowDays, 30, "", "my copy", true, "me", today); err != nil {
		t.Fatal(err)
	}

	basis := params.BasisFor(KeyWAIRWindowDays, KeyWAIRCountFrom)
	if len(basis.Rests) != 2 {
		t.Fatalf("the basis must name every figure, got %v", basis.Rests)
	}
	if !basis.Draft {
		t.Error("one unconfirmed figure drafts the whole answer")
	}
	if len(basis.Missing) != 1 {
		t.Errorf("the unrecorded figure must be named, got %v", basis.Missing)
	}

	// Confirm the second and the draft stamp lifts.
	if err := params.Set(KeyWAIRCountFrom, 0, WAIRFromIncident, "my copy", true, "me", today); err != nil {
		t.Fatal(err)
	}
	if params.BasisFor(KeyWAIRWindowDays, KeyWAIRCountFrom).Draft {
		t.Error("with both confirmed the answer is no longer DRAFT")
	}
}

func TestBasisSurfacesAnUnknownKeyRatherThanNarrowingSilently(t *testing.T) {
	basis := NewParams().BasisFor("made.up.key")
	if !basis.Draft {
		t.Error("an unknown key is a bug and must not quietly produce a confident answer")
	}
	if !strings.Contains(strings.Join(basis.Rests, " "), "bug in the tool") {
		t.Errorf("got %v", basis.Rests)
	}
}

func TestNormaliseAddsMissingFiguresAndDropsUnknownOnes(t *testing.T) {
	params := Params{Items: []Param{
		{Key: KeyWAIRWindowDays, Value: 30, Source: "my copy", Confirmed: true, ConfirmedOn: MustParseDate("2026-01-01")},
		{Key: "retired.key", Value: 9},
	}}
	params.Normalise()

	if _, ok := params.Find("retired.key"); ok {
		t.Error("a key this build does not know must be dropped")
	}
	item, ok := params.Find(KeyWAIRWindowDays)
	if !ok || item.Value != 30 || !item.Confirmed {
		t.Fatalf("a recorded figure must survive, got %+v", item)
	}
	if item.Label == "" || item.Why == "" {
		t.Error("the label and the explanation come from the build, not the file")
	}
	if _, ok := params.Find(KeyCertValidityYears); !ok {
		t.Error("a figure this build knows but the file does not must be added back, unset")
	}
	if params.Table.Bands == nil {
		t.Error("a nil table must normalise to an empty one")
	}
}

func TestNormaliseUnconfirmsAFigureThatLostItsValue(t *testing.T) {
	params := Params{Items: []Param{{Key: KeyWAIRWindowDays, Value: 0, Confirmed: true, Source: "x"}}}
	params.Normalise()
	item, _ := params.Find(KeyWAIRWindowDays)
	if item.Confirmed {
		t.Error("a hand-edited file claiming a confirmed figure with no value must not be believed")
	}
}

func TestUnconfirmedListsMissingFiguresFirst(t *testing.T) {
	params := NewParams()
	today := MustParseDate("2026-03-01")
	// Record one without confirming: it is still blocking but less urgent than
	// one with no figure at all.
	if err := params.Set(KeyWAIRWindowDays, 30, "", "typed from a blog", false, "", today); err != nil {
		t.Fatal(err)
	}
	list := params.Unconfirmed()
	if len(list) == 0 {
		t.Fatal("every statutory figure is still blocking")
	}
	if list[0].Recorded() {
		t.Error("the figures nobody has recorded at all come first")
	}
}

func TestEmptyTableSaysWhatEmptyMeans(t *testing.T) {
	says := BandTable{Bands: []Band{}}.Says()
	if !strings.Contains(says, "not the same as nothing being required") {
		t.Errorf("got %q", says)
	}
}

func TestBandCoversRespectsClassAndCeiling(t *testing.T) {
	band := Band{MinWorkers: 10, MaxWorkers: 50, RiskClass: "high"}
	cases := []struct {
		workers int
		class   string
		want    bool
	}{
		{9, "high", false}, {10, "high", true}, {50, "high", true}, {51, "high", false}, {20, "low", false},
	}
	for _, c := range cases {
		if got := band.Covers(c.workers, c.class); got != c.want {
			t.Errorf("Covers(%d, %s) = %v, want %v", c.workers, c.class, got, c.want)
		}
	}
	open := Band{MinWorkers: 51}
	if !open.Covers(5000, "anything") {
		t.Error("a row with no ceiling covers everything above its floor, at any classification")
	}
}

func TestDerivedSentencesTravelInTheJSONAndSurviveALoad(t *testing.T) {
	// The interface must never compose "confirmed" or "NOT CONFIRMED" for
	// itself — there would then be a second copy of the rule in a language with
	// no tests over it. So the sentences go out with the figure, and the extra
	// keys must not break a load.
	params := NewParams()
	today := MustParseDate("2026-03-01")
	if err := params.Set(KeyWAIRWindowDays, 30, "", "my own copy", true, "me", today); err != nil {
		t.Fatal(err)
	}
	if err := params.SetTable([]Band{{MinWorkers: 1, SafetyOfficers: 1}}, "my own copy", true, "me", today); err != nil {
		t.Fatal(err)
	}

	raw, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"says"`, `"shown"`, `"recorded"`, `"blocks"`, "confirmed 2026-03-01 against my own copy"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("the JSON must carry %s, got %s", want, raw)
		}
	}

	var back Params
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("the derived keys must not break a load: %v", err)
	}
	back.Normalise()
	item, ok := back.Find(KeyWAIRWindowDays)
	if !ok || item.Value != 30 || !item.Confirmed {
		t.Fatalf("round trip gave %+v", item)
	}
	if len(back.Table.Bands) != 1 || !back.Table.Confirmed {
		t.Fatalf("the table did not round trip: %+v", back.Table)
	}
}

func TestHeadcountSentenceTravelsInTheJSON(t *testing.T) {
	head := CountOn([]Worker{{Code: "W1", HiredOn: MustParseDate("2024-01-01")}, {Code: "W2"}}, MustParseDate("2026-03-01"))
	raw, err := json.Marshal(head)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "NOT in this count") {
		t.Errorf("the warning must reach the interface, got %s", raw)
	}
}

func TestARefusedFigureLeavesNothingBehind(t *testing.T) {
	params, on := NewParams(), MustParseDate("2026-12-22")
	if err := params.Set(KeyWAIRWindowDays, 30, "", "DO 252-25, Annex B", true, "R. Cruz", on); err != nil {
		t.Fatal(err)
	}
	before, _ := params.Find(KeyWAIRWindowDays)
	if err := params.Set(KeyWAIRWindowDays, 7, "", "", true, "R. Cruz", on); err == nil {
		t.Fatal("a figure was confirmed with no source")
	}
	if after, _ := params.Find(KeyWAIRWindowDays); after.Value != before.Value || after.Source != before.Source {
		t.Errorf("the refused figure stayed: %d, %q", after.Value, after.Source)
	}
}
