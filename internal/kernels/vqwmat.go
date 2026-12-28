package kernels

// VQWMatScores computes the 5x5 weighted quadratic error sum1Q15 for each
// group of 8 codebook entries stored transposed in cbCols:
//
//	cbCols[g][r][lane] = int32(cb[8*g+lane][r])
//
// writing 8*len(cbCols) scores into out. Matches silk_VQ_WMat_EC_c bit-for-bit.
func VQWMatScores(out []int32, xxQ17 *[25]int32, negxXQ24 *[5]int32, cbCols [][5][8]int32) {
	if len(cbCols) == 0 {
		return
	}
	out = out[:8*len(cbCols)]
	if vqwmatScoresArch(out, xxQ17, negxXQ24, cbCols) {
		return
	}
	smulwb := func(a, b int32) int32 { return int32((int64(a) * int64(int16(b))) >> 16) }
	for g := range cbCols {
		c := &cbCols[g]
		dst := out[8*g : 8*g+8]
		for l := 0; l < 8; l++ {
			r0, r1, r2, r3, r4 := c[0][l], c[1][l], c[2][l], c[3][l], c[4][l]
			sum1 := int32(32801)
			s2 := negxXQ24[0] + xxQ17[1]*r1 + xxQ17[2]*r2 + xxQ17[3]*r3 + xxQ17[4]*r4
			s2 = (s2 << 1) + xxQ17[0]*r0
			sum1 += smulwb(s2, r0)

			s2 = negxXQ24[1] + xxQ17[7]*r2 + xxQ17[8]*r3 + xxQ17[9]*r4
			s2 = (s2 << 1) + xxQ17[6]*r1
			sum1 += smulwb(s2, r1)

			s2 = negxXQ24[2] + xxQ17[13]*r3 + xxQ17[14]*r4
			s2 = (s2 << 1) + xxQ17[12]*r2
			sum1 += smulwb(s2, r2)

			s2 = negxXQ24[3] + xxQ17[19]*r4
			s2 = (s2 << 1) + xxQ17[18]*r3
			sum1 += smulwb(s2, r3)

			s2 = (negxXQ24[4] << 1) + xxQ17[24]*r4
			sum1 += smulwb(s2, r4)

			dst[l] = sum1
		}
	}
}
