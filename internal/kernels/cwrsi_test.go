package kernels

import (
	"math/rand"
	"slices"
	"testing"
)

func buildTestPVQTables() (*[CWRSIRowsLarge][CWRSIRowsSmall]uint32, *[CWRSIRowsSmall][CWRSIRowsLarge]uint32) {
	u := func(n, k int) uint64 {
		// U(n,k) recurrence matching celt/cwrs.c:
		// U(n, 0) = 0, U(n, 1) = 1 (n>=1), U(n, k) = U(n-1, k) + U(n, k-1) + U(n-1, k-1).
		if k == 0 || n == 0 {
			return 0
		}
		row := make([]uint64, k+1)
		row[1] = 1
		for nn := 2; nn <= n; nn++ {
			prev := uint64(0)
			for kk := 1; kk <= k; kk++ {
				cur := row[kk]
				v := cur + prev + row[kk-1]
				if v > 0xffffffff {
					v = 0xffffffff
				}
				prev = cur
				row[kk] = v
			}
		}
		return row[k]
	}
	rows := new([CWRSIRowsLarge][CWRSIRowsSmall]uint32)
	for n := range rows {
		for k := range rows[n] {
			rows[n][k] = uint32(u(n, k))
		}
	}
	wide := new([CWRSIRowsSmall][CWRSIRowsLarge]uint32)
	for n := range wide {
		for k := range wide[n] {
			wide[n][k] = uint32(u(n, k))
		}
	}
	return rows, wide
}

var testPVQRows, testPVQWide = buildTestPVQTables()

func TestCWRSIMatchesReference(t *testing.T) {
	runTrials(t, 141, 4000, checkCWRSI)
}

func checkCWRSI(t *testing.T, r *rand.Rand, trial int) {
	var n, k int
	switch trial % 5 {
	case 0: // n >= 16, small k
		n = 16 + r.Intn(160)
		k = 2 + r.Intn(13)
	case 1: // 5 <= n <= 15, wide k (covers k < 7, k >= 7, d >= 8)
		n = 5 + r.Intn(11)
		k = 2 + r.Intn(80)
	case 2: // n == 4 with k > quadMaxK and k <= quadMaxK
		n = 4
		k = 2 + r.Intn(120)
	case 3: // edge sizes n == 2, 3, 16, k == 0, 1
		ns := []int{2, 3, 4, 5, 15, 16, 17, 32, 64}
		n = ns[r.Intn(len(ns))]
		k = r.Intn(15)
	default: // mixed across full valid domain
		n = 2 + r.Intn(64)
		if n >= CWRSIRowsSmall {
			k = 2 + r.Intn(CWRSIRowsSmall-3)
		} else {
			k = 2 + r.Intn(200)
		}
	}
	// Clamp k so V(n,k) fits in uint32 (same precondition as CELT).
	for k > 1 {
		var u0, u1 uint64
		if n >= CWRSIRowsSmall {
			u0, u1 = uint64(testPVQRows[n][k]), uint64(testPVQRows[n][k+1])
		} else {
			u0, u1 = uint64(testPVQWide[n][k]), uint64(testPVQWide[n][k+1])
		}
		if u0+u1 < 0xffffffff && u1 > u0 {
			break
		}
		k--
	}
	var v uint64
	if n >= CWRSIRowsSmall {
		v = uint64(testPVQRows[n][k]) + uint64(testPVQRows[n][k+1])
	} else {
		v = uint64(testPVQWide[n][k]) + uint64(testPVQWide[n][k+1])
	}
	var idx uint32
	switch trial % 7 {
	case 0:
		idx = 0
	case 1:
		if v > 0 {
			idx = uint32(v - 1)
		}
	case 2: // corrupt / high-bit index (>= 2^31)
		idx = 0x80000000 | r.Uint32()
	default:
		if v > 0 {
			idx = uint32(r.Uint64() % v)
		}
	}
	const quadMaxK = 8
	gotY := make([]int32, n+1)
	wantY := make([]int32, n+1)
	gotY[n], wantY[n] = 99, 99
	gp, gk, gi, gyy := CWRSI(gotY[:n], k, idx, testPVQRows, testPVQWide, quadMaxK)
	wp, wk, wi, wyy := cwrsiGeneric(wantY[:n], k, idx, testPVQRows, testPVQWide, quadMaxK)
	if gp != wp || gk != wk || gi != wi || gyy != wyy || !slices.Equal(gotY, wantY) {
		t.Fatalf("trial %d (n=%d k=%d idx=%#x): got (%d,%d,%#x,%d) want (%d,%d,%#x,%d)",
			trial, n, k, idx, gp, gk, gi, gyy, wp, wk, wi, wyy)
	}
}

func BenchmarkCWRSI(b *testing.B) {
	r := rand.New(rand.NewSource(142))
	type vec struct {
		n, k int
		i    uint32
	}
	cases := []struct {
		name string
		n, k int
	}{
		{"n8_k20", 8, 20},
		{"n12_k12", 12, 12},
		{"n16_k10", 16, 10},
		{"n32_k8", 32, 8},
	}
	for _, tc := range cases {
		var v uint64
		if tc.n >= CWRSIRowsSmall {
			v = uint64(testPVQRows[tc.n][tc.k]) + uint64(testPVQRows[tc.n][tc.k+1])
		} else {
			v = uint64(testPVQWide[tc.n][tc.k]) + uint64(testPVQWide[tc.n][tc.k+1])
		}
		idxs := make([]uint32, 256)
		for j := range idxs {
			idxs[j] = uint32(r.Uint64() % v)
		}
		y := make([]int32, tc.n)
		b.Run(tc.name+"/"+Features(), func(b *testing.B) {
			for j := 0; j < b.N; j++ {
				CWRSI(y, tc.k, idxs[j&255], testPVQRows, testPVQWide, 8)
			}
		})
		b.Run(tc.name+"/generic", func(b *testing.B) {
			for j := 0; j < b.N; j++ {
				cwrsiGeneric(y, tc.k, idxs[j&255], testPVQRows, testPVQWide, 8)
			}
		})
	}
}
