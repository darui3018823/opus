package kernels

const (
	// CWRSIRowsLarge and CWRSIRowsSmall match the dimensions of CELT's
	// pvqURows ([256][16]) and pvqUWide ([16][256]) lookup tables.
	CWRSIRowsLarge = 256
	CWRSIRowsSmall = 16
)

// CWRSI decodes the leading positions (n >= 5, and n == 4 when k > quadMaxK,
// while k > 1) of PVQ index i in the (len(y), k) codebook into y. rows holds
// U(n, k) for n < 256, k < 16 and wide holds U(n, k) for n < 16, k < 256;
// column 0 of every row must be 0 and each row strictly increasing over 0..k+1.
//
// It returns the number of decoded positions, remaining pulses, remaining
// index, and accumulated squared energy.
func CWRSI(y []int32, k int, i uint32, rows *[CWRSIRowsLarge][CWRSIRowsSmall]uint32, wide *[CWRSIRowsSmall][CWRSIRowsLarge]uint32, quadMaxK int) (pos, remK int, remI uint32, yy int32) {
	n := len(y)
	if n < 2 || k >= CWRSIRowsLarge-1 || min(n, k+1) >= CWRSIRowsSmall || max(n, k+1) >= CWRSIRowsLarge {
		panic("kernels: CWRSI dimensions out of table range")
	}
	if k <= 1 || n < 4 || (n == 4 && k <= quadMaxK) {
		return 0, k, i, 0
	}
	if p, rk, ri, e, ok := cwrsiArch(y, k, i, rows, wide, quadMaxK); ok {
		return p, rk, ri, e
	}
	return cwrsiGeneric(y, k, i, rows, wide, quadMaxK)
}

func cwrsiMaskGE(a, b uint32) int32 {
	return ^int32((int64(a) - int64(b)) >> 63)
}

func cwrsiGeneric(y []int32, k int, i uint32, rows *[CWRSIRowsLarge][CWRSIRowsSmall]uint32, wide *[CWRSIRowsSmall][CWRSIRowsLarge]uint32, quadMaxK int) (pos, remK int, remI uint32, yy int32) {
	n := len(y)
	for ; n >= CWRSIRowsSmall && k > 1; n-- {
		row := &rows[uint(n)%CWRSIRowsLarge]
		p, q := row[uint(k)%CWRSIRowsSmall], row[uint(k+1)%CWRSIRowsSmall]
		if i-p < q-p {
			i -= p
			y[pos] = 0
			pos++
			continue
		}
		neg := cwrsiMaskGE(i, q)
		i -= q & uint32(neg)
		d := int32(0)
		for {
			k--
			d++
			p = row[uint(k)%CWRSIRowsSmall]
			if p <= i {
				break
			}
		}
		i -= p
		y[pos] = (d ^ neg) - neg
		yy += d * d
		pos++
	}
	for ; n > 4 && k > 1; n-- {
		row := &wide[uint(n)%CWRSIRowsSmall]
		q := row[uint(k+1)%CWRSIRowsLarge]
		neg := cwrsiMaskGE(i, q)
		i -= q & uint32(neg)
		d := int32(0)
		p := row[uint(k)%CWRSIRowsLarge]
		for p > i {
			k--
			d++
			p = row[uint(k)%CWRSIRowsLarge]
		}
		i -= p
		y[pos] = (d ^ neg) - neg
		yy += d * d
		pos++
	}
	if n == 4 && k > quadMaxK && k > 1 {
		row := &wide[4]
		q := row[uint(k+1)%CWRSIRowsLarge]
		neg := cwrsiMaskGE(i, q)
		i -= q & uint32(neg)
		d := int32(0)
		p := row[uint(k)%CWRSIRowsLarge]
		for p > i {
			k--
			d++
			p = row[uint(k)%CWRSIRowsLarge]
		}
		i -= p
		y[pos] = (d ^ neg) - neg
		yy += d * d
		pos++
	}
	return pos, k, i, yy
}
