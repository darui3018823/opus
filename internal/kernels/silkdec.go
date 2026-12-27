package kernels

// SilkExcitation reconstructs the excitation of silk_decode_core in Q14 from
// the pulses and returns the advanced seed:
//
//	seed = seed*196314165 + 907633515
//	e = pulses[i]<<14 - sign(pulses[i])*1280 + offsetQ14
//	exc[i] = -e if seed < 0, else e
//	seed += pulses[i]
//
// Everything wraps in int32.
func SilkExcitation(exc []int32, pulses []int16, offsetQ14, seed int32) int32 {
	pulses = pulses[:len(exc)]
	done := 0
	if len(exc) >= 8 {
		done = silkExcitationArch(exc, pulses, offsetQ14, &seed)
	}
	return silkExcitationGeneric(exc[done:], pulses[done:], offsetQ14, seed)
}

const (
	silkRandMul = 196314165 // the LCG of silk_RAND
	silkRandInc = 907633515
)

func silkExcitationGeneric(exc []int32, pulses []int16, offsetQ14, seed int32) int32 {
	pulses = pulses[:len(exc)]
	// The sign tests are done with masks: the seed's sign is random, so a
	// branch on it would be mispredicted about half the time.
	for i, p := range pulses {
		seed = silkRandMul*seed + silkRandInc
		e := int32(p) << 14
		sgn := e>>31 | int32(uint32(-e)>>31) // -1, 0 or 1
		e -= sgn * (80 << 4)                 // QUANT_LEVEL_ADJUST_Q10=80, <<4 to Q14
		e += offsetQ14
		m := seed >> 31
		exc[i] = (e ^ m) - m
		seed += int32(p)
	}
	return seed
}

// StereoMSToLR is the predictor loop of silk_stereo_MS_to_LR followed by the
// conversion to left and right. mid and side hold two samples of history and
// len(left) new ones; output i belongs to sample i+1. The predictors of output
// i are predQ13[k] + (i+1)*deltaQ13[k].
//
//	sum = side[i+1]<<8 + (((mid[i]+mid[i+2]+2*mid[i+1])<<9) * pred0)>>16
//	                   + ((mid[i+1]<<11) * pred1)>>16
//	s = SAT16(RSHIFT_ROUND(sum, 8))
//	left[i], right[i] = SAT16(mid[i+1]+s), SAT16(mid[i+1]-s)
//
// The products are 64 bits wide and the sums wrap in int32, which the
// predictors of SILK, below 1<<15, never reach.
func StereoMSToLR(left, right, mid, side []int16, predQ13, deltaQ13 [2]int32) {
	n := len(left)
	right = right[:n]
	mid, side = mid[:n+2], side[:n+2]
	done := 0
	if n >= 8 {
		done = stereoMSToLRArch(left, right, mid, side, &predQ13, &deltaQ13)
	}
	stereoMSToLRGeneric(left, right, mid, side, predQ13, deltaQ13, done)
}

func stereoMSToLRGeneric(left, right, mid, side []int16, predQ13, deltaQ13 [2]int32, from int) {
	n := len(left)
	right = right[:n]
	mid, side = mid[:n+2], side[:n+2]
	pred0 := predQ13[0] + int32(from)*deltaQ13[0]
	pred1 := predQ13[1] + int32(from)*deltaQ13[1]
	for i := from; i < n; i++ {
		pred0 += deltaQ13[0]
		pred1 += deltaQ13[1]
		m := int32(mid[i+1])
		sum := int32(side[i+1])<<8 +
			smulww((int32(mid[i])+int32(mid[i+2])+m<<1)<<9, pred0) +
			smulww(m<<11, pred1)
		s := int32(sat16(((sum >> 7) + 1) >> 1))
		left[i] = sat16(m + s)
		right[i] = sat16(m - s)
	}
}
