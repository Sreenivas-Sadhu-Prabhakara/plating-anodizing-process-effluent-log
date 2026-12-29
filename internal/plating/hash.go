package plating

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// The log is a hash chain. Each entry's hash is taken over the previous entry's
// hash together with this entry's own content, so changing any recorded value
// in any past entry — a reading, an event date, a snapshotted limit — changes
// that entry's hash, which no longer matches the PrevHash the next entry was
// sealed with, and every entry from that point on fails to verify. That is what
// lets this tool use the words "tamper-evident": not that a file cannot be
// edited, but that an edit cannot be hidden. Verify walks the chain and names
// the first entry where it breaks.
//
// The canonical form hashed for version pael-entry-v1 is frozen below as an
// explicit field list. A later version that adds a field to Entry must leave
// this form alone and hash under a new version tag, so entries written today go
// on verifying under the form they were written in rather than reading as
// broken the moment the struct grows (the trap that has bitten hash chains in
// this catalog).

// canonV1 is the exact, ordered content hashed for pael-entry-v1. Decimal and
// Date marshal to their own stable text forms, so the bytes are deterministic.
type canonV1 struct {
	Seq         int            `json:"seq"`
	Type        EntryType      `json:"type"`
	RecordedAt  string         `json:"recordedAt"`
	EventDate   Date           `json:"eventDate"`
	Operator    string         `json:"operator"`
	Line        string         `json:"line"`
	BatchRef    string         `json:"batchRef"`
	Process     string         `json:"process"`
	Readings    []canonReading `json:"readings"`
	SamplePoint string         `json:"samplePoint"`
	Params      []canonParam   `json:"params"`
	Note        string         `json:"note"`
	Supersedes  int            `json:"supersedes"`
	Reason      string         `json:"reason"`
	PrevHash    string         `json:"prevHash"`
}

type canonReading struct {
	Name  string  `json:"name"`
	Value Decimal `json:"value"`
	Unit  string  `json:"unit"`
}

type canonParam struct {
	Param         string  `json:"param"`
	Value         Decimal `json:"value"`
	Unit          string  `json:"unit"`
	HasLimit      bool    `json:"hasLimit"`
	LimitMin      Decimal `json:"limitMin"`
	LimitMax      Decimal `json:"limitMax"`
	LimitUnit     string  `json:"limitUnit"`
	LimitSource   string  `json:"limitSource"`
	LimitVerified bool    `json:"limitVerified"`
}

// HashEntry computes an entry's hash under its stated version. Only v1 exists;
// an entry carrying any other version tag is hashed empty so that it fails to
// verify loudly rather than appearing to pass under a form this build does not
// know.
func HashEntry(e Entry) string {
	if e.HashVersion != HashVersionV1 {
		h := sha256.Sum256([]byte("unknown-version:" + e.HashVersion))
		return hex.EncodeToString(h[:])
	}
	c := canonV1{
		Seq:         e.Seq,
		Type:        e.Type,
		RecordedAt:  e.RecordedAt,
		EventDate:   e.EventDate,
		Operator:    e.Operator,
		Line:        e.Line,
		BatchRef:    e.BatchRef,
		Process:     e.Process,
		SamplePoint: e.SamplePoint,
		Note:        e.Note,
		Supersedes:  e.Supersedes,
		Reason:      e.Reason,
		PrevHash:    e.PrevHash,
	}
	for _, r := range e.Readings {
		c.Readings = append(c.Readings, canonReading{Name: r.Name, Value: r.Value, Unit: r.Unit})
	}
	for _, p := range e.Params {
		c.Params = append(c.Params, canonParam{
			Param: p.Param, Value: p.Value, Unit: p.Unit,
			HasLimit: p.HasLimit, LimitMin: p.LimitMin, LimitMax: p.LimitMax,
			LimitUnit: p.LimitUnit, LimitSource: p.LimitSource, LimitVerified: p.LimitVerified,
		})
	}
	body, _ := json.Marshal(c)
	h := sha256.New()
	h.Write([]byte(HashVersionV1))
	h.Write([]byte{0})
	h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}
