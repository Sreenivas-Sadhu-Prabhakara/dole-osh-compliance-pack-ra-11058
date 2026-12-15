package osh

import (
	"testing"
	"time"
)

func TestParseDateRefusesAnImpossibleDay(t *testing.T) {
	for _, raw := range []string{"2026-02-30", "2027-02-29", "2026-13-01", "2026-00-10", "01-02-2026", "2026/02/01"} {
		if _, err := ParseDate(raw); err == nil {
			t.Errorf("ParseDate(%q) was accepted; a date nobody can point at on a calendar must be refused", raw)
		}
	}
	if _, err := ParseDate("2028-02-29"); err != nil {
		t.Errorf("ParseDate(2028-02-29) in a leap year: %v", err)
	}
}

func TestParseDateEmptyIsNotRecorded(t *testing.T) {
	d, err := ParseDate("  ")
	if err != nil {
		t.Fatalf("an empty date is a legitimate form answer: %v", err)
	}
	if !d.Zero() {
		t.Fatalf("an empty date must be the zero date, got %s", d)
	}
	if d.String() != "" {
		t.Fatalf("the zero date renders as empty, got %q", d.String())
	}
}

func TestDaysBetweenCrossesFebruaryExactly(t *testing.T) {
	// 2028 is a leap year: 29 days in February.
	got := DaysBetween(MustParseDate("2028-02-01"), MustParseDate("2028-03-01"))
	if got != 29 {
		t.Errorf("February 2028 is 29 days, DaysBetween said %d", got)
	}
	got = DaysBetween(MustParseDate("2027-02-01"), MustParseDate("2027-03-01"))
	if got != 28 {
		t.Errorf("February 2027 is 28 days, DaysBetween said %d", got)
	}
	if got := DaysBetween(MustParseDate("2026-03-01"), MustParseDate("2026-02-01")); got != -28 {
		t.Errorf("backwards should be negative, got %d", got)
	}
}

func TestDaysBetweenWithAnUnrecordedDateIsNotAnAnswer(t *testing.T) {
	// Zero is returned, and every caller in this package checks Zero() before
	// using it. This test pins the contract so nobody starts reading the zero
	// as "due today".
	if got := DaysBetween(Date{}, MustParseDate("2026-01-01")); got != 0 {
		t.Errorf("want 0 from an unrecorded date, got %d", got)
	}
}

func TestAddMonthsClampsInsteadOfOverflowing(t *testing.T) {
	cases := []struct{ from, want string }{
		{"2026-01-31", "2026-02-28"},
		{"2028-01-31", "2028-02-29"},
		{"2026-03-31", "2026-04-30"},
		{"2026-01-15", "2026-02-15"},
	}
	for _, c := range cases {
		if got := AddMonths(MustParseDate(c.from), 1); got.String() != c.want {
			t.Errorf("AddMonths(%s, 1) = %s, want %s", c.from, got, c.want)
		}
	}
	if got := AddMonths(MustParseDate("2026-03-15"), -3); got.String() != "2025-12-15" {
		t.Errorf("AddMonths backwards across a year: got %s", got)
	}
}

func TestAddYearsClampsALeapDay(t *testing.T) {
	if got := AddYears(MustParseDate("2028-02-29"), 1); got.String() != "2029-02-28" {
		t.Errorf("29 February plus a year should clamp to the 28th, got %s", got)
	}
}

func TestEndOfMonth(t *testing.T) {
	cases := []struct{ from, want string }{
		{"2026-02-07", "2026-02-28"},
		{"2028-02-07", "2028-02-29"},
		{"2026-12-01", "2026-12-31"},
	}
	for _, c := range cases {
		if got := EndOfMonth(MustParseDate(c.from)); got.String() != c.want {
			t.Errorf("EndOfMonth(%s) = %s, want %s", c.from, got, c.want)
		}
	}
}

func TestDaysReadsAsASentence(t *testing.T) {
	if Days(1) != "1 day" {
		t.Errorf("no alert should ever read \"1 days\", got %q", Days(1))
	}
	if Days(2) != "2 days" {
		t.Errorf("got %q", Days(2))
	}
}

func TestDateJSONRoundTrip(t *testing.T) {
	d := NewDate(2026, time.March, 7)
	raw, err := d.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `"2026-03-07"` {
		t.Fatalf("got %s", raw)
	}
	var back Date
	if err := back.UnmarshalJSON(raw); err != nil {
		t.Fatal(err)
	}
	if back != d {
		t.Fatalf("round trip gave %s", back)
	}
	// The object form an older build may have written.
	if err := back.UnmarshalJSON([]byte(`{"year":2026,"month":3,"day":7}`)); err != nil {
		t.Fatal(err)
	}
	if back != d {
		t.Fatalf("object form gave %s", back)
	}
	if err := back.UnmarshalJSON([]byte(`""`)); err != nil || !back.Zero() {
		t.Fatalf("an empty string is the zero date: %v %s", err, back)
	}
}
