package celt

import (
	"testing"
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
