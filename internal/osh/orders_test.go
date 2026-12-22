package osh

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestTheOrderInForceChangesOnSixteenMay2025(t *testing.T) {
	for day, want := range map[string]Order{"2025-05-15": OrderFormer, "2025-05-16": OrderCurrent, "": OrderCurrent} {
		parsed, err := ParseDate(day)
		if err != nil {
			t.Fatal(err)
		}
		if got := OrderOn(parsed); got != want {
			t.Errorf("on %q the order is %s, want %s", day, got, want)
		}
	}
}

func TestTheCitationSaysWhichOrderAFigureWasReadFrom(t *testing.T) {
	for source, want := range map[string]Order{
		"DO 198-18, page 9":                             OrderFormer,
		"Department Order No. 198, Series of 2018":      OrderFormer,
		"DO 252-25, page 4":                             OrderCurrent,
		"DO 198-18 p9; checked again against DO 252-25": OrderCurrent,
		"my printed copy, page 1984":                    "",
	} {
		if got := orderOf(source, ""); got != want {
			t.Errorf("%q reads as %q, want %q", source, got, want)
		}
	}
}

// oldRegister is a register as the version before 22 December 2026 saved it:
// confirmed figures, and no word anywhere about which order they came from.
func oldRegister(t *testing.T) *Register {
	t.Helper()
	reg := New()
	on := MustParseDate("2026-12-15")
	for _, set := range []struct {
		key    string
		value  int
		choice string
	}{{KeyWAIRWindowDays, 30, ""}, {KeyWAIRCountFrom, 0, WAIRFromMonthEnd}} {
		if err := reg.Params.Set(set.key, set.value, set.choice, "my printed copy, page 9", true, "R. Cruz", on); err != nil {
			t.Fatal(err)
		}
	}
	if err := reg.Params.Set(KeyCommitteeIntervalDay, 90, "", "DO 252-25, page 12", true, "R. Cruz", on); err != nil {
		t.Fatal(err)
	}
	if err := reg.Params.SetTable([]Band{{MinWorkers: 1, SafetyOfficers: 1}}, "DO 198-18", true, "R. Cruz", on); err != nil {
		t.Fatal(err)
	}
	if err := reg.SetEstablishment(Establishment{Name: "Shop", RiskClass: "medium", RiskSource: "my copy", RiskConfirmed: true}); err != nil {
		t.Fatal(err)
	}
	if err := reg.Program.Put(Section{Key: reg.Program.Sections[0].Key, Heading: "Policy", Content: "text", Sourced: true, Source: "my copy"}); err != nil {
		t.Fatal(err)
	}
	for i := range reg.Params.Items {
		reg.Params.Items[i].Order = ""
	}
	reg.Params.Table.Order, reg.Establishment.RiskOrder, reg.Program.Sections[0].Order = "", "", ""

	raw, err := json.Marshal(reg)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `rder":"DO`) {
		t.Fatalf("the old file names an order: %s", raw)
	}
	loaded := New()
	if err := json.Unmarshal(raw, loaded); err != nil {
		t.Fatal(err)
	}
	loaded.Normalise()
	return loaded
}

func TestAnOldRegisterIsListedForCheckingAndNotChanged(t *testing.T) {
	reg := oldRegister(t)
	kinds := map[string]int{}
	for _, item := range reg.Outdated() {
		kinds[item.Kind]++
	}
	// The committee figure already cites 252-25, so it is not asked about.
	if kinds[CheckFigure] != 2 || kinds[CheckTable] != 1 || kinds[CheckRisk] != 1 || kinds[CheckSection] != 1 {
		t.Fatalf("listed %v, want two figures, the table, the risk class and one section", reg.Outdated())
	}
	window, _ := reg.Params.Find(KeyWAIRWindowDays)
	if window.Value != 30 || !window.Confirmed || window.Source != "my printed copy, page 9" {
		t.Errorf("the saved figure changed: %+v", window)
	}
	if !window.Blocks() || !strings.Contains(window.Says(), "CHECK IT AGAIN") {
		t.Errorf("the figure does not say it needs checking: %s", window.Says())
	}
	if set := reg.RequirementSetOn(MustParseDate("2026-12-22")); !set.Draft() {
		t.Error("a requirement set from the replaced order is not DRAFT")
	}
	if doc := reg.Program.Render(MustParseDate("2026-12-22")); !strings.Contains(doc, "[CHECK AGAIN]") || !strings.Contains(doc, "Labor Advisory 03-26") {
		t.Error("the programme document does not mark the section, or leaves out the construction note")
	}

	if doc := reg.Program.Render(MustParseDate("2026-12-22")); strings.Count(doc, "CHECK IT AGAIN") != 2 {
		t.Error("the programme document does not mark both the risk class and the section")
	}

	// Saving the shop's name, or a figure under the same citation, is not
	// reading the new order.
	e := reg.Establishment
	e.Name = "New name"
	if err := reg.SetEstablishment(e); err != nil {
		t.Fatal(err)
	}
	if err := reg.Params.Set(KeyWAIRWindowDays, 30, "", window.Source, true, "R. Cruz", MustParseDate("2026-12-22")); err != nil {
		t.Fatal(err)
	}
	before := reg.Outdated()
	if len(before) != 5 {
		t.Fatalf("saving something else cleared a check: %v", before)
	}
	for _, item := range before {
		if err := reg.CheckAgain(item.Kind, item.Key, MustParseDate("2026-12-22")); err != nil {
			t.Fatal(err)
		}
	}
	if left := reg.Outdated(); len(left) != 0 {
		t.Errorf("still listed after checking: %v", left)
	}
	if doc := reg.Program.Render(MustParseDate("2026-12-22")); strings.Contains(doc, "CHECK IT AGAIN") {
		t.Error("the programme document still asks for a check that was done")
	}
	window, _ = reg.Params.Find(KeyWAIRWindowDays)
	if window.Value != 30 || !strings.HasPrefix(window.Source, "my printed copy, page 9; checked again") || window.Blocks() {
		t.Errorf("after checking: %+v", window)
	}
	if err := reg.CheckAgain(CheckFigure, KeyWAIRWindowDays, MustParseDate("2026-12-22")); err == nil {
		t.Error("a figure that is already checked was checked again")
	}
}

func TestAnAccidentKeepsTheWindowOfTheOrderInForceThatDay(t *testing.T) {
	reg := oldRegister(t)
	asOf := MustParseDate("2026-12-22")
	lastOld := Accident{Ref: "A1", OccurredOn: MustParseDate("2025-05-15")}
	firstNew := Accident{Ref: "A2", OccurredOn: MustParseDate("2025-05-16")}

	// Before anything is checked: same date for both, and only the accident
	// under the new order is DRAFT.
	if a := WAIRDeadline(lastOld, asOf, reg.Params); a.Due.String() != "2025-06-30" || a.Draft() {
		t.Errorf("15 May 2025: due %s, draft %t; want 2025-06-30, false", a.Due, a.Draft())
	}
	if a := WAIRDeadline(firstNew, asOf, reg.Params); a.Due.String() != "2025-06-30" || !a.Draft() || !strings.Contains(a.Says, "DO 252-25 replaced") {
		t.Errorf("16 May 2025: due %s, draft %t: %s", a.Due, a.Draft(), a.Says)
	}

	// A made-up shorter window, read from the new order.
	if err := reg.Params.Set(KeyWAIRWindowDays, 10, "", "DO 252-25, page 5", true, "R. Cruz", asOf); err != nil {
		t.Fatal(err)
	}
	if err := reg.CheckAgain(CheckFigure, KeyWAIRCountFrom, asOf); err != nil {
		t.Fatal(err)
	}
	reg.Normalise()
	if a := WAIRDeadline(lastOld, asOf, reg.Params); a.Due.String() != "2025-06-30" || a.Draft() {
		t.Errorf("15 May 2025 after the change: due %s, draft %t; want 2025-06-30, false", a.Due, a.Draft())
	}
	if a := WAIRDeadline(firstNew, asOf, reg.Params); a.Due.String() != "2025-06-10" || a.Draft() {
		t.Errorf("16 May 2025 after the change: due %s, draft %t; want 2025-06-10, false", a.Due, a.Draft())
	}

	// With only a DO 252-25 figure on record, an older accident is DRAFT.
	fresh := New()
	for _, err := range []error{
		fresh.Params.Set(KeyWAIRWindowDays, 10, "", "my copy", true, "me", asOf),
		fresh.Params.Set(KeyWAIRCountFrom, 0, WAIRFromMonthEnd, "my copy", true, "me", asOf),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if a := WAIRDeadline(lastOld, asOf, fresh.Params); !a.Draft() || !strings.Contains(a.Says, "not in force before") {
		t.Errorf("an old accident measured by the new order is not flagged: %s", a.Says)
	}
	if a := WAIRDeadline(firstNew, asOf, fresh.Params); a.Draft() {
		t.Errorf("a new figure on a new accident is DRAFT: %s", a.Says)
	}
}

func TestADeadlineNamesTheOrderItWasReadFrom(t *testing.T) {
	reg := oldRegister(t)
	asOf := MustParseDate("2026-12-22")
	for _, key := range []string{KeyWAIRWindowDays, KeyWAIRCountFrom} {
		if err := reg.CheckAgain(CheckFigure, key, asOf); err != nil {
			t.Fatal(err)
		}
	}
	for day, want := range map[string]string{"2025-05-15": "your own copy of DO 198-18", "2025-05-16": "your own copy of DO 252-25"} {
		if a := WAIRDeadline(Accident{Ref: "A1", OccurredOn: MustParseDate(day)}, asOf, reg.Params); !strings.Contains(a.Says, want) {
			t.Errorf("accident on %s does not say %q: %s", day, want, a.Says)
		}
	}
}

func TestAnAccidentSaysTheWrittenReportIsNotTheFirstDeadline(t *testing.T) {
	asOf, late := MustParseDate("2026-12-22"), "wants DOLE told of an accident within hours"
	for _, params := range []Params{NewParams(), oldRegister(t).Params} {
		for _, c := range []struct {
			category, on, reported string
			want                   bool
		}{
			{"fatality", "2026-12-20", "", true},
			{"injury", "2025-05-16", "", true},
			{"injury", "2025-05-15", "", false},
			{"fatality", "2026-12-20", "2026-12-21", false},
			{"near miss", "2026-12-20", "", false},
			{"illness", "2026-12-20", "", false},
		} {
			reported, err := ParseDate(c.reported)
			if err != nil {
				t.Fatal(err)
			}
			a := WAIRDeadline(Accident{Ref: "A1", Category: c.category, OccurredOn: MustParseDate(c.on), ReportedOn: reported}, asOf, params)
			if got := strings.Contains(a.Says, late); got != c.want {
				t.Errorf("%s on %s, reported %q: warned %t, want %t: %s", c.category, c.on, c.reported, got, c.want, a.Says)
			}
		}
	}
}
