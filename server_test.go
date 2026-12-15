package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/dole-osh-compliance-pack-ra-11058/internal/osh"
)

var testClock = time.Date(2026, time.March, 1, 9, 0, 0, 0, time.UTC)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	ui := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!DOCTYPE html><title>t</title>")}}
	server := NewServer(store, ui)
	server.now = func() time.Time { return testClock }
	server.today = func() osh.Date { return osh.MustParseDate("2026-03-01") }
	return server
}

func do(t *testing.T, server *Server, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	request := httptest.NewRequest(method, path, reader)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, request)
	return recorder
}

func decode[T any](t *testing.T, recorder *httptest.ResponseRecorder) T {
	t.Helper()
	if recorder.Code != http.StatusOK {
		t.Fatalf("status %d: %s", recorder.Code, recorder.Body.String())
	}
	var out T
	if err := json.Unmarshal(recorder.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v — body %s", err, recorder.Body.String())
	}
	return out
}

func TestStateShipsEverythingUnconfirmed(t *testing.T) {
	server := newTestServer(t)
	state := decode[stateResponse](t, do(t, server, "GET", "/api/state", nil))

	if state.Today.String() != "2026-03-01" {
		t.Errorf("Today = %s", state.Today)
	}
	if len(state.Params.Table.Bands) != 0 {
		t.Error("the requirement table ships empty")
	}
	if !strings.Contains(state.Banner, "THIS IS NOT A DOLE-PRESCRIBED FORM") {
		t.Error("the interface is given the banner so it can show it")
	}
	if len(state.RiskClasses) != 3 || len(state.WAIRFrom) != 2 {
		t.Errorf("the option lists must reach the interface, got %v / %v", state.RiskClasses, state.WAIRFrom)
	}
	if len(state.Acts) != 2 {
		t.Error("the named instruments must reach the interface")
	}
	if len(state.Programme.Sections) == 0 {
		t.Error("the template must reach the interface")
	}
}

func TestSecurityHeadersAreSetOnEveryResponse(t *testing.T) {
	server := newTestServer(t)
	recorder := do(t, server, "GET", "/api/state", nil)
	for header, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"Referrer-Policy":        "no-referrer",
		"Cache-Control":          "no-store",
	} {
		if got := recorder.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
}

func TestThereIsNoRouteThatEditsOrDeletesALedgerEntry(t *testing.T) {
	server := newTestServer(t)
	// Append one so there is something to try to tamper with.
	entry := decode[osh.Entry](t, do(t, server, "POST", "/api/entry", entryRequest{
		Kind: osh.KindAccident, RecordedBy: "me",
		Accident: &osh.Accident{Ref: "A1", OccurredOn: osh.MustParseDate("2026-02-10"), Category: "injury", WorkerCode: "W1"},
	}))
	if entry.Seq != 1 {
		t.Fatalf("Seq = %d", entry.Seq)
	}

	for _, attempt := range []struct{ method, path string }{
		{"PUT", "/api/entry"},
		{"DELETE", "/api/entry"},
		{"PATCH", "/api/entry"},
		{"DELETE", "/api/entry?seq=1"},
	} {
		recorder := do(t, server, attempt.method, attempt.path, nil)
		if recorder.Code == http.StatusOK {
			t.Errorf("%s %s was served; the ledger has no edit or delete path", attempt.method, attempt.path)
		}
	}
}

func TestAppendedEntryTakesItsRecordingTimeFromTheServerClock(t *testing.T) {
	server := newTestServer(t)
	entry := decode[osh.Entry](t, do(t, server, "POST", "/api/entry", entryRequest{
		Kind: osh.KindMeeting, RecordedBy: "me",
		Meeting: &osh.Meeting{Ref: "M1", HeldOn: osh.MustParseDate("2026-02-20"), Minutes: "folder", MinutesFiled: true},
	}))
	if !entry.RecordedAt.Equal(testClock) {
		t.Fatalf("RecordedAt = %s, want the server's clock", entry.RecordedAt)
	}
}

func TestACorrectionGoesThroughTheAppendRoute(t *testing.T) {
	server := newTestServer(t)
	if code := do(t, server, "POST", "/api/entry", entryRequest{
		Kind: osh.KindAccident, Accident: &osh.Accident{Ref: "A1", OccurredOn: osh.MustParseDate("2026-02-10"), Category: "injury"},
	}).Code; code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	// Without a reason, refused.
	bad := do(t, server, "POST", "/api/entry", entryRequest{
		Kind: osh.KindAccident, Supersedes: 1,
		Accident: &osh.Accident{Ref: "A1", OccurredOn: osh.MustParseDate("2026-02-11"), Category: "injury"},
	})
	if bad.Code == http.StatusOK {
		t.Error("a correction with no reason must be refused")
	}
	// With one, accepted, and both entries stay.
	good := do(t, server, "POST", "/api/entry", entryRequest{
		Kind: osh.KindAccident, Supersedes: 1, Reason: "the shift log shows the 11th",
		Accident: &osh.Accident{Ref: "A1", OccurredOn: osh.MustParseDate("2026-02-11"), Category: "injury"},
	})
	if good.Code != http.StatusOK {
		t.Fatalf("status %d: %s", good.Code, good.Body.String())
	}

	ledger := decode[ledgerResponse](t, do(t, server, "GET", "/api/ledger", nil))
	if len(ledger.Entries) != 2 {
		t.Fatalf("both entries stay, got %d", len(ledger.Entries))
	}
	if len(ledger.Accidents) != 1 || ledger.Accidents[0].OccurredOn.String() != "2026-02-11" {
		t.Fatalf("the derived view must be the corrected record, got %+v", ledger.Accidents)
	}
	if ledger.Superseded["1"] != 2 {
		t.Errorf("the interface must be told which entry was corrected, got %v", ledger.Superseded)
	}

	chain := decode[[]osh.Entry](t, do(t, server, "GET", "/api/chain?seq=1", nil))
	if len(chain) != 2 {
		t.Errorf("chain = %d entries", len(chain))
	}
	if do(t, server, "GET", "/api/chain?seq=99", nil).Code != http.StatusNotFound {
		t.Error("a chain for an entry that is not there must be a 404, not an empty success")
	}
}

func TestParameterRoundTripThroughTheAPI(t *testing.T) {
	server := newTestServer(t)

	// Confirming without a source is refused at the API boundary too.
	if do(t, server, "PUT", "/api/param", paramRequest{
		Key: osh.KeyWAIRWindowDays, Value: 30, Confirmed: true,
	}).Code == http.StatusOK {
		t.Error("confirming without a source must be refused")
	}

	state := decode[stateResponse](t, do(t, server, "PUT", "/api/param", paramRequest{
		Key: osh.KeyWAIRWindowDays, Value: 30, Source: "DO 198-18, my own copy", Confirmed: true, ConfirmedBy: "R. Cruz",
	}))
	item, ok := state.Params.Find(osh.KeyWAIRWindowDays)
	if !ok || item.Value != 30 || !item.Confirmed || item.ConfirmedOn.String() != "2026-03-01" {
		t.Fatalf("the figure did not round trip: %+v", item)
	}

	// An unknown option on a choice parameter is refused server-side, so a
	// select that submits its own label text cannot slip through.
	if do(t, server, "PUT", "/api/param", paramRequest{
		Key: osh.KeyWAIRCountFrom, Choice: "— choose —", Source: "x",
	}).Code == http.StatusOK {
		t.Error("an unknown option must be refused server-side")
	}
}

func TestUnknownFieldsInABodyAreRefused(t *testing.T) {
	server := newTestServer(t)
	request := httptest.NewRequest("PUT", "/api/param", strings.NewReader(`{"key":"report.wair.days","value":30,"sneaky":true}`))
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, request)
	if recorder.Code == http.StatusOK {
		t.Error("a body carrying a field this build does not know must be refused rather than half-applied")
	}
}

func TestOverviewIsDraftUntilEverythingIsConfirmed(t *testing.T) {
	server := newTestServer(t)
	overview := decode[osh.Overview](t, do(t, server, "GET", "/api/overview", nil))
	if !overview.Draft {
		t.Fatal("a fresh register is DRAFT throughout")
	}
	if len(overview.Gaps) == 0 {
		t.Fatal("and all gap")
	}
	if overview.Requirement.Known {
		t.Error("with no table the requirement set is not known")
	}
}

func TestAsOfLetsTheOperatorLookAhead(t *testing.T) {
	server := newTestServer(t)
	overview := decode[osh.Overview](t, do(t, server, "GET", "/api/overview?asOf=2027-01-01", nil))
	if overview.AsOf.String() != "2027-01-01" {
		t.Errorf("AsOf = %s", overview.AsOf)
	}
	if do(t, server, "GET", "/api/overview?asOf=2026-02-30", nil).Code != http.StatusBadRequest {
		t.Error("an impossible date must be refused")
	}
}

func TestWorkerAndCertificateRoundTrip(t *testing.T) {
	server := newTestServer(t)
	worker := decode[osh.Worker](t, do(t, server, "PUT", "/api/worker", osh.Worker{
		Code: "W1", Name: "Juan dela Cruz", Role: "welder", Area: "fabrication",
		HiredOn: osh.MustParseDate("2024-01-01"), SafetyOfficer: true,
	}))
	if worker.Code != "W1" {
		t.Fatalf("got %+v", worker)
	}

	if do(t, server, "PUT", "/api/certificate", osh.Certificate{
		WorkerCode: "GHOST", Ref: "C1", Tier: "t", NoExpiry: true, NoExpiryReason: "r",
	}).Code == http.StatusOK {
		t.Error("a certificate for a worker who is not on the register must be refused")
	}

	cert := decode[osh.Certificate](t, do(t, server, "PUT", "/api/certificate", osh.Certificate{
		WorkerCode: "W1", Ref: "C1", Tier: "safety officer", Hours: 40,
		IssuedOn: osh.MustParseDate("2025-01-01"), ExpiresOn: osh.MustParseDate("2026-02-17"),
	}))
	if cert.Ref != "C1" {
		t.Fatalf("got %+v", cert)
	}

	alerts := decode[osh.AlertBoard](t, do(t, server, "GET", "/api/alerts", nil))
	found := false
	for _, alert := range alerts.Alerts {
		if alert.Ref == "C1" && alert.Level == osh.LevelOverdue && alert.Days == 12 {
			found = true
		}
	}
	if !found {
		t.Errorf("the expired certificate must reach the board as overdue with 12 days elapsed, got %+v", alerts.Alerts)
	}

	if do(t, server, "DELETE", "/api/certificate?workerCode=W1&ref=C1&tier=safety+officer", nil).Code != http.StatusOK {
		t.Error("a mistyped certificate is replaced or removed")
	}
	if do(t, server, "DELETE", "/api/worker?code=NOPE", nil).Code != http.StatusNotFound {
		t.Error("removing a worker who is not there is a 404")
	}
}

func TestProgrammeDownloadCarriesTheBannerAndNoIdentifyingFilename(t *testing.T) {
	server := newTestServer(t)
	if code := do(t, server, "PUT", "/api/establishment", osh.Establishment{
		Name: "Mabuhay Fabrication Works", RiskClass: "medium",
	}).Code; code != http.StatusOK {
		t.Fatalf("status %d", code)
	}

	recorder := do(t, server, "GET", "/api/programme.txt", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status %d", recorder.Code)
	}
	body := recorder.Body.String()
	if !strings.HasPrefix(strings.TrimSpace(strings.SplitN(body, "\n", 2)[0]), "=") {
		t.Error("the document opens with the banner rule")
	}
	if !strings.Contains(body, "THIS IS NOT A DOLE-PRESCRIBED FORM") {
		t.Error("the downloaded document must carry the banner")
	}
	if !strings.Contains(body, "Mabuhay Fabrication Works") {
		t.Error("the establishment's own name belongs inside the document")
	}
	disposition := recorder.Header().Get("Content-Disposition")
	if !strings.Contains(disposition, "osh-programme-template.txt") {
		t.Errorf("Content-Disposition = %q", disposition)
	}
	if strings.Contains(strings.ToLower(disposition), "mabuhay") {
		t.Error("the establishment's name must not travel in a filename")
	}
}

func TestExportServesCSVWithAGenericFilename(t *testing.T) {
	server := newTestServer(t)
	recorder := do(t, server, "GET", "/api/export.csv?kind=parameters", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status %d", recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/csv") {
		t.Errorf("Content-Type = %q", got)
	}
	if !strings.Contains(recorder.Header().Get("Content-Disposition"), "osh-parameters.csv") {
		t.Errorf("Content-Disposition = %q", recorder.Header().Get("Content-Disposition"))
	}
	if !strings.Contains(recorder.Body.String(), "key,figure,value") {
		t.Errorf("body = %q", recorder.Body.String())
	}
	if do(t, server, "GET", "/api/export.csv?kind=everything", nil).Code != http.StatusBadRequest {
		t.Error("an unknown export must be a 400, not an empty file")
	}
}

func TestCrossingThroughTheAPI(t *testing.T) {
	server := newTestServer(t)
	if code := do(t, server, "PUT", "/api/table", tableRequest{
		Bands: []osh.Band{
			{MinWorkers: 1, MaxWorkers: 9, RiskClass: "low", SafetyOfficers: 1, TrainingTier: "worker orientation"},
			{MinWorkers: 10, MaxWorkers: 50, RiskClass: "low", SafetyOfficers: 2, CommitteeMembers: 4, TrainingTier: "worker orientation, safety officer"},
		},
		Source: "DO 198-18, my own copy", Confirmed: true, ConfirmedBy: "R. Cruz",
	}).Code; code != http.StatusOK {
		t.Fatalf("status %d", code)
	}

	note := decode[osh.CrossingNote](t, do(t, server, "GET", "/api/crossing?from=9&to=10&riskClass=low", nil))
	if !note.Changes {
		t.Fatalf("9 to 10 crosses the boundary: %+v", note)
	}
	if !strings.Contains(strings.Join(note.Detail, "; "), "safety officers: 1 becomes 2") {
		t.Errorf("detail = %v", note.Detail)
	}
	if do(t, server, "GET", "/api/crossing?from=x&to=10", nil).Code != http.StatusBadRequest {
		t.Error("a non-numeric count must be refused")
	}
}

func TestOverlappingTableIsRefusedAtTheAPIBoundary(t *testing.T) {
	server := newTestServer(t)
	recorder := do(t, server, "PUT", "/api/table", tableRequest{
		Bands: []osh.Band{
			{MinWorkers: 1, MaxWorkers: 20, RiskClass: "low", SafetyOfficers: 1},
			{MinWorkers: 10, MaxWorkers: 50, RiskClass: "low", SafetyOfficers: 2},
		},
		Source: "x",
	})
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status %d: %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "must not overlap") {
		t.Errorf("body = %s", recorder.Body.String())
	}
}

func TestSectionRoundTripAndShippedSectionCannotBeDeleted(t *testing.T) {
	server := newTestServer(t)
	state := decode[stateResponse](t, do(t, server, "PUT", "/api/section", osh.Section{
		Key: "policy", Heading: "Safety and health policy", Content: "We will keep this workshop safe.",
	}))
	section, _, ok := state.Programme.Find("policy")
	if !ok || section.Content == "" {
		t.Fatalf("the section did not round trip: %+v", section)
	}
	if section.Mark() != "UNVERIFIED" {
		t.Errorf("mark = %q", section.Mark())
	}
	if do(t, server, "DELETE", "/api/section?key=policy", nil).Code == http.StatusOK {
		t.Error("a shipped section is excluded with a reason, not deleted")
	}
}

func TestAnnualFilingRoundTrip(t *testing.T) {
	server := newTestServer(t)
	state := decode[stateResponse](t, do(t, server, "PUT", "/api/annual", annualRequest{Year: 2025, FiledOn: "2026-01-20"}))
	if state.AnnualFilings["2025"] != "2026-01-20" {
		t.Fatalf("got %v", state.AnnualFilings)
	}
	if do(t, server, "PUT", "/api/annual", annualRequest{Year: 2025, FiledOn: "2026-09-01"}).Code == http.StatusOK {
		t.Error("a filing in the future must be refused")
	}
	state = decode[stateResponse](t, do(t, server, "PUT", "/api/annual", annualRequest{Year: 2025, FiledOn: ""}))
	if _, ok := state.AnnualFilings["2025"]; ok {
		t.Error("clearing a filing restores not-recorded")
	}
}

func TestHazardAndClearAreaRoundTrip(t *testing.T) {
	server := newTestServer(t)
	if do(t, server, "PUT", "/api/hazard", osh.Hazard{Area: "press shop"}).Code == http.StatusOK {
		t.Error("a hazard with nothing said about it must be refused")
	}
	hazard := decode[osh.Hazard](t, do(t, server, "PUT", "/api/hazard", osh.Hazard{
		Area: "press shop", Description: "unguarded flywheel",
	}))
	if hazard.Ref == "" {
		t.Error("a hazard gets a reference so it can be corrected later")
	}

	board := decode[osh.HazardBoard](t, do(t, server, "GET", "/api/hazards", nil))
	if board.Tally.NotRecorded != 1 {
		t.Fatalf("tally = %+v; a hazard with no assessment is not assessed", board.Tally)
	}

	if do(t, server, "PUT", "/api/clear-area", osh.ClearArea{Area: "store"}).Code == http.StatusOK {
		t.Error("a nothing-found finding needs a date and a name")
	}
	if do(t, server, "PUT", "/api/clear-area", osh.ClearArea{
		Area: "store", AssessedOn: osh.MustParseDate("2026-01-10"), AssessedBy: "R. Cruz",
	}).Code != http.StatusOK {
		t.Error("a complete nothing-found finding should save")
	}

	if do(t, server, "DELETE", "/api/hazard?ref="+hazard.Ref, nil).Code != http.StatusOK {
		t.Error("a hazard entered by mistake can be removed")
	}
}

func TestTrainingBoardThroughTheAPI(t *testing.T) {
	server := newTestServer(t)
	board := decode[osh.TrainingBoard](t, do(t, server, "GET", "/api/training", nil))
	if len(board.Rows) != 0 {
		t.Fatal("with no requirement table there is no tier to pair against")
	}
	if !strings.Contains(board.Says, "NO ROWS HERE MEANS NO REQUIREMENT IS RECORDED") {
		t.Errorf("got %q", board.Says)
	}
}

func TestTheInterfaceIsServedFromTheBinary(t *testing.T) {
	server := newTestServer(t)
	recorder := do(t, server, "GET", "/", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "<!DOCTYPE html>") {
		t.Errorf("body = %q", recorder.Body.String())
	}
}
