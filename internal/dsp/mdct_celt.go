package dsp

import (
	"math"
	"sync"

	"github.com/darui3018823/opus/internal/kernels"
)

//go:generate go run generate_mdct_twiddles.go

// CELTMode holds parameters for the CELT MDCT with small-overlap model.
type CELTMode struct {
	N       int       // frame size (e.g. 960)
	Overlap int       // overlap size (e.g. 120)
	Window  []float64 // synthesis window of length Overlap (rising ramp, 0→1)
	// Window32 is Window, whose values are all float32, as float32.
	Window32 []float32
	// Forward MDCT scratch (a mode belongs to one encoder or decoder).
	fwdF  []float32
	fwdFC []Complex
	fwdZ  []Complex
	fwdIn []opusComplex
	// Backward MDCT scratch.
	bwdF  []Complex
	bwdZ  []Complex
	bwdIn []opusComplex
	// trig caches libopusMDCTTwiddle(N, i) for i < N.
	trig []float32
}

// twiddles returns the mode's MDCT twiddles, libopusMDCTTwiddle(N, i).
func (m *CELTMode) twiddles() []float32 {
	if len(m.trig) != m.N {
		m.trig = sharedMDCTTwiddles(m.N)
	}
	return m.trig
}

// mdctTwiddleCache holds one read-only twiddle table per MDCT size, shared by
// every mode of that size.
var mdctTwiddleCache sync.Map // int -> []float32

func sharedMDCTTwiddles(n int) []float32 {
	if t, ok := mdctTwiddleCache.Load(n); ok {
		return t.([]float32)
	}
	t := make([]float32, n)
	for i := range t {
		t[i] = libopusMDCTTwiddle(n, i)
	}
	actual, _ := mdctTwiddleCache.LoadOrStore(n, t)
	return actual.([]float32)
}

// NewCELTMode creates a CELT mode.  window is the overlap-region window (length = overlap).
func NewCELTMode(N, overlap int, window []float32) *CELTMode {
	w := make([]float64, overlap)
	for i, v := range window {
		w[i] = float64(v)
	}
	w32 := make([]float32, overlap)
	copy(w32, window)
	return &CELTMode{N: N, Overlap: overlap, Window: w, Window32: w32}
}

// IMDCT computes the N-point CELT inverse MDCT and returns N raw (unwindowed)
// time-domain samples.  Windowing is deferred to InverseOverlapAdd.
//
// Formula (RFC 6716 §5.5.2):
//
//	Y[n] = (2/N) * sum_{k=0}^{N-1} X[k] * cos(π/N * (k+1/2) * (n + N/2 + 1/2))
//	     = (2/N) * Re( exp(iπ(2n+N+1)/(4N)) * DFT_{2N}(a')[n] )
//	where a'[k] = X[k] * exp(iπk(N+1)/(2N))  (zero-padded to 2N)
func (m *CELTMode) IMDCT(X []float64) []float64 {
	N := m.N

	// Pre-multiply X[k] by exp(iπk/(2N)) so the half-bin term in
	// (k+1/2)*(n+N/2+1/2) can be represented by an integer DFT bin.
	a := make([]Complex, 2*N)
	for k := 0; k < N; k++ {
		ang := math.Pi * float64(k) / float64(2*N)
		a[k] = Complex{Real: X[k] * math.Cos(ang), Imag: X[k] * math.Sin(ang)}
	}

	// 2N-point DFT.
	Z := AnyFFT(a)

	// Post-multiply:
	// Y[n] = Re(exp(iπ(2j+1)/(4N)) * Z[(2N-j) mod 2N]) * (2/N),
	// where j = n + N/2.
	scale := 2.0 / float64(N)
	y := make([]float64, N)
	for n := 0; n < N; n++ {
		j := n + N/2
		ang := math.Pi * float64(2*j+1) / float64(4*N)
		zn := Z[(2*N-j)%(2*N)]
		y[n] = (float64(math.Cos(ang)*zn.Real) - float64(math.Sin(ang)*zn.Imag)) * scale
	}

	return y
}

// IMDCTRaw computes the raw libopus clt_mdct_backward buffer before the final
// TDAC mirror/window step. Unlike IMDCT, this is not normalised by 2/N and the
// samples are in libopus' internal half-overlap-shifted order.
func (m *CELTMode) IMDCTRaw(X []float64) []float64 {
	return toFloat64s(m.imdctRawInto(toFloat32s(X[:m.N]), make([]float32, m.N)))
}

func toFloat32s(x []float64) []float32 {
	out := make([]float32, len(x))
	kernels.Float64sToFloat32s(out, x)
	return out
}

func toFloat64s(x []float32) []float64 {
	out := make([]float64, len(x))
	kernels.Float32sToFloat64s(out, x)
	return out
}

// imdctRawInto is IMDCTRaw writing the N raw samples into buf. The FFT
// scratch belongs to the mode.
func (m *CELTMode) imdctRawInto(X, buf []float32) []float32 {
	if opusFFTPlanIndex(m.N/2) >= 0 {
		return m.imdctRawStatic(X, buf)
	}
	return m.imdctRawGeneric(X, buf)
}

// imdctRawGeneric is the reference imdctRawInto through the Complex FFT
// interface; it also serves sizes without a static FFT plan.
func (m *CELTMode) imdctRawGeneric(X, buf []float32) []float32 {
	N := m.N
	N2 := N
	N4 := N / 2

	if len(m.bwdF) != N4 {
		m.bwdF = make([]Complex, N4)
		m.bwdZ = make([]Complex, N4)
		m.bwdIn = make([]opusComplex, N4)
	}
	f := m.bwdF
	for i := 0; i < N4; i++ {
		xp1 := X[2*i]
		xp2 := X[N2-1-2*i]
		t0 := libopusMDCTTwiddle(N, i)
		t1 := libopusMDCTTwiddle(N, N4+i)
		yr := float32(xp2*t0) + float32(xp1*t1)
		yi := float32(xp1*t0) - float32(xp2*t1)
		f[i] = Complex{Real: float64(yi), Imag: float64(yr)}
	}
	z := opusFFTInto(f, m.bwdIn, m.bwdZ)
	buf = buf[:N2]
	for i, c := range z {
		buf[2*i] = float32(c.Real)
		buf[2*i+1] = float32(c.Imag)
	}

	for i := 0; i < (N4+1)/2; i++ {
		yp0 := 2 * i
		yp1 := N2 - 2 - 2*i

		re := buf[yp0+1]
		im := buf[yp0]
		t0 := libopusMDCTTwiddle(N, i)
		t1 := libopusMDCTTwiddle(N, N4+i)
		yr := float32(re*t0) + float32(im*t1)
		yi := float32(re*t1) - float32(im*t0)

		re = buf[yp1+1]
		im = buf[yp1]
		buf[yp0] = yr
		buf[yp1+1] = yi

		t0 = libopusMDCTTwiddle(N, N4-i-1)
		t1 = libopusMDCTTwiddle(N, N2-i-1)
		yr = float32(re*t0) + float32(im*t1)
		yi = float32(re*t1) - float32(im*t0)
		buf[yp1] = yr
		buf[yp0+1] = yi
	}
	return buf
}

// imdctRawStatic is imdctRawInto for the static-mode FFT sizes. It performs
// the same float32 operations in the same order, but writes the pre-rotation
// straight into the FFT's bit-reversed buffer and post-rotates from it, so
// the output is identical.
func (m *CELTMode) imdctRawStatic(X, buf []float32) []float32 {
	N := m.N
	N2 := N
	N4 := N / 2
	trig := m.twiddles()
	plan := getOpusFFTPlan(N4)
	if len(m.bwdIn) != N4 {
		m.bwdIn = make([]opusComplex, N4)
	}
	fout := m.bwdIn
	X = X[:N2]
	if kernels.HasFFT() {
		kernels.IMDCTPreRotate(floats(fout), X, trig, plan.bitrevK, N4)
	} else {
		bitrev := plan.bitrev[:N4]
		for i := 0; i < N4; i++ {
			xp1 := X[2*i]
			xp2 := X[N2-1-2*i]
			t0 := trig[i]
			t1 := trig[N4+i]
			yr := float32(xp2*t0) + float32(xp1*t1)
			yi := float32(xp1*t0) - float32(xp2*t1)
			fout[bitrev[i]] = opusComplex{r: yi, i: yr}
		}
	}
	plan.transform(fout)

	// fout[k] holds the pair buf[2k], buf[2k+1] of the generic path; every
	// pair is read before the rotation below overwrites it.
	buf = buf[:N2]
	if kernels.HasFFT() {
		kernels.IMDCTPostRotate(buf, floats(fout), trig, N4)
		return buf
	}
	for i := 0; i < (N4+1)/2; i++ {
		yp0 := 2 * i
		yp1 := N2 - 2 - 2*i
		k1 := N4 - 1 - i

		re := fout[i].i
		im := fout[i].r
		t0 := trig[i]
		t1 := trig[N4+i]
		yr := float32(re*t0) + float32(im*t1)
		yi := float32(re*t1) - float32(im*t0)

		re = fout[k1].i
		im = fout[k1].r
		buf[yp0] = yr
		buf[yp1+1] = yi

		t0 = trig[N4-i-1]
		t1 = trig[N2-i-1]
		yr = float32(re*t0) + float32(im*t1)
		yi = float32(re*t1) - float32(im*t0)
		buf[yp1] = yr
		buf[yp0+1] = yi
	}
	return buf
}

func libopusMDCTTwiddle(n, index int) float32 {
	offset := 0
	switch n {
	case 960:
	case 480:
		offset = 960
	case 240:
		offset = 1440
	case 120:
		offset = 1680
	default:
		return float32(math.Cos(2 * math.Pi * (float64(index) + 0.125) / float64(2*n)))
	}
	return math.Float32frombits(libopusMDCTTwiddleBits[offset+index])
}

// CLTMDCTForward performs the CELT forward MDCT, the analysis counterpart of
// CLTMDCTBackward: a float32-faithful port of libopus clt_mdct_forward_c
// (celt/mdct.c, float build) for the non-subdivided (stride=1) case — the
// window/shuffle/fold, the pre-rotation with the static mode's float32
// twiddles scaled by the KISS FFT's 1/nfft, the float32 KISS FFT stage
// ordering (opusFFT) and the post-rotation, so the coefficients are
// bit-identical to libopus for the 48 kHz mode sizes.
//
// Input `in` is the analysis buffer of length N+Overlap: the first Overlap
// samples are the windowed transition from the previous frame and the remaining
// N samples are the current frame (libopus celt_encoder compute_mdcts passes
// in+b*N over a buffer of stride B*N+overlap). Output is N MDCT coefficients
// matching the layout consumed by CLTMDCTBackward.
func (m *CELTMode) CLTMDCTForward(in []float64) []float64 {
	return m.CLTMDCTForwardInto(in, make([]float64, m.N))
}

// CLTMDCTForwardInto is CLTMDCTForward writing the N coefficients into dst,
// which must not alias in. It returns dst[:N].
func (m *CELTMode) CLTMDCTForwardInto(in []float64, dst []float64) []float64 {
	return m.cltMDCTForward(in, dst, opusFFTPlanIndex(m.N/2) >= 0)
}

// cltMDCTForward is CLTMDCTForwardInto. With static set (a static-mode FFT
// size), the pre-rotation goes straight into the FFT's bit-reversed float32
// buffer and the post-rotation reads it back; the generic path's float64
// round trips are exact, so both give identical coefficients.
func (m *CELTMode) cltMDCTForward(in []float64, dst []float64, static bool) []float64 {
	N := m.N        // libopus N2 (e.g. 960)
	N2 := N         // 960
	N4 := N / 2     // 480
	ov := m.Overlap // 120
	w := m.Window   // length ov (float32-exact values)
	// st->scale of the N/4-point KISS FFT: 1.f/nfft.
	scale := float32(1) / float32(N4)

	if len(m.fwdF) != N2 {
		m.fwdF = make([]float32, N2)
		m.fwdIn = make([]opusComplex, N4)
	}
	f := m.fwdF

	// Window, shuffle, fold (libopus clt_mdct_forward "Window, shuffle, fold").
	xp1 := ov >> 1
	xp2 := N2 - 1 + (ov >> 1)
	wp1 := ov >> 1
	wp2 := (ov >> 1) - 1
	yp := 0
	nfold := (ov + 3) >> 2
	i := 0
	x := func(k int) float32 { return float32(in[k]) }
	win := func(k int) float32 { return float32(w[k]) }
	for ; i < nfold; i++ {
		f[yp] = float32(x(xp1+N2)*win(wp2)) + float32(x(xp2)*win(wp1))
		yp++
		f[yp] = float32(x(xp1)*win(wp1)) - float32(x(xp2-N2)*win(wp2))
		yp++
		xp1 += 2
		xp2 -= 2
		wp1 += 2
		wp2 -= 2
	}
	// Flat middle (no window).
	wp1 = 0
	wp2 = ov - 1
	for ; i < N4-nfold; i++ {
		f[yp] = x(xp2)
		yp++
		f[yp] = x(xp1)
		yp++
		xp1 += 2
		xp2 -= 2
	}
	for ; i < N4; i++ {
		f[yp] = float32(-x(xp1-N2)*win(wp1)) + float32(x(xp2)*win(wp2))
		yp++
		f[yp] = float32(x(xp1)*win(wp2)) + float32(x(xp2+N2)*win(wp1))
		yp++
		xp1 += 2
		xp2 -= 2
		wp1 += 2
		wp2 -= 2
	}

	if static {
		trig := m.twiddles()
		plan := getOpusFFTPlan(N4)
		fout := m.fwdIn
		bitrev := plan.bitrev[:N4]
		// Pre-rotation (float build: scale before the FFT).
		for i := 0; i < N4; i++ {
			t0 := trig[i]
			t1 := trig[N4+i]
			re := f[2*i]
			im := f[2*i+1]
			yr := float32(re*t0) - float32(im*t1)
			yi := float32(im*t0) + float32(re*t1)
			fout[bitrev[i]] = opusComplex{r: yr * scale, i: yi * scale}
		}
		plan.transform(fout)
		// Post-rotation (stride=1): out[2i]=yr from the low end, out[N2-1-2i]=yi.
		out := dst[:N2]
		for i := 0; i < N4; i++ {
			t0 := trig[i]
			t1 := trig[N4+i]
			fr := fout[i].r
			fi := fout[i].i
			yr := float32(fi*t1) - float32(fr*t0)
			yi := float32(fr*t1) + float32(fi*t0)
			out[2*i] = float64(yr)
			out[N2-1-2*i] = float64(yi)
		}
		return out
	}

	// The Complex scratch serves only this generic path.
	if len(m.fwdFC) != N4 {
		m.fwdFC = make([]Complex, N4)
		m.fwdZ = make([]Complex, N4)
	}
	// Pre-rotation (float build: scale before the FFT).
	fc := m.fwdFC
	for i := 0; i < N4; i++ {
		t0 := libopusMDCTTwiddle(N, i)
		t1 := libopusMDCTTwiddle(N, N4+i)
		re := f[2*i]
		im := f[2*i+1]
		yr := float32(re*t0) - float32(im*t1)
		yi := float32(im*t0) + float32(re*t1)
		fc[i] = Complex{Real: float64(yr * scale), Imag: float64(yi * scale)}
	}

	// N/4 complex FFT with libopus' float KISS FFT (bit reversal inside).
	z := opusFFTInto(fc, m.fwdIn, m.fwdZ)

	// Post-rotation (stride=1): out[2i]=yr from the low end, out[N2-1-2i]=yi.
	out := dst[:N2]
	for i := 0; i < N4; i++ {
		t0 := libopusMDCTTwiddle(N, i)
		t1 := libopusMDCTTwiddle(N, N4+i)
		fr := float32(z[i].Real)
		fi := float32(z[i].Imag)
		yr := float32(fi*t1) - float32(fr*t0)
		yi := float32(fr*t1) + float32(fi*t0)
		out[2*i] = float64(yr)
		out[N2-1-2*i] = float64(yi)
	}
	return out
}

// CLTMDCTBackward performs the CELT inverse transform and TDAC mirror/window
// step matching libopus clt_mdct_backward. carry holds the ov/2 future samples
// preserved from the previous call in libopus' decode_mem layout.
func (m *CELTMode) CLTMDCTBackward(X []float64, carry []float64) []float64 {
	half := m.Overlap / 2
	out := make([]float32, m.N+half)
	kernels.Float64sToFloat32s(out[:half], carry[:half])
	m.CLTMDCTBackwardInPlace(toFloat32s(X[:m.N]), out)
	clear(carry)
	kernels.Float32sToFloat64s(carry[:half], out[m.N:])
	return toFloat64s(out[:m.N])
}

// CLTMDCTBackwardInPlace is clt_mdct_backward on libopus's decode_mem layout:
// out[:ov/2] holds the carry of the previous transform, out[:N] receives the
// output samples and out[N:N+ov/2] the carry for the next one, which starts
// there. X must not alias out.
func (m *CELTMode) CLTMDCTBackwardInPlace(X, out []float32) {
	half := m.Overlap / 2
	out = out[:m.N+half]
	m.imdctRawInto(X, out[half:])
	kernels.TDACWindow(out, m.Window32)
}

// InverseOverlapAdd is the MDCT-IV overlap-add currently used by CELT synthesis.
func (m *CELTMode) InverseOverlapAdd(y []float64, tail []float64) []float64 {
	N := m.N
	ov := m.Overlap
	out := make([]float64, N)
	for i := 0; i < ov; i++ {
		out[i] = float64(y[i]*m.Window[i]) + float64(tail[i]*m.Window[ov-1-i])
	}
	for i := ov; i < N; i++ {
		out[i] = y[i]
	}
	copy(tail, y[N-ov:])
	return out
}
