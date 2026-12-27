package kernels

import "math"

// LPCInversePredGainQ12 computes the inverse prediction gain in Q30 of a
// Q12 LPC filter, or 0 if the filter is unstable or exceeds SILK's maximum
// prediction-power gain. Mirrors libopus silk_LPC_inverse_pred_gain_c.
func LPCInversePredGainQ12(aQ12 []int16, order int) int32 {
	if order <= 0 || order > len(aQ12) || order > 24 {
		return 0
	}
	if v, ok := lpcInvPredGainQ12Arch(aQ12, order); ok {
		return v
	}
	return lpcInvPredGainQ12Generic(aQ12, order)
}

func lpcInvPredGainQ12Generic(aQ12 []int16, order int) int32 {
	const (
		qa            = 24
		aLimitQ24     = int32(16773022) // round(0.99975 * 2^24)
		minInvGainQ30 = int32(107374)   // round((1 / 1e4) * 2^30)
	)
	var aQABuf [24]int32
	aQA := aQABuf[:order]
	dcResp := int32(0)
	for k := 0; k < order; k++ {
		dcResp += int32(aQ12[k])
		aQA[k] = int32(aQ12[k]) << (qa - 12)
	}
	if dcResp >= 4096 {
		return 0
	}

	invGainQ30 := int32(1 << 30)
	for k := order - 1; k > 0; k-- {
		if aQA[k] > aLimitQ24 || aQA[k] < -aLimitQ24 {
			return 0
		}
		rcQ31 := -(aQA[k] << (31 - qa))
		rcMult1Q30 := int32(1<<30) - int32((int64(rcQ31)*int64(rcQ31))>>32)
		invGainQ30 = int32((int64(invGainQ30)*int64(rcMult1Q30))>>32) << 2
		if invGainQ30 < minInvGainQ30 {
			return 0
		}

		// silk_INVERSE32_varQ(rcMult1Q30, mult2Q+30) where lshift is identically 0.
		clz := clz32(rcMult1Q30)
		mult2Q := 32 - clz
		bHeadrm := clz - 1
		b32Nrm := rcMult1Q30 << bHeadrm
		b32Inv := (math.MaxInt32 >> 2) / (b32Nrm >> 16)
		rcMult2 := b32Inv << 16
		errQ32 := ((int32(1) << 29) - int32((int64(b32Nrm)*int64(int16(b32Inv)))>>16)) << 3
		rcMult2 += int32((int64(errQ32) * int64(b32Inv)) >> 16)

		sh := uint(mult2Q-1) & 63
		rc, mult := int64(rcQ31), int64(rcMult2)
		lo, hi := aQA[:(k+1)>>1], aQA[k>>1:k]
		hi = hi[:len(lo)]
		for n, tmp1 := range lo {
			m := len(lo) - 1 - n
			tmp2 := hi[m]
			v1 := int64(subSat32(tmp1, int32((int64(tmp2)*rc>>30+1)>>1))) * mult
			v1 = (v1>>sh + 1) >> 1
			v2 := int64(subSat32(tmp2, int32((int64(tmp1)*rc>>30+1)>>1))) * mult
			v2 = (v2>>sh + 1) >> 1
			if v1 != int64(int32(v1)) || v2 != int64(int32(v2)) {
				return 0
			}
			lo[n] = int32(v1)
			hi[m] = int32(v2)
		}
	}
	if aQA[0] > aLimitQ24 || aQA[0] < -aLimitQ24 {
		return 0
	}
	rcQ31 := -(aQA[0] << (31 - qa))
	rcMult1Q30 := int32(1<<30) - int32((int64(rcQ31)*int64(rcQ31))>>32)
	invGainQ30 = int32((int64(invGainQ30)*int64(rcMult1Q30))>>32) << 2
	if invGainQ30 < minInvGainQ30 {
		return 0
	}
	return invGainQ30
}

func clz32(x int32) int {
	if x == 0 {
		return 32
	}
	u := uint32(x)
	n := 0
	if u <= 0x0000FFFF {
		n += 16
		u <<= 16
	}
	if u <= 0x00FFFFFF {
		n += 8
		u <<= 8
	}
	if u <= 0x0FFFFFFF {
		n += 4
		u <<= 4
	}
	if u <= 0x3FFFFFFF {
		n += 2
		u <<= 2
	}
	if u <= 0x7FFFFFFF {
		n++
	}
	return n
}
