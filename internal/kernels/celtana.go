package kernels

// Kernels of the CELT encoder's analysis: the rough distribution of
// spreading_decision and the downmix of the tonality analysis.

// CountBelow counts the x[i] whose x[i]*x[i]*scale is below 1/4, 1/16 and
// 1/64.
func CountBelow(x []float32, scale float32) (n [3]int) {
	// The counts are branch-free: on audio the comparisons are close to
	// random.
	for _, v := range x[countBelowArch(x, scale, &n):] {
		e := float32(v*v) * scale
		n[0] += int(b2u(e < 0.25))
		n[1] += int(b2u(e < 0.0625))
		n[2] += int(b2u(e < 0.015625))
	}
	return n
}

// b2u returns 1 for true and 0 for false; the compiler emits SETcc.
func b2u(b bool) (v uint8) {
	if b {
		v = 1
	}
	return v
}

// DownmixClamp converts samples in [-1, 1] to the CELT signal domain,
// clamped to +6 dBFS: with v = 32768*src[i], or for stereo the sum
// 32768*src[2i] + 32768*src[2i+1], dst[i] is v limited to +-65536, halved for
// stereo. NaN becomes zero.
func DownmixClamp(dst []float32, src []float64, stereo bool) {
	channels := 1
	if stereo {
		channels = 2
	}
	src = src[:channels*len(dst)]
	for i := downmixClampArch(dst, src, stereo); i < len(dst); i++ {
		v := float32(float32(src[channels*i]) * 32768)
		if stereo {
			v += float32(float32(src[2*i+1]) * 32768)
		}
		if v < -65536 {
			v = -65536
		} else if v > 65536 {
			v = 65536
		} else if v != v {
			v = 0
		}
		if stereo {
			v *= 0.5
		}
		dst[i] = v
	}
}

// AbsSumEstimates returns about the sums of the magnitudes of the first n
// values of each row. ok is false if this CPU or n, which must be a multiple
// of 8, has no fast version. The bound on the error and the caveats are
// EnergyEstimate64's.
func AbsSumEstimates(rows *[5][176]float32, n int) (sums [5]float32, ok bool) {
	if n <= 0 || n > len(rows[0]) || n%8 != 0 {
		return sums, false
	}
	ok = absSumRowsArch(rows, n/8, &sums)
	return sums, ok
}
