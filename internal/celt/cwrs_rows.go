package celt

// pvqURows[a][b] is U(a,b) for b < 16, one cache line per a. At most one of
// the two arguments exceeds 14 in the codebooks CELT codes with 32 bits, so
// the index coders below find what they need in the row of the longer
// argument: while many pulses are left they walk column n, and once at most
// pvqURowsMaxK are left every position reads the single row n.
const (
	pvqURowsLarge = 256
	pvqURowsSmall = 16
	pvqURowsMaxK  = pvqURowsSmall - 2
)

var pvqURows = func() *[pvqURowsLarge][pvqURowsSmall]uint32 {
	t := new([pvqURowsLarge][pvqURowsSmall]uint32)
	for a := range t {
		for b := range t[a] {
			t[a][b] = uint32(celtPVQU(a, b))
		}
	}
	return t
}()

// pvqURowsCover reports whether every U(n',k') with n' <= n and k' <= k+1 is
// in pvqURows.
func pvqURowsCover(n, k int) bool {
	return min(n, k+1) < pvqURowsSmall && max(n, k+1) < pvqURowsLarge
}

// pvqV is min(V(n,k), 2^32-1), the size of the (n,k) codebook.
func pvqV(n, k int) uint32 {
	if uint(k) <= pvqURowsMaxK && uint(n) < pvqURowsLarge {
		row := &pvqURows[n]
		return uint32(min(uint64(row[k])+uint64(row[k+1]), cwrsMax))
	}
	return uint32(cwrsV(n, k))
}

// cwrsiRows decodes index i of the (len(y),k) codebook into y, as libopus
// cwrsi does, and returns the energy of the vector. It needs len(y) >= 2 and
// pvqURowsCover.
//
// With V(n,k) = U(n,k) + U(n,k+1), the indices from U(n,k+1) up are the
// vectors whose first element is negative, and the ones below split by the
// number of pulses the element leaves to the others: k' leaves
// U(n,k') <= i < U(n,k'+1).
func cwrsiRows(y []int32, k int, i uint32) int32 {
	t := pvqURows
	var yy int32
	n := len(y)
	pos := 0
	for ; n > 2 && k > pvqURowsMaxK; n-- {
		col := uint(n) % pvqURowsSmall
		var neg int32
		if q := t[uint(k+1)%pvqURowsLarge][col]; i >= q {
			i -= q
			neg = -1
		}
		k0 := k
		p := t[uint(k)%pvqURowsLarge][col]
		for p > i {
			k--
			p = t[uint(k)%pvqURowsLarge][col]
		}
		i -= p
		d := int32(k0 - k)
		y[pos] = (d ^ neg) - neg
		yy += d * d
		pos++
	}
	for ; n > 2; n-- {
		if k == 0 {
			clear(y[pos:])
			return yy
		}
		row := &t[uint(n)%pvqURowsLarge]
		p, q := row[uint(k)%pvqURowsSmall], row[uint(k+1)%pvqURowsSmall]
		if i-p < q-p { // p <= i && i < q
			i -= p
			y[pos] = 0
			pos++
			continue
		}
		var neg int32
		if i >= q {
			i -= q
			neg = -1
		}
		k0 := k
		for {
			k--
			p = row[uint(k)%pvqURowsSmall]
			if p <= i {
				break
			}
		}
		i -= p
		d := int32(k0 - k)
		y[pos] = (d ^ neg) - neg
		yy += d * d
		pos++
	}
	// n == 2
	var neg int32
	if p := uint32(2*k + 1); i >= p {
		i -= p
		neg = -1
	}
	k0 := k
	k = int((i + 1) >> 1)
	if k != 0 {
		i -= uint32(2*k - 1)
	}
	d := int32(k0 - k)
	y[pos] = (d ^ neg) - neg
	yy += d * d
	// n == 1
	neg = -int32(i)
	y[pos+1] = (int32(k) + neg) ^ neg
	return yy + int32(k)*int32(k)
}

// icwrsRows is the inverse of cwrsiRows: the index of y, whose magnitudes
// sum to k.
func icwrsRows(y []int32, k int) uint32 {
	t := pvqURows
	var idx uint32
	n := len(y)
	pos := 0
	for ; n > 2 && k > pvqURowsMaxK; n-- {
		col := uint(n) % pvqURowsSmall
		neg := y[pos] >> 31
		idx += t[uint(k+1)%pvqURowsLarge][col] & uint32(neg)
		k -= int((y[pos] ^ neg) - neg)
		idx += t[uint(k)%pvqURowsLarge][col]
		pos++
	}
	for ; n > 2; n-- {
		if k == 0 {
			return idx
		}
		row := &t[uint(n)%pvqURowsLarge]
		neg := y[pos] >> 31
		idx += row[uint(k+1)%pvqURowsSmall] & uint32(neg)
		k -= int((y[pos] ^ neg) - neg)
		idx += row[uint(k)%pvqURowsSmall]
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
