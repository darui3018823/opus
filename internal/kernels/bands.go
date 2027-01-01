package kernels

// haarGain is sqrt(1/2) as libopus haar1 spells it.
const haarGain = float32(0.70710678)

// Haar applies libopus haar1 from src to dst: with rows of stride elements,
// every pair of rows (a, b) becomes (s*a + s*b, s*a - s*b). A last row
// without a partner is left alone. dst may be src; a partial overlap is not
// allowed.
func Haar(dst, src []float32, stride int) {
	if stride <= 0 {
		panic("kernels: bad Haar stride")
	}
	if stride > len(src)/2 {
		return
	}
	n := (len(src) / (2 * stride)) * (2 * stride)
	src = src[:n]
	dst = dst[:n]
	for i := haarArch(dst, src, stride); i < n; i += 2 * stride {
		for j := i; j < i+stride; j++ {
			a := float32(haarGain * src[j])
			b := float32(haarGain * src[j+stride])
			dst[j] = a + b
			dst[j+stride] = a - b
		}
	}
}

// StereoMerge is the output loop of libopus stereo_merge: with l = mid*x[i]
// and r = y[i], x[i] = lgain*(l-r) and y[i] = rgain*(l+r).
func StereoMerge(x, y []float32, mid, lgain, rgain float32) {
	y = y[:len(x)]
	for i := stereoMergeArch(x, y, mid, lgain, rgain); i < len(x); i++ {
		l, r := float32(mid*x[i]), y[i]
		x[i] = lgain * (l - r)
		y[i] = rgain * (l + r)
	}
}
