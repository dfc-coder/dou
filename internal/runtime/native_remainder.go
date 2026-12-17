package runtime

import "math"

// maxExactInt is the largest magnitude below which every integer is exactly
// representable as a float64, so integer arithmetic matches float arithmetic.
const maxExactInt = 1 << 53

// nativeRemainder implements the ECMAScript % operator on numbers. Integer
// operands (the common case) use an integer remainder, which is much cheaper
// than math.Mod; everything else, including NaN, infinities, fractions and a
// zero divisor, falls back to math.Mod.
func nativeRemainder(a, b float64) float64 {
	if math.Abs(a) < maxExactInt && math.Abs(b) < maxExactInt {
		ia, ib := int64(a), int64(b)
		if ib != 0 && float64(ia) == a && float64(ib) == b {
			r := ia % ib
			if r == 0 && math.Signbit(a) {
				return math.Copysign(0, -1) // the result takes the dividend's sign
			}
			return float64(r)
		}
	}
	return math.Mod(a, b)
}
