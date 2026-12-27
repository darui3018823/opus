package kernels

// PLCOrder is the order of the LPC filters of CELT's loss concealment.
const PLCOrder = 24

// FIR24 is celt_fir at order 24: for i < len(y), with x[24:] the input after
// its history,
//
//	y[i] = x[24+i] + num[23]*x[i] + num[22]*x[i+1] + ... + num[0]*x[i+23]
//
// each product rounded and the terms added in that order. y must not overlap
// x, which holds len(y)+24 values.
func FIR24(y, x []float32, num *[PLCOrder]float32) {
	x = x[:len(y)+PLCOrder]
	for i := fir24Arch(y, x, num); i < len(y); i++ {
		h := (*[PLCOrder]float32)(x[i:])
		sum := x[i+PLCOrder]
		for j, v := range h {
			sum += float32(num[PLCOrder-1-j] * v)
		}
		y[i] = sum
	}
}

// IIR24 is celt_iir at order 24 in place on x, whose length must be divisible
// by 4: x[i] -= den[0]*x[i-1] + ... + den[23]*x[i-24]. The outputs before x are
// in hist, oldest first. The sums run in the order of the unrolled C function,
// for the outputs i..i+3 of a block:
//
//	s[k] = x[i+k] + den[23]*z[i+k-24] + ... + den[0]*z[i+k-1],  z = -output
//
// in which the outputs of the block itself count as zero, and then the
// products with these outputs, the nearest first.
func IIR24(x []float32, den *[PLCOrder]float32, hist *[PLCOrder]float32) {
	if len(x)%4 != 0 {
		panic("kernels: IIR24 needs whole blocks of four")
	}
	// z[24+i] is the negated output i, and zero until it is known.
	var stack [PLCOrder + 1200]float32
	z := stack[:]
	if len(x)+PLCOrder > len(z) {
		z = make([]float32, len(x)+PLCOrder)
	}
	z = z[:len(x)+PLCOrder]
	for i, v := range hist {
		z[i] = -v
	}
	if iir24Arch(x, z, den) {
		return
	}
	for i := 0; i < len(x); i += 4 {
		s := (*[4]float32)(x[i:])
		b := (*[PLCOrder + 4]float32)(z[i:])
		s0, s1, s2, s3 := s[0], s[1], s[2], s[3]
		y0, y1, y2 := b[0], b[1], b[2]
		for j := 0; j < PLCOrder; j++ {
			r, y3 := den[PLCOrder-1-j], b[j+3]
			s0 += float32(r * y0)
			s1 += float32(r * y1)
			s2 += float32(r * y2)
			s3 += float32(r * y3)
			y0, y1, y2 = y1, y2, y3
		}
		z0 := -s0
		s1 += float32(z0 * den[0])
		z1 := -s1
		s2 += float32(z1 * den[0])
		s2 += float32(z0 * den[1])
		z2 := -s2
		s3 += float32(z2 * den[0])
		s3 += float32(z1 * den[1])
		s3 += float32(z0 * den[2])
		b[PLCOrder], b[PLCOrder+1], b[PLCOrder+2], b[PLCOrder+3] = z0, z1, z2, -s3
		s[0], s[1], s[2], s[3] = s0, s1, s2, s3
	}
}
