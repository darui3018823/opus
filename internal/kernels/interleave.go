package kernels

// Interleave is the inverse of Deinterleave: it takes stride contiguous rows
// of n = len(src)/stride values in src and writes them interleaved to dst,
//
//	dst[i*stride+k] = src[k*n+i].
//
// len(src) must be divisible by stride.
func Interleave(dst, src []float32, stride int) {
	if stride <= 0 || len(src)%stride != 0 {
		panic("kernels: bad interleaving stride")
	}
	dst = dst[:len(src)]
	n := len(src) / stride
	interleaveGeneric(dst, src, stride, interleaveArch(dst, src, stride, n))
}

// interleaveGeneric writes the values of element i for i >= from of every row.
func interleaveGeneric(dst, src []float32, stride, from int) {
	n := len(src) / stride
	for i := from; i < n; i++ {
		out := dst[i*stride : (i+1)*stride]
		for k := range out {
			out[k] = src[k*n+i]
		}
	}
}
