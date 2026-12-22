package osh

import (
	"fmt"
	"sort"
	"strings"
)

// Certificate is one OSH training certificate held by one worker.
//
// The hours and the expiry are what is written on the paper, not what this tool
// thinks they should be. The tool compares them against the figures the
// operator recorded from the standard; it never corrects the certificate.
type Certificate struct {
	// Ref is the certificate number or the shop's own reference.
	Ref string `json:"ref"`
	// WorkerCode links to Worker.Code. Nothing here holds a worker's name.
	WorkerCode string `json:"workerCode"`
	// Tier is the training tier, matched against the tier named in the
	// requirement table row that applies to the shop.
	Tier string `json:"tier"`
	// Hours is the number of hours printed on the certificate. Zero means not
	// recorded — never zero hours of training.
	Hours int `json:"hours"`
	// Provider is the training organisation. The standards require an
	// accredited one; whether this provider is accredited is a fact about the
	// provider that this tool cannot check and does not claim to.
	Provider string `json:"provider"`
	// IssuedOn is zero when not recorded.
	IssuedOn Date `json:"issuedOn"`
	// ExpiresOn is the expiry printed on the certificate. Zero means NOT
	// RECORDED, which is a different thing from NoExpiry.
	ExpiresOn Date `json:"expiresOn"`
	// NoExpiry records that this certificate carries no expiry, deliberately
	// and with a reason. Without this flag a zero ExpiresOn is a gap, not a
	// certificate that lasts forever.
	NoExpiry       bool   `json:"noExpiry"`
	NoExpiryReason string `json:"noExpiryReason"`
	Note           string `json:"note"`
}

// Validate checks a certificate before it goes on the register.
func (c *Certificate) Validate() error {
	c.Ref = clip(c.Ref, 120)
	c.WorkerCode = clip(c.WorkerCode, 64)
	c.Tier = clip(c.Tier, 200)
	c.Provider = clip(c.Provider, 200)
	c.Note = clip(c.Note, MaxTextLen)
	c.NoExpiryReason = clip(c.NoExpiryReason, MaxTextLen)
	if c.WorkerCode == "" {
		return fmt.Errorf("a certificate has to belong to a worker code")
	}
	if c.Tier == "" {
		return fmt.Errorf("certificate %s: which training is it for? Use the tier named in your requirement table", refOr(c.Ref))
	}
	if c.Hours < 0 || c.Hours > MaxParamValue {
		return fmt.Errorf("certificate %s: %d hours is outside the range this tool will accept", refOr(c.Ref), c.Hours)
	}
	if !c.IssuedOn.Zero() && !c.ExpiresOn.Zero() && c.ExpiresOn.Before(c.IssuedOn) {
		return fmt.Errorf("certificate %s: it expires on %s, before it was issued on %s", refOr(c.Ref), c.ExpiresOn, c.IssuedOn)
	}
	if c.NoExpiry && !c.ExpiresOn.Zero() {
		return fmt.Errorf("certificate %s: it cannot both carry an expiry date and be marked as having none", refOr(c.Ref))
	}
	if c.NoExpiry && strings.TrimSpace(c.NoExpiryReason) == "" {
		return fmt.Errorf("certificate %s: marking a certificate as never expiring needs a reason — otherwise a missing expiry date reads as a certificate that lasts forever", refOr(c.Ref))
	}
	return nil
}

func refOr(ref string) string {
	if strings.TrimSpace(ref) == "" {
		return "(no reference)"
	}
	return ref
}

// CertState is what this tool can say about one certificate on a day.
type CertState string

const (
	// CertExpired: the expiry date has passed. The view carries how many days
	// ago, never a days-left figure.
	CertExpired CertState = "expired"
	// CertExpiring: still valid, and inside this tool's own warning lead.
	CertExpiring CertState = "expiring"
	// CertValid: still valid, outside the warning lead.
	CertValid CertState = "valid"
	// CertNoExpiry: deliberately recorded as carrying no expiry, with a
	// reason.
	CertNoExpiry CertState = "no-expiry"
	// CertExpiryNotRecorded: no expiry date on the register and no deliberate
	// mark that there is none. The tool cannot say whether it is current.
	CertExpiryNotRecorded CertState = "expiry-not-recorded"
)

// CertView is one certificate as the board shows it.
type CertView struct {
	Certificate
	State CertState `json:"state"`
	// DaysLeft is set only while the certificate is still valid. An expired
	// certificate leaves it at zero and reports DaysElapsed instead, so that
	// "expired" can never be rendered as "0 days left".
	DaysLeft int `json:"daysLeft"`
	// DaysElapsed is how long ago it expired, set only for CertExpired.
	DaysElapsed int `json:"daysElapsed"`
	// HoursSays compares the hours on the paper with the figure recorded from
	// the standard, and says plainly when there is no figure to compare with.
	HoursSays string `json:"hoursSays"`
	// Says is the one sentence for this row.
	Says string `json:"says"`
	// Basis names the figures this row's judgement rests on.
	Basis Basis `json:"basis"`
}

// Expiring reports whether the row needs the operator's attention now.
func (v CertView) Expiring() bool {
	return v.State == CertExpired || v.State == CertExpiring || v.State == CertExpiryNotRecorded
}

// ViewCertificate works out where one certificate stands on a day.
//
// A certificate is valid through the whole of its expiry date, so the expiry
// day itself reads nought days left and is NOT expired; the day after, it is
// expired and reads how long ago. The two are never conflated: an expired
// certificate has no days-left figure at all.
//
// Where the certificate carries no printed expiry but the operator has recorded
// a validity period from the standard, the expiry is worked out from the issue
// date and the row says so — and because that rests on an unconfirmed figure
// while the figure is unconfirmed, the row is DRAFT.
func ViewCertificate(cert Certificate, asOf Date, params Params) CertView {
	leadDays := params.Int(KeyAlertLeadDays)
	validity := params.Int(KeyCertValidityYears)

	view := CertView{Certificate: cert}
	expires := cert.ExpiresOn
	derived := false
	if expires.Zero() && !cert.NoExpiry && validity > 0 && !cert.IssuedOn.Zero() {
		// ExpiryFrom: issued 1 Jan valid one year runs through 31 Dec.
		anniversary := AddYears(cert.IssuedOn, validity)
		if anniversary.Day == cert.IssuedOn.Day {
			anniversary = AddDays(anniversary, -1)
		}
		expires = anniversary
		derived = true
	}

	basisKeys := []string{KeyAlertLeadDays}
	if derived {
		basisKeys = append([]string{KeyCertValidityYears}, basisKeys...)
	}
	// The hours comparison rests on whichever tier figure the operator
	// recorded; both are named so an alert can be audited either way.
	basisKeys = append(basisKeys, KeyOfficerTrainingHours, KeyWorkerTrainingHours)
	view.Basis = params.BasisFor(basisKeys...)

	switch {
	case cert.NoExpiry:
		view.State = CertNoExpiry
		view.Says = "recorded as carrying no expiry: " + cert.NoExpiryReason
	case expires.Zero():
		view.State = CertExpiryNotRecorded
		view.Says = "no expiry date recorded, and no reason recorded for there being none. This tool cannot say whether this certificate is current — that is a gap in the record, not a current certificate."
	default:
		days := DaysBetween(asOf, expires)
		switch {
		case days < 0:
			view.State = CertExpired
			view.DaysElapsed = -days
			view.Says = fmt.Sprintf("EXPIRED on %s, %s ago", expires, Days(-days))
		case leadDays > 0 && days <= leadDays:
			view.State = CertExpiring
			view.DaysLeft = days
			view.Says = fmt.Sprintf("expires %s, %s left", expires, Days(days))
		default:
			view.State = CertValid
			view.DaysLeft = days
			view.Says = fmt.Sprintf("valid to %s, %s left", expires, Days(days))
		}
		if derived {
			view.Says += fmt.Sprintf(" — expiry worked out from the issue date and the %d-year validity you recorded, not from a date printed on the certificate", validity)
		}
	}

	view.HoursSays = hoursSays(cert, params)
	return view
}

// hoursSays compares the hours on the paper with the figure recorded from the
// standard. With no figure recorded it says exactly that, and never that the
// hours are fine.
func hoursSays(cert Certificate, params Params) string {
	required := params.Int(KeyOfficerTrainingHours)
	key := KeyOfficerTrainingHours
	if !strings.Contains(strings.ToLower(cert.Tier), "officer") {
		required = params.Int(KeyWorkerTrainingHours)
		key = KeyWorkerTrainingHours
	}
	item, _ := params.Find(key)
	switch {
	case cert.Hours == 0 && required == 0:
		return "no hours recorded on this certificate, and no required figure recorded either. Nothing has been checked."
	case cert.Hours == 0:
		return fmt.Sprintf("no hours recorded on this certificate; %s is %d. Nothing has been checked.", item.Label, required)
	case required == 0:
		return fmt.Sprintf("%d hours on the certificate; %s is not recorded, so this tool has not checked it against anything.", cert.Hours, item.Label)
	case cert.Hours < required:
		return fmt.Sprintf("%d hours on the certificate, against the %d you recorded for %s. SHORT by %d. %s", cert.Hours, required, item.Label, required-cert.Hours, confirmNote(item))
	default:
		return fmt.Sprintf("%d hours on the certificate, against the %d you recorded for %s. %s", cert.Hours, required, item.Label, confirmNote(item))
	}
}

func confirmNote(item Param) string {
	if item.WrongOrder() {
		return "That figure was " + wrongOrderSays(item.Order) + ", so this comparison is DRAFT."
	}
	if item.Confirmed {
		return "That figure is confirmed against " + sourceOr(item.Source) + "."
	}
	return "That figure is NOT CONFIRMED against the standard, so this comparison is DRAFT."
}

// TrainingRow is one worker against one required training tier.
type TrainingRow struct {
	WorkerCode string   `json:"workerCode"`
	WorkerName string   `json:"workerName"`
	Tier       string   `json:"tier"`
	Presence   Presence `json:"presence"`
	// Reason is filled for NotApplicable.
	Reason string `json:"reason"`
	// Cert is the certificate found, if any.
	Cert *CertView `json:"cert,omitempty"`
	Says string    `json:"says"`
}

// TrainingBoard is the roll-up across workers and tiers, with "not recorded"
// as its own visible bucket.
type TrainingBoard struct {
	AsOf  Date          `json:"asOf"`
	Tiers []string      `json:"tiers"`
	Rows  []TrainingRow `json:"rows"`
	Tally Tally         `json:"tally"`
	// Certs counts the certificates on the register by state, so an expired
	// one cannot hide inside a "trained" total.
	Expired           int    `json:"expired"`
	Expiring          int    `json:"expiring"`
	ExpiryNotRecorded int    `json:"expiryNotRecorded"`
	Says              string `json:"says"`
	Basis             Basis  `json:"basis"`
}

// BuildTrainingBoard pairs every active worker with every tier the requirement
// set names, and reports the three states.
//
// With no tier named — because the requirement table is empty or unconfirmed —
// the board says it does not know which training is required, rather than
// showing an empty, reassuring table.
func BuildTrainingBoard(workers []Worker, certs []Certificate, tiers []string, asOf Date, params Params) TrainingBoard {
	board := TrainingBoard{AsOf: asOf, Tiers: tiers, Rows: []TrainingRow{}}
	board.Basis = params.BasisFor(KeyCertValidityYears, KeyOfficerTrainingHours, KeyWorkerTrainingHours, KeyAlertLeadDays)

	byWorker := map[string][]Certificate{}
	for _, cert := range certs {
		byWorker[cert.WorkerCode] = append(byWorker[cert.WorkerCode], cert)
	}

	// Count certificate states across the whole register, not only the rows
	// matched to a tier — a certificate for a tier nobody required is still a
	// certificate that can expire.
	for _, cert := range certs {
		switch ViewCertificate(cert, asOf, params).State {
		case CertExpired:
			board.Expired++
		case CertExpiring:
			board.Expiring++
		case CertExpiryNotRecorded:
			board.ExpiryNotRecorded++
		}
	}

	if len(tiers) == 0 {
		board.Says = "Which training is required is not recorded: the requirement table names no training tier for this shop. This tool therefore cannot pair workers against required training, and shows no rows. NO ROWS HERE MEANS NO REQUIREMENT IS RECORDED — it does not mean no training is required."
		return board
	}

	active := make([]Worker, 0, len(workers))
	for _, w := range workers {
		if w.ActiveOn(asOf) {
			active = append(active, w)
		}
	}
	sort.SliceStable(active, func(i, j int) bool { return active[i].Code < active[j].Code })

	for _, w := range active {
		for _, tier := range tiers {
			row := TrainingRow{WorkerCode: w.Code, WorkerName: w.Name, Tier: tier}
			if reason, ok := w.NotApplicable[tier]; ok {
				row.Presence = NotApplicable
				row.Reason = reason
				row.Says = "recorded as not applicable: " + reason
				board.Rows = append(board.Rows, row)
				board.Tally.Count(NotApplicable)
				continue
			}
			best, found := bestCertificate(byWorker[w.Code], tier, asOf, params)
			if !found {
				row.Presence = NotRecorded
				row.Says = "NO TRAINING RECORD for this tier. That is a gap in this tool's records. It is not a finding that this worker is untrained, and it is not a finding that the training was not needed."
				board.Rows = append(board.Rows, row)
				board.Tally.Count(NotRecorded)
				continue
			}
			row.Presence = Recorded
			row.Cert = &best
			row.Says = best.Says
			board.Rows = append(board.Rows, row)
			board.Tally.Count(Recorded)
		}
	}

	board.Says = board.Tally.Says("worker/training pairings")
	if board.Expired > 0 || board.ExpiryNotRecorded > 0 {
		board.Says += fmt.Sprintf(" Separately, of %d certificate(s) on the register, %d have EXPIRED and %d have no expiry date recorded.", len(certs), board.Expired, board.ExpiryNotRecorded)
	}
	return board
}

// bestCertificate picks the certificate for a tier that leaves the worker best
// placed: a valid one over an expired one, and the latest expiry among valid
// ones. An expired certificate is still returned when it is all there is —
// reporting "no record" for a worker whose expired certificate is on file would
// be its own kind of lie.
func bestCertificate(certs []Certificate, tier string, asOf Date, params Params) (CertView, bool) {
	var best CertView
	found := false
	rank := func(state CertState) int {
		switch state {
		case CertNoExpiry:
			return 4
		case CertValid:
			return 3
		case CertExpiring:
			return 2
		case CertExpiryNotRecorded:
			return 1
		default: // CertExpired — the worst, but still a record
			return 0
		}
	}
	for _, cert := range certs {
		if !strings.EqualFold(strings.TrimSpace(cert.Tier), strings.TrimSpace(tier)) {
			continue
		}
		view := ViewCertificate(cert, asOf, params)
		if !found {
			best, found = view, true
			continue
		}
		if rank(view.State) > rank(best.State) ||
			(rank(view.State) == rank(best.State) && view.ExpiresOn.After(best.ExpiresOn)) {
			best = view
		}
	}
	return best, found
}
