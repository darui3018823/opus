package kernels

import (
	"math/rand"
	"testing"
)

func TestVQWMatScoresMatchesScalar(t *testing.T) { runTrials(t, 103, 400, checkVQWMat) }

func checkVQWMat(t *testing.T, r *rand.Rand, trial int) {
	groups := 1 + r.Intn(6)
	var xx [25]int32
	var neg [5]int32
	for i := range xx {
		xx[i] = int32(r.Uint32()) >> uint(r.Intn(10))
	}
	for i := range neg {
		neg[i] = int32(r.Uint32()) >> uint(r.Intn(10))
	}
	cb := make([][5][8]int32, groups)
	for g := range cb {
		for row := 0; row < 5; row++ {
			for l := 0; l < 8; l++ {
				cb[g][row][l] = int32(int8(r.Uint32()))
			}
		}
	}
	smulwb := func(a, b int32) int32 { return int32((int64(a) * int64(int16(b))) >> 16) }
	want := make([]int32, 8*groups)
	for g := range cb {
		for l := 0; l < 8; l++ {
			r0, r1, r2, r3, r4 := cb[g][0][l], cb[g][1][l], cb[g][2][l], cb[g][3][l], cb[g][4][l]
			sum1 := int32(32801)
			s2 := ((neg[0] + xx[1]*r1 + xx[2]*r2 + xx[3]*r3 + xx[4]*r4) << 1) + xx[0]*r0
			sum1 += smulwb(s2, r0)
			s2 = ((neg[1] + xx[7]*r2 + xx[8]*r3 + xx[9]*r4) << 1) + xx[6]*r1
			sum1 += smulwb(s2, r1)
			s2 = ((neg[2] + xx[13]*r3 + xx[14]*r4) << 1) + xx[12]*r2
			sum1 += smulwb(s2, r2)
			s2 = ((neg[3] + xx[19]*r4) << 1) + xx[18]*r3
			sum1 += smulwb(s2, r3)
			s2 = (neg[4] << 1) + xx[24]*r4
			sum1 += smulwb(s2, r4)
			want[8*g+l] = sum1
		}
	}
	got := make([]int32, 8*groups)
	VQWMatScores(got, &xx, &neg, cb)
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("trial %d entry %d: got %d, want %d", trial, i, got[i], want[i])
		}
	}
}
