package kernels

// NLSFVQErrors computes the stage-1 NLSF VQ error for each entry in cb1Q8 /
// cb1WghtQ9 (len(errs) entries of length order), matching silk_NLSF_VQ:
//
//	diff_Q15  = int32(target[m]) - (int32(cb1Q8[base+m]) << 7)
//	diffw_Q24 = int64(diff_Q15) * int64(cb1WghtQ9[base+m])
//	sum += abs(diffw_Q24 - (pred_Q24 >> 1)); pred_Q24 = diffw_Q24
//
// for m = order-1 down to 0. Callers using the accelerated orders (10, 16)
// must ensure |diffw_Q24| < 2^30 (true for all SILK codebooks).
func NLSFVQErrors(errs []int64, target []int16, cb1Q8 []uint8, cb1WghtQ9 []int16, order int) {
	n := len(errs)
	if n == 0 || order <= 0 {
		return
	}
	_ = target[order-1]
	_ = cb1Q8[n*order-1]
	_ = cb1WghtQ9[n*order-1]
	if nlsfVQErrorsArch(errs, target, cb1Q8, cb1WghtQ9, order) {
		return
	}
	for idx := 0; idx < n; idx++ {
		var sum, predQ24 int64
		base := idx * order
		for m := order - 1; m >= 0; m-- {
			diffQ15 := int64(int32(target[m]) - (int32(cb1Q8[base+m]) << 7))
			diffwQ24 := diffQ15 * int64(cb1WghtQ9[base+m])
			d := diffwQ24 - (predQ24 >> 1)
			if d < 0 {
				d = -d
			}
			sum += d
			predQ24 = diffwQ24
		}
		errs[idx] = sum
	}
}
