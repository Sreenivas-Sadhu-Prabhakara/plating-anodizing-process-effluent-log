package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/plating-anodizing-process-effluent-log/internal/plating"
)

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "test-data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	fixed := time.Date(2026, 12, 29, 8, 30, 0, 0, time.UTC)
	return NewServer(store, fs.FS(os.DirFS(".")), func() time.Time { return fixed }), path
}

func do(t *testing.T, s *Server, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body != nil {
		raw, _ := json.Marshal(body)
		r = httptest.NewRequest(method, path, bytes.NewReader(raw))
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func TestAPIAppendEffluentAndState(t *testing.T) {
	s, _ := newTestServer(t)

	// Set a verified limit for total chromium.
	if w := do(t, s, "POST", "/api/limit", plating.ParamLimit{
		Param: "Total chromium", Unit: "mg/L", Max: plating.MustDecimal("2.0"),
		Source: "Consent condition", Verified: true,
	}); w.Code != 200 {
		t.Fatalf("put limit: %d %s", w.Code, w.Body)
	}

	// Record an exceedance.
	entry := plating.Entry{
		Type: plating.Effluent, EventDate: plating.MustParseDate("2026-12-20"),
		SamplePoint: "ETP final outlet", Operator: "RK",
		Params: []plating.ParamReading{{Param: "Total chromium", Value: plating.MustDecimal("2.5"), Unit: "mg/L"}},
	}
	w := do(t, s, "POST", "/api/entry", entry)
	if w.Code != 200 {
		t.Fatalf("append: %d %s", w.Code, w.Body)
	}
	var saved plating.Entry
	_ = json.Unmarshal(w.Body.Bytes(), &saved)
	if saved.Params[0].Assess() != plating.Exceeds {
		t.Fatalf("expected EXCEEDS, got %q", saved.Params[0].Assess())
	}
	if saved.RecordedAt != "2026-12-29T08:30:00Z" {
		t.Fatalf("recorded-at should be the injected clock, got %q", saved.RecordedAt)
	}

	// State should reflect it, verify OK.
	w = do(t, s, "GET", "/api/state", nil)
	if w.Code != 200 {
		t.Fatalf("state: %d", w.Code)
	}
	var st stateResponse
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if !st.Verify.OK {
		t.Fatalf("chain should verify: %+v", st.Verify)
	}
	if st.Summary.SamplesOutOfSpec != 1 {
		t.Fatalf("one out-of-spec sample expected, got %+v", st.Summary)
	}
}

func TestAPIRejectsBadNumber(t *testing.T) {
	s, _ := newTestServer(t)
	// A comma in a decimal must be refused at the boundary, not stripped.
	raw := `{"type":"effluent","eventDate":"2026-12-20","samplePoint":"ETP","params":[{"param":"pH","value":"8,5","unit":"pH"}]}`
	r := httptest.NewRequest("POST", "/api/entry", strings.NewReader(raw))
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code == 200 {
		t.Fatalf("a comma in a reading must be refused, got %d %s", w.Code, w.Body)
	}
}

func TestAPIPersistsAcrossRestart(t *testing.T) {
	s, path := newTestServer(t)
	b := plating.Entry{
		Type: plating.Batch, EventDate: plating.MustParseDate("2026-12-20"),
		Line: "Line 1", BatchRef: "WO-900", Process: "Zinc plating",
		Readings: []plating.Reading{{Name: "Current", Value: plating.MustDecimal("120"), Unit: "A"}},
	}
	if w := do(t, s, "POST", "/api/entry", b); w.Code != 200 {
		t.Fatalf("append: %d %s", w.Code, w.Body)
	}
	// Reopen the same file in a fresh store.
	store2, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	store2.Read(func(l *plating.Log) { n = len(l.Batches()) })
	if n != 1 {
		t.Fatalf("the batch should still be there after reopening, got %d", n)
	}
}
