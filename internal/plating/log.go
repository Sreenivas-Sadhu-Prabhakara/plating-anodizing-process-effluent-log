package plating

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Shop is who the log belongs to. It is only ever shown back to the operator;
// nothing about it leaves the machine.
type Shop struct {
	Name     string `json:"name"`
	Locality string `json:"locality"`
	// Board is the pollution-control authority the unit answers to — a State
	// Pollution Control Board in India, a DENR/ENRO office in the Philippines.
	Board string `json:"board"`
	Note  string `json:"note"`
}

// Log is the whole data file: the shop, the reminder tiers, the operator's own
// effluent-limit table, the consent shelf, and the append-only entry log.
type Log struct {
	Shop     Shop         `json:"shop"`
	Tiers    Tiers        `json:"tiers"`
	Limits   []ParamLimit `json:"limits"`
	Consents []Consent    `json:"consents"`
	Entries  []Entry      `json:"entries"`
}

// New starts an empty log with the default reminder tiers.
func New() *Log {
	return &Log{
		Tiers:    DefaultTiers(),
		Limits:   []ParamLimit{},
		Consents: []Consent{},
		Entries:  []Entry{},
	}
}

// Normalise tidies the mutable parts of a log loaded from disk. It never
// touches the entries: they are hashed, and changing so much as a trimmed space
// would break the chain, so a hand-edited entry is caught by Verify and shown,
// not silently repaired.
func (l *Log) Normalise() {
	l.Tiers = l.Tiers.Normalise()
	l.Shop.Name = clip(l.Shop.Name)
	l.Shop.Locality = clip(l.Shop.Locality)
	l.Shop.Board = clip(l.Shop.Board)
	l.Shop.Note = clip(l.Shop.Note)
	if l.Limits == nil {
		l.Limits = []ParamLimit{}
	}
	if l.Consents == nil {
		l.Consents = []Consent{}
	}
	if l.Entries == nil {
		l.Entries = []Entry{}
	}
	for i := range l.Limits {
		l.Limits[i].Param = clip(l.Limits[i].Param)
		l.Limits[i].Unit = clip(l.Limits[i].Unit)
		l.Limits[i].Source = clip(l.Limits[i].Source)
		l.Limits[i].SourceDate = clip(l.Limits[i].SourceDate)
	}
	for i := range l.Consents {
		l.Consents[i].canonicalise()
	}
}

// ---------- the append-only entry log ----------

func (l *Log) lastHash() string {
	if len(l.Entries) == 0 {
		return ""
	}
	return l.Entries[len(l.Entries)-1].Hash
}

func (l *Log) entryBySeq(seq int) (Entry, bool) {
	for _, e := range l.Entries {
		if e.Seq == seq {
			return e, true
		}
	}
	return Entry{}, false
}

// Append seals a new entry onto the log. The caller passes the current instant
// so a test can be deterministic; the server passes time.Now(). For an effluent
// entry the limit in force is snapshotted onto each parameter here, from the
// operator's own limit table, so the recorded verdict cannot be altered later
// by editing that table — and so the operator cannot submit a lenient limit of
// their own through the form.
func (l *Log) Append(in Entry, now time.Time) (Entry, error) {
	in.canonicalise()
	in.Seq = 0
	in.HashVersion = HashVersionV1
	if in.Type == Effluent {
		for i := range in.Params {
			l.snapshotLimit(&in.Params[i])
		}
	} else {
		in.SamplePoint = ""
		in.Params = nil
	}
	if in.Type == Effluent {
		in.Line, in.BatchRef, in.Process, in.Readings = "", "", "", nil
	}
	if err := in.Validate(); err != nil {
		return Entry{}, err
	}
	if in.Supersedes > 0 {
		sup, ok := l.entryBySeq(in.Supersedes)
		if !ok {
			return Entry{}, fmt.Errorf("entry %d is not on the log, so there is nothing to correct", in.Supersedes)
		}
		if sup.Type != in.Type {
			return Entry{}, fmt.Errorf("entry %d is a %s record; a correction must be the same kind of record", in.Supersedes, sup.Type)
		}
	}
	if len(l.Entries) >= MaxEntries {
		return Entry{}, fmt.Errorf("this log already holds %d entries, which is as many as the tool keeps", MaxEntries)
	}
	in.Seq = len(l.Entries) + 1
	in.RecordedAt = now.UTC().Format(time.RFC3339)
	in.PrevHash = l.lastHash()
	in.Hash = HashEntry(in)
	l.Entries = append(l.Entries, in)
	return in, nil
}

// snapshotLimit copies the limit in force for a parameter onto the reading. Any
// limit fields the client may have sent are ignored and overwritten, so the
// authority for the verdict is the operator's limit table, not the form.
func (l *Log) snapshotLimit(p *ParamReading) {
	p.HasLimit = false
	p.LimitMin = Decimal{}
	p.LimitMax = Decimal{}
	p.LimitUnit = ""
	p.LimitSource = ""
	p.LimitVerified = false
	limit, ok := l.FindLimit(p.Param)
	if !ok || !limit.HasBound() {
		return
	}
	p.HasLimit = true
	p.LimitMin = limit.Min
	p.LimitMax = limit.Max
	p.LimitUnit = limit.Unit
	p.LimitSource = limit.Source
	p.LimitVerified = limit.Verified
}

// ChainResult is the outcome of walking the hash chain.
type ChainResult struct {
	OK       bool   `json:"ok"`
	Count    int    `json:"count"`
	BrokenAt int    `json:"brokenAt"` // the Seq where it first breaks, 0 if whole
	Reason   string `json:"reason"`
}

// Verify re-walks the chain and names the first entry where it breaks. This is
// what makes "tamper-evident" an honest claim: an edit to any past value shows
// up here as a named break, it is not merely assumed not to happen.
func (l *Log) Verify() ChainResult {
	prev := ""
	for i, e := range l.Entries {
		seq := i + 1
		if e.Seq != seq {
			return ChainResult{Count: len(l.Entries), BrokenAt: e.Seq, Reason: fmt.Sprintf("entry in position %d carries sequence number %d", seq, e.Seq)}
		}
		if e.HashVersion != HashVersionV1 {
			return ChainResult{Count: len(l.Entries), BrokenAt: seq, Reason: fmt.Sprintf("entry %d was written under hash version %q, which this tool cannot verify", seq, e.HashVersion)}
		}
		if e.PrevHash != prev {
			return ChainResult{Count: len(l.Entries), BrokenAt: seq, Reason: fmt.Sprintf("entry %d does not link to the one before it — an entry has been inserted, removed or reordered", seq)}
		}
		if HashEntry(e) != e.Hash {
			return ChainResult{Count: len(l.Entries), BrokenAt: seq, Reason: fmt.Sprintf("entry %d has been changed since it was recorded", seq)}
		}
		prev = e.Hash
	}
	return ChainResult{OK: true, Count: len(l.Entries)}
}

// supersededSeqs is the set of entries that a later entry corrects.
func (l *Log) supersededSeqs() map[int]int {
	out := map[int]int{} // old seq -> seq that superseded it
	for _, e := range l.Entries {
		if e.Supersedes > 0 {
			out[e.Supersedes] = e.Seq
		}
	}
	return out
}

// Current is the live set of entries: those no later entry has superseded. It
// is derived by replay, never stored, and because a correction references the
// sequence number it supersedes rather than its position, the live set is the
// same whichever order the corrections were recorded in.
func (l *Log) Current() []Entry {
	superseded := l.supersededSeqs()
	out := make([]Entry, 0, len(l.Entries))
	for _, e := range l.Entries {
		if _, gone := superseded[e.Seq]; gone {
			continue
		}
		out = append(out, e)
	}
	return out
}

// SupersededBy returns the sequence number that corrected an entry, or 0.
func (l *Log) SupersededBy(seq int) int { return l.supersededSeqs()[seq] }

// ---------- derived views ----------

// BatchView is a current batch entry for the interface.
type BatchView struct {
	Entry        Entry `json:"entry"`
	SupersededBy int   `json:"supersededBy"`
}

// EffluentView is a current effluent entry with its verdict rolled up.
type EffluentView struct {
	Entry        Entry          `json:"entry"`
	Assessments  []ParamVerdict `json:"assessments"`
	OutOfSpec    int            `json:"outOfSpec"`    // parameters exceeding or below range
	NotAssessed  int            `json:"notAssessed"`  // parameters with no limit in force
	Unverified   int            `json:"unverified"`   // assessed against an unverified limit
	UnitMismatch int            `json:"unitMismatch"` // reading unit differs from the limit's
	SupersededBy int            `json:"supersededBy"`
}

// ParamVerdict is one parameter's reading and verdict for the interface.
type ParamVerdict struct {
	Reading    ParamReading `json:"reading"`
	Assessment Assessment   `json:"assessment"`
	Mismatch   bool         `json:"unitMismatch"`
}

// Batches lists current batch entries, most recent event date first.
func (l *Log) Batches() []BatchView {
	var out []BatchView
	for _, e := range l.Current() {
		if e.Type != Batch {
			continue
		}
		out = append(out, BatchView{Entry: e, SupersededBy: 0})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Entry.EventDate.After(out[j].Entry.EventDate)
	})
	return out
}

// Effluent lists current effluent entries, worst (out of spec) first.
func (l *Log) Effluent() []EffluentView {
	var out []EffluentView
	for _, e := range l.Current() {
		if e.Type != Effluent {
			continue
		}
		v := EffluentView{Entry: e}
		for _, p := range e.Params {
			a := p.Assess()
			v.Assessments = append(v.Assessments, ParamVerdict{Reading: p, Assessment: a, Mismatch: p.UnitMismatch()})
			switch {
			case a.OutOfSpec():
				v.OutOfSpec++
			case a == NotAssessed:
				v.NotAssessed++
			}
			if p.HasLimit && !p.LimitVerified {
				v.Unverified++
			}
			if p.UnitMismatch() {
				v.UnitMismatch++
			}
		}
		out = append(out, v)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if (a.OutOfSpec > 0) != (b.OutOfSpec > 0) {
			return a.OutOfSpec > 0
		}
		return a.Entry.EventDate.After(b.Entry.EventDate)
	})
	return out
}

// Summary is the dashboard roll-up, all derived by replay.
type Summary struct {
	Batches           int `json:"batches"`
	EffluentSamples   int `json:"effluentSamples"`
	ParamsOutOfSpec   int `json:"paramsOutOfSpec"`
	SamplesOutOfSpec  int `json:"samplesOutOfSpec"`
	ParamsNotAssessed int `json:"paramsNotAssessed"`
	ParamsUnverified  int `json:"paramsUnverified"`
	Corrections       int `json:"corrections"`
}

// Summarise rolls up the current log.
func (l *Log) Summarise() Summary {
	var s Summary
	for _, e := range l.Entries {
		if e.IsCorrection() {
			s.Corrections++
		}
	}
	for _, b := range l.Batches() {
		_ = b
		s.Batches++
	}
	for _, v := range l.Effluent() {
		s.EffluentSamples++
		if v.OutOfSpec > 0 {
			s.SamplesOutOfSpec++
		}
		s.ParamsOutOfSpec += v.OutOfSpec
		s.ParamsNotAssessed += v.NotAssessed
		s.ParamsUnverified += v.Unverified
	}
	return s
}

// ---------- effluent limit table (mutable master data) ----------

// FindLimit looks a limit up by its folded parameter name.
func (l *Log) FindLimit(param string) (ParamLimit, bool) {
	key := canonKey(param)
	for _, lim := range l.Limits {
		if lim.key() == key {
			return lim, true
		}
	}
	return ParamLimit{}, false
}

// PutLimit adds or replaces a limit, keyed on the folded parameter name so the
// same parameter typed two ways does not become two rows.
func (l *Log) PutLimit(in ParamLimit) (ParamLimit, error) {
	in.Param = clip(in.Param)
	in.Unit = clip(in.Unit)
	in.Source = clip(in.Source)
	in.SourceDate = clip(in.SourceDate)
	if err := in.Validate(); err != nil {
		return ParamLimit{}, err
	}
	for i, lim := range l.Limits {
		if lim.key() == in.key() {
			l.Limits[i] = in
			l.sortLimits()
			return in, nil
		}
	}
	if len(l.Limits) >= MaxLimits {
		return ParamLimit{}, fmt.Errorf("this tool keeps at most %d limits", MaxLimits)
	}
	l.Limits = append(l.Limits, in)
	l.sortLimits()
	return in, nil
}

// RemoveLimit drops a limit. Entries already recorded keep the snapshot they
// were sealed with; only future readings of this parameter become unassessed.
func (l *Log) RemoveLimit(param string) bool {
	key := canonKey(param)
	for i, lim := range l.Limits {
		if lim.key() == key {
			l.Limits = append(l.Limits[:i], l.Limits[i+1:]...)
			return true
		}
	}
	return false
}

func (l *Log) sortLimits() {
	sort.SliceStable(l.Limits, func(i, j int) bool {
		return strings.ToLower(l.Limits[i].Param) < strings.ToLower(l.Limits[j].Param)
	})
}

// ---------- consent shelf (mutable master data) ----------

// Shelf is the consent shelf with renewal verdicts as of a day.
func (l *Log) Shelf(asOf Date) ConsentShelf {
	return shelfFrom(l.Consents, asOf, l.Tiers)
}

// PutConsent adds or replaces a consent. A consent with no id is new and is
// given one; a consent carrying an id replaces the one with that id.
func (l *Log) PutConsent(in Consent) (Consent, error) {
	in.canonicalise()
	if err := in.Validate(); err != nil {
		return Consent{}, err
	}
	if in.ID == "" {
		in.ID = l.nextConsentID()
		if len(l.Consents) >= MaxConsents {
			return Consent{}, fmt.Errorf("this tool keeps at most %d consents", MaxConsents)
		}
		l.Consents = append(l.Consents, in)
		return in, nil
	}
	for i, c := range l.Consents {
		if c.ID == in.ID {
			l.Consents[i] = in
			return in, nil
		}
	}
	return Consent{}, fmt.Errorf("there is no consent with id %q to update", in.ID)
}

// RemoveConsent drops a consent from the shelf.
func (l *Log) RemoveConsent(id string) bool {
	id = strings.TrimSpace(id)
	for i, c := range l.Consents {
		if c.ID == id {
			l.Consents = append(l.Consents[:i], l.Consents[i+1:]...)
			return true
		}
	}
	return false
}

func (l *Log) nextConsentID() string {
	max := 0
	for _, c := range l.Consents {
		if strings.HasPrefix(c.ID, "c") {
			if n, err := strconv.Atoi(c.ID[1:]); err == nil && n > max {
				max = n
			}
		}
	}
	return "c" + strconv.Itoa(max+1)
}

// SetShop and SetTiers update the settings.
func (l *Log) SetShop(s Shop) {
	s.Name = clip(s.Name)
	s.Locality = clip(s.Locality)
	s.Board = clip(s.Board)
	s.Note = clip(s.Note)
	l.Shop = s
}

func (l *Log) SetTiers(t Tiers) error {
	if err := t.Validate(); err != nil {
		return err
	}
	l.Tiers = t.Normalise()
	return nil
}
