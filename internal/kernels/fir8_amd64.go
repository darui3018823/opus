//go:build amd64 && !purego

package kernels

// fir8Interp4SSE2 writes n outputs (n a positive multiple of 4).
//
//go:noescape
func fir8Interp4SSE2(dst, buf *int16, table *FIR8Table, indexQ16, idxInc int32, n int)

func fir8InterpArch(dst, buf []int16, table *FIR8Table, indexQ16, idxInc int32) int {
	if !useSSE {
		return 0
	}
	if done := fir8Periodic(dst, buf, table, indexQ16, idxInc); done > 0 {
		return done
	}
	fir8Interp4SSE2(&dst[0], &buf[0], table, indexQ16, idxInc, len(dst))
	return len(dst)
}

// The kernels for a period of P outputs that advances the position in buf by
// one or two samples: output i*P+p is at buf[p] + i*step with the taps
// taps[p]. n is a positive multiple of 8*P.
//
//go:noescape
func fir8Periodic3Step1AVX2(dst *int16, buf, taps *[3]*int16, n int)

//go:noescape
func fir8Periodic3Step2AVX2(dst *int16, buf, taps *[3]*int16, n int)

//go:noescape
func fir8Periodic2Step1AVX2(dst *int16, buf, taps *[3]*int16, n int)

// fir8Periodic handles the leading outputs of the upsampling ratios to
// 48 kHz: 6 and 3 (three phases) and 4 (two). FIR8Interp has checked the
// range. idxInc is rounded up, so the fraction creeps up by a few units a
// period; the outputs are periodic as long as that changes no phase.
func fir8Periodic(dst, buf []int16, table *FIR8Table, indexQ16, idxInc int32) int {
	if !useAVX2 {
		return 0
	}
	period := 3
	if idxInc == 1<<15 {
		period = 2
	}
	n := len(dst) - len(dst)%(8*period)
	if n == 0 || idxInc >= 1<<16 {
		return 0
	}
	adv := period * int(idxInc)
	step := adv >> 16
	if step < 1 || step > period-1 {
		return 0
	}
	drift := (adv & 0xFFFF) * (n/period - 1)
	var pos, taps [3]*int16
	for p := 0; p < period; p++ {
		idx := int(indexQ16) + p*int(idxInc)
		frac := idx & 0xFFFF
		phase := (frac * 12) >> 16
		if frac+drift > 0xFFFF || ((frac+drift)*12)>>16 != phase {
			return 0
		}
		pos[p] = &buf[idx>>16]
		taps[p] = &table[phase][0]
	}
	switch {
	case period == 2:
		fir8Periodic2Step1AVX2(&dst[0], &pos, &taps, n)
	case step == 1:
		fir8Periodic3Step1AVX2(&dst[0], &pos, &taps, n)
	default:
		fir8Periodic3Step2AVX2(&dst[0], &pos, &taps, n)
	}
	return n
}
