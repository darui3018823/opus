package kernels

// Estimates of float32 sums that only feed comparisons. The additions run in
// an order that depends on the build and the CPU, and so do the last bits:
// use a result only to rule out cases that then need no exact sum. Any two
// orders of n additions differ by at most n*2^-23 of the sum of the terms'
// magnitudes. A NaN or infinite term leaves the result NaN or infinite.

// DotEstimate32 returns about the sum of x[i]*y[i] and the sum of the
// products' magnitudes over i < len(x).
func DotEstimate32(x, y []float32) (dot, mag float32) {
	y = y[:len(x)]
	var sums [2]float32
	done := dotEstimateArch(x, y, &sums)
	x, y = x[done:], y[done:]
	var a, b, c, d float32
	for ; len(x) >= 2 && len(y) >= 2; x, y = x[2:], y[2:] {
		u, v := float32(x[0]*y[0]), float32(x[1]*y[1])
		a += u
		b += v
		c += fabs32(u)
		d += fabs32(v)
	}
	if len(x) == 1 {
		u := float32(x[0] * y[0])
		a += u
		c += fabs32(u)
	}
	return sums[0] + (a + b), sums[1] + (c + d)
}

// StereoAbsEstimate returns about the sums of |l[i]| + |r[i]| and of
// |l[i]+r[i]| + |l[i]-r[i]| over i < len(l).
func StereoAbsEstimate(l, r []float32) (lr, ms float32) {
	r = r[:len(l)]
	var sums [2]float32
	var a, b, c, d float32
	for i := stereoAbsEstimateArch(l, r, &sums); i < len(l); i++ {
		x, y := l[i], r[i]
		a += fabs32(x)
		b += fabs32(y)
		c += fabs32(x + y)
		d += fabs32(x - y)
	}
	return sums[0] + (a + b), sums[1] + (c + d)
}

// EnergyEstimates returns about the energies of x and y, or with midSide
// those of x+y and x-y.
func EnergyEstimates(x, y []float32, midSide bool) (a, b float32) {
	y = y[:len(x)]
	var sums [2]float32
	done := energyEstimatesArch(x, y, midSide, &sums)
	x, y = x[done:], y[done:]
	if midSide {
		for i, u := range x {
			v := y[i]
			m, s := u+v, u-v
			a += float32(m * m)
			b += float32(s * s)
		}
	} else {
		for i, u := range x {
			v := y[i]
			a += float32(u * u)
			b += float32(v * v)
		}
	}
	return sums[0] + a, sums[1] + b
}
