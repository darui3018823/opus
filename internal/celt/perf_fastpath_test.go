package celt

import (
	"math"
	"math/rand"
	"testing"
)

func TestTransientBackwardExact(t *testing.T) {
	r := rand.New(rand.NewSource(17))
	for _, n := range []int{120, 180, 300, 540, 541, 543} {
		origA := make([]float32, n)
		origB := make([]float32, n)
		for i := range origA {
			origA[i] = float32(r.Float64() * 1000)
			origB[i] = float32(r.Float64() * 1000)
		}
		ref := func(in []float32) ([]float32, float32) {
			out := append([]float32(nil), in...)
			var mem, maxE float32
			for i := len(out) - 1; i >= 0; i-- {
				mem = out[i] + float32(float32(0.875)*mem)
				v := float32(0.125) * mem
				out[i] = v
				if v > maxE {
					maxE = v
				}
			}
			return out, maxE
		}
		wantA, wantMaxA := ref(origA)
		wantB, wantMaxB := ref(origB)

		got1 := append([]float32(nil), origA...)
		gotMax1 := transientBackward1(got1)
		if math.Float32bits(gotMax1) != math.Float32bits(wantMaxA) {
			t.Fatalf("n=%d backward1 max got=%v want=%v", n, gotMax1, wantMaxA)
		}
		for i := 0; i < n; i += 4 {
			if math.Float32bits(got1[i]) != math.Float32bits(wantA[i]) {
				t.Fatalf("n=%d backward1[%d] got=%v want=%v", n, i, got1[i], wantA[i])
			}
		}

		gotA := append([]float32(nil), origA...)
		gotB := append([]float32(nil), origB...)
		gotMaxA, gotMaxB := transientBackward2(gotA, gotB)
		if math.Float32bits(gotMaxA) != math.Float32bits(wantMaxA) || math.Float32bits(gotMaxB) != math.Float32bits(wantMaxB) {
			t.Fatalf("n=%d backward2 max got=(%v,%v) want=(%v,%v)", n, gotMaxA, gotMaxB, wantMaxA, wantMaxB)
		}
		for i := 0; i < n; i += 4 {
			if math.Float32bits(gotA[i]) != math.Float32bits(wantA[i]) || math.Float32bits(gotB[i]) != math.Float32bits(wantB[i]) {
				t.Fatalf("n=%d backward2[%d] mismatch", n, i)
			}
		}
	}
}

func TestSilkResamplerDown2HPExact(t *testing.T) {
	refDown2HP := func(S *[3]float32, out, in []float32, inLen int) float32 {
		len2 := inLen / 2
		var hpEner float32
		s0, s1, s2 := S[0], S[1], S[2]
		for k := 0; k < len2; k++ {
			even, odd := in[2*k], in[2*k+1]
			X := float32(float32(0.6074371) * (even - s0))
			sum := s0 + X
			s0 = even + X
			X = float32(float32(0.15063) * (odd - s1))
			out32 := (sum + s1) + X
			s1 = odd + X
			X = float32(float32(0.15063) * (-odd - s2))
			out32HP := (sum + s2) + X
			s2 = -odd + X
			hpEner += float32(out32HP * out32HP)
			out[k] = float32(float32(0.5) * out32)
		}
		S[0], S[1], S[2] = s0, s1, s2
		return hpEner
	}
	r := rand.New(rand.NewSource(31))
	var sGot, sWant [3]float32
	for block := 0; block < 10; block++ {
		in := make([]float32, 960)
		if block > 0 {
			for i := range in {
				in[i] = float32((r.Float64()*2 - 1) * 32768)
			}
		}
		outGot := make([]float32, 480)
		outWant := make([]float32, 480)
		hpGot := silkResamplerDown2HP(&sGot, outGot, in, len(in))
		hpWant := refDown2HP(&sWant, outWant, in, len(in))
		if math.Float32bits(hpGot) != math.Float32bits(hpWant) {
			t.Fatalf("block %d hpEner got=%v want=%v", block, hpGot, hpWant)
		}
		for i := range outGot {
			if math.Float32bits(outGot[i]) != math.Float32bits(outWant[i]) {
				t.Fatalf("block %d out[%d] got=%v want=%v", block, i, outGot[i], outWant[i])
			}
		}
		if sGot[0] != sWant[0] || sGot[1] != sWant[1] || sGot[2] != sWant[2] {
			t.Fatalf("block %d state got=%v want=%v", block, sGot, sWant)
		}
	}
}
