//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func nlsfSearchNEON(s *NLSFSearch, shape *NLSFShape, order int) (rd int32, best int)

func nlsfSearchArch(s *NLSFSearch, shape *NLSFShape, order int) (int32, int) {
	if useNEON {
		return nlsfSearchNEON(s, shape, order)
	}
	return nlsfSearchGeneric(s, shape, order)
}
