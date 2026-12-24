package kernels

// i16Scale converts int16 PCM to [-1, 1); every product is exact.
const i16Scale = float32(1.0 / 32768)

// Int16ToFloat32 sets dst[i] = src[i]/32768 for i < len(src).
func Int16ToFloat32(dst []float32, src []int16) {
	dst = dst[:len(src)]
	done := i16ToF32Arch(dst, src)
	for i := done; i < len(src); i++ {
		dst[i] = float32(src[i]) * i16Scale
	}
}

// InterleaveInt16 sets dst[2i] = l[i]/32768 and dst[2i+1] = r[i]/32768 for
// i < len(l).
func InterleaveInt16(dst []float32, l, r []int16) {
	r = r[:len(l)]
	dst = dst[:2*len(l)]
	done := interleaveI16Arch(dst, l, r)
	for i := done; i < len(l); i++ {
		dst[2*i] = float32(l[i]) * i16Scale
		dst[2*i+1] = float32(r[i]) * i16Scale
	}
}

// WithinUnit reports whether every sample of x is in [-1, 1]; a NaN is not.
func WithinUnit(x []float32) bool {
	done, ok := withinUnitArch(x)
	if !ok {
		return false
	}
	for _, v := range x[done:] {
		if !(v >= -1 && v <= 1) {
			return false
		}
	}
	return true
}
