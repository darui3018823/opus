package kernels

// The filters of libopus' pitch_downsample (celt/pitch.c), and the peak
// search of its input silence test.

// HalfBand2 decimates src by two with the filter (1/4, 1/2, 1/4): for
// 1 <= i < len(dst),
//
//	dst[i] = 0.25*src[2i-1] + 0.25*src[2i+1] + 0.5*src[2i]
//
// or, with add set, dst[i] plus that sum. dst[0] is left alone. src must
// hold 2*len(dst) samples.
func HalfBand2(dst, src []float32, add bool) {
	n := len(dst)
	if n == 0 {
		return
	}
	src = src[:2*n]
	done := halfBand2Arch(dst, src, add)
	halfBand2Generic(dst, src, add, 1+done)
}

func halfBand2Generic(dst, src []float32, add bool, from int) {
	for i := from; i < len(dst); i++ {
		w := src[2*i-1:][:3]
		v := float32(0.25*w[0]) + float32(0.25*w[2])
		v += float32(0.5 * w[1])
		if add {
			v = dst[i] + v
		}
		dst[i] = v
	}
}

// FIRInPlace32 adds to every x[i] its filtered past: for the original
// samples x, taken as zero before the start,
//
//	x[i] = x[i] + coef[0]*x[i-1] + coef[1]*x[i-2] + ...
func FIRInPlace32(x, coef []float32) {
	order := len(coef)
	if order == 0 {
		return
	}
	n := len(x)
	// The kernel works down from the end, so that the samples a block reads
	// before its start are still the original ones.
	n -= firInPlace32Arch(x, coef)
	for i := n - 1; i >= order; i-- {
		w := x[i-order:][:order+1]
		sum := w[order]
		for j, c := range coef {
			sum += float32(c * w[order-1-j])
		}
		w[order] = sum
	}
	for i := min(n, order) - 1; i >= 0; i-- {
		sum := x[i]
		for j, c := range coef {
			var v float32
			if i-1-j >= 0 {
				v = x[i-1-j]
			}
			sum += float32(c * v)
		}
		x[i] = sum
	}
}

// MaxAbs64 returns the largest magnitude of the values of x rounded to
// float32, or zero. NaN is ignored.
func MaxAbs64(x []float64) float32 {
	done, peak := maxAbs64Arch(x)
	for _, v := range x[done:] {
		if f := fabs32(float32(v)); f > peak {
			peak = f
		}
	}
	return peak
}

// EnergyEstimate64 returns about the sum of the squares of x rounded to
// float32: all terms are positive, so whatever the order of the additions
// the result is within len(x)*2^-23 of any other order's, relatively. The
// order, and with it the last bits, depends on the build and the CPU; use it
// only to rule out cases that then need no exact sum. A NaN or infinite sum
// stays one.
func EnergyEstimate64(x []float64) float32 {
	done, sum := energy64Arch(x)
	x = x[done:]
	var a, b, c, d float32
	for ; len(x) >= 4; x = x[4:] {
		va, vb, vc, vd := float32(x[0]), float32(x[1]), float32(x[2]), float32(x[3])
		a += float32(va * va)
		b += float32(vb * vb)
		c += float32(vc * vc)
		d += float32(vd * vd)
	}
	for _, v := range x {
		f := float32(v)
		a += float32(f * f)
	}
	return sum + ((a + b) + (c + d))
}

// AbsSumEstimate32 returns about the sum of the magnitudes of x. The bound on
// its error and the caveats are EnergyEstimate64's.
func AbsSumEstimate32(x []float32) float32 {
	done, sum := absSum32Arch(x)
	x = x[done:]
	var a, b, c, d float32
	for ; len(x) >= 4; x = x[4:] {
		a += fabs32(x[0])
		b += fabs32(x[1])
		c += fabs32(x[2])
		d += fabs32(x[3])
	}
	for _, v := range x {
		a += fabs32(v)
	}
	return sum + ((a + b) + (c + d))
}
