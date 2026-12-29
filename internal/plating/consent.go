package plating

import (
	"fmt"
	"sort"
	"strings"
)

// Consent is one document on the shelf: a pollution-board consent, a hazardous-
// waste authorisation, an ENRO or DENR permit. It is editable master data, not
// a log line — a reminder of a piece of paper and when it next needs attention,
// with a note of where the paper itself is kept. No document is ever uploaded.
//
// The validity model follows the 2026 amendment to the Indian consent
// guidelines (G.S.R. 63(E), in force 27 January 2026): a Consent to Operate,
// once granted, stays valid until it is cancelled, and the State may collect a
// one-time fee covering 5 to 25 years, due again when that period ends. So the
// expiry date is OPTIONAL, "valid until cancelled" is its own state, and the
// fee-paid-until date is tracked separately. Many consents issued earlier still
// print a fixed validity date; that printed date is kept, and the operator says
// whether it still governs or the consent is now valid until cancelled.
type Consent struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Authority string `json:"authority"`
	Number    string `json:"number"`
	IssuedOn  Date   `json:"issuedOn"`

	// ValidUntil is the validity date as printed on the consent, if it has one.
	// Optional.
	ValidUntil Date `json:"validUntil"`
	// ValidUntilCancelled records that this consent now stays valid until
	// cancelled under the 2026 rule. When set, the printed ValidUntil (if any)
	// is treated as historical and does not raise a lapse alert.
	ValidUntilCancelled bool `json:"validUntilCancelled"`
	// FeePaidUntil is the end of the period the consent fee covers; the fee
	// falls due again when it ends. Optional.
	FeePaidUntil Date `json:"feePaidUntil"`

	DocRef string `json:"docRef"`
	Notes  string `json:"notes"`
}

func (c *Consent) canonicalise() {
	c.ID = strings.TrimSpace(c.ID)
	c.Label = clip(c.Label)
	c.Authority = clip(c.Authority)
	c.Number = clip(c.Number)
	c.DocRef = clip(c.DocRef)
	c.Notes = clip(c.Notes)
}

// Validate refuses a consent that cannot mean anything.
func (c Consent) Validate() error {
	if strings.TrimSpace(c.Label) == "" {
		return fmt.Errorf("the consent needs a name — what does the paper call it?")
	}
	if err := boundYear(c.IssuedOn); err != nil {
		return err
	}
	if err := boundYear(c.ValidUntil); err != nil {
		return err
	}
	if err := boundYear(c.FeePaidUntil); err != nil {
		return err
	}
	if !c.IssuedOn.Zero() && !c.ValidUntil.Zero() && c.ValidUntil.Before(c.IssuedOn) {
		return fmt.Errorf("%s cannot be valid until %s, before it was issued on %s", c.Label, c.ValidUntil, c.IssuedOn)
	}
	return nil
}

// ConsentRow is a consent with its renewal verdicts as of a day: one for its
// validity (unless it is valid until cancelled) and one for its fee period.
type ConsentRow struct {
	Consent      Consent `json:"consent"`
	ValidStatus  Status  `json:"validStatus"`
	FeeStatus    Status  `json:"feeStatus"`
	FeeWatched   bool    `json:"feeWatched"`
	ValidWatched bool    `json:"validWatched"`
	// Worst is the more urgent of the two watched statuses, used to sort and to
	// summarise the shelf.
	Worst Status `json:"worst"`
}

// row builds the verdicts for one consent.
func (c Consent) row(asOf Date, tiers Tiers) ConsentRow {
	out := ConsentRow{Consent: c}

	// Validity. If the consent is valid until cancelled it does not lapse on a
	// date; a printed date, if present, is historical and not an alert.
	out.ValidStatus = StatusOf(c.ValidUntil, asOf, c.ValidUntilCancelled, tiers)
	out.ValidWatched = !c.ValidUntilCancelled && !c.ValidUntil.Zero()

	// Fee period. This is always a real watched date when one is set.
	out.FeeWatched = !c.FeePaidUntil.Zero()
	if out.FeeWatched {
		out.FeeStatus = StatusOf(c.FeePaidUntil, asOf, false, tiers)
	} else {
		out.FeeStatus = Status{Level: LevelUnknown, Label: "no fee-paid-until date recorded", Colour: "amber"}
	}

	out.Worst = worseOf(watchedStatuses(out)...)
	return out
}

func watchedStatuses(r ConsentRow) []Status {
	var ss []Status
	if r.ValidWatched {
		ss = append(ss, r.ValidStatus)
	}
	if r.FeeWatched {
		ss = append(ss, r.FeeStatus)
	}
	if len(ss) == 0 {
		// Nothing to watch: if it is valid until cancelled and no fee date is
		// set, that is a quiet grey; otherwise it is an amber "no date".
		if r.Consent.ValidUntilCancelled {
			return []Status{{Level: LevelNone, Label: "valid until cancelled; no fee date set", Colour: "grey"}}
		}
		return []Status{{Level: LevelUnknown, Label: "no date recorded", Colour: "amber"}}
	}
	return ss
}

func worseOf(ss ...Status) Status {
	worst := ss[0]
	for _, s := range ss[1:] {
		if s.rank() < worst.rank() {
			worst = s
		}
	}
	return worst
}

// ConsentShelf is every consent with its verdicts, worst first.
type ConsentShelf struct {
	AsOf   Date         `json:"asOf"`
	Rows   []ConsentRow `json:"rows"`
	Counts ShelfCounts  `json:"counts"`
}

// ShelfCounts summarises the shelf for the strip of figures above it.
type ShelfCounts struct {
	Lapsed  int `json:"lapsed"`
	Urgent  int `json:"urgent"`
	Soon    int `json:"soon"`
	Unknown int `json:"unknown"`
	OK      int `json:"ok"`
	Total   int `json:"total"`
}

func shelfFrom(consents []Consent, asOf Date, tiers Tiers) ConsentShelf {
	shelf := ConsentShelf{AsOf: asOf, Rows: []ConsentRow{}}
	for _, c := range consents {
		shelf.Rows = append(shelf.Rows, c.row(asOf, tiers))
	}
	sort.SliceStable(shelf.Rows, func(i, j int) bool {
		a, b := shelf.Rows[i], shelf.Rows[j]
		if ra, rb := a.Worst.rank(), b.Worst.rank(); ra != rb {
			return ra < rb
		}
		return strings.ToLower(a.Consent.Label) < strings.ToLower(b.Consent.Label)
	})
	for _, r := range shelf.Rows {
		shelf.Counts.Total++
		switch r.Worst.Level {
		case LevelExpired:
			shelf.Counts.Lapsed++
		case LevelUrgent:
			shelf.Counts.Urgent++
		case LevelWarn, LevelNotice:
			shelf.Counts.Soon++
		case LevelUnknown:
			shelf.Counts.Unknown++
		default:
			shelf.Counts.OK++
		}
	}
	return shelf
}
