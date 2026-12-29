package plating

// This tool ships NO effluent discharge limit, NO bath-chemistry target and NO
// consent fee figure, on purpose.
//
// The discharge standards that an electroplating or anodizing unit is held to —
// the limits for total chromium, hexavalent chromium, nickel, zinc, copper,
// cyanide, pH and the rest — are set by regulation and revised, and they differ
// by the authority and the kind of discharge. The catalog entry's law_check
// confirmed only the 2026 change to how long a Consent to Operate stays valid;
// it says in as many words that the effluent limits were "NOT SETTLED … look it
// up yourself or make it a user-set value." An authoritative-looking wrong
// limit is far more dangerous than an empty field the operator has to fill, so
// every limit in this tool is the operator's own, entered against the source
// and the effective date they are reading it from, and shown as unverified
// until they confirm it.
//
// The one thing this file does assert is arithmetic caps, so a slipped digit
// cannot swallow the log.

const (
	// MaxEntries caps the append-only log. A job shop records a few thousand
	// batches and effluent samples a year; the cap exists only so a broken
	// import cannot fill the disk, and it is far above any real year.
	MaxEntries = 100000

	// MaxReadings caps the named readings on one batch entry (bath temperature,
	// current, concentration, time, and so on).
	MaxReadings = 40

	// MaxParams caps the measured parameters on one effluent entry.
	MaxParams = 40

	// MaxLimits caps the effluent-limit table the operator keeps.
	MaxLimits = 200

	// MaxConsents caps the consent-document shelf.
	MaxConsents = 500

	// MaxTextLen caps every free-text field, so a pasted document cannot bloat
	// the data file.
	MaxTextLen = 500
)

// HashVersionV1 tags the canonical form the hash chain is built from. It is
// stored inside every entry so that if a later version of this tool adds a
// field to an entry, the entries written by this version keep verifying under
// the form they were written in, instead of every old chain reading as broken.
const HashVersionV1 = "pael-entry-v1"

// Default reminder tiers for the consent shelf, in days before a watched date.
// Sixty days is about when a renewal that needs a fresh analysis report and a
// site inspection can still be started calmly; thirty is the last comfortable
// moment; seven is an emergency. These are this tool's own convention, not a
// requirement of any pollution board, and the operator sets their own.
const (
	DefaultNoticeDays = 60
	DefaultWarnDays   = 30
	DefaultUrgentDays = 7
)

// MaxTierDays caps a reminder tier so a mistyped figure cannot swallow the
// whole shelf.
const MaxTierDays = 3650
