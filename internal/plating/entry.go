package plating

import (
	"fmt"
	"strings"
)

// EntryType is what one log line records.
type EntryType string

const (
	// Batch is a per-batch process record: the bath and line, the process run,
	// and the chemistry, temperature, current and time readings taken.
	Batch EntryType = "batch"
	// Effluent is an ETP or effluent sample: the sample point and the measured
	// parameters, each judged against the limit that was in force when it was
	// recorded.
	Effluent EntryType = "effluent"
)

// Reading is one named process reading on a batch entry: bath temperature,
// rectifier current, a concentration, the process time. The name and unit are
// the operator's own, because a shop's parameters are its own.
type Reading struct {
	Name  string  `json:"name"`
	Value Decimal `json:"value"`
	Unit  string  `json:"unit"`
}

// ParamReading is one measured effluent parameter on an effluent entry, carrying
// a SNAPSHOT of the limit that was in force when the reading was recorded.
//
// The snapshot is the whole point. The limit table is master data the operator
// edits; if the verdict were recomputed against the current table, raising a
// limit next year would quietly turn this year's recorded exceedance into a
// pass, with nothing to show it had happened. Because the bounds are copied
// into the entry and the entry is hashed, a past reading's verdict is fixed at
// the moment it was taken and cannot be relaxed afterwards.
type ParamReading struct {
	Param string  `json:"param"`
	Value Decimal `json:"value"`
	Unit  string  `json:"unit"`

	HasLimit      bool    `json:"hasLimit"`
	LimitMin      Decimal `json:"limitMin"`
	LimitMax      Decimal `json:"limitMax"`
	LimitUnit     string  `json:"limitUnit"`
	LimitSource   string  `json:"limitSource"`
	LimitVerified bool    `json:"limitVerified"`
}

// UnitMismatch reports whether the reading's unit and the snapshotted limit's
// unit differ, folded the same way as parameter names. A limit in µg/L judged
// against a reading in mg/L would be out by a thousand, so the interface shows
// this loudly rather than printing a confident verdict.
func (pr ParamReading) UnitMismatch() bool {
	if !pr.HasLimit || pr.LimitUnit == "" || pr.Unit == "" {
		return false
	}
	return canonKey(pr.Unit) != canonKey(pr.LimitUnit)
}

// Assess judges the reading against its own snapshotted bounds.
func (pr ParamReading) Assess() Assessment {
	return AssessAgainst(pr.Value, pr.LimitMin, pr.LimitMax)
}

// Entry is one immutable line of the append-only log. There is no edit and no
// delete: a mistake is corrected by recording a new entry that supersedes the
// wrong one, so the original stays on the record with its correction beside it,
// which is what a quality or environmental auditor expects to see.
//
// RecordedAt and EventDate are kept apart on purpose. RecordedAt is the instant
// this machine wrote the line and the operator cannot set it; EventDate is the
// day the operator asserts the batch ran or the sample was drawn. Collapsing
// the two would let a record be back-dated with nothing to show for it.
type Entry struct {
	Seq        int       `json:"seq"`
	Type       EntryType `json:"type"`
	RecordedAt string    `json:"recordedAt"`
	EventDate  Date      `json:"eventDate"`
	Operator   string    `json:"operator"`

	// batch fields
	Line     string    `json:"line"`
	BatchRef string    `json:"batchRef"`
	Process  string    `json:"process"`
	Readings []Reading `json:"readings"`

	// effluent fields
	SamplePoint string         `json:"samplePoint"`
	Params      []ParamReading `json:"params"`

	Note string `json:"note"`

	// correction linkage
	Supersedes int    `json:"supersedes"`
	Reason     string `json:"reason"`

	// integrity
	HashVersion string `json:"hashVersion"`
	PrevHash    string `json:"prevHash"`
	Hash        string `json:"hash"`
}

// IsCorrection reports whether this entry supersedes an earlier one.
func (e Entry) IsCorrection() bool { return e.Supersedes > 0 }

// OutOfSpec reports whether any parameter on an effluent entry is a discharge
// out of its range. A batch entry is never out of spec here — it carries no
// limits — so this is only ever true for effluent.
func (e Entry) OutOfSpec() bool {
	for _, p := range e.Params {
		if p.Assess().OutOfSpec() {
			return true
		}
	}
	return false
}

// clip trims a free-text field and caps its length.
func clip(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > MaxTextLen {
		s = s[:MaxTextLen]
	}
	return s
}

// canonicalise tidies an entry's text and fills defaults, without touching any
// recorded value, date or flag.
func (e *Entry) canonicalise() {
	e.Operator = clip(e.Operator)
	e.Line = clip(e.Line)
	e.BatchRef = clip(e.BatchRef)
	e.Process = clip(e.Process)
	e.SamplePoint = clip(e.SamplePoint)
	e.Note = clip(e.Note)
	e.Reason = clip(e.Reason)
	for i := range e.Readings {
		e.Readings[i].Name = clip(e.Readings[i].Name)
		e.Readings[i].Unit = clip(e.Readings[i].Unit)
	}
	for i := range e.Params {
		e.Params[i].Param = clip(e.Params[i].Param)
		e.Params[i].Unit = clip(e.Params[i].Unit)
		e.Params[i].LimitUnit = clip(e.Params[i].LimitUnit)
		e.Params[i].LimitSource = clip(e.Params[i].LimitSource)
	}
}

// Validate checks an entry the operator is trying to record. It refuses rather
// than repairs, because a form the operator is looking at should be told what
// is wrong.
func (e Entry) Validate() error {
	switch e.Type {
	case Batch, Effluent:
	default:
		return fmt.Errorf("an entry must be a batch record or an effluent record, not %q", e.Type)
	}
	if e.EventDate.Zero() {
		return fmt.Errorf("record the date the %s took place", eventWord(e.Type))
	}
	if err := boundYear(e.EventDate); err != nil {
		return err
	}
	if e.Type == Batch {
		if strings.TrimSpace(e.Line) == "" && strings.TrimSpace(e.BatchRef) == "" {
			return fmt.Errorf("a batch record needs at least a line or a batch reference to identify it")
		}
		if len(e.Readings) > MaxReadings {
			return fmt.Errorf("%d readings is more than this tool keeps on one batch; the limit is %d", len(e.Readings), MaxReadings)
		}
		for _, r := range e.Readings {
			if strings.TrimSpace(r.Name) == "" {
				return fmt.Errorf("every reading needs a name")
			}
			if !r.Value.Given() {
				return fmt.Errorf("the reading %q has no value", r.Name)
			}
		}
	}
	if e.Type == Effluent {
		if strings.TrimSpace(e.SamplePoint) == "" {
			return fmt.Errorf("an effluent record needs a sample point")
		}
		if len(e.Params) == 0 {
			return fmt.Errorf("an effluent record needs at least one measured parameter")
		}
		if len(e.Params) > MaxParams {
			return fmt.Errorf("%d parameters is more than this tool keeps on one sample; the limit is %d", len(e.Params), MaxParams)
		}
		for _, p := range e.Params {
			if strings.TrimSpace(p.Param) == "" {
				return fmt.Errorf("every measured parameter needs a name")
			}
			if !p.Value.Given() {
				return fmt.Errorf("the parameter %q has no reading", p.Param)
			}
			if p.Value.Negative() {
				return fmt.Errorf("the reading for %q cannot be negative", p.Param)
			}
			if p.HasLimit && p.LimitMin.Given() && p.LimitMax.Given() && p.LimitMin.Cmp(p.LimitMax) > 0 {
				return fmt.Errorf("the snapshotted limit for %q has its minimum above its maximum", p.Param)
			}
		}
	}
	if e.Supersedes < 0 {
		return fmt.Errorf("a correction must name the entry number it supersedes")
	}
	if e.Supersedes > 0 && strings.TrimSpace(e.Reason) == "" {
		return fmt.Errorf("a correction must say why — what was wrong with entry %d", e.Supersedes)
	}
	return nil
}

func eventWord(t EntryType) string {
	if t == Effluent {
		return "sampling"
	}
	return "batch"
}

func boundYear(d Date) error {
	if d.Zero() {
		return nil
	}
	if d.Year < 1900 || d.Year > 2200 {
		return fmt.Errorf("the date %s looks like a typing slip — this tool takes years 1900 to 2200", d)
	}
	return nil
}
