package plating

import (
	"encoding/json"
	"testing"
	"time"
)

func clk(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func effluent(point string, params ...ParamReading) Entry {
	return Entry{Type: Effluent, EventDate: MustParseDate("2026-12-01"), SamplePoint: point, Params: params}
}

func batch() Entry {
	return Entry{
		Type: Batch, EventDate: MustParseDate("2026-12-01"), Line: "Line 1", BatchRef: "WO-1001",
		Process:  "Hard chrome",
		Readings: []Reading{{Name: "Bath temperature", Value: MustDecimal("52"), Unit: "°C"}},
	}
}

// --- mislead 5: tamper-evident must actually be evident ---

func TestChainDetectsAChangedValue(t *testing.T) {
	l := New()
	if _, err := l.Append(batch(), clk("2026-12-01T09:00:00Z")); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Append(effluent("ETP outlet", ParamReading{Param: "pH", Value: MustDecimal("7.2"), Unit: "pH"}), clk("2026-12-01T10:00:00Z")); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Append(batch(), clk("2026-12-02T09:00:00Z")); err != nil {
		t.Fatal(err)
	}
	if r := l.Verify(); !r.OK {
		t.Fatalf("a freshly built chain must verify, got %+v", r)
	}

	// Serialise, mutate one recorded reading in the middle entry, reload, verify.
	raw, _ := json.Marshal(l)
	var tampered Log
	if err := json.Unmarshal(raw, &tampered); err != nil {
		t.Fatal(err)
	}
	// change the pH that was recorded as 7.2 to 6.0 without re-sealing it
	tampered.Entries[1].Params[0].Value = MustDecimal("6.0")
	r := tampered.Verify()
	if r.OK {
		t.Fatal("a changed reading must fail verification")
	}
	if r.BrokenAt != 2 {
		t.Fatalf("the break should be named at entry 2, got %d (%s)", r.BrokenAt, r.Reason)
	}
}

func TestChainDetectsARemovedEntry(t *testing.T) {
	l := New()
	for i := 0; i < 3; i++ {
		if _, err := l.Append(batch(), clk("2026-12-01T09:00:00Z")); err != nil {
			t.Fatal(err)
		}
	}
	raw, _ := json.Marshal(l)
	var tampered Log
	_ = json.Unmarshal(raw, &tampered)
	// drop the middle entry; the third no longer links to the first
	tampered.Entries = append(tampered.Entries[:1], tampered.Entries[2:]...)
	if r := tampered.Verify(); r.OK {
		t.Fatal("removing an entry must break the chain")
	}
}

// --- mislead 1 & 2: a missing limit or an exceedance must never read as "fine" ---

func TestReadingWithNoLimitIsNotAssessedNotWithin(t *testing.T) {
	l := New() // no limits at all
	saved, err := l.Append(effluent("ETP outlet",
		ParamReading{Param: "Total chromium", Value: MustDecimal("2.5"), Unit: "mg/L"}), clk("2026-12-01T10:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	if saved.Params[0].HasLimit {
		t.Fatal("with no limit table, nothing should have been snapshotted")
	}
	if got := saved.Params[0].Assess(); got != NotAssessed {
		t.Fatalf("a reading with no limit must be NotAssessed, got %q", got)
	}
	if saved.OutOfSpec() {
		t.Fatal("not-assessed must not count as out of spec")
	}
	// And it must not count as a pass either.
	if saved.Params[0].Assess() == Within {
		t.Fatal("a reading with no limit must never read as within limit")
	}
}

func TestExceedanceIsFlagged(t *testing.T) {
	l := New()
	if _, err := l.PutLimit(ParamLimit{Param: "Total chromium", Unit: "mg/L", Max: MustDecimal("2.0"), Source: "Operator's consent condition", Verified: true}); err != nil {
		t.Fatal(err)
	}
	saved, err := l.Append(effluent("ETP outlet",
		ParamReading{Param: "Total chromium", Value: MustDecimal("2.5"), Unit: "mg/L"}), clk("2026-12-01T10:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	if got := saved.Params[0].Assess(); got != Exceeds {
		t.Fatalf("2.5 against a max of 2.0 must EXCEED, got %q", got)
	}
}

func TestBoundaryReadingIsWithin(t *testing.T) {
	l := New()
	_, _ = l.PutLimit(ParamLimit{Param: "Total chromium", Unit: "mg/L", Max: MustDecimal("2.0"), Verified: true})
	saved, _ := l.Append(effluent("ETP outlet",
		ParamReading{Param: "Total chromium", Value: MustDecimal("2.0"), Unit: "mg/L"}), clk("2026-12-01T10:00:00Z"))
	if got := saved.Params[0].Assess(); got != Within {
		t.Fatalf("exactly on the limit must be within, got %q", got)
	}
}

func TestPHBelowItsRangeIsOutOfSpecNotWithin(t *testing.T) {
	l := New()
	_, _ = l.PutLimit(ParamLimit{Param: "pH", Unit: "pH", Min: MustDecimal("5.5"), Max: MustDecimal("9.0"), Verified: true})
	// A dangerously acidic sample. A ceiling-only model would call pH 2 "within
	// a max of 9"; the range model must call it out of spec.
	saved, _ := l.Append(effluent("ETP outlet",
		ParamReading{Param: "pH", Value: MustDecimal("2.0"), Unit: "pH"}), clk("2026-12-01T10:00:00Z"))
	if got := saved.Params[0].Assess(); got != BelowRange {
		t.Fatalf("pH 2 against 5.5-9.0 must be below range, got %q", got)
	}
	if !saved.OutOfSpec() {
		t.Fatal("a below-range pH must be out of spec")
	}
}

func TestUnitMismatchIsFlagged(t *testing.T) {
	l := New()
	_, _ = l.PutLimit(ParamLimit{Param: "Nickel", Unit: "mg/L", Max: MustDecimal("3.0"), Verified: true})
	saved, _ := l.Append(effluent("ETP outlet",
		ParamReading{Param: "Nickel", Value: MustDecimal("500"), Unit: "µg/L"}), clk("2026-12-01T10:00:00Z"))
	if !saved.Params[0].UnitMismatch() {
		t.Fatal("a reading in µg/L against a limit in mg/L must flag a unit mismatch")
	}
}

// --- mislead 4 & 15: a limit changed later must not alter a past verdict ---

func TestSnapshottedLimitSurvivesLaterRelaxation(t *testing.T) {
	l := New()
	_, _ = l.PutLimit(ParamLimit{Param: "Total chromium", Unit: "mg/L", Max: MustDecimal("2.0"), Verified: true})
	saved, _ := l.Append(effluent("ETP outlet",
		ParamReading{Param: "Total chromium", Value: MustDecimal("2.5"), Unit: "mg/L"}), clk("2026-12-01T10:00:00Z"))
	if saved.Params[0].Assess() != Exceeds {
		t.Fatal("should start as an exceedance")
	}
	// Relax the current limit so 2.5 would now pass.
	if _, err := l.PutLimit(ParamLimit{Param: "Total chromium", Unit: "mg/L", Max: MustDecimal("3.0"), Verified: true}); err != nil {
		t.Fatal(err)
	}
	// The recorded entry's verdict must be unchanged, and the chain intact.
	if l.Entries[0].Params[0].Assess() != Exceeds {
		t.Fatal("relaxing the limit table must NOT clear a past recorded exceedance")
	}
	if r := l.Verify(); !r.OK {
		t.Fatalf("the chain must stay intact after a limit-table edit, got %+v", r)
	}
	// A reading of the operator's own lenient limit through the form is ignored.
	clientFaked := effluent("ETP outlet", ParamReading{
		Param: "Total chromium", Value: MustDecimal("2.5"), Unit: "mg/L",
		HasLimit: true, LimitMax: MustDecimal("9999"), LimitVerified: true,
	})
	saved2, _ := l.Append(clientFaked, clk("2026-12-02T10:00:00Z"))
	if saved2.Params[0].LimitMax.Cmp(MustDecimal("3.0")) != 0 {
		t.Fatalf("the form's limit must be ignored; snapshot should be the table's 3.0, got %s", saved2.Params[0].LimitMax)
	}
}

// --- mislead 3 & trap 16: corrections, replay order independence ---

func TestNoEditOrDeletePathAndCorrectionSupersedes(t *testing.T) {
	l := New()
	orig, _ := l.Append(batch(), clk("2026-12-01T09:00:00Z"))
	// A correction referencing the original by sequence number.
	corr := batch()
	corr.Supersedes = orig.Seq
	corr.Reason = "temperature logged wrong"
	corr.Readings[0].Value = MustDecimal("55")
	if _, err := l.Append(corr, clk("2026-12-01T11:00:00Z")); err != nil {
		t.Fatal(err)
	}
	cur := l.Current()
	if len(cur) != 1 {
		t.Fatalf("after one correction exactly one batch should be current, got %d", len(cur))
	}
	if cur[0].Readings[0].Value.String() != "55" {
		t.Fatalf("the current batch should be the correction, got %s", cur[0].Readings[0].Value)
	}
	// The original is still on the immutable log (nothing deleted).
	if len(l.Entries) != 2 {
		t.Fatalf("both entries must remain on the log, got %d", len(l.Entries))
	}
	if l.SupersededBy(orig.Seq) != 2 {
		t.Fatalf("the original should report it was superseded by entry 2")
	}
	// A correction needs a reason.
	bad := batch()
	bad.Supersedes = orig.Seq
	if _, err := l.Append(bad, clk("2026-12-01T12:00:00Z")); err == nil {
		t.Fatal("a correction with no reason must be refused")
	}
}

func TestReplayIsOrderIndependent(t *testing.T) {
	// Build the same facts two ways and expect the same current set.
	build := func(order []int) []Entry {
		l := New()
		e1, _ := l.Append(batch(), clk("2026-12-01T09:00:00Z")) // seq 1
		_, _ = l.Append(effluent("ETP outlet",                  // seq 2
			ParamReading{Param: "pH", Value: MustDecimal("7.0"), Unit: "pH"}), clk("2026-12-01T10:00:00Z"))
		corr := batch() // corrects seq 1
		corr.Supersedes = e1.Seq
		corr.Reason = "fix"
		corr.Readings[0].Value = MustDecimal("60")
		_, _ = l.Append(corr, clk("2026-12-01T11:00:00Z")) // seq 3
		_ = order
		return l.Current()
	}
	a := build([]int{1, 2, 3})
	// A second log where the correction is recorded before a later unrelated batch.
	l := New()
	e1, _ := l.Append(batch(), clk("2026-12-01T09:00:00Z"))
	corr := batch()
	corr.Supersedes = e1.Seq
	corr.Reason = "fix"
	corr.Readings[0].Value = MustDecimal("60")
	_, _ = l.Append(corr, clk("2026-12-01T09:30:00Z"))
	_, _ = l.Append(effluent("ETP outlet", ParamReading{Param: "pH", Value: MustDecimal("7.0"), Unit: "pH"}), clk("2026-12-01T10:00:00Z"))
	b := l.Current()
	if len(a) != len(b) {
		t.Fatalf("current sets differ in size: %d vs %d", len(a), len(b))
	}
	// Both must have the corrected batch value 60 and one effluent sample.
	for _, set := range [][]Entry{a, b} {
		var batches, effluents int
		for _, e := range set {
			if e.Type == Batch {
				batches++
				if e.Readings[0].Value.String() != "60" {
					t.Fatalf("the current batch must be the corrected 60, got %s", e.Readings[0].Value)
				}
			}
			if e.Type == Effluent {
				effluents++
			}
		}
		if batches != 1 || effluents != 1 {
			t.Fatalf("expected 1 batch + 1 effluent current, got %d/%d", batches, effluents)
		}
	}
}

func TestRecordedAtAndEventDateAreSeparate(t *testing.T) {
	l := New()
	e := batch()
	e.EventDate = MustParseDate("2026-11-15") // asserted
	saved, _ := l.Append(e, clk("2026-12-20T08:30:00Z"))
	if saved.EventDate.String() != "2026-11-15" {
		t.Fatalf("event date should be the asserted one, got %s", saved.EventDate)
	}
	if saved.RecordedAt != "2026-12-20T08:30:00Z" {
		t.Fatalf("recorded-at should be the machine instant, got %s", saved.RecordedAt)
	}
}

func TestEffluentRequiresAParameterAndASamplePoint(t *testing.T) {
	l := New()
	if _, err := l.Append(Entry{Type: Effluent, EventDate: MustParseDate("2026-12-01"), SamplePoint: "ETP"}, clk("2026-12-01T10:00:00Z")); err == nil {
		t.Fatal("an effluent record with no parameters must be refused")
	}
	if _, err := l.Append(effluent("", ParamReading{Param: "pH", Value: MustDecimal("7"), Unit: "pH"}), clk("2026-12-01T10:00:00Z")); err == nil {
		t.Fatal("an effluent record with no sample point must be refused")
	}
}

func TestSummariseCountsOutOfSpecLoudly(t *testing.T) {
	l := New()
	_, _ = l.PutLimit(ParamLimit{Param: "Total chromium", Unit: "mg/L", Max: MustDecimal("2.0"), Verified: true})
	_, _ = l.Append(effluent("ETP outlet",
		ParamReading{Param: "Total chromium", Value: MustDecimal("5.0"), Unit: "mg/L"},
		ParamReading{Param: "Zinc", Value: MustDecimal("1.0"), Unit: "mg/L"}, // no limit -> not assessed
	), clk("2026-12-01T10:00:00Z"))
	s := l.Summarise()
	if s.SamplesOutOfSpec != 1 || s.ParamsOutOfSpec != 1 {
		t.Fatalf("one sample / one param out of spec expected, got %+v", s)
	}
	if s.ParamsNotAssessed != 1 {
		t.Fatalf("the zinc reading has no limit and must count as not assessed, got %+v", s)
	}
}
