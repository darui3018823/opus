package celt

import "math"

// logSteps is the number of table intervals per octave of scaledLog32.
const logSteps = 64

// logTable[i] covers mantissas from 1+i/64 up: inv approximates the
// reciprocal of the interval's centre (of its lower end for i = 0, and half
// the reciprocal of its upper end for the last one, so that r is exactly
// x-1 around 1), with few enough bits that its product with a float32
// mantissa is exact, and log is -log(inv).
var logTable = func() (t [logSteps]struct{ inv, log float64 }) {
	for i := range t {
		inv := logSteps / (logSteps + float64(i) + 0.5)
		switch i {
		case 0:
			inv = 1
		case logSteps - 1:
			inv = 0.5
		}
		inv = float64(float32(inv))
		t[i].inv, t[i].log = inv, -math.Log(inv)
	}
	return t
}()

// scaledLog32 returns float32(k*math.Log(x)) for a k near 1.
//
// The common path adds a table value and a polynomial in float64. It
// rounds to the same float32 as math.Log unless the discarded 29 bits lie
// close to the halfway point; those arguments, results near zero, where the
// exponent's term cancels, and arguments that are not positive normal
// numbers take math.Log.
func scaledLog32(k float64, x float32) float32 {
	bits := math.Float32bits(x)
	if bits-0x00800000 >= 0x7f800000-0x00800000 {
		return float32(k * math.Log(float64(x)))
	}
	e := int32(bits>>23) - 127
	t := &logTable[bits>>17%logSteps]
	m := float64(math.Float32frombits(bits&(1<<23-1) | 127<<23))
	r := float64(m*t.inv) - 1 // |r| <= 1/64
	r2 := float64(r * r)
	// log(1+r) = r - r^2/2 + r^3/3 - ...
	p := float64(r2*(float64(r*(1.0/9))-1.0/8)) + (float64(r*(1.0/7)) - 1.0/6)
	p = float64(r2*p) + (float64(r*(1.0/5)) - 1.0/4)
	p = float64(r2*p) + (float64(r*(1.0/3)) - 1.0/2)
	y := k * (float64(float64(e)*math.Ln2) + t.log + (r + float64(r2*p)))
	yb := math.Float64bits(y)
	if low := yb & (1<<29 - 1); low-(1<<28-1024) <= 2048 || y < 1.0/32 && y > -1.0/32 {
		return float32(k * math.Log(float64(x)))
	}
	return float32(y)
}
