package plating

import (
	"fmt"
	"sort"
)

// Level is how close a watched date is to lapsing.
type Level string

const (
	// LevelNone is a consent that does not lapse on this date — the 2026
	// "valid until cancelled" state. It is shown so the operator can see it is
	// there, not because it needs watching.
	LevelNone Level = "none"
	// LevelUnknown is a date that was never recorded. It is not safe to call a
	// consent current when no date is on file, so it reads amber.
	LevelUnknown Level = "unknown"
	LevelOK      Level = "ok"
	LevelNotice  Level = "notice"
	LevelWarn    Level = "warn"
	LevelUrgent  Level = "urgent"
	LevelExpired Level = "expired"
)

// Tiers are the escalating reminder thresholds in days before a watched date.
type Tiers struct {
	NoticeDays int `json:"noticeDays"`
	WarnDays   int `json:"warnDays"`
	UrgentDays int `json:"urgentDays"`
}

// DefaultTiers is 60, 30 and 7 days.
func DefaultTiers() Tiers {
	return Tiers{NoticeDays: DefaultNoticeDays, WarnDays: DefaultWarnDays, UrgentDays: DefaultUrgentDays}
}

// Validate rejects a tier set that cannot mean anything.
func (t Tiers) Validate() error {
	for _, n := range []struct {
		label string
		days  int
	}{
		{"first reminder", t.NoticeDays},
		{"second reminder", t.WarnDays},
		{"final reminder", t.UrgentDays},
	} {
		if n.days < 0 {
			return fmt.Errorf("the %s cannot be a negative number of days", n.label)
		}
		if n.days > MaxTierDays {
			return fmt.Errorf("the %s at %d days is further ahead than this tool will look (%d days)", n.label, n.days, MaxTierDays)
		}
	}
	return nil
}

// Normalise sorts the three tiers widest-first, so an operator who types them
// in reading order still gets reminders that escalate.
func (t Tiers) Normalise() Tiers {
	days := []int{t.NoticeDays, t.WarnDays, t.UrgentDays}
	for i := range days {
		if days[i] < 0 {
			days[i] = 0
		}
		if days[i] > MaxTierDays {
			days[i] = MaxTierDays
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(days)))
	return Tiers{NoticeDays: days[0], WarnDays: days[1], UrgentDays: days[2]}
}

// Days lists the tiers widest to narrowest, for the interface to print.
func (t Tiers) Days() []int {
	n := t.Normalise()
	return []int{n.NoticeDays, n.WarnDays, n.UrgentDays}
}

// Status is the verdict on one watched date as of one day.
type Status struct {
	Level    Level  `json:"level"`
	DaysLeft int    `json:"daysLeft"`
	TierDays int    `json:"tierDays"`
	Label    string `json:"label"`
	Colour   string `json:"colour"`
}

// StatusOf is the whole alert rule, written once. A consent is current through
// the whole of its date — one that says "valid until 31 December" is good on
// the 31st — so the date itself is nought days left and not yet expired. It
// becomes expired on the following day.
func StatusOf(date Date, asOf Date, doesNotLapse bool, tiers Tiers) Status {
	if doesNotLapse {
		return Status{Level: LevelNone, Label: "does not lapse", Colour: "grey"}
	}
	if date.Zero() {
		return Status{Level: LevelUnknown, Label: "no date recorded", Colour: "amber"}
	}
	t := tiers.Normalise()
	left := DaysBetween(asOf, date)
	switch {
	case left < 0:
		return Status{Level: LevelExpired, DaysLeft: left, Label: fmt.Sprintf("lapsed %s ago", plural(-left, "day", "days")), Colour: "red"}
	case left <= t.UrgentDays:
		return Status{Level: LevelUrgent, DaysLeft: left, TierDays: t.UrgentDays, Label: leftLabel(left), Colour: "red"}
	case left <= t.WarnDays:
		return Status{Level: LevelWarn, DaysLeft: left, TierDays: t.WarnDays, Label: leftLabel(left), Colour: "amber"}
	case left <= t.NoticeDays:
		return Status{Level: LevelNotice, DaysLeft: left, TierDays: t.NoticeDays, Label: leftLabel(left), Colour: "amber"}
	default:
		return Status{Level: LevelOK, DaysLeft: left, Label: leftLabel(left), Colour: "green"}
	}
}

func leftLabel(days int) string {
	if days == 0 {
		return "due today"
	}
	return plural(days, "day", "days") + " left"
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// rank orders a shelf worst-first.
func (s Status) rank() int {
	switch s.Level {
	case LevelExpired:
		return 0
	case LevelUrgent:
		return 1
	case LevelWarn:
		return 2
	case LevelUnknown:
		return 3
	case LevelNotice:
		return 4
	case LevelOK:
		return 5
	default:
		return 6
	}
}
