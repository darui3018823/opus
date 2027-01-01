//go:build amd64 && !purego

package kernels

import (
	"io"
	"math"
	"math/rand"
	"runtime/pprof"
	"runtime/trace"
	"testing"
)

var edgeF32 = []float32{
	0,
	float32(math.Copysign(0, -1)),
	math.Float32frombits(1),          // min subnormal +
	math.Float32frombits(0x80000001), // min subnormal -
	math.Float32frombits(0x007fffff), // max subnormal +
	math.Float32frombits(0x807fffff), // max subnormal -
	math.Float32frombits(0x00800000), // min normal +
	math.Float32frombits(0x80800000), // min normal -
	1e-30, -1e-30, 1e-20, -1e-20, 1e-10, -1e-10,
	0.25, -0.25, 0.5, -0.5, 1.0, -1.0, 1.5, -1.5, 2.5, -2.5,
	119.99999, -119.99999, 120.0, -120.0,
	32767.0, -32768.0, 32767.5, -32768.5, 65536.0, -65536.0,
	1e15, -1e15, 2e15, 1e20, -1e20, 1e38, -1e38,
	math.MaxFloat32, -math.MaxFloat32,
	float32(math.Inf(1)), float32(math.Inf(-1)),
	float32(math.NaN()),
	math.Float32frombits(0xffc00001), // -qNaN with payload
	math.Float32frombits(0x7f800001), // sNaN
}

var edgeF64 = []float64{
	0,
	math.Copysign(0, -1),
	math.SmallestNonzeroFloat64, -math.SmallestNonzeroFloat64,
	float64(math.Float32frombits(1)), float64(math.Float32frombits(0x80000001)),
	1e-30, -1e-30, 0.5, -0.5, 1.0, -1.0, 1.5, -1.5, 2.5, -2.5,
	32767.5, -32768.5, 65536.0, -65536.0, 1e20, -1e20,
	math.MaxFloat32, -math.MaxFloat32, math.MaxFloat64, -math.MaxFloat64,
	math.Inf(1), math.Inf(-1), math.NaN(),
	math.Float64frombits(0xfff8000000000001),
}

var edgeI32 = []int32{
	0, 1, -1, 2, -2, 7, -7, 8, -8, 15, -15, 16, -16,
	32767, -32768, 32768, -32769, 65535, -65536,
	1<<26 - 1, 1 << 26, -1 << 26, -1<<26 - 1,
	1<<27 - 1, 1 << 27, -1 << 27,
	1<<29 - 1, 1 << 29, -1 << 29,
	1<<30 - 1, 1 << 30, -1 << 30, -1<<30 - 1,
	math.MaxInt32 - 1, math.MaxInt32, math.MinInt32 + 1, math.MinInt32,
}

var edgeI16 = []int16{
	0, 1, -1, 2, -2, 127, -128, 32766, 32767, -32767, -32768,
}

func sameF32Strict(a, b float32) bool {
	if a != a && b != b {
		return true
	}
	return math.Float32bits(a) == math.Float32bits(b)
}

func sameF64Strict(a, b float64) bool {
	if a != a && b != b {
		return true
	}
	return math.Float64bits(a) == math.Float64bits(b)
}

func withAllCPUPaths(t *testing.T, f func(t *testing.T)) {
	t.Helper()
	origAVX2, origAVX, origSSE41, origSSE, origPOPCNT := useAVX2, useAVX, useSSE41, useSSE, usePOPCNT
	defer func() {
		useAVX2, useAVX, useSSE41, useSSE, usePOPCNT = origAVX2, origAVX, origSSE41, origSSE, origPOPCNT
	}()

	type path struct {
		name                          string
		avx2, avx, sse41, sse, popcnt bool
		avail                         bool
	}
	paths := []path{
		{"avx2", true, true, true, true, origPOPCNT, origAVX2},
		{"avx2_nopopcnt", true, true, true, true, false, origAVX2},
		{"avx1", false, true, true, true, origPOPCNT, origAVX},
		{"sse41", false, false, true, true, origPOPCNT, origSSE41},
		{"sse2", false, false, false, true, origPOPCNT, origSSE},
	}
	for _, p := range paths {
		if !p.avail {
			continue
		}
		useAVX2, useAVX, useSSE41, useSSE, usePOPCNT = p.avx2, p.avx, p.sse41, p.sse, p.popcnt
		t.Run(p.name, f)
	}
}

func runPureGo(f func()) {
	origAVX2, origAVX, origSSE41, origSSE := useAVX2, useAVX, useSSE41, useSSE
	useAVX2, useAVX, useSSE41, useSSE = false, false, false, false
	defer func() { useAVX2, useAVX, useSSE41, useSSE = origAVX2, origAVX, origSSE41, origSSE }()
	f()
}

// TestAuditEdgeValuesAllKernels verifies bit-for-bit parity between every
// amd64 assembly path and the pure Go reference on NaN, Inf, signed zero,
// subnormals, and extreme integer overflow values.
func TestAuditEdgeValuesAllKernels(t *testing.T) {
	withAllCPUPaths(t, func(t *testing.T) {
		rng := rand.New(rand.NewSource(42))
		pickF32 := func(n int) []float32 {
			out := make([]float32, n)
			for i := range out {
				out[i] = edgeF32[rng.Intn(len(edgeF32))]
			}
			return out
		}
		pickF64 := func(n int) []float64 {
			out := make([]float64, n)
			for i := range out {
				out[i] = edgeF64[rng.Intn(len(edgeF64))]
			}
			return out
		}
		pickI32 := func(n int) []int32 {
			out := make([]int32, n)
			for i := range out {
				out[i] = edgeI32[rng.Intn(len(edgeI32))]
			}
			return out
		}
		pickI16 := func(n int) []int16 {
			out := make([]int16, n)
			for i := range out {
				out[i] = edgeI16[rng.Intn(len(edgeI16))]
			}
			return out
		}

		for trial := 0; trial < 60; trial++ {
			n := []int{0, 1, 2, 3, 4, 5, 7, 8, 9, 15, 16, 17, 24, 32, 33}[trial%15]

			// Scale / Sum32 / Mul32 / AddFloat32 / StereoMerge / Haar
			{
				a, b := pickF32(n), pickF32(n)
				g := edgeF32[trial%len(edgeF32)]
				d1, d2 := make([]float32, n), make([]float32, n)
				Scale(d1, a, g)
				runPureGo(func() { Scale(d2, a, g) })
				for i := range d1 {
					if !sameF32Strict(d1[i], d2[i]) {
						t.Fatalf("Scale trial %d i=%d", trial, i)
					}
				}
				Sum32(d1, a, b)
				runPureGo(func() { Sum32(d2, a, b) })
				for i := range d1 {
					if !sameF32Strict(d1[i], d2[i]) {
						t.Fatalf("Sum32 trial %d i=%d", trial, i)
					}
				}
				Mul32(d1, a, b)
				runPureGo(func() { Mul32(d2, a, b) })
				for i := range d1 {
					if !sameF32Strict(d1[i], d2[i]) {
						t.Fatalf("Mul32 trial %d i=%d", trial, i)
					}
				}
				x1, y1 := append([]float32(nil), a...), append([]float32(nil), b...)
				x2, y2 := append([]float32(nil), a...), append([]float32(nil), b...)
				StereoMerge(x1, y1, g, edgeF32[(trial+7)%len(edgeF32)], edgeF32[(trial+13)%len(edgeF32)])
				runPureGo(func() {
					StereoMerge(x2, y2, g, edgeF32[(trial+7)%len(edgeF32)], edgeF32[(trial+13)%len(edgeF32)])
				})
				for i := range x1 {
					if !sameF32Strict(x1[i], x2[i]) || !sameF32Strict(y1[i], y2[i]) {
						t.Fatalf("StereoMerge trial %d i=%d", trial, i)
					}
				}
				for _, st := range []int{1, 2, 4} {
					Haar(d1, a, st)
					runPureGo(func() { Haar(d2, a, st) })
					for i := range d1 {
						if !sameF32Strict(d1[i], d2[i]) {
							t.Fatalf("Haar stride=%d trial %d i=%d", st, trial, i)
						}
					}
				}
			}

			// CountBelow, DownmixClamp, WithinUnit, Float32ToInt16, Exp2s
			{
				x := pickF32(n)
				sc := edgeF32[trial%len(edgeF32)]
				c1 := CountBelow(x, sc)
				var c2 [3]int
				runPureGo(func() { c2 = CountBelow(x, sc) })
				if c1 != c2 {
					t.Fatalf("CountBelow trial %d: %v vs %v", trial, c1, c2)
				}
				u1 := WithinUnit(x)
				var u2 bool
				runPureGo(func() { u2 = WithinUnit(x) })
				if u1 != u2 {
					t.Fatalf("WithinUnit trial %d", trial)
				}
				i1, i2 := make([]int16, n), make([]int16, n)
				Float32ToInt16(i1, x)
				runPureGo(func() { Float32ToInt16(i2, x) })
				for i := range i1 {
					if i1[i] != i2[i] {
						t.Fatalf("Float32ToInt16 trial %d i=%d", trial, i)
					}
				}
				e1, e2 := make([]float32, n), make([]float32, n)
				k1 := Exp2s(e1, x)
				var k2 int
				runPureGo(func() { k2 = Exp2s(e2, x) })
				if k1 != k2 {
					t.Fatalf("Exp2s trial %d: %d vs %d", trial, k1, k2)
				}
				for i := 0; i < k1; i++ {
					if !sameF32Strict(e1[i], e2[i]) {
						t.Fatalf("Exp2s trial %d i=%d", trial, i)
					}
				}
				src64 := pickF64(2 * n)
				d1, d2 := make([]float32, n), make([]float32, n)
				DownmixClamp(d1, src64[:n], false)
				runPureGo(func() { DownmixClamp(d2, src64[:n], false) })
				for i := range d1 {
					if !sameF32Strict(d1[i], d2[i]) {
						t.Fatalf("DownmixClamp mono trial %d i=%d", trial, i)
					}
				}
				DownmixClamp(d1, src64, true)
				runPureGo(func() { DownmixClamp(d2, src64, true) })
				for i := range d1 {
					if !sameF32Strict(d1[i], d2[i]) {
						t.Fatalf("DownmixClamp stereo trial %d i=%d", trial, i)
					}
				}
			}

			// Input conditioning & Comb & Conversions
			{
				src := pickF64(2 * n)
				coef := edgeF32[trial%len(edgeF32)]
				mem := edgeF32[(trial+3)%len(edgeF32)]
				d1, d2 := make([]float32, n), make([]float32, n)
				m1 := PreEmphasis(d1, src[:n], coef, mem)
				var m2 float32
				runPureGo(func() { m2 = PreEmphasis(d2, src[:n], coef, mem) })
				if !sameF32Strict(m1, m2) {
					t.Fatalf("PreEmphasis mem trial %d", trial)
				}
				for i := range d1 {
					if !sameF32Strict(d1[i], d2[i]) {
						t.Fatalf("PreEmphasis trial %d i=%d", trial, i)
					}
				}
				l1, r1 := make([]float32, n), make([]float32, n)
				l2, r2 := make([]float32, n), make([]float32, n)
				ms0 := [2]float32{mem, edgeF32[(trial+5)%len(edgeF32)]}
				ms1 := PreEmphasisStereo(l1, r1, src, coef, ms0)
				var ms2 [2]float32
				runPureGo(func() { ms2 = PreEmphasisStereo(l2, r2, src, coef, ms0) })
				if !sameF32Strict(ms1[0], ms2[0]) || !sameF32Strict(ms1[1], ms2[1]) {
					t.Fatalf("PreEmphasisStereo mem trial %d", trial)
				}
				for i := range l1 {
					if !sameF32Strict(l1[i], l2[i]) || !sameF32Strict(r1[i], r2[i]) {
						t.Fatalf("PreEmphasisStereo trial %d i=%d", trial, i)
					}
				}
				dc1, dc2 := make([]float64, 2*n), make([]float64, 2*n)
				tiny := edgeF32[(trial+11)%len(edgeF32)]
				dm1 := DCRejectStereo(dc1, src, coef, tiny, ms0)
				var dm2 [2]float32
				runPureGo(func() { dm2 = DCRejectStereo(dc2, src, coef, tiny, ms0) })
				if !sameF32Strict(dm1[0], dm2[0]) || !sameF32Strict(dm1[1], dm2[1]) {
					t.Fatalf("DCRejectStereo mem trial %d", trial)
				}
				for i := range dc1 {
					if !sameF64Strict(dc1[i], dc2[i]) {
						t.Fatalf("DCRejectStereo trial %d i=%d", trial, i)
					}
				}
				xx1, yy1, xy1 := StereoEnergies(src)
				var xx2, yy2, xy2 float32
				runPureGo(func() { xx2, yy2, xy2 = StereoEnergies(src) })
				if !sameF32Strict(xx1, xx2) || !sameF32Strict(yy1, yy2) || !sameF32Strict(xy1, xy2) {
					t.Fatalf("StereoEnergies trial %d", trial)
				}
				b := [3]float32{edgeF32[trial%len(edgeF32)], edgeF32[(trial+1)%len(edgeF32)], edgeF32[(trial+2)%len(edgeF32)]}
				a := [2]float32{edgeF32[(trial+3)%len(edgeF32)], edgeF32[(trial+4)%len(edgeF32)]}
				s1 := [4]float32{edgeF32[(trial+5)%len(edgeF32)], edgeF32[(trial+6)%len(edgeF32)], edgeF32[(trial+7)%len(edgeF32)], edgeF32[(trial+8)%len(edgeF32)]}
				s2 := s1
				BiquadStereo(dc1, src, b, a, tiny, &s1)
				runPureGo(func() { BiquadStereo(dc2, src, b, a, tiny, &s2) })
				for i := range dc1 {
					if !sameF64Strict(dc1[i], dc2[i]) {
						t.Fatalf("BiquadStereo trial %d i=%d", trial, i)
					}
				}
				bm1 := [2]float32{s1[0], s1[1]}
				bm2 := bm1
				BiquadMono(dc1[:n], src[:n], b, a, tiny, &bm1)
				runPureGo(func() { BiquadMono(dc2[:n], src[:n], b, a, tiny, &bm2) })
				for i := 0; i < n; i++ {
					if !sameF64Strict(dc1[i], dc2[i]) {
						t.Fatalf("BiquadMono trial %d i=%d", trial, i)
					}
				}
				p1 := MaxAbs64(src)
				var p2 float32
				runPureGo(func() { p2 = MaxAbs64(src) })
				if !sameF32Strict(p1, p2) {
					t.Fatalf("MaxAbs64 trial %d", trial)
				}
				p0, p1p := 6+trial%10, 6+(trial+3)%10
				start := max(p0, p1p) + 2
				cx1 := pickF32(start + n)
				cx2 := append([]float32(nil), cx1...)
				cy1, cy2 := make([]float32, n), make([]float32, n)
				CombConst(cy1, cx1, start, n, p1p, b[0], b[1], b[2])
				CombConstGeneric(cy2, cx2, start, n, p1p, b[0], b[1], b[2])
				for i := range cy1 {
					if !sameF32Strict(cy1[i], cy2[i]) {
						t.Fatalf("CombConst trial %d i=%d", trial, i)
					}
				}
				var cg CombGains
				for k := range cg {
					cg[k] = edgeF32[(trial+k)%len(edgeF32)]
				}
				cw := pickF32(n)
				CombOverlap(cx1[start:], cx1, start, n, p0, p1p, &cg, cw)
				CombOverlapGeneric(cx2[start:], cx2, start, n, p0, p1p, &cg, cw)
				for i := range cx1 {
					if !sameF32Strict(cx1[i], cx2[i]) {
						t.Fatalf("CombOverlap trial %d i=%d", trial, i)
					}
				}
			}

			// DSP, FFT, MDCT, Filters, WarpedAutocorr4, Tonal, Transient
			{
				x, y := pickF32(n), pickF32(n)
				ip1 := InnerProductF32(x, y)
				var ip2 float64
				runPureGo(func() { ip2 = InnerProductF32(x, y) })
				if !sameF64Strict(ip1, ip2) {
					t.Fatalf("InnerProductF32 trial %d", trial)
				}
				en1 := EnergyF32(x)
				var en2 float64
				runPureGo(func() { en2 = EnergyF32(x) })
				if !sameF64Strict(en1, en2) {
					t.Fatalf("EnergyF32 trial %d", trial)
				}
				hsrc := pickF32(2 * n)
				hd1 := pickF32(n)
				hd2 := append([]float32(nil), hd1...)
				HalfBand2(hd1, hsrc, trial%2 == 1)
				runPureGo(func() { HalfBand2(hd2, hsrc, trial%2 == 1) })
				for i := range hd1 {
					if !sameF32Strict(hd1[i], hd2[i]) {
						t.Fatalf("HalfBand2 trial %d i=%d", trial, i)
					}
				}
				fx1 := pickF32(n)
				fx2 := append([]float32(nil), fx1...)
				fcoef := pickF32(5)
				FIRInPlace32(fx1, fcoef)
				runPureGo(func() { FIRInPlace32(fx2, fcoef) })
				for i := range fx1 {
					if !sameF32Strict(fx1[i], fx2[i]) {
						t.Fatalf("FIRInPlace32 trial %d i=%d", trial, i)
					}
				}
				var num, hist [PLCOrder]float32
				copy(num[:], pickF32(PLCOrder))
				copy(hist[:], pickF32(PLCOrder))
				f24x := pickF32(n + PLCOrder)
				f24a, f24b := make([]float32, n), make([]float32, n)
				FIR24(f24a, f24x, &num)
				runPureGo(func() { FIR24(f24b, f24x, &num) })
				for i := range f24a {
					if !sameF32Strict(f24a[i], f24b[i]) {
						t.Fatalf("FIR24 trial %d i=%d", trial, i)
					}
				}
				n4 := n &^ 3
				i24a := pickF32(n4)
				i24b := append([]float32(nil), i24a...)
				IIR24(i24a, &num, &hist)
				runPureGo(func() { IIR24(i24b, &num, &hist) })
				for i := range i24a {
					if !sameF32Strict(i24a[i], i24b[i]) {
						t.Fatalf("IIR24 trial %d i=%d", trial, i)
					}
				}
				ord := 2 + 2*(trial%12)
				wn := trial % 12
				wx := make([][4]float64, wn)
				for i := range wx {
					for k := 0; k < 4; k++ {
						wx[i][k] = edgeF64[rng.Intn(len(edgeF64))]
					}
				}
				var wc1, wc2 [MaxShapeOrder + 1][4]float64
				for i := range wc1 {
					for k := 0; k < 4; k++ {
						wc1[i][k] = edgeF64[rng.Intn(len(edgeF64))]
					}
				}
				wc2 = wc1
				warp := edgeF64[trial%len(edgeF64)]
				WarpedAutocorr4(&wc1, wx, ord, warp)
				runPureGo(func() { WarpedAutocorr4(&wc2, wx, ord, warp) })
				for i := 0; i <= ord; i++ {
					for k := 0; k < 4; k++ {
						if !sameF64Strict(wc1[i][k], wc2[i][k]) {
							t.Fatalf("WarpedAutocorr4 trial %d [%d][%d]", trial, i, k)
						}
					}
				}
			}

			// Integer overflow extremes across all integer kernels
			{
				s1 := pickI32(SynthOrder + n)
				s2 := append([]int32(nil), s1...)
				res := pickI32(n)
				ord := 5 + trial%12
				a := pickI16(ord)
				LPCSynth(s1, res, a)
				runPureGo(func() { LPCSynth(s2, res, a) })
				for i := range s1 {
					if s1[i] != s2[i] {
						t.Fatalf("LPCSynth trial %d i=%d", trial, i)
					}
				}
				lag := 10 + trial%15
				ls1 := pickI32(lag + 2 + n)
				ls2 := append([]int32(nil), ls1...)
				exc := pickI32(n)
				lr1, lr2 := make([]int32, n), make([]int32, n)
				var b [5]int16
				copy(b[:], pickI16(5))
				LTPSynth(ls1, exc, lr1, lag, &b)
				runPureGo(func() { LTPSynth(ls2, exc, lr2, lag, &b) })
				for i := range ls1 {
					if ls1[i] != ls2[i] {
						t.Fatalf("LTPSynth s trial %d i=%d", trial, i)
					}
				}
				for i := range lr1 {
					if lr1[i] != lr2[i] {
						t.Fatalf("LTPSynth res trial %d i=%d", trial, i)
					}
				}
				gd1, gd2 := make([]int16, n), make([]int16, n)
				gain := edgeI32[trial%len(edgeI32)]
				GainToInt16(gd1, res, gain)
				runPureGo(func() { GainToInt16(gd2, res, gain) })
				for i := range gd1 {
					if gd1[i] != gd2[i] {
						t.Fatalf("GainToInt16 trial %d i=%d", trial, i)
					}
				}
				pulses := pickI16(n)
				ex1, ex2 := make([]int32, n), make([]int32, n)
				sd1 := SilkExcitation(ex1, pulses, gain, edgeI32[(trial+1)%len(edgeI32)])
				var sd2 int32
				runPureGo(func() { sd2 = SilkExcitation(ex2, pulses, gain, edgeI32[(trial+1)%len(edgeI32)]) })
				if sd1 != sd2 {
					t.Fatalf("SilkExcitation seed trial %d", trial)
				}
				for i := range ex1 {
					if ex1[i] != ex2[i] {
						t.Fatalf("SilkExcitation trial %d i=%d", trial, i)
					}
				}
				mid, side := pickI16(n+2), pickI16(n+2)
				ml1, mr1 := make([]int16, n), make([]int16, n)
				ml2, mr2 := make([]int16, n), make([]int16, n)
				pr := [2]int32{edgeI32[trial%len(edgeI32)], edgeI32[(trial+2)%len(edgeI32)]}
				dl := [2]int32{edgeI32[(trial+3)%len(edgeI32)], edgeI32[(trial+4)%len(edgeI32)]}
				StereoMSToLR(ml1, mr1, mid, side, pr, dl)
				runPureGo(func() { StereoMSToLR(ml2, mr2, mid, side, pr, dl) })
				for i := range ml1 {
					if ml1[i] != ml2[i] || mr1[i] != mr2[i] {
						t.Fatalf("StereoMSToLR trial %d i=%d", trial, i)
					}
				}
				var py1, py2, px [8]int32
				var pp, pq [9]int32
				copy(px[:], pickI32(8))
				copy(pp[:], pickI32(9))
				copy(pq[:], pickI32(9))
				PolyQ16(&py1, &pp, &pq, &px, trial%9)
				runPureGo(func() { PolyQ16(&py2, &pp, &pq, &px, trial%9) })
				if py1 != py2 {
					t.Fatalf("PolyQ16 trial %d", trial)
				}
				var l4a, l4b LPC4
				for r := range l4a.H {
					copy(l4a.H[r][:], pickI32(4))
				}
				l4a.SetCoefficients(pickI16(1+trial%16), 1+trial%16, 1+trial%4)
				l4b = l4a
				var lo1, lo2 [4]int32
				row := rng.Intn(LPCRows - 15)
				l4a.Predict(row, &lo1)
				l4b.PredictGeneric(row, &lo2)
				if lo1 != lo2 {
					t.Fatalf("LPC4 trial %d", trial)
				}
				var w4a, w4b WarpedAR4
				for r := range w4a.S {
					copy(w4a.S[r][:], pickI32(4))
				}
				word := 2 + 2*(trial%12)
				w4a.SetCoefficients(pickI16(word), word, edgeI16[trial%len(edgeI16)], edgeI16[(trial+3)%len(edgeI16)], 1+trial%4)
				w4b = w4a
				var wd, wlf, wo1, wo2 [4]int32
				copy(wd[:], pickI32(4))
				copy(wlf[:], pickI32(4))
				w4a.Step(&wd, &wlf, &wo1)
				w4b.StepGeneric(&wd, &wlf, &wo2)
				if wo1 != wo2 || w4a.S != w4b.S {
					t.Fatalf("WarpedAR4 trial %d", trial)
				}
				var ca, cb NSQCand4
				ca.SetSubframe(edgeI32[trial%len(edgeI32)], edgeI32[(trial+1)%len(edgeI32)], edgeI32[(trial+2)%len(edgeI32)])
				ca.SetSample(edgeI32[(trial+3)%len(edgeI32)], edgeI32[(trial+4)%len(edgeI32)], edgeI32[(trial+5)%len(edgeI32)])
				copy(ca.Seed[:], pickI32(4))
				copy(ca.NAR[:], pickI32(4))
				copy(ca.LPCPred[:], pickI32(4))
				copy(ca.Shape[:], pickI32(4))
				copy(ca.LFAR[:], pickI32(4))
				copy(ca.RD[:], pickI32(4))
				cb = ca
				ca.Step()
				cb.StepGeneric()
				if ca != cb {
					t.Fatalf("NSQCand4 trial %d", trial)
				}
			}
		}
	})
}

func TestAuditNSQPlainUnderProfilerAndTrace(t *testing.T) {
	if !useAVX2 {
		t.Skip("no AVX2")
	}
	var np NSQPlain
	np.SetQuantizer(100, 3000)
	var b [5]int16
	call := NSQPlainCall{
		Pulses:  make([]int16, 80),
		XQ:      make([]int16, 80),
		ShpQ14:  make([]int32, 120),
		ShpPos:  40,
		PredQ15: make([]int32, 120),
		PredPos: 40,
		Voiced:  true,
		Lag:     20,
		BQ14:    &b,
		AQ12:    make([]int16, 16),
		ARQ13:   make([]int16, 16),
	}
	call.ShpQ14[39] = 0x12345678
	if err := pprof.StartCPUProfile(io.Discard); err == nil {
		for i := 0; i < 5000; i++ {
			np.Run(80, &call)
		}
		pprof.StopCPUProfile()
	}
	if err := trace.Start(io.Discard); err == nil {
		for i := 0; i < 5000; i++ {
			np.Run(80, &call)
		}
		trace.Stop()
	}
}
