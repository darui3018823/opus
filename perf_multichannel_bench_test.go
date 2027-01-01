package opus

import (
	"fmt"
	"testing"
)

// Benchmarks for the multichannel layers: the work around the elementary
// codecs (PCM conversion, surround analysis, matrixing, channel mapping and
// multistream framing) for every public sample format.

type perfMCLayout struct {
	name     string
	channels int
	family   int
}

var perfMCLayouts = []perfMCLayout{
	{"surround51", 6, MappingFamilyVorbis},
	{"surround71", 8, MappingFamilyVorbis},
	{"discrete8", 8, MappingFamilyDiscrete},
	{"ambisonics16", 16, MappingFamilyAmbisonics},
	{"projection4", 4, MappingFamilyProjection},
	{"projection16", 16, MappingFamilyProjection},
	{"projection38", 38, MappingFamilyProjection},
}

type perfMCEncoder interface {
	Encode([]int16, int) ([]byte, error)
	Encode24([]int32, int) ([]byte, error)
	EncodeFloat32([]float32, int) ([]byte, error)
}

type perfMCDecoder interface {
	Decode([]byte, []int16) (int, error)
	Decode24([]byte, []int32) (int, error)
	DecodeFloat32([]byte) ([]float32, error)
	DecodePLC([]int16, int) (int, error)
	DecodeFECWithDuration([]byte, []int16, int) (int, error)
}

func (l perfMCLayout) codecs(b *testing.B) (perfMCEncoder, perfMCDecoder) {
	b.Helper()
	if l.family == MappingFamilyProjection {
		enc, err := NewProjectionEncoderWithProfile(48000, l.channels, l.family, ApplicationAudio, EncoderProfileLibopus)
		if err != nil {
			b.Fatal(err)
		}
		dec, err := NewProjectionDecoder(48000, l.channels, enc.Streams(), enc.CoupledStreams(), enc.DemixingMatrixBytes())
		if err != nil {
			b.Fatal(err)
		}
		return enc, dec
	}
	enc, err := NewSurroundEncoderWithProfile(48000, l.channels, l.family, ApplicationAudio, EncoderProfileLibopus)
	if err != nil {
		b.Fatal(err)
	}
	dec, err := NewSurroundDecoder(48000, l.channels, l.family)
	if err != nil {
		b.Fatal(err)
	}
	return enc, dec
}

func BenchmarkPerfMultichannel(b *testing.B) {
	for _, l := range perfMCLayouts {
		frames := perfMultichannelFrames(l.channels)
		for _, size := range []int{960, 120} {
			ints := make([][]int16, len(frames))
			floats := make([][]float32, len(frames))
			for i, f := range frames {
				floats[i] = f[:size*l.channels]
				ints[i] = make([]int16, size*l.channels)
				float32ToInt16(ints[i], floats[i])
			}
			name := fmt.Sprintf("%s/%d", l.name, size)
			b.Run("encode16/"+name, func(b *testing.B) {
				enc, _ := l.codecs(b)
				perfMCLoop(b, len(ints), func(i int) (err error) {
					perfPacketSink, err = enc.Encode(ints[i], size)
					return err
				})
			})
			b.Run("encodeFloat32/"+name, func(b *testing.B) {
				enc, _ := l.codecs(b)
				perfMCLoop(b, len(floats), func(i int) (err error) {
					perfPacketSink, err = enc.EncodeFloat32(floats[i], size)
					return err
				})
			})
			enc, _ := l.codecs(b)
			packets := make([][]byte, len(ints))
			for i := range ints {
				p, err := enc.Encode(ints[i], size)
				if err != nil {
					b.Fatal(err)
				}
				packets[i] = p
			}
			out := make([]int16, size*l.channels)
			out24 := make([]int32, size*l.channels)
			decode := func(kind string, run func(dec perfMCDecoder, i int) error) {
				b.Run(kind+"/"+name, func(b *testing.B) {
					_, dec := l.codecs(b)
					perfMCLoop(b, len(packets), func(i int) error { return run(dec, i) })
				})
			}
			decode("decode16", func(dec perfMCDecoder, i int) error {
				_, err := dec.Decode(packets[i], out)
				return err
			})
			decode("decode24", func(dec perfMCDecoder, i int) error {
				_, err := dec.Decode24(packets[i], out24)
				return err
			})
			decode("decodeFloat32", func(dec perfMCDecoder, i int) error {
				_, err := dec.DecodeFloat32(packets[i])
				return err
			})
			decode("plc", func(dec perfMCDecoder, i int) error {
				if _, err := dec.Decode(packets[i], out); err != nil {
					return err
				}
				_, err := dec.DecodePLC(out, size)
				return err
			})
			decode("fec", func(dec perfMCDecoder, i int) error {
				if _, err := dec.Decode(packets[i], out); err != nil {
					return err
				}
				_, err := dec.DecodeFECWithDuration(packets[(i+1)%len(packets)], out, size)
				return err
			})
		}
	}
}

// perfMCLoop runs one warm-up pass so that lazily grown buffers do not count.
func perfMCLoop(b *testing.B, frames int, run func(i int) error) {
	for i := 0; i < frames; i++ {
		if err := run(i); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := run(i % frames); err != nil {
			b.Fatal(err)
		}
	}
}
