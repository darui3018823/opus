package kernels

import "math"

// SynthOrder is the largest LPC order of LPCSynth, and the number of history
// samples it reads.
const SynthOrder = 16

// lpcSynthMinOrder is the number of taps the accelerated LPCSynth handles
// one by one; shorter filters (none in SILK) run the reference.
const lpcSynthMinOrder = 5

// LPCSynth is the short-term synthesis of silk_decode_core, for every i of
// res in turn:
//
//	pred = order>>1 + Σ_{j<order} SMULWB(s[16+i-1-j], a[j])
//	s[16+i] = ADD_SAT32(res[i], LSHIFT_SAT32(pred, 4))
//
// with order = len(a). s[:16] is the history, newest sample last. res may be
// s[16:]. Every term is rounded on its own and the int32 sum wraps, so the
// accelerated versions may add the terms in another order.
func LPCSynth(s, res []int32, a []int16) {
	n := len(res)
	if len(a) > SynthOrder {
		panic("kernels: bad LPC synthesis order")
	}
	s = s[:SynthOrder+n]
	done := 0
	if len(a) >= lpcSynthMinOrder && n >= 4 {
		done = lpcSynthArch(s, res, a)
	}
	lpcSynthGeneric(s[done:], res[done:], a)
}

func lpcSynthGeneric(s, res []int32, a []int16) {
	s = s[:SynthOrder+len(res)]
	from := 0
	switch len(a) {
	case 16:
		from = lpcSynth2x16(s, res, a)
	case 10:
		from = lpcSynth2x10(s, res, a)
	}
	for i := from; i < len(res); i++ {
		acc := int32(len(a) >> 1)
		for j, c := range a {
			acc += smulwb(s[SynthOrder+i-1-j], c)
		}
		s[SynthOrder+i] = addSat32(res[i], shl4Sat32(acc))
	}
}

// lpcSynth2x16 computes the largest even number of outputs of an order 16
// filter and returns it. Two outputs at a time share the loads of the
// history. The older terms are summed as a tree and the newest one, the
// sample just produced, is added last: the next output then waits for one
// multiply and a few additions instead of the whole chain.
func lpcSynth2x16(s, res []int32, a []int16) int {
	c := (*[16]int16)(a)
	c0 := int64(c[0])
	x1 := int64(s[15])
	n := len(res) &^ 1
	for i := 0; i < n; i += 2 {
		h := (*[18]int32)(s[i : i+18])
		r := (*[2]int32)(res[i : i+2])
		x2 := int64(h[14])
		x3 := int64(h[13])
		x4 := int64(h[12])
		x5 := int64(h[11])
		x6 := int64(h[10])
		x7 := int64(h[9])
		x8 := int64(h[8])
		x9 := int64(h[7])
		x10 := int64(h[6])
		x11 := int64(h[5])
		x12 := int64(h[4])
		x13 := int64(h[3])
		x14 := int64(h[2])
		x15 := int64(h[1])
		x16 := int64(h[0])
		t0 := int32(x2*int64(c[1])>>16) + int32(x3*int64(c[2])>>16)
		t1 := int32(x4*int64(c[3])>>16) + int32(x5*int64(c[4])>>16)
		t2 := int32(x6*int64(c[5])>>16) + int32(x7*int64(c[6])>>16)
		t3 := int32(x8*int64(c[7])>>16) + int32(x9*int64(c[8])>>16)
		t4 := int32(x10*int64(c[9])>>16) + int32(x11*int64(c[10])>>16)
		t5 := int32(x12*int64(c[11])>>16) + int32(x13*int64(c[12])>>16)
		t6 := int32(x14*int64(c[13])>>16) + int32(x15*int64(c[14])>>16)
		t7 := 8 + int32(x16*int64(c[15])>>16)
		t := ((t0 + t1) + (t2 + t3)) + ((t4 + t5) + (t6 + t7))
		u0 := int32(x1*int64(c[1])>>16) + int32(x2*int64(c[2])>>16)
		u1 := int32(x3*int64(c[3])>>16) + int32(x4*int64(c[4])>>16)
		u2 := int32(x5*int64(c[5])>>16) + int32(x6*int64(c[6])>>16)
		u3 := int32(x7*int64(c[7])>>16) + int32(x8*int64(c[8])>>16)
		u4 := int32(x9*int64(c[9])>>16) + int32(x10*int64(c[10])>>16)
		u5 := int32(x11*int64(c[11])>>16) + int32(x12*int64(c[12])>>16)
		u6 := int32(x13*int64(c[13])>>16) + int32(x14*int64(c[14])>>16)
		u7 := 8 + int32(x15*int64(c[15])>>16)
		u := ((u0 + u1) + (u2 + u3)) + ((u4 + u5) + (u6 + u7))
		x1 = synthOut(r[0], t+int32(x1*c0>>16))
		h[16] = int32(x1)
		x1 = synthOut(r[1], u+int32(x1*c0>>16))
		h[17] = int32(x1)
	}
	return n
}

// lpcSynth2x10 is lpcSynth2x16 for an order 10 filter.
func lpcSynth2x10(s, res []int32, a []int16) int {
	c := (*[10]int16)(a)
	c0 := int64(c[0])
	x1 := int64(s[15])
	n := len(res) &^ 1
	for i := 0; i < n; i += 2 {
		h := (*[18]int32)(s[i : i+18])
		r := (*[2]int32)(res[i : i+2])
		x2 := int64(h[14])
		x3 := int64(h[13])
		x4 := int64(h[12])
		x5 := int64(h[11])
		x6 := int64(h[10])
		x7 := int64(h[9])
		x8 := int64(h[8])
		x9 := int64(h[7])
		x10 := int64(h[6])
		t0 := int32(x2*int64(c[1])>>16) + int32(x3*int64(c[2])>>16)
		t1 := int32(x4*int64(c[3])>>16) + int32(x5*int64(c[4])>>16)
		t2 := int32(x6*int64(c[5])>>16) + int32(x7*int64(c[6])>>16)
		t3 := int32(x8*int64(c[7])>>16) + int32(x9*int64(c[8])>>16)
		t4 := 5 + int32(x10*int64(c[9])>>16)
		t := ((t0 + t1) + (t2 + t3)) + t4
		u0 := int32(x1*int64(c[1])>>16) + int32(x2*int64(c[2])>>16)
		u1 := int32(x3*int64(c[3])>>16) + int32(x4*int64(c[4])>>16)
		u2 := int32(x5*int64(c[5])>>16) + int32(x6*int64(c[6])>>16)
		u3 := int32(x7*int64(c[7])>>16) + int32(x8*int64(c[8])>>16)
		u4 := 5 + int32(x9*int64(c[9])>>16)
		u := ((u0 + u1) + (u2 + u3)) + u4
		x1 = synthOut(r[0], t+int32(x1*c0>>16))
		h[16] = int32(x1)
		x1 = synthOut(r[1], u+int32(x1*c0>>16))
		h[17] = int32(x1)
	}
	return n
}

// synthOut is ADD_SAT32(r, LSHIFT_SAT32(pred, 4)), sign-extended.
func synthOut(r, pred int32) int64 {
	q := int64(pred) << 4
	v := int64(r) + q
	if q != int64(int32(q)) || v != int64(int32(v)) {
		v = int64(addSat32(r, shl4Sat32(pred)))
	}
	return v
}

// smulwb is silk_SMULWB.
func smulwb(a int32, b int16) int32 { return int32((int64(a) * int64(b)) >> 16) }

// shl4Sat32 is silk_LSHIFT_SAT32(v, 4).
func shl4Sat32(v int32) int32 {
	return min(max(v, math.MinInt32>>4), math.MaxInt32>>4) << 4
}
