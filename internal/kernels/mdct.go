package kernels

import "slices"

// The pre- and post-rotations of the float libopus backward MDCT
// (clt_mdct_backward_c) for the static-mode sizes, around the N/4-point
// complex FFT. fout is the FFT buffer as interleaved complex float32, trig
// the mode's N/2 float32 twiddles, x the coefficients and buf the output.

// BitRev is an FFT input permutation whose indices have been checked once,
// so the kernels can scatter through it without bounds checks.
type BitRev struct{ idx []int }

// NewBitRev validates that perm holds indices in [0, len(perm)).
func NewBitRev(perm []int) *BitRev {
	for _, b := range perm {
		if uint(b) >= uint(len(perm)) {
			panic("kernels: bitrev index out of range")
		}
	}
	// Keep a private copy: the kernels trust these indices, so a later
	// change to the caller's slice must not reach them.
	return &BitRev{idx: slices.Clone(perm)}
}

// mdctCheck checks that each length holds at least 2*n4 values. n4 is
// compared with half the length so that 2*n4 is never computed unchecked.
func mdctCheck(n4 int, lens ...int) {
	for _, l := range lens {
		if n4 > l/2 {
			panic("kernels: MDCT buffer shorter than 2*n4")
		}
	}
}

// IMDCTPreRotate writes the pre-rotated coefficients into the bit-reversed
// FFT input: for i < n4,
//
//	xp1, xp2 = x[2i], x[2*n4-1-2i]
//	fout[bitrev[i]] = (xp1*t0 - xp2*t1, xp2*t0 + xp1*t1),  t0, t1 = trig[i], trig[n4+i]
//
// bitrev must have exactly n4 entries.
func IMDCTPreRotate(fout []float32, x []float32, trig []float32, bitrev *BitRev, n4 int) {
	if n4 <= 0 {
		return
	}
	mdctCheck(n4, len(x), len(trig), len(fout))
	br := bitrev.idx
	if len(br) != n4 {
		panic("kernels: bitrev size mismatch")
	}
	done := 0
	if n4%4 == 0 {
		done = imdctPreArch(fout, x, trig, br, n4)
	}
	imdctPreGeneric(fout, x, trig, br, n4, done)
}

// IMDCTPreRotateGeneric is the pure Go reference for IMDCTPreRotate.
func IMDCTPreRotateGeneric(fout []float32, x []float32, trig []float32, bitrev []int, n4 int) {
	imdctPreGeneric(fout, x, trig, bitrev, n4, 0)
}

func imdctPreGeneric(fout []float32, x []float32, trig []float32, bitrev []int, n4, from int) {
	n2 := 2 * n4
	for i := from; i < n4; i++ {
		xp1 := x[2*i]
		xp2 := x[n2-1-2*i]
		t0 := trig[i]
		t1 := trig[n4+i]
		yr := float32(xp2*t0) + float32(xp1*t1)
		yi := float32(xp1*t0) - float32(xp2*t1)
		b := bitrev[i]
		fout[2*b], fout[2*b+1] = yi, yr
	}
}

// IMDCTPostRotate rotates the FFT output into buf[:2*n4], walking from both
// ends: for i < (n4+1)/2, with k = n4-1-i,
//
//	buf[2i], buf[2*n4-1-2i]   from fout[i] and trig[i], trig[n4+i]
//	buf[2*n4-2-2i], buf[2i+1] from fout[k] and trig[n4-1-i], trig[2*n4-1-i]
func IMDCTPostRotate(buf []float32, fout []float32, trig []float32, n4 int) {
	if n4 <= 0 {
		return
	}
	mdctCheck(n4, len(buf), len(trig), len(fout))
	done := imdctPostArch(buf, fout, trig, n4)
	imdctPostGeneric(buf, fout, trig, n4, done)
}

// IMDCTPostRotateGeneric is the pure Go reference for IMDCTPostRotate.
func IMDCTPostRotateGeneric(buf []float32, fout []float32, trig []float32, n4 int) {
	imdctPostGeneric(buf, fout, trig, n4, 0)
}

func imdctPostGeneric(buf []float32, fout []float32, trig []float32, n4, from int) {
	n2 := 2 * n4
	for i := from; i < (n4+1)/2; i++ {
		yp0 := 2 * i
		yp1 := n2 - 2 - 2*i
		k1 := n4 - 1 - i

		re := fout[2*i+1]
		im := fout[2*i]
		t0 := trig[i]
		t1 := trig[n4+i]
		yr := float32(re*t0) + float32(im*t1)
		yi := float32(re*t1) - float32(im*t0)

		re = fout[2*k1+1]
		im = fout[2*k1]
		buf[yp0] = yr
		buf[yp1+1] = yi

		t0 = trig[n4-i-1]
		t1 = trig[n2-i-1]
		yr = float32(re*t0) + float32(im*t1)
		yi = float32(re*t1) - float32(im*t0)
		buf[yp1] = yr
		buf[yp0+1] = yi
	}
}

// TDACWindow is clt_mdct_backward's final mirror step over the overlap: for
// i < len(w)/2, with j = len(w)-1-i,
//
//	buf[i], buf[j] = w[j]*buf[i] - w[i]*buf[j], w[i]*buf[i] + w[j]*buf[j]
//
// each product rounded before the sum. len(w) must be even.
func TDACWindow(buf, w []float32) {
	buf = buf[:len(w)]
	done := tdacWindowArch(buf, w)
	tdacWindowGeneric(buf, w, done)
}

func tdacWindowGeneric(buf, w []float32, from int) {
	n := len(w)
	for i := from; i < n/2; i++ {
		j := n - 1 - i
		x1, x2 := buf[j], buf[i]
		wi, wj := w[i], w[j]
		buf[i] = float32(wj*x2) - float32(wi*x1)
		buf[j] = float32(wi*x2) + float32(wj*x1)
	}
}

// MDCTPreRotate writes clt_mdct_forward's pre-rotated and scaled folded
// input into the bit-reversed FFT input: for i < n4,
//
//	re, im = f[2i], f[2i+1]
//	fout[bitrev[i]] = ((re*t0 - im*t1)*scale, (im*t0 + re*t1)*scale),  t0, t1 = trig[i], trig[n4+i]
//
// bitrev must have exactly n4 entries.
func MDCTPreRotate(fout, f, trig []float32, scale float32, bitrev *BitRev, n4 int) {
	if n4 <= 0 {
		return
	}
	mdctCheck(n4, len(f), len(trig), len(fout))
	br := bitrev.idx
	if len(br) != n4 {
		panic("kernels: bitrev size mismatch")
	}
	mdctPreGeneric(fout, f, trig, scale, br, n4, mdctPreArch(fout, f, trig, scale, br, n4))
}

func mdctPreGeneric(fout, f, trig []float32, scale float32, bitrev []int, n4, from int) {
	for i := from; i < n4; i++ {
		re, im := f[2*i], f[2*i+1]
		t0, t1 := trig[i], trig[n4+i]
		yr := float32(re*t0) - float32(im*t1)
		yi := float32(im*t0) + float32(re*t1)
		b := bitrev[i]
		fout[2*b], fout[2*b+1] = yr*scale, yi*scale
	}
}

// MDCTPostRotate is clt_mdct_forward's post-rotation for stride 1: for
// i < n4,
//
//	fr, fi = fout[2i], fout[2i+1]
//	out[2i] = fi*t1 - fr*t0, out[2*n4-1-2i] = fr*t1 + fi*t0,  t0, t1 = trig[i], trig[n4+i]
func MDCTPostRotate(out, fout, trig []float32, n4 int) {
	if n4 <= 0 {
		return
	}
	mdctCheck(n4, len(out), len(trig), len(fout))
	done := mdctPostArch(out, fout, trig, n4)
	mdctPostGeneric(out, fout, trig, n4, done)
}

// mdctPostGeneric handles from <= i < n4-from; the kernels work inwards from
// both ends.
func mdctPostGeneric(out, fout, trig []float32, n4, from int) {
	for i := from; i < n4-from; i++ {
		fr, fi := fout[2*i], fout[2*i+1]
		t0, t1 := trig[i], trig[n4+i]
		out[2*i] = float32(fi*t1) - float32(fr*t0)
		out[2*n4-1-2*i] = float32(fr*t1) + float32(fi*t0)
	}
}

// MDCTFold is clt_mdct_forward's "window, shuffle, fold" step: it folds the
// n+len(w) samples in in, windowed by w at both ends, into the n values f.
// n and len(w) must be multiples of 4 with len(w) <= n. f must not overlap in.
func MDCTFold(f, in, w []float32, n int) {
	ov := len(w)
	if n < 0 || n%4 != 0 || ov%4 != 0 || ov > n {
		panic("kernels: MDCT fold size")
	}
	f, in = f[:n], in[:n+ov]
	if !mdctFoldArch(f, in, w, n) {
		MDCTFoldGeneric(f, in, w, n)
	}
}

// MDCTFoldGeneric is the pure Go reference for MDCTFold.
func MDCTFoldGeneric(f, in, w []float32, n int) {
	ov := len(w)
	// up and down are the positions xp1 and xp2 of iteration 0; they move by
	// two per iteration, in opposite directions.
	up, down := ov/2, n-1+ov/2
	nfold := ov / 4
	for i := 0; i < nfold; i++ {
		xp1, xp2 := up+2*i, down-2*i
		wp1, wp2 := ov/2+2*i, ov/2-1-2*i
		f[2*i] = float32(in[xp1+n]*w[wp2]) + float32(in[xp2]*w[wp1])
		f[2*i+1] = float32(in[xp1]*w[wp1]) - float32(in[xp2-n]*w[wp2])
	}
	// Flat middle (no window).
	if m := n/2 - 2*nfold; m > 0 {
		mid := f[2*nfold:][:2*m]
		a := in[up+2*nfold:][:2*m]         // forwards from xp1
		b := in[down-2*nfold-2*m+1:][:2*m] // backwards from xp2
		for k := 0; k+1 < len(mid); k += 2 {
			mid[k] = b[len(b)-1-k]
			mid[k+1] = a[k]
		}
	}
	for i := n/2 - nfold; i < n/2; i++ {
		xp1, xp2 := up+2*i, down-2*i
		wp1 := 2 * (i - (n/2 - nfold))
		wp2 := ov - 1 - wp1
		f[2*i] = float32(-in[xp1-n]*w[wp1]) + float32(in[xp2]*w[wp2])
		f[2*i+1] = float32(in[xp1]*w[wp2]) + float32(in[xp2+n]*w[wp1])
	}
}
