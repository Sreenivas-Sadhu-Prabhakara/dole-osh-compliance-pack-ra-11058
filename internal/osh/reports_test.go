package osh

import (
	"strings"
	"testing"
)

func TestWAIRDeadlineWithNoRecordedWindowIsUnknownNotClear(t *testing.T) {
	accident := Accident{Ref: "A1", OccurredOn: MustParseDate("2026-02-10"), Category: "injury"}
	alert := WAIRDeadline(accident, MustParseDate("2026-03-01"), NewParams())

	if alert.Level != LevelUnknown {
		t.Fatalf("level = %s, want unknown", alert.Level)
	}
	if !alert.Due.Zero() {
		t.Error("there is no deadline to show")
	}
	if alert.Days != 0 {
		t.Error("a count of days to an unknown deadline is not a number")
	}
	if !strings.Contains(alert.Says, "CANNOT BE WORKED OUT") {
		t.Errorf("got %q", alert.Says)
	}
	if !strings.Contains(alert.Says, "not a finding that no report is due") {
		t.Errorf("the alert must deny the reassuring reading, got %q", alert.Says)
	}
	if !strings.Contains(alert.Says, "Window to file") {
		t.Errorf("the alert must name the parameter it is waiting on, got %q", alert.Says)
	}
	if !alert.Draft() {
		t.Error("DRAFT")
	}
}

func TestWAIRDeadlineCountsFromTheDayTheOperatorChose(t *testing.T) {
	accident := Accident{Ref: "A1", OccurredOn: MustParseDate("2026-02-10"), Category: "injury"}
	asOf := MustParseDate("2026-02-20")

	fromIncident := confirmedParams(t,
		map[string]int{KeyWAIRWindowDays: 30, KeyAlertLeadDays: 60},
		map[string]string{KeyWAIRCountFrom: WAIRFromIncident})
	a := WAIRDeadline(accident, asOf, fromIncident)
	if a.From.String() != "2026-02-10" || a.Due.String() != "2026-03-12" {
		t.Fatalf("counted from the incident: from %s due %s", a.From, a.Due)
	}

	fromMonthEnd := confirmedParams(t,
		map[string]int{KeyWAIRWindowDays: 30, KeyAlertLeadDays: 60},
		map[string]string{KeyWAIRCountFrom: WAIRFromMonthEnd})
	b := WAIRDeadline(accident, asOf, fromMonthEnd)
	if b.From.String() != "2026-02-28" || b.Due.String() != "2026-03-30" {
		t.Fatalf("counted from the end of the month: from %s due %s", b.From, b.Due)
	}

	if a.Due.Equal(b.Due) {
		t.Error("the whole point of asking is that the two give different deadlines")
	}
	if !strings.Contains(a.Says, "30 days from 2026-02-10") {
		t.Errorf("the alert must show the arithmetic, got %q", a.Says)
	}
	if !strings.Contains(a.Says, "confirmed against your own copy") {
		t.Errorf("the alert must say the figure is confirmed, got %q", a.Says)
	}
}

func TestWAIRDeadlineOverdueReportsElapsedDays(t *testing.T) {
	params := confirmedParams(t,
		map[string]int{KeyWAIRWindowDays: 30, KeyAlertLeadDays: 60},
		map[string]string{KeyWAIRCountFrom: WAIRFromIncident})
	accident := Accident{Ref: "A1", OccurredOn: MustParseDate("2026-01-01"), Category: "injury"}

	alert := WAIRDeadline(accident, MustParseDate("2026-03-01"), params)
	if alert.Level != LevelOverdue {
		t.Fatalf("level = %s", alert.Level)
	}
	if alert.Due.String() != "2026-01-31" {
		t.Fatalf("Due = %s", alert.Due)
	}
	if alert.Days != 29 {
		t.Errorf("Days = %d, want 29 elapsed", alert.Days)
	}
	if !strings.Contains(alert.Says, "NO REPORT RECORDED AS FILED") {
		t.Errorf("got %q", alert.Says)
	}
}

func TestWAIRFiledLateIsRecordedAsLateNotAsDone(t *testing.T) {
	params := confirmedParams(t,
		map[string]int{KeyWAIRWindowDays: 30, KeyAlertLeadDays: 60},
		map[string]string{KeyWAIRCountFrom: WAIRFromIncident})
	accident := Accident{Ref: "A1", OccurredOn: MustParseDate("2026-01-01"), Category: "injury",
		ReportedOn: MustParseDate("2026-02-10"), ReportRef: "DOLE-RO-123"}

	alert := WAIRDeadline(accident, MustParseDate("2026-03-01"), params)
	if alert.Level != LevelDone {
		t.Fatalf("level = %s", alert.Level)
	}
	if !strings.Contains(alert.Says, "10 days AFTER the deadline") {
		t.Errorf("a late filing must say so, got %q", alert.Says)
	}

	noRef := accident
	noRef.ReportRef = ""
	if !strings.Contains(WAIRDeadline(noRef, MustParseDate("2026-03-01"), params).Says, "No receiving reference recorded") {
		t.Error("a filing with no receipt reference must say so")
	}
}

func TestWAIRDeadlineRestsOnAnUnconfirmedWindowAsDraft(t *testing.T) {
	params := NewParams()
	today := MustParseDate("2026-03-01")
	if err := params.Set(KeyWAIRWindowDays, 30, "", "heard it somewhere", false, "", today); err != nil {
		t.Fatal(err)
	}
	if err := params.Set(KeyWAIRCountFrom, 0, WAIRFromIncident, "heard it somewhere", false, "", today); err != nil {
		t.Fatal(err)
	}
	alert := WAIRDeadline(Accident{Ref: "A1", OccurredOn: MustParseDate("2026-02-25"), Category: "injury"}, today, params)

	if alert.Level != LevelDue {
		t.Fatalf("level = %s", alert.Level)
	}
	if !alert.Draft() {
		t.Fatal("a deadline from an unconfirmed window is DRAFT")
	}
	if !strings.Contains(alert.Says, "NOT CONFIRMED against the standard, so this deadline is DRAFT") {
		t.Errorf("the alert itself must carry the stamp, got %q", alert.Says)
	}
}

func TestAnnualReportDueDateComesFromTheOperatorsOwnMonthAndDay(t *testing.T) {
	unset := AnnualReportAlert(2026, Date{}, MustParseDate("2027-06-01"), NewParams())
	if unset.Level != LevelUnknown {
		t.Fatalf("level = %s", unset.Level)
	}
	if !strings.Contains(unset.Says, "not a finding that no annual report is due") {
		t.Errorf("got %q", unset.Says)
	}

	params := confirmedParams(t, map[string]int{KeyAnnualReportMonth: 1, KeyAnnualReportDay: 31, KeyAlertLeadDays: 60}, nil)
	overdue := AnnualReportAlert(2026, Date{}, MustParseDate("2027-03-01"), params)
	if overdue.Level != LevelOverdue {
		t.Fatalf("level = %s", overdue.Level)
	}
	if overdue.Due.String() != "2027-01-31" {
		t.Fatalf("Due = %s; the report for 2026 falls due in 2027", overdue.Due)
	}
	if overdue.Days != 29 {
		t.Errorf("Days = %d", overdue.Days)
	}

	filed := AnnualReportAlert(2026, MustParseDate("2027-01-20"), MustParseDate("2027-03-01"), params)
	if filed.Level != LevelDone || !strings.Contains(filed.Says, "inside") {
		t.Errorf("a filing inside the date: %s %q", filed.Level, filed.Says)
	}
}

func TestAnnualReportDayClampsToAShortMonth(t *testing.T) {
	params := confirmedParams(t, map[string]int{KeyAnnualReportMonth: 2, KeyAnnualReportDay: 31, KeyAlertLeadDays: 60}, nil)
	// The report for 2026 falls due in February 2027, which has 28 days.
	alert := AnnualReportAlert(2026, Date{}, MustParseDate("2027-01-01"), params)
	if alert.Due.String() != "2027-02-28" {
		t.Fatalf("Due = %s; a 31st in February must clamp, not roll into March", alert.Due)
	}
}

func TestNoCommitteeMeetingRecordedIsNotNoMeetingRequired(t *testing.T) {
	alert := CommitteeAlert(nil, MustParseDate("2026-03-01"), NewParams())

	if alert.Level != LevelUnknown {
		t.Fatalf("level = %s", alert.Level)
	}
	if !strings.Contains(alert.Says, "NO COMMITTEE MEETING RECORDED AT ALL") {
		t.Errorf("got %q", alert.Says)
	}
	if !strings.Contains(alert.Says, "not a finding that no meeting was required or that none was held") {
		t.Errorf("the alert must deny both reassuring readings, got %q", alert.Says)
	}
	if !strings.Contains(alert.Says, ActName) {
		t.Error("the alert names the instrument")
	}
}

func TestCommitteeIntervalWithoutAFigureCannotGiveANextDate(t *testing.T) {
	meetings := []Meeting{{Ref: "M1", HeldOn: MustParseDate("2026-01-10"), MinutesFiled: true, Minutes: "folder"}}

	silent := CommitteeAlert(meetings, MustParseDate("2026-03-01"), NewParams())
	if silent.Level != LevelUnknown {
		t.Fatalf("level = %s", silent.Level)
	}
	if !strings.Contains(silent.Says, "not a finding that none is due") {
		t.Errorf("got %q", silent.Says)
	}

	params := confirmedParams(t, map[string]int{KeyCommitteeIntervalDay: 30, KeyAlertLeadDays: 60}, nil)
	overdue := CommitteeAlert(meetings, MustParseDate("2026-03-01"), params)
	if overdue.Level != LevelOverdue {
		t.Fatalf("level = %s", overdue.Level)
	}
	if overdue.Due.String() != "2026-02-09" || overdue.Days != 20 {
		t.Fatalf("Due = %s Days = %d", overdue.Due, overdue.Days)
	}
}

func TestAMeetingWithNoMinutesRecordedIsSaidSo(t *testing.T) {
	meetings := []Meeting{{Ref: "M1", HeldOn: MustParseDate("2026-02-20")}}
	params := confirmedParams(t, map[string]int{KeyCommitteeIntervalDay: 30, KeyAlertLeadDays: 60}, nil)
	alert := CommitteeAlert(meetings, MustParseDate("2026-03-01"), params)
	if !strings.Contains(alert.Says, "NO MINUTES RECORDED") {
		t.Errorf("got %q", alert.Says)
	}
}

func TestMedicalAlertsKeepTheThreeStatesApart(t *testing.T) {
	asOf := MustParseDate("2026-03-01")
	params := confirmedParams(t, map[string]int{KeyMedicalIntervalMonth: 12, KeyAlertLeadDays: 60}, nil)
	workers := []Worker{
		{Code: "NONE", HiredOn: MustParseDate("2024-01-01")},
		{Code: "OLD", HiredOn: MustParseDate("2024-01-01"), LastMedicalOn: MustParseDate("2024-06-01")},
		{Code: "RECENT", HiredOn: MustParseDate("2024-01-01"), LastMedicalOn: MustParseDate("2025-12-01")},
		{Code: "NA", HiredOn: MustParseDate("2024-01-01"), MedicalNotApplicable: true, MedicalNAReason: "home-based administrative worker, never on site"},
		{Code: "LEFT", HiredOn: MustParseDate("2024-01-01"), LeftOn: MustParseDate("2026-01-01")},
	}
	alerts := MedicalAlerts(workers, asOf, params)

	byRef := map[string]Alert{}
	for _, alert := range alerts {
		byRef[alert.Ref] = alert
	}
	if len(alerts) != 4 {
		t.Fatalf("a worker who has left is not on the board, got %d alerts", len(alerts))
	}
	if byRef["NONE"].Level != LevelUnknown {
		t.Errorf("no medical recorded = unknown, got %s", byRef["NONE"].Level)
	}
	if !strings.Contains(byRef["NONE"].Says, "not a finding that the worker is fit") {
		t.Errorf("got %q", byRef["NONE"].Says)
	}
	if byRef["OLD"].Level != LevelOverdue {
		t.Errorf("OLD = %s", byRef["OLD"].Level)
	}
	if byRef["RECENT"].Level != LevelDue {
		t.Errorf("RECENT = %s", byRef["RECENT"].Level)
	}
	if byRef["NA"].Level != LevelNotApplicable {
		t.Errorf("NA = %s", byRef["NA"].Level)
	}
}

func TestMedicalNotApplicableNeedsAReason(t *testing.T) {
	w := Worker{Code: "W1", HiredOn: MustParseDate("2024-01-01"), MedicalNotApplicable: true}
	if err := w.Validate(); err == nil {
		t.Error("an unexplained exemption reads as a gap and must be refused")
	}
}

func TestAlertBoardPutsWhatItCannotAnswerFirst(t *testing.T) {
	reg := New()
	today := MustParseDate("2026-03-01")
	if _, err := reg.PutWorker(Worker{Code: "W1", HiredOn: MustParseDate("2024-01-01")}); err != nil {
		t.Fatal(err)
	}
	// An accident with no recorded filing window: unanswerable.
	if _, err := reg.Ledger.Append(accidentEntry("A1", "2026-02-10"), testNow, today); err != nil {
		t.Fatal(err)
	}
	board := BuildAlertBoard(reg, today)

	if board.Unknown == 0 {
		t.Fatal("with no windows recorded the board is full of things the tool cannot answer")
	}
	if board.Alerts[0].Level != LevelUnknown {
		t.Errorf("the unanswerable rows come first, got %s", board.Alerts[0].Level)
	}
	if !strings.Contains(board.Headline, "An unanswerable row is not a clear one") {
		t.Errorf("got %q", board.Headline)
	}
	if board.Draft == 0 {
		t.Error("every one of them rests on an unconfirmed figure")
	}
	if !strings.Contains(board.Headline, "stamped DRAFT") {
		t.Errorf("got %q", board.Headline)
	}
}

func TestAlertBoardOnAnEmptyRegisterIsNotClear(t *testing.T) {
	reg := New()
	board := BuildAlertBoard(reg, MustParseDate("2026-03-01"))
	// The committee and annual rows are always present, so the board is never
	// literally empty — and both read as unanswerable.
	if board.Unknown < 2 {
		t.Fatalf("Unknown = %d; an empty register leaves the committee and annual rows unanswerable", board.Unknown)
	}
	if board.Overdue != 0 || board.Due != 0 {
		t.Errorf("nothing is overdue or due on an empty register: %+v", board)
	}
}

func TestExpiredCertificateReachesTheAlertBoardAsOverdue(t *testing.T) {
	reg := New()
	today := MustParseDate("2026-03-01")
	if _, err := reg.PutWorker(Worker{Code: "W1", HiredOn: MustParseDate("2024-01-01")}); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.PutCertificate(Certificate{WorkerCode: "W1", Ref: "C1", Tier: "worker orientation",
		IssuedOn: MustParseDate("2023-01-01"), ExpiresOn: MustParseDate("2026-01-01")}); err != nil {
		t.Fatal(err)
	}
	board := BuildAlertBoard(reg, today)

	found := false
	for _, alert := range board.Alerts {
		if alert.Ref == "C1" {
			found = true
			if alert.Level != LevelOverdue {
				t.Errorf("an expired certificate is overdue, got %s", alert.Level)
			}
			if alert.Days != 59 {
				t.Errorf("Days = %d, want 59 elapsed", alert.Days)
			}
			if !strings.Contains(alert.Says, "EXPIRED") {
				t.Errorf("got %q", alert.Says)
			}
		}
	}
	if !found {
		t.Fatal("the expired certificate never reached the board")
	}
}
