package kernels

import (
	"math"
	"math/rand"
	"testing"
)

func randomNLSFSearch(intn func(int) int) (*NLSFSearch, *NLSFShape, int) {
	order := 3 + intn(NLSFMaxOrder-2)
	pred, ecIx, rates := make([]uint8, order), make([]int, order), make([]uint8, 72)
	for i := range rates {
		rates[i] = uint8(intn(256))
	}
	for i := range pred {
		pred[i], ecIx[i] = uint8(intn(256)), 9*intn(8)
	}
	shape := new(NLSFShape)
	shape.Set(pred, ecIx, rates)
	s := &NLSFSearch{StepQ16: 11796, InvStepQ6: 356, MuQ20: int32(intn(5000)), Limit: math.MaxInt64}
	if intn(2) == 0 {
		s.StepQ16, s.InvStepQ6 = 9830, 427
	}
	span, weight := 1+intn(3000), 1+intn(2000)
	if intn(8) == 0 {
		span, weight = 32768, 32768 // overflows
	}
	if intn(8) == 0 {
		weight = 1 // many equal costs
		for i := range rates {
			rates[i] = uint8(20 + 4*intn(2))
		}
		shape.Set(pred, ecIx, rates)
	}
	for i := 0; i < order; i++ {
		s.XQ10[i] = int16(intn(2*span) - span)
		s.WQ5[i] = int32(intn(weight))
	}
	return s, shape, order
}

func checkNLSFSearch(t *testing.T, intn func(int) int) {
	a, shape, order := randomNLSFSearch(intn)
	b := *a
	for pass := 0; pass < 3; pass++ {
		wantRD, want := nlsfSearchGeneric(&b, shape, order)
		rd, status := a.Run(shape, order)
		if wantStatus := max(0, -want); rd != wantRD || status != wantStatus {
			t.Fatalf("order %d limit %d: got %d status %d, want %d status %d", order, a.Limit, rd, status, wantRD, wantStatus)
		}
		if want < 0 {
			return
		}
		b.order, b.end = order, want
		got, ref := make([]int, order), make([]int, order)
		a.Path(got)
		b.Path(ref)
		for i := range got {
			if got[i] != ref[i] {
				t.Fatalf("order %d: path %v, want %v", order, got, ref)
			}
		}
		// Then with a limit that is just met, and one that is not.
		a.Limit = int64(rd) + 1 - int64(pass)
		b.Limit = a.Limit
	}
}

func TestNLSFSearchMatchesGeneric(t *testing.T) {
	withPaths(t, func(t *testing.T) {
		r := rand.New(rand.NewSource(61))
		for trial := 0; trial < 20000; trial++ {
			checkNLSFSearch(t, r.Intn)
		}
	})
}

func BenchmarkNLSFSearch(b *testing.B) {
	// Residuals of a few quantisation steps at order 16.
	r := rand.New(rand.NewSource(62))
	rates := make([]uint8, 9)
	for i := range rates {
		d := i - 4
		rates[i] = uint8(20 + 12*d*d)
	}
	pred, ecIx := make([]uint8, 16), make([]int, 16)
	for i := range pred {
		pred[i] = uint8(100 + r.Intn(100))
	}
	var shape NLSFShape
	shape.Set(pred, ecIx, rates)
	in := make([]NLSFSearch, 4096) // too many for the branch predictor to learn
	for i := range in {
		in[i] = NLSFSearch{StepQ16: 9830, InvStepQ6: 427, MuQ20: 3146, Limit: math.MaxInt64}
		for j := range 16 {
			in[i].XQ10[j] = int16(r.NormFloat64() * 150)
			in[i].WQ5[j] = int32(200 + r.Intn(1500))
		}
	}
	for i := range b.N {
		in[i%len(in)].Run(&shape, 16)
	}
}
