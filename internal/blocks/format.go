package blocks

import (
	"math"
	"strconv"
	"strings"
)

// Decoding errors follow ADR 0012. ADR 0015 uses binary i64 values for
// the public digest, independent of this text formatting. In both codecs,
// strings print between double quotes without escaping, integers in decimal,
// and every other number as JavaScript's String(n) prints it, which jsNumber
// reproduces. tests/contracts/testdata/block-vectors.json pins the decoding,
// validation and fingerprint texts; rules_test.go and its TypeScript twin pin
// the ValidateRules texts.

// jsNumber formats f as ECMAScript's Number::toString does: the shortest
// digits that round-trip, in fixed notation for decimal exponents from -6 to
// 20 and in exponent notation ("1e-7", "1.5e+21") outside them.
func jsNumber(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case f == 0:
		return "0" // and -0, as JavaScript prints it
	}
	sign := ""
	if f < 0 {
		sign, f = "-", -f
	}
	// "d.ddde±x": the shortest round-trip digits and the decimal exponent.
	mantissa, exp, _ := strings.Cut(strconv.FormatFloat(f, 'e', -1, 64), "e")
	digits := strings.Replace(mantissa, ".", "", 1)
	e, _ := strconv.Atoi(exp)
	k, n := len(digits), e+1 // f = 0.digits × 10^n
	switch {
	case k <= n && n <= 21:
		return sign + digits + strings.Repeat("0", n-k)
	case 0 < n && n <= 21:
		return sign + digits[:n] + "." + digits[n:]
	case -6 < n && n <= 0:
		return sign + "0." + strings.Repeat("0", -n) + digits
	}
	s := digits[:1]
	if k > 1 {
		s += "." + digits[1:]
	}
	if n-1 >= 0 {
		return sign + s + "e+" + strconv.Itoa(n-1)
	}
	return sign + s + "e-" + strconv.Itoa(1-n)
}
