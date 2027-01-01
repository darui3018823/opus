package kernels

import (
	"math/rand"
	"slices"
	"testing"
)

func TestSilkExcitationMatchesReference(t *testing.T) { runTrials(t, 126, 4000, checkSilkExcitation) }

func checkSilkExcitation(t *testing.T, r *rand.Rand, trial int) {
	n := r.Intn(100)
	pulses := make([]int16, n)
	for i := range pulses {
		switch trial % 3 {
		case 0:
			pulses[i] = randInt16(r, r.Intn(2) == 0)
		case 1:
			pulses[i] = int16(r.Intn(5) - 2)
		default:
			pulses[i] = int16(r.Intn(8) / 7)
		}
	}
	offset, seed := randInt32(r, trial%7 == 0), randInt32(r, false)
	got, want := make([]int32, n+1), make([]int32, n+1)
	got[n], want[n] = 7, 7
	wantSeed := seed
	for i, p := range pulses {
		wantSeed = 196314165*wantSeed + 907633515
		e := int32(p) << 14
		if p > 0 {
			e -= 1280
		} else if p < 0 {
			e += 1280
		}
		e += offset
		if wantSeed < 0 {
			e = -e
		}
		want[i] = e
		wantSeed += int32(p)
	}
	gotSeed := SilkExcitation(got[:n], pulses, offset, seed)
	if gotSeed != wantSeed || !slices.Equal(got, want) {
		t.Fatalf("trial %d n %d offset %d seed %d: seed %d want %d\ngot  %v\nwant %v", trial, n, offset, seed, gotSeed, wantSeed, got, want)
	}
}

func TestStereoMSToLRMatchesReference(t *testing.T) { runTrials(t, 127, 4000, checkStereoMSToLR) }

func checkStereoMSToLR(t *testing.T, r *rand.Rand, trial int) {
	n := r.Intn(170)
	mid, side := make([]int16, n+2), make([]int16, n+2)
	for i := range mid {
		mid[i], side[i] = randInt16(r, trial%3 == 0), randInt16(r, trial%3 == 0)
	}
	var pred, delta [2]int32
	for k := range pred {
		pred[k], delta[k] = int32(r.Intn(55000)-27500), int32(r.Intn(401)-200)
		if trial%5 == 0 {
			delta[k] = 0
		}
	}
	gotL, gotR := make([]int16, n+1), make([]int16, n+1)
	gotL[n], gotR[n] = 7, 7
	wantL, wantR := slices.Clone(gotL), slices.Clone(gotR)
	for i := 0; i < n; i++ {
		// libopus silk/stereo_MS_to_LR.c: silk_SMLAWB truncates predictors to int16.
		p0 := int64(int16(pred[0] + int32(i+1)*delta[0]))
		p1 := int64(int16(pred[1] + int32(i+1)*delta[1]))
		m := int64(mid[i+1])
		sum := int64(side[i+1])<<8 + (((int64(mid[i])+int64(mid[i+2])+2*m)<<9)*p0)>>16 + ((m<<11)*p1)>>16
		s := int64(sat16(int32((sum + 128) >> 8)))
		wantL[i], wantR[i] = sat16(int32(m+s)), sat16(int32(m-s))
	}
	StereoMSToLR(gotL[:n], gotR, mid, side, pred, delta)
	if !slices.Equal(gotL, wantL) || !slices.Equal(gotR, wantR) {
		t.Fatalf("trial %d n %d pred %v delta %v:\ngot  %v %v\nwant %v %v", trial, n, pred, delta, gotL, gotR, wantL, wantR)
	}
}

func BenchmarkSilkExcitation(b *testing.B) {
	exc, pulses := make([]int32, 320), make([]int16, 320)
	b.Run(Features(), func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			SilkExcitation(exc, pulses, 100, 1)
		}
	})
	b.Run("generic", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			silkExcitationGeneric(exc, pulses, 100, 1)
		}
	})
}

func BenchmarkStereoMSToLR(b *testing.B) {
	l, r, m, s := make([]int16, 320), make([]int16, 320), make([]int16, 322), make([]int16, 322)
	pred, delta := [2]int32{1000, 2000}, [2]int32{3, 4}
	b.Run(Features(), func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			StereoMSToLR(l, r, m, s, pred, delta)
		}
	})
	b.Run("generic", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			stereoMSToLRGeneric(l, r, m, s, pred, delta, 0)
		}
	})
}
