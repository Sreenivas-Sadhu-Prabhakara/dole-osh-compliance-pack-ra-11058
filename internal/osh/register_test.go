package osh

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestANewRegisterKnowsNothingAndSaysSo(t *testing.T) {
	reg := New()
	overview := reg.Summarise(MustParseDate("2026-03-01"))

	if !overview.Draft {
		t.Fatal("a register with no confirmed figure is DRAFT throughout")
	}
	if len(overview.Gaps) == 0 {
		t.Fatal("an empty register is all gap")
	}
	if !strings.Contains(overview.Headline, "cannot stand behind") {
		t.Errorf("got %q", overview.Headline)
	}
	gaps := strings.Join(overview.Gaps, " | ")
	for _, want := range []string{
		"What is required of this shop is NOT RECORDED",
		"risk classification is not recorded",
		"No workers on the register",
	} {
		if !strings.Contains(gaps, want) {
			t.Errorf("the gaps must include %q, got %q", want, gaps)
		}
	}
}

func TestAnUnconfirmedRiskClassificationDraftsTheRequirementSet(t *testing.T) {
	reg := New()
	if err := reg.SetEstablishment(Establishment{Name: "Shop", RiskClass: "high"}); err != nil {
		t.Fatal(err)
	}
	if err := reg.Params.SetTable([]Band{{MinWorkers: 1, MaxWorkers: 20, RiskClass: "high", SafetyOfficers: 1, TrainingTier: "t"}},
		"my copy", true, "me", MustParseDate("2026-01-01")); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.PutWorker(Worker{Code: "W1", HiredOn: MustParseDate("2024-01-01"), SafetyOfficer: true}); err != nil {
		t.Fatal(err)
	}

	set := reg.RequirementSetOn(MustParseDate("2026-03-01"))
	if !set.Draft() {
		t.Fatal("an unconfirmed classification is an unconfirmed figure like any other")
	}
	if !strings.Contains(strings.Join(set.Basis.Rests, " | "), "Risk classification: high, NOT CONFIRMED") {
		t.Errorf("the basis must name it, got %v", set.Basis.Rests)
	}
	if !strings.HasPrefix(set.Headline, "DRAFT") {
		t.Errorf("headline = %q", set.Headline)
	}
}

func TestConfirmingTheClassificationNeedsASource(t *testing.T) {
	reg := New()
	if err := reg.SetEstablishment(Establishment{RiskClass: "high", RiskConfirmed: true}); err == nil {
		t.Error("a classification cannot be confirmed without saying where you read which class you fall in")
	}
	if err := reg.SetEstablishment(Establishment{RiskConfirmed: true}); err == nil {
		t.Error("nothing can be confirmed before it is recorded")
	}
	if err := reg.SetEstablishment(Establishment{RiskClass: "severe"}); err == nil {
		t.Error("a class outside the standard's three must be refused")
	}
	if err := reg.SetEstablishment(Establishment{RiskClass: "high", RiskConfirmed: true,
		RiskSource: "RA 11058 section 3 definitions, read in my own printed copy"}); err != nil {
		t.Fatalf("a sourced classification should save: %v", err)
	}
}

func TestACertificateCannotBelongToNobody(t *testing.T) {
	reg := New()
	if _, err := reg.PutCertificate(Certificate{WorkerCode: "GHOST", Ref: "C1", Tier: "t", NoExpiry: true, NoExpiryReason: "r"}); err == nil {
		t.Fatal("a certificate for a worker who is not on the register must be refused")
	}
}

func TestRemovingAWorkerLeavesTheirAccidentEntriesInTheLedger(t *testing.T) {
	reg := New()
	today := MustParseDate("2026-03-01")
	if _, err := reg.PutWorker(Worker{Code: "W1", HiredOn: MustParseDate("2024-01-01")}); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Ledger.Append(accidentEntry("A1", "2026-02-01"), testNow, today); err != nil {
		t.Fatal(err)
	}
	if err := reg.RemoveWorker("W1"); err != nil {
		t.Fatal(err)
	}
	if len(reg.Ledger.CurrentAccidents()) != 1 {
		t.Error("a record of an injury does not stop being a record because the person left")
	}
	if err := reg.RemoveWorker("W1"); err == nil {
		t.Error("removing a worker who is not there must be reported")
	}
}

func TestAnnualFilingClearsBackToNotRecorded(t *testing.T) {
	reg := New()
	today := MustParseDate("2026-03-01")
	if err := reg.SetAnnualFiling(2025, MustParseDate("2026-01-20"), today); err != nil {
		t.Fatal(err)
	}
	if reg.AnnualFiledOn(2025).String() != "2026-01-20" {
		t.Fatalf("got %s", reg.AnnualFiledOn(2025))
	}
	if err := reg.SetAnnualFiling(2025, Date{}, today); err != nil {
		t.Fatal(err)
	}
	if !reg.AnnualFiledOn(2025).Zero() {
		t.Error("clearing a filing restores not-recorded")
	}
	if err := reg.SetAnnualFiling(2025, MustParseDate("2026-06-01"), today); err == nil {
		t.Error("a filing cannot be recorded on a day that has not happened")
	}
	if err := reg.SetAnnualFiling(1800, MustParseDate("2026-01-01"), today); err == nil {
		t.Error("an implausible year must be refused")
	}
	// A year with no filing at all is the zero date, not a missing-key panic.
	if !reg.AnnualFiledOn(1999).Zero() {
		t.Error("a year never filed reads as the zero date")
	}
}

func TestOverviewHoldsTogetherOnAFullyRecordedShop(t *testing.T) {
	reg := New()
	today := MustParseDate("2026-03-01")
	if err := reg.SetEstablishment(Establishment{Name: "Shop", RiskClass: "medium", RiskConfirmed: true,
		RiskSource: "classified from my own copy"}); err != nil {
		t.Fatal(err)
	}
	for _, item := range reg.Params.Items {
		if !item.Statutory {
			continue
		}
		value, choice := 12, ""
		if item.Unit == UnitChoice {
			value, choice = 0, WAIRFromIncident
		}
		if err := reg.Params.Set(item.Key, value, choice, "read from my own copy", true, "me", today); err != nil {
			t.Fatalf("Set(%s): %v", item.Key, err)
		}
	}
	if err := reg.Params.SetTable([]Band{{MinWorkers: 1, MaxWorkers: 20, RiskClass: "medium",
		SafetyOfficers: 1, FirstAiders: 1, CommitteeMembers: 2, TrainingTier: "worker orientation"}},
		"read from my own copy", true, "me", today); err != nil {
		t.Fatal(err)
	}
	for i, code := range []string{"W1", "W2"} {
		w := Worker{Code: code, HiredOn: MustParseDate("2024-01-01"), CommitteeSeat: "member",
			LastMedicalOn: MustParseDate("2025-12-01")}
		if i == 0 {
			w.SafetyOfficer, w.FirstAider = true, true
		}
		if _, err := reg.PutWorker(w); err != nil {
			t.Fatal(err)
		}
		if _, err := reg.PutCertificate(Certificate{WorkerCode: code, Ref: "C-" + code, Tier: "worker orientation",
			Hours: 12, IssuedOn: MustParseDate("2025-06-01"), ExpiresOn: MustParseDate("2028-05-31")}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := reg.PutHazard(Hazard{Ref: "H1", Area: "press shop", Description: "unguarded flywheel",
		AssessedOn: MustParseDate("2026-01-15"), AssessedBy: "R. Cruz", Likelihood: 3, Severity: 4, Controls: "fixed guard"}); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Ledger.Append(meetingEntry("M1", "2026-02-20"), testNow, today); err != nil {
		t.Fatal(err)
	}
	for _, section := range NewProgramTemplate() {
		section.Content = "the shop's own words"
		section.Sourced, section.Source = true, "my own copy"
		if err := reg.Program.Put(section); err != nil {
			t.Fatal(err)
		}
	}
	if err := reg.SetAnnualFiling(2025, MustParseDate("2026-01-10"), today); err != nil {
		t.Fatal(err)
	}

	overview := reg.Summarise(today)
	if overview.Draft {
		t.Errorf("with every figure confirmed nothing should be DRAFT; unconfirmed = %d", len(overview.Unconfirmed))
	}
	if !overview.Requirement.Known {
		t.Fatalf("the requirement set should be known: %q", overview.Requirement.Headline)
	}
	if len(overview.Gaps) != 0 {
		t.Fatalf("no gaps expected, got %v", overview.Gaps)
	}
	if !strings.Contains(overview.Headline, "not a finding that this shop is compliant") {
		t.Errorf("even a complete register must refuse to claim compliance, got %q", overview.Headline)
	}
	if overview.Training.Tally.Recorded != 2 {
		t.Errorf("training tally = %+v", overview.Training.Tally)
	}
	if !overview.Programme.Ready {
		t.Error("the programme should read ready")
	}
}

func TestExportFilenamesCarryNoIdentifier(t *testing.T) {
	for _, kind := range []string{"training", "hazards", "accidents", "meetings", "parameters"} {
		name, err := ExportName(kind)
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if name != "osh-"+kind+".csv" {
			t.Errorf("%s gave %q", kind, name)
		}
		for _, bad := range []string{"W1", "cruz", "shop"} {
			if strings.Contains(strings.ToLower(name), bad) {
				t.Errorf("%q leaks an identifier into a filename", name)
			}
		}
	}
	if _, err := ExportName("everything"); err == nil {
		t.Error("an unknown export must be refused rather than producing an empty file")
	}
}

func TestExportsSayWhenNothingWasChecked(t *testing.T) {
	reg := New()
	today := MustParseDate("2026-03-01")
	if _, err := reg.PutWorker(Worker{Code: "W1", HiredOn: MustParseDate("2024-01-01")}); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Ledger.Append(accidentEntry("A1", "2026-02-10"), testNow, today); err != nil {
		t.Fatal(err)
	}

	rows, err := reg.CSVRows("accidents", today)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("header plus one row, got %d", len(rows))
	}
	joined := strings.Join(rows[1], " | ")
	if !strings.Contains(joined, "unknown") {
		t.Errorf("the deadline state must travel with the row, got %q", joined)
	}
	if !strings.Contains(joined, "DRAFT") {
		t.Errorf("a row resting on an unconfirmed figure must be stamped in the export too, got %q", joined)
	}
	if !strings.Contains(joined, "CANNOT BE WORKED OUT") {
		t.Errorf("got %q", joined)
	}
	// No name of the worker anywhere in the export, only the code.
	if _, err := reg.PutWorker(Worker{Code: "W1", Name: "Juan dela Cruz", HiredOn: MustParseDate("2024-01-01")}); err != nil {
		t.Fatal(err)
	}
	rows, _ = reg.CSVRows("accidents", today)
	for _, row := range rows {
		if strings.Contains(strings.Join(row, " "), "Juan") {
			t.Error("a worker's name must never reach an export; the code is the identifier")
		}
	}
}

func TestHazardExportLeavesAnUnassessedScoreBlankRatherThanPrintingMinusOne(t *testing.T) {
	reg := New()
	if _, err := reg.PutHazard(Hazard{Ref: "H1", Area: "a", Description: "b"}); err != nil {
		t.Fatal(err)
	}
	rows, err := reg.CSVRows("hazards", MustParseDate("2026-03-01"))
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(rows[1], "|")
	if strings.Contains(joined, "-1") {
		t.Errorf("an unassessed hazard must not print a score at all, got %q", joined)
	}
	if !strings.Contains(joined, "not-recorded") {
		t.Errorf("the state must travel with the row, got %q", joined)
	}
}

func TestParameterExportShowsWhatIsConfirmedAndWhatIsNot(t *testing.T) {
	reg := New()
	rows, err := reg.CSVRows("parameters", MustParseDate("2026-03-01"))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) < 2 {
		t.Fatal("every figure is in the export")
	}
	for _, row := range rows[1:] {
		if row[4] == "yes" && row[5] == "yes" {
			t.Errorf("nothing ships confirmed, got %v", row)
		}
	}
}

func TestRegisterSurvivesAJSONRoundTrip(t *testing.T) {
	reg := New()
	today := MustParseDate("2026-03-01")
	if err := reg.SetEstablishment(Establishment{Name: "Shop", RiskClass: "low"}); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.PutWorker(Worker{Code: "W1", Name: "A", HiredOn: MustParseDate("2024-01-01")}); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Ledger.Append(accidentEntry("A1", "2026-02-01"), testNow, today); err != nil {
		t.Fatal(err)
	}
	if err := reg.SetAnnualFiling(2025, MustParseDate("2026-01-10"), today); err != nil {
		t.Fatal(err)
	}

	raw, err := json.Marshal(reg)
	if err != nil {
		t.Fatal(err)
	}
	back := New()
	if err := json.Unmarshal(raw, back); err != nil {
		t.Fatal(err)
	}
	back.Normalise()

	if len(back.Workers) != 1 || back.Workers[0].Code != "W1" {
		t.Fatalf("workers lost: %+v", back.Workers)
	}
	if len(back.Ledger.Entries) != 1 {
		t.Fatal("the ledger must survive")
	}
	if back.AnnualFiledOn(2025).String() != "2026-01-10" {
		t.Fatalf("annual filing lost, got %s", back.AnnualFiledOn(2025))
	}
	if back.Establishment.RiskClass != "low" {
		t.Error("the classification must survive")
	}
}

func TestNormaliseKeepsTheProgrammeClassificationInStepWithTheRegister(t *testing.T) {
	reg := New()
	reg.Establishment.RiskClass = "high"
	reg.Program.RiskClass = "low" // a hand-edited file disagreeing with itself
	reg.Normalise()
	if reg.Program.RiskClass != "high" {
		t.Errorf("the rendered document must not disagree with the screen, got %q", reg.Program.RiskClass)
	}
}

func TestWorkerValidationRefusesAMissingCodeOrStartDate(t *testing.T) {
	cases := []struct {
		name string
		w    Worker
	}{
		{"no code", Worker{HiredOn: MustParseDate("2024-01-01")}},
		{"no start date", Worker{Code: "W1"}},
		{"left before starting", Worker{Code: "W1", HiredOn: MustParseDate("2026-01-01"), LeftOn: MustParseDate("2025-01-01")}},
		{"an exemption with no reason", Worker{Code: "W1", HiredOn: MustParseDate("2024-01-01"), NotApplicable: map[string]string{"t": ""}}},
	}
	for _, c := range cases {
		w := c.w
		if err := w.Validate(); err == nil {
			t.Errorf("%s must be refused", c.name)
		}
	}
}
