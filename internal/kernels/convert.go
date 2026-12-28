package kernels

import (
	"bytes"
	"math"
	"unsafe"
)

// Float64sToFloat32s sets dst[i] = float32(src[i]) for i < len(src).
func Float64sToFloat32s(dst []float32, src []float64) {
	dst = dst[:len(src)]
	done := f64to32Arch(dst, src)
	for i := done; i < len(src); i++ {
		dst[i] = float32(src[i])
	}
}

// Float32sToFloat64s sets dst[i] = float64(src[i]) for i < len(src).
func Float32sToFloat64s(dst []float64, src []float32) {
	dst = dst[:len(src)]
	done := f32to64Arch(dst, src)
	for i := done; i < len(src); i++ {
		dst[i] = float64(src[i])
	}
}

// Float64sToInt16s sets dst[i] to float32(src[i])*scale for i < len(src),
// rounded to the nearest integer, ties to even, and saturated.
func Float64sToInt16s(dst []int16, src []float64, scale float32) {
	dst = dst[:len(src)]
	for i := f64toI16Arch(dst, src, scale); i < len(src); i++ {
		v := int32(math.RoundToEven(float64(float32(src[i]) * scale)))
		dst[i] = int16(min(max(v, -32768), 32767))
	}
}

// HasComb reports whether the comb filter and the conversions around it
// have vector versions on this CPU.
func HasComb() bool { return hasFFT() }

// EqualBits reports whether a and b hold the same bits.
func EqualBits(a, b []float32) bool {
	return bytes.Equal(rawBytes(a), rawBytes(b))
}

func rawBytes(x []float32) []byte {
	return unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(x))), 4*len(x))
}
