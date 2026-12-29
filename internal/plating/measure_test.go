package plating

import (
	"encoding/json"
	"testing"
)

func TestParseDecimalGrammar(t *testing.T) {
	ok := []string{"0", "2", "2.0", "0.001", "14", "6.5", "-3", "-0.5", "1000000", "80.50"}
	for _, s := range ok {
		if _, err := ParseDecimal(s); err != nil {
			t.Errorf("ParseDecimal(%q) errored: %v", s, err)
		}
	}
	bad := []string{"1,5", "1,00,00", "80,50", "100,000", "1 000", " 1.5 x", "1.", ".5", "1.2.3", "+2", "2e3", "0x10", "abc", "--1", "1-2"}
	for _, s := range bad {
		if _, err := ParseDecimal(s); err == nil {
			t.Errorf("ParseDecimal(%q) was accepted, want refused", s)
		}
	}
	// An empty string is "not given", not an error.
	if d, err := ParseDecimal("  "); err != nil || d.Given() {
		t.Fatalf("blank should parse to an unset Decimal, got given=%v err=%v", d.Given(), err)
	}
}

func TestDecimalCommaMessageQuotesWhatWasTyped(t *testing.T) {
	_, err := ParseDecimal("1,234.5")
	if err == nil {
		t.Fatal("a comma must be refused")
	}
	if !contains(err.Error(), "1,234.5") {
		t.Fatalf("the error should quote what was typed, got %q", err)
	}
}

func TestDecimalComparisonIsExactAtTheBoundary(t *testing.T) {
	// 0.1 + 0.2 as float64 is 0.30000000000000004; the exact type must not be
	// fooled when a reading sits exactly on its limit.
	limit := MustDecimal("0.3")
	onLimit := MustDecimal("0.3")
	if onLimit.Cmp(limit) != 0 {
		t.Fatalf("a reading exactly on its limit must compare equal")
	}
	if MustDecimal("0.30").Cmp(limit) != 0 {
		t.Fatalf("0.30 and 0.3 are the same number")
	}
	if MustDecimal("0.300001").Cmp(limit) <= 0 {
		t.Fatalf("0.300001 must be above 0.3")
	}
	if MustDecimal("0.299999").Cmp(limit) >= 0 {
		t.Fatalf("0.299999 must be below 0.3")
	}
}

func TestDecimalJSONRoundTrip(t *testing.T) {
	type holder struct {
		V Decimal `json:"v"`
	}
	raw, err := json.Marshal(holder{V: MustDecimal("2.0")})
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"v":"2.0"}` {
		t.Fatalf("marshalled as %s, want the text preserved", raw)
	}
	var back holder
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if back.V.String() != "2.0" {
		t.Fatalf("round trip gave %q", back.V.String())
	}
	// A bare number loads too.
	if err := json.Unmarshal([]byte(`{"v":2.5}`), &back); err != nil {
		t.Fatalf("a bare number should load: %v", err)
	}
	if back.V.Cmp(MustDecimal("2.5")) != 0 {
		t.Fatalf("bare number loaded as %q", back.V.String())
	}
	// An unset value survives as unset.
	raw, _ = json.Marshal(holder{})
	if string(raw) != `{"v":""}` {
		t.Fatalf("an unset decimal marshalled as %s", raw)
	}
	back = holder{V: MustDecimal("9")}
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if back.V.Given() {
		t.Fatal("an empty string must load as unset")
	}
	// A comma in a data file is refused on load, not silently mangled.
	if err := json.Unmarshal([]byte(`{"v":"1,5"}`), &back); err == nil {
		t.Fatal("a comma in the data file must be refused")
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
