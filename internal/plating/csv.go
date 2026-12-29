package plating

import (
	"encoding/csv"
	"io"
)

// The two CSV exports below are THIS TOOL'S OWN working layout. They are not a
// prescribed statutory return, Form V, or any pollution-board template, and the
// column order here is not published anywhere. Before anything from this export
// is filed, it must be transcribed into the current prescribed form. The
// interface, the docs page and the README all say so; the header row says so
// too, so the statement travels with the file.

const ownLayoutNote = "Open MSME working layout — NOT a prescribed statutory form; check against the current prescribed return before filing"

// verdictWord renders an assessment for an export reader.
func verdictWord(a Assessment) string {
	switch a {
	case Within:
		return "within limit"
	case Exceeds:
		return "EXCEEDS limit"
	case BelowRange:
		return "below range"
	case NotAssessed:
		return "not assessed (no limit set)"
	default:
		return string(a)
	}
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// correctionCols returns the status/correction-linkage cells for an entry: the
// export carries EVERY entry, superseded ones included and marked, so a
// correction can never drop a past exceedance out of the record an auditor is
// handed. A row read in isolation still says whether it is the current reading
// or one that was later superseded, and by which entry.
func correctionCols(e Entry, supersededBy int) []string {
	status := "current"
	if supersededBy != 0 {
		status = "superseded"
	}
	return []string{status, itoa(e.Supersedes), itoa(supersededBy), e.Reason}
}

// WriteEffluentCSV writes one row per measured parameter of every effluent
// entry, current and superseded, in sequence order.
func WriteEffluentCSV(w io.Writer, l *Log) error {
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{ownLayoutNote})
	_ = cw.Write([]string{
		"entry", "status", "supersedes", "superseded_by", "correction_reason",
		"recorded_at_utc", "event_date", "sample_point", "operator",
		"parameter", "value", "unit", "limit_min", "limit_max", "limit_unit",
		"verdict", "limit_verified", "unit_mismatch", "limit_source", "note", "entry_hash",
	})
	by := l.supersededSeqs()
	for _, e := range l.Entries {
		if e.Type != Effluent {
			continue
		}
		cc := correctionCols(e, by[e.Seq])
		for _, p := range e.Params {
			row := []string{itoa(e.Seq)}
			row = append(row, cc...)
			row = append(row,
				e.RecordedAt, e.EventDate.String(), e.SamplePoint, e.Operator,
				p.Param, p.Value.String(), p.Unit, p.LimitMin.String(), p.LimitMax.String(), p.LimitUnit,
				verdictWord(p.Assess()), yesNo(p.HasLimit && p.LimitVerified), yesNo(p.UnitMismatch()),
				p.LimitSource, e.Note, e.Hash,
			)
			_ = cw.Write(row)
		}
	}
	cw.Flush()
	return cw.Error()
}

// WriteBatchCSV writes one row per reading of every batch entry, current and
// superseded, in sequence order.
func WriteBatchCSV(w io.Writer, l *Log) error {
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{ownLayoutNote})
	_ = cw.Write([]string{
		"entry", "status", "supersedes", "superseded_by", "correction_reason",
		"recorded_at_utc", "event_date", "line", "batch_ref", "process",
		"operator", "reading", "value", "unit", "note", "entry_hash",
	})
	by := l.supersededSeqs()
	for _, e := range l.Entries {
		if e.Type != Batch {
			continue
		}
		cc := correctionCols(e, by[e.Seq])
		base := append([]string{itoa(e.Seq)}, cc...)
		if len(e.Readings) == 0 {
			row := append(append([]string{}, base...), e.RecordedAt, e.EventDate.String(), e.Line, e.BatchRef, e.Process, e.Operator, "", "", "", e.Note, e.Hash)
			_ = cw.Write(row)
			continue
		}
		for _, r := range e.Readings {
			row := append(append([]string{}, base...), e.RecordedAt, e.EventDate.String(), e.Line, e.BatchRef, e.Process, e.Operator, r.Name, r.Value.String(), r.Unit, e.Note, e.Hash)
			_ = cw.Write(row)
		}
	}
	cw.Flush()
	return cw.Error()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
