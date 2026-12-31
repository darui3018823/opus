package kernels

// Inner products of one vector with several windows of another. A serial
// float sum advances once per addition latency however wide the machine is,
// so the kernels run many sums at once, one per lane, each in index order.

// LagProducts adds to each sums[k] the products of x with y at lags[k]:
//
//	sums[k] += x[i] * y[lags[k]+i], in order of i < len(x)
func LagProducts(x, y []float32, lags []int, sums []float32) {
	n := len(x)
	sums = sums[:len(lags)]
	if n == 0 || len(lags) == 0 {
		return
	}
	for _, lag := range lags {
		_ = y[lag:][:n]
	}
	done := lagProductsArch(x, y, lags, sums)
	if done < n {
		lagProductsGeneric(x[done:], y[done:], lags, sums)
	}
}

func lagProductsGeneric(x, y []float32, lags []int, sums []float32) {
	n := len(x)
	k := 0
	for ; k+4 <= len(lags); k += 4 {
		l, s := lags[k:k+4:k+4], sums[k:k+4:k+4]
		a, b, c, d := y[l[0]:][:n], y[l[1]:][:n], y[l[2]:][:n], y[l[3]:][:n]
		sa, sb, sc, sd := s[0], s[1], s[2], s[3]
		for i, v := range x {
			sa += float32(v * a[i])
			sb += float32(v * b[i])
			sc += float32(v * c[i])
			sd += float32(v * d[i])
		}
		s[0], s[1], s[2], s[3] = sa, sb, sc, sd
	}
	if k+2 <= len(lags) {
		a, b := y[lags[k]:][:n], y[lags[k+1]:][:n]
		sa, sb := sums[k], sums[k+1]
		for i, v := range x {
			sa += float32(v * a[i])
			sb += float32(v * b[i])
		}
		sums[k], sums[k+1] = sa, sb
		k += 2
	}
	if k < len(lags) {
		a := y[lags[k]:][:n]
		s := sums[k]
		for i, v := range x {
			s += float32(v * a[i])
		}
		sums[k] = s
	}
}

// lagGroup is how many lags the kernels take at once.
const lagGroup = 16

// lagPad copies up to lagGroup lags and sums, m of them, into full groups.
// The lanes beyond m repeat the first lag; their sums are dropped.
func lagPad(lags []int, sums []float32) (l [lagGroup]int, s [lagGroup]float32, m int) {
	m = copy(l[:], lags)
	copy(s[:], sums)
	for i := m; i < lagGroup; i++ {
		l[i] = l[0]
	}
	return l, s, m
}

// LagProducts64 adds to each sums[k] the float64 products of x with y at
// lag k, four samples at a time as silk_inner_product_FLP does: for g <
// groups and i = 4*g,
//
//	sums[k] += x[i]*y[k+i] + x[i+1]*y[k+i+1] + x[i+2]*y[k+i+2] + x[i+3]*y[k+i+3]
func LagProducts64(x, y []float32, groups int, sums []float64) {
	if groups <= 0 || len(sums) == 0 {
		return
	}
	if groups > len(x)/4 || len(y) < len(sums)-1 || 4*groups > len(y)-(len(sums)-1) {
		panic("kernels: lag products out of range")
	}
	x, y = x[:4*groups], y[:4*groups+len(sums)-1]
	done := lagProducts64Arch(x, y, groups, sums)
	lagProducts64Generic(x, y, sums, done)
}

func lagProducts64Generic(x, y []float32, sums []float64, from int) {
	for k := from; k < len(sums); k++ {
		w := y[k:][:len(x)]
		acc := sums[k]
		for i := 0; i+4 <= len(x); i += 4 {
			a, b := x[i:i+4:i+4], w[i:i+4:i+4]
			acc += float64(float64(a[0])*float64(b[0])) + float64(float64(a[1])*float64(b[1])) +
				float64(float64(a[2])*float64(b[2])) + float64(float64(a[3])*float64(b[3]))
		}
		sums[k] = acc
	}
}

// LPCResidual32 is silk_LPC_analysis_filter_FLP: with o = len(coef), for
// i < len(dst),
//
//	dst[i] = s[o+i] - (0 + coef[0]*s[o+i-1] + coef[1]*s[o+i-2] + ...)
//
// dst must not overlap s.
func LPCResidual32(dst, s, coef []float32) {
	if len(dst) == 0 {
		return
	}
	s = s[:len(coef)+len(dst)]
	done := 0
	if len(coef) > 0 {
		done = lpcResidual32Arch(dst, s, coef)
	}
	lpcResidual32Generic(dst, s, coef, done)
}

func lpcResidual32Generic(dst, s, coef []float32, from int) {
	order := len(coef)
	for i := from; i < len(dst); i++ {
		w := s[i:][:order+1]
		var pred float32
		for j, c := range coef {
			pred += float32(w[order-1-j] * c)
		}
		dst[i] = w[order] - pred
	}
}
