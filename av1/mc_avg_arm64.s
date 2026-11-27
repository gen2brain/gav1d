//go:build arm64 && !noasm

#include "textflag.h"

#define SQRSHRUN5(Vd, Vn)  WORD $(0x2F0B8C00 | ((Vn) << 5) | (Vd))
#define SQRSHRUN25(Vd, Vn) WORD $(0x6F0B8C00 | ((Vn) << 5) | (Vd))
#define SADDLH(Vd, Vn, Vm) WORD $(0x0E600000 | ((Vm) << 16) | ((Vn) << 5) | (Vd))
#define SADDL2H(Vd, Vn, Vm) WORD $(0x4E600000 | ((Vm) << 16) | ((Vn) << 5) | (Vd))
#define SSHLS(Vd, Vn, Vm)  WORD $(0x4EA04400 | ((Vm) << 16) | ((Vn) << 5) | (Vd))
#define SQXTUNH(Vd, Vn)    WORD $(0x2E612800 | ((Vn) << 5) | (Vd))
#define SQXTUN2H(Vd, Vn)   WORD $(0x6E612800 | ((Vn) << 5) | (Vd))
#define UMINH(Vd, Vn, Vm)  WORD $(0x6E606C00 | ((Vm) << 16) | ((Vn) << 5) | (Vd))

// func mcAvg8NEON(dst *uint8, dstStride int, t1, t2 *int16, w, h int)
TEXT ·mcAvg8NEON(SB), NOSPLIT, $0-48
	MOVD dst+0(FP), R0
	MOVD dstStride+8(FP), R1
	MOVD t1+16(FP), R2
	MOVD t2+24(FP), R3
	MOVD w+32(FP), R4
	MOVD h+40(FP), R5

	CMP $4, R4
	BEQ a8w4
	CMP $8, R4
	BEQ a8w8

a8row:
	MOVD R0, R6
	MOVD R4, R7

a8col:
	VLD1.P 32(R2), [V0.H8, V1.H8]
	VLD1.P 32(R3), [V2.H8, V3.H8]
	VADD   V2.H8, V0.H8, V0.H8
	VADD   V3.H8, V1.H8, V1.H8
	SQRSHRUN5(4, 0)
	SQRSHRUN25(4, 1)
	VST1.P [V4.B16], 16(R6)
	SUBS   $16, R7, R7
	BNE    a8col

	ADD  R1, R0, R0
	SUBS $1, R5, R5
	BNE  a8row
	RET

a8w8:
	VLD1.P 16(R2), [V0.H8]
	VLD1.P 16(R3), [V2.H8]
	VADD   V2.H8, V0.H8, V0.H8
	SQRSHRUN5(4, 0)
	VST1   [V4.B8], (R0)
	ADD    R1, R0, R0
	SUBS   $1, R5, R5
	BNE    a8w8
	RET

a8w4:
	VLD1.P 8(R2), [V0.H4]
	VLD1.P 8(R3), [V2.H4]
	VADD   V2.H4, V0.H4, V0.H4
	SQRSHRUN5(4, 0)
	VMOV   V4.S[0], R6
	MOVW   R6, (R0)
	ADD    R1, R0, R0
	SUBS   $1, R5, R5
	BNE    a8w4
	RET

// func mcAvg16NEON(dst *uint16, dstStride int, t1, t2 *int16, w, h int, rnd int32, sh int, max int32)
TEXT ·mcAvg16NEON(SB), NOSPLIT, $0-68
	MOVD  dst+0(FP), R0
	MOVD  dstStride+8(FP), R1
	MOVD  t1+16(FP), R2
	MOVD  t2+24(FP), R3
	MOVD  w+32(FP), R4
	MOVD  h+40(FP), R5
	MOVW  rnd+48(FP), R8
	MOVD  sh+56(FP), R9
	MOVWU max+64(FP), R10

	VDUP R8, V14.S4
	NEG  R9, R9
	VDUP R9, V13.S4
	VDUP R10, V12.H8

	CMP $4, R4
	BEQ a16w4

a16row:
	MOVD R0, R6
	MOVD R4, R7

a16col:
	VLD1.P 16(R2), [V0.H8]
	VLD1.P 16(R3), [V1.H8]
	SADDLH(2, 0, 1)
	SADDL2H(3, 0, 1)
	VADD   V14.S4, V2.S4, V2.S4
	VADD   V14.S4, V3.S4, V3.S4
	SSHLS(2, 2, 13)
	SSHLS(3, 3, 13)
	SQXTUNH(4, 2)
	SQXTUN2H(4, 3)
	UMINH(4, 4, 12)
	VST1.P [V4.H8], 16(R6)
	SUBS   $8, R7, R7
	BNE    a16col

	ADD  R1, R0, R0
	SUBS $1, R5, R5
	BNE  a16row
	RET

a16w4:
	VLD1.P 8(R2), [V0.H4]
	VLD1.P 8(R3), [V1.H4]
	SADDLH(2, 0, 1)
	VADD   V14.S4, V2.S4, V2.S4
	SSHLS(2, 2, 13)
	SQXTUNH(4, 2)
	UMINH(4, 4, 12)
	VST1   [V4.H4], (R0)
	ADD    R1, R0, R0
	SUBS   $1, R5, R5
	BNE    a16w4
	RET
