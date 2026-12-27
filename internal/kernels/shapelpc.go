package kernels

import "math"

// ShapeLPC4 turns the warped autocorrelations of four subframes into the
// coefficients of silk_noise_shape_analysis_FLP's shaping filters, side by
// side: the steps from silk_schur_FLP to the first conversion to monic
// coefficients in warped_true2monic_coefs.
type ShapeLPC4 struct {
	AR     [MaxShapeOrder][4]float32 // after bandwidth expansion
	Monic  [MaxShapeOrder][4]float32 // the monic form of AR
	Gain   [4]float32                // sqrt of the residual energy times warped_gain
	MaxAbs [4]float32                // the greatest magnitude in Monic
}

// HasShapeLPC reports whether ShapeLPC4.Run has a vector version on this CPU.
// Without it, one subframe at a time is faster.
func HasShapeLPC() bool { return hasShapeLPC() }

// Run fills s from the autocorrelations c, of which it uses entries 0 to
// order as working storage; order is in [2, MaxShapeOrder]. The recursions
// round to float32 where the C code does.
func (s *ShapeLPC4) Run(c *[MaxShapeOrder + 1][4]float64, order int, warping, chirp float32) {
	if order < 2 || order > MaxShapeOrder {
		panic("kernels: bad noise shaping order")
	}
	if !shapeLPC4Arch(s, c, order, warping, chirp) {
		s.runGeneric(c, order, warping, chirp)
	}
}

func (s *ShapeLPC4) runGeneric(c *[MaxShapeOrder + 1][4]float64, order int, warping, chirp float32) {
	for lane := range 4 {
		var c0, c1 [MaxShapeOrder + 1]float64
		var a [MaxShapeOrder]float32
		for i := range order + 1 {
			c0[i] = c[i][lane]
		}
		c1 = c0
		for k := range order {
			// silk_schur_FLP
			rc := -c0[k+1] / max(c1[0], float64(float32(1e-9)))
			for n := range order - k {
				x, y := c0[n+k+1], c1[n]
				c0[n+k+1] = x + float64(y*rc)
				c1[n] = y + float64(x*rc)
			}
			// silk_k2a_FLP
			rc32 := float32(rc)
			for n := range (k + 1) / 2 {
				x, y := a[n], a[k-n-1]
				a[n] = x + float32(y*rc32)
				a[k-n-1] = y + float32(x*rc32)
			}
			a[k] = -rc32
		}

		// warped_gain
		g := a[order-1]
		for i := order - 2; i >= 0; i-- {
			g = float32(-warping*g) + a[i]
		}
		g = 1 / (1 - float32(-warping*g))
		s.Gain[lane] = float32(math.Sqrt(float64(float32(c1[0])))) * g

		// silk_bwexpander_FLP
		f := chirp
		for i := range order {
			a[i] *= f
			f *= chirp
		}
		for i := range order {
			s.AR[i][lane] = a[i]
		}

		// warped_true2monic_coefs
		for i := order - 1; i > 0; i-- {
			a[i-1] -= float32(warping * a[i])
		}
		g = (1 - float32(warping*warping)) / (1 + float32(warping*a[0]))
		var greatest float32
		for i := range order {
			a[i] *= g
			s.Monic[i][lane] = a[i]
			greatest = max(greatest, float32(math.Abs(float64(a[i]))))
		}
		s.MaxAbs[lane] = greatest
	}
}

// ShapeWindow4 sets dst[i][k] to float32(x[k*stride+i])*w[i], rounded to
// float32, for the first lanes values of k and i < len(w).
func ShapeWindow4(dst [][4]float64, x []float64, stride, lanes int, w []float32) {
	if len(w) == 0 || lanes == 0 {
		return
	}
	if stride < 0 || lanes < 0 || lanes > 4 {
		panic("kernels: bad noise shaping window")
	}
	dst, x = dst[:len(w)], x[:(lanes-1)*stride+len(w)]
	done := 0
	if lanes == 4 {
		done = shapeWindow4Arch(dst, x, stride, w)
	}
	for k := range lanes {
		seg := x[k*stride:][:len(w)]
		for i := done; i < len(w); i++ {
			dst[i][k] = float64(float32(seg[i]) * w[i])
		}
	}
}
