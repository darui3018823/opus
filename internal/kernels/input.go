package kernels

// Kernels of the encoder's input conditioning.

// celtSigScale is CELT_SIG_SCALE.
const celtSigScale = 32768

// PreEmphasis applies celt_preemphasis to one channel: with x = 32768*src[i],
// dst[i] = x - mem and then mem = coef*x. It returns the last mem.
func PreEmphasis(dst []float32, src []float64, coef, mem float32) float32 {
	src = src[:len(dst)]
	done := preEmphasisArch(dst, src, coef, &mem)
	for i := done; i < len(dst); i++ {
		x := float32(float32(src[i]) * celtSigScale)
		dst[i] = x - mem
		mem = float32(coef * x)
	}
	return mem
}

// PreEmphasisStereo is PreEmphasis for the two channels interleaved in src.
func PreEmphasisStereo(left, right []float32, src []float64, coef float32, mem [2]float32) [2]float32 {
	right = right[:len(left)]
	src = src[:2*len(left)]
	done := preEmphasisStereoArch(left, right, src, coef, &mem)
	for i := done; i < len(left); i++ {
		x, y := float32(float32(src[2*i])*celtSigScale), float32(float32(src[2*i+1])*celtSigScale)
		left[i], right[i] = x-mem[0], y-mem[1]
		mem[0], mem[1] = float32(coef*x), float32(coef*y)
	}
	return mem
}

// DCRejectStereo runs dc_reject over the interleaved pairs in src: for each
// channel dst = x - m and then m = (coef*x + tiny) + (1-coef)*m. dst may be
// src. It returns the last m of both channels.
func DCRejectStereo(dst, src []float64, coef, tiny float32, m [2]float32) [2]float32 {
	dst = dst[:len(src)]
	rest := float32(1 - coef)
	pairs := dcRejectStereoArch(dst, src, coef, rest, tiny, &m)
	m0, m1 := m[0], m[1]
	for i := 2 * pairs; i+1 < len(src); i += 2 {
		x, y := float32(src[i]), float32(src[i+1])
		dst[i], dst[i+1] = float64(float32(x-m0)), float64(float32(y-m1))
		m0 = float32(float32(coef*x)+tiny) + float32(rest*m0)
		m1 = float32(float32(coef*y)+tiny) + float32(rest*m1)
	}
	return [2]float32{m0, m1}
}

// StereoEnergies returns the sums of x*x, y*y and x*y over the interleaved
// pairs x, y of src, as compute_stereo_width adds them: the products of four
// pairs in order, and these partial sums in order. The pairs after the last
// four are left out.
func StereoEnergies(src []float64) (xx, yy, xy float32) {
	var sums [4]float32
	groups := stereoEnergiesArch(src, &sums)
	xx, yy, xy = sums[0], sums[1], sums[2]
	for s := src[8*groups:]; len(s) >= 8; s = s[8:] {
		x0, y0, x1, y1 := float32(s[0]), float32(s[1]), float32(s[2]), float32(s[3])
		x2, y2, x3, y3 := float32(s[4]), float32(s[5]), float32(s[6]), float32(s[7])
		xx += float32(x0*x0) + float32(x1*x1) + float32(x2*x2) + float32(x3*x3)
		yy += float32(y0*y0) + float32(y1*y1) + float32(y2*y2) + float32(y3*y3)
		xy += float32(x0*y0) + float32(x1*y1) + float32(x2*y2) + float32(x3*y3)
	}
	return xx, yy, xy
}

// Gain64 sets x[i] = float32(x[i])*g, a float32 product.
func Gain64(x []float64, g float32) {
	for i := gain64Arch(x, g); i < len(x); i++ {
		x[i] = float64(g * float32(x[i]))
	}
}

// BiquadStereo runs silk_biquad_res (direct form II transposed) over the
// interleaved pairs in src, both channels with the coefficients b and a: for
// each channel, with the state s0, s1,
//
//	y = s0 + b0*x;  s0 = (s1 - y*a0) + b1*x;  s1 = (-y*a1 + b2*x) + tiny
//
// s holds s0 of both channels and then s1. dst may be src.
func BiquadStereo(dst, src []float64, b [3]float32, a [2]float32, tiny float32, s *[4]float32) {
	dst = dst[:len(src)]
	coef := [6]float32{b[0], b[1], b[2], a[0], a[1], tiny}
	pairs := biquadStereoArch(dst, src, &coef, s)
	l0, r0, l1, r1 := s[0], s[1], s[2], s[3]
	for i := 2 * pairs; i+1 < len(src); i += 2 {
		x, y := float32(src[i]), float32(src[i+1])
		u := l0 + float32(b[0]*x)
		v := r0 + float32(b[0]*y)
		l0 = float32(l1-float32(u*a[0])) + float32(b[1]*x)
		r0 = float32(r1-float32(v*a[0])) + float32(b[1]*y)
		l1 = float32(float32(-u*a[1])+float32(b[2]*x)) + tiny
		r1 = float32(float32(-v*a[1])+float32(b[2]*y)) + tiny
		dst[i], dst[i+1] = float64(u), float64(v)
	}
	*s = [4]float32{l0, r0, l1, r1}
}

// BiquadMono runs silk_biquad_res (direct form II transposed) over one channel
// of contiguous float64 samples:
//
//	y = s0 + b0*x;  s0 = (s1 - y*a0) + b1*x;  s1 = (-y*a1 + b2*x) + tiny
//
// dst may be src.
func BiquadMono(dst, src []float64, b [3]float32, a [2]float32, tiny float32, s *[2]float32) {
	dst = dst[:len(src)]
	coef := [6]float32{b[0], b[1], b[2], a[0], a[1], tiny}
	done := biquadMonoArch(dst, src, &coef, s)
	s0, s1 := s[0], s[1]
	for i := done; i < len(src); i++ {
		x := float32(src[i])
		y := float32(s0 + float32(b[0]*x))
		s0 = float32(float32(s1-float32(y*a[0])) + float32(b[1]*x))
		s1 = float32(float32(float32(-y*a[1])+float32(b[2]*x)) + tiny)
		dst[i] = float64(y)
	}
	s[0], s[1] = s0, s1
}
