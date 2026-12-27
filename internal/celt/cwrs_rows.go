package celt

import "github.com/darui3018823/opus/internal/kernels"

// The PVQ index coders need U(n,k) and U(n,k+1) of codebooks with at most
// 2^32-1 vectors. There at most one of n and k+1 exceeds 15 and neither
// reaches 256, so two tables hold everything, with one row per n: positions
// with 16 or more elements left use a 16-entry row of pvqURows (one cache
// line), the later ones a row of pvqUWide.
const (
	pvqURowsLarge = 256
	pvqURowsSmall = 16
	pvqURowsMaxK  = pvqURowsSmall - 2
)

var (
	pvqURows = func() *[pvqURowsLarge][pvqURowsSmall]uint32 {
		t := new([pvqURowsLarge][pvqURowsSmall]uint32)
		for n := range t {
			for k := range t[n] {
				t[n][k] = uint32(celtPVQU(n, k))
			}
		}
		return t
	}()
	pvqUWide = func() *[pvqURowsSmall][pvqURowsLarge]uint32 {
		t := new([pvqURowsSmall][pvqURowsLarge]uint32)
		for n := range t {
			for k := range t[n] {
				t[n][k] = uint32(celtPVQU(n, k))
			}
		}
		return t
	}()
)

// pvqURowsCover reports whether every U(n',k') with n' <= n and k' <= k+1 is
// in the tables.
func pvqURowsCover(n, k int) bool {
	return min(n, k+1) < pvqURowsSmall && max(n, k+1) < pvqURowsLarge
}

// pvqV is min(V(n,k), 2^32-1), the size of the (n,k) codebook. The dense
// table serves every CELT codebook, so a decode does not call celtPVQU on
// each band.
func pvqV(n, k int) uint32 {
	if uint(k) <= pvqURowsMaxK && uint(n) < pvqURowsLarge {
		row := &pvqURows[n]
		return uint32(min(uint64(row[k])+uint64(row[k+1]), cwrsMax))
	}
	if uint(n) < pvqURowsSmall && uint(k) < pvqURowsLarge-1 {
		row := &pvqUWide[n]
		return uint32(min(uint64(row[k])+uint64(row[k+1]), cwrsMax))
	}
	if uint(n) < pvqUTableSmall && uint(k) < pvqUTableLarge-1 {
		var a, b uint32
		if n <= k {
			a, b = pvqUTable[n][k], pvqUTable[n][k+1]
		} else {
			a, b = pvqUTable[k][n], pvqUTable[k+1][n]
		}
		return uint32(min(uint64(a)+uint64(b), cwrsMax))
	}
	return uint32(cwrsV(n, k))
}

// pvqQuads holds the decoded vectors of the (4,k) codebooks for k up to
// pvqQuadMaxK, the one for k from pvqQuadBase[k] on: the elements in 6 bits
// each, and the energy in the top 8. Most bands end in one of them, and the
// lookup saves the search, with its unpredictable branches, of three
// positions.
const pvqQuadMaxK = 8

var pvqQuadBase, pvqQuads = func() (base [pvqQuadMaxK + 1]uint32, quads []uint32) {
	for k := range base {
		base[k] = uint32(len(quads))
		for i := range uint32(cwrsV(4, k)) {
			var y [4]int32
			cwrsiWide(y[:], 4, k, i)
			var e, yy uint32
			for j, v := range y {
				e |= uint32(v&63) << (6 * j)
				yy += uint32(v * v)
			}
			quads = append(quads, e|yy<<24)
		}
	}
	return
}()

// maskGE is -1 if a >= b and 0 otherwise.
func maskGE(a, b uint32) int32 {
	return ^int32((int64(a) - int64(b)) >> 63)
}

// unpackQuad writes the (4,k) vector with index i from pvqQuads into y and
// returns its energy.
func unpackQuad(y []int32, k int, i uint32) int32 {
	e := pvqQuads[pvqQuadBase[k]+i]
	y[0] = int32(e<<26) >> 26
	y[1] = int32(e<<20) >> 26
	y[2] = int32(e<<14) >> 26
	y[3] = int32(e<<8) >> 26
	return int32(e >> 24)
}

// cwrsiRows decodes index i of the (len(y),k) codebook into y, as libopus
// cwrsi does, and returns the energy of the vector. It needs len(y) >= 2 and
// pvqURowsCover.
//
// With V(n,k) = U(n,k) + U(n,k+1), the indices from U(n,k+1) up are the
// vectors whose first element is negative, and the ones below split by the
// number of pulses the element leaves to the others: k' leaves
// U(n,k') <= i < U(n,k'+1). Signs are random, so they are computed without
// a branch.
func cwrsiRows(y []int32, k int, i uint32) int32 {
	n := len(y)
	var pos int
	var yy int32
	if n >= 4 {
		if n == 4 && k > 1 && k <= pvqQuadMaxK {
			return unpackQuad(y[:4], k, i)
		}
		if k > 1 && (n > 4 || k > pvqQuadMaxK) {
			pos, k, i, yy = kernels.CWRSI(y, k, i, pvqURows, pvqUWide, pvqQuadMaxK)
			n -= pos
		}
	}
	if n == 4 && k > 1 && k <= pvqQuadMaxK {
		return yy + unpackQuad(y[pos:][:4], k, i)
	}
	if n == 3 && k > 1 {
		// U(3,k) = 2k^2-2k+1 for k > 0, so a square root finds the pulses
		// left: many of them are possible here.
		row := &pvqUWide[3]
		q := row[uint(k+1)%pvqURowsLarge]
		neg := maskGE(i, q)
		i -= q & uint32(neg)
		left := (isqrt32(max(2*i, 1)-1) + 1) >> 1
		i -= row[uint(left)%pvqURowsLarge]
		d := int32(k - left)
		k = left
		y[pos] = (d ^ neg) - neg
		yy += d * d
		pos++
		n--
	}
	if k <= 1 {
		y = y[pos:]
		clear(y)
		if k == 1 {
			// The 2n vectors with one pulse are +1 at 0, 1, ..., n-1, then
			// -1 at n-1, ..., 0.
			neg := maskGE(i, uint32(n))
			y[(i^uint32(neg))+uint32(2*n)&uint32(neg)] = neg | 1
			yy++
		}
		return yy
	}
	// n == 2
	q := uint32(2*k + 1)
	neg := maskGE(i, q)
	i -= q & uint32(neg)
	left := int((i + 1) >> 1)
	if left != 0 {
		i -= uint32(2*left - 1)
	}
	d := int32(k - left)
	y[pos] = (d ^ neg) - neg
	yy += d * d
	// n == 1
	neg = -int32(i)
	y[pos+1] = (int32(left) + neg) ^ neg
	return yy + int32(left)*int32(left)
}

// icwrsRows is the inverse of cwrsiRows: the index of y, whose magnitudes
// sum to k.
func icwrsRows(y []int32, k int) uint32 {
	var idx uint32
	n := len(y)
	pos := 0
	for ; n >= pvqURowsSmall; n-- {
		if k == 0 {
			return idx
		}
		row := &pvqURows[uint(n)%pvqURowsLarge]
		neg := y[pos] >> 31
		idx += row[uint(k+1)%pvqURowsSmall] & uint32(neg)
		k -= int((y[pos] ^ neg) - neg)
		idx += row[uint(k)%pvqURowsSmall]
		pos++
	}
	// Without pulses left the terms are zero, which costs less than a branch
	// that ends the loop.
	for ; n > 2; n-- {
		row := &pvqUWide[uint(n)%pvqURowsSmall]
		neg := y[pos] >> 31
		idx += row[uint(k+1)%pvqURowsLarge] & uint32(neg)
		k -= int((y[pos] ^ neg) - neg)
		idx += row[uint(k)%pvqURowsLarge]
		pos++
	}
	// n == 2
	a, b := y[pos], y[pos+1]
	neg := a >> 31
	idx += uint32(2*k+1) & uint32(neg)
	k -= int((a ^ neg) - neg)
	if k != 0 {
		idx += uint32(2*k - 1)
	}
	return idx + uint32(b)>>31
}
