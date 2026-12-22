package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/dole-osh-compliance-pack-ra-11058/internal/osh"
)

// maxBodyBytes caps every request body.
const maxBodyBytes = 4 << 20 // 4 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin involved and
// no outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	// now and today are injected so the tests can fix the clock. The ledger's
	// recording time comes from here and from nothing a caller sends.
	now   func() time.Time
	today func() osh.Date
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{
		store: store,
		ui:    ui,
		mux:   http.NewServeMux(),
		now:   time.Now,
		today: osh.Today,
	}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A local tool still sets the headers that stop a stray page in another
	// tab from reading somebody's medical dates.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/overview", s.handleOverview)
	s.mux.HandleFunc("GET /api/requirements", s.handleRequirements)
	s.mux.HandleFunc("GET /api/crossing", s.handleCrossing)
	s.mux.HandleFunc("GET /api/training", s.handleTraining)
	s.mux.HandleFunc("GET /api/hazards", s.handleHazards)
	s.mux.HandleFunc("GET /api/alerts", s.handleAlerts)
	s.mux.HandleFunc("GET /api/ledger", s.handleLedger)
	s.mux.HandleFunc("GET /api/chain", s.handleChain)
	s.mux.HandleFunc("GET /api/programme.txt", s.handleProgramme)
	s.mux.HandleFunc("GET /api/export.csv", s.handleExport)

	s.mux.HandleFunc("PUT /api/establishment", s.handlePutEstablishment)
	s.mux.HandleFunc("PUT /api/param", s.handlePutParam)
	s.mux.HandleFunc("PUT /api/table", s.handlePutTable)
	s.mux.HandleFunc("POST /api/check-again", s.handleCheckAgain)
	s.mux.HandleFunc("PUT /api/worker", s.handlePutWorker)
	s.mux.HandleFunc("DELETE /api/worker", s.handleDeleteWorker)
	s.mux.HandleFunc("PUT /api/certificate", s.handlePutCertificate)
	s.mux.HandleFunc("DELETE /api/certificate", s.handleDeleteCertificate)
	s.mux.HandleFunc("PUT /api/hazard", s.handlePutHazard)
	s.mux.HandleFunc("DELETE /api/hazard", s.handleDeleteHazard)
	s.mux.HandleFunc("PUT /api/clear-area", s.handlePutClearArea)
	s.mux.HandleFunc("POST /api/entry", s.handleAppendEntry)
	s.mux.HandleFunc("PUT /api/section", s.handlePutSection)
	s.mux.HandleFunc("DELETE /api/section", s.handleDeleteSection)
	s.mux.HandleFunc("PUT /api/annual", s.handlePutAnnual)
}

// ---------- reads ----------

type stateResponse struct {
	Today         osh.Date          `json:"today"`
	DataFile      string            `json:"dataFile"`
	Establishment osh.Establishment `json:"establishment"`
	Params        osh.Params        `json:"params"`
	Workers       []osh.Worker      `json:"workers"`
	Certificates  []osh.Certificate `json:"certificates"`
	Hazards       []osh.Hazard      `json:"hazards"`
	ClearAreas    []osh.ClearArea   `json:"clearAreas"`
	Programme     osh.Program       `json:"programme"`
	AnnualFilings map[string]string `json:"annualFilings"`
	RiskClasses   []string          `json:"riskClasses"`
	Categories    []string          `json:"categories"`
	WAIRFrom      []string          `json:"wairFrom"`
	Banner        string            `json:"banner"`
	Acts          []string          `json:"acts"`
	// Outdated is what was confirmed against the replaced DO 198-18.
	Outdated []osh.Outdated `json:"outdated"`
	CSHPNote string         `json:"cshpNote"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:         s.today(),
		DataFile:      s.store.Path(),
		Workers:       []osh.Worker{},
		Certificates:  []osh.Certificate{},
		Hazards:       []osh.Hazard{},
		ClearAreas:    []osh.ClearArea{},
		AnnualFilings: map[string]string{},
		RiskClasses:   osh.RiskClasses,
		Categories:    osh.AccidentCategories,
		WAIRFrom:      []string{osh.WAIRFromIncident, osh.WAIRFromMonthEnd},
		Banner:        osh.TemplateBanner,
		Acts:          []string{osh.ActName, osh.DOName},
		CSHPNote:      osh.CSHPNote,
	}
	s.store.Read(func(reg *osh.Register) {
		out.Establishment = reg.Establishment
		out.Params = reg.Params
		out.Workers = append(out.Workers, reg.Workers...)
		out.Certificates = append(out.Certificates, reg.Certificates...)
		out.Hazards = append(out.Hazards, reg.Hazards...)
		out.ClearAreas = append(out.ClearAreas, reg.ClearAreas...)
		out.Programme = reg.Program
		out.Outdated = reg.Outdated()
		for year, filed := range reg.AnnualFilings {
			out.AnnualFilings[strconv.Itoa(year)] = filed.String()
		}
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	asOf, err := s.asOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out osh.Overview
	s.store.Read(func(reg *osh.Register) { out = reg.Summarise(asOf) })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleRequirements(w http.ResponseWriter, r *http.Request) {
	asOf, err := s.asOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out osh.RequirementSet
	s.store.Read(func(reg *osh.Register) { out = reg.RequirementSetOn(asOf) })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCrossing(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	from, err := intParam(query.Get("from"), "from")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	to, err := intParam(query.Get("to"), "to")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out osh.CrossingNote
	s.store.Read(func(reg *osh.Register) {
		class := reg.Establishment.RiskClass
		if asked := strings.TrimSpace(query.Get("riskClass")); asked != "" {
			class = asked
		}
		out = osh.Crossing(from, to, class, reg.Params)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleTraining(w http.ResponseWriter, r *http.Request) {
	asOf, err := s.asOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out osh.TrainingBoard
	s.store.Read(func(reg *osh.Register) {
		out = osh.BuildTrainingBoard(reg.Workers, reg.Certificates, reg.RequirementSetOn(asOf).Tiers, asOf, reg.Params)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleHazards(w http.ResponseWriter, r *http.Request) {
	asOf, err := s.asOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out osh.HazardBoard
	s.store.Read(func(reg *osh.Register) {
		out = osh.BuildHazardBoard(reg.Hazards, reg.ClearAreas, reg.Workers, asOf, reg.Params)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleAlerts(w http.ResponseWriter, r *http.Request) {
	asOf, err := s.asOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out osh.AlertBoard
	s.store.Read(func(reg *osh.Register) { out = osh.BuildAlertBoard(reg, asOf) })
	writeJSON(w, http.StatusOK, out)
}

type ledgerResponse struct {
	// Entries is the whole ledger, oldest first, corrections included. It is
	// append-only and this is the audit view of it.
	Entries []osh.Entry `json:"entries"`
	// Accidents and Meetings are the DERIVED current views: replayed from the
	// entries every time, never stored.
	Accidents []osh.Accident `json:"accidents"`
	Meetings  []osh.Meeting  `json:"meetings"`
	// Superseded maps an entry sequence to the entry that superseded it, so
	// the interface can mark a corrected row rather than hiding it.
	Superseded map[string]int `json:"superseded"`
}

func (s *Server) handleLedger(w http.ResponseWriter, r *http.Request) {
	out := ledgerResponse{Entries: []osh.Entry{}, Superseded: map[string]int{}}
	s.store.Read(func(reg *osh.Register) {
		out.Entries = append(out.Entries, reg.Ledger.Entries...)
		out.Accidents = reg.Ledger.CurrentAccidents()
		out.Meetings = reg.Ledger.CurrentMeetings()
		for _, entry := range reg.Ledger.Entries {
			if entry.Supersedes != 0 {
				out.Superseded[strconv.Itoa(entry.Supersedes)] = entry.Seq
			}
		}
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleChain(w http.ResponseWriter, r *http.Request) {
	seq, err := intParam(r.URL.Query().Get("seq"), "seq")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var chain []osh.Entry
	s.store.Read(func(reg *osh.Register) { chain = reg.Ledger.Chain(seq) })
	if len(chain) == 0 {
		writeError(w, http.StatusNotFound, fmt.Errorf("entry %d is not in the ledger", seq))
		return
	}
	writeJSON(w, http.StatusOK, chain)
}

func (s *Server) handleProgramme(w http.ResponseWriter, r *http.Request) {
	asOf, err := s.asOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var body string
	s.store.Read(func(reg *osh.Register) { body = reg.Program.Render(asOf) })
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	// No establishment name and no worker identifier in the filename: a
	// filename travels through directory listings, email subjects and backup
	// indexes where nobody expects to find one.
	w.Header().Set("Content-Disposition", `attachment; filename="osh-programme-template.txt"`)
	_, _ = io.WriteString(w, body)
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	asOf, err := s.asOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	kind := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("kind")))
	name, err := osh.ExportName(kind)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var rows [][]string
	var buildErr error
	s.store.Read(func(reg *osh.Register) { rows, buildErr = reg.CSVRows(kind, asOf) })
	if buildErr != nil {
		writeError(w, http.StatusBadRequest, buildErr)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	writer := csv.NewWriter(w)
	// The status line has gone out with the first byte, so a write that fails
	// part-way can only stop. Nothing is lost: an export does not touch the
	// data file.
	_ = writer.WriteAll(rows)
	writer.Flush()
}

// ---------- writes ----------

func (s *Server) handlePutEstablishment(w http.ResponseWriter, r *http.Request) {
	var in osh.Establishment
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *osh.Register) error { return reg.SetEstablishment(in) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

type paramRequest struct {
	Key         string `json:"key"`
	Value       int    `json:"value"`
	Choice      string `json:"choice"`
	Source      string `json:"source"`
	Confirmed   bool   `json:"confirmed"`
	ConfirmedBy string `json:"confirmedBy"`
}

func (s *Server) handlePutParam(w http.ResponseWriter, r *http.Request) {
	var in paramRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	today := s.today()
	if err := s.store.Write(func(reg *osh.Register) error {
		return reg.Params.Set(in.Key, in.Value, in.Choice, in.Source, in.Confirmed, in.ConfirmedBy, today)
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

type tableRequest struct {
	Bands       []osh.Band `json:"bands"`
	Source      string     `json:"source"`
	Confirmed   bool       `json:"confirmed"`
	ConfirmedBy string     `json:"confirmedBy"`
}

func (s *Server) handlePutTable(w http.ResponseWriter, r *http.Request) {
	var in tableRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	today := s.today()
	if err := s.store.Write(func(reg *osh.Register) error {
		return reg.Params.SetTable(in.Bands, in.Source, in.Confirmed, in.ConfirmedBy, today)
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

type checkAgainRequest struct {
	Kind string `json:"kind"`
	Key  string `json:"key"`
}

func (s *Server) handleCheckAgain(w http.ResponseWriter, r *http.Request) {
	var in checkAgainRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	today := s.today()
	if err := s.store.Write(func(reg *osh.Register) error { return reg.CheckAgain(in.Kind, in.Key, today) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handlePutWorker(w http.ResponseWriter, r *http.Request) {
	var in osh.Worker
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved osh.Worker
	if err := s.store.Write(func(reg *osh.Register) error {
		var err error
		saved, err = reg.PutWorker(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteWorker(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if err := s.store.Write(func(reg *osh.Register) error { return reg.RemoveWorker(code) }); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": code})
}

func (s *Server) handlePutCertificate(w http.ResponseWriter, r *http.Request) {
	var in osh.Certificate
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved osh.Certificate
	if err := s.store.Write(func(reg *osh.Register) error {
		var err error
		saved, err = reg.PutCertificate(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteCertificate(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	if err := s.store.Write(func(reg *osh.Register) error {
		return reg.RemoveCertificate(strings.TrimSpace(query.Get("workerCode")), strings.TrimSpace(query.Get("ref")), strings.TrimSpace(query.Get("tier")))
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": query.Get("ref")})
}

func (s *Server) handlePutHazard(w http.ResponseWriter, r *http.Request) {
	var in osh.Hazard
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved osh.Hazard
	if err := s.store.Write(func(reg *osh.Register) error {
		var err error
		saved, err = reg.PutHazard(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteHazard(w http.ResponseWriter, r *http.Request) {
	ref := strings.TrimSpace(r.URL.Query().Get("ref"))
	if err := s.store.Write(func(reg *osh.Register) error { return reg.RemoveHazard(ref) }); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": ref})
}

func (s *Server) handlePutClearArea(w http.ResponseWriter, r *http.Request) {
	var in osh.ClearArea
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved osh.ClearArea
	if err := s.store.Write(func(reg *osh.Register) error {
		var err error
		saved, err = reg.PutClearArea(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

// entryRequest is what the interface sends to append to the ledger. There is
// deliberately no counterpart that edits or deletes one: a correction is a new
// entry with Supersedes set, and the recording time is this server's clock and
// never the caller's.
type entryRequest struct {
	Kind       osh.EntryKind `json:"kind"`
	Supersedes int           `json:"supersedes"`
	Withdrawn  bool          `json:"withdrawn"`
	Reason     string        `json:"reason"`
	RecordedBy string        `json:"recordedBy"`
	Accident   *osh.Accident `json:"accident"`
	Meeting    *osh.Meeting  `json:"meeting"`
}

func (s *Server) handleAppendEntry(w http.ResponseWriter, r *http.Request) {
	var in entryRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	entry := osh.Entry{
		Kind:       in.Kind,
		Supersedes: in.Supersedes,
		Withdrawn:  in.Withdrawn,
		Reason:     in.Reason,
		RecordedBy: in.RecordedBy,
		Accident:   in.Accident,
		Meeting:    in.Meeting,
	}
	now, today := s.now(), s.today()
	var saved osh.Entry
	if err := s.store.Write(func(reg *osh.Register) error {
		var err error
		saved, err = reg.Ledger.Append(entry, now, today)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handlePutSection(w http.ResponseWriter, r *http.Request) {
	var in osh.Section
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *osh.Register) error { return reg.Program.Put(in) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handleDeleteSection(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.URL.Query().Get("key"))
	if err := s.store.Write(func(reg *osh.Register) error { return reg.Program.Remove(key) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": key})
}

type annualRequest struct {
	Year    int    `json:"year"`
	FiledOn string `json:"filedOn"`
}

func (s *Server) handlePutAnnual(w http.ResponseWriter, r *http.Request) {
	var in annualRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	filedOn, err := osh.ParseDate(in.FiledOn)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	today := s.today()
	if err := s.store.Write(func(reg *osh.Register) error {
		return reg.SetAnnualFiling(in.Year, filedOn, today)
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// ---------- plumbing ----------

// asOf reads the day being asked about. The interface normally leaves it off
// and gets today, but it can be set to look ahead — "where will the training
// stand at the end of the quarter?" — or back.
func (s *Server) asOf(r *http.Request) (osh.Date, error) {
	raw := r.URL.Query().Get("asOf")
	if strings.TrimSpace(raw) == "" {
		return s.today(), nil
	}
	parsed, err := osh.ParseDate(raw)
	if err != nil {
		return osh.Date{}, err
	}
	if parsed.Zero() {
		return s.today(), nil
	}
	return parsed, nil
}

func intParam(raw, name string) (int, error) {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0, fmt.Errorf("%q is not a number for %s", raw, name)
	}
	return value, nil
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
