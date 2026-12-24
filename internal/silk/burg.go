package silk

import (
	"math"

	"github.com/darui3018823/opus/internal/kernels"
)

// Burg-method LPC analysis and accurate A→NLSF conversion.
//
// This is a direct port of libopus silk/float/burg_modified_FLP.c and
// silk/A2NLSF.c. It replaces the earlier autocorrelation+Levinson LPC and the
// quantile-based A2NLSF approximation used by the SILK encoder's NLSF target.

// FIND_LPC_COND_FAC from libopus silk/tuning_parameters.h.
const findLPCCondFac32 = float32(1e-5)

// silkBurgModifiedFLP ports silk_burg_modified_FLP. It computes prediction
// coefficients A (length order, monic-implied: A(z) = 1 - sum A[k] z^-(k+1))
// from nbSubfr stacked subframes of subfrLength samples each, bounding the
// prediction gain via minInvGain. It returns A and the residual energy.
func silkBurgModifiedFLP(x []float64, minInvGain float64, subfrLength, nbSubfr, order int) ([]float64, float64) {
	D := order
	A := make([]float64, D)
	// The work rows stay on the stack for every SILK order (<= 24).
	var firstArr, lastArr, afArr [24]float64
	var cafArr, cabArr [25]float64
	CFirstRow, CLastRow, Af := firstArr[:], lastArr[:], afArr[:]
	CAf, CAb := cafArr[:], cabArr[:]
	if D > len(firstArr) {
		CFirstRow, CLastRow, Af = make([]float64, D), make([]float64, D), make([]float64, D)
		CAf, CAb = make([]float64, D+1), make([]float64, D+1)
	}
	CFirstRow, CLastRow, Af = CFirstRow[:D], CLastRow[:D], Af[:D]
	CAf, CAb = CAf[:D+1], CAb[:D+1]

	// libopus reads x as silk_float. Rounding it to float32 once here gives
	// the same values the per-use rounding did, and halves the data read.
	var xsBuf [burgFloat32Max]float32
	var xs []float32
	if total := nbSubfr * subfrLength; total <= len(xsBuf) {
		xs = xsBuf[:total]
	} else {
		xs = make([]float32, total)
	}
	for i := range xs {
		xs[i] = float32(x[i])
	}

	// Compute autocorrelations, added over subframes.
	C0 := silkEnergyF32(xs)
	var corrArr [24]float64
	corr := corrArr[:]
	if D > len(corrArr) {
		corr = make([]float64, D)
	}
	corr = corr[:D]
	for s := 0; s < nbSubfr; s++ {
		xp := xs[s*subfrLength:]
		silkAutocorrLagsF32(xp[:subfrLength], 1, corr)
		for n, v := range corr {
			CFirstRow[n] += v
		}
	}
	copy(CLastRow, CFirstRow)

	CAb[0] = C0 + float64(float64(findLPCCondFac32)*C0) + float64(float32(1e-9))
	CAf[0] = CAb[0]
	invGain := 1.0
	reachedMaxGain := false

	for n := 0; n < D; n++ {
		// Update correlation rows and C*Af / C*flipud(Af).
		for s := 0; s < nbSubfr; s++ {
			xp := xs[s*subfrLength : (s+1)*subfrLength]
			xn32, xlast32 := xp[n], xp[subfrLength-n-1]
			tmp1 := float64(xn32)
			tmp2 := float64(xlast32)
			for k := 0; k < n; k++ {
				a, b := xp[n-k-1], xp[subfrLength-n+k]
				CFirstRow[k] -= float64(xn32 * a)
				CLastRow[k] -= float64(xlast32 * b)
				atmp := Af[k]
				tmp1 += float64(float64(a) * atmp)
				tmp2 += float64(float64(b) * atmp)
			}
			for k := 0; k <= n; k++ {
				CAf[k] -= float64(tmp1 * float64(xp[n-k]))
				CAb[k] -= float64(tmp2 * float64(xp[subfrLength-n+k-1]))
			}
		}
		tmp1 := CFirstRow[n]
		tmp2 := CLastRow[n]
		for k := 0; k < n; k++ {
			atmp := Af[k]
			tmp1 += float64(CLastRow[n-k-1] * atmp)
			tmp2 += float64(CFirstRow[n-k-1] * atmp)
		}
		CAf[n+1] = tmp1
		CAb[n+1] = tmp2

		// Nominator and denominator for the next reflection coefficient.
		num := CAb[n+1]
		nrgB := CAb[0]
		nrgF := CAf[0]
		for k := 0; k < n; k++ {
			atmp := Af[k]
			num += float64(CAb[n-k] * atmp)
			nrgB += float64(CAb[k+1] * atmp)
			nrgF += float64(CAf[k+1] * atmp)
		}

		rc := -2.0 * num / (nrgF + nrgB)

		// Bound the inverse prediction gain.
		t := invGain * (1.0 - float64(rc*rc))
		if t <= minInvGain {
			rc = math.Sqrt(1.0 - minInvGain/invGain)
			if num > 0 {
				rc = -rc
			}
			invGain = minInvGain
			reachedMaxGain = true
		} else {
			invGain = t
		}

		// Update the AR coefficients.
		for k := 0; k < (n+1)>>1; k++ {
			t1 := Af[k]
			t2 := Af[n-k-1]
			Af[k] = t1 + float64(rc*t2)
			Af[n-k-1] = t2 + float64(rc*t1)
		}
		Af[n] = rc

		if reachedMaxGain {
			for k := n + 1; k < D; k++ {
				Af[k] = 0.0
			}
			break
		}

		// Update C*Af and C*Ab.
		for k := 0; k <= n+1; k++ {
			t1 := CAf[k]
			CAf[k] += float64(rc * CAb[n-k+1])
			CAb[n-k+1] += float64(rc * t1)
		}
	}

	var nrgF float64
	if reachedMaxGain {
		for k := 0; k < D; k++ {
			A[k] = float64(float32(-Af[k]))
		}
		for s := 0; s < nbSubfr; s++ {
			C0 -= silkEnergyF32(xs[s*subfrLength : s*subfrLength+D])
		}
		nrgF = C0 * invGain
	} else {
		nrgF = CAf[0]
		tmp1 := 1.0
		for k := 0; k < D; k++ {
			atmp := Af[k]
			nrgF += float64(CAf[k+1] * atmp)
			tmp1 += float64(atmp * atmp)
			A[k] = float64(float32(-atmp))
		}
		nrgF -= float64(float64(findLPCCondFac32) * C0 * tmp1)
	}
	return A, float64(float32(nrgF))
}

func silkFloat32Value(v float64) float64 {
	return float64(float32(v))
}

// silkEnergyFLP32 mirrors libopus silk_energy_FLP: float input, double
// accumulation, and its four-sample source grouping.
func silkEnergyFLP32(x []float64) float64 {
	result := 0.0
	i := 0
	for ; i < len(x)-3; i += 4 {
		x0 := silkFloat32Value(x[i])
		x1 := silkFloat32Value(x[i+1])
		x2 := silkFloat32Value(x[i+2])
		x3 := silkFloat32Value(x[i+3])
		result += float64(x0*x0) + float64(x1*x1) + float64(x2*x2) + float64(x3*x3)
	}
	for ; i < len(x); i++ {
		v := silkFloat32Value(x[i])
		result += float64(v * v)
	}
	return result
}

// burgFloat32Max covers the Burg input of every SILK configuration
// (MAX_NB_SUBFR * (MAX_SUB_FRAME_LENGTH + MAX_LPC_ORDER)) without allocating.
const burgFloat32Max = 4 * (80 + 24)

// silkEnergyF32 is silkEnergyFLP32 over float32 samples: the same four-sample
// grouping and double accumulation. A float32 square is exact in float64.
func silkEnergyF32(x []float32) float64 {
	result := 0.0
	i := 0
	for ; i < len(x)-3; i += 4 {
		xs := x[i : i+4 : i+4]
		x0, x1, x2, x3 := float64(xs[0]), float64(xs[1]), float64(xs[2]), float64(xs[3])
		// Each product is rounded on its own (float64(...)) so that no
		// architecture fuses it into a multiply-add.
		result += float64(x0*x0) + float64(x1*x1) + float64(x2*x2) + float64(x3*x3)
	}
	for ; i < len(x); i++ {
		v := float64(x[i])
		result += float64(v * v)
	}
	return result
}

// silkInnerProductF32 is silkInnerProductFLP32 over float32 samples.
func silkInnerProductF32(x, y []float32, n int) float64 {
	result := 0.0
	i := 0
	x, y = x[:n], y[:n]
	for ; i < n-3; i += 4 {
		xs, ys := x[i:i+4:i+4], y[i:i+4:i+4]
		result += float64(float64(xs[0])*float64(ys[0])) + float64(float64(xs[1])*float64(ys[1])) +
			float64(float64(xs[2])*float64(ys[2])) + float64(float64(xs[3])*float64(ys[3]))
	}
	for ; i < n; i++ {
		result += float64(float64(x[i]) * float64(y[i]))
	}
	return result
}

// silkAutocorrLagsF32 sets each out[k] to silkInnerProductF32 of x and its
// own copy first+k samples later, over their common length. The groups of
// four samples that all lags of a block share are summed side by side.
func silkAutocorrLagsF32(x []float32, first int, out []float64) {
	const block = 8
	for len(out) > 0 {
		m := min(block, len(out))
		lanes := (m + 3) &^ 3
		var sums [block]float64
		groups := max(0, (len(x)-(first+lanes-1))/4)
		if groups > 0 {
			kernels.LagProducts64(x, x[first:], groups, sums[:lanes])
		}
		for k := range out[:m] {
			y := x[first+k:]
			a := x[:len(y)]
			result := sums[k]
			i := 4 * groups
			for ; i < len(y)-3; i += 4 {
				xs, ys := a[i:i+4:i+4], y[i:i+4:i+4]
				result += float64(float64(xs[0])*float64(ys[0])) + float64(float64(xs[1])*float64(ys[1])) +
					float64(float64(xs[2])*float64(ys[2])) + float64(float64(xs[3])*float64(ys[3]))
			}
			for ; i < len(y); i++ {
				result += float64(float64(a[i]) * float64(y[i]))
			}
			out[k] = result
		}
		first += m
		out = out[m:]
	}
}

func silkInnerProductFLP32(x, y []float64, n int) float64 {
	result := 0.0
	i := 0
	x, y = x[:n], y[:n]
	for ; i < n-3; i += 4 {
		xs, ys := x[i:i+4:i+4], y[i:i+4:i+4]
		result += float64(silkFloat32Value(xs[0])*silkFloat32Value(ys[0])) +
			float64(silkFloat32Value(xs[1])*silkFloat32Value(ys[1])) +
			float64(silkFloat32Value(xs[2])*silkFloat32Value(ys[2])) +
			float64(silkFloat32Value(xs[3])*silkFloat32Value(ys[3]))
	}
	for ; i < n; i++ {
		result += float64(silkFloat32Value(x[i]) * silkFloat32Value(y[i]))
	}
	return result
}

// A2NLSF fixed-point constants from libopus silk/A2NLSF.c and silk/define.h.
const (
	binDivStepsA2NLSF   = 3   // BIN_DIV_STEPS_A2NLSF_FIX
	maxIterationsA2NLSF = 16  // MAX_ITERATIONS_A2NLSF_FIX
	lsfCosTabSz         = 128 // LSF_COS_TAB_SZ_FIX
)

// silkA2NLSFTransPoly ports silk_A2NLSF_trans_poly: transforms a polynomial
// from cos(n*f) to cos(f)^n.
func silkA2NLSFTransPoly(p []int32, dd int) {
	for k := 2; k <= dd; k++ {
		for n := dd; n > k; n-- {
			p[n-2] -= p[n]
		}
		p[k-2] -= p[k] << 1
	}
}

// silkA2NLSFEvalPoly ports silk_A2NLSF_eval_poly (returns Q16).
func silkA2NLSFEvalPoly(p []int32, x int32, dd int) int32 {
	y32 := p[dd] // Q16
	xQ16 := x << 4
	for n := dd - 1; n >= 0; n-- {
		y32 = silkSMLAWW(p[n], y32, xQ16)
	}
	return y32
}

// silkA2NLSFInit ports silk_A2NLSF_init: builds the even/odd polynomials P, Q
// in the cos(f)^n basis from the Q16 filter coefficients.
func silkA2NLSFInit(aQ16, P, Q []int32, dd int) {
	P[dd] = 1 << 16
	Q[dd] = 1 << 16
	for k := 0; k < dd; k++ {
		P[k] = -aQ16[dd-k-1] - aQ16[dd+k]
		Q[k] = -aQ16[dd-k-1] + aQ16[dd+k]
	}
	// Divide out the known roots: z = -1 in P, z = 1 in Q.
	for k := dd; k > 0; k-- {
		P[k-1] -= P[k]
		Q[k-1] += Q[k]
	}
	silkA2NLSFTransPoly(P, dd)
	silkA2NLSFTransPoly(Q, dd)
}

// silkA2NLSF ports silk_A2NLSF: computes NLSFs in Q15 from monic whitening
// filter coefficients in Q16. aQ16 is bandwidth-expanded in place until all
// roots are found. The order d must be even.
func silkA2NLSF(NLSF []int16, aQ16 []int32, d int) {
	dd := d >> 1
	var pBuf, qBuf [silkMaxLPCOrder/2 + 1]int32
	var P, Q []int32
	if dd < len(pBuf) {
		P, Q = pBuf[:dd+1], qBuf[:dd+1]
	} else {
		P, Q = make([]int32, dd+1), make([]int32, dd+1)
	}
	PQ := [2][]int32{P, Q}

	silkA2NLSFInit(aQ16, P, Q, dd)

	p := P
	xlo := silkLSFCosTabFixQ12[0] // Q12
	ylo := silkA2NLSFEvalPoly(p, xlo, dd)

	var rootIx int
	if ylo < 0 {
		NLSF[0] = 0
		p = Q
		ylo = silkA2NLSFEvalPoly(p, xlo, dd)
		rootIx = 1
	}

	k := 1
	iter := 0
	var thr int32
	for {
		xhi := silkLSFCosTabFixQ12[k]
		yhi := silkA2NLSFEvalPoly(p, xhi, dd)

		if (ylo <= 0 && yhi >= thr) || (ylo >= 0 && yhi <= -thr) {
			if yhi == 0 {
				thr = 1
			} else {
				thr = 0
			}
			// Binary division.
			ffrac := int32(-256)
			for m := 0; m < binDivStepsA2NLSF; m++ {
				xmid := silkRShiftRound(int64(xlo+xhi), 1)
				ymid := silkA2NLSFEvalPoly(p, xmid, dd)
				if (ylo <= 0 && ymid >= 0) || (ylo >= 0 && ymid <= 0) {
					xhi = xmid
					yhi = ymid
				} else {
					xlo = xmid
					ylo = ymid
					ffrac += 128 >> uint(m)
				}
			}
			// Interpolate.
			if silkAbs32(ylo) < 65536 {
				den := ylo - yhi
				nom := (ylo << (8 - binDivStepsA2NLSF)) + (den >> 1)
				if den != 0 {
					ffrac += nom / den
				}
			} else {
				ffrac += ylo / ((ylo - yhi) >> (8 - binDivStepsA2NLSF))
			}
			val := (int32(k) << 8) + ffrac
			if val > math.MaxInt16 {
				val = math.MaxInt16
			}
			NLSF[rootIx] = int16(val)

			rootIx++
			if rootIx >= d {
				return // Found all roots.
			}
			p = PQ[rootIx&1]
			xlo = silkLSFCosTabFixQ12[k-1]
			ylo = int32(1-(rootIx&2)) << 12
		} else {
			k++
			xlo = xhi
			ylo = yhi
			thr = 0

			if k > lsfCosTabSz {
				iter++
				if iter > maxIterationsA2NLSF {
					// Set NLSFs to white spectrum and exit.
					NLSF[0] = int16((1 << 15) / (d + 1))
					for k = 1; k < d; k++ {
						NLSF[k] = NLSF[k-1] + NLSF[0]
					}
					return
				}
				// Apply progressively more bandwidth expansion and retry.
				silkBWExpander32(aQ16, d, 65536-(1<<uint(iter)))
				silkA2NLSFInit(aQ16, P, Q, dd)
				p = P
				xlo = silkLSFCosTabFixQ12[0]
				ylo = silkA2NLSFEvalPoly(p, xlo, dd)
				if ylo < 0 {
					NLSF[0] = 0
					p = Q
					ylo = silkA2NLSFEvalPoly(p, xlo, dd)
					rootIx = 1
				} else {
					rootIx = 0
				}
				k = 1
			}
		}
	}
}

// silkA2NLSFFLP ports silk_A2NLSF_FLP: converts float LPC coefficients to Q15
// NLSFs by quantizing to Q16 and running the fixed-point root finder.
func silkA2NLSFFLP(pAR []float64, order int) []int16 {
	aFixQ16 := make([]int32, order)
	for i := 0; i < order; i++ {
		aFixQ16[i] = silkFloat2Int(pAR[i] * 65536.0)
	}
	NLSF := make([]int16, order)
	silkA2NLSF(NLSF, aFixQ16, order)
	return NLSF
}
