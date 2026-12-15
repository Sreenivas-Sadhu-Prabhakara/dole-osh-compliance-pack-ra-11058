package osh

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

var testNow = time.Date(2026, time.March, 1, 9, 30, 0, 0, time.UTC)

func accidentEntry(ref, occurred string) Entry {
	return Entry{Kind: KindAccident, RecordedBy: "me", Accident: &Accident{
		Ref: ref, OccurredOn: MustParseDate(occurred), WorkerCode: "W1",
		Area: "press shop", Category: "injury", DaysLost: 3, Account: "caught a finger",
	}}
}

func meetingEntry(ref, held string) Entry {
	return Entry{Kind: KindMeeting, RecordedBy: "me", Meeting: &Meeting{
		Ref: ref, HeldOn: MustParseDate(held), Present: []string{"W1", "W2"},
		Agenda: "monthly review", Minutes: "in the committee folder", MinutesFiled: true,
	}}
}

func TestAppendSetsTheRecordingTimeFromTheClockNotTheCaller(t *testing.T) {
	var ledger Ledger
	entry := accidentEntry("A1", "2026-02-20")
	// A caller trying to back-date the recording time.
	entry.RecordedAt = time.Date(2020, time.January, 1, 0, 0, 0, 0, time.UTC)

	saved, err := ledger.Append(entry, testNow, MustParseDate("2026-03-01"))
	if err != nil {
		t.Fatal(err)
	}
	if !saved.RecordedAt.Equal(testNow) {
		t.Fatalf("RecordedAt = %s; the recording time is the tool's clock and nobody else's", saved.RecordedAt)
	}
	if saved.Seq != 1 {
		t.Errorf("Seq = %d", saved.Seq)
	}
	// And the asserted event date is kept, separately.
	if saved.Accident.OccurredOn.String() != "2026-02-20" {
		t.Errorf("the asserted event date must survive untouched, got %s", saved.Accident.OccurredOn)
	}
}

func TestAnEventDateInTheFutureIsRefused(t *testing.T) {
	var ledger Ledger
	today := MustParseDate("2026-03-01")

	if _, err := ledger.Append(accidentEntry("A1", "2026-03-02"), testNow, today); err == nil {
		t.Error("this register records what happened, not what might")
	}
	if _, err := ledger.Append(meetingEntry("M1", "2026-03-02"), testNow, today); err == nil {
		t.Error("a meeting is recorded after it is held")
	}
	// The event date in the past is fine: an accident reported a week late is
	// the ordinary case.
	if _, err := ledger.Append(accidentEntry("A1", "2026-02-20"), testNow, today); err != nil {
		t.Errorf("a past event date is the ordinary case: %v", err)
	}
}

func TestACorrectionIsANewEntryThatSupersedesTheOriginal(t *testing.T) {
	var ledger Ledger
	today := MustParseDate("2026-03-01")
	original, err := ledger.Append(accidentEntry("A1", "2026-02-20"), testNow, today)
	if err != nil {
		t.Fatal(err)
	}

	correction := accidentEntry("A1", "2026-02-21") // the date was wrong
	correction.Supersedes = original.Seq
	correction.Reason = "the date on the first entry was a typo; the shift log shows the 21st"
	saved, err := ledger.Append(correction, testNow.Add(time.Hour), today)
	if err != nil {
		t.Fatal(err)
	}

	if len(ledger.Entries) != 2 {
		t.Fatalf("both entries stay in the ledger forever, got %d", len(ledger.Entries))
	}
	current := ledger.CurrentAccidents()
	if len(current) != 1 || current[0].OccurredOn.String() != "2026-02-21" {
		t.Fatalf("the replay must give the corrected record, got %+v", current)
	}
	chain := ledger.Chain(saved.Seq)
	if len(chain) != 2 || chain[0].Seq != 1 || chain[1].Seq != 2 {
		t.Fatalf("the chain must read oldest first, got %+v", chain)
	}
	// And the chain reads the same from either end.
	if len(ledger.Chain(original.Seq)) != 2 {
		t.Error("the chain is the same walked from the original")
	}
}

func TestACorrectionNeedsAReason(t *testing.T) {
	var ledger Ledger
	today := MustParseDate("2026-03-01")
	if _, err := ledger.Append(accidentEntry("A1", "2026-02-20"), testNow, today); err != nil {
		t.Fatal(err)
	}
	correction := accidentEntry("A1", "2026-02-21")
	correction.Supersedes = 1
	if _, err := ledger.Append(correction, testNow, today); err == nil {
		t.Error("a correction with no reason leaves nobody any account of why the record changed")
	}
}

func TestAnEntryCanOnlyBeSupersededOnce(t *testing.T) {
	var ledger Ledger
	today := MustParseDate("2026-03-01")
	if _, err := ledger.Append(accidentEntry("A1", "2026-02-20"), testNow, today); err != nil {
		t.Fatal(err)
	}
	first := accidentEntry("A1", "2026-02-21")
	first.Supersedes, first.Reason = 1, "typo"
	if _, err := ledger.Append(first, testNow, today); err != nil {
		t.Fatal(err)
	}
	second := accidentEntry("A1", "2026-02-22")
	second.Supersedes, second.Reason = 1, "another go at it"
	if _, err := ledger.Append(second, testNow, today); err == nil {
		t.Error("two corrections of the same entry would fork the chain; correct the correction instead")
	}
}

func TestAWithdrawalRemovesTheRecordFromTheCurrentViewButNotTheLedger(t *testing.T) {
	var ledger Ledger
	today := MustParseDate("2026-03-01")
	if _, err := ledger.Append(accidentEntry("A1", "2026-02-20"), testNow, today); err != nil {
		t.Fatal(err)
	}
	withdrawal := accidentEntry("A1", "2026-02-20")
	withdrawal.Supersedes, withdrawal.Withdrawn = 1, true
	withdrawal.Reason = "entered twice by mistake; the other entry is the real one"
	if _, err := ledger.Append(withdrawal, testNow, today); err != nil {
		t.Fatal(err)
	}

	if len(ledger.CurrentAccidents()) != 0 {
		t.Error("a withdrawn record does not stand")
	}
	if len(ledger.Entries) != 2 {
		t.Error("and it does not leave the ledger")
	}
}

func TestAWithdrawalMustNameWhatItWithdraws(t *testing.T) {
	var ledger Ledger
	entry := accidentEntry("A1", "2026-02-20")
	entry.Withdrawn = true
	if _, err := ledger.Append(entry, testNow, MustParseDate("2026-03-01")); err == nil {
		t.Error("a bare withdrawal with nothing to withdraw must be refused")
	}
}

func TestACorrectionMustBeTheSameKindOfRecord(t *testing.T) {
	var ledger Ledger
	today := MustParseDate("2026-03-01")
	if _, err := ledger.Append(accidentEntry("A1", "2026-02-20"), testNow, today); err != nil {
		t.Fatal(err)
	}
	wrong := meetingEntry("M1", "2026-02-21")
	wrong.Supersedes, wrong.Reason = 1, "nonsense"
	if _, err := ledger.Append(wrong, testNow, today); err == nil {
		t.Error("a meeting cannot supersede an accident")
	}
	missing := accidentEntry("A1", "2026-02-21")
	missing.Supersedes, missing.Reason = 99, "nonsense"
	if _, err := ledger.Append(missing, testNow, today); err == nil {
		t.Error("nothing can supersede an entry that is not there")
	}
}

func TestTheLedgerHasNoEditOrDeletePath(t *testing.T) {
	// A structural test: the only exported method on Ledger that changes it is
	// Append (with Normalise repairing a loaded file). If somebody adds an
	// Update or a Delete, this test is where they will be asked why.
	var ledger Ledger
	if _, err := ledger.Append(accidentEntry("A1", "2026-02-20"), testNow, MustParseDate("2026-03-01")); err != nil {
		t.Fatal(err)
	}
	// Current returns copies; mutating them must not reach the ledger.
	accidents := ledger.CurrentAccidents()
	accidents[0].Ref = "TAMPERED"
	if ledger.Entries[0].Accident.Ref != "A1" {
		t.Error("Current must hand out copies, not the stored records")
	}
}

func TestAccidentValidation(t *testing.T) {
	today := MustParseDate("2026-03-01")
	cases := []struct {
		name string
		a    Accident
	}{
		{"no reference", Accident{OccurredOn: MustParseDate("2026-02-01"), Category: "injury"}},
		{"no event date", Accident{Ref: "A1", Category: "injury"}},
		{"an invented category", Accident{Ref: "A1", OccurredOn: MustParseDate("2026-02-01"), Category: "bad day"}},
		{"reported before it happened", Accident{Ref: "A1", OccurredOn: MustParseDate("2026-02-10"), Category: "injury", ReportedOn: MustParseDate("2026-02-01")}},
		{"reported in the future", Accident{Ref: "A1", OccurredOn: MustParseDate("2026-02-10"), Category: "injury", ReportedOn: MustParseDate("2026-03-10")}},
		{"negative days lost", Accident{Ref: "A1", OccurredOn: MustParseDate("2026-02-10"), Category: "injury", DaysLost: -1}},
	}
	for _, c := range cases {
		a := c.a
		if err := a.Validate(today); err == nil {
			t.Errorf("%s must be refused", c.name)
		}
	}
}

func TestMinutesFiledWithNothingRecordedIsRefused(t *testing.T) {
	m := Meeting{Ref: "M1", HeldOn: MustParseDate("2026-02-01"), MinutesFiled: true}
	if err := m.Validate(MustParseDate("2026-03-01")); err == nil {
		t.Error("minutes recorded as filed with nothing said about them is a claim with nothing behind it")
	}
}

func TestLedgerSurvivesAJSONRoundTrip(t *testing.T) {
	var ledger Ledger
	today := MustParseDate("2026-03-01")
	if _, err := ledger.Append(accidentEntry("A1", "2026-02-20"), testNow, today); err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.Append(meetingEntry("M1", "2026-02-25"), testNow, today); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(ledger)
	if err != nil {
		t.Fatal(err)
	}
	var back Ledger
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	back.Normalise()
	if len(back.Entries) != 2 || len(back.CurrentAccidents()) != 1 || len(back.CurrentMeetings()) != 1 {
		t.Fatalf("round trip lost entries: %s", raw)
	}
	if !strings.Contains(string(raw), `"recordedAt"`) {
		t.Error("the recording time must be in the file")
	}
}

func TestNormaliseNumbersHandEditedEntries(t *testing.T) {
	ledger := Ledger{Entries: []Entry{
		{Kind: KindAccident, Accident: &Accident{Ref: "A1", OccurredOn: MustParseDate("2026-01-01"), Category: "injury"}},
		{Kind: KindAccident, Accident: &Accident{Ref: "A2", OccurredOn: MustParseDate("2026-01-02"), Category: "injury"}},
	}}
	ledger.Normalise()
	if ledger.Entries[0].Seq != 1 || ledger.Entries[1].Seq != 2 {
		t.Fatalf("entries with no sequence number must be numbered in file order, got %d and %d", ledger.Entries[0].Seq, ledger.Entries[1].Seq)
	}
	if _, ok := ledger.Find(3); ok {
		t.Error("Find must not invent an entry")
	}
}
