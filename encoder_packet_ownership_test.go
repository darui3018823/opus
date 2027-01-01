package opus

import (
	"bytes"
	"fmt"
	"math"
	"testing"
)

// TestEncodedPacketsAreOwnedByCaller keeps every packet of a stream and
// checks that coding the later frames does not change it: the CELT encoder
// reuses its range coder and output buffers.
func TestEncodedPacketsAreOwnedByCaller(t *testing.T) {
	for _, ch := range []int{1, 2} {
		for _, frame := range []int{120, 240, 480, 960, 1920, 2880} {
			for _, vbr := range []bool{false, true} {
				t.Run(fmt.Sprintf("ch%d/%d/vbr=%v", ch, frame, vbr), func(t *testing.T) {
					enc, err := NewEncoder(48000, ch, ApplicationRestrictedLowDelay)
					if err != nil {
						t.Fatal(err)
					}
					enc.SetVBR(vbr)
					var kept, want [][]byte
					pcm := make([]float32, frame*ch)
					for f := 0; f < 12; f++ {
						for i := range pcm {
							x := float64(f*len(pcm)+i) * 0.01
							pcm[i] = float32(0.3*math.Sin(x*float64(1+f%5)) + 0.1*math.Sin(x*x))
							if f%6 == 5 {
								pcm[i] = 0
							}
						}
						pkt, err := enc.EncodeFloat32(pcm, frame)
						if err != nil {
							t.Fatal(err)
						}
						kept, want = append(kept, pkt), append(want, bytes.Clone(pkt))
					}
					for f := range kept {
						if !bytes.Equal(kept[f], want[f]) {
							t.Fatalf("packet %d changed after later frames were coded", f)
						}
					}
				})
			}
		}
	}
}
