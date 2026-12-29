package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/plating-anodizing-process-effluent-log/internal/plating"
)

// maxBodyBytes caps every request body.
const maxBodyBytes = 4 << 20 // 4 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no outbound request of any
// kind.
type Server struct {
	store *Store
	ui    fs.FS
	now   func() time.Time
	mux   *http.ServeMux
}

// NewServer builds the router. now is injectable so a test can seal entries at
// a fixed instant.
func NewServer(store *Store, ui fs.FS, now func() time.Time) *Server {
	if now == nil {
		now = time.Now
	}
	s := &Server{store: store, ui: ui, now: now, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/verify", s.handleVerify)
	s.mux.HandleFunc("GET /api/effluent.csv", s.handleEffluentCSV)
	s.mux.HandleFunc("GET /api/batches.csv", s.handleBatchCSV)

	s.mux.HandleFunc("POST /api/entry", s.handleAppendEntry)
	s.mux.HandleFunc("POST /api/limit", s.handlePutLimit)
	s.mux.HandleFunc("DELETE /api/limit", s.handleDeleteLimit)
	s.mux.HandleFunc("POST /api/consent", s.handlePutConsent)
	s.mux.HandleFunc("DELETE /api/consent", s.handleDeleteConsent)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
}

// ---------- reads ----------

type stateResponse struct {
	Today    plating.Date           `json:"today"`
	DataFile string                 `json:"dataFile"`
	Shop     plating.Shop           `json:"shop"`
	Tiers    plating.Tiers          `json:"tiers"`
	TierDays []int                  `json:"tierDays"`
	Limits   []plating.ParamLimit   `json:"limits"`
	Shelf    plating.ConsentShelf   `json:"shelf"`
	Batches  []plating.BatchView    `json:"batches"`
	Effluent []plating.EffluentView `json:"effluent"`
	Summary  plating.Summary        `json:"summary"`
	Verify   plating.ChainResult    `json:"verify"`
	Defaults map[string]int         `json:"defaults"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := stateResponse{
		Today:    plating.Today(),
		DataFile: s.store.Path(),
		Limits:   []plating.ParamLimit{},
		Batches:  []plating.BatchView{},
		Effluent: []plating.EffluentView{},
		Defaults: map[string]int{
			"noticeDays": plating.DefaultNoticeDays,
			"warnDays":   plating.DefaultWarnDays,
			"urgentDays": plating.DefaultUrgentDays,
		},
	}
	s.store.Read(func(l *plating.Log) {
		out.Shop = l.Shop
		out.Tiers = l.Tiers
		out.TierDays = l.Tiers.Days()
		out.Limits = append(out.Limits, l.Limits...)
		out.Shelf = l.Shelf(asOf)
		out.Batches = append(out.Batches, l.Batches()...)
		out.Effluent = append(out.Effluent, l.Effluent()...)
		out.Summary = l.Summarise()
		out.Verify = l.Verify()
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	var out plating.ChainResult
	s.store.Read(func(l *plating.Log) { out = l.Verify() })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleEffluentCSV(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="effluent-log-export.csv"`)
	s.store.Read(func(l *plating.Log) { _ = plating.WriteEffluentCSV(w, l) })
}

func (s *Server) handleBatchCSV(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="batch-log-export.csv"`)
	s.store.Read(func(l *plating.Log) { _ = plating.WriteBatchCSV(w, l) })
}

// ---------- writes ----------

func (s *Server) handleAppendEntry(w http.ResponseWriter, r *http.Request) {
	var in plating.Entry
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved plating.Entry
	if err := s.store.Write(func(l *plating.Log) error {
		var err error
		saved, err = l.Append(in, s.now())
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handlePutLimit(w http.ResponseWriter, r *http.Request) {
	var in plating.ParamLimit
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved plating.ParamLimit
	if err := s.store.Write(func(l *plating.Log) error {
		var err error
		saved, err = l.PutLimit(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteLimit(w http.ResponseWriter, r *http.Request) {
	param := strings.TrimSpace(r.URL.Query().Get("param"))
	if param == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("say which parameter's limit to remove"))
		return
	}
	if err := s.store.Write(func(l *plating.Log) error {
		if !l.RemoveLimit(param) {
			return fmt.Errorf("there is no limit for %q to remove", param)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": param})
}

func (s *Server) handlePutConsent(w http.ResponseWriter, r *http.Request) {
	var in plating.Consent
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved plating.Consent
	if err := s.store.Write(func(l *plating.Log) error {
		var err error
		saved, err = l.PutConsent(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteConsent(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("say which consent to remove"))
		return
	}
	if err := s.store.Write(func(l *plating.Log) error {
		if !l.RemoveConsent(id) {
			return fmt.Errorf("there is no consent with id %q to remove", id)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

type settingsRequest struct {
	Shop  *plating.Shop  `json:"shop"`
	Tiers *plating.Tiers `json:"tiers"`
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(l *plating.Log) error {
		if in.Tiers != nil {
			if err := l.SetTiers(*in.Tiers); err != nil {
				return err
			}
		}
		if in.Shop != nil {
			l.SetShop(*in.Shop)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// ---------- plumbing ----------

func asOfParam(r *http.Request) (plating.Date, error) {
	raw := r.URL.Query().Get("asOf")
	if strings.TrimSpace(raw) == "" {
		return plating.Today(), nil
	}
	parsed, err := plating.ParseDate(raw)
	if err != nil {
		return plating.Date{}, err
	}
	if parsed.Zero() {
		return plating.Today(), nil
	}
	return parsed, nil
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
