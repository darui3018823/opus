package kernels

import (
	"math/rand"
	"testing"
)

func bitrevPerm(r *rand.Rand, n int) []int {
	return r.Perm(n)
}

func TestIMDCTRotationsMatchGeneric(t *testing.T) {
	withPaths(t, func(t *testing.T) {
		r := rand.New(rand.NewSource(70))
		for trial := 0; trial < 400; trial++ {
			n4 := []int{60, 120, 240, 480, 4, 8, 12}[trial%7]
			special := trial%3 == 0
			x := make([]float32, 2*n4)
			fillFloat32(r, x, special)
			trig := make([]float32, 2*n4)
			fillFloat32(r, trig, special)
			br := bitrevPerm(r, n4)
			a := make([]float32, 2*n4)
			b := make([]float32, 2*n4)
			IMDCTPreRotate(a, x, trig, NewBitRev(br), n4)
			IMDCTPreRotateGeneric(b, x, trig, br, n4)
			if i := sameSlices(a, b); i >= 0 {
				t.Fatalf("pre n4 %d trial %d: float %d got %v want %v", n4, trial, i, a[i], b[i])
			}
			fillFloat32(r, a, special)
			ba := make([]float32, 2*n4)
			bb := make([]float32, 2*n4)
			for i := range ba {
				ba[i], bb[i] = 7, 7
			}
			IMDCTPostRotate(ba, a, trig, n4)
			IMDCTPostRotateGeneric(bb, a, trig, n4)
			if i := sameSlices(ba, bb); i >= 0 {
				t.Fatalf("post n4 %d trial %d: buf %d got %v want %v", n4, trial, i, ba[i], bb[i])
			}
		}
	})
}

func TestMDCTRotationsMatchGeneric(t *testing.T) { runTrials(t, 73, 400, checkMDCTRotations) }

func checkMDCTRotations(t *testing.T, r *rand.Rand, trial int) {
	n4 := []int{60, 120, 240, 480, 4, 8, 13}[trial%7]
	special := trial%3 == 0
	x, trig := make([]float32, 2*n4), make([]float32, 2*n4)
	fillFloat32(r, x, special)
	fillFloat32(r, trig, special)
	br := bitrevPerm(r, n4)
	scale := float32(r.NormFloat64())
	a, b := make([]float32, 2*n4), make([]float32, 2*n4)
	MDCTPreRotate(a, x, trig, scale, NewBitRev(br), n4)
	mdctPreGeneric(b, x, trig, scale, br, n4, 0)
	if i := sameSlices(a, b); i >= 0 {
		t.Fatalf("pre n4 %d trial %d: float %d got %v want %v", n4, trial, i, a[i], b[i])
	}
	MDCTPostRotate(a, x, trig, n4)
	mdctPostGeneric(b, x, trig, n4, 0)
	if i := sameSlices(a, b); i >= 0 {
		t.Fatalf("post n4 %d trial %d: %d got %v want %v", n4, trial, i, a[i], b[i])
	}
}

func TestTDACWindowMatchesGeneric(t *testing.T) { runTrials(t, 72, 300, checkTDACWindow) }

func checkTDACWindow(t *testing.T, r *rand.Rand, trial int) {
	n := 2 * r.Intn(70)
	w := make([]float32, n)
	a := make([]float32, n+1)
	fillFloat32(r, w, trial%3 == 0)
	fillFloat32(r, a, trial%3 == 0)
	b := append([]float32(nil), a...)
	TDACWindow(a, w)
	tdacWindowGeneric(b, w, 0)
	if i := sameSlices(a, b); i >= 0 {
		t.Fatalf("n %d trial %d: %d got %v want %v", n, trial, i, a[i], b[i])
	}
}

func BenchmarkIMDCTRotations(b *testing.B) {
	r := rand.New(rand.NewSource(71))
	const n4 = 480
	x := make([]float32, 2*n4)
	fillFloat32(r, x, false)
	trig := make([]float32, 2*n4)
	fillFloat32(r, trig, false)
	br := bitrevPerm(r, n4)
	f := make([]float32, 2*n4)
	buf := make([]float32, 2*n4)
	b.Run("generic", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			IMDCTPreRotateGeneric(f, x, trig, br, n4)
			IMDCTPostRotateGeneric(buf, f, trig, n4)
		}
	})
	vbr := NewBitRev(br)
	b.Run(Features(), func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			IMDCTPreRotate(f, x, trig, vbr, n4)
			IMDCTPostRotate(buf, f, trig, n4)
		}
	})
}

func TestMDCTFoldMatchesReference(t *testing.T) { runTrials(t, 96, 400, checkMDCTFold) }

func checkMDCTFold(t *testing.T, r *rand.Rand, trial int) {
	ov := 4 * r.Intn(32)
	n := ov + 4*r.Intn(40)
	in, w := make([]float32, n+ov), make([]float32, ov)
	fillFloat32(r, in, trial%4 == 3)
	fillFloat32(r, w, false)
	got, want := make([]float32, n+1), make([]float32, n+1)
	MDCTFoldGeneric(want, in, w, n)
	MDCTFold(got, in, w, n)
	if i := sameSlices(got, want); i >= 0 {
		t.Fatalf("n %d overlap %d: [%d] = %v, want %v", n, ov, i, got[i], want[i])
	}
}
