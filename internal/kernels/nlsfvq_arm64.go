//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func nlsfVQErrors16NEON(errs *int64, target *int16, cb1Q8 *uint8, cb1WghtQ9 *int16, nEntries int)

//go:noescape
func nlsfVQErrors10NEON(errs *int64, target *int16, cb1Q8 *uint8, cb1WghtQ9 *int16, nEntries int)

func nlsfVQErrorsArch(errs []int64, target []int16, cb1Q8 []uint8, cb1WghtQ9 []int16, order int) bool {
	if !useNEON {
		return false
	}
	switch order {
	case 16:
		nlsfVQErrors16NEON(&errs[0], &target[0], &cb1Q8[0], &cb1WghtQ9[0], len(errs))
		return true
	case 10:
		nlsfVQErrors10NEON(&errs[0], &target[0], &cb1Q8[0], &cb1WghtQ9[0], len(errs))
		return true
	default:
		return false
	}
}
