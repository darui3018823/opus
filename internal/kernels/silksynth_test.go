package kernels

import (
	"math/rand"
	"slices"
	"testing"
)

func TestLPCSynthMatchesReference(t *testing.T) { runTrials(t, 120, 6000, checkLPCSynth) }

// lpcSynthReference is the loop of silk_decode_core in libopus's order.
func lpcSynthReference(s, res []int32, a []int16) {
	for i, r := range res {
		pred := int32(len(a) >> 1)
		for j, c := range a {
			pred += smulwb(s[SynthOrder+i-1-j], c)
		}
		s[SynthOrder+i] = addSat32(r, shl4Sat32(pred))
	}
}

// synthInput draws a sample: mostly codec-like, or with extreme set close to
// the limits, so that the saturations are reached.
func synthInput(r *rand.Rand, extreme bool) int32 {
	if extreme {
		return randInt32(r, r.Intn(2) == 0)
	}
	return int32(r.NormFloat64() * (1 << 24))
}

func checkLPCSynth(t *testing.T, r *rand.Rand, trial int) {
	order := []int{10, 16, 10, 16, r.Intn(SynthOrder + 1)}[trial%5]
	n := []int{40, 60, 80, r.Intn(100)}[r.Intn(4)]
	extreme := trial%3 == 0
	a := make([]int16, order)
	for i := range a {
		if a[i] = int16(r.Intn(8192) - 4096); extreme {
			a[i] = randInt16(r, r.Intn(2) == 0)
		}
	}
	got := make([]int32, SynthOrder+n+1)
	res := make([]int32, n)
	for i := range got[:SynthOrder] {
		got[i] = synthInput(r, extreme)
	}
	for i := range res {
		res[i] = synthInput(r, extreme)
	}
	got[SynthOrder+n] = 7
	want := slices.Clone(got)
	inPlace := slices.Clone(got)
	copy(inPlace[SynthOrder:], res)
	lpcSynthReference(want, res, a)
	LPCSynth(got, res, a)
	LPCSynth(inPlace, inPlace[SynthOrder:SynthOrder+n], a)
	if !slices.Equal(got, want) || !slices.Equal(inPlace, want) {
		t.Fatalf("trial %d order %d n %d a %v:\ngot     %v\ninplace %v\nwant    %v", trial, order, n, a, got, inPlace, want)
	}
}

func TestLTPSynthMatchesReference(t *testing.T) { runTrials(t, 122, 6000, checkLTPSynth) }

func checkLTPSynth(t *testing.T, r *rand.Rand, trial int) {
	lag, n := 3+r.Intn(30), []int{40, 60, 80, r.Intn(100)}[r.Intn(4)]
	extreme := trial%3 == 0
	s := make([]int32, lag+2+n+1)
	for i := range s {
		s[i] = synthInput(r, extreme)
	}
	exc := make([]int32, n)
	for i := range exc {
		exc[i] = synthInput(r, extreme)
	}
	var b [5]int16
	for i := range b {
		b[i] = randInt16(r, r.Intn(4) == 0)
	}
	got, want := make([]int32, n+1), make([]int32, n+1)
	got[n], want[n] = 7, 7
	wantS := slices.Clone(s)
	for i, e := range exc {
		pred := int32(2)
		for k, c := range b {
			pred += smulwb(wantS[i+4-k], c)
		}
		want[i] = e + pred<<1
		wantS[lag+2+i] = want[i] << 1
	}
	LTPSynth(s, exc, got, lag, &b)
	if !slices.Equal(got, want) || !slices.Equal(s, wantS) {
		t.Fatalf("trial %d lag %d n %d b %v:\ngot  %v\nwant %v", trial, lag, n, b, got, want)
	}
}

func TestSynthGainMatchesReference(t *testing.T) { runTrials(t, 123, 6000, checkSynthGain) }

func checkSynthGain(t *testing.T, r *rand.Rand, trial int) {
	n := r.Intn(100)
	src := make([]int32, n+1)
	for i := range src {
		src[i] = synthInput(r, trial%3 == 0)
	}
	g := randInt32(r, trial%5 == 0) >> r.Intn(20)
	got16, want16 := make([]int16, n+1), make([]int16, n+1)
	got16[n], want16[n] = 7, 7
	scaled := slices.Clone(src)
	for i, v := range src[:n] {
		scaled[i] = smulww(v, g)
		want16[i] = sat16(((scaled[i] >> 7) + 1) >> 1)
	}
	GainToInt16(got16, src[:n], g)
	ScaleQ16(src[:n], g)
	if !slices.Equal(got16, want16) || !slices.Equal(src, scaled) {
		t.Fatalf("trial %d n %d g %d:\ngot  %v %v\nwant %v %v", trial, n, g, got16, src, want16, scaled)
	}
}

func BenchmarkLTPSynth(b *testing.B) {
	s, exc, res := make([]int32, 182), make([]int32, 80), make([]int32, 80)
	taps := [5]int16{100, 2000, 6000, 3000, 200}
	for i := 0; i < b.N; i++ {
		LTPSynth(s, exc, res, 100, &taps)
	}
}

func BenchmarkGainToInt16(b *testing.B) {
	src, dst := make([]int32, 80), make([]int16, 80)
	for i := 0; i < b.N; i++ {
		GainToInt16(dst, src, 12345)
	}
}

func BenchmarkLPCSynth(b *testing.B) {
	r := rand.New(rand.NewSource(121))
	for _, order := range []int{10, 16} {
		a := make([]int16, order)
		for i := range a {
			a[i] = int16(r.Intn(400) - 200)
		}
		s := make([]int32, SynthOrder+80)
		res := make([]int32, 80)
		for i := range res {
			res[i] = int32(r.NormFloat64() * (1 << 20))
		}
		name := []string{"order10", "order16"}[(order-10)/6]
		b.Run(name+"/"+Features(), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				LPCSynth(s, res, a)
				copy(s[:SynthOrder], s[80:])
			}
		})
		b.Run(name+"/generic", func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				lpcSynthGeneric(s, res, a)
				copy(s[:SynthOrder], s[80:])
			}
		})
	}
}
