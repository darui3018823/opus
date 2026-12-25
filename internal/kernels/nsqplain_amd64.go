//go:build amd64 && !purego

package kernels

//go:noescape
func nsqPlainAVX2(s *NSQPlain)

func (s *NSQPlain) runArch(n int, c *NSQPlainCall) bool {
	if !useAVX2 || n < 8 {
		return false
	}
	for i := range s.lpcEven {
		s.lpcEven[i], s.lpcOdd[i], s.arEven[i], s.arOdd[i] = 0, 0, 0, 0
	}
	// Coefficient j goes with the sample 1+j back, of which the vectors have
	// the samples 18 back (first even lane) to 3 back.
	s.lpc0, s.lpc1, s.ar0, s.ar1 = 0, 0, 0, 0
	split := func(coef []int16, first, second *int64, even, odd *[8]int64) {
		for j, v := range coef {
			switch {
			case j == 0:
				*first = int64(v)
			case j == 1:
				*second = int64(v)
			case j&1 != 0:
				even[(17-j)>>1&7] = int64(v) << 16
			default:
				odd[(17-j)>>1&7] = int64(v) << 16
			}
		}
	}
	split(c.AQ12, &s.lpc0, &s.lpc1, &s.lpcEven, &s.lpcOdd)
	split(c.ARQ13, &s.ar0, &s.ar1, &s.arEven, &s.arOdd)
	s.lpcHalf, s.arHalf = int32(len(c.AQ12)>>1), int32(len(c.ARQ13)>>1)
	s.shp, s.pred, s.xq = &c.ShpQ14[c.ShpPos], &c.PredQ15[c.PredPos], &c.XQ[0]
	s.shpLag, s.predLag = nil, nil
	if c.Lag > 0 {
		s.shpLag = &c.ShpQ14[c.ShpPos-c.Lag+1]
		s.harmLo, s.harmHi = int64(int16(c.HarmQ14)), int64(c.HarmQ14>>16)
	}
	if c.Voiced {
		s.predLag = &c.PredQ15[c.PredPos-c.Lag+2]
		s.b0 = int64(c.BQ14[0])
		for k := range s.b {
			s.b[k] = int64(c.BQ14[4-k]) << 16
		}
	}
	s.tilt = int64(int16(c.TiltQ14))
	s.lfLo, s.lfHi = int64(int16(c.LFQ14)), int64(c.LFQ14>>16)
	for k := range s.gain {
		s.gain[k] = int64(c.GainQ10)
	}
	s.length = n
	nsqPlainAVX2(s)
	s.shp, s.pred, s.xq, s.shpLag, s.predLag = nil, nil, nil, nil, nil
	copy(c.Pulses[:n], s.pulse[:n])
	return true
}
