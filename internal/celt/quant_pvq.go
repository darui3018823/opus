package celt

import (
	"fmt"
	"math"
	"math/bits"
	"os"

	"github.com/darui3018823/opus/internal/entcode"
	"github.com/darui3018823/opus/internal/kernels"
)

// This file is a faithful Go port of the encoder's half of libopus's CELT band
// quantization (celt/bands.c quant_all_bands / quant_band / quant_partition /
// compute_theta with encode == 1), float build, and of the helpers it shares
// with the decoder's half in dequant.go.
//
// Q15 fixed-point scaling collapses to plain float multiply in the float build,
// so MULT16_16*/PSHR32/EXTRACT16 etc. become direct arithmetic.

const (
	bitres               = 3 // libopus BITRES (1<<bitres == 8)
	spreadNone           = 0
	spreadAggressive     = 3
	qThetaOffset         = 4
	qThetaOffsetTwoPhase = 16
)

// qabDebug enables per-band trace capture in QuantAllBands (test diagnostics).
var qabDebug = false

// qabRangeTrace prints per-band tellFrac/rng for both encode and decode so the
// exact symbol where the two desync can be located.
var qabRangeTrace = os.Getenv("OPUS_QAB_TRACE") != ""

type qabBandTrace struct {
	i, N, b, tellf int
	rng            uint32
	xcm            uint
}

var qabLog []qabBandTrace

// qabDP records decodePulses (n,k,V,idx,difBefore,difAfter,tellBefore,tellAfter) calls when qabDebug is set.
var qabDP [][8]uint64

var qabTheta [][6]int

// celtLCGRand matches libopus celt_lcg_rand (celt.c).
func celtLCGRand(seed uint32) uint32 { return 1664525*seed + 1013904223 }

// fracMul16 matches FRAC_MUL16(a,b) = (16384 + a*b) >> 15 with int16 operands.
func fracMul16(a, b int) int {
	return (16384 + int(int16(a))*int(int16(b))) >> 15
}

// bitexactCos matches libopus bitexact_cos (entcode.c / bands.c).
func bitexactCos(x int16) int {
	tmp := (4096 + int(x)*int(x)) >> 13
	x2 := tmp
	x2 = (32767 - x2) + fracMul16(x2, -7651+fracMul16(x2, 8277+fracMul16(-626, x2)))
	return 1 + x2
}

// bitexactLog2Tan matches libopus bitexact_log2tan (bands.c).
func bitexactLog2Tan(isin, icos int) int {
	lc := entcode.ILog(uint32(icos))
	ls := entcode.ILog(uint32(isin))
	icos <<= uint(15 - lc)
	isin <<= uint(15 - ls)
	return (ls-lc)*(1<<11) +
		fracMul16(isin, fracMul16(isin, -2597)+7932) -
		fracMul16(icos, fracMul16(icos, -2597)+7932)
}

// isqrt32 is libopus isqrt32 (mathops.c), the integer square root. A
// float64 holds every uint32, and sqrt is correctly rounded: the root of a
// value that is not a square is at least 2^-18 below the next integer, far
// more than the rounding, so truncation gives the floor.
func isqrt32(val uint32) int {
	return int(math.Sqrt(float64(val)))
}

// celtCosNorm matches the float build's celt_cos_norm macro. The argument and
// result are celt_norm/opus_val16 float values even though cos itself operates
// in double precision in C.
func celtCosNorm(x float32) float32 {
	return float32(math.Cos((0.5 * math.Pi) * float64(x)))
}

func mulFloat32(a, b float64) float64 {
	return float64(float32(a) * float32(b))
}

// getPulses matches libopus get_pulses (rate.h).
func getPulses(i int) int {
	if i < 8 {
		return i
	}
	return (8 + (i & 7)) << uint((i>>3)-1)
}

// cacheSlice returns the pulse-cost cache row for (lm, band), or nil.
func cacheSlice(lm, band int) []uint8 {
	idx := (lm+1)*NumBands48000 + band
	if idx < 0 || idx >= len(CacheIndex50) {
		return nil
	}
	start := int(CacheIndex50[idx])
	if start < 0 || start >= len(CacheBits50) {
		return nil
	}
	return CacheBits50[start:]
}

// ---- vq.c (float) ----

// invSqrtTable[yy] is 1/sqrt(yy) in float32 arithmetic, for the energies of
// most pulse vectors.
var invSqrtTable = func() (t [1024]float32) {
	for yy := 1; yy < len(t); yy++ {
		t[yy] = 1 / float32(math.Sqrt(float64(yy)))
	}
	return
}()

// normaliseResidual writes the pulse vector iy, whose energy is ryy > 0, to X
// with norm gain.
func normaliseResidual(iy []int32, X []float32, ryy int32, gain float32) {
	var g float32
	if uint(ryy) < uint(len(invSqrtTable)) {
		g = invSqrtTable[ryy]
	} else {
		g = 1 / float32(math.Sqrt(float64(float32(ryy))))
	}
	kernels.ScaleInt32(X, iy, g*gain)
}

// expRotation1 is libopus exp_rotation1 for stride > 1: a forward and a
// backward pass of the plane rotation (c, s) over elements stride apart.
func expRotation1(X []float32, stride int, c, s float32) {
	if len(X) <= stride {
		return
	}
	lo := X[:len(X)-stride]
	hi := X[stride:][:len(lo)]
	for i, x1 := range lo {
		x2 := hi[i]
		hi[i] = float32(c*x2) + float32(s*x1)
		lo[i] = float32(c*x1) - float32(s*x2)
	}
	for i := len(lo) - stride - 1; i >= 0; i-- {
		x1, x2 := lo[i], hi[i]
		hi[i] = float32(c*x2) + float32(s*x1)
		lo[i] = float32(c*x1) - float32(s*x2)
	}
}

// expRotationAdjacent is expRotation1 for stride 1. Every rotation feeds the
// next one, so the shared element stays in a register instead of going
// through memory.
func expRotationAdjacent(X []float32, c, s float32) {
	n := len(X)
	if n < 2 {
		return
	}
	x1 := X[0]
	for i := 1; i < len(X); i++ {
		x2 := X[i]
		X[i-1] = float32(c*x1) - float32(s*x2)
		x1 = float32(c*x2) + float32(s*x1)
	}
	X[n-1] = x1
	x2 := X[n-2]
	for i := n - 2; i > 0; i-- {
		x1 := X[i-1]
		X[i] = float32(c*x2) + float32(s*x1)
		x2 = float32(c*x1) - float32(s*x2)
	}
	X[0] = x2
}

// expRotationAdjacent2 is expRotationAdjacent on two vectors of the same
// length. Their rotations are independent, so running both side by side
// takes little longer than one.
func expRotationAdjacent2(X, Y []float32, cx, sx, cy, sy float32) {
	n := len(X)
	if n < 2 {
		return
	}
	Y = Y[:n]
	x1, y1 := X[0], Y[0]
	for i := 1; i < len(X); i++ {
		x2, y2 := X[i], Y[i]
		X[i-1] = float32(cx*x1) - float32(sx*x2)
		Y[i-1] = float32(cy*y1) - float32(sy*y2)
		x1 = float32(cx*x2) + float32(sx*x1)
		y1 = float32(cy*y2) + float32(sy*y1)
	}
	X[n-1], Y[n-1] = x1, y1
	x2, y2 := X[n-2], Y[n-2]
	for i := n - 2; i > 0; i-- {
		x1, y1 := X[i-1], Y[i-1]
		X[i] = float32(cx*x2) + float32(sx*x1)
		Y[i] = float32(cy*y2) + float32(sy*y1)
		x2 = float32(cx*x1) - float32(sx*x2)
		y2 = float32(cy*y1) - float32(sy*y2)
	}
	X[0], Y[0] = x2, y2
}

// rotationParams is what expRotation derives from the vector's length,
// stride, pulse count and spread: the rotation (c, s) and the second pass's
// stride (0 for none).
type rotationParams struct {
	key     uint32 // rotationKey, 0 for an empty slot
	c, s    float32
	stride2 int32
}

// rotationCache is a direct-mapped cache of rotationParams. A stream keeps
// using the same few band sizes and pulse counts, and a lookup is far
// cheaper than the two cosines.
type rotationCache [128]rotationParams

// lookup returns the parameters for a vector of the given length and stride
// whose spread factor times pulse count is fk.
func (rc *rotationCache) lookup(length, stride, fk int) *rotationParams {
	key := uint32(length)<<20 | uint32(stride)<<14 | uint32(fk)
	e := &rc[key*0x9E3779B1>>25]
	if e.key != key {
		*e = newRotationParams(length, stride, fk)
		e.key = key
	}
	return e
}

func newRotationParams(length, stride, fk int) rotationParams {
	gain := float32(length) / float32(length+fk)
	theta := float32(float32(float32(0.5)*gain) * gain)
	stride2 := 0
	if length >= 8*stride {
		stride2 = 1
		for (stride2*stride2+stride2)*stride+(stride>>2) < length {
			stride2++
		}
	}
	return rotationParams{
		c:       celtCosNorm(theta),
		s:       celtCosNorm(float32(1.0) - theta), // sin(theta*pi/2)
		stride2: int32(stride2),
	}
}

// expRotation is libopus exp_rotation. rc holds the parameters of earlier
// calls.
func expRotation(X []float32, length, dir, stride, k, spread int, rc *rotationCache) {
	if 2*k >= length || spread == spreadNone {
		return
	}
	spreadFactor := [3]int{15, 10, 5}
	p := rc.lookup(length, stride, spreadFactor[spread-1]*k)
	c, s, stride2 := p.c, p.s, int(p.stride2)
	ln := int(uint32(length) / uint32(stride))
	if dir < 0 {
		if stride2 != 0 {
			for i := 0; i < stride; i++ {
				expRotation1(X[i*ln:(i+1)*ln], stride2, s, c)
			}
		}
	} else {
		s = -s
	}
	i := 0
	for ; i+2 <= stride; i += 2 {
		expRotationAdjacent2(X[i*ln:(i+1)*ln], X[(i+1)*ln:(i+2)*ln], c, s, c, s)
	}
	if i < stride {
		expRotationAdjacent(X[i*ln:(i+1)*ln], c, s)
	}
	if dir >= 0 && stride2 != 0 {
		for i := 0; i < stride; i++ {
			expRotation1(X[i*ln:(i+1)*ln], stride2, -s, -c)
		}
	}
}

func extractCollapseMask(iy []int32, n, b int) uint {
	if b <= 1 {
		return 1
	}
	n0 := int(uint32(n) / uint32(b))
	var mask uint
	for i := 0; i < b; i++ {
		var tmp int32
		for j := 0; j < n0; j++ {
			tmp |= iy[i*n0+j]
		}
		if tmp != 0 {
			mask |= 1 << uint(i)
		}
	}
	return mask
}

// rotationQueue holds inverse rotations of whole vectors until another one of
// the same length arrives, to do both side by side: in one alone every
// operation waits for the one before. The vectors must not be read before
// flush.
type rotationQueue struct {
	x [4][]float32
	c [4]float32
	s [4]float32
	n int
}

// add is expRotation(X, len(X), -1, 1, k, spread, rc), done by the next flush
// at the latest.
func (q *rotationQueue) add(X []float32, k, spread int, rc *rotationCache) {
	if 2*k >= len(X) || spread == spreadNone {
		return
	}
	spreadFactor := [3]int{15, 10, 5}
	p := rc.lookup(len(X), 1, spreadFactor[spread-1]*k)
	c, s := p.c, p.s
	if p.stride2 != 0 {
		expRotation1(X, int(p.stride2), s, c)
	}
	for i := range q.x[:q.n] {
		if Y := q.x[i]; len(Y) == len(X) {
			expRotationAdjacent2(X, Y, c, s, q.c[i], q.s[i])
			q.n--
			q.x[i], q.c[i], q.s[i] = q.x[q.n], q.c[q.n], q.s[q.n]
			return
		}
	}
	if q.n == len(q.x) {
		expRotationAdjacent(X, c, s)
		return
	}
	q.x[q.n], q.c[q.n], q.s[q.n] = X, c, s
	q.n++
}

func (q *rotationQueue) flush() {
	for i, X := range q.x[:q.n] {
		expRotationAdjacent(X, q.c[i], q.s[i])
	}
	q.n = 0
}

func renormaliseVector(X []float32, n int, gain float64) {
	X = X[:n]
	// E = EPSILON + celt_inner_prod_norm(X, X, N): the sum starts at zero
	// and EPSILON is added last.
	var e float32
	for _, x := range X {
		e += float32(x * x)
	}
	e = float32(1e-15) + e
	g := (float32(1.0) / float32(math.Sqrt(float64(e)))) * float32(gain)
	kernels.Scale(X, X, g)
}

// haar1 matches libopus haar1 (bands.c), float build.
func haar1(X []float32, n0, stride int) {
	X = X[:n0*stride]
	kernels.Haar(X, X, stride)
}

var orderyTable = []int{
	1, 0,
	3, 0, 2, 1,
	7, 0, 4, 3, 6, 1, 5, 2,
	15, 0, 8, 7, 12, 3, 11, 4, 14, 1, 9, 6, 13, 2, 10, 5,
}

// blockOrder holds, for a band of n0 coefficients in each of stride blocks,
// where deinterleave_hadamard and interleave_hadamard take each element from.
type blockOrder struct {
	split, merge []uint8
}

// blockOrders has the orders of all bands of the 48 kHz mode, by log2 of the
// stride minus 1, whether the blocks are in Hadamard order, and n0.
var blockOrders = func() (t [4][2][maxPVQN/2 + 1]blockOrder) {
	for lm := range 4 {
		for band := range NumBands48000 {
			n := int(EBands48000[band+1]-EBands48000[band]) << lm
			for l := range t {
				stride := 2 << l
				if n%stride != 0 {
					continue
				}
				for hadamard := range 2 {
					t[l][hadamard][n/stride] = newBlockOrder(n/stride, stride, hadamard)
				}
			}
		}
	}
	return
}()

func newBlockOrder(n0, stride, hadamard int) blockOrder {
	o := blockOrder{split: make([]uint8, n0*stride), merge: make([]uint8, n0*stride)}
	for i := range stride {
		block := i
		if hadamard != 0 {
			block = orderyTable[stride-2+i]
		}
		for j := range n0 {
			o.split[block*n0+j] = uint8(j*stride + i)
			o.merge[j*stride+i] = uint8(block*n0 + j)
		}
	}
	return o
}

func getBlockOrder(n0, stride, hadamard int) *blockOrder {
	return &blockOrders[bits.Len(uint(stride))-2][hadamard][n0]
}

// deinterleaveHadamard is libopus deinterleave_hadamard from src to dst,
// which must not overlap: it sorts the coefficients by block.
func deinterleaveHadamard(dst, src []float32, n0, stride, hadamard int) {
	if hadamard == 0 {
		n := n0 * stride
		kernels.Deinterleave(dst[:n], src[:n], stride)
		return
	}
	reorder(dst, src, getBlockOrder(n0, stride, hadamard).split)
}

// interleaveHadamard is libopus interleave_hadamard, the inverse of
// deinterleaveHadamard.
func interleaveHadamard(dst, src []float32, n0, stride, hadamard int) {
	if hadamard == 0 {
		n := n0 * stride
		kernels.Interleave(dst[:n], src[:n], stride)
		return
	}
	reorder(dst, src, getBlockOrder(n0, stride, hadamard).merge)
}

func reorder(dst, src []float32, order []uint8) {
	dst = dst[:len(order)]
	src = src[:len(order)]
	for i, from := range order {
		dst[i] = src[from]
	}
}

// ---- band context ----

type bandCtx struct {
	m          *Mode
	i          int
	intensity  int
	spread     int
	tfChange   int
	enc        *entcode.Encoder
	nbEBands   int       // for second-channel bandE indexing
	bandE      []float64 // band energies (channel-major)
	thetaRound int
	// thetaRounded reports that thetaRound chose a stereo angle, i.e. that
	// the other rounding would code the band differently.
	thetaRounded bool
	// resynth makes the encoder reconstruct the coded spectrum as well. Only
	// the theta RDO looks at it.
	resynth       bool
	remainingBits int
	seed          uint32
	disableInv    bool
	avoidSplit    bool
	qs            *quantAllBandsScratch
	// memo is set during the two passes of the theta RDO, and node is then
	// the position of the current partition: 1 for the band, 2 and 3 for its
	// mid and side, 2n and 2n+1 for the halves of n.
	memo *thetaMemo
	node int
	// rot holds inverse rotations of the resynthesis. joint makes quantBand
	// stop after the partitions and leave them there.
	rot   rotationQueue
	joint bool
}

// thetaMemo keeps what the first pass of the theta RDO has derived from the
// signal, for the second pass. Both start from the same band and split it at
// the same places, so a partition that both reach has the same contents, and
// only the bits it gets differ.
type thetaMemo struct {
	angles uint64 // the nodes with an entry in angle
	leaves uint64 // the nodes with an entry in leaf
	angle  [64]int32
	leaf   [64]thetaLeaf
	// pulses holds the leaves' pulse vectors, used of them so far.
	pulses [2 * maxPVQN]int32
	used   int
}

// thetaLeaf is a partition's pulse vector with k pulses, its position in
// thetaMemo.pulses, its energy and its codebook index.
type thetaLeaf struct {
	k, at, yy int32
	index     uint32
}

// The coefficients of celt_atan_norm.
const (
	atanA03 = float32(-3.3331659436225891113281250000e-01)
	atanA05 = float32(1.99627041816711425781250000000e-01)
	atanA07 = float32(-1.3976582884788513183593750000e-01)
	atanA09 = float32(9.79423448443412780761718750000e-02)
	atanA11 = float32(-5.7773590087890625000000000000e-02)
	atanA13 = float32(2.30401363223791122436523437500e-02)
	atanA15 = float32(-4.3554059229791164398193359375e-03)
)

// celtAtanNorm is libopus celt_atan_norm (float build): a Remez
// approximation of 2/pi*atan(x) for x in [0, 1], evaluated in float32.
func celtAtanNorm(x float32) float32 {
	xSq := x * x
	p := atanA13 + float32(xSq*atanA15)
	p = atanA11 + float32(xSq*p)
	p = atanA09 + float32(xSq*p)
	p = atanA07 + float32(xSq*p)
	p = atanA05 + float32(xSq*p)
	p = atanA03 + float32(xSq*p)
	return float32(float32(0.636619772367581) * (x + float32(x*xSq*p)))
}

// celtAtan2pNorm is libopus celt_atan2p_norm (float build): atan2(y, x)
// normalised to [0, 1] for non-negative arguments.
func celtAtan2pNorm(y, x float32) float32 {
	if float32(x*x)+float32(y*y) < 1e-18 {
		return 0
	}
	if y < x {
		return celtAtanNorm(float32(y / x))
	}
	return 1 - celtAtanNorm(float32(x/y))
}

// stereoIthetaF is the float32 port of libopus stereo_itheta (vq.c),
// returning the pre-quantization angle in [0,16384] (stereo_itheta's Q30
// value shifted down by 16). For a mono split (stereo=false) X and Y are
// the two halves; for a stereo band they are the L/R channels.
func stereoIthetaF(X, Y []float32, stereo bool, n int) int {
	X, Y = X[:n], Y[:n]
	q30, ok := estimateItheta(X, Y, stereo)
	if tolerance := ithetaTolerance(n); ok && (q30-tolerance)>>16 == (q30+tolerance)>>16 {
		return int(q30 >> 16)
	}
	return int(exactItheta(X, Y, stereo) >> 16)
}

// ithetaTolerance is more than estimateItheta and exactItheta differ by.
//
// The sums have positive terms, so the orders of addition change one by less
// than n*2^-23 of itself, and the angle by less than 2^30/(2*pi) of the
// change in the logarithm of the energies' ratio: 41*n. The roundings of the
// other operations make a few 2^-24 of the range each, 64 in Q30.
func ithetaTolerance(n int) int32 { return int32(41*n + 1536) }

// estimateItheta is exactItheta with the additions, and the operations
// after them, in an order that needs less waiting. ok is false for energies
// near celtAtan2pNorm's threshold and for those that are not finite.
func estimateItheta(X, Y []float32, stereo bool) (q30 int32, ok bool) {
	Emid, Eside := kernels.EnergyEstimates(X, Y, stereo)
	lo, hi := min(Emid, Eside), max(Emid, Eside)
	if !(hi > 1e-12 && hi < 1e30) {
		return 0, false
	}
	xSq := lo / hi
	x := float32(math.Sqrt(float64(xSq)))
	x4 := xSq * xSq
	p := (atanA03 + float32(xSq*atanA05)) + float32(x4*(atanA07+float32(xSq*atanA09))) +
		float32(float32(x4*x4)*((atanA11+float32(xSq*atanA13))+float32(x4*atanA15)))
	q30 = int32(float32(float32((1<<30)*0.636619772367581)*x) * (1 + float32(xSq*p)))
	if Eside >= Emid {
		q30 = 1<<30 - q30
	}
	return q30, true
}

// exactItheta is stereo_itheta's Q30 angle.
func exactItheta(X, Y []float32, stereo bool) int32 {
	var Emid, Eside float32
	Y = Y[:len(X)]
	if stereo {
		for i, x := range X {
			y := Y[i]
			m := float32(x + y)
			s := float32(x - y)
			Emid += float32(m * m)
			Eside += float32(s * s)
		}
	} else {
		// Side by side: every addition of a sum waits for the one before.
		for i, x := range X {
			y := Y[i]
			Emid += float32(x * x)
			Eside += float32(y * y)
		}
	}
	mid := float32(math.Sqrt(float64(Emid)))
	side := float32(math.Sqrt(float64(Eside)))
	return int32(math.Floor(float64(float32(0.5) + float32(float32(65536.0*16384)*celtAtan2pNorm(side, mid)))))
}

// intensityStereo collapses Y into X using the band's stereo energy ratio
// (libopus bands.c intensity_stereo, float build).
func intensityStereo(ctx *bandCtx, X, Y []float32, n int) {
	left := float32(ctx.bandE[ctx.i])
	right := float32(ctx.bandE[ctx.nbEBands+ctx.i])
	norm := float32(1e-15) + float32(math.Sqrt(float64(float32(float32(1e-15)+float32(left*left))+float32(right*right))))
	a1 := left / norm
	a2 := right / norm
	for j := 0; j < n; j++ {
		l := float32(X[j])
		r := float32(Y[j])
		X[j] = float32(float32(a1*l) + float32(a2*r))
	}
}

// stereoSplit rotates (X,Y) into the orthonormal mid/side basis
// (libopus bands.c stereo_split, float build).
func stereoSplit(X, Y []float32, n int) {
	const c = float32(0.70710678)
	for j := 0; j < n; j++ {
		l := float32(c * float32(X[j]))
		r := float32(c * float32(Y[j]))
		X[j] = float32(l + r)
		Y[j] = float32(r - l)
	}
}

// thetaSplit is what a coded angle step means for a band split: the angle
// (16384 is pi/2), its cosine and sine, and log2 of its tangent in Q11.
type thetaSplit struct {
	theta, imid, iside, log2Tan int16
}

// thetaSplits holds the steps 0..qn of every resolution qn that computeQn
// returns, from thetaRow[qn/2] on.
var thetaRow, thetaSplits = func() (row [129]uint16, splits []thetaSplit) {
	for qb := 1 << bitres >> 1; qb <= 8<<bitres; qb++ {
		qn := thetaSteps(qb)
		if row[qn/2] != 0 || qn == thetaSteps(1<<bitres>>1) && len(splits) > 0 {
			continue
		}
		row[qn/2] = uint16(len(splits))
		for i := 0; i <= qn; i++ {
			theta := i * 16384 / qn
			t := thetaSplit{theta: int16(theta)}
			if i > 0 && i < qn {
				imid, iside := bitexactCos(int16(theta)), bitexactCos(int16(16384-theta))
				t.imid, t.iside = int16(imid), int16(iside)
				t.log2Tan = int16(bitexactLog2Tan(iside, imid))
			}
			splits = append(splits, t)
		}
	}
	return
}()

type splitResult struct {
	inv, imid, iside, delta, itheta, qalloc int
}

// computeTheta is libopus compute_theta (bands.c): it derives the split angle
// of (X,Y) from their energies, codes it and takes its cost off *b.
func computeTheta(ctx *bandCtx, X, Y []float32, n int, b *int, B, B0, lm int, stereo bool, fill *int) splitResult {
	i := ctx.i
	pulseCap := int(LogN400[i]) + lm*(1<<bitres)
	off := pulseCap >> 1
	if stereo && n == 2 {
		off -= qThetaOffsetTwoPhase
	} else {
		off -= qThetaOffset
	}
	qn := computeQn(n, *b, off, pulseCap, stereo)
	if stereo && i >= ctx.intensity {
		qn = 1
	}

	// Pick the raw angle (0..16384) from the signal energies.
	var ithetaRaw int
	if m := ctx.memo; m == nil {
		ithetaRaw = stereoIthetaF(X, Y, stereo, n)
	} else if node := uint(ctx.node) % 64; m.angles>>node&1 != 0 {
		ithetaRaw = int(m.angle[node])
	} else {
		ithetaRaw = stereoIthetaF(X, Y, stereo, n)
		if ctx.thetaRound < 0 {
			m.angle[node] = int32(ithetaRaw)
			m.angles |= 1 << node
		}
	}

	tell := ctx.enc.TellFrac()
	var split *thetaSplit
	itheta := 0
	inv := 0
	if qn != 1 {
		if !stereo || ctx.thetaRound == 0 {
			itheta = (ithetaRaw*qn + 8192) >> 14
			if !stereo && ctx.avoidSplit && itheta > 0 && itheta < qn {
				unquantized := itheta * 16384 / qn
				imid := bitexactCos(int16(unquantized))
				iside := bitexactCos(int16(16384 - unquantized))
				delta := fracMul16((n-1)<<7, bitexactLog2Tan(iside, imid))
				if delta > *b {
					itheta = qn
				} else if delta < -*b {
					itheta = 0
				}
			}
		} else {
			ctx.thetaRounded = true
			bias := -32767 / qn
			if ithetaRaw > 8192 {
				bias = 32767 / qn
			}
			down := (ithetaRaw*qn + bias) >> 14
			if down < 0 {
				down = 0
			}
			if down > qn-1 {
				down = qn - 1
			}
			if ctx.thetaRound < 0 {
				itheta = down
			} else {
				itheta = down + 1
			}
		}

		if stereo && n > 2 {
			p0 := 3
			x0 := qn / 2
			ft := p0*(x0+1) + x0
			x := itheta
			var fl, fh int
			if x <= x0 {
				fl, fh = p0*x, p0*(x+1)
			} else {
				fl, fh = (x-1-x0)+(x0+1)*p0, (x-x0)+(x0+1)*p0
			}
			ctx.enc.Encode(uint32(fl), uint32(fh), uint32(ft))
		} else if B0 > 1 || stereo {
			ctx.enc.EncodeUint(uint32(itheta), uint32(qn+1))
		} else {
			ft := ((qn >> 1) + 1) * ((qn >> 1) + 1)
			var fl, fs int
			if itheta <= qn>>1 {
				fs = itheta + 1
				fl = itheta * (itheta + 1) >> 1
			} else {
				fs = qn + 1 - itheta
				fl = ft - ((qn + 1 - itheta) * (qn + 2 - itheta) >> 1)
			}
			ctx.enc.Encode(uint32(fl), uint32(fl+fs), uint32(ft))
		}
		split = &thetaSplits[int(thetaRow[uint(qn>>1)%uint(len(thetaRow))])+itheta]
		itheta = int(split.theta)
		if stereo {
			if itheta == 0 {
				// The other rounding is not zero and codes another mid.
				ctx.memo = nil
				intensityStereo(ctx, X, Y, n)
			} else {
				stereoSplit(X, Y, n)
			}
		}
	} else if stereo {
		inv = boolToInt(ithetaRaw > 8192 && !ctx.disableInv)
		if inv != 0 {
			for j := 0; j < n; j++ {
				Y[j] = -Y[j]
			}
		}
		intensityStereo(ctx, X, Y, n)
		if *b > 2<<bitres && ctx.remainingBits > 2<<bitres {
			ctx.enc.EncodeBitLogp(inv != 0, 2)
		} else {
			inv = 0
		}
	}
	qalloc := ctx.enc.TellFrac() - tell
	*b -= qalloc

	var imid, iside, delta int
	switch {
	case itheta == 0:
		imid, iside = 32767, 0
		*fill &= (1 << uint(B)) - 1
		delta = -16384
	case itheta == 16384:
		imid, iside = 0, 32767
		*fill &= ((1 << uint(B)) - 1) << uint(B)
		delta = 16384
	default:
		imid, iside = int(split.imid), int(split.iside)
		delta = fracMul16((n-1)<<7, int(split.log2Tan))
	}
	return splitResult{inv: inv, imid: imid, iside: iside, delta: delta, itheta: itheta, qalloc: qalloc}
}

func computeQn(n, b, offset, pulseCap int, stereo bool) int {
	n2 := 2*n - 1
	if stereo && n == 2 {
		n2--
	}
	qb := int(int32(b+n2*offset) / int32(n2))
	if v := b - pulseCap - (4 << bitres); v < qb {
		qb = v
	}
	if (8 << bitres) < qb {
		qb = 8 << bitres
	}
	var qn int
	if qb < (1 << bitres >> 1) {
		qn = 1
	} else {
		qn = thetaSteps(qb)
	}
	return qn
}

func thetaSteps(qb int) int {
	return (int(exp2Table8[qb&0x7])>>(uint(14-(qb>>bitres))&63) + 1) >> 1 << 1
}

func quantBandN1(ctx *bandCtx, X, Y, lowbandOut []float32) uint {
	stereo := Y != nil
	chans := 1
	if stereo {
		chans = 2
	}
	x := X
	for c := 0; c < chans; c++ {
		sign := 0
		if ctx.remainingBits >= 1<<bitres {
			if x[0] < 0 {
				sign = 1
			}
			ctx.enc.EncodeBits(uint32(sign), 1)
			ctx.remainingBits -= 1 << bitres
		}
		if sign != 0 {
			x[0] = -1.0
		} else {
			x[0] = 1.0
		}
		x = Y
	}
	if lowbandOut != nil {
		lowbandOut[0] = X[0] // SHR16(X[0],4) collapses in float (NORM_SCALING handles)
	}
	return 1
}

// splitBits[lm+1][band] is the most Q3 bits quant_partition codes without
// splitting the band: the cost of the largest pulse count, plus 12.
var splitBits = func() (t [5][NumBands48000]int16) {
	for l := range t {
		for band := range t[l] {
			t[l][band] = math.MaxInt16
			// The shortest partitions have lm == -1 or two bins.
			if n := int(EBands48000[band+1]-EBands48000[band]) << l >> 1; l > 0 && n > 2 {
				cache := cacheSlice(l-1, band)
				t[l][band] = int16(cache[cache[0]]) + 12
			}
		}
	}
	return
}()

// quantPartition is libopus quant_partition (bands.c).
func quantPartition(ctx *bandCtx, X []float32, n, b, B int, lowband []float32, lm int, gain float64, fill int) uint {
	i := ctx.i
	B0 := B
	node := ctx.node
	var cm uint

	if b > int(splitBits[lm+1][i]) {
		var Y []float32
		n >>= 1
		Y = X[n:]
		lm--
		if B == 1 {
			fill = (fill & 1) | (fill << 1)
		}
		B = (B + 1) >> 1

		sc := computeTheta(ctx, X, Y, n, &b, B, B0, lm, false, &fill)
		imid, iside := sc.imid, sc.iside
		delta, itheta, qalloc := sc.delta, sc.itheta, sc.qalloc
		mid := float64(float32(imid) * (float32(1.0) / 32768.0))
		side := float64(float32(iside) * (float32(1.0) / 32768.0))

		if B0 > 1 && (itheta&0x3fff) != 0 {
			if itheta > 8192 {
				delta -= delta >> uint(4-lm)
			} else {
				v := delta + (n << bitres >> uint(5-lm))
				if v > 0 {
					v = 0
				}
				delta = v
			}
		}
		mbits := b - delta
		mbits /= 2
		if mbits < 0 {
			mbits = 0
		}
		if mbits > b {
			mbits = b
		}
		sbits := b - mbits
		ctx.remainingBits -= qalloc

		var nextLowband2 []float32
		if lowband != nil {
			nextLowband2 = lowband[n:]
		}
		rebalance := ctx.remainingBits
		if mbits >= sbits {
			ctx.node = 2 * node
			cm = quantPartition(ctx, X, n, mbits, B, lowband, lm, mulFloat32(gain, mid), fill)
			rebalance = mbits - (rebalance - ctx.remainingBits)
			if rebalance > 3<<bitres && itheta != 0 {
				sbits += rebalance - (3 << bitres)
			}
			ctx.node = 2*node + 1
			cm |= quantPartition(ctx, Y, n, sbits, B, nextLowband2, lm, mulFloat32(gain, side), fill>>uint(B)) << uint(B0>>1)
		} else {
			ctx.node = 2*node + 1
			cm = quantPartition(ctx, Y, n, sbits, B, nextLowband2, lm, mulFloat32(gain, side), fill>>uint(B)) << uint(B0>>1)
			rebalance = sbits - (rebalance - ctx.remainingBits)
			if rebalance > 3<<bitres && itheta != 16384 {
				mbits += rebalance - (3 << bitres)
			}
			ctx.node = 2 * node
			cm |= quantPartition(ctx, X, n, mbits, B, lowband, lm, mulFloat32(gain, mid), fill)
		}
		return cm
	}

	// no-split case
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
		cm = algQuant(ctx, X, n, getPulses(q), B, gain)
	} else if ctx.resynth {
		cm, ctx.seed = foldBand(X[:n], B, lowband, float32(gain), uint(fill), ctx.seed)
	}
	return cm
}

// foldBand fills a band without pulses with the spectrum folded from
// lowband, or with noise where there is none, at norm gain. It returns the
// band's collapse mask and the next noise seed.
func foldBand(X []float32, B int, lowband []float32, gain float32, fill uint, seed uint32) (uint, uint32) {
	mask := uint(1)<<uint(B) - 1
	fill &= mask
	if fill == 0 {
		clear(X)
		return 0, seed
	}
	if lowband == nil {
		for j := range X {
			seed = celtLCGRand(seed)
			X[j] = float32(int32(seed) >> 20)
		}
		fill = mask
	} else {
		// Add 1/256 where bit 15 of the seed is set and subtract it
		// elsewhere. The bit is random, so it goes to the sign of the addend
		// instead of a branch.
		const minusTmp = 0xBB800000 // float32 bits of -1/256
		src := lowband[:len(X)]
		for j, x := range src {
			seed = celtLCGRand(seed)
			X[j] = x + math.Float32frombits(minusTmp^(seed&0x8000)<<16)
		}
	}
	renormaliseVector(X, len(X), float64(gain))
	return fill, seed
}

var (
	bitInterleave   = [16]uint8{0, 1, 1, 1, 2, 3, 3, 3, 2, 3, 3, 3, 2, 3, 3, 3}
	bitDeinterleave = [16]uint8{
		0x00, 0x03, 0x0C, 0x0F, 0x30, 0x33, 0x3C, 0x3F,
		0xC0, 0xC3, 0xCC, 0xCF, 0xF0, 0xF3, 0xFC, 0xFF,
	}
	exp2Table8 = [8]int16{16384, 17866, 19483, 21247, 23170, 25267, 27554, 30048}
)

// quantBand is libopus quant_band (bands.c). Without ctx.resynth it only codes
// the band: X is left unspecified and lowbandOut unwritten.
func quantBand(ctx *bandCtx, X []float32, n, b, B int, lowband []float32, lm int, lowbandOut []float32, gain float64, lowbandScratch []float32, fill int) uint {
	n0 := n
	nB := n
	B0 := B
	timeDivide := 0
	recombine := 0
	tfChange := ctx.tfChange
	longBlocks := boolToInt(B0 == 1)
	var cm uint

	nB = int(uint32(nB) / uint32(B))

	if n == 1 {
		return quantBandN1(ctx, X, nil, lowbandOut)
	}
	if ctx.joint {
		return quantPartition(ctx, X, n, b, B, lowband, lm, gain, fill)
	}

	if tfChange > 0 {
		recombine = tfChange
	}

	if lowbandScratch != nil && lowband != nil && (recombine != 0 || ((nB&1) == 0 && tfChange < 0) || B0 > 1) {
		copy(lowbandScratch[:n], lowband[:n])
		lowband = lowbandScratch
	}

	for k := 0; k < recombine; k++ {
		haar1(X, n>>uint(k), 1<<uint(k))
		if lowband != nil {
			haar1(lowband, n>>uint(k), 1<<uint(k))
		}
		fill = int(bitInterleave[fill&0xF] | bitInterleave[fill>>4]<<2)
	}
	B >>= recombine
	nB <<= recombine

	for (nB&1) == 0 && tfChange < 0 {
		haar1(X, nB, B)
		if lowband != nil {
			haar1(lowband, nB, B)
		}
		fill |= fill << uint(B)
		B <<= 1
		nB >>= 1
		timeDivide++
		tfChange++
	}
	B0 = B
	nB0 := nB

	if B0 > 1 {
		tmp := ctx.qs.reorder[:n]
		copy(tmp, X)
		deinterleaveHadamard(X, tmp, nB>>uint(recombine), B0<<uint(recombine), longBlocks)
		if lowband != nil {
			copy(tmp, lowband)
			deinterleaveHadamard(lowband, tmp, nB>>uint(recombine), B0<<uint(recombine), longBlocks)
		}
	}

	cm = quantPartition(ctx, X, n, b, B, lowband, lm, gain, fill)

	if !ctx.resynth {
		return cm
	}
	ctx.rot.flush()
	if B0 > 1 {
		tmp := ctx.qs.reorder[:n]
		copy(tmp, X)
		interleaveHadamard(X, tmp, nB>>uint(recombine), B0<<uint(recombine), longBlocks)
	}
	nB = nB0
	B = B0
	for k := 0; k < timeDivide; k++ {
		B >>= 1
		nB <<= 1
		cm |= cm >> uint(B)
		haar1(X, nB, B)
	}
	for k := 0; k < recombine; k++ {
		cm = uint(bitDeinterleave[cm&0xF])
		haar1(X, n0>>uint(k), 1<<uint(k))
	}
	B <<= recombine

	if lowbandOut != nil {
		nrm := float32(math.Sqrt(float64(n0)))
		kernels.Scale(lowbandOut, X[:n0], nrm)
	}
	cm &= (1 << uint(B)) - 1
	return cm
}

// stereoN2Sign is the encoder's side sign for an N=2 stereo band
// (bands.c, quant_band_stereo). In the float build MULT32_32_Q31 is a float
// multiply, so each product is rounded to float before the subtraction; the
// conversions keep arm64 from fusing them.
func stereoN2Sign(x2, y2 []float32) int {
	if float32(x2[0]*y2[1])-float32(x2[1]*y2[0]) < 0 {
		return 1
	}
	return 0
}

// quantBandStereo is libopus quant_band_stereo (bands.c).
func quantBandStereo(ctx *bandCtx, X, Y []float32, n, b, B int, lowband []float32, lm int, lowbandOut, lowbandScratch []float32, fill int) uint {
	var cm uint
	if n == 1 {
		return quantBandN1(ctx, X, Y, lowbandOut)
	}
	origFill := fill
	const minStereoEnergy = 1e-10
	if ctx.bandE[ctx.i] < minStereoEnergy || ctx.bandE[ctx.nbEBands+ctx.i] < minStereoEnergy {
		if ctx.bandE[ctx.i] > ctx.bandE[ctx.nbEBands+ctx.i] {
			copy(Y[:n], X[:n])
		} else {
			copy(X[:n], Y[:n])
		}
	}
	sc := computeTheta(ctx, X, Y, n, &b, B, B, lm, true, &fill)
	inv, imid, iside := sc.inv, sc.imid, sc.iside
	delta, itheta, qalloc := sc.delta, sc.itheta, sc.qalloc
	mid := float64(float32(imid) * (float32(1.0) / 32768.0))
	side := float64(float32(iside) * (float32(1.0) / 32768.0))

	if n == 2 {
		mbits := b
		sbits := 0
		if itheta != 0 && itheta != 16384 {
			sbits = 1 << bitres
		}
		mbits -= sbits
		c := boolToInt(itheta > 8192)
		ctx.remainingBits -= qalloc + sbits

		x2, y2 := X, Y
		if c != 0 {
			x2, y2 = Y, X
		}
		sign := 0
		if sbits != 0 {
			sign = stereoN2Sign(x2, y2)
			ctx.enc.EncodeBits(uint32(sign), 1)
		}
		signf := float32(1 - 2*sign)
		ctx.node = 2 + c
		cm = quantBand(ctx, x2, n, mbits, B, lowband, lm, lowbandOut, 1.0, lowbandScratch, origFill)
		if !ctx.resynth {
			return cm
		}
		y2[0] = -signf * x2[1]
		y2[1] = signf * x2[0]
		// The floating-point libopus build stores celt_norm, opus_val32, and
		// the MULT32_32_Q31/ADD32/SUB32 results as float. Preserve those
		// intermediate roundings instead of carrying the N=2 stereo rotation
		// through Go's float64 coefficient storage.
		mid32, side32 := float32(mid), float32(side)
		x0 := float32(mid32 * float32(X[0]))
		x1 := float32(mid32 * float32(X[1]))
		y0 := float32(side32 * float32(Y[0]))
		y1 := float32(side32 * float32(Y[1]))
		X[0] = float32(x0 - y0)
		Y[0] = float32(x0 + y0)
		X[1] = float32(x1 - y1)
		Y[1] = float32(x1 + y1)
	} else {
		mbits := b - delta
		mbits /= 2
		if mbits < 0 {
			mbits = 0
		}
		if mbits > b {
			mbits = b
		}
		sbits := b - mbits
		ctx.remainingBits -= qalloc
		rebalance := ctx.remainingBits
		// quant_band has nothing to reorder in a long block. Without it the
		// inverse rotations of mid and side can go together.
		long := B == 1 && ctx.tfChange == 0
		ctx.joint = long
		if mbits >= sbits {
			ctx.node = 2
			cm = quantBand(ctx, X, n, mbits, B, lowband, lm, lowbandOut, 1.0, lowbandScratch, fill)
			rebalance = mbits - (rebalance - ctx.remainingBits)
			if rebalance > 3<<bitres && itheta != 0 {
				sbits += rebalance - (3 << bitres)
			}
			if itheta == 0 {
				// No side: Y gets neither bits nor a fold.
				clear(Y[:n])
			} else {
				ctx.node = 3
				cm |= quantBand(ctx, Y, n, sbits, B, nil, lm, nil, side, nil, fill>>uint(B))
			}
		} else {
			ctx.node = 3
			cm = quantBand(ctx, Y, n, sbits, B, nil, lm, nil, side, nil, fill>>uint(B))
			rebalance = sbits - (rebalance - ctx.remainingBits)
			if rebalance > 3<<bitres && itheta != 16384 {
				mbits += rebalance - (3 << bitres)
			}
			ctx.node = 2
			cm |= quantBand(ctx, X, n, mbits, B, lowband, lm, lowbandOut, 1.0, lowbandScratch, fill)
		}
		ctx.joint = false
		if long && ctx.resynth {
			cm &= 1
			ctx.rot.flush()
			if lowbandOut != nil {
				kernels.Scale(lowbandOut[:n], X[:n], float32(math.Sqrt(float64(n))))
			}
		}
	}

	if !ctx.resynth {
		return cm
	}
	if n != 2 {
		stereoMerge(X, Y, mid, n)
	}
	if inv != 0 {
		for j := 0; j < n; j++ {
			Y[j] = -Y[j]
		}
	}
	return cm
}

// stereoMerge — float port of bands.c stereo_merge.
func stereoMerge(X, Y []float32, mid float64, n int) {
	X, Y = X[:n], Y[:n]
	var xp, side float32
	for j, x := range X {
		y := Y[j]
		xp += float32(y * x)
		side += float32(y * y)
	}
	mid32 := float32(mid)
	xp = float32(xp * mid32)
	mid2 := mid32 // SHR16(mid,1) is no-op in float build (libopus arch.h), so mid2=mid
	El := float32(mid2*mid2) + side - float32(2*xp)
	Er := float32(mid2*mid2) + side + float32(2*xp)
	if Er < 6e-4 || El < 6e-4 {
		copy(Y[:n], X[:n])
		return
	}
	lgain := float32(float32(1.0) / float32(math.Sqrt(float64(El))))
	rgain := float32(float32(1.0) / float32(math.Sqrt(float64(Er))))
	kernels.StereoMerge(X, Y, mid32, lgain, rgain)
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// specialHybridFolding — port of bands.c special_hybrid_folding.
// norm2 is the second-channel norm buffer (== norm[normLen:] for stereo).
func specialHybridFolding(norm, norm2 []float32, start, M int, dualStereo bool, normOffset int) {
	_ = normOffset
	n1 := M * int(EBands48000[start+1]-EBands48000[start])
	n2 := M * int(EBands48000[start+2]-EBands48000[start+1])
	cnt := n2 - n1
	if cnt <= 0 {
		return
	}
	copy(norm[n1:n1+cnt], norm[2*n1-n2:2*n1-n2+cnt])
	if dualStereo {
		copy(norm2[n1:n1+cnt], norm2[2*n1-n2:2*n1-n2+cnt])
	}
}

// quantAllBandsEncodeTrace is QuantAllBandsEncode that also appends
// ec_tell_frac after each coded band to *bandTells when it is non-nil (the
// oracle's [CELT_ENC_QAB] dump). The trace is per call, so encoders running
// concurrently do not share it.
func quantAllBandsEncodeTrace(enc *entcode.Encoder, bandE []float64, start, end int, X, Y []float32,
	collapseMasks []byte, pulses []int, shortBlocks bool, spread int,
	dualStereo bool, intensity int, tfRes []int, totalBitsQ3, balance, lm, codedBands int,
	seed uint32, disableInv bool, complexity int, bandTells *[]int, qs *quantAllBandsScratch) uint32 {
	return quantAllBandsImpl(enc, bandE, start, end, X, Y,
		collapseMasks, pulses, shortBlocks, spread, dualStereo, intensity, tfRes,
		totalBitsQ3, balance, lm, codedBands, seed, disableInv, complexity, bandTells, qs)
}

// quantAllBandsScratch holds the norm and fold scratch of quant_all_bands
// between frames. A nil scratch allocates per call.
type quantAllBandsScratch struct {
	norm    []float32
	scratch []float32
	// iy is algUnquant's and algQuant's pulse vector.
	iy [maxPVQN]int32
	// pvq is op_pvq_search's working storage.
	pvq kernels.PVQSearch
	rot rotationCache
	// reorder has a band while its blocks are interleaved or separated.
	reorder [maxPVQN]float32
	// The theta RDO's first pass, range coder snapshots and band copies.
	memo                                 thetaMemo
	noMemo                               bool // for tests: derive everything twice
	encSave, encSave2                    entcode.Encoder
	xSave, ySave, xSave2, ySave2, nSave2 []float32
}

// zeroedFloat64 returns *buf resized to n zeroed elements, keeping the
// backing array for the next call.
func zeroedFloat64(buf *[]float64, n int) []float64 {
	*buf = growFloat64(*buf, n)
	clear(*buf)
	return *buf
}

// zeroedFloat32 is zeroedFloat64 for float32 buffers.
func zeroedFloat32(buf *[]float32, n int) []float32 {
	if cap(*buf) < n {
		*buf = make([]float32, n)
	}
	*buf = (*buf)[:n]
	clear(*buf)
	return *buf
}

// innerProds4 returns the inner products x·x0, y·y0, x·x1 and y·y1. In each
// sum every addition waits for the one before, so they run side by side.
func innerProds4(x, y, x0, y0, x1, y1 []float32) (p [4]float32) {
	y, x0, y0, x1, y1 = y[:len(x)], x0[:len(x)], y0[:len(x)], x1[:len(x)], y1[:len(x)]
	var a, b, c, d float32
	for i, v := range x {
		a += float32(v * x0[i])
		b += float32(y[i] * y0[i])
		c += float32(v * x1[i])
		d += float32(y[i] * y1[i])
	}
	return [4]float32{a, b, c, d}
}

func quantAllBandsImpl(enc *entcode.Encoder, bandE []float64,
	start, end int, X, Y []float32,
	collapseMasks []byte, pulses []int, shortBlocks bool, spread int,
	dualStereo bool, intensity int, tfRes []int, totalBitsQ3, balance, lm, codedBands int,
	seed uint32, disableInv bool, complexity int, bandTells *[]int, qs *quantAllBandsScratch) uint32 {
	// theta_rdo: at complexity >= 8 the stereo encoder codes each joint band
	// twice (theta rounded down and up) and keeps the better reconstruction.
	thetaRdo := Y != nil && !dualStereo && complexity >= 8

	eBands := EBands48000
	nbEBands := NumBands48000
	M := 1 << uint(lm)
	C := 1
	if Y != nil {
		C = 2
	}
	B := 1
	if shortBlocks {
		B = M
	}
	normOffset := M * int(eBands[start])
	normLen := M*int(eBands[nbEBands-1]) - normOffset
	if normLen < 0 {
		normLen = 0
	}
	if qs == nil {
		qs = new(quantAllBandsScratch)
	}
	// Only a reconstruction is folded from, so without the RDO there is
	// neither a fold spectrum nor a use for the collapse masks.
	var norm, scratch []float32
	if thetaRdo {
		norm = zeroedFloat32(&qs.norm, C*normLen)
		scratch = zeroedFloat32(&qs.scratch, M*int(eBands[nbEBands]))
	}

	ctx := &bandCtx{
		i:          start,
		intensity:  intensity,
		spread:     spread,
		enc:        enc,
		nbEBands:   nbEBands,
		bandE:      bandE,
		seed:       seed,
		disableInv: disableInv,
		avoidSplit: B > 1,
		qs:         qs,
	}

	lowbandOffset := 0
	updateLowband := true

	for i := start; i < end; i++ {
		ctx.i = i
		last := i == end-1
		Xband := X[M*int(eBands[i]):]
		var Yband []float32
		if Y != nil {
			Yband = Y[M*int(eBands[i]):]
		}
		N := M*int(eBands[i+1]) - M*int(eBands[i])
		tell := enc.TellFrac()
		if i != start {
			balance -= tell
		}
		remainingBits := totalBitsQ3 - tell - 1
		ctx.remainingBits = remainingBits
		var b int
		if i <= codedBands-1 {
			currBalance := int(int32(balance) / int32(min(3, codedBands-i)))
			b = pulses[i] + currBalance
			if b > remainingBits+1 {
				b = remainingBits + 1
			}
			if b > 16383 {
				b = 16383
			}
			if b < 0 {
				b = 0
			}
		}

		if (M*int(eBands[i])-N >= normOffset || i == start+1) && (updateLowband || lowbandOffset == 0) {
			lowbandOffset = i
		}
		if i == start+1 && thetaRdo {
			specialHybridFolding(norm, normSecond(norm, normLen), start, M, dualStereo, normOffset)
		}

		ctx.tfChange = tfRes[i]
		// The encoder only needs the reconstruction for the bands the theta
		// RDO measures and for those they fold from; the RDO ends at the
		// intensity band.
		ctx.resynth = thetaRdo && i < intensity

		lowbandScratch := scratch
		if last && !thetaRdo {
			lowbandScratch = nil
		}

		effectiveLowband := -1
		var xcm, ycm uint
		if ctx.resynth && lowbandOffset != 0 && (spread != spreadAggressive || B > 1 || ctx.tfChange < 0) {
			effectiveLowband = M*int(eBands[lowbandOffset]) - normOffset - N
			if effectiveLowband < 0 {
				effectiveLowband = 0
			}
			foldStart := lowbandOffset
			for {
				foldStart--
				if M*int(eBands[foldStart]) <= effectiveLowband+normOffset {
					break
				}
			}
			foldEnd := lowbandOffset - 1
			for {
				foldEnd++
				if !(foldEnd < i && M*int(eBands[foldEnd]) < effectiveLowband+normOffset+N) {
					break
				}
			}
			for foldI := foldStart; foldI < foldEnd; foldI++ {
				xcm |= uint(collapseMasks[foldI*C+0])
				ycm |= uint(collapseMasks[foldI*C+C-1])
			}
		} else {
			xcm = uint((1 << uint(B)) - 1)
			ycm = xcm
		}

		if dualStereo && i == intensity {
			dualStereo = false
		}

		if dualStereo {
			var lbX, lbY, outX, outY []float32
			if effectiveLowband != -1 && ctx.resynth {
				lbX = norm[effectiveLowband:]
				lbY = norm[normLen+effectiveLowband:]
			}
			if !last && ctx.resynth {
				outX = norm[M*int(eBands[i])-normOffset:]
				outY = norm[normLen+M*int(eBands[i])-normOffset:]
			}
			xcm = quantBand(ctx, Xband, N, b/2, B, lbX, lm, outX, 1.0, lowbandScratch, int(xcm))
			ycm = quantBand(ctx, Yband, N, b/2, B, lbY, lm, outY, 1.0, lowbandScratch, int(ycm))
		} else {
			var lb, out []float32
			if effectiveLowband != -1 && ctx.resynth {
				lb = norm[effectiveLowband:]
			}
			if !last && ctx.resynth {
				out = norm[M*int(eBands[i])-normOffset:]
			}
			if thetaRdo && i < intensity {
				var w [2]float32
				computeChannelWeights(float32(bandE[i]), float32(bandE[nbEBands+i]), &w)
				cm := int(xcm | ycm)
				// Make a copy.
				encSave := enc.CloneInto(&qs.encSave)
				ctxSave := *ctx
				xSave := append(qs.xSave[:0], Xband[:N]...)
				ySave := append(qs.ySave[:0], Yband[:N]...)
				qs.xSave, qs.ySave = xSave, ySave
				// Encode and round down.
				ctx.thetaRound = -1
				ctx.thetaRounded = false
				memo := &qs.memo
				memo.angles, memo.leaves, memo.used = 0, 0, 0
				if qs.noMemo {
					memo = nil
				}
				ctx.memo, ctx.node = memo, 1
				xcm = quantBandStereo(ctx, Xband, Yband, N, b, B, lb, lm, out, lowbandScratch, cm)
				// Without an angle to round, the second pass would repeat the
				// first and lose the tie.
				if ctx.thetaRounded {
					cmDown := xcm
					// Save first result.
					encSave2 := enc.CloneInto(&qs.encSave2)
					ctxSave2 := *ctx
					xSave2 := append(qs.xSave2[:0], Xband[:N]...)
					ySave2 := append(qs.ySave2[:0], Yband[:N]...)
					qs.xSave2, qs.ySave2 = xSave2, ySave2
					var normSave2 []float32
					if !last {
						normSave2 = append(qs.nSave2[:0], out[:N]...)
						qs.nSave2 = normSave2
					}
					// Restore.
					enc.Restore(encSave)
					*ctx = ctxSave
					copy(Xband[:N], xSave)
					copy(Yband[:N], ySave)
					if i == start+1 {
						specialHybridFolding(norm, normSecond(norm, normLen), start, M, dualStereo, normOffset)
					}
					// Encode and round up.
					ctx.thetaRound = 1
					ctx.memo, ctx.node = memo, 1
					xcm = quantBandStereo(ctx, Xband, Yband, N, b, B, lb, lm, out, lowbandScratch, cm)
					// Compare how well both match the band.
					p := innerProds4(xSave, ySave, xSave2, ySave2, Xband, Yband)
					dist0 := float32(w[0]*p[0]) + float32(w[1]*p[1])
					dist1 := float32(w[0]*p[2]) + float32(w[1]*p[3])
					if dist0 >= dist1 {
						xcm = cmDown
						enc.Restore(encSave2)
						*ctx = ctxSave2
						copy(Xband[:N], xSave2)
						copy(Yband[:N], ySave2)
						if !last {
							copy(out[:N], normSave2)
						}
					}
				}
				ctx.memo = nil
			} else if Yband != nil {
				ctx.thetaRound = 0
				xcm = quantBandStereo(ctx, Xband, Yband, N, b, B, lb, lm, out, lowbandScratch, int(xcm|ycm))
			} else {
				xcm = quantBand(ctx, Xband, N, b, B, lb, lm, out, 1.0, lowbandScratch, int(xcm|ycm))
			}
			ycm = xcm
		}
		collapseMasks[i*C+0] = byte(xcm)
		collapseMasks[i*C+C-1] = byte(ycm)
		if qabRangeTrace {
			fmt.Fprintf(os.Stderr, "[QAB ENC] band=%d N=%d b=%d tellf=%d rng=%08x xcm=%d\n",
				i, N, b, enc.TellFrac(), enc.GetRng(), xcm)
		}
		balance += pulses[i] + tell
		if bandTells != nil {
			*bandTells = append(*bandTells, enc.TellFrac())
		}
		updateLowband = b > (N << bitres)
		ctx.avoidSplit = false
	}
	return ctx.seed
}

// normSecond returns the second-channel slice of norm (nil if mono-sized).
func normSecond(norm []float32, normLen int) []float32 {
	if len(norm) >= 2*normLen && normLen > 0 {
		return norm[normLen:]
	}
	return nil
}

// computeChannelWeights mirrors compute_channel_weights (float build): the
// per-channel weights of the theta_rdo distortion, each band energy plus a
// third of the smaller one.
func computeChannelWeights(Ex, Ey float32, w *[2]float32) {
	minE := Ex
	if Ey < minE {
		minE = Ey
	}
	// Adjustment to make the weights a bit more conservative.
	Ex = Ex + minE/3
	Ey = Ey + minE/3
	w[0] = Ex
	w[1] = Ey
}
