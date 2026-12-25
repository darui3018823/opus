package celt

import (
	"math"
	"math/rand"
	"slices"
	"testing"

	"github.com/darui3018823/opus/internal/entcode"
)

func TestThetaSplitsMatchBitexactTrig(t *testing.T) {
	for qb := 1 << bitres >> 1; qb <= 8<<bitres; qb++ {
		qn := thetaSteps(qb)
		if qn < 2 || qn > 256 || qn&1 != 0 {
			t.Fatalf("thetaSteps(%d) = %d", qb, qn)
		}
		for step := 0; step <= qn; step++ {
			got := thetaSplits[int(thetaRow[qn>>1])+step]
			theta := step * 16384 / qn
			if int(got.theta) != theta {
				t.Fatalf("qn %d step %d: theta %d, want %d", qn, step, got.theta, theta)
			}
			if step == 0 || step == qn {
				continue
			}
			imid, iside := bitexactCos(int16(theta)), bitexactCos(int16(16384-theta))
			if int(got.imid) != imid || int(got.iside) != iside || int(got.log2Tan) != bitexactLog2Tan(iside, imid) {
				t.Fatalf("qn %d step %d: %+v, want %d %d %d", qn, step, got, imid, iside, bitexactLog2Tan(iside, imid))
			}
		}
	}
}

func TestSplitBitsMatchPulseCache(t *testing.T) {
	for lm := -1; lm <= 3; lm++ {
		for band := range NumBands48000 {
			n := int(EBands48000[band+1]-EBands48000[band]) << (lm + 1) >> 1
			cache := cacheSlice(lm, band)
			for b := -10; b < 400; b++ {
				want := lm != -1 && cache != nil && n > 2 && b > int(cache[cache[0]])+12
				if got := b > int(splitBits[lm+1][band]); got != want {
					t.Fatalf("lm %d band %d bits %d: split %v, want %v", lm, band, b, got, want)
				}
			}
		}
	}
}

func TestInvSqrtTable(t *testing.T) {
	for yy := 1; yy < len(invSqrtTable); yy++ {
		if want := float32(1) / float32(math.Sqrt(float64(yy))); invSqrtTable[yy] != want {
			t.Fatalf("1/sqrt(%d) = %v, want %v", yy, invSqrtTable[yy], want)
		}
	}
}

// TestDecodeAllBandsIgnoresOldScratch decodes random packets with the fold
// buffers full of NaN: nothing left there by an earlier frame may be read.
func TestDecodeAllBandsIgnoresOldScratch(t *testing.T) {
	r := rand.New(rand.NewSource(5))
	nan := float32(math.NaN())
	for trial := range 4000 {
		lm, ch := r.Intn(4), 1+r.Intn(2)
		start := 17 * r.Intn(2)
		end := start + 1 + r.Intn(NumBands48000-start)
		short := r.Intn(2) == 0
		data := make([]byte, 2+r.Intn(400))
		r.Read(data)
		tfRes := make([]int, NumBands48000)
		pulses := make([]int, NumBands48000)
		for i := range tfRes {
			tfRes[i] = r.Intn(4) - 3
			if short {
				tfRes[i] += r.Intn(lm + 1)
			}
			tfRes[i] = max(tfRes[i], -lm)
			n := ch * int(EBands48000[i+1]-EBands48000[i]) << lm
			pulses[i] = r.Intn(1 + n*r.Intn(40))
		}
		codedBands := start + 1 + r.Intn(end-start)
		intensity := start + r.Intn(end-start+1)
		dual := ch == 2 && r.Intn(2) == 0
		spread := r.Intn(4)
		frame := int(EBands48000[NumBands48000]) << lm

		decode := func(old float32) ([]float32, []byte, uint32, uint32) {
			qs := new(quantAllBandsScratch)
			qs.norm = slices.Repeat([]float32{old}, 2*frame)
			qs.scratch = slices.Repeat([]float32{old}, frame)
			X := make([]float32, 2*frame)
			var Y []float32
			if ch == 2 {
				Y = X[frame:]
			}
			masks := make([]byte, NumBands48000*ch)
			dec := entcode.NewDecoder(data)
			seed := decodeAllBands(dec, start, end, X[:frame], Y, masks, pulses, short, spread, dual,
				intensity, tfRes, len(data)*64, 0, lm, codedBands, 1, false, qs)
			return X, masks, seed, dec.GetRng()
		}
		x0, m0, s0, r0 := decode(0)
		x1, m1, s1, r1 := decode(nan)
		if !slices.Equal(x0, x1) || !slices.Equal(m0, m1) || s0 != s1 || r0 != r1 {
			t.Fatalf("trial %d (lm %d ch %d bands %d-%d): old scratch contents change the output", trial, lm, ch, start, end)
		}
	}
}
