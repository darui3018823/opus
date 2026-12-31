package kernels

import "math"

// The per-bin loops of libopus' tonality_analysis (src/analysis.c) for its
// 480-point FFT, and gemm_accum of its neural network (src/mlp.c). Every
// bin, and every output of the matrix product, is computed on its own.

// tonalLast is the last bin the kernels compute. libopus stops at bin 239;
// the extra bin fills the last block and nothing reads it.
const tonalLast = 240

// TonalBins holds the per-bin values of the tonality analysis, indexed by
// bin number. Angle, DAngle and D2Angle carry over to the next frame.
type TonalBins struct {
	Angle, DAngle, D2Angle [248]float32
	Noisiness              [248]float32
	Tonality, Tonality2    [248]float32
	// Energy is the bin energy, Scaled the same in the [-1, 1] sample
	// domain; Tonal and Noisy are Scaled weighted for the band sums.
	Energy, Scaled, Tonal, Noisy [248]float32
}

const (
	tonalAtanA = iota
	tonalAtanB
	tonalAtanC
	tonalAtanE
	tonalAtanMin
	tonalHalfOverPi
	tonalSharpness
	tonalOffset
	tonalQuarter
	tonalOne
	tonalScale
	tonalDecay
	tonalMargin
	tonalHalf
	tonalConsts
)

// tonalConst holds the constants above for the kernels, which address them
// by position.
var tonalConst = [tonalConsts]float32{
	tonalAtanA:      0.43157974,
	tonalAtanB:      0.67848403,
	tonalAtanC:      0.08595542,
	tonalAtanE:      math.Pi / 2,
	tonalAtanMin:    1e-18,
	tonalHalfOverPi: 0.5 / math.Pi,
	tonalSharpness:  float32(40*16) * float32(math.Pi*math.Pi*math.Pi*math.Pi),
	tonalOffset:     0.015,
	tonalQuarter:    0.25,
	tonalOne:        1,
	tonalScale:      1.0 / 32768 / 32768,
	tonalDecay:      0.9,
	tonalMargin:     0.1,
	tonalHalf:       0.5,
}

// fastAtan2f is libopus fast_atan2f.
func fastAtan2f(y, x float32) float32 {
	const (
		cA = float32(0.43157974)
		cB = float32(0.67848403)
		cC = float32(0.08595542)
		cE = float32(math.Pi / 2)
	)
	x2 := float32(x * x)
	y2 := float32(y * y)
	// For very small values, we don't care about the answer, so we can just
	// return 0.
	if x2+y2 < 1e-18 {
		return 0
	}
	s := cE
	if y < 0 {
		s = -cE
	}
	if x2 < y2 {
		den := float32(float32(y2+float32(cB*x2)) * float32(y2+float32(cC*x2)))
		return float32(float32(float32(-x*y)*float32(y2+float32(cA*x2)))/den) + s
	}
	den := float32(float32(x2+float32(cB*y2)) * float32(x2+float32(cC*y2)))
	t := cE
	if float32(x*y) < 0 {
		t = -cE
	}
	return float32(float32(float32(float32(x*y)*float32(x2+float32(cA*y2)))/den)+s) - t
}

// wrapPhase returns x less the nearest integer, ties to even (libopus
// float2int).
func wrapPhase(x float32) float32 {
	return x - float32(int(math.RoundToEven(float64(x))))
}

func fabs32(x float32) float32 {
	return math.Float32frombits(math.Float32bits(x) &^ (1 << 31))
}

// TonalPhase computes, for every bin of the transform (re, im) of two real
// frames, the phase angles and how far they are from advancing linearly:
// Noisiness, Tonality and Tonality2, updating the angle history.
func TonalPhase(b *TonalBins, re, im *[480]float32) {
	if !tonalPhaseArch(b, re, im) {
		tonalPhaseGeneric(b, re, im)
	}
}

func tonalPhaseGeneric(b *TonalBins, re, im *[480]float32) {
	halfOverPi, sharp := tonalConst[tonalHalfOverPi], tonalConst[tonalSharpness]
	for i := 1; i <= tonalLast; i++ {
		rn, in := re[480-i], im[480-i]
		angle := float32(halfOverPi * fastAtan2f(im[i]-in, re[i]+rn))
		dAngle := angle - b.Angle[i]
		d2Angle := dAngle - b.DAngle[i]

		angle2 := float32(halfOverPi * fastAtan2f(rn-re[i], im[i]+in))
		dAngle2 := angle2 - angle
		d2Angle2 := dAngle2 - dAngle

		mod1 := wrapPhase(d2Angle)
		mod2 := wrapPhase(d2Angle2)
		b.Noisiness[i] = fabs32(mod1) + fabs32(mod2)
		mod1 = float32(mod1 * mod1)
		mod1 = float32(mod1 * mod1)
		mod2 = float32(mod2 * mod2)
		mod2 = float32(mod2 * mod2)

		avgMod := float32(0.25 * (float32(b.D2Angle[i]+mod1) + float32(2*mod2)))
		// This introduces an extra delay of 2 frames in the detection.
		b.Tonality[i] = float32(1/(1+float32(sharp*avgMod))) - 0.015
		// No delay on this detection, but it's less reliable.
		b.Tonality2[i] = float32(1/(1+float32(sharp*mod2))) - 0.015

		b.Angle[i] = angle2
		b.DAngle[i] = dAngle2
		b.D2Angle[i] = mod2
	}
}

// TonalEnergy computes the bin energies of (re, im) and their products with
// the tonality, smoothed as in libopus, and with the noisiness.
func TonalEnergy(b *TonalBins, re, im *[480]float32) {
	if !tonalEnergyArch(b, re, im) {
		tonalEnergyGeneric(b, re, im)
	}
	// libopus leaves bin 239, the last one, unsmoothed.
	b.Tonal[239] = float32(b.Scaled[239] * pick(0 > b.Tonality[239], 0, b.Tonality[239]))
}

func pick(first bool, a, b float32) float32 {
	if first {
		return a
	}
	return b
}

func tonalEnergyGeneric(b *TonalBins, re, im *[480]float32) {
	for i := 1; i <= tonalLast; i++ {
		rn, in := re[480-i], im[480-i]
		e := float32(re[i]*re[i]) + float32(rn*rn)
		e += float32(im[i] * im[i])
		e += float32(in * in)
		b.Energy[i] = e
		e = float32(e * (1.0 / 32768 / 32768))
		b.Scaled[i] = e

		// max and min pick their second operand when the comparison fails.
		lo, hi := b.Tonality2[i-1], b.Tonality2[i+1]
		m := pick(lo > hi, lo, hi)
		tt := pick(m < b.Tonality2[i], m, b.Tonality2[i]) - 0.1
		v := float32(0.9 * pick(b.Tonality[i] > tt, b.Tonality[i], tt))
		b.Tonal[i] = float32(e * pick(0 > v, 0, v))
		b.Noisy[i] = float32(float32(e*2) * (0.5 - b.Noisiness[i]))
	}
}

// GemmAccum adds the matrix product w*x to out[:rows], where w is a rows by
// len(x) matrix stored by columns, stride entries apart:
//
//	out[i] += w[j*stride+i] * x[j], in order of j
func GemmAccum(out []float32, w []int8, rows, stride int, x []float32) {
	if rows <= 0 || len(x) == 0 {
		return
	}
	if stride < 0 || rows > len(w) || (len(x) > 1 && stride > (len(w)-rows)/(len(x)-1)) {
		panic("kernels: bad GemmAccum dimensions")
	}
	_ = out[rows-1]
	gemmAccumGeneric(out, w, rows, stride, x, gemmAccumArch(out, w, rows, stride, x))
}

func gemmAccumGeneric(out []float32, w []int8, rows, stride int, x []float32, from int) {
	for i := from; i < rows; i++ {
		acc := out[i]
		for j, v := range x {
			acc += float32(float32(w[j*stride+i]) * v)
		}
		out[i] = acc
	}
}
