package kernels

// Deinterleave splits src, in which the values of stride rows alternate, into
// these rows, one after the other in dst: with n = len(src)/stride,
//
//	dst[k*n+i] = src[i*stride+k]
//
// len(src) must be divisible by stride.
func Deinterleave(dst, src []float32, stride int) {
	if stride <= 0 || len(src)%stride != 0 {
		panic("kernels: bad interleaving stride")
	}
	dst = dst[:len(src)]
	n := len(src) / stride
	deinterleaveGeneric(dst, src, stride, deinterleaveArch(dst, src, stride, n))
}

// deinterleaveGeneric handles the values from i = from of every row.
func deinterleaveGeneric(dst, src []float32, stride, from int) {
	n := len(src) / stride
	for k := 0; k < stride; k++ {
		row := dst[k*n+from : (k+1)*n]
		j := from*stride + k
		for i := range row {
			row[i] = src[j]
			j += stride
		}
	}
}
