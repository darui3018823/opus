package kernels

// WarpedAutocorr4 accumulates silk_warped_autocorrelation_FLP's double
// precision correlations of four independent inputs at once. x[n][k] is
// sample n of input k and c[i][k] receives correlation i of input k; c must
// hold the starting sums (normally zero). order must be even and in
// [2, MaxShapeOrder]. Each lane performs exactly the scalar reference's
// operations in the same order (no FMA), so the results are identical.
func WarpedAutocorr4(c *[MaxShapeOrder + 1][4]float64, x [][4]float64, order int, warping float64) {
	if order < 2 || order > MaxShapeOrder || order&1 != 0 {
		panic("kernels: bad warped autocorrelation order")
	}
	var s [MaxShapeOrder + 1][4]float64
	if len(x) == 0 {
		return
	}
	if warpedAutocorr4Arch(c, &s, x, order, warping) {
		return
	}
	warpedAutocorr4Generic(c, &s, x, order, warping)
}

func warpedAutocorr4Generic(c, s *[MaxShapeOrder + 1][4]float64, x [][4]float64, order int, warping float64) {
	st, cc := s[:order+1], c[:order+1]
	for n := range x {
		xn := &x[n]
		x0, x1, x2, x3 := xn[0], xn[1], xn[2], xn[3]
		t0, t1, t2, t3 := x0, x1, x2, x3
		for i := 0; i+2 < len(st); i += 2 {
			s0, s1, s2 := &st[i], &st[i+1], &st[i+2]
			c0, c1 := &cc[i], &cc[i+1]
			u0 := s0[0] + float64(warping*(s1[0]-t0))
			u1 := s0[1] + float64(warping*(s1[1]-t1))
			u2 := s0[2] + float64(warping*(s1[2]-t2))
			u3 := s0[3] + float64(warping*(s1[3]-t3))
			s0[0], s0[1], s0[2], s0[3] = t0, t1, t2, t3
			c0[0] += float64(x0 * t0)
			c0[1] += float64(x1 * t1)
			c0[2] += float64(x2 * t2)
			c0[3] += float64(x3 * t3)
			t0 = s1[0] + float64(warping*(s2[0]-u0))
			t1 = s1[1] + float64(warping*(s2[1]-u1))
			t2 = s1[2] + float64(warping*(s2[2]-u2))
			t3 = s1[3] + float64(warping*(s2[3]-u3))
			s1[0], s1[1], s1[2], s1[3] = u0, u1, u2, u3
			c1[0] += float64(x0 * u0)
			c1[1] += float64(x1 * u1)
			c1[2] += float64(x2 * u2)
			c1[3] += float64(x3 * u3)
		}
		so, co := &st[order], &cc[order]
		so[0], so[1], so[2], so[3] = t0, t1, t2, t3
		co[0] += float64(x0 * t0)
		co[1] += float64(x1 * t1)
		co[2] += float64(x2 * t2)
		co[3] += float64(x3 * t3)
	}
}
