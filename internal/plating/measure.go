package plating

import (
	"encoding/json"
	"fmt"
	"math/big"
	"strings"
)

// Decimal is an exact decimal number — a bath temperature, a current, a
// concentration in milligrams per litre, a pH. It is never a binary float,
// because an effluent reading that sits exactly on a discharge limit must
// compare as equal to that limit and not a hair above or below it: 0.1 + 0.2
// in float64 is not 0.3, and a tool that judged a discharge standard that way
// would call a compliant sample an exceedance, or the reverse.
//
// The value is kept both as the exact rational the operator typed and as the
// text they typed it in, so what is shown back is what was entered and the
// comparison is exact.
type Decimal struct {
	rat  *big.Rat // nil means "not given", which is a real state for an optional limit
	text string
}

// ParseDecimal reads a plain decimal number. An empty string is "not given"
// and is not an error, because an optional limit left blank is a legitimate
// answer from a form. A comma is refused outright rather than stripped: a tool
// that quietly turned "1,5" into 15 or "80,50" into 8050 is a known way to
// record a wrong reading, so the number must be typed as 1.5 or 80.50.
func ParseDecimal(raw string) (Decimal, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return Decimal{}, nil
	}
	if strings.ContainsAny(s, ", ") {
		return Decimal{}, fmt.Errorf("%q is not a plain number — type it as 1234.5, not with a comma or a space", raw)
	}
	if !plainDecimal(s) {
		return Decimal{}, fmt.Errorf("%q is not a number this tool reads — use digits, one optional dot, and an optional leading minus", raw)
	}
	r := new(big.Rat)
	if _, ok := r.SetString(s); !ok {
		return Decimal{}, fmt.Errorf("%q is not a number this tool reads", raw)
	}
	return Decimal{rat: r, text: s}, nil
}

// plainDecimal enforces the grammar  -?digits(.digits)?  so that exponent
// forms, hex, and the leading "+" that big.Rat would otherwise accept are all
// refused. The comparison is only meaningful for numbers the operator can read
// back off a meter.
func plainDecimal(s string) bool {
	if s == "" {
		return false
	}
	i := 0
	if s[0] == '-' {
		i = 1
	}
	digitsBefore, digitsAfter, seenDot := 0, 0, false
	for ; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			if seenDot {
				digitsAfter++
			} else {
				digitsBefore++
			}
		case c == '.':
			if seenDot {
				return false
			}
			seenDot = true
		default:
			return false
		}
	}
	if seenDot {
		return digitsBefore > 0 && digitsAfter > 0
	}
	return digitsBefore > 0
}

// MustDecimal is for tests and shipped literals, where a bad number is a bug.
func MustDecimal(raw string) Decimal {
	d, err := ParseDecimal(raw)
	if err != nil {
		panic(err)
	}
	return d
}

// Given reports whether a value was entered. A limit that was never set is not
// the same as a limit of zero, and the difference decides whether a reading is
// assessed at all.
func (d Decimal) Given() bool { return d.rat != nil }

// String renders the number as it was typed, or an empty string when unset.
func (d Decimal) String() string {
	if d.rat == nil {
		return ""
	}
	return d.text
}

// Cmp compares two given decimals: -1, 0 or +1. Comparing an unset decimal is
// a programming error and panics, because every caller checks Given first.
func (d Decimal) Cmp(o Decimal) int {
	if d.rat == nil || o.rat == nil {
		panic("plating: Cmp on an unset Decimal")
	}
	return d.rat.Cmp(o.rat)
}

// Negative reports whether a given value is below zero.
func (d Decimal) Negative() bool { return d.rat != nil && d.rat.Sign() < 0 }

// MarshalJSON writes the number as the text string the interface expects, and
// an unset value as "" so a blank limit survives the trip as blank.
func (d Decimal) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

// UnmarshalJSON accepts the text string and also a JSON number, so a data file
// or an import that wrote 2 rather than "2" still loads.
func (d *Decimal) UnmarshalJSON(raw []byte) error {
	s := strings.TrimSpace(string(raw))
	if s == "null" {
		*d = Decimal{}
		return nil
	}
	if len(s) >= 2 && s[0] == '"' {
		var str string
		if err := json.Unmarshal(raw, &str); err != nil {
			return err
		}
		parsed, err := ParseDecimal(str)
		if err != nil {
			return err
		}
		*d = parsed
		return nil
	}
	parsed, err := ParseDecimal(s) // a bare JSON number
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}
