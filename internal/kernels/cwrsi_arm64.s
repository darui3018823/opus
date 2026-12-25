//go:build arm64 && go1.27 && !purego

#include "textflag.h"

DATA cwrsiBitsNEON<>+0(SB)/4, $1
DATA cwrsiBitsNEON<>+4(SB)/4, $2
DATA cwrsiBitsNEON<>+8(SB)/4, $4
DATA cwrsiBitsNEON<>+12(SB)/4, $8
GLOBL cwrsiBitsNEON<>(SB), RODATA|NOPTR, $16

// func cwrsiNEON(y *int32, n, k int, i uint32, rows *[256][16]uint32, wide *[16][256]uint32, quadMaxK int) (pos, remK int, remI uint32, yy int32)
TEXT ·cwrsiNEON(SB), NOSPLIT, $0-80
	MOVD  y+0(FP), R0
	MOVD  n+8(FP), R1
	MOVD  k+16(FP), R2
	MOVWU i+24(FP), R3
	MOVD  rows+32(FP), R4
	MOVD  wide+40(FP), R5
	MOVD  quadMaxK+48(FP), R6

	MOVD $0, R7  // pos
	MOVW $0, R8  // yy
	MOVD $cwrsiBitsNEON<>(SB), R9
	VLD1 (R9), [V10.S4]

	// Phase 1: n >= 16 (rows[n][0..k+1], stride 64 bytes per row).
	CMP  $16, R1
	BLT  phase2_check
	LSL  $6, R1, R9
	ADD  R9, R4, R9 // R9 = &rows[n][0]

phase1_loop:
	CMP   $1, R2
	BLE   done
	MOVWU (R9)(R2<<2), R10   // p = row[k]
	ADD   $1, R2, R11
	MOVWU (R9)(R11<<2), R11  // q = row[k+1]
	SUBW  R10, R3, R12       // i - p
	SUBW  R10, R11, R13      // q - p
	CMPW  R13, R12
	BHS   phase1_nz
	MOVW  R12, R3            // i -= p
	MOVW  ZR, (R0)(R7<<2)
	ADD   $1, R7
	SUB   $64, R9
	SUB   $1, R1
	CMP   $16, R1
	BGE   phase1_loop
	B     phase2_check

phase1_nz:
	// neg = -1 if i >= q else 0; if i >= q { i -= q }
	MOVW $0, R14 // neg
	CMPW R11, R3
	BLO  phase1_pos
	SUBW R11, R3, R3
	MOVW $-1, R14

phase1_pos:
	SUB  $1, R2
	MOVW $1, R15 // d = 1
	VDUP R3, V1.S4

phase1_vec:
	CMP  $3, R2
	BLT  phase1_scalar
	SUB  $3, R2, R11
	ADD  R11<<2, R9, R11
	VLD1 (R11), [V0.S4]
	// V2 = (V1 >= V0) unsigned -> 0xffffffff where row[j] <= i
	VCMHS V0.S4, V1.S4, V2.S4
	VAND  V10.B16, V2.B16, V2.B16
	VADDP V2.S4, V2.S4, V2.S4
	VADDP V2.S4, V2.S4, V2.S4
	VMOV  V2.S[0], R12
	CBZ   R12, phase1_vnext
	CLZW  R12, R13
	SUB   $28, R13, R13 // steps in 0..3
	SUB   R13, R2, R2
	ADDW  R13, R15, R15
	MOVWU (R9)(R2<<2), R10
	B     phase1_emit

phase1_vnext:
	SUB  $4, R2
	ADDW $4, R15
	B    phase1_vec

phase1_scalar:
	MOVWU (R9)(R2<<2), R10
	CMPW  R3, R10
	BLS   phase1_emit
	SUB   $1, R2
	ADDW  $1, R15
	B     phase1_scalar

phase1_emit:
	SUBW  R10, R3, R3
	EORW  R14, R15, R11
	SUBW  R14, R11, R11
	MOVW  R11, (R0)(R7<<2)
	MULW  R15, R15, R12
	ADDW  R12, R8, R8
	ADD   $1, R7
	SUB   $64, R9
	SUB   $1, R1
	CMP   $16, R1
	BGE   phase1_loop

	// Phase 2: n in 5..15 (wide[n][0..k+1], stride 1024 bytes per row).
phase2_check:
	CMP $1, R2
	BLE done
	CMP $4, R1
	BLT done
	BNE phase2_init
	CMP R6, R2
	BLE done

phase2_init:
	LSL $10, R1, R9
	ADD R9, R5, R9 // R9 = &wide[n][0]

phase2_loop:
	ADD   $1, R2, R11
	MOVWU (R9)(R11<<2), R11 // q = row[k+1]
	MOVW  $0, R14           // neg
	CMPW  R11, R3
	BLO   phase2_pos
	SUBW  R11, R3, R3
	MOVW  $-1, R14

phase2_pos:
	MOVW $0, R15 // d = 0
	VDUP R3, V1.S4

phase2_vec:
	CMP  $3, R2
	BLT  phase2_scalar
	SUB  $3, R2, R11
	ADD  R11<<2, R9, R11
	VLD1 (R11), [V0.S4]
	VCMHS V0.S4, V1.S4, V2.S4
	VAND  V10.B16, V2.B16, V2.B16
	VADDP V2.S4, V2.S4, V2.S4
	VADDP V2.S4, V2.S4, V2.S4
	VMOV  V2.S[0], R12
	CBZ   R12, phase2_vnext
	CLZW  R12, R13
	SUB   $28, R13, R13
	SUB   R13, R2, R2
	ADDW  R13, R15, R15
	MOVWU (R9)(R2<<2), R10
	B     phase2_emit

phase2_vnext:
	SUB  $4, R2
	ADDW $4, R15
	B    phase2_vec

phase2_scalar:
	MOVWU (R9)(R2<<2), R10
	CMPW  R3, R10
	BLS   phase2_emit
	SUB   $1, R2
	ADDW  $1, R15
	B     phase2_scalar

phase2_emit:
	SUBW R10, R3, R3
	EORW R14, R15, R11
	SUBW R14, R11, R11
	MOVW R11, (R0)(R7<<2)
	MULW R15, R15, R12
	ADDW R12, R8, R8
	ADD  $1, R7
	SUB  $1024, R9
	SUB  $1, R1
	CMP  $1, R2
	BLE  done
	CMP  $4, R1
	BGT  phase2_loop
	BLT  done
	// n == 4: run one more step iff k > quadMaxK.
	CMP  R6, R2
	BGT  phase2_loop

done:
	MOVD R7, pos+56(FP)
	MOVD R2, remK+64(FP)
	MOVW R3, remI+72(FP)
	MOVW R8, yy+76(FP)
	RET
