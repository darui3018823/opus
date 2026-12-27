package kernels

// InnerProductF32 returns the dot product of x[:n] and y[:n] accumulated in
// float64 with the four-sample grouping of silk_inner_product_FLP:
//
//	result += (((p0 + p1) + p2) + p3)
//
// where each product is float64(x[i]) * float64(y[i]) (no FMA).
func InnerProductF32(x, y []float32) float64 {
	n := len(x)
	if n == 0 {
		return 0
	}
	y = y[:n]
	done, result := innerProductF32Arch(x, y)
	i := done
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

// EnergyF32 returns the energy of x accumulated in float64 with the
// four-sample grouping of silk_energy_FLP (no FMA).
func EnergyF32(x []float32) float64 {
	n := len(x)
	if n == 0 {
		return 0
	}
	done, result := energyF32Arch(x)
	i := done
	for ; i < n-3; i += 4 {
		xs := x[i : i+4 : i+4]
		x0, x1, x2, x3 := float64(xs[0]), float64(xs[1]), float64(xs[2]), float64(xs[3])
		result += float64(x0*x0) + float64(x1*x1) + float64(x2*x2) + float64(x3*x3)
	}
	for ; i < n; i++ {
		v := float64(x[i])
		result += float64(v * v)
	}
	return result
}
