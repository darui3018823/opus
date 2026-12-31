//go:build !(amd64 || (arm64 && go1.27)) || purego

package kernels

func hasPitchScores() bool { return false }

func pitchScoresArch(scores, peaks, xcorr, leaving, entering []float32, energy, slack float32) float32 {
	return energy
}
