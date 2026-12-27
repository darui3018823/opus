package kernels

// LTPSynth is the long-term prediction of silk_decode_core. The history is
// s[:lag+2]; for every i of exc in turn it computes
//
//	pred = 2 + Σ_{k<5} SMULWB(s[i+4-k], b[k])
//	res[i] = exc[i] + pred<<1
//	s[lag+2+i] = res[i]<<1
//
// with wrapping int32 sums. The newest sample an output reads is lag-2 back,
// so with lag >= 10 the accelerated versions compute eight outputs at once.
func LTPSynth(s, exc, res []int32, lag int, b *[5]int16) {
	if lag < 3 {
		panic("kernels: bad LTP lag")
	}
	n := len(exc)
	s = s[:lag+2+n]
	res = res[:n]
	done := 0
	if lag >= 10 && n >= 8 {
		done = ltpSynthArch(s, exc, res, lag, b)
	}
	ltpSynthGeneric(s, exc, res, lag, b, done)
}

func ltpSynthGeneric(s, exc, res []int32, lag int, b *[5]int16, from int) {
	res = res[:len(exc)]
	out := s[lag+2:][:len(exc)]
	for i := from; i < len(exc); i++ {
		w := (*[5]int32)(s[i : i+5])
		pred := 2 + smulwb(w[4], b[0]) + smulwb(w[3], b[1]) + smulwb(w[2], b[2]) +
			smulwb(w[1], b[3]) + smulwb(w[0], b[4])
		v := exc[i] + pred<<1
		res[i] = v
		out[i] = v << 1
	}
}

// GainToInt16 applies the subframe gain of the SILK synthesis:
//
//	dst[i] = SAT16(RSHIFT_ROUND(SMULWW(src[i], gainQ10), 8))
func GainToInt16(dst []int16, src []int32, gainQ10 int32) {
	dst = dst[:len(src)]
	done := 0
	if len(src) >= 8 {
		done = gainToInt16Arch(dst, src, gainQ10)
	}
	gainToInt16Generic(dst[done:], src[done:], gainQ10)
}

func gainToInt16Generic(dst []int16, src []int32, gainQ10 int32) {
	dst = dst[:len(src)]
	for i, v := range src {
		dst[i] = sat16(((smulww(v, gainQ10) >> 7) + 1) >> 1)
	}
}
