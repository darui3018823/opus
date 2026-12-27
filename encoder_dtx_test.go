package opus

import (
	"math"
	"math/rand"
	"testing"

	"github.com/darui3018823/opus/internal/celt"
)

// TestEncoderDTXSilencePackets verifies that with DTX enabled, silent input
// produces tiny packets while a complex signal still fills the target, and that
// silent packets decode back to digital silence.
func TestEncoderDTXSilencePackets(t *testing.T) {
	const (
		sampleRate = 48000
		channels   = 1
		frameSize  = 960
		bitrate    = 64000
		nFrames    = 8
	)

	enc, err := newLegacyEncoder(sampleRate, channels, ApplicationAudio)
	if err != nil {
		t.Fatal(err)
	}
	_ = enc.SetBitrate(bitrate)
	enc.SetDTX(true)
	if !enc.DTX() {
		t.Fatal("DTX() should report true after SetDTX(true)")
	}

	dec, err := NewDecoder(sampleRate, channels)
	if err != nil {
		t.Fatal(err)
	}

	silent := make([]float64, frameSize*channels)
	for f := 0; f < nFrames; f++ {
		pkt, err := enc.EncodeFloat(silent, frameSize)
		if err != nil {
			t.Fatalf("silent frame %d: %v", f, err)
		}
		if len(pkt) > 4 {
			t.Errorf("DTX silent packet too large: frame %d got %d bytes", f, len(pkt))
		}
		out, err := dec.DecodeFloat(pkt)
		if err != nil {
			t.Fatalf("decode silent frame %d (%d bytes): %v", f, len(pkt), err)
		}
		var peak float64
		for _, v := range out {
			if a := math.Abs(v); a > peak {
				peak = a
			}
		}
		if peak > 1e-6 {
			t.Errorf("silent frame %d decoded to non-silence (peak=%g)", f, peak)
		}
	}

	// A complex frame should still use the full budget.
	complexPCM := make([]float64, frameSize*channels)
	for i := range complexPCM {
		ts := float64(i) / float64(sampleRate)
		complexPCM[i] = 0.3*math.Sin(2*math.Pi*440*ts) +
			0.3*math.Sin(2*math.Pi*1000*ts) +
			0.2*math.Sin(2*math.Pi*4000*ts)
	}
	pkt, err := enc.EncodeFloat(complexPCM, frameSize)
	if err != nil {
		t.Fatal(err)
	}
	if len(pkt) < 100 {
		t.Errorf("complex DTX packet unexpectedly small: %d bytes", len(pkt))
	}
}

// TestEncoderDTXOffCBRFixedSize verifies that without DTX, CBR keeps a fixed
// packet size even for silent input.
func TestEncoderDTXOffCBRFixedSize(t *testing.T) {
	const (
		sampleRate = 48000
		channels   = 1
		frameSize  = 960
		bitrate    = 64000
	)
	enc, err := NewEncoder(sampleRate, channels, ApplicationAudio)
	if err != nil {
		t.Fatal(err)
	}
	_ = enc.SetBitrate(bitrate)
	enc.SetVBR(false) // CBR, DTX off (default)

	want := (bitrate*20/1000 + 4) / 8 // cbr_bytes, TOC included (opus_encode_native)
	silent := make([]float64, frameSize*channels)
	for f := 0; f < 4; f++ {
		pkt, err := enc.EncodeFloat(silent, frameSize)
		if err != nil {
			t.Fatal(err)
		}
		if len(pkt) != want {
			t.Errorf("frame %d: CBR (DTX off) silent packet got %d bytes, want %d", f, len(pkt), want)
		}
	}
}

// TestEncoderDTXMultiFrame verifies that DTX works with multi-frame packets:
// a 40 ms silent request packs two silent CELT frames into one small packet
// that decodes to silence.
func TestEncoderDTXMultiFrame(t *testing.T) {
	const (
		sampleRate = 48000
		channels   = 1
		base       = 960
		frameSize  = 2 * base // 40 ms
		bitrate    = 64000
	)
	enc, err := newLegacyEncoder(sampleRate, channels, ApplicationAudio)
	if err != nil {
		t.Fatal(err)
	}
	_ = enc.SetBitrate(bitrate)
	enc.SetDTX(true)

	dec, err := NewDecoder(sampleRate, channels)
	if err != nil {
		t.Fatal(err)
	}

	silent := make([]float64, frameSize*channels)
	pkt, err := enc.EncodeFloat(silent, frameSize)
	if err != nil {
		t.Fatal(err)
	}
	if len(pkt) > 12 {
		t.Errorf("DTX 40ms silent packet too large: %d bytes", len(pkt))
	}
	out, err := dec.DecodeFloat(pkt)
	if err != nil {
		t.Fatalf("decode 40ms silent packet (%d bytes): %v", len(pkt), err)
	}
	if len(out) != frameSize {
		t.Fatalf("decoded %d samples, want %d", len(out), frameSize)
	}
	var peak float64
	for _, v := range out {
		if a := math.Abs(v); a > peak {
			peak = a
		}
	}
	if peak > 1e-6 {
		t.Errorf("40ms silent packet decoded to non-silence (peak=%g)", peak)
	}
}

// TestPeakSignalEnergyNaNFrame pins libopus MAX32 semantics: a frame whose
// energy is NaN replaces st->peak_signal_energy, and the next frame's energy
// replaces the NaN.
func TestPeakSignalEnergyNaNFrame(t *testing.T) {
	e := &Encoder{peakSignalEnergy: 4}
	nanFrame := []float64{0.5, math.NaN(), 0.5, 0.5}
	e.trackPeakSignalEnergy(nanFrame, false, celt.AnalysisInfo{})
	if !math.IsNaN(float64(e.peakSignalEnergy)) {
		t.Fatalf("after a NaN frame peak = %v, want NaN", e.peakSignalEnergy)
	}
	quiet := []float64{0.01, 0.01, 0.01, 0.01}
	e.trackPeakSignalEnergy(quiet, false, celt.AnalysisInfo{})
	if want := frameEnergy(quiet); e.peakSignalEnergy != want {
		t.Fatalf("after a NaN frame then a quiet frame peak = %v, want %v", e.peakSignalEnergy, want)
	}
}

// TestPeakSignalEnergyNearOverflow checks that the estimate does not decide
// for frames whose exact float32 energy may overflow to infinity: it can stay
// finite where the serial sum does not.
func TestPeakSignalEnergyNearOverflow(t *testing.T) {
	const peak = float32(1e36)
	r := rand.New(rand.NewSource(1))
	pcm := make([]float64, 960)
	level := math.Sqrt(math.MaxFloat32 / float64(len(pcm)))
	for trial := 0; trial < 3000; trial++ {
		var sum float64
		for i := range pcm {
			pcm[i] = 0.5 + r.Float64()
			sum += pcm[i] * pcm[i]
		}
		scale := level / math.Sqrt(sum/float64(len(pcm))) * (1 + (r.Float64()-0.5)*1e-6)
		for i := range pcm {
			pcm[i] *= scale
		}
		want := float32(float32(0.999) * peak)
		if en := frameEnergy(pcm); !(want > en) {
			want = en
		}
		e := &Encoder{peakSignalEnergy: peak}
		e.trackPeakSignalEnergy(pcm, false, celt.AnalysisInfo{})
		if e.peakSignalEnergy != want {
			t.Fatalf("trial %d: peak %g, want %g", trial, e.peakSignalEnergy, want)
		}
	}
}
