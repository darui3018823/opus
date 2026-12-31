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

// warpedGainFLP32 ports warped_gain.
func warpedGainFLP32(coefs []float64, lambda float64, order int) float64 {
	lambda = -lambda
	gain := coefs[order-1]
	for i := order - 2; i >= 0; i-- {
		gain = f32(f32(lambda*gain) + coefs[i])
	}
	return f32(1.0 / f32(1.0-f32(lambda*gain)))
}

// warpedTrue2MonicCoefsFLP32 ports warped_true2monic_coefs.
func warpedTrue2MonicCoefsFLP32(coefs []float64, lambda, limit float64, order int) {
	toMonic := func() float64 {
		for i := order - 1; i > 0; i-- {
			coefs[i-1] = f32(coefs[i-1] - f32(lambda*coefs[i]))
		}
		gain := f32(f32(1.0-f32(lambda*lambda)) / f32(1.0+f32(lambda*coefs[0])))
		for i := 0; i < order; i++ {
			coefs[i] = f32(coefs[i] * gain)
		}
		return gain
	}
	gain := toMonic()
	ind := 0
	for iter := 0; iter < 10; iter++ {
		maxabs := -1.0
		for i := 0; i < order; i++ {
			tmp := math.Abs(coefs[i])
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
			coefs[i-1] = f32(coefs[i-1] + f32(lambda*coefs[i]))
		}
		gain = f32(1.0 / gain)
		for i := 0; i < order; i++ {
			coefs[i] = f32(coefs[i] * gain)
		}
		// Apply bandwidth expansion
		chirp := f32(c32(0.99) - f32(f32(f32(c32(0.8)+f32(c32(0.1)*float64(iter)))*f32(maxabs-limit))/f32(maxabs*float64(ind+1))))
		silkBwexpanderFLP32(coefs, order, chirp)
		gain = toMonic()
	}
}

// limitCoefsFLP32 ports limit_coefs.
func limitCoefsFLP32(coefs []float64, limit float64, order int) {
	ind := 0
	for iter := 0; iter < 10; iter++ {
		maxabs := -1.0
		for i := 0; i < order; i++ {
			tmp := math.Abs(coefs[i])
			if tmp > maxabs {
				maxabs = tmp
				ind = i
			}
		}
		if maxabs <= limit {
			return
		}
		chirp := f32(c32(0.99) - f32(f32(f32(c32(0.8)+f32(c32(0.1)*float64(iter)))*f32(maxabs-limit))/f32(maxabs*float64(ind+1))))
		silkBwexpanderFLP32(coefs, order, chirp)
	}
}

// shapeLPC4 sets the coefficients and gains of all subframes from their warped
// autocorrelations, as the loop in silkNoiseShapeAnalysisFLP32 does for one
// subframe at a time.
func (out *silkNoiseShapeOutputs) shapeLPC4(autoCorrs *[silkMaxNBSubframes][silkMaxShapeLPCOrder + 1]float64,
	nbSubfr, order int, warping, bwExp float64) {
	var c [kernels.MaxShapeOrder + 1][4]float64
	for i := range order + 1 {
		c[i] = [4]float64{autoCorrs[0][i], autoCorrs[1][i], autoCorrs[2][i], autoCorrs[3][i]}
	}
	var s kernels.ShapeLPC4
	s.Run(&c, order, float32(warping), float32(bwExp))
	const limit = float32(3.999)
	for k := range nbSubfr {
		out.gains[k] = float64(s.Gain[k])
		from := &s.Monic
		if !(s.MaxAbs[k] <= limit) {
			from = &s.AR
		}
		ar := out.ar[k][:order]
		for i := range ar {
			ar[i] = float64(from[i][k])
		}
		if from == &s.AR {
			warpedTrue2MonicCoefsFLP32(ar, warping, float64(limit), order)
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
	snrAdjDB := f32(float64(in.snrDBQ7) * (1 / 128.0))
	out.inputQuality = f32(f32(0.5*float64(in.inputQualityBandQ15[0]+in.inputQualityBandQ15[1])) * (1.0 / 32768.0))
	out.codingQuality = silkSigmoidFLP32(f32(0.25 * f32(snrAdjDB-20.0)))
	if !in.useCBR {
		b := f32(1.0 - f32(float64(in.speechActivityQ8)*(1.0/256.0)))
		snrAdjDB = f32(snrAdjDB - f32(f32(f32(f32(c32(bgSNRDecrDB)*out.codingQuality)*f32(0.5+f32(0.5*out.inputQuality)))*b)*b))
	}
	if in.signalType == SignalTypeVoiced {
		snrAdjDB = f32(snrAdjDB + f32(c32(harmSNRIncrDB)*in.ltpCorr))
	} else {
		snrAdjDB = f32(snrAdjDB + f32(f32(f32(f32(c32(-0.4)*float64(in.snrDBQ7))*(1/128.0))+6.0)*f32(1.0-out.inputQuality)))
	}

	// SPARSENESS PROCESSING
	if in.signalType == SignalTypeVoiced {
		out.quantOffsetType = 0
	} else {
		nSamples := 2 * in.fsKHz
		energyVariation := 0.0
		logEnergyPrev := 0.0
		nSegs := silkSubframeLengthMS * in.nbSubfr / 2
		res := pitchRes[:nSegs*nSamples]
		for k := 0; k < nSegs; k++ {
			nrg := f32(float64(nSamples) + f32(silkEnergyF32(res[k*nSamples:(k+1)*nSamples])))
			logEnergy := silkLog2FLP32(nrg)
			if k > 0 {
				energyVariation = f32(energyVariation + math.Abs(f32(logEnergy-logEnergyPrev)))
			}
			logEnergyPrev = logEnergy
		}
		if energyVariation > f32(c32(energyVariationQntOffset)*float64(nSegs-1)) {
			out.quantOffsetType = 0
		} else {
			out.quantOffsetType = 1
		}
	}

	// Control bandwidth expansion
	strength := f32(c32(findPitchWhiteNoiseFrac) * in.predGain)
	bwExp := f32(c32(shapeBandwidthExpansion) / f32(1.0+f32(strength*strength)))
	warping := f32(f32(float64(in.warpingQ16)/65536.0) + f32(c32(0.01)*out.codingQuality))

	// Compute noise shaping AR coefs and gains
	// The subframes' windows and autocorrelations do not depend on each
	// other, so they are computed for all subframes first (the warped
	// autocorrelations side by side) before the per-subframe LPC steps.
	var autoCorrs [silkMaxNBSubframes][silkMaxShapeLPCOrder + 1]float64
	var rc [silkMaxShapeLPCOrder + 1]float64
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
		silkWarpedAutocorrelation4FLP32(&autoCorrs, xw[:nWin], in.nbSubfr, warping, in.shapingLPCOrder)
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
				corr[i] = f32(v)
			}
		}
	}
	for k := range autoCorrs {
		autoCorr := &autoCorrs[k]
		autoCorr[0] = f32(autoCorr[0] + f32(f32(autoCorr[0]*c32(shapeWhiteNoiseFraction))+1.0))
	}
	sideBySide := in.warpingQ16 > 0 && kernels.HasShapeLPC()
	if sideBySide {
		out.shapeLPC4(&autoCorrs, in.nbSubfr, in.shapingLPCOrder, warping, bwExp)
	}
	for k := 0; k < in.nbSubfr && !sideBySide; k++ {
		autoCorr := &autoCorrs[k]
		nrg := silkSchurFLP32(rc[:], autoCorr[:], in.shapingLPCOrder)
		ar := out.ar[k][:in.shapingLPCOrder]
		silkK2aFLP32(ar, rc[:], in.shapingLPCOrder)
		out.gains[k] = f32(math.Sqrt(nrg))
		if in.warpingQ16 > 0 {
			out.gains[k] = f32(out.gains[k] * warpedGainFLP32(ar, warping, in.shapingLPCOrder))
		}
		silkBwexpanderFLP32(ar, in.shapingLPCOrder, bwExp)
		if in.warpingQ16 > 0 {
			warpedTrue2MonicCoefsFLP32(ar, warping, f32(3.999), in.shapingLPCOrder)
		} else {
			limitCoefsFLP32(ar, f32(3.999), in.shapingLPCOrder)
		}
	}

	// Gain tweaking
	gainMult := f32(math.Pow(2.0, f32(c32(-0.16)*snrAdjDB)))
	gainAdd := f32(math.Pow(2.0, f32(c32(0.16)*c32(minQGainDB))))
	for k := 0; k < in.nbSubfr; k++ {
		out.gains[k] = f32(out.gains[k] * gainMult)
		out.gains[k] = f32(out.gains[k] + gainAdd)
	}

	// Control low-frequency shaping and noise tilt
	strength = f32(c32(lowFreqShaping) * f32(1.0+f32(c32(lowQualityLFShapingDecr)*f32(f32(float64(in.inputQualityBandQ15[0])*(1.0/32768.0))-1.0))))
	strength = f32(strength * f32(float64(in.speechActivityQ8)*(1.0/256.0)))
	var tilt float64
	if in.signalType == SignalTypeVoiced {
		for k := 0; k < in.nbSubfr; k++ {
			b := f32(f32(c32(0.2)/float64(in.fsKHz)) + f32(3.0/float64(in.pitchL[k])))
			out.lfMAShp[k] = f32(-1.0 + b)
			out.lfARShp[k] = f32(f32(1.0-b) - f32(b*strength))
		}
		tilt = f32(-c32(hpNoiseCoef) - f32(f32(f32(f32(1-c32(hpNoiseCoef))*c32(harmHPNoiseCoef))*float64(in.speechActivityQ8))*(1.0/256.0)))
	} else {
		b := f32(c32(1.3) / float64(in.fsKHz))
		out.lfMAShp[0] = f32(-1.0 + b)
		out.lfARShp[0] = f32(f32(1.0-b) - f32(f32(b*strength)*c32(0.6)))
		for k := 1; k < in.nbSubfr; k++ {
			out.lfMAShp[k] = out.lfMAShp[0]
			out.lfARShp[k] = out.lfARShp[0]
		}
		tilt = -c32(hpNoiseCoef)
	}

	// HARMONIC SHAPING CONTROL
	harmShapeGain := 0.0
	if in.signalType == SignalTypeVoiced {
		harmShapeGain = c32(harmonicShaping)
		harmShapeGain = f32(harmShapeGain + f32(c32(highRateHarmonicShaping)*f32(1.0-f32(f32(1.0-out.codingQuality)*out.inputQuality))))
		harmShapeGain = f32(harmShapeGain * f32(math.Sqrt(in.ltpCorr)))
	}

	// Smooth over subframes
	for k := 0; k < in.nbSubfr; k++ {
		*harmSmth = f32(*harmSmth + f32(c32(subframeSmoothCoef)*f32(harmShapeGain-*harmSmth)))
		out.harmShapeGain[k] = *harmSmth
		*tiltSmth = f32(*tiltSmth + f32(c32(subframeSmoothCoef)*f32(tilt-*tiltSmth)))
		out.tilt[k] = *tiltSmth
	}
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
