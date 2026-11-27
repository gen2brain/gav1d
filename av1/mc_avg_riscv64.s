//go:build riscv64 && riscv64.rva23u64 && go1.26 && !noasm

#include "textflag.h"

// func mcAvg8RVV(dst *uint8, dstStride int, t1, t2 *int16, w, h int)
TEXT ·mcAvg8RVV(SB), NOSPLIT, $0-48
	MOV dst+0(FP), X10
	MOV dstStride+8(FP), X11
	MOV t1+16(FP), X12
	MOV t2+24(FP), X13
	MOV w+32(FP), X14
	MOV h+40(FP), X15

	MOV $16, X16
	MOV $255, X17

a8row:
	MOV X10, X5
	MOV X14, X6

a8col:
	VSETVLI X6, E16, M1, TA, MA, X7
	VLE16V  (X12), V1
	VLE16V  (X13), V2
	VADDVV  V2, V1, V1
	VADDVX  X16, V1, V1
	VSRAVI  $5, V1, V1
	VMAXVX  X0, V1, V1
	VMINVX  X17, V1, V1
	VSETVLI X6, E8, MF2, TA, MA, X7
	VNSRLWI $0, V1, V3
	VSE8V   V3, (X5)
	SLLI    $1, X7, X8
	ADD     X8, X12
	ADD     X8, X13
	ADD     X7, X5
	SUB     X7, X6
	BNEZ    X6, a8col

	ADD  X11, X10
	ADDI $-1, X15
	BNEZ X15, a8row
	RET

// func mcAvg16RVV(dst *uint16, dstStride int, t1, t2 *int16, w, h int, rnd int32, sh int, max int32)
TEXT ·mcAvg16RVV(SB), NOSPLIT, $0-68
	MOV  dst+0(FP), X10
	MOV  dstStride+8(FP), X11
	MOV  t1+16(FP), X12
	MOV  t2+24(FP), X13
	MOV  w+32(FP), X14
	MOV  h+40(FP), X15
	MOVW rnd+48(FP), X16
	MOV  sh+56(FP), X18
	MOVW max+64(FP), X17

a16row:
	MOV X10, X5
	MOV X14, X6

a16col:
	VSETVLI X6, E16, M1, TA, MA, X7
	VLE16V  (X12), V1
	VLE16V  (X13), V2
	VWADDVV V2, V1, V4
	VSETVLI X6, E32, M2, TA, MA, X7
	VADDVX  X16, V4, V4
	VSRAVX  X18, V4, V4
	VMAXVX  X0, V4, V4
	VMINVX  X17, V4, V4
	VSETVLI X6, E16, M1, TA, MA, X7
	VNSRLWI $0, V4, V3
	VSE16V  V3, (X5)
	SLLI    $1, X7, X8
	ADD     X8, X12
	ADD     X8, X13
	ADD     X8, X5
	SUB     X7, X6
	BNEZ    X6, a16col

	ADD  X11, X10
	ADDI $-1, X15
	BNEZ X15, a16row
	RET
