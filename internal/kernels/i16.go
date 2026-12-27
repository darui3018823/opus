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

// InterleavePCM16 sets dst[2i] = l[i] and dst[2i+1] = r[i] for i < len(l).
func InterleavePCM16(dst, l, r []int16) {
	r = r[:len(l)]
	dst = dst[:2*len(l)]
	for i := interleavePCM16Arch(dst, l, r); i < len(l); i++ {
		o := dst[2*i : 2*i+2 : 2*i+2]
		o[0], o[1] = l[i], r[i]
	}
}

// AddFloat32 adds src[i] to dst[i] for i < len(src).
func AddFloat32(dst, src []float32) {
	dst = dst[:len(src)]
	for i := addF32Arch(dst, src); i < len(src); i++ {
		dst[i] += src[i]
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
