//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func imdctPreNEON(fout *float32, x *float32, trig *float32, bitrev *int, n4, blocks int)

//go:noescape
func imdctPostNEON(buf *float32, fout, trig *float32, n4, blocks int)

func imdctPreArch(fout []float32, x []float32, trig []float32, bitrev []int, n4 int) int {
	if !useNEON || n4 < 4 {
		return 0
	}
	imdctPreNEON(&fout[0], &x[0], &trig[0], &bitrev[0], n4, n4/4)
	return n4 &^ 3
}

func imdctPostArch(buf []float32, fout, trig []float32, n4 int) int {
	blocks := ((n4 + 1) / 2) / 4
	if !useNEON || blocks == 0 || n4%4 != 0 {
		return 0
	}
	imdctPostNEON(&buf[0], &fout[0], &trig[0], n4, blocks)
	return blocks * 4
}

//go:noescape
func tdacWindowNEON(buf, w *float32, n, blocks int)

func tdacWindowArch(buf, w []float32) int {
	blocks := len(w) / 2 / 4
	if !useNEON || blocks == 0 {
		return 0
	}
	tdacWindowNEON(&buf[0], &w[0], len(w), blocks)
	return blocks * 4
}

//go:noescape
func mdctPreNEON(fout, f, trig *float32, bitrev *int, n4, blocks int, scale float32)

//go:noescape
func mdctPostNEON(out, fout, trig *float32, n4, blocks int)

func mdctPreArch(fout, f, trig []float32, scale float32, bitrev []int, n4 int) int {
	blocks := n4 / 4
	if !useNEON || blocks == 0 {
		return 0
	}
	mdctPreNEON(&fout[0], &f[0], &trig[0], &bitrev[0], n4, blocks, scale)
	return blocks * 4
}

func mdctPostArch(out, fout, trig []float32, n4 int) int {
	blocks := n4 / 8
	if !useNEON || blocks == 0 {
		return 0
	}
	mdctPostNEON(&out[0], &fout[0], &trig[0], n4, blocks)
	return blocks * 4
}

//go:noescape
func mdctFoldHeadNEON(f, a, b, c, d, w1, w2 *float32)

//go:noescape
func mdctFoldTailNEON(f, a, b, c, d, w1, w2 *float32)

//go:noescape
func mdctFoldMidNEON(f, a, b *float32, blocks int)

func mdctFoldArch(f, in, w []float32, n int) bool {
	ov := len(w)
	nfold := ov / 4
	if !useNEON || nfold < 4 {
		return false
	}
	up, down := ov/2, n-1+ov/2
	for i := 0; i < nfold; i += 4 {
		i := min(i, nfold-4)
		mdctFoldHeadNEON(&f[2*i], &in[up+n+2*i], &in[down-2*i-7], &in[up+2*i], &in[down-n-2*i-7],
			&w[ov/2+2*i], &w[ov/2-1-2*i-7])
		j := n/2 - nfold + i
		mdctFoldTailNEON(&f[2*j], &in[up-n+2*j], &in[down-2*j-7], &in[up+2*j], &in[down+n-2*j-7],
			&w[2*i], &w[ov-1-2*i-7])
	}
	m := n/2 - 2*nfold
	blocks := m / 4
	if blocks > 0 {
		mdctFoldMidNEON(&f[2*nfold], &in[up+2*nfold], &in[down-2*nfold-7], blocks)
	}
	for i := nfold + 4*blocks; i < nfold+m; i++ {
		f[2*i], f[2*i+1] = in[down-2*i], in[up+2*i]
	}
	return true
}
