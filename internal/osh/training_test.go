package osh

import (
	"strings"
	"testing"
)

// confirmedParams returns a parameter set with the figures a test needs
// recorded AND confirmed, so that a test about dates is not drowned in DRAFT
// stamps. Nothing here is a figure from the standards — these are a test's
// inputs standing in for an operator's.
func confirmedParams(t *testing.T, values map[string]int, choices map[string]string) Params {
	t.Helper()
	params := NewParams()
	today := MustParseDate("2026-03-01")
	for key, value := range values {
		if err := params.Set(key, value, "", "test input, not a figure from the standards", true, "test", today); err != nil {
			t.Fatalf("Set(%s): %v", key, err)
		}
	}
	for key, choice := range choices {
		if err := params.Set(key, 0, choice, "test input, not a figure from the standards", true, "test", today); err != nil {
			t.Fatalf("Set(%s): %v", key, err)
		}
	}
	return params
}

func TestExpiredCertificateReadsElapsedAndNeverZeroDaysLeft(t *testing.T) {
	params := confirmedParams(t, map[string]int{KeyAlertLeadDays: 60}, nil)
	cert := Certificate{WorkerCode: "W1", Ref: "C1", Tier: "worker orientation",
		IssuedOn: MustParseDate("2024-01-10"), ExpiresOn: MustParseDate("2026-02-17")}

	view := ViewCertificate(cert, MustParseDate("2026-03-01"), params)

	if view.State != CertExpired {
		t.Fatalf("state = %s, want expired", view.State)
	}
	if view.DaysElapsed != 12 {
		t.Errorf("DaysElapsed = %d, want 12", view.DaysElapsed)
	}
	if view.DaysLeft != 0 {
		t.Errorf("an expired certificate must carry no days-left figure at all, got %d", view.DaysLeft)
	}
	if !strings.Contains(view.Says, "EXPIRED") || !strings.Contains(view.Says, "12 days ago") {
		t.Errorf("the sentence must say expired and how long ago, got %q", view.Says)
	}
	if strings.Contains(view.Says, "0 days left") || strings.Contains(view.Says, "left") {
		t.Errorf("an expired certificate must never read as days left, got %q", view.Says)
	}
}

func TestCertificateIsValidThroughTheWholeOfItsExpiryDay(t *testing.T) {
	params := confirmedParams(t, map[string]int{KeyAlertLeadDays: 60}, nil)
	cert := Certificate{WorkerCode: "W1", Ref: "C1", Tier: "worker orientation",
		IssuedOn: MustParseDate("2024-01-10"), ExpiresOn: MustParseDate("2026-03-01")}

	onTheDay := ViewCertificate(cert, MustParseDate("2026-03-01"), params)
	if onTheDay.State == CertExpired {
		t.Fatalf("on its expiry day the certificate is still valid, state = %s", onTheDay.State)
	}
	if onTheDay.DaysLeft != 0 {
		t.Errorf("on the expiry day there are 0 days left, got %d", onTheDay.DaysLeft)
	}

	nextDay := ViewCertificate(cert, MustParseDate("2026-03-02"), params)
	if nextDay.State != CertExpired {
		t.Fatalf("the day after expiry it is expired, state = %s", nextDay.State)
	}
	if nextDay.DaysElapsed != 1 {
		t.Errorf("DaysElapsed = %d, want 1", nextDay.DaysElapsed)
	}
	if !strings.Contains(nextDay.Says, "1 day ago") {
		t.Errorf("got %q", nextDay.Says)
	}
}

func TestCertificateExpiringMidPeriodIsFlaggedInsideTheLead(t *testing.T) {
	params := confirmedParams(t, map[string]int{KeyAlertLeadDays: 60}, nil)
	cert := Certificate{WorkerCode: "W1", Ref: "C1", Tier: "worker orientation",
		IssuedOn: MustParseDate("2024-05-01"), ExpiresOn: MustParseDate("2026-04-15")}

	// 45 days out — inside the 60-day lead.
	inside := ViewCertificate(cert, MustParseDate("2026-03-01"), params)
	if inside.State != CertExpiring {
		t.Fatalf("45 days out with a 60-day lead is expiring, got %s", inside.State)
	}
	if inside.DaysLeft != 45 {
		t.Errorf("DaysLeft = %d, want 45", inside.DaysLeft)
	}
	if inside.DaysElapsed != 0 {
		t.Errorf("a valid certificate carries no elapsed figure, got %d", inside.DaysElapsed)
	}

	// 90 days out — outside the lead, quietly valid.
	outside := ViewCertificate(cert, MustParseDate("2026-01-15"), params)
	if outside.State != CertValid {
		t.Fatalf("90 days out is valid, got %s", outside.State)
	}
	if outside.DaysLeft != 90 {
		t.Errorf("DaysLeft = %d, want 90", outside.DaysLeft)
	}
}

func TestMissingExpiryIsNotTheSameAsNoExpiry(t *testing.T) {
	params := NewParams() // validity not recorded, so nothing can be derived
	missing := Certificate{WorkerCode: "W1", Ref: "C1", Tier: "worker orientation", IssuedOn: MustParseDate("2024-01-10")}
	view := ViewCertificate(missing, MustParseDate("2026-03-01"), params)
	if view.State != CertExpiryNotRecorded {
		t.Fatalf("state = %s, want expiry-not-recorded", view.State)
	}
	if !strings.Contains(view.Says, "cannot say whether this certificate is current") {
		t.Errorf("the sentence must refuse to call it current, got %q", view.Says)
	}
	if !view.Expiring() {
		t.Error("a certificate of unknown currency must reach the operator's attention, not sit quietly as valid")
	}

	declared := Certificate{WorkerCode: "W1", Ref: "C2", Tier: "worker orientation",
		IssuedOn: MustParseDate("2024-01-10"), NoExpiry: true, NoExpiryReason: "the certificate carries no expiry; confirmed with the provider"}
	declaredView := ViewCertificate(declared, MustParseDate("2026-03-01"), params)
	if declaredView.State != CertNoExpiry {
		t.Fatalf("state = %s, want no-expiry", declaredView.State)
	}
	if declaredView.Expiring() {
		t.Error("a certificate deliberately recorded as not expiring is not an alert")
	}
}

func TestNoExpiryNeedsAReason(t *testing.T) {
	cert := Certificate{WorkerCode: "W1", Tier: "worker orientation", NoExpiry: true}
	if err := cert.Validate(); err == nil {
		t.Fatal("marking a certificate as never expiring without a reason must be refused — otherwise a missing date reads as a certificate that lasts forever")
	}
	both := Certificate{WorkerCode: "W1", Tier: "x", NoExpiry: true, NoExpiryReason: "r", ExpiresOn: MustParseDate("2026-01-01")}
	if err := both.Validate(); err == nil {
		t.Fatal("a certificate cannot both have an expiry and have none")
	}
}

func TestExpiryDerivedFromRecordedValidityIsSaidSo(t *testing.T) {
	params := confirmedParams(t, map[string]int{KeyCertValidityYears: 3, KeyAlertLeadDays: 60}, nil)
	cert := Certificate{WorkerCode: "W1", Ref: "C1", Tier: "worker orientation", IssuedOn: MustParseDate("2024-01-10")}

	view := ViewCertificate(cert, MustParseDate("2026-03-01"), params)
	if view.State != CertValid {
		t.Fatalf("state = %s", view.State)
	}
	// Issued 10 Jan 2024, three years, runs through 9 Jan 2027.
	if !strings.Contains(view.Says, "2027-01-09") {
		t.Errorf("expiry should be derived to 2027-01-09, got %q", view.Says)
	}
	if !strings.Contains(view.Says, "not from a date printed on the certificate") {
		t.Errorf("a derived expiry must say it was derived, got %q", view.Says)
	}
}

func TestUnconfirmedValidityMakesTheRowDraft(t *testing.T) {
	params := NewParams()
	today := MustParseDate("2026-03-01")
	// Recorded but NOT confirmed.
	if err := params.Set(KeyCertValidityYears, 3, "", "a figure somebody typed in", false, "", today); err != nil {
		t.Fatal(err)
	}
	cert := Certificate{WorkerCode: "W1", Tier: "worker orientation", IssuedOn: MustParseDate("2024-01-10")}
	view := ViewCertificate(cert, today, params)
	if !view.Basis.Draft {
		t.Fatal("a row resting on an unconfirmed figure must be DRAFT")
	}
	found := false
	for _, says := range view.Basis.Rests {
		if strings.Contains(says, "NOT CONFIRMED") {
			found = true
		}
	}
	if !found {
		t.Errorf("the basis must name the unconfirmed figure, got %v", view.Basis.Rests)
	}
}

func TestHoursComparisonSaysWhenThereIsNothingToCompareWith(t *testing.T) {
	params := NewParams() // no required hours recorded
	cert := Certificate{WorkerCode: "W1", Tier: "worker orientation", Hours: 8, IssuedOn: MustParseDate("2024-01-10"), NoExpiry: true, NoExpiryReason: "r"}
	view := ViewCertificate(cert, MustParseDate("2026-03-01"), params)
	if !strings.Contains(view.HoursSays, "not recorded") || !strings.Contains(view.HoursSays, "has not checked it") {
		t.Errorf("with no required figure the row must say nothing was checked, got %q", view.HoursSays)
	}

	withFigure := confirmedParams(t, map[string]int{KeyWorkerTrainingHours: 16}, nil)
	short := ViewCertificate(cert, MustParseDate("2026-03-01"), withFigure)
	if !strings.Contains(short.HoursSays, "SHORT by 8") {
		t.Errorf("8 hours against a recorded 16 is short by 8, got %q", short.HoursSays)
	}
}

func TestTrainingBoardWithNoTierSaysSoLoudly(t *testing.T) {
	workers := []Worker{{Code: "W1", HiredOn: MustParseDate("2025-01-01")}}
	board := BuildTrainingBoard(workers, nil, nil, MustParseDate("2026-03-01"), NewParams())

	if len(board.Rows) != 0 {
		t.Fatalf("with no tier there is nothing to pair, got %d rows", len(board.Rows))
	}
	if !strings.Contains(board.Says, "NO ROWS HERE MEANS NO REQUIREMENT IS RECORDED") {
		t.Errorf("an empty board must say why it is empty, got %q", board.Says)
	}
	if !strings.Contains(board.Says, "does not mean no training is required") {
		t.Errorf("an empty board must deny the reassuring reading outright, got %q", board.Says)
	}
	if strings.Contains(strings.ToLower(board.Says), "all clear") {
		t.Errorf("got a reassuring empty board: %q", board.Says)
	}
}

func TestTrainingBoardKeepsNotRecordedApartFromNotApplicable(t *testing.T) {
	asOf := MustParseDate("2026-03-01")
	params := confirmedParams(t, map[string]int{KeyAlertLeadDays: 60}, nil)
	workers := []Worker{
		{Code: "W1", HiredOn: MustParseDate("2025-01-01")},
		{Code: "W2", HiredOn: MustParseDate("2025-01-01")},
		{Code: "W3", HiredOn: MustParseDate("2025-01-01"),
			NotApplicable: map[string]string{"worker orientation": "office staff who never enter the workshop floor"}},
	}
	certs := []Certificate{
		{WorkerCode: "W1", Ref: "C1", Tier: "worker orientation", IssuedOn: MustParseDate("2025-02-01"), ExpiresOn: MustParseDate("2028-01-31")},
	}
	board := BuildTrainingBoard(workers, certs, []string{"worker orientation"}, asOf, params)

	if board.Tally.Recorded != 1 || board.Tally.NotRecorded != 1 || board.Tally.NotApplicable != 1 {
		t.Fatalf("tally = %+v, want one of each", board.Tally)
	}
	var w2 TrainingRow
	for _, row := range board.Rows {
		if row.WorkerCode == "W2" {
			w2 = row
		}
	}
	if w2.Presence != NotRecorded {
		t.Fatalf("W2 presence = %s", w2.Presence)
	}
	if !strings.Contains(w2.Says, "NO TRAINING RECORD") || !strings.Contains(w2.Says, "not a finding that this worker is untrained") {
		t.Errorf("an untrained-looking row must say it is a record gap, got %q", w2.Says)
	}
	if !strings.Contains(board.Says, "NOT RECORDED") {
		t.Errorf("the roll-up must surface the not-recorded bucket, got %q", board.Says)
	}
}

func TestTrainingBoardCountsExpiredCertificatesSeparately(t *testing.T) {
	asOf := MustParseDate("2026-03-01")
	params := confirmedParams(t, map[string]int{KeyAlertLeadDays: 60}, nil)
	workers := []Worker{{Code: "W1", HiredOn: MustParseDate("2025-01-01")}}
	certs := []Certificate{
		{WorkerCode: "W1", Ref: "C1", Tier: "worker orientation", IssuedOn: MustParseDate("2023-01-01"), ExpiresOn: MustParseDate("2026-01-01")},
		{WorkerCode: "W1", Ref: "C2", Tier: "first aid", IssuedOn: MustParseDate("2025-01-01")},
	}
	board := BuildTrainingBoard(workers, certs, []string{"worker orientation"}, asOf, params)

	if board.Expired != 1 {
		t.Errorf("Expired = %d, want 1", board.Expired)
	}
	if board.ExpiryNotRecorded != 1 {
		t.Errorf("ExpiryNotRecorded = %d, want 1 — a certificate for a tier nobody required can still expire", board.ExpiryNotRecorded)
	}
	// The pairing is Recorded: the worker's expired certificate IS on file, and
	// reporting "no record" would be its own lie.
	if board.Tally.Recorded != 1 {
		t.Errorf("tally = %+v; an expired certificate is still a record", board.Tally)
	}
	if !strings.Contains(board.Says, "EXPIRED") {
		t.Errorf("the roll-up must not hide an expired certificate inside a trained total, got %q", board.Says)
	}
}

func TestBestCertificatePrefersAValidOneOverAnExpiredOne(t *testing.T) {
	asOf := MustParseDate("2026-03-01")
	params := confirmedParams(t, map[string]int{KeyAlertLeadDays: 60}, nil)
	certs := []Certificate{
		{WorkerCode: "W1", Ref: "old", Tier: "t", IssuedOn: MustParseDate("2020-01-01"), ExpiresOn: MustParseDate("2023-01-01")},
		{WorkerCode: "W1", Ref: "new", Tier: "t", IssuedOn: MustParseDate("2025-01-01"), ExpiresOn: MustParseDate("2028-01-01")},
	}
	best, found := bestCertificate(certs, "t", asOf, params)
	if !found || best.Ref != "new" {
		t.Fatalf("best = %q found = %v", best.Ref, found)
	}
}

func TestTallySaysNeverReadsAsAllClearWhenEmpty(t *testing.T) {
	var empty Tally
	says := empty.Says("hazards")
	if !strings.Contains(says, "not the same as there being nothing to report") {
		t.Errorf("an empty tally must say what empty means, got %q", says)
	}
}
