package celt

import (
	"math"
	"math/big"
)

const celtExp2Precision = 256

var celtLn2 = func() *big.Float {
	v, _, err := big.ParseFloat(
		"0.693147180559945309417232121458176568075500134360255254120680009493393621969694715605863326996418687",
		10, celtExp2Precision, big.ToNearestEven,
	)
	if err != nil {
		panic(err)
	}
	return v
}()

// exp2Frac[i] is 2**(i/64).
var exp2Frac = func() (t [64]float64) {
	for i := range t {
		t[i] = math.Exp2(float64(i) / 64)
	}
	return t
}()

// celtExp2RoundedFloat32 returns correctly rounded float32 2**x. This
// mirrors the float result produced by libopus' celt_exp2_db while avoiding a
// platform-libm dependency in the Pure Go decoder.
//
// The common path splits x into k/64 + r and evaluates 2**r as a polynomial
// in float64. Its relative error is below 2**-50, so the float32 rounding is
// decided unless the discarded 29 bits lie within 64 units of the halfway
// point; those arguments, and results outside the normal float32 range, take
// celtExp2Slow.
func celtExp2RoundedFloat32(x float32) float32 {
	if !(x > -120 && x < 120) {
		return celtExp2Slow(x)
	}
	const (
		c1 = math.Ln2
		c2 = c1 * c1 / 2
		c3 = c2 * c1 / 3
		c4 = c3 * c1 / 4
		c5 = c4 * c1 / 5
	)
	// Biased by 128 the argument is positive, so the conversion truncates
	// downwards and r is in [0, 1/64).
	x64 := float64(x) + 128
	k := uint(x64 * 64)
	r := x64 - float64(float64(k)*(1.0/64))
	p := c4 + float64(r*c5)
	p = c3 + float64(r*p)
	p = c2 + float64(r*p)
	p = c1 + float64(r*p)
	t := exp2Frac[k%64]
	y := t + float64(t*float64(r*p))
	bits := math.Float64bits(y)
	if low := bits & (1<<29 - 1); low-(1<<28-64) <= 128 {
		return celtExp2Slow(x)
	}
	return float32(math.Float64frombits(bits + uint64(k/64)<<52 - 128<<52))
}

// celtExp2Slow is celtExp2RoundedFloat32 through math.Exp2. If its double
// result lies extremely close to a float32 rounding boundary, a 256-bit
// Taylor evaluation resolves the tie.
func celtExp2Slow(x float32) float32 {
	y := math.Exp2(float64(x))
	result := float32(y)
	if result == 0 || math.IsInf(float64(result), 0) || math.IsNaN(y) {
		return result
	}

	result64 := float64(result)
	var adjacent float32
	if y >= result64 {
		adjacent = math.Nextafter32(result, float32(math.Inf(1)))
	} else {
		adjacent = math.Nextafter32(result, 0)
	}
	midpoint := result64 + float64((float64(adjacent)-result64)*0.5)
	if math.Abs(y-midpoint) > math.Abs(y)*1e-12 {
		return result
	}
	return celtExp2BigFloat32(x)
}

func celtExp2BigFloat32(x float32) float32 {
	x64 := float64(x)
	integer := int(math.Floor(x64))
	fraction := new(big.Float).SetPrec(celtExp2Precision).SetFloat64(x64 - float64(integer))
	z := new(big.Float).SetPrec(celtExp2Precision).Mul(
		fraction,
		new(big.Float).SetPrec(celtExp2Precision).Set(celtLn2),
	)

	one := new(big.Float).SetPrec(celtExp2Precision).SetInt64(1)
	sum := new(big.Float).SetPrec(celtExp2Precision).Set(one)
	term := new(big.Float).SetPrec(celtExp2Precision).Set(one)
	for n := int64(1); n <= 80; n++ {
		term.Mul(term, z)
		term.Quo(term, new(big.Float).SetPrec(celtExp2Precision).SetInt64(n))
		sum.Add(sum, term)
	}

	scaled := new(big.Float).SetPrec(celtExp2Precision).SetMantExp(sum, integer)
	result, _ := scaled.Float32()
	return result
}
