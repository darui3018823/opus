//go:build amd64 && !purego

package kernels

//go:noescape
func imdctPreSSE(fout *float32, x *float32, trig *float32, bitrev *int, n4, blocks int)

//go:noescape
func imdctPostSSE(buf *float32, fout, trig *float32, n4, from, blocks int)

//go:noescape
func imdctPreAVX2(fout, x, trig *float32, bitrev *int, n4, blocks int)

//go:noescape
func imdctPostAVX2(buf, fout, trig *float32, n4, blocks int)

//go:noescape
func tdacWindowAVX2(buf, w *float32, n, blocks int)

func imdctPreArch(fout []float32, x []float32, trig []float32, bitrev []int, n4 int) int {
	if !useSSE || n4 < 4 {
		return 0
	}
	if useAVX2 && n4%8 == 0 {
		imdctPreAVX2(&fout[0], &x[0], &trig[0], &bitrev[0], n4, n4/8)
		return n4
	}
	imdctPreSSE(&fout[0], &x[0], &trig[0], &bitrev[0], n4, n4/4)
	return n4 &^ 3
}

func imdctPostArch(buf []float32, fout, trig []float32, n4 int) int {
	blocks := ((n4 + 1) / 2) / 4
	if !useSSE || blocks == 0 || n4%4 != 0 {
		return 0
	}
	from := 0
	if useAVX2 && blocks >= 2 {
		imdctPostAVX2(&buf[0], &fout[0], &trig[0], n4, blocks/2)
		from = blocks / 2 * 8
	}
	if from < blocks*4 {
		imdctPostSSE(&buf[0], &fout[0], &trig[0], n4, from, blocks-from/4)
	}
	return blocks * 4
}

//go:noescape
func tdacWindowSSE(buf, w *float32, n, blocks int)

func tdacWindowArch(buf, w []float32) int {
	blocks := len(w) / 2 / 4
	if !useSSE || blocks == 0 {
		return 0
	}
	i := 0
	if useAVX2 && blocks >= 2 {
		tdacWindowAVX2(&buf[0], &w[0], len(w), blocks/2)
		i = blocks / 2 * 8
	}
	if i < blocks*4 {
		tdacWindowSSE(&buf[i], &w[i], len(w)-2*i, blocks-i/4)
	}
	return blocks * 4
}

//go:noescape
func mdctPreSSE(fout, f, trig *float32, bitrev *int, n4, blocks int, scale float32)

//go:noescape
func mdctPostSSE(out, fout, trig *float32, n4, blocks int)

func mdctPreArch(fout, f, trig []float32, scale float32, bitrev []int, n4 int) int {
	blocks := n4 / 4
	if !useSSE || blocks == 0 {
		return 0
	}
	mdctPreSSE(&fout[0], &f[0], &trig[0], &bitrev[0], n4, blocks, scale)
	return blocks * 4
}

func mdctPostArch(out, fout, trig []float32, n4 int) int {
	blocks := n4 / 8
	if !useSSE || blocks == 0 {
		return 0
	}
	mdctPostSSE(&out[0], &fout[0], &trig[0], n4, blocks)
	return blocks * 4
}

//go:noescape
func mdctFoldHeadAVX(f, a, b, c, d, w1, w2 *float32)

//go:noescape
func mdctFoldTailAVX(f, a, b, c, d, w1, w2 *float32)

//go:noescape
func mdctFoldMidAVX(f, a, b *float32, blocks int)

// mdctFoldArch folds four pairs at a time. A windowed part whose length is
// not a multiple of four ends with a block that repeats some pairs.
func mdctFoldArch(f, in, w []float32, n int) bool {
	ov := len(w)
	nfold := ov / 4
	if !useAVX || nfold < 4 {
		return false
	}
	up, down := ov/2, n-1+ov/2
	for i := 0; i < nfold; i += 4 {
		i := min(i, nfold-4)
		mdctFoldHeadAVX(&f[2*i], &in[up+n+2*i], &in[down-2*i-7], &in[up+2*i], &in[down-n-2*i-7],
			&w[ov/2+2*i], &w[ov/2-1-2*i-7])
		j := n/2 - nfold + i
		mdctFoldTailAVX(&f[2*j], &in[up-n+2*j], &in[down-2*j-7], &in[up+2*j], &in[down+n-2*j-7],
			&w[2*i], &w[ov-1-2*i-7])
	}
	m := n/2 - 2*nfold
	blocks := m / 4
	if blocks > 0 {
		mdctFoldMidAVX(&f[2*nfold], &in[up+2*nfold], &in[down-2*nfold-7], blocks)
	}
	for i := nfold + 4*blocks; i < nfold+m; i++ {
		f[2*i], f[2*i+1] = in[down-2*i], in[up+2*i]
	}
	return true
}
