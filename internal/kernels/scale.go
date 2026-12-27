package kernels

// Scale sets dst[i] = src[i]*g for i < len(src). dst may be src; a partial
// overlap is not allowed.
func Scale(dst, src []float32, g float32) {
	dst = dst[:len(src)]
	done := scaleArch(dst, src, g)
	for i := done; i < len(src); i++ {
		dst[i] = src[i] * g
	}
}

// ScaleInt32 sets dst[i] = float32(src[i])*g for i < len(src).
func ScaleInt32(dst []float32, src []int32, g float32) {
	dst = dst[:len(src)]
	done := scaleInt32Arch(dst, src, g)
	for i := done; i < len(src); i++ {
		dst[i] = float32(src[i]) * g
	}
}

// Sum32 sets dst[i] = a[i]+b[i] for i < len(dst). dst may be a or b; a
// partial overlap is not allowed.
func Sum32(dst, a, b []float32) {
	a, b = a[:len(dst)], b[:len(dst)]
	for i := sum32Arch(dst, a, b); i < len(dst); i++ {
		dst[i] = a[i] + b[i]
	}
}

// Mul32 sets dst[i] = a[i]*b[i] for i < len(dst). dst may be a or b; a
// partial overlap is not allowed.
func Mul32(dst, a, b []float32) {
	a, b = a[:len(dst)], b[:len(dst)]
	for i := mul32Arch(dst, a, b); i < len(dst); i++ {
		dst[i] = a[i] * b[i]
	}
}
