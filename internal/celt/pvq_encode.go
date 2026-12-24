package celt

import (
	"math"

	"github.com/darui3018823/opus/internal/entcode"
	"github.com/darui3018823/opus/internal/kernels"
)

// This file is the encoder-side counterpart to the decoder PVQ path in
// quant_pvq.go / pvq.go. It is a faithful Go port of the libopus CELT
// quantizer leaf operations (celt/vq.c op_pvq_search / alg_quant and
// celt/cwrs.c icwrs / encode_pulses), float build.
//
// The decoder reads each band's pulse vector with decodePulses → cwrsiLibopus.
// For a lossless round-trip the encoder must (1) search for an integer pulse
// vector iy with sum(|iy|)=K (op_pvq_search), (2) map iy to the exact same
// codebook index the decoder will invert (icwrsLibopus, the inverse of
// cwrsiLibopus), and (3) range-code that index with the identical ft used by
// decodePulses. The search heuristic only affects quality; round-trip
// correctness depends solely on the index mapping and ft matching the decoder.

// icwrsLibopus maps a signed pulse vector y (length n, ||y||_1 = k) to its
// codebook index. It is the exact inverse of cwrsiLibopus:
// cwrsiLibopus(n, k, icwrsLibopus(n, k, y)) == y. Requires n >= 2 (the N==1
// band is handled by quantBandN1, not this PVQ path).
//
// It is derived by accumulating, position by position, the exact amount that
// cwrsiLibopus subtracts from the running index `i` for the chosen y[pos].
// Both decode branches (k>=n and k<n) reduce to the same per-position delta:
//
//	delta = U(n, k-|y[pos]|) + (y[pos]<0 ? U(n, k+1) : 0)
//
// where U is celtPVQU (symmetric). The n==2 tail uses the closed-form
// (2k0+1) sign offset and (2*kAfter-1) magnitude offset, and the final n==1
// element contributes its sign bit as the residual index.
func icwrsLibopus(n, k int, y []int32) uint32 {
	if n >= 2 && pvqURowsCover(n, k) {
		return icwrsRows(y[:n], k)
	}
	return icwrsWide(n, k, y)
}

// icwrsWide is icwrsLibopus for any codebook size.
func icwrsWide(n, k int, y []int32) uint32 {
	var idx uint64
	pos := 0

	for n > 2 {
		m := int(y[pos])
		sign := m < 0
		if sign {
			m = -m
		}
		kNew := k - m
		idx += celtPVQU(n, kNew)
		if sign {
			idx += celtPVQU(n, k+1)
		}
		k = kNew
		n--
		pos++
	}

	// n == 2 tail: y[pos] is the 2-D element, y[pos+1] the trailing 1-D sign.
	a := int(y[pos])
	b := int(y[pos+1])
	m2 := a
	if m2 < 0 {
		m2 = -m2
		idx += uint64(2*k + 1)
	}
	kAfter := k - m2 // == abs(b)
	if kAfter != 0 {
		idx += uint64(2*kAfter - 1)
	}
	if b < 0 {
		idx++
	}
	return uint32(idx)
}

// encodePulses range-codes the pulse vector iy, mirroring decodePulses. ft is
// computed identically (clamped V(n,k)); idx = icwrsLibopus(n, iy) is < ft.
func encodePulses(enc *entcode.Encoder, iy []int32, n, k int) {
	if k == 0 {
		return
	}
	enc.EncodeUint(icwrsLibopus(n, k, iy), pvqV(n, k))
}

// opPVQSearch finds an integer pulse vector iy (length n, sum(|iy|)=k) that
// approximately maximizes the projection of the unit-norm target X onto the
// quantized direction. Faithful float port of libopus op_pvq_search_c
// (celt/vq.c). It returns yy = sum(iy[j]^2), which normalise_residual needs as
// 1/sqrt(yy). Unlike the C function it leaves X alone: every caller
// overwrites it with the quantised vector next.
func opPVQSearch(X []float32, iy []int32, k, n int) float64 {
	return opPVQSearchScratch(X, iy, k, n, nil)
}

// opPVQSearchScratch is opPVQSearch with caller-owned working storage; a nil
// s allocates.
func opPVQSearchScratch(X []float32, iy []int32, k, n int, s *kernels.PVQSearch) float64 {
	// Float32 port of libopus op_pvq_search_c (float build): every sum,
	// product and comparison rounds to float32 exactly as opus_val16 /
	// opus_val32 do there.
	if s == nil {
		s = new(kernels.PVQSearch)
	}
	var sum, xy, yy float32
	// y holds 2*iy, which a float32 represents exactly, so the pulse counts
	// are only written out at the end.
	x, y := s.X[:n], s.Y[:n]
	// Equal-length views let the compiler drop the per-element bounds checks.
	y = y[:len(x)]
	X, iy = X[:len(x)], iy[:len(x)]

	// Get rid of the sign.
	// Branch-free: the signs of a band are close to random. Only values
	// below zero flip (not -0 or NaN), as with "if v < 0 { v = -v }".
	for j := range x {
		v := X[j]
		var neg uint32
		if v < 0 {
			neg = 1
		}
		x[j] = math.Float32frombits(math.Float32bits(v) ^ neg<<31)
	}
	clear(y)

	pulsesLeft := k

	// Do a pre-search by projecting on the pyramid.
	if k > (n >> 1) {
		for _, v := range x {
			sum += v
		}
		// Prevents infinities and NaNs from causing too many pulses to be
		// allocated. 64 is an approximation of infinity here.
		if !(sum > 1e-15 && sum < 64) {
			x[0] = 1
			clear(x[1:])
			sum = 1
		}
		// Using K+e with e < 1 guarantees we cannot get more than K pulses.
		rcp := float32(float32(k)+float32(0.8)) * (float32(1) / sum)
		for j := range x {
			// The product is not negative, so the conversion is floor.
			count := int32(float32(rcp * x[j]))
			v := float32(count)
			yy += float32(v * v)
			xy += float32(x[j] * v)
			y[j] = 2 * v
			pulsesLeft -= int(count)
		}
	}

	// This should never happen, but just in case it does (e.g. on silence)
	// we fill the first bin with pulses.
	if pulsesLeft > n+3 {
		tmp := float32(pulsesLeft)
		yy += float32(tmp * tmp)
		yy += float32(tmp * y[0])
		y[0] += 2 * tmp
		pulsesLeft = 0
	}

	if pulsesLeft > 0 {
		s.Pad(n)
		yy = s.Place(n, pulsesLeft, xy, yy)
	}

	// Put the original sign back.
	for j := range y {
		var m int32
		if X[j] < 0 {
			m = -1
		}
		iy[j] = (int32(y[j])>>1 ^ m) - m
	}
	return float64(yy)
}

// algQuant is the encoder-side counterpart of algUnquant (celt/vq.c alg_quant,
// float build). It forward-rotates X, searches for the pulse vector and
// range-codes it. With resynth it then reconstructs X exactly as the decoder
// will (normalise_residual + inverse rotation), so that subsequent bands fold
// off the identical normalised spectrum, and returns the band collapse mask;
// without, X is left rotated and the mask is zero.
func algQuant(X []float32, n, k, spread, b int, enc *entcode.Encoder, gain float64, qs *quantAllBandsScratch, resynth bool) uint {
	expRotation(X, n, 1, b, k, spread)
	var iy []int32
	var ps *kernels.PVQSearch
	if qs != nil {
		iy, ps = qs.iy[:n], &qs.pvq
	} else {
		iy = make([]int32, n)
	}
	yy := opPVQSearchScratch(X, iy, k, n, ps)
	encodePulses(enc, iy, n, k)
	if !resynth {
		return 0
	}
	normaliseResidual(iy, X, n, yy, gain)
	expRotation(X, n, -1, b, k, spread)
	return extractCollapseMask(iy, n, b)
}
