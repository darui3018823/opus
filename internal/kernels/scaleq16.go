package kernels

// smulww is silk_SMULWW.
func smulww(a, b int32) int32 { return int32((int64(a) * int64(b)) >> 16) }

// ScaleQ16 multiplies x by a gain in Q16: silk_SMULWW(gain, x[i]).
func ScaleQ16(x []int32, gain int32) {
	done := scaleQ16Arch(x, gain)
	for i, v := range x[done:] {
		x[done+i] = smulww(v, gain)
	}
}

// ScaleInt16Q16 sets dst[i] = (src[i]*gain)>>16 for i < len(src), which is
// silk_SMULWB(gain, src[i]).
func ScaleInt16Q16(dst []int32, src []int16, gain int32) {
	dst = dst[:len(src)]
	done := scaleInt16Q16Arch(dst, src, gain)
	for i, v := range src[done:] {
		dst[done+i] = smulww(int32(v), gain)
	}
}

// Scale multiplies the states by a gain in Q16.
func (d *NSQDelDec) Scale(gain int32) {
	ScaleQ16(d.LFARQ14[:], gain)
	ScaleQ16(d.DiffQ14[:], gain)
	for _, rows := range [][][4]int32{d.SLPCQ14[:16], d.SAR2Q14[:], d.PredQ15[:], d.ShapeQ14[:]} {
		done := scaleRowsQ16Arch(rows, gain)
		for i := range rows[done:] {
			r := &rows[done+i]
			r[0], r[1] = smulww(r[0], gain), smulww(r[1], gain)
			r[2], r[3] = smulww(r[2], gain), smulww(r[3], gain)
		}
	}
}
