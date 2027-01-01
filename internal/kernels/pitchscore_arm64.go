//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func pitchScoresNEON(scores, peaks, xcorr, leaving, entering *float32, blocks int, energy, slack float32) float32

func hasPitchScores() bool { return true }

// pitchScoresArch does the len(xcorr)/8 whole blocks, of which there is at
// least one, and returns the energy at the lag after them.
func pitchScoresArch(scores, peaks, xcorr, leaving, entering []float32, energy, slack float32) float32 {
	return pitchScoresNEON(&scores[0], &peaks[0], &xcorr[0], &leaving[0], &entering[0], len(xcorr)/8, energy, slack)
}
