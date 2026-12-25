//go:build amd64 && !purego

package kernels

import "testing"

// disableAVXForTest reruns f with AVX and AVX2 off (SSE kernels) and with every
// kernel off (pure Go fallback through the public entry point).
func disableAVXForTest(t *testing.T, f func(t *testing.T)) {
	t.Helper()
	avx, avx2, sse, sse41 := useAVX, useAVX2, useSSE, useSSE41
	defer func() { useAVX, useAVX2, useSSE, useSSE41 = avx, avx2, sse, sse41 }()
	useAVX2 = false
	if avx {
		useAVX = false
		t.Run("sse", f)
	}
	useAVX, useSSE, useSSE41 = false, false, false
	t.Run("fallback", f)
}

func benchNarrowerPaths(b *testing.B, name string, f func(b *testing.B)) {
	if !useAVX {
		return
	}
	useAVX = false
	defer func() { useAVX = true }()
	b.Run(name+"/sse", f)
}

// TestFIR8PeriodicCoversUpsampling checks that the ratios to 48 kHz take the
// periodic kernels for a whole 10 ms batch.
func TestFIR8PeriodicCoversUpsampling(t *testing.T) {
	if !useAVX2 {
		t.Skip("no AVX2")
	}
	var table FIR8Table
	for _, idxInc := range []int32{21846, 32768, 43691} {
		dst := make([]int16, 480)
		if n := fir8Periodic(dst, make([]int16, 336), &table, 0, idxInc); n != len(dst) {
			t.Errorf("step %d: %d outputs", idxInc, n)
		}
	}
}
