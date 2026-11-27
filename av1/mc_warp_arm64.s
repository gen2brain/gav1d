//go:build arm64 && !noasm

#include "textflag.h"

#define SXTL8H(Vd, Vn)       WORD $(0x0F08A400 | ((Vn) << 5) | (Vd))
#define UXTL8H(Vd, Vn)       WORD $(0x2F08A400 | ((Vn) << 5) | (Vd))
#define SMULL4S(Vd, Vn, Vm)  WORD $(0x0E60C000 | ((Vm) << 16) | ((Vn) << 5) | (Vd))
#define SMLAL24S(Vd, Vn, Vm) WORD $(0x4E608000 | ((Vm) << 16) | ((Vn) << 5) | (Vd))
#define ADDP4S(Vd, Vn, Vm)   WORD $(0x4EA0BC00 | ((Vm) << 16) | ((Vn) << 5) | (Vd))
#define SRSHL4S(Vd, Vn, Vm)  WORD $(0x4EA05400 | ((Vm) << 16) | ((Vn) << 5) | (Vd))
#define SQXTN4H(Vd, Vn)      WORD $(0x0E614800 | ((Vn) << 5) | (Vd))
#define SQXTN28H(Vd, Vn)     WORD $(0x4E614800 | ((Vn) << 5) | (Vd))
#define SQXTUN8B(Vd, Vn)     WORD $(0x2E212800 | ((Vn) << 5) | (Vd))
#define SQXTUN4H(Vd, Vn)     WORD $(0x2E612800 | ((Vn) << 5) | (Vd))
#define SQXTUN28H(Vd, Vn)    WORD $(0x6E612800 | ((Vn) << 5) | (Vd))
#define UMIN8H(Vd, Vn, Vm)   WORD $(0x6E606C00 | ((Vm) << 16) | ((Vn) << 5) | (Vd))

#define FILT                 \
	ASR  $10, R14, R7;       \
	ADD  R7<<3, R3, R7;      \
	VLD1 (R7), [V8.B8];      \
	SXTL8H(8, 8);            \
	ADD  R13, R14, R14

#define TAP(ACC)          \
	SMULL4S(ACC, 8, 10);  \
	SMLAL24S(ACC, 8, 10)

#define WIN8(OFF)            \
	ADD  $(OFF), R1, R7;     \
	VLD1 (R7), [V10.B8];     \
	UXTL8H(10, 10)

#define WIN16(OFF)           \
	ADD  $(2*(OFF)), R1, R7; \
	VLD1 (R7), [V10.H8]

#define WINM(OFF)            \
	ADD  $(32*(OFF)), R4, R7; \
	VLD1 (R7), [V10.H8]

#define ROW(WIN)                                                \
	ADD $512, R12, R14;                                         \
	FILT; WIN(0); TAP(0);                                       \
	FILT; WIN(1); TAP(1);                                       \
	FILT; WIN(2); TAP(2);                                       \
	FILT; WIN(3); TAP(3);                                       \
	FILT; WIN(4); TAP(4);                                       \
	FILT; WIN(5); TAP(5);                                       \
	FILT; WIN(6); TAP(6);                                       \
	FILT; WIN(7); TAP(7);                                       \
	ADDP4S(16, 0, 1);                                           \
	ADDP4S(17, 2, 3);                                           \
	ADDP4S(18, 16, 17);                                         \
	ADDP4S(16, 4, 5);                                           \
	ADDP4S(17, 6, 7);                                           \
	ADDP4S(19, 16, 17);                                         \
	SRSHL4S(18, 18, 14);                                        \
	SRSHL4S(19, 19, 14)

#define STOREMID                 \
	SQXTN4H(20, 18);             \
	SQXTN28H(20, 19);            \
	VMOV V20.H[0], R9;           \
	MOVH R9, 0(R4);              \
	VMOV V20.H[1], R9;           \
	MOVH R9, 32(R4);             \
	VMOV V20.H[2], R9;           \
	MOVH R9, 64(R4);             \
	VMOV V20.H[3], R9;           \
	MOVH R9, 96(R4);             \
	VMOV V20.H[4], R9;           \
	MOVH R9, 128(R4);            \
	VMOV V20.H[5], R9;           \
	MOVH R9, 160(R4);            \
	VMOV V20.H[6], R9;           \
	MOVH R9, 192(R4);            \
	VMOV V20.H[7], R9;           \
	MOVH R9, 224(R4)

#define HSETUP                   \
	MOVD   abcd+32(FP), R8;      \
	MOVH   0(R8), R13;           \
	MOVH   2(R8), R10;           \
	MOVD   mx+40(FP), R12;       \
	MOVD   mid+56(FP), R4;       \
	MOVD   filters+64(FP), R3;   \
	ADD    $512, R3, R3;         \
	MOVD   shH+80(FP), R9;       \
	NEG    R9, R9;               \
	VDUP   R9, V14.S4;           \
	MOVD   $15, R5

#define VSETUP                   \
	MOVD   abcd+32(FP), R8;      \
	MOVH   4(R8), R13;           \
	MOVH   6(R8), R10;           \
	MOVD   my+48(FP), R12;       \
	MOVD   mid+56(FP), R4;       \
	MOVD   shV+88(FP), R9;       \
	NEG    R9, R9;               \
	VDUP   R9, V14.S4;           \
	MOVD   $8, R5

#define VPREPROW             \
	ROW(WINM);               \
	VSUB V13.S4, V18.S4, V18.S4; \
	VSUB V13.S4, V19.S4, V19.S4; \
	SQXTN4H(20, 18);         \
	SQXTN28H(20, 19);        \
	VST1 [V20.H8], (R0);     \
	ADD  R6, R0, R0;         \
	ADD  $2, R4, R4;         \
	ADD  R10, R12, R12;      \
	SUBS $1, R5, R5

#define VPREP                    \
	VSETUP;                      \
	MOVD dst+0(FP), R0;          \
	MOVD dstStride+8(FP), R6;    \
	MOVD bias+96(FP), R9;        \
	VDUP R9, V13.S4

// func warp8NEON(dst *uint8, dstStride int, src *uint8, srcStride int, abcd *[4]int16,
//	mx, my int, mid *int16, filters *[8]int8, rndH, rndV int32, shH, shV int)
TEXT ·warp8NEON(SB), NOSPLIT, $0-96
	MOVD src+16(FP), R1
	MOVD srcStride+24(FP), R2
	HSETUP

hrow8:
	ROW(WIN8)
	STOREMID
	ADD  R2, R1, R1
	ADD  $2, R4, R4
	ADD  R10, R12, R12
	SUBS $1, R5, R5
	BNE  hrow8

	VSETUP
	MOVD dst+0(FP), R0
	MOVD dstStride+8(FP), R6

vrow8:
	ROW(WINM)
	SQXTN4H(20, 18)
	SQXTN28H(20, 19)
	SQXTUN8B(21, 20)
	VST1 [V21.B8], (R0)
	ADD  R6, R0, R0
	ADD  $2, R4, R4
	ADD  R10, R12, R12
	SUBS $1, R5, R5
	BNE  vrow8
	RET

// func warp16NEON(dst *uint16, dstStride int, src *uint16, srcStride int, abcd *[4]int16,
//	mx, my int, mid *int16, filters *[8]int8, rndH, rndV int32, shH, shV int, max int)
TEXT ·warp16NEON(SB), NOSPLIT, $0-104
	MOVD src+16(FP), R1
	MOVD srcStride+24(FP), R2
	HSETUP

hrow16:
	ROW(WIN16)
	STOREMID
	ADD  R2, R1, R1
	ADD  $2, R4, R4
	ADD  R10, R12, R12
	SUBS $1, R5, R5
	BNE  hrow16

	VSETUP
	MOVD dst+0(FP), R0
	MOVD dstStride+8(FP), R6
	MOVD max+96(FP), R9
	VDUP R9, V13.H8

vrow16:
	ROW(WINM)
	SQXTUN4H(20, 18)
	SQXTUN28H(20, 19)
	UMIN8H(20, 20, 13)
	VST1 [V20.H8], (R0)
	ADD  R6, R0, R0
	ADD  $2, R4, R4
	ADD  R10, R12, R12
	SUBS $1, R5, R5
	BNE  vrow16
	RET

// func warpT8NEON(dst *int16, dstStride int, src *uint8, srcStride int, abcd *[4]int16,
//	mx, my int, mid *int16, filters *[8]int8, rndH, rndV int32, shH, shV int, bias int)
TEXT ·warpT8NEON(SB), NOSPLIT, $0-104
	MOVD src+16(FP), R1
	MOVD srcStride+24(FP), R2
	HSETUP

throw8:
	ROW(WIN8)
	STOREMID
	ADD  R2, R1, R1
	ADD  $2, R4, R4
	ADD  R10, R12, R12
	SUBS $1, R5, R5
	BNE  throw8

	VPREP

tvrow8:
	VPREPROW
	BNE tvrow8
	RET

// func warpT16NEON(dst *int16, dstStride int, src *uint16, srcStride int, abcd *[4]int16,
//	mx, my int, mid *int16, filters *[8]int8, rndH, rndV int32, shH, shV int, bias int)
TEXT ·warpT16NEON(SB), NOSPLIT, $0-104
	MOVD src+16(FP), R1
	MOVD srcStride+24(FP), R2
	HSETUP

throw16:
	ROW(WIN16)
	STOREMID
	ADD  R2, R1, R1
	ADD  $2, R4, R4
	ADD  R10, R12, R12
	SUBS $1, R5, R5
	BNE  throw16

	VPREP

tvrow16:
	VPREPROW
	BNE tvrow16
	RET
