package opus

import (
	framing "github.com/darui3018823/opus/internal"
	"github.com/darui3018823/opus/internal/celt"
	"github.com/darui3018823/opus/internal/kernels"
)

// celtOnlyStereoWidthQ14 mirrors the silk_mode.stereoWidth_Q14 that
// opus_encode_native derives from the equivalent rate for CELT-only (and
// mono-stream hybrid) packets: full width above 32 kb/s, mono below 16 kb/s
// and a linear ramp in between.
func celtOnlyStereoWidthQ14(equivRate int) int {
	switch {
	case equivRate > 32000:
		return 16384
	case equivRate < 16000:
		return 0
	default:
		return 16384 - 2048*(32000-equivRate)/(equivRate-14000)
	}
}

// celtEquivRate is the libopus equiv_rate for a 20 ms CELT-only frame: the
// packet bitrate (rounded to the CBR packet size in CBR) adjusted for VBR,
// complexity and loss.
func (e *Encoder) celtEquivRate(streamChannels int) int {
	if e.libopusModePolicy && e.packetEquivRateSet {
		// opus_encode_frame_native uses the packet's equiv_rate, computed
		// with the packet's frame rate and mode, even when it is negative.
		return e.packetEquivRate
	}
	bitrate := e.bitrate
	if e.rateMode == celt.RateModeCBR {
		cbrBytes := (bitrateToBits(e.bitrate, e.sampleRate, e.frameSize) + 4) / 8
		if cbrBytes > 1276 {
			cbrBytes = 1276
		}
		bitrate = bitsToBitrate(cbrBytes*8, e.sampleRate, e.frameSize)
	}
	return computeEquivRate(bitrate, streamChannels, e.sampleRate/e.frameSize, e.rateMode != celt.RateModeCBR,
		framing.ModeCELTOnly, e.complexity, e.packetLossPerc)
}

// applyGainFade mirrors gain_fade: the CELT input is scaled from the
// previous frame's high-band gain g1 to g2 with a crossfade over the CELT
// overlap, then by g2.
func applyGainFade(pcm []float64, g1, g2 float32, channels, sampleRate int) {
	inc := 48000 / sampleRate
	if inc < 1 {
		inc = 1
	}
	overlap := celt.OverlapSamples48k / inc
	window := celt.OverlapWindow48k()
	frameSize := len(pcm) / channels
	for i := 0; i < overlap && i < frameSize; i++ {
		w := window[i*inc]
		w = float32(w * w)
		g := float32(w*g2) + float32((1-w)*g1)
		for c := 0; c < channels; c++ {
			pcm[i*channels+c] = float64(g * float32(pcm[i*channels+c]))
		}
	}
	if overlap < frameSize {
		kernels.Gain64(pcm[overlap*channels:frameSize*channels], g2)
	}
}

// stereoWidthFades reports whether applyStereoWidthFade does anything.
func (e *Encoder) stereoWidthFades(widthQ14 int) bool {
	return e.channels == 2 && len(e.surroundEnergyMask) == 0 &&
		(e.hybridStereoWidthQ14 < 1<<14 || widthQ14 < 1<<14)
}

// applyStereoWidthFade mirrors the stereo_fade step of opus_encode_native for
// one 20 ms CELT input chunk at the input rate: when the previous or the
// current stereo width is below full, the side signal is attenuated with a
// crossfade over the CELT overlap from the previous width to the new one.
// The fade only touches the CELT input (it runs after the delay buffer), and
// is skipped when a surround energy mask is active.
func (e *Encoder) applyStereoWidthFade(pcm []float64, widthQ14 int) {
	if !e.stereoWidthFades(widthQ14) {
		return
	}
	e.applyStereoWidthFadeFrom(pcm, e.hybridStereoWidthQ14, widthQ14)
	e.hybridStereoWidthQ14 = widthQ14
}

func (e *Encoder) applyStereoWidthFadeFrom(pcm []float64, prevWidthQ14, widthQ14 int) {
	e.applyStereoWidthFadeInto(pcm, pcm, prevWidthQ14, widthQ14)
}

func (e *Encoder) applyStereoWidthFadeInto(dst, src []float64, prevWidthQ14, widthQ14 int) {
	g1 := float32(1) - float32(float32(prevWidthQ14)*float32(1.0/16384))
	g2 := float32(1) - float32(float32(widthQ14)*float32(1.0/16384))
	inc := 48000 / e.sampleRate
	if inc < 1 {
		inc = 1
	}
	overlap := celt.OverlapSamples48k / inc
	window := celt.OverlapWindow48k()
	frameSize := len(src) / 2
	src = src[:2*frameSize]
	dst = dst[:2*frameSize]
	i := 0
	for ; i < overlap && i < frameSize; i++ {
		w := window[i*inc]
		w = float32(w * w)
		g := float32(w*g2) + float32((1-w)*g1)
		l, r := float32(src[2*i]), float32(src[2*i+1])
		diff := float32(g * float32(float32(0.5)*(l-r)))
		dst[2*i] = float64(l - diff)
		dst[2*i+1] = float64(r + diff)
	}
	if i < frameSize {
		s := src[2*i : 2*frameSize]
		d := dst[2*i : 2*frameSize]
		for len(s) >= 8 {
			l0, r0 := float32(s[0]), float32(s[1])
			d0 := float32(g2 * float32(float32(0.5)*(l0-r0)))
			d[0], d[1] = float64(l0-d0), float64(r0+d0)

			l1, r1 := float32(s[2]), float32(s[3])
			d1 := float32(g2 * float32(float32(0.5)*(l1-r1)))
			d[2], d[3] = float64(l1-d1), float64(r1+d1)

			l2, r2 := float32(s[4]), float32(s[5])
			d2 := float32(g2 * float32(float32(0.5)*(l2-r2)))
			d[4], d[5] = float64(l2-d2), float64(r2+d2)

			l3, r3 := float32(s[6]), float32(s[7])
			d3 := float32(g2 * float32(float32(0.5)*(l3-r3)))
			d[6], d[7] = float64(l3-d3), float64(r3+d3)

			s, d = s[8:], d[8:]
		}
		for len(s) >= 2 {
			l, r := float32(s[0]), float32(s[1])
			diff := float32(g2 * float32(float32(0.5)*(l-r)))
			d[0], d[1] = float64(l-diff), float64(r+diff)
			s, d = s[2:], d[2:]
		}
	}
}

// applyHybridFadesInto applies optional gain fade and stereo-width fade from
// src into dst in a single pass with bit-identical float32 rounding.
func (e *Encoder) applyHybridFadesInto(dst, src []float64, doGain bool, g1, g2 float32, doWidth bool, prevWidthQ14, widthQ14 int) {
	if !doGain {
		e.applyStereoWidthFadeInto(dst, src, prevWidthQ14, widthQ14)
		return
	}
	inc := 48000 / e.sampleRate
	if inc < 1 {
		inc = 1
	}
	overlap := celt.OverlapSamples48k / inc
	window := celt.OverlapWindow48k()
	if !doWidth {
		frameSize := len(src) / e.channels
		dst, src = dst[:frameSize*e.channels], src[:frameSize*e.channels]
		for i := 0; i < overlap && i < frameSize; i++ {
			w := window[i*inc]
			w = float32(w * w)
			g := float32(w*g2) + float32((1-w)*g1)
			base := i * e.channels
			for c := 0; c < e.channels; c++ {
				dst[base+c] = float64(g * float32(src[base+c]))
			}
		}
		if overlap < frameSize {
			s := src[overlap*e.channels:]
			d := dst[overlap*e.channels:]
			for len(s) >= 4 {
				d[0] = float64(g2 * float32(s[0]))
				d[1] = float64(g2 * float32(s[1]))
				d[2] = float64(g2 * float32(s[2]))
				d[3] = float64(g2 * float32(s[3]))
				s, d = s[4:], d[4:]
			}
			for i, v := range s {
				d[i] = float64(g2 * float32(v))
			}
		}
		return
	}
	// Stereo with both gain fade and stereo-width fade fused in one pass.
	wg1 := float32(1) - float32(float32(prevWidthQ14)*float32(1.0/16384))
	wg2 := float32(1) - float32(float32(widthQ14)*float32(1.0/16384))
	frameSize := len(src) / 2
	dst, src = dst[:2*frameSize], src[:2*frameSize]
	i := 0
	for ; i < overlap && i < frameSize; i++ {
		w := window[i*inc]
		w = float32(w * w)
		gg := float32(w*g2) + float32((1-w)*g1)
		wg := float32(w*wg2) + float32((1-w)*wg1)
		l := float32(gg * float32(src[2*i]))
		r := float32(gg * float32(src[2*i+1]))
		diff := float32(wg * float32(float32(0.5)*(l-r)))
		dst[2*i] = float64(l - diff)
		dst[2*i+1] = float64(r + diff)
	}
	if i < frameSize {
		s := src[2*i : 2*frameSize]
		d := dst[2*i : 2*frameSize]
		for len(s) >= 8 {
			l0, r0 := float32(g2*float32(s[0])), float32(g2*float32(s[1]))
			d0 := float32(wg2 * float32(float32(0.5)*(l0-r0)))
			d[0], d[1] = float64(l0-d0), float64(r0+d0)

			l1, r1 := float32(g2*float32(s[2])), float32(g2*float32(s[3]))
			d1 := float32(wg2 * float32(float32(0.5)*(l1-r1)))
			d[2], d[3] = float64(l1-d1), float64(r1+d1)

			l2, r2 := float32(g2*float32(s[4])), float32(g2*float32(s[5]))
			d2 := float32(wg2 * float32(float32(0.5)*(l2-r2)))
			d[4], d[5] = float64(l2-d2), float64(r2+d2)

			l3, r3 := float32(g2*float32(s[6])), float32(g2*float32(s[7]))
			d3 := float32(wg2 * float32(float32(0.5)*(l3-r3)))
			d[6], d[7] = float64(l3-d3), float64(r3+d3)

			s, d = s[8:], d[8:]
		}
		for len(s) >= 2 {
			l, r := float32(g2*float32(s[0])), float32(g2*float32(s[1]))
			diff := float32(wg2 * float32(float32(0.5)*(l-r)))
			d[0], d[1] = float64(l-diff), float64(r+diff)
			s, d = s[2:], d[2:]
		}
	}
}
