package celt

import (
	"fmt"
	"math"
	"os"

	"github.com/darui3018823/opus/internal/entcode"
	"github.com/darui3018823/opus/internal/kernels"
)

// This file is the decoder's half of libopus's quant_all_bands (celt/bands.c,
// encode == 0). quant_pvq.go has the encoder's.

// bandDecoder is the band_ctx of the decoder.
type bandDecoder struct {
	dec           *entcode.Decoder
	qs            *quantAllBandsScratch
	i             int // band
	intensity     int
	spread        int
	tfChange      int
	remainingBits int
	seed          uint32
	disableInv    bool
	// rot holds inverse rotations. joint makes decodeBand stop after the
	// partitions and leave them there.
	rot   rotationQueue
	joint bool
}

// decodeBand is quant_band: it decodes one channel of a band into X, scaled
// to the norm gain, and returns its collapse mask.
func decodeBand(ctx *bandDecoder, X []float32, b, B int, lowband []float32, lm int, out []float32, gain float32, scratch []float32, fill uint) uint {
	n := len(X)
	if n == 1 {
		X[0] = 1
		if ctx.remainingBits >= 1<<bitres {
			X[0] = float32(1 - 2*int32(ctx.dec.DecodeBits(1)))
			ctx.remainingBits -= 1 << bitres
		}
		if out != nil {
			out[0] = X[0]
		}
		return 1
	}

	if ctx.joint {
		if lowband != nil {
			lowband = lowband[:n]
		}
		return decodePartition(ctx, X, b, B, lowband, lm, gain, fill)
	}

	longBlocks := boolToInt(B == 1)
	nB := int(uint32(n) / uint32(B))
	tfChange := ctx.tfChange
	recombine := max(tfChange, 0)
	// tmp has the lowband while it is transformed, and then, if there are
	// blocks to interleave, X's.
	tmp := ctx.qs.reorder[:n]
	if lowband != nil {
		lowband = lowband[:n]
		if recombine != 0 || (nB&1 == 0 && tfChange < 0) {
			copy(tmp, lowband)
			lowband = tmp
		}
	}

	for k := 0; k < recombine; k++ {
		if lowband != nil {
			haar1(lowband, n>>k, 1<<k)
		}
		fill = uint(bitInterleave[fill&0xF] | bitInterleave[fill>>4&0xF]<<2)
	}
	B >>= recombine
	nB <<= recombine
	timeDivide := 0
	for ; nB&1 == 0 && tfChange < 0; tfChange++ {
		if lowband != nil {
			haar1(lowband, nB, B)
		}
		fill |= fill << B
		B <<= 1
		nB >>= 1
		timeDivide++
	}

	var cm uint
	if B > 1 {
		if lowband != nil {
			deinterleaveHadamard(scratch[:n], lowband, nB>>recombine, B<<recombine, longBlocks)
			lowband = scratch[:n]
		}
		cm = decodePartition(ctx, tmp, b, B, lowband, lm, gain, fill)
		ctx.rot.flush()
		interleaveHadamard(X, tmp, nB>>recombine, B<<recombine, longBlocks)
	} else {
		cm = decodePartition(ctx, X, b, B, lowband, lm, gain, fill)
		ctx.rot.flush()
	}

	for ; timeDivide > 0; timeDivide-- {
		B >>= 1
		nB <<= 1
		cm |= cm >> B
		haar1(X, nB, B)
	}
	for k := 0; k < recombine; k++ {
		cm = uint(bitDeinterleave[cm&0xF])
		haar1(X, n>>k, 1<<k)
	}
	B <<= recombine

	if out != nil {
		kernels.Scale(out, X, float32(math.Sqrt(float64(n))))
	}
	return cm & (1<<B - 1)
}

// decodeBandStereo is quant_band_stereo: it decodes a jointly coded band of
// both channels.
func decodeBandStereo(ctx *bandDecoder, X, Y []float32, b, B int, lowband []float32, lm int, out, scratch []float32, fill uint) uint {
	n := len(X)
	if n == 1 {
		cm := decodeBand(ctx, X, 0, B, nil, lm, out, 1, nil, fill)
		return cm | decodeBand(ctx, Y, 0, B, nil, lm, nil, 1, nil, fill)
	}
	origFill := fill

	// compute_theta
	dec := ctx.dec
	pulseCap := int(LogN400[ctx.i]) + lm*(1<<bitres)
	off := pulseCap>>1 - qThetaOffset
	if n == 2 {
		off = pulseCap>>1 - qThetaOffsetTwoPhase
	}
	qn := 1
	if ctx.i < ctx.intensity {
		qn = computeQn(n, b, off, pulseCap, true)
	}
	itheta, delta := 0, -16384
	mid, side := float32(32767./32768), float32(0)
	inv := false
	tell := dec.TellFrac()
	if qn != 1 {
		var step int
		if n > 2 {
			// The steps up to x0 are three times as likely as the others.
			const p0 = 3
			x0 := qn / 2
			ft := p0*(x0+1) + x0
			fs := int(dec.Decode(uint32(ft)))
			fl, fh := 0, 0
			if fs < (x0+1)*p0 {
				step = int(uint32(fs) / p0)
				fl, fh = p0*step, p0*(step+1)
			} else {
				step = x0 + 1 + (fs - (x0+1)*p0)
				fl, fh = fs, fs+1
			}
			dec.DecodeUpdate(uint32(fl), uint32(fh), uint32(ft))
		} else {
			step = int(dec.DecodeUint(uint32(qn + 1)))
		}
		split := &thetaSplits[int(thetaRow[uint(qn>>1)%uint(len(thetaRow))])+step]
		itheta = int(split.theta)
		if step == qn {
			delta = 16384
			mid, side = 0, mid
		} else if step != 0 {
			delta = fracMul16((n-1)<<7, int(split.log2Tan))
			mid = float32(split.imid) * (1. / 32768)
			side = float32(split.iside) * (1. / 32768)
		}
	} else if b > 2<<bitres && ctx.remainingBits > 2<<bitres {
		inv = dec.DecodeBitLogp(2) && !ctx.disableInv
	}
	qalloc := dec.TellFrac() - tell
	b -= qalloc
	ctx.remainingBits -= qalloc
	if qabDebug {
		qabTheta = append(qabTheta, [6]int{ctx.i, n, qn, itheta, qalloc, dec.TellFrac()})
	}
	switch itheta {
	case 0:
		fill &= 1<<B - 1
	case 16384:
		fill &= (1<<B - 1) << B
	}

	var cm uint
	if n == 2 {
		sbits := 0
		if itheta != 0 && itheta != 16384 {
			sbits = 1 << bitres
		}
		ctx.remainingBits -= sbits
		x2, y2 := X, Y
		if itheta > 8192 {
			x2, y2 = Y, X
		}
		signf := float32(1)
		if sbits != 0 {
			signf = float32(1 - 2*int32(dec.DecodeBits(1)))
		}
		cm = decodeBand(ctx, x2, b-sbits, B, lowband, lm, out, 1, scratch, origFill)
		y2[0] = -signf * x2[1]
		y2[1] = signf * x2[0]
		x0, x1 := float32(mid*X[0]), float32(mid*X[1])
		y0, y1 := float32(side*Y[0]), float32(side*Y[1])
		X[0], Y[0] = x0-y0, x0+y0
		X[1], Y[1] = x1-y1, x1+y1
	} else {
		mbits := min(max((b-delta)/2, 0), b)
		sbits := b - mbits
		rebalance := ctx.remainingBits
		// quant_band has nothing to reorder in a long block. Without it the
		// rotations of mid and side can go together.
		long := B == 1 && ctx.tfChange == 0
		ctx.joint = long
		if mbits >= sbits {
			cm = decodeBand(ctx, X, mbits, B, lowband, lm, out, 1, scratch, fill)
			rebalance = mbits - (rebalance - ctx.remainingBits)
			if rebalance > 3<<bitres && itheta != 0 {
				sbits += rebalance - (3 << bitres)
			}
			if itheta == 0 {
				// No side: Y gets neither bits nor a fold.
				clear(Y)
			} else {
				cm |= decodeBand(ctx, Y, sbits, B, nil, lm, nil, side, nil, fill>>B)
			}
		} else {
			cm = decodeBand(ctx, Y, sbits, B, nil, lm, nil, side, nil, fill>>B)
			rebalance = sbits - (rebalance - ctx.remainingBits)
			if rebalance > 3<<bitres && itheta != 16384 {
				mbits += rebalance - (3 << bitres)
			}
			cm |= decodeBand(ctx, X, mbits, B, lowband, lm, out, 1, scratch, fill)
		}
		ctx.joint = false
		if long {
			cm &= 1
			ctx.rot.flush()
			if out != nil {
				kernels.Scale(out, X, float32(math.Sqrt(float64(n))))
			}
		}
		if itheta == 0 {
			// stereo_merge with the energies xp = side = 0.
			g := float32(1 / float32(math.Sqrt(float64(mid*mid))))
			kernels.StereoMerge(X, Y, mid, g, g)
		} else {
			stereoMerge(X, Y, float64(mid), n)
		}
	}
	if inv {
		for j, y := range Y {
			Y[j] = -y
		}
	}
	return cm
}

// decodePulses decodes a vector of k pulses into iy (decode_pulses) and
// returns its energy.
func decodePulses(iy []int32, dec *entcode.Decoder, k int) int32 {
	n := len(iy)
	ft := pvqV(n, k)
	tb := 0
	db := uint32(0)
	if qabDebug {
		tb = dec.TellFrac()
		db = dec.GetDif()
	}
	idx := dec.DecodeUint(ft)
	if qabDebug {
		qabDP = append(qabDP, [8]uint64{uint64(n), uint64(k), uint64(ft), uint64(idx), uint64(db), uint64(dec.GetDif()), uint64(tb), uint64(dec.TellFrac())})
	}
	if n >= 2 && pvqURowsCover(n, k) {
		return cwrsiRows(iy, k, idx)
	}
	cwrsiWide(iy, n, k, idx)
	var yy int32
	for _, y := range iy {
		yy += y * y
	}
	return yy
}

// algUnquant is libopus alg_unquant: it decodes a vector of k pulses and
// writes the normalised, rotated spectrum to X. The rotation may still be in
// ctx.rot when it returns.
func algUnquant(ctx *bandDecoder, X []float32, k, b int, gain float32) uint {
	qs := ctx.qs
	n := len(X)
	iy := qs.iy[:n]
	yy := decodePulses(iy, ctx.dec, k)
	normaliseResidual(iy, X, yy, gain)
	if b > 1 {
		expRotation(X, n, -1, b, k, ctx.spread, &qs.rot)
		return extractCollapseMask(iy, n, b)
	}
	ctx.rot.add(X, k, ctx.spread, &qs.rot)
	return 1
}

// decodePartition is quant_partition: it splits X while it has more bits than
// one codebook can use, and decodes the parts.
func decodePartition(ctx *bandDecoder, X []float32, b, B int, lowband []float32, lm int, gain float32, fill uint) uint {
	i := ctx.i
	n := len(X)
	if b > int(splitBits[lm+1][i]) {
		B0 := B
		n >>= 1
		lm--
		if B == 1 {
			fill = fill&1 | fill<<1
		}
		B = (B + 1) >> 1

		// compute_theta for a mono split
		dec := ctx.dec
		pulseCap := int(LogN400[i]) + lm*(1<<bitres)
		qn := computeQn(n, b, pulseCap>>1-qThetaOffset, pulseCap, false)
		itheta, delta := 0, -16384
		mid, side := gain*(32767./32768), float32(0)
		if qn != 1 {
			tell := dec.TellFrac()
			var step int
			if B0 > 1 {
				step = int(dec.DecodeUint(uint32(qn + 1)))
			} else {
				half := qn >> 1
				ft := (half + 1) * (half + 1)
				fm := int(dec.Decode(uint32(ft)))
				var fl, fs int
				if fm < half*(half+1)>>1 {
					step = (isqrt32(uint32(8*fm+1)) - 1) >> 1
					fs = step + 1
					fl = step * (step + 1) >> 1
				} else {
					step = (2*(qn+1) - isqrt32(uint32(8*(ft-fm-1)+1))) >> 1
					fs = qn + 1 - step
					fl = ft - ((qn + 1 - step) * (qn + 2 - step) >> 1)
				}
				dec.DecodeUpdate(uint32(fl), uint32(fl+fs), uint32(ft))
			}
			qalloc := dec.TellFrac() - tell
			b -= qalloc
			ctx.remainingBits -= qalloc
			split := &thetaSplits[int(thetaRow[uint(qn>>1)%uint(len(thetaRow))])+step]
			itheta = int(split.theta)
			if step == qn {
				delta = 16384
				mid, side = 0, mid
			} else if step != 0 {
				delta = fracMul16((n-1)<<7, int(split.log2Tan))
				mid = gain * (float32(split.imid) * (1. / 32768))
				side = gain * (float32(split.iside) * (1. / 32768))
			}
		}
		if qabDebug {
			qabTheta = append(qabTheta, [6]int{i, n, qn, itheta, 0, dec.TellFrac()})
		}
		switch itheta {
		case 0:
			fill &= 1<<B - 1
		case 16384:
			fill &= (1<<B - 1) << B
		default:
			if B0 > 1 {
				if itheta > 8192 {
					delta -= delta >> uint(4-lm)
				} else {
					delta = min(0, delta+(n<<bitres>>uint(5-lm)))
				}
			}
		}
		mbits := min(max((b-delta)/2, 0), b)
		sbits := b - mbits

		X, Y := X[:n], X[n:]
		var lowband2 []float32
		if lowband != nil {
			lowband2 = lowband[n:]
		}
		rebalance := ctx.remainingBits
		if mbits >= sbits {
			cm := decodePartition(ctx, X, mbits, B, lowband, lm, mid, fill)
			rebalance = mbits - (rebalance - ctx.remainingBits)
			if rebalance > 3<<bitres && itheta != 0 {
				sbits += rebalance - (3 << bitres)
			}
			return cm | decodePartition(ctx, Y, sbits, B, lowband2, lm, side, fill>>B)<<(B0>>1)
		}
		cm := decodePartition(ctx, Y, sbits, B, lowband2, lm, side, fill>>B) << (B0 >> 1)
		rebalance = sbits - (rebalance - ctx.remainingBits)
		if rebalance > 3<<bitres && itheta != 16384 {
			mbits += rebalance - (3 << bitres)
		}
		return cm | decodePartition(ctx, X, mbits, B, lowband, lm, mid, fill)
	}
	q := celtBits2PulsesQ3(i, lm, b)
	currBits := celtPulses2BitsQ3(i, lm, q)
	ctx.remainingBits -= currBits
	for ctx.remainingBits < 0 && q > 0 {
		ctx.remainingBits += currBits
		q--
		currBits = celtPulses2BitsQ3(i, lm, q)
		ctx.remainingBits -= currBits
	}
	if q != 0 {
		return algUnquant(ctx, X, getPulses(q), B, gain)
	}
	cm, seed := foldBand(X, B, lowband, gain, fill, ctx.seed)
	ctx.seed = seed
	return cm
}

// QuantAllBands decodes the band shapes of a frame (quant_all_bands).
// X (and Y for stereo) hold the interleaved normalised MDCT coefficients,
// length M*eBands[numBands] per channel. pulses[] are the per-band Q3 PVQ
// budgets from computeAllocation; balance is its returned leftover.
// Returns the updated fold seed (the range value to store as st->rng).
func QuantAllBands(dec *entcode.Decoder, start, end int, X, Y []float32,
	collapseMasks []byte, pulses []int, shortBlocks bool, spread int,
	dualStereo bool, intensity int, tfRes []int, totalBitsQ3, balance, lm, codedBands int,
	seed uint32, disableInv bool) uint32 {
	return decodeAllBands(dec, start, end, X, Y, collapseMasks, pulses, shortBlocks, spread,
		dualStereo, intensity, tfRes, totalBitsQ3, balance, lm, codedBands, seed, disableInv,
		new(quantAllBandsScratch))
}

// decodeAllBands is QuantAllBands with the caller's scratch storage.
func decodeAllBands(dec *entcode.Decoder, start, end int, X, Y []float32,
	collapseMasks []byte, pulses []int, shortBlocks bool, spread int,
	dualStereo bool, intensity int, tfRes []int, totalBitsQ3, balance, lm, codedBands int,
	seed uint32, disableInv bool, qs *quantAllBandsScratch) uint32 {
	const nbEBands = NumBands48000
	M := 1 << uint(lm)
	C := 1
	if Y != nil {
		C = 2
	}
	B := 1
	if shortBlocks {
		B = M
	}
	normOffset := M * int(EBands48000[start])
	normLen := max(M*int(EBands48000[nbEBands-1])-normOffset, 0)
	// Not cleared: a band only folds from bins that earlier bands of the
	// frame, or specialHybridFolding, have written.
	qs.norm = growFloat32(qs.norm, C*normLen)
	qs.scratch = growFloat32(qs.scratch, M*int(EBands48000[nbEBands]))
	norm, scratch := qs.norm, qs.scratch

	ctx := &bandDecoder{
		dec:        dec,
		qs:         qs,
		intensity:  intensity,
		spread:     spread,
		seed:       seed,
		disableInv: disableInv,
	}

	lowbandOffset := 0
	updateLowband := true
	for i := start; i < end; i++ {
		ctx.i = i
		last := i == end-1
		bandStart, bandEnd := M*int(EBands48000[i]), M*int(EBands48000[i+1])
		N := bandEnd - bandStart
		Xband := X[bandStart:bandEnd]
		tell := dec.TellFrac()
		if i != start {
			balance -= tell
		}
		remainingBits := totalBitsQ3 - tell - 1
		ctx.remainingBits = remainingBits
		b := 0
		if i < codedBands {
			currBalance := int(int32(balance) / int32(min(3, codedBands-i)))
			b = max(min(pulses[i]+currBalance, remainingBits+1, 16383), 0)
		}

		if (bandStart-N >= normOffset || i == start+1) && (updateLowband || lowbandOffset == 0) {
			lowbandOffset = i
		}
		if i == start+1 {
			specialHybridFolding(norm, normSecond(norm, normLen), start, M, dualStereo, normOffset)
		}
		ctx.tfChange = tfRes[i]

		effectiveLowband := -1
		xcm := uint(1)<<B - 1
		ycm := xcm
		if lowbandOffset != 0 && (spread != spreadAggressive || B > 1 || ctx.tfChange < 0) {
			effectiveLowband = max(M*int(EBands48000[lowbandOffset])-normOffset-N, 0)
			foldStart := lowbandOffset - 1
			for M*int(EBands48000[foldStart]) > effectiveLowband+normOffset {
				foldStart--
			}
			foldEnd := lowbandOffset
			for foldEnd < i && M*int(EBands48000[foldEnd]) < effectiveLowband+normOffset+N {
				foldEnd++
			}
			xcm, ycm = 0, 0
			for f := foldStart; f < foldEnd; f++ {
				xcm |= uint(collapseMasks[f*C])
				ycm |= uint(collapseMasks[f*C+C-1])
			}
		}

		if dualStereo && i == intensity {
			dualStereo = false
			for j := range norm[:bandStart-normOffset] {
				norm[j] = float32(0.5) * float32(norm[j]+norm[normLen+j])
			}
		}

		var lowband, out []float32
		if effectiveLowband != -1 {
			lowband = norm[effectiveLowband:]
		}
		if !last {
			out = norm[bandStart-normOffset:]
		}
		switch {
		case dualStereo:
			var lowbandY, outY []float32
			if effectiveLowband != -1 {
				lowbandY = norm[normLen+effectiveLowband:]
			}
			if !last {
				outY = norm[normLen+bandStart-normOffset:]
			}
			xcm = decodeBand(ctx, Xband, b/2, B, lowband, lm, out, 1, scratch, xcm)
			ycm = decodeBand(ctx, Y[bandStart:bandEnd], b/2, B, lowbandY, lm, outY, 1, scratch, ycm)
		case Y != nil:
			xcm = decodeBandStereo(ctx, Xband, Y[bandStart:bandEnd], b, B, lowband, lm, out, scratch, xcm|ycm)
			ycm = xcm
		default:
			xcm = decodeBand(ctx, Xband, b, B, lowband, lm, out, 1, scratch, xcm|ycm)
			ycm = xcm
		}
		collapseMasks[i*C] = byte(xcm)
		collapseMasks[i*C+C-1] = byte(ycm)
		if qabRangeTrace {
			fmt.Fprintf(os.Stderr, "[QAB DEC] band=%d N=%d b=%d tellf=%d rng=%08x xcm=%d\n",
				i, N, b, dec.TellFrac(), dec.GetRng(), xcm)
		}
		if qabDebug {
			qabLog = append(qabLog, qabBandTrace{i: i, N: N, b: b, tellf: dec.TellFrac(), rng: dec.GetRng(), xcm: xcm})
			fmt.Fprintf(os.Stderr, "[XB] band=%d N=%d", i, N)
			for j, x := range Xband {
				fmt.Fprintf(os.Stderr, " X[%d]=%.9g", j, x)
			}
			fmt.Fprintln(os.Stderr)
		}
		balance += pulses[i] + tell
		updateLowband = b > N<<bitres
	}
	return ctx.seed
}
