//go:build amd64 && !purego

package kernels

//go:noescape
func nlsfSearchAVX2(s *NLSFSearch, shape *NLSFShape, order int) (rd int32, best int)

func nlsfSearchArch(s *NLSFSearch, shape *NLSFShape, order int) (int32, int) {
	if useAVX2 {
		return nlsfSearchAVX2(s, shape, order)
	}
	return nlsfSearchGeneric(s, shape, order)
}
