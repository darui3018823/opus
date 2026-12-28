package kernels

import (
	"math/rand"
	"testing"
)

func TestInputKernelsMatchScalar(t *testing.T) { runTrials(t, 95, 600, checkInput) }

func checkInput(t *testing.T, r *rand.Rand, trial int) {
	n := r.Intn(80)
	pcm32 := make([]float32, 2*n)
	fillFloat32(r, pcm32, trial%4 == 3)
	pcm := make([]float64, 2*n)
	for i, v := range pcm32 {
		pcm[i] = float64(v)
		if trial%4 == 0 {
			pcm[i] = r.NormFloat64() // rounds on conversion
		}
	}
	coef, tiny := float32(0.8500061035), float32(1e-30)
	mem := [2]float32{float32(r.NormFloat64()), float32(r.NormFloat64())}

	// Pre-emphasis.
	wantL, wantR := make([]float32, n+1), make([]float32, n+1)
	m := mem
	for i := 0; i < n; i++ {
		x, y := float32(float32(pcm[2*i])*32768), float32(float32(pcm[2*i+1])*32768)
		wantL[i], wantR[i] = x-m[0], y-m[1]
		m[0], m[1] = float32(coef*x), float32(coef*y)
	}
	gotL, gotR := make([]float32, n+1), make([]float32, n+1)
	got := PreEmphasisStereo(gotL[:n], gotR[:n], pcm, coef, mem)
	if i := sameSlices(gotL, wantL); i >= 0 {
		t.Fatalf("n %d: left[%d] = %v, want %v", n, i, gotL[i], wantL[i])
	}
	if i := sameSlices(gotR, wantR); i >= 0 {
		t.Fatalf("n %d: right[%d] = %v, want %v", n, i, gotR[i], wantR[i])
	}
	if i := sameSlices(got[:], m[:]); i >= 0 {
		t.Fatalf("n %d: stereo memory %v, want %v", n, got, m)
	}
	mono := make([]float64, n)
	for i := range mono {
		mono[i] = pcm[2*i]
	}
	clear(gotL)
	if g := PreEmphasis(gotL[:n], mono, coef, mem[0]); !sameBits(g, m[0]) {
		t.Fatalf("n %d: mono memory %v, want %v", n, g, m[0])
	}
	if i := sameSlices(gotL, wantL); i >= 0 {
		t.Fatalf("n %d: mono[%d] = %v, want %v", n, i, gotL[i], wantL[i])
	}

	// Stereo energies.
	var want [3]float32
	for i := 0; i+3 < n; i += 4 {
		var part [3]float32
		for k := 0; k < 4; k++ {
			x, y := float32(pcm[2*(i+k)]), float32(pcm[2*(i+k)+1])
			p := [3]float32{float32(x * x), float32(y * y), float32(x * y)}
			for j := range part {
				if k == 0 {
					part[j] = p[j]
				} else {
					part[j] += p[j]
				}
			}
		}
		for j := range want {
			want[j] += part[j]
		}
	}
	var sums [3]float32
	sums[0], sums[1], sums[2] = StereoEnergies(pcm)
	if i := sameSlices(sums[:], want[:]); i >= 0 {
		t.Fatalf("n %d: energies %v, want %v", n, sums, want)
	}

	// DC rejection, out of place and in place.
	coef = 0.00039375
	rest := float32(1 - coef)
	wantOut := make([]float64, 2*n)
	m = mem
	for i := range wantOut {
		x := float32(pcm[i])
		wantOut[i] = float64(float32(x - m[i&1]))
		m[i&1] = float32(float32(coef*x)+tiny) + float32(rest*m[i&1])
	}
	out := make([]float64, 2*n)
	for pass := 0; pass < 2; pass++ {
		if pass == 1 {
			copy(out, pcm)
			got = DCRejectStereo(out, out, coef, tiny, mem)
		} else {
			got = DCRejectStereo(out, pcm, coef, tiny, mem)
		}
		for i := range out {
			if !sameBits(float32(out[i]), float32(wantOut[i])) {
				t.Fatalf("n %d pass %d: dc[%d] = %v, want %v", n, pass, i, out[i], wantOut[i])
			}
		}
		if i := sameSlices(got[:], m[:]); i >= 0 {
			t.Fatalf("n %d: dc memory %v, want %v", n, got, m)
		}
	}
}

func TestInputFiltersMatchScalar(t *testing.T) { runTrials(t, 98, 600, checkInputFilters) }

func checkInputFilters(t *testing.T, r *rand.Rand, trial int) {
	src := make([]float64, 2*r.Intn(60)+r.Intn(2))
	for i := range src {
		src[i] = r.NormFloat64()
	}
	g := float32(r.NormFloat64())
	got := append([]float64{}, src...)
	Gain64(got, g)
	for i, v := range src {
		if want := float64(g * float32(v)); got[i] != want {
			t.Fatalf("gain n %d: [%d] = %v, want %v", len(src), i, got[i], want)
		}
	}

	src = src[:len(src)&^1]
	b := [3]float32{r.Float32(), -2 * r.Float32(), r.Float32()}
	a := [2]float32{-1.9 * r.Float32(), 0.9 * r.Float32()}
	const tiny = float32(1e-30)
	var s, wantS [4]float32
	for i := range s {
		s[i] = float32(r.NormFloat64())
	}
	wantS = s
	want := make([]float64, len(src))
	for i := range src {
		s0, s1 := &wantS[i&1], &wantS[2+i&1]
		x := float32(src[i])
		y := *s0 + float32(b[0]*x)
		*s0 = float32(*s1-float32(y*a[0])) + float32(b[1]*x)
		*s1 = float32(float32(-y*a[1])+float32(b[2]*x)) + tiny
		want[i] = float64(y)
	}
	dst := make([]float64, len(src))
	if trial%2 == 0 {
		dst = src // in place
	}
	BiquadStereo(dst, src, b, a, tiny, &s)
	for i := range want {
		if dst[i] != want[i] {
			t.Fatalf("biquad n %d: [%d] = %v, want %v", len(src), i, dst[i], want[i])
		}
	}
	if i := sameSlices(s[:], wantS[:]); i >= 0 {
		t.Fatalf("biquad n %d: state %v, want %v", len(src), s, wantS)
	}

	// Mono biquad, out of place and in place, including non-multiples of 4.
	monoSrc := make([]float64, r.Intn(80))
	for i := range monoSrc {
		monoSrc[i] = r.NormFloat64()
	}
	sMono := [2]float32{float32(r.NormFloat64()), float32(r.NormFloat64())}
	wantMonoS := sMono
	wantMono := make([]float64, len(monoSrc))
	for i, v := range monoSrc {
		x := float32(v)
		y := float32(wantMonoS[0] + float32(b[0]*x))
		wantMonoS[0] = float32(float32(wantMonoS[1]-float32(y*a[0])) + float32(b[1]*x))
		wantMonoS[1] = float32(float32(float32(-y*a[1])+float32(b[2]*x)) + tiny)
		wantMono[i] = float64(y)
	}
	monoDst := make([]float64, len(monoSrc))
	if trial%2 == 1 {
		monoDst = monoSrc
	}
	BiquadMono(monoDst, monoSrc, b, a, tiny, &sMono)
	for i := range wantMono {
		if !sameBits(float32(monoDst[i]), float32(wantMono[i])) {
			t.Fatalf("biquadMono n %d: [%d] = %v, want %v", len(monoSrc), i, monoDst[i], wantMono[i])
		}
	}
	if i := sameSlices(sMono[:], wantMonoS[:]); i >= 0 {
		t.Fatalf("biquadMono n %d: state %v, want %v", len(monoSrc), sMono, wantMonoS)
	}
}
