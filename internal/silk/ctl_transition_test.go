package silk

import "testing"

func TestNoSpeechDTXMidOnly(t *testing.T) {
	enc, err := NewEncoder(16000, 2)
	if err != nil {
		t.Fatalf("NewEncoder: %v", err)
	}
	enc.SetStreamChannels(2, false)
	enc.noSpeechCounter = silkNBSpeechFramesBeforeDTX
	enc.side.noSpeechCounter = 0

	enc.prevOnlyMiddle = false
	if enc.NoSpeechDTX() {
		t.Fatalf("expected NoSpeechDTX=false when side is active and coded")
	}
	enc.prevOnlyMiddle = true
	if !enc.NoSpeechDTX() {
		t.Fatalf("expected NoSpeechDTX=true when side channel was skipped (prevOnlyMiddle)")
	}
}

func TestHoldControlState(t *testing.T) {
	enc, err := NewEncoder(16000, 1)
	if err != nil {
		t.Fatalf("NewEncoder: %v", err)
	}
	enc.HoldControlState(true, false)
	if !enc.AllowBandwidthSwitch() {
		t.Fatalf("expected held AllowBandwidthSwitch=true")
	}
	if enc.InWBModeWithoutVariableLP() {
		t.Fatalf("expected held InWBModeWithoutVariableLP=false")
	}
	// A subsequent Prefill clears the held state.
	enc.Prefill(make([]float64, 160))
	if enc.controlHeld {
		t.Fatalf("expected Prefill to release controlHeld")
	}
}

func TestSetFrameMsPreservesXBufTail(t *testing.T) {
	enc, err := NewEncoder(16000, 1)
	if err != nil {
		t.Fatalf("NewEncoder: %v", err)
	}
	if len(enc.xBuf) != silkMaxXBufLen {
		t.Fatalf("expected xBuf len %d, got %d", silkMaxXBufLen, len(enc.xBuf))
	}
	const tailIdx = 500
	enc.xBuf[tailIdx] = 0.25
	if err := enc.SetFrameMs(10); err != nil {
		t.Fatalf("SetFrameMs(10): %v", err)
	}
	if len(enc.xBuf) != silkMaxXBufLen || enc.xBuf[tailIdx] != 0.25 {
		t.Fatalf("SetFrameMs(10) lost xBuf tail: len=%d val=%v", len(enc.xBuf), enc.xBuf[tailIdx])
	}
	if err := enc.SetFrameMs(20); err != nil {
		t.Fatalf("SetFrameMs(20): %v", err)
	}
	if len(enc.xBuf) != silkMaxXBufLen || enc.xBuf[tailIdx] != 0.25 {
		t.Fatalf("SetFrameMs(20) lost xBuf tail: len=%d val=%v", len(enc.xBuf), enc.xBuf[tailIdx])
	}
}

func TestEnterStereoStreamDelayLineGuard(t *testing.T) {
	enc, err := NewEncoder(12000, 2)
	if err != nil {
		t.Fatalf("NewEncoder: %v", err)
	}
	enc.SetAPISampleRate(12000)
	d := enc.frontEndDelay(false)
	// Simulate CarryRateSwitchState leaving a d-sample stereo delay line
	// before enterStereoStream runs.
	enc.encInputDelay = make([]float64, d)
	for i := range enc.encInputDelay {
		enc.encInputDelay[i] = float64(i+1) / 32768
	}
	enc.enterStereoStream()
	if len(enc.encInputDelay) != d {
		t.Fatalf("expected mid delay len %d, got %d", d, len(enc.encInputDelay))
	}
	if len(enc.side.encInputDelay) != d {
		t.Fatalf("expected side delay len %d, got %d", d, len(enc.side.encInputDelay))
	}
	if enc.encInputDelay[0] != float64(1)/32768 {
		t.Fatalf("expected first delay sample preserved, got %v", enc.encInputDelay[0])
	}
}

func TestPrefillMonoToStereoPreservesSideLBRR(t *testing.T) {
	enc, err := NewEncoder(16000, 2)
	if err != nil {
		t.Fatalf("NewEncoder: %v", err)
	}
	enc.SetAPISampleRate(16000)
	enc.SetPacketLossPerc(50)
	enc.SetLBRRCoded(true)
	enc.SetStreamChannels(2, false)
	enc.prevStreamChannels = 1

	pcm := make([]float64, 160*2)
	for i := range pcm {
		pcm[i] = 0.1
	}
	enc.Prefill(pcm)
	if !enc.side.lbrrEnabledPrev {
		t.Fatalf("expected side.lbrrEnabledPrev=true after mono->stereo Prefill with LBRR enabled")
	}
	if enc.side.lbrrGainIncreases != 7 {
		t.Fatalf("expected side.lbrrGainIncreases=7 after Prefill, got %d", enc.side.lbrrGainIncreases)
	}
}
