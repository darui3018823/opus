package silk

import (
	"math/rand"
	"slices"
	"testing"
)

// referenceA2NLSF is silk_A2NLSF evaluating one point at a time.
func referenceA2NLSF(NLSF []int16, a []int32, d int) {
	dd := d >> 1
	var pq [2][9]int32
	load := func() { silkA2NLSFInit(a, pq[0][:dd+1], pq[1][:dd+1], dd) }
	eval := func(p int, x int32) int32 { return silkA2NLSFEvalPoly(pq[p][:], x, dd) }
	tab := silkLSFCosTabFixQ12[:]

	k, thr, rootIx, p := 1, int32(0), 0, 0
	var xlo, ylo int32
	restart := func() {
		load()
		k, thr, rootIx, p = 1, 0, 0, 0
		xlo = tab[0]
		ylo = eval(0, xlo)
		if ylo < 0 {
			NLSF[0], p, rootIx = 0, 1, 1
			ylo = eval(1, xlo)
		}
	}
	restart()
	for i := 0; ; {
		xhi := tab[k]
		yhi := eval(p, xhi)
		if ylo <= 0 && yhi >= thr || ylo >= 0 && yhi <= -thr {
			thr = 0
			if yhi == 0 {
				thr = 1
			}
			ffrac := int32(-256)
			for m := 0; m < binDivStepsA2NLSF; m++ {
				xmid := silkRShiftRound(int64(xlo+xhi), 1)
				ymid := eval(p, xmid)
				if ylo <= 0 && ymid >= 0 || ylo >= 0 && ymid <= 0 {
					xhi, yhi = xmid, ymid
				} else {
					xlo, ylo = xmid, ymid
					ffrac += 128 >> m
				}
			}
			if silkAbs32(ylo) < 65536 {
				if den := ylo - yhi; den != 0 {
					ffrac += (ylo<<(8-binDivStepsA2NLSF) + den>>1) / den
				}
			} else {
				ffrac += ylo / ((ylo - yhi) >> (8 - binDivStepsA2NLSF))
			}
			NLSF[rootIx] = int16(min(int32(k)<<8+ffrac, 32767))
			if rootIx++; rootIx >= d {
				return
			}
			p = rootIx & 1
			xlo = tab[k-1]
			ylo = int32(1-rootIx&2) << 12
			continue
		}
		k++
		xlo, ylo, thr = xhi, yhi, 0
		if k > lsfCosTabSz {
			if i++; i > maxIterationsA2NLSF {
				NLSF[0] = int16((1 << 15) / (d + 1))
				for k := 1; k < d; k++ {
					NLSF[k] = NLSF[k-1] + NLSF[0]
				}
				return
			}
			silkBWExpander32(a, d, 65536-1<<i)
			restart()
		}
	}
}

func randomLPCQ16(r *rand.Rand, a []int32) {
	// Reflection coefficients inside the unit circle, or a filter that may
	// be unstable and takes bandwidth expansion.
	p := make([]float64, len(a))
	limit := r.Float64()
	for k := range p {
		rc := (2*r.Float64() - 1) * limit
		q := slices.Clone(p[:k])
		for n := range q {
			p[n] = q[n] - rc*q[k-1-n]
		}
		p[k] = rc
	}
	scale := 65536.0
	if r.Intn(4) == 0 {
		scale *= 1 + r.Float64()
	}
	for i, v := range p {
		a[i] = int32(v * scale)
	}
}

func TestA2NLSFMatchesReference(t *testing.T) {
	r := rand.New(rand.NewSource(91))
	for trial := 0; trial < 20000; trial++ {
		d := []int{10, 16}[trial&1]
		a := make([]int32, d)
		randomLPCQ16(r, a)
		b := slices.Clone(a)
		got, want := make([]int16, d), make([]int16, d)
		silkA2NLSF(got, a, d)
		referenceA2NLSF(want, b, d)
		if !slices.Equal(got, want) || !slices.Equal(a, b) {
			t.Fatalf("trial %d: got %v %v, want %v %v", trial, got, a, want, b)
		}
	}
}

func BenchmarkA2NLSF(b *testing.B) {
	r := rand.New(rand.NewSource(92))
	in := make([][16]int32, 64)
	for i := range in {
		randomLPCQ16(r, in[i][:])
	}
	var out [16]int16
	for i := range b.N {
		a := in[i%len(in)]
		silkA2NLSF(out[:], a[:], 16)
	}
}
