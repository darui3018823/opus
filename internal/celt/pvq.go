package celt

import (
	"math"
	"sync"

	"github.com/darui3018823/opus/internal/entcode"
)

// PVQ (Pyramid Vector Quantization) implementation
// This is the core quantization method used in CELT
// Implements CWRS (Combinatorial Weights for Random Sparse) codebook
// per RFC 6716 Section 5.4.3.3

// uCache memoizes the symmetric CELT U(n,k) recurrence. sync.Map keeps
// independent encoders/decoders race-free while plans are populated lazily.
var uCache sync.Map

const cwrsMax = uint64(math.MaxUint32)

func min64(a, b uint64) uint64 {
	if a < b {
		return a
	}
	return b
}

// cwrsV computes libopus CELT_PVQ_V(n,k) = U(n,k) + U(n,k+1), the number
// of signed PVQ code vectors with n dimensions and k pulses. Computing V from
// U is important near the uint32 limit: cwrsi needs individual U values that
// still fit even when an adjacent V recurrence would already have saturated.
func cwrsV(n, k int) uint64 {
	if k < 0 || n < 0 {
		return 0
	}
	a := celtPVQU(n, k)
	b := celtPVQU(n, k+1)
	if a > cwrsMax-b {
		return cwrsMax
	}
	return a + b
}

// icwrs returns the uint32-clamped codebook size for n dimensions and k pulses.
// A return value of 0 means either n==0 or k==0 (trivial); saturated inputs
// return math.MaxUint32.
func icwrs(n, k int) uint32 {
	v := cwrsV(n, k)
	if v > cwrsMax {
		return math.MaxUint32
	}
	return uint32(v)
}

// cwrsi decodes a CWRS index into a pulse vector of length n with k pulses.
// This implements the decoding algorithm from RFC 6716 §5.4.3.3.
//
// The index encodes a unique signed integer vector y with ||y||_1 = k.
func cwrsi(n, k int, index uint32) []int {
	y := make([]int, n)
	if k == 0 {
		return y
	}

	for i := 0; i < n-1; i++ {
		// Determine the number of pulses p assigned to position i.
		// We iterate p downward from k to 0, accumulating the codebook
		// sizes for the sub-problems that precede p in the ordering.
		//
		// For p > 0 the vectors with |y_i| = p contribute
		//   2 * V(n-i-1, k-p)  code points  (factor 2 for the sign).
		// For p == 0 there is no sign bit, contributing V(n-i-1, k) code points.

		p := k
		// Skip past groups with more pulses than index allows
		for p > 0 {
			// Number of codewords for vectors where this position gets
			// fewer than p absolute pulses: those are the ones before us.
			// The codewords for |y_i| == p occupy 2*V(n-i-1, k-p) entries.
			blockSize64 := uint64(2) * cwrsV(n-i-1, k-p)
			blockSize := uint32(min64(blockSize64, cwrsMax))
			if index < blockSize {
				break
			}
			index -= blockSize
			p--
		}

		if p > 0 {
			// Decode sign: LSB of remaining index
			sign := index & 1
			index >>= 1
			if sign != 0 {
				y[i] = -p
			} else {
				y[i] = p
			}
		} else {
			y[i] = 0
		}
		k -= abs(y[i])
	}

	// Last position gets all remaining pulses; sign from remaining index bit
	if k > 0 {
		sign := index & 1
		if sign != 0 {
			y[n-1] = -k
		} else {
			y[n-1] = k
		}
	}

	return y
}

// icwrsi encodes a pulse vector back into a CWRS index (inverse of cwrsi).
// We build the index by working from the last dimension backward, since the
// decoder processes dimensions from first to last, peeling off outer layers.
func icwrsi(n int, y []int) uint32 {
	// Compute total pulses
	k := 0
	for _, v := range y {
		if v < 0 {
			k -= v
		} else {
			k += v
		}
	}

	// Build index from inside out (last dimension first).
	// After processing dimensions n-1 .. i+1, 'index' holds the sub-index
	// for those trailing dimensions. Then we prepend dimension i.

	// Start with the last dimension: just a sign bit if pulses > 0.
	index := uint32(0)
	remaining := k
	for j := 0; j < n-1; j++ {
		ap := y[j]
		if ap < 0 {
			ap = -ap
		}
		remaining -= ap
	}
	// remaining = |y[n-1]|
	if remaining > 0 && y[n-1] < 0 {
		index = 1
	}

	// Now work backward from dimension n-2 to 0
	kLeft := remaining // pulses left for dimensions i+1 .. n-1
	for i := n - 2; i >= 0; i-- {
		p := y[i]
		ap := p
		if ap < 0 {
			ap = -ap
		}

		kTotal := kLeft + ap // total pulses for dimensions i .. n-1

		if ap > 0 {
			// Embed sign: the decoder reads sign = index & 1, index >>= 1
			signBit := uint32(0)
			if p < 0 {
				signBit = 1
			}
			index = (index << 1) | signBit
		}

		// Add offsets for groups with more pulses at position i
		// In the decoder, groups with j > ap pulses (j from k down to ap+1)
		// each contribute 2*V(n-i-1, kTotal-j) codewords before us.
		for j := kTotal; j > ap; j-- {
			add := uint32(min64(2*cwrsV(n-i-1, kTotal-j), cwrsMax))
			index += add
		}

		kLeft = kTotal
	}

	return index
}

// PVQEncode encodes a vector using recursive PVQ splitting
// This matches RFC 6716 Section 4.3.4 mechanism.
func PVQEncode(enc *entcode.Encoder, vector []float64, k int) {
	// Extract pulses from the vector
	y := extractPulses(vector, k)

	// Encode pulse vector
	encodePVQRecursively(enc, len(vector), k, y)
}

// encodePVQRecursively encodes pulse vector y of dimension n with k total pulses
func encodePVQRecursively(enc *entcode.Encoder, n, k int, y []int) {
	if k == 0 {
		return
	}

	if n == 1 {
		// Single dimension: encode the sign bit only (magnitude must be k).
		if y[0] == 0 {
			return
		}
		enc.EncodeBit(y[0] < 0, 16384)
		return
	}

	m := n / 2

	kLeft := 0
	for i := 0; i < m; i++ {
		kLeft += int(math.Abs(float64(y[i])))
	}

	// PDF[q] = cwrsV(m, q) * cwrsV(n-m, k-q), total = cwrsV(n, k)
	// Use uint64 throughout to avoid overflow before converting to uint32 for
	// the range coder (which accepts uint32 totals ≤ math.MaxUint32).
	total64 := cwrsV(n, k)
	if total64 == 0 || total64 >= cwrsMax {
		return
	}
	var fl64, fh64 uint64
	for q := 0; q <= k; q++ {
		count := cwrsV(m, q) * cwrsV(n-m, k-q)
		if q < kLeft {
			fl64 += count
		}
		if q <= kLeft {
			fh64 += count
		}
	}

	// Clamp to uint32 range for the range coder.
	clamp := func(v uint64) uint32 {
		if v > cwrsMax {
			return math.MaxUint32
		}
		return uint32(v)
	}
	enc.EncodeExact(clamp(fl64), clamp(fh64), clamp(total64))

	encodePVQRecursively(enc, m, kLeft, y[:m])
	encodePVQRecursively(enc, n-m, k-kLeft, y[m:])
}

// binomial computes binomial coefficient C(n, k).
func binomial(n, k int) uint32 {
	if k > n || k < 0 {
		return 0
	}
	if k == 0 || k == n {
		return 1
	}
	if k > n-k {
		k = n - k
	}
	result := uint32(1)
	for i := 0; i < k; i++ {
		result = result * uint32(n-i) / uint32(i+1)
	}
	return result
}

// extractPulses extracts pulse positions from a normalized vector
func extractPulses(vector []float64, k int) []int {
	n := len(vector)
	pulses := make([]int, n)

	// Copy and scale vector
	scaled := make([]float64, n)
	sumAbs := 0.0
	for i, v := range vector {
		scaled[i] = v
		sumAbs += math.Abs(v)
	}

	if sumAbs < 1e-10 {
		return pulses
	}

	// Scale so L1 norm is k
	gain := float64(k) / sumAbs
	for i := range scaled {
		scaled[i] *= gain
	}

	// Greedy pulse allocation
	for i := 0; i < k; i++ {
		// Find position with largest weighted error/magnitude
		maxIdx := 0
		maxMag := -1.0
		for j, v := range scaled {
			a := math.Abs(v)
			if a > maxMag {
				maxMag = a
				maxIdx = j
			}
		}

		// Assign pulse
		if scaled[maxIdx] > 0 {
			pulses[maxIdx]++
			scaled[maxIdx] -= 1.0
		} else {
			pulses[maxIdx]--
			scaled[maxIdx] += 1.0
		}
	}

	return pulses
}

// PVQDecode decodes a PVQ vector using the CWRS approach matching libopus.
// libopus encodes the CWRS index via ec_enc_uint(V(N,K)) and decodes with cwrsi.
// dec: entropy decoder, n: dimension, k: number of pulses.
// Returns a normalized unit vector.
func PVQDecode(dec *entcode.Decoder, n, k int) []float64 {
	if k == 0 {
		return make([]float64, n)
	}
	v := cwrsV(n, k)
	var vClamped uint32
	if v >= cwrsMax {
		vClamped = math.MaxUint32
	} else {
		vClamped = uint32(v)
	}

	idx := dec.DecodeUint(vClamped)
	y := cwrsiLibopus(n, k, idx)

	output := make([]float64, n)
	norm := 0.0
	for i := 0; i < n; i++ {
		output[i] = float64(y[i])
		norm += float64(output[i] * output[i])
	}

	if norm > 0 {
		scale := 1.0 / math.Sqrt(norm)
		for i := 0; i < n; i++ {
			output[i] *= scale
		}
	}

	return output
}

// celtPVQU returns libopus CELT_PVQ_U(n,k). U is symmetric and follows
// U(n,k)=U(n-1,k)+U(n,k-1)+U(n-1,k-1). Values outside libopus's supported
// uint32 codebooks saturate, while every supported table entry stays exact.
func celtPVQU(n, k int) uint64 {
	// Table path; negative arguments and pairs outside the table take
	// celtPVQUSlow. The table also holds U(0,k) (1 for k == 0, else 0).
	if n > k {
		n, k = k, n
	}
	if uint(n) < pvqUTableSmall && uint(k) < pvqUTableLarge {
		return uint64(pvqUTable[n][k])
	}
	return celtPVQUSlow(n, k)
}

// pvqUOrdered is celtPVQU for callers that know small <= large; the table
// lookup inlines into the PVQ index decoder.
func pvqUOrdered(small, large int) uint64 {
	if uint(small) < pvqUTableSmall && uint(large) < pvqUTableLarge {
		return uint64(pvqUTable[small][large])
	}
	return celtPVQU(small, large)
}

// celtPVQUSlow is celtPVQU for negative arguments and for pairs outside
// pvqUTable, memoised in uCache. It expects n <= k.
func celtPVQUSlow(n, k int) uint64 {
	if n < 0 || k < 0 {
		return 0
	}
	if n == 0 {
		if k == 0 {
			return 1
		}
		return 0
	}
	key := [2]int{n, k}
	if cached, ok := uCache.Load(key); ok {
		return cached.(uint64)
	}
	a := celtPVQU(n-1, k)
	b := celtPVQU(n, k-1)
	c := celtPVQU(n-1, k-1)
	value := cwrsMax
	if a <= cwrsMax-b && a+b <= cwrsMax-c {
		value = a + b + c
	}
	uCache.Store(key, value)
	return value
}

// pvqUTable holds U(n,k) for n < pvqUTableSmall and k < pvqUTableLarge with
// n <= k, saturated at cwrsMax like celtPVQU. It is the dense counterpart of
// libopus's CELT_PVQ_U_ROW table and covers every (min(n,k), max(n,k)) pair
// CELT codes, so celtPVQU only falls back to uCache for out-of-range calls.
const (
	pvqUTableSmall = 64
	pvqUTableLarge = 320
)

var pvqUTable = *buildPVQUTable()

func buildPVQUTable() *[pvqUTableSmall][pvqUTableLarge]uint32 {
	t := new([pvqUTableSmall][pvqUTableLarge]uint32)
	at := func(n, k int) uint64 {
		if n > k {
			n, k = k, n
		}
		return uint64(t[n][k])
	}
	t[0][0] = 1
	for n := 1; n < pvqUTableSmall; n++ {
		for k := n; k < pvqUTableLarge; k++ {
			a := at(n-1, k)
			b := at(n, k-1)
			c := at(n-1, k-1)
			value := cwrsMax
			if a <= cwrsMax-b && a+b <= cwrsMax-c {
				value = a + b + c
			}
			t[n][k] = uint32(value)
		}
	}
	return t
}

// cwrsiLibopus decodes a CWRS index into a pulse vector matching libopus
// celt/cwrs.c cwrsi(). Unlike the older direct V-based implementation, the
// libopus codebook order is defined in terms of U(N,K), so the exact same
// branch structure is used here.
func cwrsiLibopus(n, k int, index uint32) []int32 {
	return cwrsiLibopusInto(make([]int32, n), n, k, index)
}

// maxPVQN is the widest CELT band (eBands[21]-eBands[20] bins at LM=3), the
// largest vector cwrsi and the Hadamard reorders handle in practice.
const maxPVQN = 176

// cwrsiLibopusInto is cwrsiLibopus writing the n-entry pulse vector into y.
func cwrsiLibopusInto(y []int32, n, k int, index uint32) []int32 {
	y = y[:n]
	if n >= 2 && pvqURowsCover(n, k) {
		cwrsiRows(y, k, index)
		return y
	}
	return cwrsiWide(y, n, k, index)
}

// cwrsiWide is cwrsiLibopusInto for any codebook size.
func cwrsiWide(y []int32, n, k int, index uint32) []int32 {
	clear(y)
	i := uint64(index)
	pos := 0
	for n > 2 {
		var p uint64
		if k >= n {
			p = pvqUOrdered(n, k+1)
			s := 0
			if i >= p {
				s = -1
				i -= p
			}
			k0 := k
			q := pvqUOrdered(n, n)
			if q > i {
				k = n
				if uint(n) < pvqUTableLarge && uint(n) <= pvqUTableSmall {
					// U(k, n) for k < n is the table's column n.
					for {
						k--
						p = uint64(pvqUTable[k][n])
						if p <= i {
							break
						}
					}
				} else {
					for {
						k--
						p = pvqUOrdered(k, n)
						if p <= i {
							break
						}
					}
				}
			} else if uint(n) < pvqUTableSmall && uint(k) < pvqUTableLarge {
				// U(n, k) for k >= n is the table's row n.
				row := &pvqUTable[n]
				for p = uint64(row[k]); p > i; p = uint64(row[k]) {
					k--
				}
			} else {
				for p = pvqUOrdered(n, k); p > i; p = pvqUOrdered(n, k) {
					k--
				}
			}
			i -= p
			y[pos] = int32((k0 - k + s) ^ s)
		} else {
			p = pvqUOrdered(k, n)
			q := pvqUOrdered(k+1, n)
			if p <= i && i < q {
				i -= p
				y[pos] = 0
			} else {
				s := 0
				if i >= q {
					s = -1
					i -= q
				}
				k0 := k
				if uint(n) < pvqUTableLarge && uint(k) <= pvqUTableSmall {
					// k < n here: U(k, n) is the table's column n.
					for {
						k--
						p = uint64(pvqUTable[k][n])
						if p <= i {
							break
						}
					}
				} else {
					for {
						k--
						p = pvqUOrdered(k, n)
						if p <= i {
							break
						}
					}
				}
				i -= p
				y[pos] = int32((k0 - k + s) ^ s)
			}
		}
		pos++
		n--
	}

	p := uint64(2*k + 1)
	s := 0
	if i >= p {
		s = -1
		i -= p
	}
	k0 := k
	k = int((i + 1) >> 1)
	if k != 0 {
		i -= uint64(2*k - 1)
	}
	y[pos] = int32((k0 - k + s) ^ s)
	pos++

	s = -int(i)
	y[pos] = int32((k + s) ^ s)
	return y
}
