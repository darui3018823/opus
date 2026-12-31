package celt

import (
	"math"

	"github.com/darui3018823/opus/internal/entcode"
)

// Float32-faithful ports of the libopus float build's encoder-side energy
// quantisation (celt/quant_bands.c: loss_distortion, quant_coarse_energy_impl,
// quant_coarse_energy, quant_fine_energy, quant_energy_finalise). celt_glog,
// opus_val16 and opus_val32 are all float there, and the fixed-point shift
// macros are identities, so every arithmetic step below rounds to float32.
// The slices are the encoder's float64 storage but hold float32 values.

// lossDistortion mirrors loss_distortion: min(200, Σ (eBands-oldEBands)²).
func lossDistortion(eBands, oldEBands []float64, start, end, nbEBands, C int) float32 {
	var dist float32
	for c := 0; c < C; c++ {
		for i := start; i < end; i++ {
			d := float32(eBands[i+c*nbEBands]) - float32(oldEBands[i+c*nbEBands])
			dist += float32(d * d)
		}
	}
	if dist > 200 {
		return 200
	}
	return dist
}

// quantCoarseEnergyImpl mirrors quant_coarse_energy_impl. It writes the intra
// flag when it fits, codes one residual per band and channel, updates
// oldEBands in place and returns the badness (Σ|qi0-qi|).
func quantCoarseEnergyImpl(enc *entcode.Encoder, start, end int, eBands, oldEBands []float64,
	budget, tell int, probTables *[21]entcode.LaplaceTable, errOut []float64, C, lm int, intra bool, maxDecay float32, nbEBands int, lfe bool) int {
	badness := 0
	var prev [2]float32
	var coef, beta float32
	if tell+3 <= budget {
		enc.EncodeBitLogp(intra, 3)
	}
	if intra {
		coef = 0
		beta = float32(betaIntra)
	} else {
		beta = float32(betaCoef[lm])
		coef = float32(predCoef[lm])
	}
	for i := start; i < end; i++ {
		tb := &probTables[min(i, 20)]
		for c := 0; c < C; c++ {
			idx := i + c*nbEBands
			x := float32(eBands[idx])
			oldE := float32(oldEBands[idx])
			if oldE < -9 {
				oldE = -9
			}
			f := float32(x-float32(coef*oldE)) - prev[c]
			// Rounding to nearest integer here is really important!
			qi := int(math.Floor(float64(float32(0.5) + f)))
			decayBound := float32(oldEBands[idx])
			if decayBound < -28 {
				decayBound = -28
			}
			decayBound -= maxDecay
			// Prevent the energy from going down too quickly (e.g. for bands
			// that have just one bin).
			if qi < 0 && x < decayBound {
				qi += int(decayBound - x)
				if qi > 0 {
					qi = 0
				}
			}
			qi0 := qi
			// If we don't have enough bits to encode all the energy, just
			// assume something safe.
			tell = enc.ECTell()
			bitsLeft := budget - tell - 3*C*(end-i)
			if i != start && bitsLeft < 30 {
				if bitsLeft < 24 && qi > 1 {
					qi = 1
				}
				if bitsLeft < 16 && qi < -1 {
					qi = -1
				}
			}
			if lfe && i >= 2 && qi > 0 {
				qi = 0
			}
			switch {
			case budget-tell >= 15:
				enc.EncodeLaplaceTable(&qi, tb)
			case budget-tell >= 2:
				if qi < -1 {
					qi = -1
				}
				if qi > 1 {
					qi = 1
				}
				enc.EncodeIcdf(encodeSmallEnergySym(qi), smallEnergyIcdf, 2)
			case budget-tell >= 1:
				if qi > 0 {
					qi = 0
				}
				enc.EncodeBitLogp(qi < 0, 1)
			default:
				qi = -1
			}
			errOut[idx] = float64(f - float32(qi))
			if qi0 > qi {
				badness += qi0 - qi
			} else {
				badness += qi - qi0
			}
			q := float32(qi)
			tmp := float32(float32(coef*oldE)+prev[c]) + q
			oldEBands[idx] = float64(tmp)
			prev[c] = float32(prev[c]+q) - float32(beta*q)
		}
	}
	if lfe {
		return 0
	}
	return badness
}

// eProbSizes has the frequencies of eProbTables' models.
var eProbSizes = func() (t [4][2][21]entcode.LaplaceSizes) {
	for lm := range t {
		for intra := range t[lm] {
			for b := range t[lm][intra] {
				t[lm][intra][b] = eProbTables[lm][intra][b].Sizes()
			}
		}
	}
	return
}()

// coarsePass is the outcome of quant_coarse_energy_impl for one of the two
// predictors, with the values of all channels of a band next to each other.
type coarsePass struct {
	tell     entcode.Counter
	qi       [2 * MaxBands]int32
	old, err [2 * MaxBands]float32
}

// coarseEnergyPasses runs quant_coarse_energy_impl without writing the
// symbols, for the inter predictor (0) and the intra predictor (1). Side by
// side, their chains of dependent operations overlap. It returns false if the bits are so scarce, or a value
// so unusual, that quantCoarseEnergyImpl has to handle the frame. Otherwise
// every residual is coded as it is and the badness is zero.
func coarseEnergyPasses(passes *[2]coarsePass, start, end int, eBands, oldEBands []float64,
	budget, C, lm int, maxDecay float32, nbEBands int) bool {
	coef := [2]float32{float32(predCoef[lm]), 0}
	beta := [2]float32{float32(betaCoef[lm]), float32(betaIntra)}
	var prev [2][2]float32
	k := 0
	for i := start; i < end; i++ {
		// Up to this many bits spent, nothing is limited.
		limit := budget - 3*C*(end-i) - 30
		for c := range C {
			idx := i + c*nbEBands
			x := float32(eBands[idx])
			old := float32(oldEBands[idx])
			oldE := max(old, -9)
			decayBound := max(old, -28) - maxDecay
			for p := range passes {
				pass := &passes[p]
				predicted := float32(coef[p] * oldE)
				before := prev[p][c]
				f := float32(x-predicted) - before
				v := float32(0.5) + f
				if !(v > -1000 && v < 1000) {
					return false
				}
				// floor(v): zero or at least 2^-26, v+1024 is exact.
				qi := int(int32(float64(v)+1024)) - 1024
				if qi < 0 && x < decayBound {
					qi = min(qi+int(decayBound-x), 0)
				}
				size := eProbSizes[lm][p][i][min(iabs(qi), len(entcode.LaplaceSizes{})-1)]
				if pass.tell.ECTell() > limit || size == 0 {
					return false
				}
				pass.tell.Laplace(size, qi == 0)
				q := float32(qi)
				pass.qi[k] = int32(qi)
				pass.err[k] = f - q
				pass.old[k] = float32(predicted+before) + q
				prev[p][c] = float32(before+q) - float32(beta[p]*q)
			}
			k++
		}
	}
	return true
}

// coarseEnergyFast is quantCoarseEnergy's choice between the predictors for
// frames with enough bits for coarseEnergyPasses. When it returns false it has changed nothing.
func (e *Encoder) coarseEnergyFast(enc *entcode.Encoder, start, end int, eBands, oldEBands []float64,
	budget int, errOut []float64, C, lm int, maxDecay float32, intraBias int32, nbEBands int) (coded, intra bool) {
	if e.lfe || end > min(NumBands48000, MaxBands) || enc.ECTell()+3 > budget {
		return false, false
	}
	passes := &e.coarse.passes
	for p := range passes {
		passes[p].tell = enc.Counter()
		passes[p].tell.BitLogp(p == 1, 3)
	}
	if !coarseEnergyPasses(passes, start, end, eBands, oldEBands, budget, C, lm, maxDecay, nbEBands) {
		return false, false
	}
	best := 0
	if int32(passes[0].tell.TellFrac())+intraBias > int32(passes[1].tell.TellFrac()) {
		best = 1
	}
	pass := &passes[best]
	enc.EncodeBitLogp(best == 1, 3)
	k := 0
	for i := start; i < end; i++ {
		for c := range C {
			idx := i + c*nbEBands
			qi := int(pass.qi[k])
			enc.EncodeLaplaceTable(&qi, &eProbTables[lm][best][i])
			errOut[idx] = float64(pass.err[k])
			oldEBands[idx] = float64(pass.old[k])
			k++
		}
	}
	return true, best == 1
}

// quantCoarseEnergy mirrors quant_coarse_energy: the intra decision from the
// delayed-intra distortion follower, the optional two-pass intra/inter
// comparison (complexity >= 4) and the follower update. eBands is bandLogE
// (already biased by the caller), oldEBands the encoder's oldBandE, errOut
// receives the coarse residual for the fine quantiser. It returns whether the
// frame was coded intra.
func (e *Encoder) quantCoarseEnergy(enc *entcode.Encoder, start, end, effEnd int, eBands, oldEBands []float64,
	budget int, errOut []float64, C, lm, nbAvailableBytes int, twoPass bool, nbEBands int) bool {
	lm = lmClamp(lm)
	intra := e.forceIntra || (!twoPass && e.delayedIntra > float32(2*C*(end-start)) && nbAvailableBytes > (end-start)*C)
	intraBias := int32(float32(budget) * e.delayedIntra * float32(e.lossRate) / float32(C*512))
	newDistortion := lossDistortion(eBands, oldEBands, start, effEnd, nbEBands, C)

	tell := enc.ECTell()
	if tell+3 > budget {
		twoPass = false
		intra = false
	}

	maxDecay := float32(16)
	if end-start > 10 {
		if d := float32(0.125) * float32(nbAvailableBytes); d < maxDecay {
			maxDecay = d
		}
	}
	if e.lfe {
		maxDecay = 3
	}
	switch {
	case intra:
		quantCoarseEnergyImpl(enc, start, end, eBands, oldEBands, budget, tell,
			&eProbTables[lm][1], errOut, C, lm, true, maxDecay, nbEBands, e.lfe)
	case !twoPass:
		quantCoarseEnergyImpl(enc, start, end, eBands, oldEBands, budget, tell,
			&eProbTables[lm][0], errOut, C, lm, false, maxDecay, nbEBands, e.lfe)
	default:
		var coded bool
		if coded, intra = e.coarseEnergyFast(enc, start, end, eBands, oldEBands, budget, errOut, C, lm, maxDecay, intraBias, nbEBands); !coded {
			intra = e.coarseEnergySlow(enc, start, end, eBands, oldEBands, budget, tell, errOut, C, lm, maxDecay, intraBias, nbEBands)
		}
	}

	if intra {
		e.delayedIntra = newDistortion
	} else {
		pc := float32(predCoef[lm])
		e.delayedIntra = float32(float32(pc*pc)*e.delayedIntra) + newDistortion
	}
	return intra
}

// coarseEnergySlow is the general choice between the predictors: it codes the
// frame with both and keeps the better one. It returns whether that is intra.
func (e *Encoder) coarseEnergySlow(enc *entcode.Encoder, start, end int, eBands, oldEBands []float64,
	budget, tell int, errOut []float64, C, lm int, maxDecay float32, intraBias int32, nbEBands int) bool {
	encStart := enc.CloneInto(&e.coarse.encStart)
	oldEBandsIntra := growFloat64(e.coarse.oldEBandsIntra, len(oldEBands))
	e.coarse.oldEBandsIntra = oldEBandsIntra
	copy(oldEBandsIntra, oldEBands)
	errIntra := growFloat64(e.coarse.errIntra, len(errOut))
	e.coarse.errIntra = errIntra
	clear(errIntra)
	badness1 := quantCoarseEnergyImpl(enc, start, end, eBands, oldEBandsIntra, budget, tell,
		&eProbTables[lm][1], errIntra, C, lm, true, maxDecay, nbEBands, e.lfe)
	tellIntra := int32(enc.TellFrac())
	encIntra := enc.CloneInto(&e.coarse.encIntra)
	enc.Restore(encStart)
	badness2 := quantCoarseEnergyImpl(enc, start, end, eBands, oldEBands, budget, tell,
		&eProbTables[lm][0], errOut, C, lm, false, maxDecay, nbEBands, e.lfe)
	if badness1 < badness2 || (badness1 == badness2 && int32(enc.TellFrac())+intraBias > tellIntra) {
		enc.Restore(encIntra)
		// OPUS_COPY(..., C*m->nbEBands): the channel-major arrays have an
		// nbEBands stride, so the second channel sits past C*end.
		copy(oldEBands, oldEBandsIntra)
		copy(errOut, errIntra)
		return true
	}
	return false
}

// quantFineEnergy mirrors quant_fine_energy (prev_quant == NULL).
func quantFineEnergy(enc *entcode.Encoder, start, end int, oldEBands, errOut []float64, extraQuant []int, C, nbEBands, storageBits int) {
	for i := start; i < end; i++ {
		if extraQuant[i] <= 0 {
			continue
		}
		if enc.ECTell()+C*extraQuant[i] > storageBits {
			continue
		}
		extra := 1 << uint(extraQuant[i])
		for c := 0; c < C; c++ {
			idx := i + c*nbEBands
			// Has to be without rounding.
			q2 := int(math.Floor(float64(float32(float32(errOut[idx])*1+float32(0.5)) * float32(extra))))
			if q2 > extra-1 {
				q2 = extra - 1
			}
			if q2 < 0 {
				q2 = 0
			}
			enc.EncodeBits(uint32(q2), uint(extraQuant[i]))
			offset := float32(float32(float32(float32(q2)+0.5)*float32(int32(1)<<uint(14-extraQuant[i])))*float32(1.0/16384)) - 0.5
			oldEBands[idx] = float64(float32(oldEBands[idx]) + offset)
			errOut[idx] = float64(float32(errOut[idx]) - offset)
		}
	}
}

// quantEnergyFinalise mirrors quant_energy_finalise.
func quantEnergyFinalise(enc *entcode.Encoder, start, end int, oldEBands, errOut []float64, fineQuant, finePriority []int, bitsLeft, C, nbEBands int) {
	for prio := 0; prio < 2; prio++ {
		for i := start; i < end && bitsLeft >= C; i++ {
			if fineQuant[i] >= MaxFineEnergy || finePriority[i] != prio {
				continue
			}
			for c := 0; c < C; c++ {
				idx := i + c*nbEBands
				q2 := 1
				if float32(errOut[idx]) < 0 {
					q2 = 0
				}
				enc.EncodeBits(uint32(q2), 1)
				offset := float32(float32(float32(float32(q2)-0.5)*float32(int32(1)<<uint(14-fineQuant[i]-1))) * float32(1.0/16384))
				oldEBands[idx] = float64(float32(oldEBands[idx]) + offset)
				errOut[idx] = float64(float32(errOut[idx]) - offset)
				bitsLeft--
			}
		}
	}
}
