package kernels

// pitchDenFloor is a little less than one, the least window energy that the
// pitch search uses.
const pitchDenFloor = 0.999

// PitchScores rates the lags of a pitch search from xcorr and from an
// estimate of the energy of the n samples of y at each lag, given that of
// the first n in energy: it sets
//
//	scores[i] = (1e-12*max(xcorr[i], 0))^2 / max(energy[i] - slack, 0.999)
//
// and peaks[b] to the largest of the eight scores from 8*b on, or of those
// that are left. The rounding depends on the build and the CPU, see
// DotEstimate32; the caller picks a slack that covers it. ok is false,
// with nothing done, where there is no fast version.
func PitchScores(scores, peaks, xcorr, y []float32, n int, energy, slack float32) (ok bool) {
	lags := len(xcorr)
	scores, peaks = scores[:lags], peaks[:(lags+7)/8]
	leaving, entering := y[:lags], y[n:][:lags]
	if !hasPitchScores() {
		return false
	}
	done := 0
	if blocks := lags / 8; blocks > 0 {
		energy = pitchScoresArch(scores, peaks, xcorr, leaving, entering, energy, slack)
		done = 8 * blocks
	}
	if done < lags {
		pitchScoresGeneric(scores[done:], peaks[done/8:], xcorr[done:], leaving[done:], entering[done:], energy, slack)
	}
	return true
}

func pitchScoresGeneric(scores, peaks, xcorr, leaving, entering []float32, energy, slack float32) {
	clear(peaks)
	for i, v := range xcorr {
		var score float32
		if v > 0 {
			v *= 1e-12
			score = float32(v*v) / max(energy-slack, pitchDenFloor)
		}
		scores[i] = score
		if score > peaks[i/8] {
			peaks[i/8] = score
		}
		energy += float32(entering[i]*entering[i]) - float32(leaving[i]*leaving[i])
	}
}
