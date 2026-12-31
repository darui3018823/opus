package kernels

import (
	"math"
	"math/rand"
	"testing"
)

func TestLTPResidual32MatchesDefinition(t *testing.T) { runTrials(t, 81, 400, checkLTPResidual32) }

func checkLTPResidual32(t *testing.T, r *rand.Rand, trial int) {
	n := r.Intn(130)
	x, past := make([]float32, n), make([]float32, n+4)
	fillFloat32(r, x, trial%4 == 0)
	fillFloat32(r, past, trial%4 == 1)
	var b [5]float32
	fillFloat32(r, b[:], false)
	gain := float32(r.NormFloat64())
	got, want := make([]float32, n+1), make([]float32, n+1)
	got[n], want[n] = 7, 7
	for i := range x {
		v := x[i]
		for j, c := range b {
			v -= float32(c * past[i+4-j])
		}
		want[i] = v * gain
	}
	LTPResidual32(got[:n], x, past, &b, gain)
	if sameSlices(got, want) >= 0 {
		t.Fatalf("trial %d n %d: got %v want %v", trial, n, got, want)
	}
}

func TestDecimateFoldMatchesDefinition(t *testing.T) { runTrials(t, 82, 400, checkDecimateFold) }

func checkDecimateFold(t *testing.T, r *rand.Rand, trial int) {
	order := []int{24, 36}[trial%2]
	coef := make([]int16, order/2)
	for i := range coef {
		coef[i] = int16(r.Uint32())
	}
	var f FIRFold
	if !f.Set(coef, order) {
		t.Fatal("order refused")
	}
	n, inc := 1+r.Intn(60), int32(r.Intn(7<<16))
	buf := make([]int32, int(int64(n-1)*int64(inc)>>16)+order)
	shift := uint(r.Intn(24))
	for i := range buf {
		buf[i] = int32(r.Uint32()) >> shift
	}
	got := make([]int16, n+1)
	DecimateFold(got[:n], buf, &f, inc)
	for i := range got[:n] {
		w := buf[int64(i)*int64(inc)>>16:]
		var sum int32
		for j, c := range coef {
			sum += int32((int64(w[j]+w[order-1-j]) * int64(c)) >> 16)
		}
		want := int16(min(max((int64(sum)+32)>>6, -32768), 32767))
		if got[i] != want {
			t.Fatalf("trial %d order %d inc %d: out[%d] = %d, want %d", trial, order, inc, i, got[i], want)
		}
	}
	if got[n] != 0 {
		t.Fatal("wrote past the end")
	}
}

func TestPolyQ16MatchesDefinition(t *testing.T) { runTrials(t, 83, 2000, checkPolyQ16) }

func checkPolyQ16(t *testing.T, r *rand.Rand, trial int) {
	var p [2][9]int32
	var x, got [8]int32
	shift := uint(r.Intn(16))
	for i := range p[0] {
		p[0][i], p[1][i] = int32(r.Uint32())>>shift, int32(r.Uint32())>>shift
	}
	for i := range x {
		x[i] = int32(r.Uint32()) >> shift
	}
	dd := r.Intn(9)
	PolyQ16(&got, &p[0], &p[1], &x, dd)
	for i := range got {
		y := p[i/4][dd]
		for n := dd - 1; n >= 0; n-- {
			y = p[i/4][n] + int32((int64(y)*int64(x[i]))>>16)
		}
		if got[i] != y {
			t.Fatalf("trial %d dd %d: y[%d] = %d, want %d", trial, dd, i, got[i], y)
		}
	}
}

// burgReference is the update of silk_burg_modified_FLP on the subframes of
// x, with the correlation rows in c.
func burgReference(x []float32, length, nb, n int, c *Burg) {
	for s := 0; s < nb; s++ {
		xp := x[s*length:][:length]
		tmp1, tmp2 := float64(xp[n]), float64(xp[length-n-1])
		for k := 0; k < n; k++ {
			c.CFirst[k] -= float64(float32(xp[n] * xp[n-k-1]))
			c.CLast[k] -= float64(float32(xp[length-n-1] * xp[length-n+k]))
			tmp1 += float64(float64(xp[n-k-1]) * c.Af[k])
			tmp2 += float64(float64(xp[length-n+k]) * c.Af[k])
		}
		for k := 0; k <= n; k++ {
			c.CAf[k] -= float64(tmp1 * float64(xp[n-k]))
			c.CAb[k] -= float64(tmp2 * float64(xp[length-n+k-1]))
		}
	}
}

func TestBurgStepMatchesReference(t *testing.T) { runTrials(t, 84, 600, checkBurgStep) }

func checkBurgStep(t *testing.T, r *rand.Rand, trial int) {
	nb, order := 1+r.Intn(4), 1+r.Intn(BurgOrder)
	length := order + r.Intn(60)
	x := make([]float32, nb*length)
	for i := range x {
		x[i] = float32(r.NormFloat64() * 1000)
		if r.Intn(8) == 0 {
			x[i] = 0
		}
	}
	var got, want Burg
	got.Load(x, length, nb, order)
	for n := 0; n < order; n++ {
		for k := range got.CFirst[:order] {
			got.CFirst[k], got.CLast[k] = r.NormFloat64()*1e8, r.NormFloat64()*1e8
			if k <= n {
				got.CAf[k], got.CAb[k] = r.NormFloat64()*1e8, r.NormFloat64()*1e8
			}
			if k < n {
				got.Af[k] = r.NormFloat64()
			}
		}
		want = got
		burgReference(x, length, nb, n, &want)
		got.Step(n)
		for _, v := range [][2]*[BurgOrder + 8]float64{{&got.CFirst, &want.CFirst}, {&got.CLast, &want.CLast}, {&got.CAf, &want.CAf}, {&got.CAb, &want.CAb}} {
			for k := range v[0] {
				if math.Float64bits(v[0][k]) != math.Float64bits(v[1][k]) {
					t.Fatalf("trial %d order %d step %d: entry %d is %v, want %v", trial, order, n, k, v[0][k], v[1][k])
				}
			}
		}
	}
}

func TestBurgStepEdgeValuesAndSubframes(t *testing.T) {
	withPaths(t, func(t *testing.T) {
		specials := []float64{
			0, math.Copysign(0, -1), 1.5, -2.5,
			math.Inf(1), math.Inf(-1), math.NaN(),
			math.SmallestNonzeroFloat64,
		}
		for nb := 0; nb <= 4; nb++ {
			for n := 0; n < BurgOrder; n++ {
				order := n + 1
				length := order + 4
				x := make([]float32, nb*length)
				for i := range x {
					x[i] = float32(specials[(i+n+nb)%len(specials)])
				}
				var got, want Burg
				got.Load(x, length, nb, order)
				for k := range got.CFirst {
					got.CFirst[k] = specials[(k+1)%len(specials)]
					got.CLast[k] = specials[(k+2)%len(specials)]
					got.CAf[k] = specials[(k+3)%len(specials)]
					got.CAb[k] = specials[(k+4)%len(specials)]
					got.Af[k] = specials[(k+5)%len(specials)]
				}
				want = got
				burgReference(x, length, nb, n, &want)
				got.Step(n)
				for f, pair := range [][2]*[BurgOrder + 8]float64{
					{&got.CFirst, &want.CFirst},
					{&got.CLast, &want.CLast},
					{&got.CAf, &want.CAf},
					{&got.CAb, &want.CAb},
				} {
					for k := range pair[0] {
						a, b := pair[0][k], pair[1][k]
						if (a != a) != (b != b) || (a == a && math.Float64bits(a) != math.Float64bits(b)) {
							t.Fatalf("nb=%d n=%d field=%d k=%d: got %v (%x), want %v (%x)",
								nb, n, f, k, a, math.Float64bits(a), b, math.Float64bits(b))
						}
					}
				}
			}
		}
	})
}

func TestResamplerAR2MatchesScalar(t *testing.T) { runTrials(t, 104, 400, checkResamplerAR2) }

func checkResamplerAR2(t *testing.T, r *rand.Rand, trial int) {
	n := r.Intn(200)
	in := make([]int16, n)
	for i := range in {
		in[i] = int16(r.Uint32())
	}
	a0, a1 := int16(r.Uint32()), int16(r.Uint32())
	s := [2]int32{int32(r.Uint32()) >> 4, int32(r.Uint32()) >> 4}
	wantS := s
	want := make([]int32, n)
	for k, v := range in {
		out32 := wantS[0] + int32(v)<<8
		want[k] = out32
		x := int64(out32 << 2)
		wantS[0] = wantS[1] + int32((x*int64(a0))>>16)
		wantS[1] = int32((x * int64(a1)) >> 16)
	}
	got := make([]int32, n)
	ResamplerAR2(got, in, &s, a0, a1)
	if s != wantS {
		t.Fatalf("trial %d n %d: state %v, want %v", trial, n, s, wantS)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("trial %d n %d: out[%d] = %d, want %d", trial, n, i, got[i], want[i])
		}
	}
}
