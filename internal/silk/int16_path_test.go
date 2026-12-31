package silk

import (
	"bytes"
	"math"
	"testing"

	"github.com/darui3018823/opus/internal/entcode"
)

func TestEncodeMultiInt16MatchesFloat(t *testing.T) {
	for _, rate := range []int{8000, 12000, 16000} {
		for _, ch := range []int{1, 2} {
			for _, frameMs := range []int{10, 20} {
				for _, complexity := range []int{0, 5, 10} {
					eF, err := NewEncoderWithFrameMs(rate, ch, frameMs)
					if err != nil {
						t.Fatal(err)
					}
					eI, err := NewEncoderWithFrameMs(rate, ch, frameMs)
					if err != nil {
						t.Fatal(err)
					}
					for _, e := range []*Encoder{eF, eI} {
						e.SetAPISampleRate(48000)
						_ = e.SetComplexity(complexity)
						_ = e.SetBitrate(16000 * ch)
					}

					frameSize := rate * frameMs / 1000
					nFrames := 1
					if frameMs == 20 {
						nFrames = 2
					}
					for pkt := range 6 {
						pcm16 := make([]int16, frameSize*ch*nFrames)
						pcmF := make([]float64, len(pcm16))
						for i := range pcm16 {
							tt := float64(pkt*len(pcm16)+i) / float64(rate*ch)
							v := 0.45*math.Sin(2*math.Pi*190*tt) + 0.15*math.Sin(2*math.Pi*570*tt+float64(i%ch)*0.5)
							pcm16[i] = Float2Int16Sample(v)
							pcmF[i] = float64(pcm16[i]) / 32768.0
						}
						encF := entcode.NewEncoder(512)
						encI := entcode.NewEncoder(512)
						if err := eF.EncodeMultiWithEncoder(encF, pcmF, nFrames); err != nil {
							t.Fatalf("rate=%d ch=%d ms=%d c=%d pkt=%d float: %v", rate, ch, frameMs, complexity, pkt, err)
						}
						if err := eI.EncodeMultiInt16WithEncoder(encI, pcm16, nFrames); err != nil {
							t.Fatalf("rate=%d ch=%d ms=%d c=%d pkt=%d int16: %v", rate, ch, frameMs, complexity, pkt, err)
						}
						encF.Flush()
						encI.Flush()
						if !bytes.Equal(encF.Bytes(), encI.Bytes()) || encF.GetRng() != encI.GetRng() {
							t.Fatalf("rate=%d ch=%d ms=%d c=%d pkt=%d mismatch: rng %#x != %#x",
								rate, ch, frameMs, complexity, pkt, encI.GetRng(), encF.GetRng())
						}
					}
				}
			}
		}
	}
}

func TestSilkFloat32ToShortArrayExact(t *testing.T) {
	in := []float32{
		0, float32(math.Copysign(0, -1)), 1e-30, -1e-30, 0.25, -0.25,
		0.5, -0.5, 1.5, -1.5, 2.5, -2.5, 3.5, -3.5,
		32766.5, 32767.0, 32767.5, 32768.0, 1e9,
		-32767.5, -32768.0, -32768.5, -1e9,
	}
	got := make([]int16, len(in))
	silkFloat32ToShortArray(got, in)
	for i, v := range in {
		want := silkFloat2Int16Even(float64(v))
		if got[i] != want {
			t.Errorf("in[%d]=%g: got %d, want %d", i, v, got[i], want)
		}
	}
}

func TestEncodeMultiStereoPlanarInt16MatchesInterleaved(t *testing.T) {
	for _, rate := range []int{8000, 16000} {
		for _, complexity := range []int{0, 5, 10} {
			eA, err := NewEncoderWithFrameMs(rate, 2, 20)
			if err != nil {
				t.Fatal(err)
			}
			eB, err := NewEncoderWithFrameMs(rate, 2, 20)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range []*Encoder{eA, eB} {
				e.SetAPISampleRate(48000)
				_ = e.SetComplexity(complexity)
				_ = e.SetBitrate(28000)
			}
			n := rate * 20 / 1000
			for pkt := range 6 {
				inter := make([]int16, 2*n)
				left := make([]int16, n)
				right := make([]int16, n)
				for i := range n {
					tt := float64(pkt*n+i) / float64(rate)
					left[i] = Float2Int16Sample(0.4*math.Sin(2*math.Pi*210*tt) + 0.1*math.Sin(2*math.Pi*630*tt))
					right[i] = Float2Int16Sample(0.35*math.Sin(2*math.Pi*210*tt+0.4) + 0.15*math.Sin(2*math.Pi*420*tt))
					inter[2*i] = left[i]
					inter[2*i+1] = right[i]
				}
				encA := entcode.NewEncoder(512)
				encB := entcode.NewEncoder(512)
				if err := eA.EncodeMultiInt16WithEncoder(encA, inter, 1); err != nil {
					t.Fatalf("interleaved: %v", err)
				}
				if err := eB.EncodeMultiStereoPlanarInt16WithEncoder(encB, left, right, 1); err != nil {
					t.Fatalf("planar: %v", err)
				}
				encA.Flush()
				encB.Flush()
				if !bytes.Equal(encA.Bytes(), encB.Bytes()) || encA.GetRng() != encB.GetRng() {
					t.Fatalf("rate=%d c=%d pkt=%d mismatch: rng %#x != %#x", rate, complexity, pkt, encB.GetRng(), encA.GetRng())
				}
			}
		}
	}
}
