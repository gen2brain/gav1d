//go:build amd64 && !noasm

#include "textflag.h"

// func mcAvg8AVX2(dst *uint8, dstStride int, t1, t2 *int16, w, h int)
TEXT ·mcAvg8AVX2(SB), NOSPLIT, $0-48
	MOVQ dst+0(FP), DI
	MOVQ dstStride+8(FP), R8
	MOVQ t1+16(FP), SI
	MOVQ t2+24(FP), DX
	MOVQ w+32(FP), BX
	MOVQ h+40(FP), CX

	MOVL         $0x04000400, AX
	MOVD         AX, X15
	VPBROADCASTD X15, Y15

	LEAQ (BX)(BX*1), R9

	CMPQ BX, $4
	JEQ  a8w4
	CMPQ BX, $8
	JEQ  a8w8

a8row:
	XORQ R10, R10
	XORQ R11, R11

a8col:
	VMOVDQU      (SI)(R11*1), Y0
	VPADDW       (DX)(R11*1), Y0, Y0
	VPMULHRSW    Y15, Y0, Y0
	VEXTRACTI128 $1, Y0, X1
	VPACKUSWB    X1, X0, X0
	VMOVDQU      X0, (DI)(R10*1)
	ADDQ         $16, R10
	ADDQ         $32, R11
	CMPQ         R10, BX
	JLT          a8col

	ADDQ R9, SI
	ADDQ R9, DX
	ADDQ R8, DI
	DECQ CX
	JNZ  a8row
	VZEROUPPER
	RET

a8w8:
	VMOVDQU   (SI), X0
	VPADDW    (DX), X0, X0
	VPMULHRSW X15, X0, X0
	VPACKUSWB X0, X0, X0
	MOVQ      X0, (DI)
	ADDQ      $16, SI
	ADDQ      $16, DX
	ADDQ      R8, DI
	DECQ      CX
	JNZ       a8w8
	VZEROUPPER
	RET

a8w4:
	MOVQ      (SI), X0
	MOVQ      (DX), X1
	VPADDW    X1, X0, X0
	VPMULHRSW X15, X0, X0
	VPACKUSWB X0, X0, X0
	MOVL      X0, (DI)
	ADDQ      $8, SI
	ADDQ      $8, DX
	ADDQ      R8, DI
	DECQ      CX
	JNZ       a8w4
	VZEROUPPER
	RET

// func mcAvg16AVX2(dst *uint16, dstStride int, t1, t2 *int16, w, h int, rnd int32, sh int, max int32)
TEXT ·mcAvg16AVX2(SB), NOSPLIT, $0-68
	MOVQ dst+0(FP), DI
	MOVQ dstStride+8(FP), R8
	MOVQ t1+16(FP), SI
	MOVQ t2+24(FP), DX
	MOVQ w+32(FP), BX
	MOVQ h+40(FP), CX

	MOVL         rnd+48(FP), AX
	MOVD         AX, X14
	VPBROADCASTD X14, Y14
	MOVQ         sh+56(FP), X13
	MOVL         max+64(FP), AX
	MOVD         AX, X12
	VPBROADCASTW X12, Y12

	LEAQ (BX)(BX*1), R9

	CMPQ BX, $4
	JEQ  a16w4

a16row:
	XORQ R10, R10

a16col:
	VPMOVSXWD    (SI)(R10*1), Y0
	VPMOVSXWD    (DX)(R10*1), Y1
	VPADDD       Y1, Y0, Y0
	VPADDD       Y14, Y0, Y0
	VPSRAD       X13, Y0, Y0
	VEXTRACTI128 $1, Y0, X1
	VPACKUSDW    X1, X0, X0
	VPMINUW      X12, X0, X0
	VMOVDQU      X0, (DI)(R10*1)
	ADDQ         $16, R10
	CMPQ         R10, R9
	JLT          a16col

	ADDQ R9, SI
	ADDQ R9, DX
	ADDQ R8, DI
	DECQ CX
	JNZ  a16row
	VZEROUPPER
	RET

a16w4:
	VPMOVSXWD (SI), X0
	VPMOVSXWD (DX), X1
	VPADDD    X1, X0, X0
	VPADDD    X14, X0, X0
	VPSRAD    X13, X0, X0
	VPACKUSDW X0, X0, X0
	VPMINUW   X12, X0, X0
	MOVQ      X0, (DI)
	ADDQ      $8, SI
	ADDQ      $8, DX
	ADDQ      R8, DI
	DECQ      CX
	JNZ       a16w4
	VZEROUPPER
	RET
