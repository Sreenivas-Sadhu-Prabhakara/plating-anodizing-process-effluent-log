package plating

import "testing"

// --- mislead 6: consent alerts must follow the 2026 "valid until cancelled" change ---

func TestValidUntilCancelledDoesNotLapseButFeeIsStillWatched(t *testing.T) {
	l := New()
	asOf := MustParseDate("2026-12-29")
	c := Consent{
		Label:               "Consent to Operate (Water Act)",
		ValidUntilCancelled: true,
		FeePaidUntil:        MustParseDate("2027-01-03"), // fee period ends in 5 days
	}
	saved, err := l.PutConsent(c)
	if err != nil {
		t.Fatal(err)
	}
	shelf := l.Shelf(asOf)
	var row ConsentRow
	for _, r := range shelf.Rows {
		if r.Consent.ID == saved.ID {
			row = r
		}
	}
	// Validity does not lapse.
	if row.ValidStatus.Level != LevelNone {
		t.Fatalf("a valid-until-cancelled consent must not lapse, got %q", row.ValidStatus.Level)
	}
	if row.ValidWatched {
		t.Fatal("validity must not be a watched date when the consent is valid until cancelled")
	}
	// But the fee is watched and raises the alert.
	if !row.FeeWatched {
		t.Fatal("the fee-paid-until date must be watched")
	}
	if row.Worst.Level != LevelUrgent {
		t.Fatalf("the fee due in 5 days must drive an urgent alert, got %q", row.Worst.Level)
	}
}

func TestPrintedValidityDateStillAlertsWhenNotCancelled(t *testing.T) {
	l := New()
	asOf := MustParseDate("2026-12-29")
	// An older consent that still prints a fixed validity date and has not been
	// re-characterised as valid-until-cancelled.
	c := Consent{Label: "Consent to Operate (older grant)", ValidUntil: MustParseDate("2027-02-01")}
	saved, _ := l.PutConsent(c)
	row := l.Shelf(asOf).Rows[0]
	if row.Consent.ID != saved.ID {
		t.Fatal("expected our consent")
	}
	if !row.ValidWatched {
		t.Fatal("a printed validity date must be watched when the consent is not valid-until-cancelled")
	}
	if row.ValidStatus.Level == LevelNone {
		t.Fatal("it must not read as non-lapsing")
	}
}

func TestConsentWithNoDatesReadsUnknownNotClear(t *testing.T) {
	l := New()
	saved, _ := l.PutConsent(Consent{Label: "Hazardous waste authorisation"})
	row := l.Shelf(MustParseDate("2026-12-29")).Rows[0]
	if row.Consent.ID != saved.ID {
		t.Fatal("expected our consent")
	}
	if row.Worst.Level != LevelUnknown {
		t.Fatalf("a consent with no dates and not marked perpetual must be unknown (amber), got %q", row.Worst.Level)
	}
}

func TestConsentValidityBeforeIssueIsRefused(t *testing.T) {
	l := New()
	_, err := l.PutConsent(Consent{Label: "x", IssuedOn: MustParseDate("2026-06-01"), ValidUntil: MustParseDate("2026-01-01")})
	if err == nil {
		t.Fatal("a validity date before the issue date must be refused")
	}
}

func TestConsentExpiryIsOptional(t *testing.T) {
	l := New()
	// The whole point of the 2026 change: a consent with only a fee date and no
	// expiry is legitimate and must save.
	if _, err := l.PutConsent(Consent{Label: "CTO", ValidUntilCancelled: true, FeePaidUntil: MustParseDate("2031-01-01")}); err != nil {
		t.Fatalf("a consent with no expiry date must be allowed: %v", err)
	}
}

func TestConsentUpsertAndRemove(t *testing.T) {
	l := New()
	saved, _ := l.PutConsent(Consent{Label: "CTO"})
	saved.Label = "Consent to Operate"
	if _, err := l.PutConsent(saved); err != nil {
		t.Fatal(err)
	}
	if len(l.Consents) != 1 {
		t.Fatalf("updating by id must not add a row, got %d", len(l.Consents))
	}
	if l.Consents[0].Label != "Consent to Operate" {
		t.Fatal("the update did not take")
	}
	if !l.RemoveConsent(saved.ID) {
		t.Fatal("remove should report it removed one")
	}
	if len(l.Consents) != 0 {
		t.Fatal("the consent was not removed")
	}
}
