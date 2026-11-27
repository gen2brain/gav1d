//go:build riscv64 && riscv64.rva23u64 && go1.26 && !noasm

#include "textflag.h"

#define IDX(START)                        \
	VSETVLI X5, E32, M2, TA, MA, X0;      \
	ADDI    $512, START, X6;              \
	VADDVX  X6, V14, V16;                 \
	VSRAVI  $10, V16, V16;                \
	VSLLVI  $3, V16, V16;                 \
	VADDVX  X7, V16, V16;                 \
	VSETVLI X5, E16, M1, TA, MA, X0;      \
	VNSRLWI $0, V16, V1;                  \
	VSETVLI X5, E32, M2, TA, MA, X0;      \
	VMVVI   $0, V8

#define TAP8(SRC)                         \
	VSETVLI   X5, E8, MF2, TA, MA, X0;    \
	VLUXEI16V (X28), V1, V2;              \
	VLE8V     (SRC), V4;                  \
	VSETVLI   X5, E16, M1, TA, MA, X0;    \
	VSEXTVF2  V2, V3;                     \
	VZEXTVF2  V4, V5;                     \
	VWMACCVV  V3, V5, V8;                 \
	ADDI      $1, X28;                    \
	ADDI      $1, SRC

#define TAP16(SRC, STEP)                  \
	VSETVLI   X5, E8, MF2, TA, MA, X0;    \
	VLUXEI16V (X28), V1, V2;              \
	VSETVLI   X5, E16, M1, TA, MA, X0;    \
	VLE16V    (SRC), V5;                  \
	VSEXTVF2  V2, V3;                     \
	VWMACCVV  V3, V5, V8;                 \
	ADDI      $1, X28;                    \
	ADDI      STEP, SRC

#define SETUP(ABCD0, MXY)                 \
	MOV     $8, X5;                       \
	MOV     $512, X7;                     \
	MOV     filters+64(FP), X18;          \
	MOV     abcd+32(FP), X14;             \
	MOVH    ABCD0(X14), X29;              \
	MOVH    (ABCD0+2)(X14), X30;          \
	MOV     MXY, X15;                     \
	VSETVLI X5, E32, M2, TA, MA, X0;      \
	VIDV    V12;                          \
	VMULVX  X29, V12, V14

#define VTAPS                             \
	IDX(X15);                             \
	MOV X18, X28;                         \
	MOV X17, X31;                         \
	TAP16(X31, $16);                      \
	TAP16(X31, $16);                      \
	TAP16(X31, $16);                      \
	TAP16(X31, $16);                      \
	TAP16(X31, $16);                      \
	TAP16(X31, $16);                      \
	TAP16(X31, $16);                      \
	TAP16(X31, $16);                      \
	VSETVLI X5, E32, M2, TA, MA, X0;      \
	VADDVX  X22, V8, V8;                  \
	VSRAVX  X19, V8, V8

#define VPREPROW                          \
	VTAPS;                                \
	VSUBVX  X21, V8, V8;                  \
	VSETVLI X5, E16, M1, TA, MA, X0;      \
	VNSRAWI $0, V8, V6;                   \
	VSE16V  V6, (X10);                    \
	ADD     X11, X10;                     \
	ADDI    $16, X17;                     \
	ADD     X30, X15;                     \
	ADDI    $-1, X9

#define VPREP                             \
	MOV  dst+0(FP), X10;                  \
	MOV  dstStride+8(FP), X11;            \
	MOV  mid+56(FP), X17;                 \
	MOVW rndV+76(FP), X22;                \
	MOV  shV+88(FP), X19;                 \
	MOV  bias+96(FP), X21;                \
	MOV  my+48(FP), X16;                  \
	SETUP(4, X16);                        \
	MOV  $8, X9

// func warp8RVV(dst *uint8, dstStride int, src *uint8, srcStride int, abcd *[4]int16,
//	mx, my int, mid *int16, filters *[8]int8, rndH, rndV int32, shH, shV int)
TEXT ·warp8RVV(SB), NOSPLIT, $0-96
	MOV  src+16(FP), X12
	MOV  srcStride+24(FP), X13
	MOV  mid+56(FP), X17
	MOVW rndH+72(FP), X22
	MOV  shH+80(FP), X19
	MOV  mx+40(FP), X16
	SETUP(0, X16)
	MOV  $15, X9

hrow8:
	IDX(X15)
	MOV X18, X28
	MOV X12, X31
	TAP8(X31)
	TAP8(X31)
	TAP8(X31)
	TAP8(X31)
	TAP8(X31)
	TAP8(X31)
	TAP8(X31)
	TAP8(X31)
	VSETVLI X5, E32, M2, TA, MA, X0
	VADDVX  X22, V8, V8
	VSRAVX  X19, V8, V8
	VSETVLI X5, E16, M1, TA, MA, X0
	VNSRAWI $0, V8, V6
	VSE16V  V6, (X17)
	ADD     X13, X12
	ADDI    $16, X17
	ADD     X30, X15
	ADDI    $-1, X9
	BNEZ    X9, hrow8

	MOV  dst+0(FP), X10
	MOV  dstStride+8(FP), X11
	MOV  mid+56(FP), X17
	MOVW rndV+76(FP), X22
	MOV  shV+88(FP), X19
	MOV  $255, X21
	MOV  my+48(FP), X16
	SETUP(4, X16)
	MOV  $8, X9

vrow8:
	IDX(X15)
	MOV X18, X28
	MOV X17, X31
	TAP16(X31, $16)
	TAP16(X31, $16)
	TAP16(X31, $16)
	TAP16(X31, $16)
	TAP16(X31, $16)
	TAP16(X31, $16)
	TAP16(X31, $16)
	TAP16(X31, $16)
	VSETVLI X5, E32, M2, TA, MA, X0
	VADDVX  X22, V8, V8
	VSRAVX  X19, V8, V8
	VMAXVX  X0, V8, V8
	VMINVX  X21, V8, V8
	VSETVLI X5, E16, M1, TA, MA, X0
	VNSRLWI $0, V8, V6
	VSETVLI X5, E8, MF2, TA, MA, X0
	VNSRLWI $0, V6, V7
	VSE8V   V7, (X10)
	ADD     X11, X10
	ADDI    $16, X17
	ADD     X30, X15
	ADDI    $-1, X9
	BNEZ    X9, vrow8
	RET

// func warp16RVV(dst *uint16, dstStride int, src *uint16, srcStride int, abcd *[4]int16,
//	mx, my int, mid *int16, filters *[8]int8, rndH, rndV int32, shH, shV int, max int)
TEXT ·warp16RVV(SB), NOSPLIT, $0-104
	MOV  src+16(FP), X12
	MOV  srcStride+24(FP), X13
	MOV  mid+56(FP), X17
	MOVW rndH+72(FP), X22
	MOV  shH+80(FP), X19
	MOV  mx+40(FP), X16
	SETUP(0, X16)
	MOV  $15, X9

hrow16:
	IDX(X15)
	MOV X18, X28
	MOV X12, X31
	TAP16(X31, $2)
	TAP16(X31, $2)
	TAP16(X31, $2)
	TAP16(X31, $2)
	TAP16(X31, $2)
	TAP16(X31, $2)
	TAP16(X31, $2)
	TAP16(X31, $2)
	VSETVLI X5, E32, M2, TA, MA, X0
	VADDVX  X22, V8, V8
	VSRAVX  X19, V8, V8
	VSETVLI X5, E16, M1, TA, MA, X0
	VNSRAWI $0, V8, V6
	VSE16V  V6, (X17)
	ADD     X13, X12
	ADDI    $16, X17
	ADD     X30, X15
	ADDI    $-1, X9
	BNEZ    X9, hrow16

	MOV  dst+0(FP), X10
	MOV  dstStride+8(FP), X11
	MOV  mid+56(FP), X17
	MOVW rndV+76(FP), X22
	MOV  shV+88(FP), X19
	MOV  max+96(FP), X21
	MOV  my+48(FP), X16
	SETUP(4, X16)
	MOV  $8, X9

vrow16:
	IDX(X15)
	MOV X18, X28
	MOV X17, X31
	TAP16(X31, $16)
	TAP16(X31, $16)
	TAP16(X31, $16)
	TAP16(X31, $16)
	TAP16(X31, $16)
	TAP16(X31, $16)
	TAP16(X31, $16)
	TAP16(X31, $16)
	VSETVLI X5, E32, M2, TA, MA, X0
	VADDVX  X22, V8, V8
	VSRAVX  X19, V8, V8
	VMAXVX  X0, V8, V8
	VMINVX  X21, V8, V8
	VSETVLI X5, E16, M1, TA, MA, X0
	VNSRLWI $0, V8, V6
	VSE16V  V6, (X10)
	ADD     X11, X10
	ADDI    $16, X17
	ADD     X30, X15
	ADDI    $-1, X9
	BNEZ    X9, vrow16
	RET

// func warpT8RVV(dst *int16, dstStride int, src *uint8, srcStride int, abcd *[4]int16,
//	mx, my int, mid *int16, filters *[8]int8, rndH, rndV int32, shH, shV int, bias int)
TEXT ·warpT8RVV(SB), NOSPLIT, $0-104
	MOV  src+16(FP), X12
	MOV  srcStride+24(FP), X13
	MOV  mid+56(FP), X17
	MOVW rndH+72(FP), X22
	MOV  shH+80(FP), X19
	MOV  mx+40(FP), X16
	SETUP(0, X16)
	MOV  $15, X9

throw8:
	IDX(X15)
	MOV X18, X28
	MOV X12, X31
	TAP8(X31)
	TAP8(X31)
	TAP8(X31)
	TAP8(X31)
	TAP8(X31)
	TAP8(X31)
	TAP8(X31)
	TAP8(X31)
	VSETVLI X5, E32, M2, TA, MA, X0
	VADDVX  X22, V8, V8
	VSRAVX  X19, V8, V8
	VSETVLI X5, E16, M1, TA, MA, X0
	VNSRAWI $0, V8, V6
	VSE16V  V6, (X17)
	ADD     X13, X12
	ADDI    $16, X17
	ADD     X30, X15
	ADDI    $-1, X9
	BNEZ    X9, throw8

	VPREP

tvrow8:
	VPREPROW
	BNEZ X9, tvrow8
	RET

// func warpT16RVV(dst *int16, dstStride int, src *uint16, srcStride int, abcd *[4]int16,
//	mx, my int, mid *int16, filters *[8]int8, rndH, rndV int32, shH, shV int, bias int)
TEXT ·warpT16RVV(SB), NOSPLIT, $0-104
	MOV  src+16(FP), X12
	MOV  srcStride+24(FP), X13
	MOV  mid+56(FP), X17
	MOVW rndH+72(FP), X22
	MOV  shH+80(FP), X19
	MOV  mx+40(FP), X16
	SETUP(0, X16)
	MOV  $15, X9

throw16:
	IDX(X15)
	MOV X18, X28
	MOV X12, X31
	TAP16(X31, $2)
	TAP16(X31, $2)
	TAP16(X31, $2)
	TAP16(X31, $2)
	TAP16(X31, $2)
	TAP16(X31, $2)
	TAP16(X31, $2)
	TAP16(X31, $2)
	VSETVLI X5, E32, M2, TA, MA, X0
	VADDVX  X22, V8, V8
	VSRAVX  X19, V8, V8
	VSETVLI X5, E16, M1, TA, MA, X0
	VNSRAWI $0, V8, V6
	VSE16V  V6, (X17)
	ADD     X13, X12
	ADDI    $16, X17
	ADD     X30, X15
	ADDI    $-1, X9
	BNEZ    X9, throw16

	VPREP

tvrow16:
	VPREPROW
	BNEZ X9, tvrow16
	RET
