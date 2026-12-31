package kernels

import "math"

// exp2Frac[i] is 2**(i/64).
var exp2Frac = func() (t [64]float64) {
	for i := range t {
		t[i] = math.Exp2(float64(i) / 64)
	}
	return t
}()

// The Taylor coefficients of 2**r.
const (
	exp2C1 = math.Ln2
	exp2C2 = exp2C1 * exp2C1 / 2
	exp2C3 = exp2C2 * exp2C1 / 3
	exp2C4 = exp2C3 * exp2C1 / 4
	exp2C5 = exp2C4 * exp2C1 / 5
)

// Exp2 returns the correctly rounded float32 2**x and true, or false if x is
// outside (-120, 120) or the rounding is too close to call.
//
// It splits x into k/64 + r and evaluates 2**r as a polynomial in float64.
// The relative error is below 2**-50, so the float32 rounding is decided
// unless the discarded 29 bits lie within 64 units of the halfway point.
func Exp2(x float32) (float32, bool) {
	if !(x > -120 && x < 120) {
		return 0, false
	}
	// Biased by 128 the argument is positive, so the conversion truncates
	// downwards and r is in [0, 1/64).
	x64 := float64(x) + 128
	// The index is below 15872, so uint32 keeps the conversion on the
	// 32-bit lowering that has no out-of-range FMA correction path.
	k := uint32(x64 * 64)
	r := x64 - float64(float64(k)*(1.0/64))
	p := exp2C4 + float64(r*exp2C5)
	p = exp2C3 + float64(r*p)
	p = exp2C2 + float64(r*p)
	p = exp2C1 + float64(r*p)
	t := exp2Frac[k%64]
	y := t + float64(t*float64(r*p))
	bits := math.Float64bits(y)
	if low := bits & (1<<29 - 1); low-(1<<28-64) <= 128 {
		return 0, false
	}
	return float32(math.Float64frombits(bits + uint64(k/64)<<52 - 128<<52)), true
}

// Exp2s sets dst[i] to Exp2(src[i]) up to the first i for which that fails,
// and returns that i, or len(src).
func Exp2s(dst, src []float32) int {
	dst = dst[:len(src)]
	for i := exp2Arch(dst, src); i < len(src); i++ {
		y, ok := Exp2(src[i])
		if !ok {
			return i
		}
		dst[i] = y
	}
	return len(src)
}
