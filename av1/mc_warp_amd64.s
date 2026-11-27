//go:build amd64 && !noasm

#include "textflag.h"

#define FILT(XR)                  \
	MOVQ       R14, AX;           \
	SARQ       $10, AX;           \
	LEAQ       512(DX)(AX*8), AX; \
	VPMOVSXBW  (AX), XR;          \
	ADDQ       R13, R14

#define TAPS(LOAD, OFF0, OFF1, YD) \
	FILT(X8);                      \
	FILT(X9);                      \
	VINSERTI128 $1, X9, Y8, Y8;    \
	LOAD(OFF0, X10);               \
	LOAD(OFF1, X11);               \
	VINSERTI128 $1, X11, Y10, Y10; \
	VPMADDWD    Y8, Y10, YD

#define SUM8                       \
	VPHADDD      Y1, Y0, Y0;       \
	VPHADDD      Y3, Y2, Y2;       \
	VPHADDD      Y2, Y0, Y0;       \
	VPADDD       Y15, Y0, Y0;      \
	VPSRAD       X14, Y0, Y0;      \
	VEXTRACTI128 $1, Y0, X1;       \
	VPUNPCKLDQ   X1, X0, X2;       \
	VPUNPCKHDQ   X1, X0, X3

#define STOREMID                \
	VPACKSSDW X3, X2, X2;       \
	VPEXTRW   $0, X2, 0(BX);    \
	VPEXTRW   $1, X2, 32(BX);   \
	VPEXTRW   $2, X2, 64(BX);   \
	VPEXTRW   $3, X2, 96(BX);   \
	VPEXTRW   $4, X2, 128(BX);  \
	VPEXTRW   $5, X2, 160(BX);  \
	VPEXTRW   $6, X2, 192(BX);  \
	VPEXTRW   $7, X2, 224(BX)

#define LOADP8(M, XR)  VPMOVZXBW M, XR
#define LOADP16(M, XR) VMOVDQU M, XR
#define LOADM(M, XR)   VMOVDQU M, XR

#define HSETUP                \
	MOVQ abcd+32(FP), R8;     \
	MOVWQSX 0(R8), R13;       \
	MOVWQSX 2(R8), R9;        \
	MOVQ mx+40(FP), R12;      \
	MOVQ mid+56(FP), BX;      \
	MOVL rndH+72(FP), AX;     \
	MOVD AX, X15;             \
	VPBROADCASTD X15, Y15;    \
	MOVQ shH+80(FP), X14;     \
	MOVQ $15, CX

#define HROW(LOADP, S)                        \
	LEAQ 512(R12), R14;                       \
	TAPS(LOADP, (0*S)(SI), (1*S)(SI), Y0);    \
	TAPS(LOADP, (2*S)(SI), (3*S)(SI), Y1);    \
	TAPS(LOADP, (4*S)(SI), (5*S)(SI), Y2);    \
	TAPS(LOADP, (6*S)(SI), (7*S)(SI), Y3);    \
	SUM8;                                     \
	STOREMID;                                 \
	ADDQ R11, SI;                             \
	ADDQ $2, BX;                              \
	ADDQ R9, R12;                             \
	DECQ CX

#define VSETUP                    \
	MOVQ abcd+32(FP), R8;         \
	MOVWQSX 4(R8), R13;           \
	MOVWQSX 6(R8), R9;            \
	MOVQ my+48(FP), R12;          \
	MOVQ mid+56(FP), BX;          \
	MOVL rndV+76(FP), AX;         \
	MOVD AX, X15;                 \
	VPBROADCASTD X15, Y15;        \
	MOVQ shV+88(FP), X14;         \
	MOVQ $8, CX

#define VTAPS                                  \
	LEAQ 512(R12), R14;                        \
	TAPS(LOADM, 0(BX), 32(BX), Y0);            \
	TAPS(LOADM, 64(BX), 96(BX), Y1);           \
	TAPS(LOADM, 128(BX), 160(BX), Y2);         \
	TAPS(LOADM, 192(BX), 224(BX), Y3);         \
	SUM8;                                      \
	VPACKSSDW X3, X2, X2

#define VPREP                        \
	VSETUP;                          \
	MOVQ dst+0(FP), DI;              \
	MOVQ dstStride+8(FP), R10;       \
	MOVQ bias+96(FP), AX;            \
	MOVD AX, X13;                    \
	VPBROADCASTD X13, X13

#define VPREPROW                     \
	LEAQ 512(R12), R14;              \
	TAPS(LOADM, 0(BX), 32(BX), Y0);  \
	TAPS(LOADM, 64(BX), 96(BX), Y1); \
	TAPS(LOADM, 128(BX), 160(BX), Y2); \
	TAPS(LOADM, 192(BX), 224(BX), Y3); \
	SUM8;                            \
	VPSUBD    X13, X2, X2;           \
	VPSUBD    X13, X3, X3;           \
	VPACKSSDW X3, X2, X2;            \
	VMOVDQU   X2, (DI);              \
	ADDQ      R10, DI;               \
	ADDQ      $2, BX;                \
	ADDQ      R9, R12;               \
	DECQ      CX

// func warp8AVX2(dst *uint8, dstStride int, src *uint8, srcStride int, abcd *[4]int16,
//	mx, my int, mid *int16, filters *[8]int8, rndH, rndV int32, shH, shV int)
TEXT ·warp8AVX2(SB), NOSPLIT, $0-96
	MOVQ src+16(FP), SI
	MOVQ srcStride+24(FP), R11
	MOVQ filters+64(FP), DX
	HSETUP

hrow8:
	HROW(LOADP8, 1)
	JNZ hrow8

	VSETUP
	MOVQ dst+0(FP), DI
	MOVQ dstStride+8(FP), R10

vrow8:
	VTAPS
	VPACKUSWB X2, X2, X2
	MOVQ      X2, (DI)
	ADDQ      R10, DI
	ADDQ      $2, BX
	ADDQ      R9, R12
	DECQ      CX
	JNZ       vrow8
	VZEROUPPER
	RET

// func warp16AVX2(dst *uint16, dstStride int, src *uint16, srcStride int, abcd *[4]int16,
//	mx, my int, mid *int16, filters *[8]int8, rndH, rndV int32, shH, shV int, max int)
TEXT ·warp16AVX2(SB), NOSPLIT, $0-104
	MOVQ src+16(FP), SI
	MOVQ srcStride+24(FP), R11
	MOVQ filters+64(FP), DX
	HSETUP

hrow16:
	HROW(LOADP16, 2)
	JNZ hrow16

	VSETUP
	MOVQ dst+0(FP), DI
	MOVQ dstStride+8(FP), R10
	MOVQ max+96(FP), AX
	MOVD AX, X13
	VPBROADCASTW X13, X13

vrow16:
	VTAPS
	VPXOR     X4, X4, X4
	VPMAXSW   X4, X2, X2
	VPMINSW   X13, X2, X2
	VMOVDQU   X2, (DI)
	ADDQ      R10, DI
	ADDQ      $2, BX
	ADDQ      R9, R12
	DECQ      CX
	JNZ       vrow16
	VZEROUPPER
	RET

// func warpT8AVX2(dst *int16, dstStride int, src *uint8, srcStride int, abcd *[4]int16,
//	mx, my int, mid *int16, filters *[8]int8, rndH, rndV int32, shH, shV int, bias int)
TEXT ·warpT8AVX2(SB), NOSPLIT, $0-104
	MOVQ src+16(FP), SI
	MOVQ srcStride+24(FP), R11
	MOVQ filters+64(FP), DX
	HSETUP

throw8:
	HROW(LOADP8, 1)
	JNZ throw8

	VPREP

tvrow8:
	VPREPROW
	JNZ tvrow8
	VZEROUPPER
	RET

// func warpT16AVX2(dst *int16, dstStride int, src *uint16, srcStride int, abcd *[4]int16,
//	mx, my int, mid *int16, filters *[8]int8, rndH, rndV int32, shH, shV int, bias int)
TEXT ·warpT16AVX2(SB), NOSPLIT, $0-104
	MOVQ src+16(FP), SI
	MOVQ srcStride+24(FP), R11
	MOVQ filters+64(FP), DX
	HSETUP

throw16:
	HROW(LOADP16, 2)
	JNZ throw16

	VPREP

tvrow16:
	VPREPROW
	JNZ tvrow16
	VZEROUPPER
	RET
