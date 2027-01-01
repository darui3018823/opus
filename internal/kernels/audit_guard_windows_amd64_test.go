//go:build amd64 && windows && !purego

package kernels

import (
	"syscall"
	"testing"
	"unsafe"
)

var (
	modkernel32      = syscall.NewLazyDLL("kernel32.dll")
	procVirtualAlloc = modkernel32.NewProc("VirtualAlloc")
	procVirtualFree  = modkernel32.NewProc("VirtualFree")
	procVirtualProt  = modkernel32.NewProc("VirtualProtect")
)

const (
	memCommit     = 0x1000
	memReserve    = 0x2000
	memRelease    = 0x8000
	pageNoAccess  = 0x01
	pageReadWrite = 0x04
	guardPageSize = 4096
)

// guardBuf allocates [NOACCESS][RW data pages...][NOACCESS] so any 1-byte
// under-read/under-write or over-read/over-write faults immediately.
type guardBuf struct {
	base  uintptr
	data  unsafe.Pointer
	pages int
}

func newGuardBuf(t *testing.T, minBytes int) *guardBuf {
	t.Helper()
	pages := (minBytes + guardPageSize - 1) / guardPageSize
	if pages < 1 {
		pages = 1
	}
	total := uintptr(pages+2) * guardPageSize
	addr, _, err := procVirtualAlloc.Call(0, total, memReserve|memCommit, pageReadWrite)
	if addr == 0 {
		t.Fatalf("VirtualAlloc(%d): %v", total, err)
	}
	var old uint32
	r1, _, err := procVirtualProt.Call(addr, guardPageSize, pageNoAccess, uintptr(unsafe.Pointer(&old)))
	if r1 == 0 {
		procVirtualFree.Call(addr, 0, memRelease)
		t.Fatalf("VirtualProtect head: %v", err)
	}
	tail := addr + uintptr(pages+1)*guardPageSize
	r1, _, err = procVirtualProt.Call(tail, guardPageSize, pageNoAccess, uintptr(unsafe.Pointer(&old)))
	if r1 == 0 {
		procVirtualFree.Call(addr, 0, memRelease)
		t.Fatalf("VirtualProtect tail: %v", err)
	}
	gb := &guardBuf{base: addr, data: unsafe.Add(nil, addr+guardPageSize), pages: pages}
	t.Cleanup(func() {
		procVirtualFree.Call(gb.base, 0, memRelease)
	})
	return gb
}

// sliceAtEnd returns a slice of n elements of T ending flush against the
// trailing NOACCESS guard page. Any 1-byte over-read or over-write faults.
func sliceAtEnd[T any](gb *guardBuf, n int) []T {
	var zero T
	sz := int(unsafe.Sizeof(zero))
	bytes := n * sz
	capBytes := gb.pages * guardPageSize
	if bytes > capBytes {
		panic("guardBuf too small")
	}
	if n == 0 {
		return nil
	}
	ptr := (*T)(unsafe.Add(gb.data, capBytes-bytes))
	s := unsafe.Slice(ptr, n)
	clear(s)
	return s
}

// sliceAtStart returns a slice of n elements of T starting flush against the
// leading NOACCESS guard page.
func sliceAtStart[T any](gb *guardBuf, n int) []T {
	var zero T
	sz := int(unsafe.Sizeof(zero))
	if n*sz > gb.pages*guardPageSize {
		panic("guardBuf too small")
	}
	if n == 0 {
		return nil
	}
	ptr := (*T)(gb.data)
	s := unsafe.Slice(ptr, n)
	clear(s)
	return s
}

// structInGuard places a zeroed T flush against either the head or tail guard
// page, preserving T's natural alignment.
func structInGuard[T any](gb *guardBuf, atEnd bool) *T {
	var zero T
	sz := int(unsafe.Sizeof(zero))
	al := int(unsafe.Alignof(zero))
	capBytes := gb.pages * guardPageSize
	if sz > capBytes {
		panic("guardBuf too small")
	}
	off := 0
	if atEnd {
		off = (capBytes - sz) &^ (al - 1)
	}
	p := (*T)(unsafe.Add(gb.data, off))
	*p = zero
	return p
}

// TestAuditGuardPages runs every amd64 kernel with inputs and outputs placed
// flush against NOACCESS head and tail guard pages across all CPU paths.
func TestAuditGuardPages(t *testing.T) {
	gbA := newGuardBuf(t, 65536)
	gbB := newGuardBuf(t, 65536)
	gbC := newGuardBuf(t, 65536)
	gbD := newGuardBuf(t, 65536)
	gbE := newGuardBuf(t, 65536)
	gbS1 := newGuardBuf(t, 65536)
	gbS2 := newGuardBuf(t, 65536)

	for _, atEnd := range []bool{true, false} {
		mode := "tail_guard"
		if !atEnd {
			mode = "head_guard"
		}
		mkF32 := func(gb *guardBuf, n int) []float32 {
			if atEnd {
				return sliceAtEnd[float32](gb, n)
			}
			return sliceAtStart[float32](gb, n)
		}
		mkF64 := func(gb *guardBuf, n int) []float64 {
			if atEnd {
				return sliceAtEnd[float64](gb, n)
			}
			return sliceAtStart[float64](gb, n)
		}
		mkI32 := func(gb *guardBuf, n int) []int32 {
			if atEnd {
				return sliceAtEnd[int32](gb, n)
			}
			return sliceAtStart[int32](gb, n)
		}
		mkI16 := func(gb *guardBuf, n int) []int16 {
			if atEnd {
				return sliceAtEnd[int16](gb, n)
			}
			return sliceAtStart[int16](gb, n)
		}
		mkI8 := func(gb *guardBuf, n int) []int8 {
			if atEnd {
				return sliceAtEnd[int8](gb, n)
			}
			return sliceAtStart[int8](gb, n)
		}
		mkU8 := func(gb *guardBuf, n int) []uint8 {
			if atEnd {
				return sliceAtEnd[uint8](gb, n)
			}
			return sliceAtStart[uint8](gb, n)
		}
		mkI64 := func(gb *guardBuf, n int) []int64 {
			if atEnd {
				return sliceAtEnd[int64](gb, n)
			}
			return sliceAtStart[int64](gb, n)
		}

		t.Run(mode, func(t *testing.T) {
			withAllCPUPaths(t, func(t *testing.T) {
				lens := []int{0, 1, 2, 3, 4, 5, 7, 8, 9, 15, 16, 17, 23, 24, 25, 31, 32, 33, 48, 63, 64, 65}

				// bands
				for _, n := range lens {
					for _, stride := range []int{1, 2, 3, 4, 8} {
						Haar(mkF32(gbA, n), mkF32(gbB, n), stride)
						Haar(mkF32(gbA, n), mkF32(gbA, n), stride)
					}
					StereoMerge(mkF32(gbA, n), mkF32(gbB, n), 0.5, 0.7, 0.8)
				}

				// celtana
				for _, n := range lens {
					CountBelow(mkF32(gbA, n), 1.0)
					DownmixClamp(mkF32(gbA, n), mkF64(gbB, n), false)
					DownmixClamp(mkF32(gbA, n), mkF64(gbB, 2*n), true)
				}
				rows := structInGuard[[5][176]float32](gbS1, atEnd)
				for n := 8; n <= 176; n += 8 {
					AbsSumEstimates(rows, n)
				}

				// comb
				for _, n := range []int{0, 1, 3, 4, 5, 7, 8, 15, 16, 17} {
					for _, p := range []int{6, 7, 15, 16} {
						start := p + 2
						x := mkF32(gbA, start+n)
						y := mkF32(gbB, n)
						CombConst(y, x, start, n, p, 0.5, 0.2, 0.1)
						CombConst(x[start:], x, start, n, p, 0.5, 0.2, 0.1)
						g := structInGuard[CombGains](gbS1, atEnd)
						w := mkF32(gbC, n)
						CombOverlap(y, x, start, n, p, p, g, w)
						CombOverlap(x[start:], x, start, n, p, p, g, w)
					}
				}

				// convert
				for _, n := range lens {
					Float64sToFloat32s(mkF32(gbA, n), mkF64(gbB, n))
					Float32sToFloat64s(mkF64(gbA, n), mkF32(gbB, n))
					Float64sToInt16s(mkI16(gbA, n), mkF64(gbB, n), 32768)
				}

				// cwrsi (with tables in guard pages too)
				gRows := structInGuard[[CWRSIRowsLarge][CWRSIRowsSmall]uint32](gbS1, atEnd)
				*gRows = *testPVQRows
				gWide := structInGuard[[CWRSIRowsSmall][CWRSIRowsLarge]uint32](gbS2, atEnd)
				*gWide = *testPVQWide
				for _, n := range []int{2, 3, 4, 5, 15, 16, 17, 32, 176} {
					for _, k := range []int{0, 1, 2, 3, 4, 8, 14} {
						if min(n, k+1) >= CWRSIRowsSmall || max(n, k+1) >= CWRSIRowsLarge {
							continue
						}
						y := mkI32(gbA, n)
						CWRSI(y, k, 0, gRows, gWide, 8)
					}
				}

				// deemph
				for _, n := range []int{0, 1, 479, 480, 488, 960} {
					x0 := mkF32(gbA, n)
					x1 := mkF32(gbB, n)
					if n > 0 {
						x0[n/4] = 1
					}
					out := mkF32(gbC, 2*n)
					mem := structInGuard[[2]float32](gbS1, atEnd)
					Deemphasis2(out, x0, x1, mem, false)
					Deemphasis2(out, x0, x1, mem, true)
				}

				// dotf32 & estimate
				for _, n := range lens {
					InnerProductF32(mkF32(gbA, n), mkF32(gbB, n))
					EnergyF32(mkF32(gbA, n))
					DotEstimate32(mkF32(gbA, n), mkF32(gbB, n))
					StereoAbsEstimate(mkF32(gbA, n), mkF32(gbB, n))
				}

				// exp2
				for _, n := range lens {
					Exp2s(mkF32(gbA, n), mkF32(gbB, n))
					Exp2s(mkF32(gbA, n), mkF32(gbA, n))
				}

				// fft
				for _, groups := range []int{0, 1, 2, 3, 4, 5} {
					FFTFirst4(mkF32(gbA, 8*groups), groups)
					FFTRadix2(mkF32(gbA, 16*groups), groups)
				}
				for _, sh := range fftShapes {
					p, m, groups, mm := sh[0], sh[1], sh[2], sh[3]
					f := mkF32(gbA, 2*((groups-1)*mm+p*m))
					tw := mkF32(gbB, 2*(p-1)*m)
					switch p {
					case 3:
						FFTRadix3(f, tw, 0.5, m, groups, mm)
					case 4:
						FFTRadix4(f, tw, m, groups, mm)
					case 5:
						FFTRadix5(f, tw, [2]float32{0.3, 0.9}, [2]float32{-0.8, 0.5}, m, groups, mm)
					}
				}

				// fir8 (SSE2 and periodic AVX2 paths with exact minimal buf)
				table := structInGuard[FIR8Table](gbS1, atEnd)
				for _, inc := range []int32{21846, 32768, 43691, 65536, 100000} {
					for _, n := range []int{0, 1, 4, 8, 16, 24, 48, 72, 160, 480} {
						for _, idx0 := range []int32{0, 1000, 0xFFFF} {
							n4 := n &^ 3
							needBuf := 8
							if n4 > 0 {
								last := int64(idx0) + int64(n4-1)*int64(inc)
								needBuf = int(last>>16) + 8
							}
							dst := mkI16(gbA, n)
							buf := mkI16(gbB, needBuf)
							FIR8Interp(dst, buf, table, idx0, inc)
						}
					}
				}

				// gather & interleave
				for _, stride := range []int{1, 2, 3, 4, 8, 12} {
					for _, n := range []int{0, 1, 3, 4, 5, 8, 9} {
						Deinterleave(mkF32(gbA, n*stride), mkF32(gbB, n*stride), stride)
						Interleave(mkF32(gbA, n*stride), mkF32(gbB, n*stride), stride)
					}
				}

				// i16
				for _, n := range lens {
					Int16ToFloat32(mkF32(gbA, n), mkI16(gbB, n))
					InterleaveInt16(mkF32(gbA, 2*n), mkI16(gbB, n), mkI16(gbC, n))
					InterleavePCM16(mkI16(gbA, 2*n), mkI16(gbB, n), mkI16(gbC, n))
					AddFloat32(mkF32(gbA, n), mkF32(gbB, n))
					WithinUnit(mkF32(gbA, n))
				}

				// mdct / imdct
				for _, n4 := range []int{0, 1, 3, 4, 5, 8, 12, 16, 20, 24, 60} {
					perm := make([]int, n4)
					for i := range perm {
						perm[i] = n4 - 1 - i
					}
					br := NewBitRev(perm)
					IMDCTPreRotate(mkF32(gbA, 2*n4), mkF32(gbB, 2*n4), mkF32(gbC, 2*n4), br, n4)
					IMDCTPostRotate(mkF32(gbA, 2*n4), mkF32(gbB, 2*n4), mkF32(gbC, 2*n4), n4)
					MDCTPreRotate(mkF32(gbA, 2*n4), mkF32(gbB, 2*n4), mkF32(gbC, 2*n4), 0.5, br, n4)
					MDCTPostRotate(mkF32(gbA, 2*n4), mkF32(gbB, 2*n4), mkF32(gbC, 2*n4), n4)
				}
				for _, wlen := range []int{0, 2, 4, 8, 10, 16, 18, 24, 32, 120} {
					TDACWindow(mkF32(gbA, wlen), mkF32(gbB, wlen))
				}
				for _, ov := range []int{0, 4, 8, 12, 16, 20, 24, 32, 120} {
					for _, n := range []int{ov, ov + 4, ov + 8, ov + 16, ov + 24} {
						if n == 0 {
							continue
						}
						MDCTFold(mkF32(gbA, n), mkF32(gbB, n+ov), mkF32(gbC, ov), n)
					}
				}

				// input
				for _, n := range lens {
					PreEmphasis(mkF32(gbA, n), mkF64(gbB, n), 0.85, 0)
					PreEmphasisStereo(mkF32(gbA, n), mkF32(gbB, n), mkF64(gbC, 2*n), 0.85, [2]float32{})
					DCRejectStereo(mkF64(gbA, n), mkF64(gbB, n), 0.01, 1e-30, [2]float32{})
					DCRejectStereo(mkF64(gbA, n), mkF64(gbA, n), 0.01, 1e-30, [2]float32{})
					StereoEnergies(mkF64(gbA, n))
					Gain64(mkF64(gbA, n), 0.5)
					bs := structInGuard[[4]float32](gbS1, atEnd)
					BiquadStereo(mkF64(gbA, n), mkF64(gbB, n), [3]float32{1, 0, 0}, [2]float32{0, 0}, 1e-30, bs)
					bm := structInGuard[[2]float32](gbS1, atEnd)
					BiquadMono(mkF64(gbA, n), mkF64(gbB, n), [3]float32{1, 0, 0}, [2]float32{0, 0}, 1e-30, bm)
				}

				// lags
				for _, n := range []int{0, 1, 3, 4, 5, 8, 9, 16, 17} {
					for _, nlags := range []int{0, 1, 7, 8, 9, 15, 16, 17, 25} {
						lags := make([]int, nlags)
						for i := range lags {
							lags[i] = i
						}
						ylen := n
						if nlags > 0 {
							ylen = n + nlags - 1
						}
						LagProducts(mkF32(gbA, n), mkF32(gbB, ylen), lags, mkF32(gbC, nlags))
					}
					for _, g := range []int{0, 1, 2, 3} {
						for _, ns := range []int{0, 1, 3, 4, 5, 8, 9, 16, 17} {
							ylen := 0
							if g > 0 && ns > 0 {
								ylen = 4*g + ns - 1
							}
							LagProducts64(mkF32(gbA, 4*g), mkF32(gbB, ylen), g, mkF64(gbC, ns))
						}
					}
					for _, ord := range []int{0, 1, 4, 10, 16} {
						LPCResidual32(mkF32(gbA, n), mkF32(gbB, n+ord), mkF32(gbC, ord))
					}
				}

				// lpc4 (struct in guard page)
				lpc4 := structInGuard[LPC4](gbS1, atEnd)
				out4 := structInGuard[[4]int32](gbS2, atEnd)
				for _, ord := range []int{1, 10, 16} {
					for _, states := range []int{2, 4} {
						lpc4.SetCoefficients(mkI16(gbA, ord), ord, states)
						lpc4.Predict(0, out4)
						lpc4.Predict(LPCRows-16, out4)
					}
				}

				// lpcanalysis
				for _, ord := range []int{1, 4, 10, 16} {
					for _, n := range []int{0, 1, ord, ord + 3, ord + 4, ord + 5, ord + 8, 40} {
						LPCAnalysisFilter(mkI16(gbA, n), mkI32(gbB, n), mkI16(gbC, ord), n, ord)
					}
				}

				// nlsf (structs in guard pages)
				nlsf := structInGuard[NLSFSearch](gbS1, atEnd)
				shape := structInGuard[NLSFShape](gbS2, atEnd)
				for _, ord := range []int{3, 10, 16} {
					pred := mkU8(gbA, ord)
					rates := mkU8(gbB, 9)
					ecIx := make([]int, ord)
					shape.Set(pred, ecIx, rates)
					nlsf.StepQ16, nlsf.InvStepQ6, nlsf.MuQ20 = 9830, 427, 1000
					nlsf.Limit = 1 << 30
					nlsf.Run(shape, ord)
				}

				// nlsfvq
				for _, ord := range []int{10, 16} {
					for _, ne := range []int{0, 1, 2, 3, 8, 16, 32} {
						NLSFVQErrors(mkI64(gbA, ne), mkI16(gbB, ord), mkU8(gbC, ne*ord), mkI16(gbD, ne*ord), ord)
					}
				}

				// nsqcand (struct in guard page)
				cand := structInGuard[NSQCand4](gbS1, atEnd)
				for _, lam := range []int32{1024, 3000} {
					cand.SetSubframe(0x01000200, 100, lam)
					cand.SetSample(1000, 50, 25)
					cand.Step()
				}

				// nsqplain (struct in guard page)
				np := structInGuard[NSQPlain](gbS1, atEnd)
				np.SetQuantizer(100, 3000)
				for _, n := range []int{1, 7, 8, 9, 15, 16, 40, 80} {
					for _, voiced := range []bool{false, true} {
						lag := 0
						shpPos, predPos := 1, 0
						if voiced {
							lag = 20
							shpPos = 22
							predPos = 24
						}
						b := structInGuard[[5]int16](gbS2, atEnd)
						np.Run(n, &NSQPlainCall{
							Pulses:  mkI16(gbA, n),
							XQ:      mkI16(gbB, n),
							ShpQ14:  mkI32(gbC, shpPos+n),
							ShpPos:  shpPos,
							PredQ15: mkI32(gbD, predPos+n),
							PredPos: predPos,
							Voiced:  voiced,
							Lag:     lag,
							BQ14:    b,
							AQ12:    mkI16(gbE, 16),
							ARQ13:   make([]int16, 16),
						})
					}
				}

				// nsqdeldec (struct in guard page, including 32-byte alignment of work)
				nd := structInGuard[NSQDelDec](gbS1, atEnd)
				for _, n := range []int{1, 4, 8, 40, 80} {
					for _, states := range []int{2, 3, 4} {
						nd.Reset()
						b := structInGuard[[5]int16](gbS2, atEnd)
						nd.Run(&NSQSubframe{
							X:          mkI32(gbA, n),
							States:     states,
							Index:      0,
							Delay:      10,
							Pulses:     mkI16(gbB, n),
							PulsesBase: 0,
							XQ:         mkI16(gbC, n),
							XQBase:     0,
							ShpQ14:     mkI32(gbD, 30+n),
							ShpBase:    30,
							PredQ15:    mkI32(gbE, 30+n),
							PredBase:   30,
							OutFrom:    0,
							Voiced:     true,
							Lag:        20,
							ShpLag:     10,
							PredLag:    10,
							BQ14:       b[:],
							AQ12:       make([]int16, 16),
							ARQ13:      make([]int16, 24),
							WarpQ16:    1000,
							OffsetQ10:  100,
							LambdaQ10:  3000,
						})
					}
				}

				// pcm
				for _, n := range lens {
					Float32ToInt16(mkI16(gbA, n), mkF32(gbB, n))
				}

				// pitchlp
				for _, n := range lens {
					HalfBand2(mkF32(gbA, n), mkF32(gbB, 2*n), false)
					HalfBand2(mkF32(gbA, n), mkF32(gbB, 2*n), true)
					MaxAbs64(mkF64(gbA, n))
					EnergyEstimate64(mkF64(gbA, n))
					AbsSumEstimate32(mkF32(gbA, n))
					for _, ord := range []int{0, 1, 5, 16} {
						FIRInPlace32(mkF32(gbA, n), mkF32(gbB, ord))
					}
				}

				// plcfilter
				num := structInGuard[[PLCOrder]float32](gbS1, atEnd)
				hist := structInGuard[[PLCOrder]float32](gbS2, atEnd)
				for _, n := range []int{0, 1, 4, 15, 16, 17, 32, 33} {
					FIR24(mkF32(gbA, n), mkF32(gbB, n+PLCOrder), num)
				}
				for _, n := range []int{0, 4, 8, 12, 16, 64} {
					IIR24(mkF32(gbA, n), num, hist)
				}

				// pvq (struct + x/iy in guard pages: VMASKMOVPS / VPMASKMOVD)
				pvq := structInGuard[PVQSearch](gbS1, atEnd)
				for _, n := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 15, 16, 17, 175, 176} {
					x := mkF32(gbA, n)
					for i := range x {
						x[i] = float32(i + 1)
					}
					pvq.Load(x)
					pvq.Place(n, 5, 0, 0)
					iy := mkI32(gbB, n)
					pvq.Pulses(iy)
				}

				// scale & scaleq16
				for _, n := range lens {
					Scale(mkF32(gbA, n), mkF32(gbB, n), 0.5)
					ScaleInt32(mkF32(gbA, n), mkI32(gbB, n), 0.5)
					Sum32(mkF32(gbA, n), mkF32(gbB, n), mkF32(gbC, n))
					Mul32(mkF32(gbA, n), mkF32(gbB, n), mkF32(gbC, n))
					ScaleQ16(mkI32(gbA, n), 1<<15)
					ScaleInt16Q16(mkI32(gbA, n), mkI16(gbB, n), 1<<15)
				}

				// silkana (LTPResidual32, DecimateFold, PolyQ16, Burg)
				b5 := structInGuard[[5]float32](gbS1, atEnd)
				for _, n := range lens {
					LTPResidual32(mkF32(gbA, n), mkF32(gbB, n), mkF32(gbC, n+4), b5, 0.5)
				}
				fold := structInGuard[FIRFold](gbS1, atEnd)
				for _, ord := range []int{24, 36} {
					fold.Set(mkI16(gbC, ord/2), ord)
					for _, n := range []int{0, 1, 2, 4, 8, 17} {
						inc := int32(2 << 16)
						needBuf := ord
						if n > 0 {
							needBuf = int((int64(n-1)*int64(inc))>>16) + ord
						}
						DecimateFold(mkI16(gbA, n), mkI32(gbB, needBuf), fold, inc)
					}
				}
				py := structInGuard[[8]int32](gbS1, atEnd)
				pp := structInGuard[[9]int32](gbS2, atEnd)
				var pq [9]int32
				var px [8]int32
				for dd := 0; dd <= 8; dd++ {
					PolyQ16(py, pp, &pq, &px, dd)
				}
				burg := structInGuard[Burg](gbS1, atEnd)
				for nb := 0; nb <= 4; nb++ {
					burg.Load(mkF32(gbA, nb*32), 32, nb, BurgOrder)
					for n := 0; n < BurgOrder; n++ {
						burg.Step(n)
					}
				}

				// silkdec, silkltp, silksynth
				for _, n := range lens {
					SilkExcitation(mkI32(gbA, n), mkI16(gbB, n), 100, 12345)
					StereoMSToLR(mkI16(gbA, n), mkI16(gbB, n), mkI16(gbC, n+2), mkI16(gbD, n+2), [2]int32{1, 2}, [2]int32{3, 4})
					GainToInt16(mkI16(gbA, n), mkI32(gbB, n), 1024)
					bl := structInGuard[[5]int16](gbS1, atEnd)
					for _, lag := range []int{3, 9, 10, 11, 20} {
						LTPSynth(mkI32(gbA, lag+2+n), mkI32(gbB, n), mkI32(gbC, n), lag, bl)
					}
					for _, ord := range []int{0, 4, 5, 10, 16} {
						s := mkI32(gbA, SynthOrder+n)
						res := mkI32(gbB, n)
						LPCSynth(s, res, mkI16(gbC, ord))
						LPCSynth(s, s[SynthOrder:], mkI16(gbC, ord))
					}
				}

				// tonal (TonalPhase, TonalEnergy, GemmAccum in guard pages)
				bins := structInGuard[TonalBins](gbS1, atEnd)
				re := structInGuard[[480]float32](gbS2, atEnd)
				im := structInGuard[[480]float32](gbA, atEnd)
				TonalPhase(bins, re, im)
				TonalEnergy(bins, re, im)
				for _, rows := range []int{0, 1, 7, 8, 9, 23, 24, 25, 32, 33} {
					for _, cols := range []int{0, 1, 2, 5} {
						stride := rows + 3
						wlen := 0
						if rows > 0 && cols > 0 {
							wlen = (cols-1)*stride + rows
						}
						GemmAccum(mkF32(gbA, rows), mkI8(gbB, wlen), rows, stride, mkF32(gbC, cols))
					}
				}

				// transient
				tf := structInGuard[TransientForward](gbS1, atEnd)
				for _, n := range []int{0, 1, 5, 6, 7, 8, 10, 16, 17, 32} {
					for _, lagEnd := range []int{0, 1, 12, 13, 16, 20, 32} {
						xlen := 0
						if lagEnd > 0 {
							xlen = lagEnd + 64
						}
						tf.Run(mkF32(gbA, 2*n), mkF32(gbB, 2*n), mkF32(gbC, n), mkF32(gbD, n), 0.1, mkF32(gbE, xlen), lagEnd)
					}
				}

				// up2hq
				for _, n := range lens {
					s0 := structInGuard[[6]int32](gbS1, atEnd)
					s1 := structInGuard[[6]int32](gbS2, atEnd)
					Up2HQ(mkI16(gbA, 2*n), mkI16(gbB, n), s0)
					Up2HQ2(mkI16(gbA, 2*n), mkI16(gbB, 2*n), mkI16(gbC, n), mkI16(gbD, n), s0, s1)
				}

				// vqwmat
				xx := structInGuard[[25]int32](gbS1, atEnd)
				nx := structInGuard[[5]int32](gbS2, atEnd)
				for _, g := range []int{0, 1, 2, 5} {
					var cols [][5][8]int32
					if atEnd {
						cols = sliceAtEnd[[5][8]int32](gbB, g)
					} else {
						cols = sliceAtStart[[5][8]int32](gbB, g)
					}
					VQWMatScores(mkI32(gbA, 8*g), xx, nx, cols)
				}

				// warpedac
				wc := structInGuard[[MaxShapeOrder + 1][4]float64](gbS1, atEnd)
				for _, ord := range []int{2, 4, 6, 16, 24} {
					for _, n := range []int{0, 1, 4, 5, 6, 9, 10, 11} {
						var wx [][4]float64
						if atEnd {
							wx = sliceAtEnd[[4]float64](gbA, n)
						} else {
							wx = sliceAtStart[[4]float64](gbA, n)
						}
						WarpedAutocorr4(wc, wx, ord, 0.15)
					}
				}

				// warpedar (struct in guard page)
				war := structInGuard[WarpedAR4](gbS1, atEnd)
				wdiff := structInGuard[[4]int32](gbS2, atEnd)
				var wlf, wout [4]int32
				for _, ord := range []int{2, 6, 16, 24} {
					for _, states := range []int{2, 4} {
						war.SetCoefficients(mkI16(gbA, ord), ord, 1000, 500, states)
						war.Step(wdiff, &wlf, &wout)
					}
				}

				// xcorr
				for _, length := range []int{0, 1, 3, 4, 7, 8, 17} {
					for _, mp := range []int{0, 1, 2, 3, 4, 5, 7, 8, 9, 15, 16, 17, 31, 32, 33, 40} {
						ylen := 0
						if mp > 0 {
							ylen = length + mp - 1
						}
						PitchXcorr32(mkF32(gbA, length), mkF32(gbB, ylen), mkF32(gbC, mp), length, mp)
					}
				}
			})
		})
	}
}
