package silk

import (
	"math"

	"github.com/darui3018823/opus/internal/kernels"
)

// noise_shape_flp32.go ports silk_noise_shape_analysis_FLP (libopus 1.6.1,
// silk/float/noise_shape_analysis_FLP.c) with silk_float (float32) operation
// order: every float op is rounded through f32, the warped autocorrelation and
// Schur recursion accumulate in double like the C code, and sqrt/pow/exp go
// through double and are cast back to float32 like the (silk_float) casts.

// silkNoiseShapeInputs are the encoder-state fields the analysis reads.
type silkNoiseShapeInputs struct {
	window                      *sineWindow32 // kept between frames
	fsKHz, nbSubfr, subfrLength int
	shapingLPCOrder, laShape    int
	shapeWinLength              int
	warpingQ16                  int32
	useCBR                      bool
	signalType                  int
	snrDBQ7                     int
	speechActivityQ8            int
	inputQualityBandQ15         [silkVADNBands]int
	ltpCorr                     float64 // psEnc->LTPCorr (float32 value)
	predGain                    float64 // psEncCtrl->predGain from find_pitch_lags (float32 value)
	pitchL                      []int
}

// silkNoiseShapeOutputs are psEncCtrl fields written by the analysis (float32
// values held in float64) plus the updated smoothers.
type silkNoiseShapeOutputs struct {
	inputQuality, codingQuality float64
	quantOffsetType             int
	ar                          [silkMaxNBSubframes][silkMaxShapeLPCOrder]float64
	gains                       [silkMaxNBSubframes]float64
	lfMAShp, lfARShp            [silkMaxNBSubframes]float64
	tilt, harmShapeGain         [silkMaxNBSubframes]float64
}

// c32 returns the float32 literal value of a C float constant (e.g. 0.94f).
func c32(x float64) float64 { return float64(float32(x)) }

// silkLog2FLP32 is silk_log2: (silk_float)(3.32192809488736 * log10(x)).
func silkLog2FLP32(x float64) float64 { return f32(3.32192809488736 * math.Log10(x)) }

// silkSigmoidFLP32 is silk_sigmoid: (silk_float)(1.0 / (1.0 + exp(-x))),
// evaluated in double and rounded once.
func silkSigmoidFLP32(x float64) float64 {
	return f32(1.0 / (1.0 + math.Exp(-x)))
}

// silkWarpedAutocorrelationFLP32 ports silk_warped_autocorrelation_FLP: double
// state and accumulators, float32 outputs.
func silkWarpedAutocorrelationFLP32(corr, input []float64, warping float64, length, order int) {
	var stateBuf [silkMaxShapeLPCOrder + 1]float64
	var cBuf [silkMaxShapeLPCOrder + 1]float64
	// order is even (libopus asserts it), so i < order is i+2 < order+1.
	state, c := stateBuf[:order+1], cBuf[:order+1]
	for _, tmp1 := range input[:length] {
		for i := 0; i+2 < len(state); i += 2 {
			st, ci := state[i:i+3:i+3], c[i:i+2:i+2]
			tmp2 := st[0] + float64(warping*(st[1]-tmp1))
			st[0] = tmp1
			ci[0] += float64(state[0] * tmp1)
			tmp1 = st[1] + float64(warping*(st[2]-tmp2))
			st[1] = tmp2
			ci[1] += float64(state[0] * tmp2)
		}
		state[order] = tmp1
		c[order] += float64(state[0] * tmp1)
	}
	for i, v := range c {
		corr[i] = f32(v)
	}
}

// silkWarpedAutocorrelation4FLP32 runs silkWarpedAutocorrelationFLP32 on the
// first lanes (at most four) independent inputs, the columns of x, at once.
// Each lane performs exactly the scalar function's operations in the same
// order; running the lanes side by side only lets them share vector
// instructions and overlap their serial warping chains. Unused lanes hold
// zeros and are dropped.
func silkWarpedAutocorrelation4FLP32(corr *[silkMaxNBSubframes][silkMaxShapeLPCOrder + 1]float64,
	x [][4]float64, lanes int, warping float64, order int) {
	var c [kernels.MaxShapeOrder + 1][4]float64
	kernels.WarpedAutocorr4(&c, x, order, warping)
	for k := 0; k < lanes; k++ {
		for i := 0; i <= order; i++ {
			corr[k][i] = f32(c[i][k])
		}
	}
}

// shapeGainAdd32 is the constant gain offset silk_pow(2, 0.16f * MIN_QGAIN_DB).
var shapeGainAdd32 = float32(math.Pow(2.0, float64(float32(0.16)*float32(minQGainDB))))

// warpedGainF32 ports warped_gain in native float32.
func warpedGainF32(coefs []float32, lambda float32, order int) float32 {
	lambda = -lambda
	gain := coefs[order-1]
	for i := order - 2; i >= 0; i-- {
		gain = float32(lambda*gain) + coefs[i]
	}
	return float32(1.0) / (float32(1.0) - float32(lambda*gain))
}

// warpedTrue2MonicCoefsF32 ports warped_true2monic_coefs in native float32.
func warpedTrue2MonicCoefsF32(coefs []float32, lambda, limit float32, order int) {
	toMonic := func() float32 {
		for i := order - 1; i > 0; i-- {
			coefs[i-1] = coefs[i-1] - float32(lambda*coefs[i])
		}
		gain := (float32(1.0) - float32(lambda*lambda)) / (float32(1.0) + float32(lambda*coefs[0]))
		for i := 0; i < order; i++ {
			coefs[i] = coefs[i] * gain
		}
		return gain
	}
	gain := toMonic()
	ind := 0
	for iter := 0; iter < 10; iter++ {
		maxabs := float32(-1.0)
		for i := 0; i < order; i++ {
			tmp := coefs[i]
			if tmp < 0 {
				tmp = -tmp
			}
			if tmp > maxabs {
				maxabs = tmp
				ind = i
			}
		}
		if maxabs <= limit {
			return
		}
		// Convert back to true warped coefficients
		for i := 1; i < order; i++ {
			coefs[i-1] = coefs[i-1] + float32(lambda*coefs[i])
		}
		gain = float32(1.0) / gain
		for i := 0; i < order; i++ {
			coefs[i] = coefs[i] * gain
		}
		// Apply bandwidth expansion
		chirp := float32(0.99) - float32(float32(float32(0.8)+float32(float32(0.1)*float32(iter)))*(maxabs-limit))/float32(maxabs*float32(ind+1))
		silkBwexpanderF32(coefs, order, chirp)
		gain = toMonic()
	}
}

// limitCoefsF32 ports limit_coefs in native float32.
func limitCoefsF32(coefs []float32, limit float32, order int) {
	ind := 0
	for iter := 0; iter < 10; iter++ {
		maxabs := float32(-1.0)
		for i := 0; i < order; i++ {
			tmp := coefs[i]
			if tmp < 0 {
				tmp = -tmp
			}
			if tmp > maxabs {
				maxabs = tmp
				ind = i
			}
		}
		if maxabs <= limit {
			return
		}
		chirp := float32(0.99) - float32(float32(float32(0.8)+float32(float32(0.1)*float32(iter)))*(maxabs-limit))/float32(maxabs*float32(ind+1))
		silkBwexpanderF32(coefs, order, chirp)
	}
}

// shapeLPC4 sets the coefficients and gains of all subframes from their warped
// autocorrelations, as the loop in silkNoiseShapeAnalysisFLP32 does for one
// subframe at a time.
func (out *silkNoiseShapeOutputs) shapeLPC4(autoCorrs *[silkMaxNBSubframes][silkMaxShapeLPCOrder + 1]float64,
	nbSubfr, order int, warping, bwExp float32) {
	var c [kernels.MaxShapeOrder + 1][4]float64
	for i := range order + 1 {
		c[i] = [4]float64{autoCorrs[0][i], autoCorrs[1][i], autoCorrs[2][i], autoCorrs[3][i]}
	}
	var s kernels.ShapeLPC4
	s.Run(&c, order, warping, bwExp)
	const limit = float32(3.999)
	var ar32 [silkMaxShapeLPCOrder]float32
	for k := range nbSubfr {
		out.gains[k] = float64(s.Gain[k])
		from := &s.Monic
		if !(s.MaxAbs[k] <= limit) {
			from = &s.AR
		}
		ar := out.ar[k][:order]
		if from == &s.AR {
			for i := range order {
				ar32[i] = from[i][k]
			}
			warpedTrue2MonicCoefsF32(ar32[:order], warping, limit, order)
			for i := range ar {
				ar[i] = float64(ar32[i])
			}
		} else {
			for i := range ar {
				ar[i] = float64(from[i][k])
			}
		}
	}
}

// silkNoiseShapeAnalysisFLP32 ports silk_noise_shape_analysis_FLP. x is
// [la_shape past | frame | la_shape look-ahead] in silk_float int16 scale;
// pitchRes is res_pitch for the frame (2 ms segments) when unvoiced. harmSmth
// and tiltSmth are the sShape smoothers (updated in place).
func silkNoiseShapeAnalysisFLP32(in silkNoiseShapeInputs, x, pitchRes []float64, harmSmth, tiltSmth *float64) silkNoiseShapeOutputs {
	var xBuf [silkMaxFrameLength + 2*silkLAShapeMs*16]float32
	var x32 []float32
	if len(x) <= len(xBuf) {
		x32 = xBuf[:len(x)]
	} else {
		x32 = make([]float32, len(x))
	}
	kernels.Float64sToFloat32s(x32, x)
	var prBuf [silkMaxFrameLength]float32
	var pr32 []float32
	if in.signalType != SignalTypeVoiced && len(pitchRes) > 0 {
		if len(pitchRes) <= len(prBuf) {
			pr32 = prBuf[:len(pitchRes)]
		} else {
			pr32 = make([]float32, len(pitchRes))
		}
		kernels.Float64sToFloat32s(pr32, pitchRes)
	}
	var out silkNoiseShapeOutputs
	silkNoiseShapeAnalysisF32Into(&out, in, x32, pr32, harmSmth, tiltSmth)
	return out
}

func silkNoiseShapeAnalysisF32Into(out *silkNoiseShapeOutputs, in silkNoiseShapeInputs, x, pitchRes []float32, harmSmth, tiltSmth *float64) {
	*out = silkNoiseShapeOutputs{}

	// GAIN CONTROL
	snrAdjDB := float32(float32(in.snrDBQ7) * float32(1.0/128.0))
	inputQuality := float32(float32(0.5*float32(in.inputQualityBandQ15[0]+in.inputQualityBandQ15[1])) * float32(1.0/32768.0))
	codingQuality := float32(1.0 / (1.0 + math.Exp(-float64(float32(0.25)*(snrAdjDB-20.0)))))
	out.inputQuality = float64(inputQuality)
	out.codingQuality = float64(codingQuality)
	if !in.useCBR {
		b := float32(1.0) - float32(float32(in.speechActivityQ8)*float32(1.0/256.0))
		snrAdjDB = snrAdjDB - float32(float32(float32(float32(float32(bgSNRDecrDB)*codingQuality)*(float32(0.5)+float32(0.5*inputQuality)))*b)*b)
	}
	if in.signalType == SignalTypeVoiced {
		snrAdjDB = snrAdjDB + float32(float32(harmSNRIncrDB)*float32(in.ltpCorr))
	} else {
		snrAdjDB = snrAdjDB + float32((float32(float32(float32(-0.4)*float32(in.snrDBQ7))*float32(1.0/128.0))+6.0)*(float32(1.0)-inputQuality))
	}

	// SPARSENESS PROCESSING
	if in.signalType == SignalTypeVoiced {
		out.quantOffsetType = 0
	} else {
		nSamples := 2 * in.fsKHz
		var energyVariation, logEnergyPrev float32
		nSegs := silkSubframeLengthMS * in.nbSubfr / 2
		res := pitchRes[:nSegs*nSamples]
		for k := 0; k < nSegs; k++ {
			nrg := float32(nSamples) + float32(silkEnergyF32(res[k*nSamples:(k+1)*nSamples]))
			logEnergy := float32(3.32192809488736 * math.Log10(float64(nrg)))
			if k > 0 {
				diff := logEnergy - logEnergyPrev
				if diff < 0 {
					diff = -diff
				}
				energyVariation += diff
			}
			logEnergyPrev = logEnergy
		}
		if energyVariation > float32(energyVariationQntOffset)*float32(nSegs-1) {
			out.quantOffsetType = 0
		} else {
			out.quantOffsetType = 1
		}
	}

	// Control bandwidth expansion
	strength := float32(findPitchWhiteNoiseFrac) * float32(in.predGain)
	bwExp := float32(shapeBandwidthExpansion) / (float32(1.0) + float32(strength*strength))
	warping := float32(float32(in.warpingQ16)*(1.0/65536.0)) + float32(float32(0.01)*codingQuality)

	// Compute noise shaping AR coefs and gains
	// The subframes' windows and autocorrelations do not depend on each
	// other, so they are computed for all subframes first (the warped
	// autocorrelations side by side) before the per-subframe LPC steps.
	var autoCorrs [silkMaxNBSubframes][silkMaxShapeLPCOrder + 1]float64
	var rc [silkMaxShapeLPCOrder + 1]float32
	flatPart := in.fsKHz * 3
	slopePart := (in.shapeWinLength - flatPart) / 2
	win := in.window.weights(slopePart, in.shapeWinLength)
	// x already starts la_shape before the frame.
	if in.warpingQ16 > 0 {
		var xw [silkMaxShapeWinLength][4]float64
		nWin := len(win)
		if in.nbSubfr == 4 {
			s0 := x[:nWin]
			s1 := x[in.subfrLength : in.subfrLength+nWin]
			s2 := x[2*in.subfrLength : 2*in.subfrLength+nWin]
			s3 := x[3*in.subfrLength : 3*in.subfrLength+nWin]
			for i, w := range win {
				xw[i] = [4]float64{
					float64(s0[i] * w),
					float64(s1[i] * w),
					float64(s2[i] * w),
					float64(s3[i] * w),
				}
			}
		} else {
			for k := 0; k < in.nbSubfr; k++ {
				seg := x[k*in.subfrLength:][:nWin]
				for i, w := range win {
					xw[i][k] = float64(seg[i] * w)
				}
			}
		}
		silkWarpedAutocorrelation4FLP32(&autoCorrs, xw[:nWin], in.nbSubfr, float64(warping), in.shapingLPCOrder)
	} else {
		var xw [silkMaxShapeWinLength]float32
		for k := 0; k < in.nbSubfr; k++ {
			seg := x[k*in.subfrLength:][:len(win)]
			for n, w := range win {
				xw[n] = seg[n] * w
			}
			corr := autoCorrs[k][:in.shapingLPCOrder+1]
			silkAutocorrLagsF32(xw[:len(win)], 0, corr)
			for i, v := range corr {
				corr[i] = float64(float32(v))
			}
		}
	}
	for k := 0; k < in.nbSubfr; k++ {
		c0 := float32(autoCorrs[k][0])
		autoCorrs[k][0] = float64(c0 + (float32(c0*float32(shapeWhiteNoiseFraction)) + 1.0))
	}
	sideBySide := in.warpingQ16 > 0 && kernels.HasShapeLPC()
	if sideBySide {
		out.shapeLPC4(&autoCorrs, in.nbSubfr, in.shapingLPCOrder, warping, bwExp)
	}
	var ar32 [silkMaxShapeLPCOrder]float32
	for k := 0; k < in.nbSubfr && !sideBySide; k++ {
		autoCorr := &autoCorrs[k]
		nrg := silkSchurF32(rc[:], autoCorr[:], in.shapingLPCOrder)
		ar := ar32[:in.shapingLPCOrder]
		silkK2aF32(ar, rc[:], in.shapingLPCOrder)
		gain := float32(math.Sqrt(float64(nrg)))
		if in.warpingQ16 > 0 {
			gain = gain * warpedGainF32(ar, warping, in.shapingLPCOrder)
		}
		out.gains[k] = float64(gain)
		silkBwexpanderF32(ar, in.shapingLPCOrder, bwExp)
		if in.warpingQ16 > 0 {
			warpedTrue2MonicCoefsF32(ar, warping, float32(3.999), in.shapingLPCOrder)
		} else {
			limitCoefsF32(ar, float32(3.999), in.shapingLPCOrder)
		}
		dstAR := out.ar[k][:in.shapingLPCOrder]
		for i, v := range ar {
			dstAR[i] = float64(v)
		}
	}

	// Gain tweaking
	gainMult := float32(math.Pow(2.0, float64(float32(-0.16)*snrAdjDB)))
	gainAdd := shapeGainAdd32
	for k := 0; k < in.nbSubfr; k++ {
		g := float32(float32(out.gains[k]) * gainMult)
		out.gains[k] = float64(g + gainAdd)
	}

	// Control low-frequency shaping and noise tilt
	strength = float32(lowFreqShaping) * (float32(1.0) + float32(float32(lowQualityLFShapingDecr)*(float32(float32(in.inputQualityBandQ15[0])*float32(1.0/32768.0))-1.0)))
	strength = strength * (float32(in.speechActivityQ8) * float32(1.0/256.0))
	var tilt float32
	if in.signalType == SignalTypeVoiced {
		c02Fs := float32(0.2) / float32(in.fsKHz)
		for k := 0; k < in.nbSubfr; k++ {
			b := c02Fs + float32(3.0)/float32(in.pitchL[k])
			out.lfMAShp[k] = float64(float32(-1.0) + b)
			out.lfARShp[k] = float64((float32(1.0) - b) - float32(b*strength))
		}
		tilt = -float32(hpNoiseCoef) - float32(float32(float32((float32(1.0)-float32(hpNoiseCoef))*float32(harmHPNoiseCoef))*float32(in.speechActivityQ8))*float32(1.0/256.0))
	} else {
		b := float32(1.3) / float32(in.fsKHz)
		lfMA0 := float64(float32(-1.0) + b)
		lfAR0 := float64((float32(1.0) - b) - float32(float32(b*strength)*float32(0.6)))
		for k := 0; k < in.nbSubfr; k++ {
			out.lfMAShp[k] = lfMA0
			out.lfARShp[k] = lfAR0
		}
		tilt = -float32(hpNoiseCoef)
	}

	// HARMONIC SHAPING CONTROL
	var harmShapeGain float32
	if in.signalType == SignalTypeVoiced {
		harmShapeGain = float32(harmonicShaping)
		harmShapeGain = harmShapeGain + float32(float32(highRateHarmonicShaping)*(float32(1.0)-float32((float32(1.0)-codingQuality)*inputQuality)))
		harmShapeGain = harmShapeGain * float32(math.Sqrt(in.ltpCorr))
	}

	// Smooth over subframes
	hSmth, tSmth := float32(*harmSmth), float32(*tiltSmth)
	for k := 0; k < in.nbSubfr; k++ {
		hSmth = hSmth + float32(float32(subframeSmoothCoef)*(harmShapeGain-hSmth))
		out.harmShapeGain[k] = float64(hSmth)
		tSmth = tSmth + float32(float32(subframeSmoothCoef)*(tilt-tSmth))
		out.tilt[k] = float64(tSmth)
	}
	*harmSmth, *tiltSmth = float64(hSmth), float64(tSmth)
}

// applyShape32 overwrites the quantizer shaping fields of shape with the
// wrappers_FLP.c conversions of the float32 analysis (silk_float2int of the
// scaled float32 values) and the process_gains_FLP Lambda.
func (e *Encoder) applyShape32(shape *silkNoiseShapeAnalysis, signalType, quantOffset int) {
	s := &e.pendingShape32
	cfg := e.silkComplexityConfig()
	for k := 0; k < e.nSubframes; k++ {
		for j := 0; j < cfg.shapingLPCOrder; j++ {
			shape.AR_Q13[k][j] = int16(silkFloat2Int(f32(s.ar[k][j] * 8192)))
		}
		shape.LF_shp_Q14[k] = silkFloat2Int(f32(s.lfARShp[k]*16384))<<16 |
			int32(uint16(silkFloat2Int(f32(s.lfMAShp[k]*16384))))
		shape.Tilt_Q14[k] = silkFloat2Int(f32(s.tilt[k] * 16384))
		shape.HarmShapeGain_Q14[k] = silkFloat2Int(f32(s.harmShapeGain[k] * 16384))
	}
	shape.ShapingLPCOrder = cfg.shapingLPCOrder
	shape.Warping_Q16 = cfg.warpingQ16
	shape.InputQuality = s.inputQuality
	shape.CodingQuality = s.codingQuality
	// psEncCtrl->Lambda is computed once per frame by
	// silk_noise_shape_analysis_FLP (with the quantiser offset in force at
	// that point); the encode_frame_FLP loop may raise it afterwards.
	if !e.haveLambda32 {
		quantOffsetF := f32(float64(silkQuantizationOffsetsQ10[signalType>>1][quantOffset]) / 1024.0)
		lambda := c32(lambdaOffset)
		lambda = f32(lambda + f32(c32(lambdaDelayedDecisions)*float64(cfg.nStatesDelayedDecision)))
		lambda = f32(lambda + f32(f32(c32(lambdaSpeechAct)*float64(e.speechActivityQ8))*(1.0/256.0)))
		lambda = f32(lambda + f32(c32(lambdaInputQuality)*s.inputQuality))
		lambda = f32(lambda + f32(c32(lambdaCodingQuality)*s.codingQuality))
		lambda = f32(lambda + f32(c32(lambdaQuantOffset)*quantOffsetF))
		e.lambda32 = lambda
		e.haveLambda32 = true
	}
	shape.Lambda_Q10 = silkFloat2Int(f32(e.lambda32 * 1024))
}

// noiseShapeFLP32TraceInto runs the faithful analysis on the frame directly
// into out with the encoder's current state (once per frame, advancing the
// float32 smoothers).
func (e *Encoder) noiseShapeFLP32TraceInto(out *silkNoiseShapeOutputs, signal []float64, signalType int, pitchLags []int) {
	cfg := e.silkComplexityConfig()
	fsKHz := e.sampleRate / 1000
	ltpMem := e.ltpMemLength()
	sc := &e.frameScratch
	var x32 []float32
	if len(e.xBuf32) >= ltpMem+e.frameSize+cfg.laShape {
		x32 = e.xBuf32[ltpMem-cfg.laShape : ltpMem+e.frameSize+cfg.laShape]
	} else {
		buf := e.noiseShapeAnalysisBuffer(signal, cfg.laShape)
		if cap(sc.nsX32) < len(buf) {
			sc.nsX32 = make([]float32, len(buf))
		}
		x32 = sc.nsX32[:len(buf)]
		for i, v := range buf {
			x32[i] = float32(v * 32768)
		}
	}
	var pitchRes32 []float32
	if signalType != SignalTypeVoiced {
		if len(e.pitchResidual32) >= ltpMem+e.frameSize {
			pitchRes32 = e.pitchResidual32[ltpMem : ltpMem+e.frameSize]
		} else {
			pitchRes32 = scratchSlice(&sc.nsPitchRes32, e.frameSize)
			if len(e.pitchResidual) >= ltpMem+e.frameSize {
				kernels.Float64sToFloat32s(pitchRes32, e.pitchResidual[ltpMem:ltpMem+e.frameSize])
			}
		}
	}
	pitchL := sc.nsPitchL[:0]
	if cap(pitchL) < e.nSubframes {
		pitchL = make([]int, e.nSubframes)
	} else {
		pitchL = pitchL[:e.nSubframes]
	}
	sc.nsPitchL = pitchL
	for k := range pitchL {
		if k < len(pitchLags) && pitchLags[k] > 0 {
			pitchL[k] = pitchLags[k]
		} else {
			pitchL[k] = 1
		}
	}
	in := silkNoiseShapeInputs{
		window:              &sc.nsWindow,
		fsKHz:               fsKHz,
		nbSubfr:             e.nSubframes,
		subfrLength:         e.frameSize / e.nSubframes,
		shapingLPCOrder:     cfg.shapingLPCOrder,
		laShape:             cfg.laShape,
		shapeWinLength:      silkSubframeLengthMS*fsKHz + 2*cfg.laShape,
		warpingQ16:          cfg.warpingQ16,
		useCBR:              e.rateMode == RateModeCBR,
		signalType:          signalType,
		snrDBQ7:             e.frameSNRdBQ7(),
		speechActivityQ8:    e.speechActivityQ8,
		inputQualityBandQ15: e.inputQualityBandQ15,
		ltpCorr:             e.ltpCorrState,
		predGain:            e.pitchPredGain,
		pitchL:              pitchL,
	}
	silkNoiseShapeAnalysisF32Into(out, in, x32, pitchRes32, &e.shapeHarmSmooth32, &e.shapeTiltSmooth32)
}
