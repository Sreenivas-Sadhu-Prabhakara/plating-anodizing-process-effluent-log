package plating

import (
	"fmt"
	"strings"
)

// Assessment is the verdict on one effluent reading against one limit. The
// states are deliberately distinct: a reading with no limit set is NOT "within
// limit", it is "not assessed", because a blank limit read as a pass is exactly
// how a tool turns a missing standard into false reassurance.
type Assessment string

const (
	// NotAssessed means no limit was in force for this parameter when the
	// reading was recorded. Nothing has been judged.
	NotAssessed Assessment = "notAssessed"
	// Within means the reading is inside the range that was in force.
	Within Assessment = "within"
	// Exceeds means the reading is above the upper limit — a discharge
	// exceedance.
	Exceeds Assessment = "exceeds"
	// BelowRange means the reading is below the lower bound, which for pH is as
	// much an out-of-spec discharge as being above it.
	BelowRange Assessment = "belowRange"
)

// ParamLimit is one row of the operator's own effluent-limit table: the bound
// a parameter is held to, who set it, and whether the operator has confirmed it
// against the current standard. This tool ships none of these; they are the
// operator's to enter and own.
type ParamLimit struct {
	Param string `json:"param"`
	Unit  string `json:"unit"`
	// Min and Max are each optional. A metal has an upper limit only; pH has
	// both. A limit with neither bound set assesses nothing, which is refused
	// on save.
	Min Decimal `json:"min"`
	Max Decimal `json:"max"`
	// Source is the circular, notification or consent condition the figure is
	// read from; SourceDate is its effective date, in the operator's own words.
	Source     string `json:"source"`
	SourceDate string `json:"sourceDate"`
	// Verified records that the operator has checked this figure against the
	// current standard. Until then every assessment made with it is stamped
	// unverified in the interface.
	Verified bool `json:"verified"`
}

// canonKey folds a parameter name to its identity: lower case, with spaces and
// punctuation removed, so "Total Chromium", "total chromium" and "Total-Cr"
// are not silently kept as three different parameters that never match a
// reading.
func canonKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (l ParamLimit) key() string { return canonKey(l.Param) }

// HasBound reports whether the limit judges anything at all.
func (l ParamLimit) HasBound() bool { return l.Min.Given() || l.Max.Given() }

// Validate refuses a limit that cannot mean anything, telling the operator
// rather than quietly repairing it.
func (l ParamLimit) Validate() error {
	if strings.TrimSpace(l.Param) == "" {
		return fmt.Errorf("a limit needs a parameter name")
	}
	if !l.HasBound() {
		return fmt.Errorf("the limit for %s needs a maximum, a minimum, or both — a row with neither assesses nothing", l.Param)
	}
	if l.Min.Negative() || l.Max.Negative() {
		return fmt.Errorf("the limit for %s cannot be negative", l.Param)
	}
	if l.Min.Given() && l.Max.Given() && l.Min.Cmp(l.Max) > 0 {
		return fmt.Errorf("the limit for %s has its minimum (%s) above its maximum (%s)", l.Param, l.Min, l.Max)
	}
	return nil
}

// AssessAgainst is the whole judgement rule, in one place, applied to bounds
// that were snapshotted into an entry when the reading was recorded.
//
// "Shall not exceed" is read as it is written: a reading exactly on the upper
// limit is within, and only a reading above it exceeds. The same for the lower
// bound — exactly on it is within.
func AssessAgainst(value, min, max Decimal) Assessment {
	if !min.Given() && !max.Given() {
		return NotAssessed
	}
	if min.Given() && value.Cmp(min) < 0 {
		return BelowRange
	}
	if max.Given() && value.Cmp(max) > 0 {
		return Exceeds
	}
	return Within
}

// OutOfSpec reports whether an assessment is a discharge the operator must act
// on. "Not assessed" is NOT out of spec and is NOT in spec — it is unjudged,
// and the interface says so in those words.
func (a Assessment) OutOfSpec() bool { return a == Exceeds || a == BelowRange }
