package plating

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
	"time"
)

func TestEffluentCSVCarriesVerdictAndDisclaimer(t *testing.T) {
	l := New()
	_, _ = l.PutLimit(ParamLimit{Param: "Total chromium", Unit: "mg/L", Max: MustDecimal("2.0"), Verified: true})
	_, _ = l.Append(Entry{
		Type: Effluent, EventDate: MustParseDate("2026-12-20"), SamplePoint: "ETP outlet",
		Params: []ParamReading{{Param: "Total chromium", Value: MustDecimal("2.5"), Unit: "mg/L"}},
	}, time.Date(2026, 12, 29, 8, 0, 0, 0, time.UTC))

	var buf bytes.Buffer
	if err := WriteEffluentCSV(&buf, l); err != nil {
		t.Fatal(err)
	}
	rd := csv.NewReader(strings.NewReader(buf.String()))
	rd.FieldsPerRecord = -1 // the disclaimer row is a single cell
	rows, err := rd.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	// First row is the "not a prescribed form" disclaimer, so the statement
	// travels with the file.
	if len(rows) < 3 || !strings.Contains(rows[0][0], "NOT a prescribed") {
		t.Fatalf("the export must lead with the own-layout disclaimer, got %q", rows[0])
	}
	// The data row must say EXCEEDS, not a bare number.
	last := rows[len(rows)-1]
	joined := strings.Join(last, "|")
	if !strings.Contains(joined, "EXCEEDS limit") {
		t.Fatalf("the exceedance must be spelled out in the export, got %q", joined)
	}
}

func TestBatchCSVOneRowPerReading(t *testing.T) {
	l := New()
	_, _ = l.Append(Entry{
		Type: Batch, EventDate: MustParseDate("2026-12-20"), Line: "Line 1", BatchRef: "WO-1",
		Process: "Hard chrome",
		Readings: []Reading{
			{Name: "Bath temp", Value: MustDecimal("52"), Unit: "°C"},
			{Name: "Current", Value: MustDecimal("300"), Unit: "A"},
		},
	}, time.Date(2026, 12, 29, 8, 0, 0, 0, time.UTC))
	var buf bytes.Buffer
	if err := WriteBatchCSV(&buf, l); err != nil {
		t.Fatal(err)
	}
	rd := csv.NewReader(strings.NewReader(buf.String()))
	rd.FieldsPerRecord = -1
	rows, _ := rd.ReadAll()
	// disclaimer + header + two reading rows
	if len(rows) != 4 {
		t.Fatalf("expected 4 rows (disclaimer, header, 2 readings), got %d", len(rows))
	}
}
