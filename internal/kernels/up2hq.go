package kernels

// The coefficients of the three all-pass sections of the even and the odd
// outputs of silk_resampler_private_up2_HQ, scaled by 1<<16. libopus applies
// the last one of each as SMLAWB(y, y, c-65536), which is (y*c)>>16 as well.
const (
	up2HQ00, up2HQ01, up2HQ02 = 1746, 14986, 39083
	up2HQ10, up2HQ11, up2HQ12 = 6854, 25769, 55542
)

// Up2HQ is silk_resampler_private_up2_HQ: it upsamples in by two into
// dst[:2*len(in)] and advances the state s, which must come from earlier
// calls or be zero.
//
// The reference uses 64-bit arithmetic without the wraparound of libopus's
// int32: with 16-bit input scaled by 1<<10 no value can reach the limits.
// A section with coefficient c amplifies peaks by at most 1+2c, and its state
// stays below (1+c)/(1-c) times its input, so the largest state, the last
// one, is below 1.21 * 1.79 * 12.2 * 1<<25 < 1<<30.
func Up2HQ(dst, in []int16, s *[6]int32) {
	dst = dst[:2*len(in)]
	done := up2HQArch(dst, in, s)
	up2HQGeneric(dst[2*done:], in[done:], s)
}

func up2HQGeneric(dst, in []int16, s *[6]int32) {
	s0, s1, s2 := int64(s[0]), int64(s[1]), int64(s[2])
	s3, s4, s5 := int64(s[3]), int64(s[4]), int64(s[5])
	for _, v := range in {
		d := (*[2]int16)(dst)
		x := int64(v) << 10

		y := (x - s0) * up2HQ00 >> 16
		u := s0 + y
		s0 = x + y
		y = (u - s1) * up2HQ01 >> 16
		w := s1 + y
		s1 = u + y
		y = (w - s2) * up2HQ02 >> 16
		d[0] = sat16(int32((s2 + y + 1<<9) >> 10))
		s2 = w + y

		y = (x - s3) * up2HQ10 >> 16
		u = s3 + y
		s3 = x + y
		y = (u - s4) * up2HQ11 >> 16
		w = s4 + y
		s4 = u + y
		y = (w - s5) * up2HQ12 >> 16
		d[1] = sat16(int32((s5 + y + 1<<9) >> 10))
		s5 = w + y

		dst = dst[2:]
	}
	*s = [6]int32{int32(s0), int32(s1), int32(s2), int32(s3), int32(s4), int32(s5)}
}
