package osh

import (
	"fmt"
	"sort"
	"strings"
)

// Deadlines and alerts.
//
// Every deadline in this file is worked out from a window the OPERATOR
// recorded, never from a figure this tool remembers. The standards fix how
// many days there are to file a Work Accident/Illness Report and which day the
// clock starts on; this tool asks the operator for both, says which answer it
// used, and says whether that answer has been confirmed.
//
// Where the window is not recorded there is no deadline, and the row says
// "deadline cannot be worked out" in those words. It never reads as "nothing
// due".

// AlertLevel orders the board.
type AlertLevel string

const (
	// LevelUnknown: this tool cannot say. The loudest state in the tool,
	// because it is the one an operator is most likely to read as "fine".
	LevelUnknown AlertLevel = "unknown"
	// LevelOverdue: a deadline worked out from a recorded window has passed.
	LevelOverdue AlertLevel = "overdue"
	// LevelDue: inside this tool's own warning lead.
	LevelDue AlertLevel = "due"
	// LevelDone: filed, held, or examined, on a recorded date.
	LevelDone AlertLevel = "done"
	// LevelNotApplicable: deliberately recorded as not applicable, with a
	// reason.
	LevelNotApplicable AlertLevel = "not-applicable"
)

// Alert is one thing with a date against it.
type Alert struct {
	Level AlertLevel `json:"level"`
	// What it is, in the operator's language.
	What string `json:"what"`
	// Ref is the record it came from.
	Ref string `json:"ref"`
	// From is the day the clock started, and Due the day it runs out. Either
	// may be zero where the window is not recorded.
	From Date `json:"from"`
	Due  Date `json:"due"`
	// Days is days remaining for LevelDue, and days elapsed for LevelOverdue.
	// It is never set for LevelUnknown, because a count of days to an unknown
	// deadline is not a number.
	Days int `json:"days"`
	// Says is the sentence shown. It always names the parameter the deadline
	// came from and whether that parameter is confirmed.
	Says string `json:"says"`
	// Basis names every figure behind this alert.
	Basis Basis `json:"basis"`
}

// Draft reports whether the alert rests on an unconfirmed figure.
func (a Alert) Draft() bool { return a.Basis.Draft }

// WAIRDeadline works out the filing deadline for one accident.
//
// Two parameters decide it and both are the operator's: how many days the
// window runs for, and whether it is counted from the day the accident
// happened or from the end of the month it happened in. A window of the same
// length gives a different deadline under the two, which is exactly why the
// tool asks rather than assumes.
func WAIRDeadline(accident Accident, asOf Date, params Params) Alert {
	// The order in force on the day of the accident decides, not today's.
	params = params.On(accident.OccurredOn)
	days := params.Int(KeyWAIRWindowDays)
	from := params.Str(KeyWAIRCountFrom)
	windowParam, _ := params.Find(KeyWAIRWindowDays)
	fromParam, _ := params.Find(KeyWAIRCountFrom)

	alert := Alert{
		What:  "Work Accident/Illness Report (WAIR)",
		Ref:   accident.Ref,
		Basis: params.BasisFor(KeyWAIRWindowDays, KeyWAIRCountFrom, KeyAlertLeadDays),
	}

	// With either figure missing there is no deadline to show. This is the
	// branch that must never read as "nothing due".
	if days <= 0 || from == "" {
		alert.Level = LevelUnknown
		missing := []string{}
		if days <= 0 {
			missing = append(missing, windowParam.Label)
		}
		if from == "" {
			missing = append(missing, fromParam.Label)
		}
		alert.Says = fmt.Sprintf("Accident %s on %s: THE FILING DEADLINE CANNOT BE WORKED OUT, because %s %s not recorded in this tool. This is not a finding that no report is due. %s and %s require a work accident/illness report; read the window off your own copy and record it.",
			accident.Ref, accident.OccurredOn, strings.Join(missing, " and "), plural(len(missing)), ActName, DOName)
		if !accident.ReportedOn.Zero() {
			alert.Says += fmt.Sprintf(" A report was filed on %s; whether that was in time cannot be checked against an unrecorded window.", accident.ReportedOn)
		}
		alert.Says += tellDOLE(accident)
		return alert
	}

	switch from {
	case WAIRFromMonthEnd:
		alert.From = EndOfMonth(accident.OccurredOn)
	default:
		alert.From = accident.OccurredOn
	}
	alert.Due = AddDays(alert.From, days)

	counted := fmt.Sprintf("%d days from %s (%s), which you recorded as %s",
		days, alert.From, from, confirmWord(windowParam, fromParam))

	switch {
	case !accident.ReportedOn.Zero():
		alert.Level = LevelDone
		late := DaysBetween(alert.Due, accident.ReportedOn)
		if late > 0 {
			alert.Says = fmt.Sprintf("Accident %s: report filed %s, %s AFTER the deadline of %s — %s.", accident.Ref, accident.ReportedOn, Days(late), alert.Due, counted)
		} else {
			alert.Says = fmt.Sprintf("Accident %s: report filed %s, inside the deadline of %s — %s.", accident.Ref, accident.ReportedOn, alert.Due, counted)
		}
		if strings.TrimSpace(accident.ReportRef) == "" {
			alert.Says += " No receiving reference recorded for the filing."
		}
	case alert.Due.Before(asOf):
		alert.Level = LevelOverdue
		alert.Days = DaysBetween(alert.Due, asOf)
		alert.Says = fmt.Sprintf("Accident %s on %s: NO REPORT RECORDED AS FILED, and the deadline of %s passed %s ago — %s.", accident.Ref, accident.OccurredOn, alert.Due, Days(alert.Days), counted)
	default:
		// A filing window is short enough that there is no quiet state: an
		// unfiled report inside its window is always on the board.
		alert.Level = LevelDue
		alert.Days = DaysBetween(asOf, alert.Due)
		alert.Says = fmt.Sprintf("Accident %s on %s: no report recorded as filed; due %s, %s left — %s.", accident.Ref, accident.OccurredOn, alert.Due, Days(alert.Days), counted)
	}
	alert.Says += tellDOLE(accident)
	return alert
}

// tellDOLE is the warning that the written report is not the first deadline. A
// death with four weeks left against it reads as if there were time.
//
// DO 252-25, section 14(b)(6) and Annex B, item 9 (24 hours).
func tellDOLE(accident Accident) string {
	if !accident.ReportedOn.Zero() || OrderOn(accident.OccurredOn) != OrderCurrent ||
		accident.Category == "illness" || accident.Category == "near miss" {
		return ""
	}
	return " That is the written report only. " + string(OrderCurrent) + " also wants DOLE told of an accident within hours, and this tool does not track that."
}

func plural(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}

func confirmWord(figures ...Param) string {
	says := fmt.Sprintf("confirmed against your own copy of %s", figures[0].Order)
	for _, figure := range figures {
		if !figure.Confirmed {
			return "NOT CONFIRMED against the standard, so this deadline is DRAFT"
		}
		if figure.WrongOrder() {
			says = wrongOrderSays(figure.Order) + ", so this deadline is DRAFT"
		}
	}
	return says
}

// AnnualReportAlert works out when the annual medical and exposure report
// covering a year falls due.
func AnnualReportAlert(year int, filedOn Date, asOf Date, params Params) Alert {
	// shortcut: the order is picked at the start of the year the report falls due
	// in, so one for 2024 due after 16 May 2025 uses the older figure.
	params = params.On(NewDate(year+1, 1, 1))
	month := params.Int(KeyAnnualReportMonth)
	day := params.Int(KeyAnnualReportDay)
	monthParam, _ := params.Find(KeyAnnualReportMonth)
	dayParam, _ := params.Find(KeyAnnualReportDay)

	alert := Alert{
		What:  fmt.Sprintf("Annual medical and exposure reports for %d", year),
		Ref:   fmt.Sprintf("annual-%d", year),
		Basis: params.BasisFor(KeyAnnualReportMonth, KeyAnnualReportDay, KeyAlertLeadDays),
	}
	if month <= 0 || day <= 0 {
		alert.Level = LevelUnknown
		alert.Says = fmt.Sprintf("Annual report for %d: THE DUE DATE CANNOT BE WORKED OUT, because %s and %s are not both recorded. This is not a finding that no annual report is due.",
			year, monthParam.Label, dayParam.Label)
		return alert
	}
	// Clamp a day of 31 in a short month to that month's last day rather than
	// rolling into the next one.
	due := NewDate(year+1, monthOf(month), 1)
	if last := DaysInMonth(due.Year, due.Month); day > last {
		due.Day = last
	} else {
		due.Day = day
	}
	alert.Due = due
	counted := fmt.Sprintf("the due date of %s, which you recorded as %s", due, confirmWord(monthParam, dayParam))

	switch {
	case !filedOn.Zero():
		alert.Level = LevelDone
		late := DaysBetween(due, filedOn)
		if late > 0 {
			alert.Says = fmt.Sprintf("Annual report for %d: filed %s, %s after %s.", year, filedOn, Days(late), counted)
		} else {
			alert.Says = fmt.Sprintf("Annual report for %d: filed %s, inside %s.", year, filedOn, counted)
		}
	case due.Before(asOf):
		alert.Level = LevelOverdue
		alert.Days = DaysBetween(due, asOf)
		alert.Says = fmt.Sprintf("Annual report for %d: NOT RECORDED AS FILED, and %s passed %s ago.", year, counted, Days(alert.Days))
	default:
		alert.Level = LevelDue
		alert.Days = DaysBetween(asOf, due)
		alert.Says = fmt.Sprintf("Annual report for %d: not recorded as filed; %s is %s away.", year, counted, Days(alert.Days))
	}
	return alert
}

// CommitteeAlert reports whether the OSH committee has met inside the interval
// the operator recorded.
//
// A period with no meeting on the register is NOT a period with no meeting: it
// is a period with no meeting recorded, and the alert says so in those words.
func CommitteeAlert(meetings []Meeting, asOf Date, params Params) Alert {
	interval := params.Int(KeyCommitteeIntervalDay)
	intervalParam, _ := params.Find(KeyCommitteeIntervalDay)

	alert := Alert{
		What:  "OSH committee meeting",
		Basis: params.BasisFor(KeyCommitteeIntervalDay, KeyAlertLeadDays),
	}

	var last Meeting
	found := false
	for _, meeting := range meetings {
		if !found || meeting.HeldOn.After(last.HeldOn) {
			last, found = meeting, true
		}
	}

	if !found {
		alert.Level = LevelUnknown
		alert.Says = fmt.Sprintf("NO COMMITTEE MEETING RECORDED AT ALL. That is an empty register, not a finding that no meeting was required or that none was held. %s and %s require an OSH committee with minuted meetings.", ActName, DOName)
		return alert
	}
	alert.Ref = last.Ref
	alert.From = last.HeldOn
	if !last.MinutesFiled {
		alert.Says = fmt.Sprintf("The last meeting recorded was %s (%s), with NO MINUTES RECORDED as filed. ", last.HeldOn, last.Ref)
	} else {
		alert.Says = fmt.Sprintf("The last meeting recorded was %s (%s), minutes recorded as filed. ", last.HeldOn, last.Ref)
	}

	if interval <= 0 {
		alert.Level = LevelUnknown
		alert.Says += fmt.Sprintf("WHEN THE NEXT ONE IS DUE CANNOT BE WORKED OUT, because %s is not recorded. This is not a finding that none is due.", intervalParam.Label)
		return alert
	}
	alert.Due = AddDays(last.HeldOn, interval)
	counted := fmt.Sprintf("a %d-day gap, which you recorded as %s", interval, confirmWord(intervalParam))
	switch {
	case alert.Due.Before(asOf):
		alert.Level = LevelOverdue
		alert.Days = DaysBetween(alert.Due, asOf)
		alert.Says += fmt.Sprintf("The next was due %s on %s, %s ago.", counted, alert.Due, Days(alert.Days))
	default:
		alert.Level = LevelDue
		alert.Days = DaysBetween(asOf, alert.Due)
		alert.Says += fmt.Sprintf("The next is due %s on %s, in %s.", counted, alert.Due, Days(alert.Days))
	}
	return alert
}

// MedicalAlerts reports each active worker's medical surveillance state.
func MedicalAlerts(workers []Worker, asOf Date, params Params) []Alert {
	interval := params.Int(KeyMedicalIntervalMonth)
	intervalParam, _ := params.Find(KeyMedicalIntervalMonth)
	basis := params.BasisFor(KeyMedicalIntervalMonth, KeyAlertLeadDays)

	out := []Alert{}
	for _, w := range workers {
		if !w.ActiveOn(asOf) {
			continue
		}
		presence, says, due := w.MedicalPresence(asOf, interval)
		alert := Alert{What: "Worker medical examination", Ref: w.Code, Due: due, Basis: basis}
		switch {
		case presence == NotApplicable:
			alert.Level = LevelNotApplicable
			alert.Says = fmt.Sprintf("Worker %s: %s", w.Code, says)
		case presence == NotRecorded:
			alert.Level = LevelUnknown
			alert.Says = fmt.Sprintf("Worker %s: %s", w.Code, says)
		case interval <= 0:
			alert.Level = LevelUnknown
			alert.Says = fmt.Sprintf("Worker %s: %s %s is not recorded.", w.Code, says, intervalParam.Label)
		case !due.Zero() && due.Before(asOf):
			alert.Level = LevelOverdue
			alert.Days = DaysBetween(due, asOf)
			alert.Says = fmt.Sprintf("Worker %s: %s, on %s.", w.Code, says, confirmWord(intervalParam))
		default:
			alert.Level = LevelDue
			if !due.Zero() {
				alert.Days = DaysBetween(asOf, due)
			}
			alert.Says = fmt.Sprintf("Worker %s: %s, on %s.", w.Code, says, confirmWord(intervalParam))
		}
		out = append(out, alert)
	}
	return out
}

// AlertBoard is every dated obligation this tool can see, worst first.
type AlertBoard struct {
	AsOf   Date    `json:"asOf"`
	Alerts []Alert `json:"alerts"`
	// Counts are the alerts by level, with unknown its own visible bucket.
	Unknown       int `json:"unknown"`
	Overdue       int `json:"overdue"`
	Due           int `json:"due"`
	Done          int `json:"done"`
	NotApplicable int `json:"notApplicable"`
	// Draft counts the alerts resting on an unconfirmed figure.
	Draft    int    `json:"draft"`
	Headline string `json:"headline"`
}

// rank orders the board: what this tool cannot answer comes first, because it
// is the state an operator is most likely to mistake for fine.
func rank(level AlertLevel) int {
	switch level {
	case LevelUnknown:
		return 0
	case LevelOverdue:
		return 1
	case LevelDue:
		return 2
	case LevelDone:
		return 3
	default:
		return 4
	}
}

// BuildAlertBoard gathers every dated obligation.
func BuildAlertBoard(reg *Register, asOf Date) AlertBoard {
	board := AlertBoard{AsOf: asOf, Alerts: []Alert{}}

	for _, accident := range reg.Ledger.CurrentAccidents() {
		board.Alerts = append(board.Alerts, WAIRDeadline(accident, asOf, reg.Params))
	}
	board.Alerts = append(board.Alerts, CommitteeAlert(reg.Ledger.CurrentMeetings(), asOf, reg.Params))
	board.Alerts = append(board.Alerts, AnnualReportAlert(asOf.Year-1, reg.AnnualFiledOn(asOf.Year-1), asOf, reg.Params))
	board.Alerts = append(board.Alerts, MedicalAlerts(reg.Workers, asOf, reg.Params)...)

	for _, view := range BuildHazardBoard(reg.Hazards, reg.ClearAreas, reg.Workers, asOf, reg.Params).Rows {
		if view.Overdue > 0 {
			board.Alerts = append(board.Alerts, Alert{
				Level: LevelOverdue, What: "Hazard assessment review", Ref: refOr(view.Ref),
				From: view.AssessedOn, Due: view.ReviewDue, Days: view.Overdue,
				Says:  fmt.Sprintf("Hazard %s in %s: %s", refOr(view.Ref), view.Area, view.Says),
				Basis: view.Basis,
			})
		}
	}

	for _, cert := range reg.Certificates {
		view := ViewCertificate(cert, asOf, reg.Params)
		if !view.Expiring() {
			continue
		}
		level := LevelDue
		switch view.State {
		case CertExpired:
			level = LevelOverdue
		case CertExpiryNotRecorded:
			level = LevelUnknown
		}
		days := view.DaysLeft
		if view.State == CertExpired {
			days = view.DaysElapsed
		}
		board.Alerts = append(board.Alerts, Alert{
			Level: level, What: "Training certificate — " + cert.Tier, Ref: refOr(cert.Ref),
			From: cert.IssuedOn, Due: cert.ExpiresOn, Days: days,
			Says:  fmt.Sprintf("Worker %s, %s: %s", cert.WorkerCode, cert.Tier, view.Says),
			Basis: view.Basis,
		})
	}

	sort.SliceStable(board.Alerts, func(i, j int) bool {
		if rank(board.Alerts[i].Level) != rank(board.Alerts[j].Level) {
			return rank(board.Alerts[i].Level) < rank(board.Alerts[j].Level)
		}
		return board.Alerts[i].Days > board.Alerts[j].Days
	})

	for _, alert := range board.Alerts {
		switch alert.Level {
		case LevelUnknown:
			board.Unknown++
		case LevelOverdue:
			board.Overdue++
		case LevelDue:
			board.Due++
		case LevelDone:
			board.Done++
		case LevelNotApplicable:
			board.NotApplicable++
		}
		if alert.Draft() {
			board.Draft++
		}
	}

	switch {
	case board.Unknown > 0:
		board.Headline = fmt.Sprintf("%d thing(s) THIS TOOL CANNOT ANSWER, %d overdue, %d coming up. An unanswerable row is not a clear one — it is a figure or a record that is missing.", board.Unknown, board.Overdue, board.Due)
	case board.Overdue > 0:
		board.Headline = fmt.Sprintf("%d overdue, %d coming up, from the records and figures in this tool and from nothing else.", board.Overdue, board.Due)
	case len(board.Alerts) == 0:
		board.Headline = "Nothing with a date against it is on the register. That is an empty register, not a clear one."
	default:
		board.Headline = fmt.Sprintf("%d coming up, %d recorded as done. Worked out from the records in this tool; anything not entered cannot appear here.", board.Due, board.Done)
	}
	if board.Draft > 0 {
		board.Headline += fmt.Sprintf(" %d of these rest on a figure that has not been confirmed against the rules in force and are stamped DRAFT.", board.Draft)
	}
	return board
}
