package opus

import (
	"unsafe"

	"github.com/darui3018823/opus/internal/kernels"
)

// matrixBlock is the number of samples per channel the matrix products
// handle at a time, so that the planes of the smaller layouts stay in the
// first-level cache.
const matrixBlock = 256

// matrixScratch holds the work buffers of the projection matrix products.
// They run channel by channel on planar blocks: every output sample still
// adds its products in the order of the matrix columns, as libopus does, but
// a whole block of samples goes through the vector kernels at once.
type matrixScratch struct {
	cols    [][]float32 // the block's input channels
	unit    []bool      // cols[i] lies within [-1, 1]
	planes  []float32   // backs cols where the input is interleaved
	narrow  []float32
	rows    []float32
	product [matrixBlock]float32

	int32s []int32
	rows16 [matrixBlock / 4]uint64
	prod16 [matrixBlock / 4]uint64
	prod32 [matrixBlock]int32
	acc32  [matrixBlock]int32
}

// scanUnits notes which input channels hold only samples within [-1, 1].
func (s *matrixScratch) scanUnits() {
	s.unit = s.unit[:0]
	for _, x := range s.cols {
		s.unit = append(s.unit, kernels.WithinUnit(x))
	}
}

// mixRow sets dst to the sum over the input channels of scale*coefficient
// times the channel, accumulated in float32 from +0. coefs starts at the
// row's first coefficient and holds one every stride values.
func (s *matrixScratch) mixRow(dst []float32, coefs []int16, stride int, scale float32) {
	clear(dst)
	product := s.product[:len(dst)]
	for col, x := range s.cols {
		c := coefs[col*stride]
		if c == 0 && s.unit[col] {
			// Adding ±0 changes no sum that started from +0. An infinity
			// or a NaN would have to go through the product.
			continue
		}
		kernels.Scale(product, x, scale*float32(c))
		kernels.Sum32(dst, dst, product)
	}
}

// demixFloat is mapping_matrix_multiply_channel_out_float: each coded
// channel is accumulated into the output in float32.
func (d *ProjectionDecoder) demixFloat(out []float32, frames int) {
	s := &d.scratch
	s.rows = growFloat32s(s.rows, matrixBlock*d.channels)
	for from := 0; from < frames; from += matrixBlock {
		n := min(matrixBlock, frames-from)
		d.loadCoded(from, n)
		s.scanUnits()
		rows := s.rows[:n*d.channels]
		for row := 0; row < d.channels; row++ {
			s.mixRow(rows[row*n:(row+1)*n], d.demixing.data[row:], d.demixing.rows, 1.0/32768)
		}
		kernels.Interleave(out[from*d.channels:(from+n)*d.channels], rows, d.channels)
	}
}

// demixInt16 is mapping_matrix_multiply_channel_out_short: each coded sample
// (soft-clipped for a decoded packet) is quantized to int16 and
// (m*x + 16384) >> 15 is accumulated into the int16 output, which wraps
// rather than saturates.
func (d *ProjectionDecoder) demixInt16(pcm []int16, frames int) {
	s := &d.scratch
	acc, product := int16Lanes(&s.rows16), int16Lanes(&s.prod16)
	columns := d.demixedColumns()
	s.int32s = growInt32(s.int32s, matrixBlock*columns)
	for from := 0; from < frames; from += matrixBlock {
		n := min(matrixBlock, frames-from)
		d.loadCoded(from, n)
		for col, x := range s.cols {
			kernels.Float32ToInt16(product[:n], x)
			// x << 9
			kernels.ScaleInt16Q16(s.int32s[col*n:(col+1)*n], product[:n], 1<<25)
		}
		for row := 0; row < d.channels; row++ {
			clear(acc[:n])
			for col := range s.cols {
				x := s.int32s[col*n : (col+1)*n]
				m := d.demixing.data[col*d.demixing.rows+row]
				switch m {
				case 0:
				case -32768:
					// The product of two -32768 leaves the int16 range,
					// where GainToInt16 saturates.
					for i, v := range x {
						acc[i] += int16((-32768*(v>>9) + 16384) >> 15)
					}
				default:
					// ((x<<9 * m >> 16 >> 7) + 1) >> 1: the floors nest
					// to (m*x + 16384) >> 15.
					kernels.GainToInt16(product[:n], x, int32(m))
					addInt16Lanes(&s.rows16, &s.prod16, (n+3)/4)
				}
			}
			out := pcm[from*d.channels : (from+n)*d.channels]
			j := row
			for _, v := range acc[:n] {
				out[j] = v
				j += d.channels
			}
		}
	}
}

// int16Lanes views the words as int16 samples.
func int16Lanes(words *[matrixBlock / 4]uint64) *[matrixBlock]int16 {
	return (*[matrixBlock]int16)(unsafe.Pointer(words))
}

// addInt16Lanes adds the four int16 lanes of each of the first n words of b
// to a, wrapping within each lane.
func addInt16Lanes(a, b *[matrixBlock / 4]uint64, n int) {
	const high = 0x8000800080008000
	x, y := a[:n], b[:n]
	for i, v := range y {
		w := x[i]
		x[i] = (w&^high + v&^high) ^ (w^v)&high
	}
}

// demixInt24 is mapping_matrix_multiply_channel_out_int24: RES2INT24 per
// coded sample, int64 products and a wrapping int32 accumulator.
func (d *ProjectionDecoder) demixInt24(pcm []int32, frames int) {
	s := &d.scratch
	columns := d.demixedColumns()
	s.int32s = growInt32(s.int32s, matrixBlock*columns)
	for from := 0; from < frames; from += matrixBlock {
		n := min(matrixBlock, frames-from)
		d.loadCoded(from, n)
		s.scanUnits()
		for col, x := range s.cols {
			float32ToInt24(s.int32s[col*n:(col+1)*n], x)
		}
		acc, product := s.acc32[:n], s.prod32[:n]
		for row := 0; row < d.channels; row++ {
			clear(acc)
			for col := range s.cols {
				x := s.int32s[col*n : (col+1)*n]
				m := d.demixing.data[col*d.demixing.rows+row]
				switch {
				case m == 0:
				case s.unit[col]:
					// |x| <= 1<<23, so m*x >> 14 fits an int32; its last
					// rounding step is (m*x + 16384) >> 15.
					copy(product, x)
					kernels.ScaleQ16(product, int32(m)<<2)
					for i, v := range product {
						acc[i] += (v + 1) >> 1
					}
				default:
					for i, v := range x {
						acc[i] += int32((int64(m)*int64(v) + 16384) >> 15)
					}
				}
			}
			out := pcm[from*d.channels : (from+n)*d.channels]
			j := row
			for _, v := range acc {
				out[j] = v
				j += d.channels
			}
		}
	}
}

// demixedColumns is the number of coded channels that reach the output: the
// projection decoder's multistream layout maps output channel i to coded
// channel i, so only the first Channels() coded channels are demixed.
func (d *ProjectionDecoder) demixedColumns() int {
	return min(d.channels, d.demixing.cols)
}

// loadCoded points scratch.cols at samples from to from+n of the coded
// channels that are demixed.
func (d *ProjectionDecoder) loadCoded(from, n int) {
	s, ms := &d.scratch, d.multistream
	columns := d.demixedColumns()
	s.planes = growFloat32s(s.planes, 2*matrixBlock*ms.coupledStreams)
	s.cols = s.cols[:0]
	for stream := 0; len(s.cols) < columns; stream++ {
		pcm := ms.streamPCM[stream]
		if stream >= ms.coupledStreams {
			s.cols = append(s.cols, pcm[from:from+n])
			continue
		}
		pair := s.planes[2*matrixBlock*stream:][:2*n]
		kernels.Deinterleave(pair, pcm[2*from:2*(from+n)], 2)
		s.cols = append(s.cols, pair[:n], pair[n:])
	}
	s.cols = s.cols[:columns]
}

// multiplyPlanes is mapping_matrix_multiply_channel_in_float (the projection
// encoder's input mixing under the libopus policy) for a square matrix: each
// output channel is the float32 sum over the input channels of coefficient x
// sample, scaled by 1/32768. (The int16 variant gives the same values in the
// float build.) Output channel c is dst[c*frames:(c+1)*frames].
func (m *MappingMatrix) multiplyPlanes(dst []float32, input []float64, frames int, s *matrixScratch) {
	channels := m.cols
	s.narrow = growFloat32s(s.narrow, matrixBlock*channels)
	s.planes = growFloat32s(s.planes, matrixBlock*channels)
	for from := 0; from < frames; from += matrixBlock {
		n := min(matrixBlock, frames-from)
		narrow, planes := s.narrow[:n*channels], s.planes[:n*channels]
		kernels.Float64sToFloat32s(narrow, input[from*channels:(from+n)*channels])
		kernels.Deinterleave(planes, narrow, channels)
		s.cols = s.cols[:0]
		for col := 0; col < channels; col++ {
			s.cols = append(s.cols, planes[col*n:(col+1)*n])
		}
		s.scanUnits()
		for row := 0; row < m.rows; row++ {
			out := dst[row*frames+from:][:n]
			s.mixRow(out, m.data[row:], m.rows, 1)
			kernels.Scale(out, out, 1.0/32768)
		}
	}
}

func growInt32(buf []int32, n int) []int32 {
	if cap(buf) < n {
		return make([]int32, n)
	}
	return buf[:n]
}
