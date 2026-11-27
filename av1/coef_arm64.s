//go:build arm64 && !noasm

#include "textflag.h"

#define A_SCAN   0
#define A_LOCTX  8
#define A_LEVELS 16
#define A_CF     24
#define A_LOCDF  32
#define A_HICDF  40
#define A_I      48
#define A_STRIDE 56
#define A_SHIFT  64
#define A_MASK   72
#define A_RC     80
#define A_SHA    88
#define A_SHB    96

#define L_HICDF  8(RSP)
#define L_SHIFT  16(RSP)
#define L_MASK   24(RSP)
#define L_RCI    32(RSP)
#define L_HIMAG  40(RSP)
#define L_TOK    48(RSP)
#define L_HIPTR  56(RSP)
#define L_LEFT   64(RSP)
#define L_SHA    72(RSP)
#define L_SHB    80(RSP)
#define L_Y      88(RSP)
#define L_LEVEL  96(RSP)

#define LOADARGS                              \
	MOVD s+0(FP), R0;                         \
	MOVD a+8(FP), R9;                         \
	MOVD A_SCAN(R9), R21;                     \
	MOVD A_LOCTX(R9), R22;                    \
	MOVD A_LEVELS(R9), R23;                   \
	MOVD A_CF(R9), R24;                       \
	MOVD A_LOCDF(R9), R25;                    \
	MOVD A_STRIDE(R9), R26;                   \
	MOVD A_HICDF(R9), R10;  MOVD R10, L_HICDF; \
	MOVD A_SHIFT(R9), R10;  MOVD R10, L_SHIFT; \
	MOVD A_MASK(R9), R10;   MOVD R10, L_MASK;  \
	MOVD A_SHA(R9), R10;    MOVD R10, L_SHA;   \
	MOVD A_SHB(R9), R10;    MOVD R10, L_SHB;   \
	MOVD A_I(R9), R19;                        \
	MOVD A_RC(R9), R20

#define CLAMP4(R)                \
	ADD  $64, R, R;              \
	LSR  $7, R, R;               \
	MOVD $4, R14;                \
	CMP  $4, R;                  \
	CSEL HI, R14, R, R

#define HITOK(BASE)                   \
	MOVD L_HIMAG, R12;                \
	AND  $63, R12, R12;               \
	ADD  $1, R12, R14;                \
	LSR  $1, R14, R14;                \
	MOVD $6, R13;                     \
	CMP  $12, R12;                    \
	CSEL HI, R13, R14, R14;           \
	ADD  BASE, R14, R14;              \
	MOVD L_HICDF, R13;                \
	ADD  R14<<3, R13, R14;            \
	MOVD R14, L_HIPTR;                \
	MOVD $3, R14;                     \
	MOVD R14, L_TOK;                  \
	MOVD $4, R14;                     \
	MOVD R14, L_LEFT;                 \
hitok:                                \
	MOVD L_HIPTR, R1;                 \
	MOVD $3, R2;                      \
	BL   ·msacAdapt4Reg(SB);          \
	MOVD L_TOK, R10;                  \
	ADD  R8, R10, R10;                \
	MOVD R10, L_TOK;                  \
	CMP  $3, R8;                      \
	BNE  hidone;                      \
	MOVD L_LEFT, R10;                 \
	SUBS $1, R10, R10;                \
	MOVD R10, L_LEFT;                 \
	BNE  hitok;                       \
hidone:                               \
	MOVD L_TOK, R10

#define LOTOK(LEVEL, STORECF)         \
	MOVW  $0x17ff41, R10;             \
	MULW  R8, R10, R10;               \
	MOVB  R10, (R23)(LEVEL);          \
	LSRW  $9, R10, R10;               \
	SUBW  $0x800, R20, R11;           \
	ANDW  R11, R10, R10;              \
	CMPW  $0, R10;                    \
	CSEL  NE, R9, R20, R20;           \
	STORECF

#define HISTORE(LEVEL, STORECF)       \
	ADD   $192, R10, R11;             \
	MOVB  R11, (R23)(LEVEL);          \
	LSLW  $11, R10, R10;              \
	ORRW  R20, R10, R10;              \
	MOVD  R9, R20;                    \
	STORECF

#define COEFS2D(STORECF)                      \
	LOADARGS;                                 \
	CMP  $0, R19;                             \
	BLE  out;                                 \
loop:                                         \
	ADD   R19<<1, R21, R10;                   \
	MOVHU (R10), R9;                          \
	MOVD  R9, L_RCI;                          \
	MOVBU (R22)(R19), R10;                    \
	ADD   R9, R23, R11;                       \
	MOVBU 1(R11), R12;                        \
	ADD   R26, R11, R13;                      \
	MOVBU (R13), R14;                         \
	ADD   R14, R12, R12;                      \
	MOVBU 1(R13), R14;                        \
	ADD   R14, R12, R12;                      \
	MOVD  R12, L_HIMAG;                       \
	MOVBU 2(R11), R14;                        \
	ADD   R14, R12, R12;                      \
	ADD   R26, R13, R13;                      \
	MOVBU (R13), R14;                         \
	ADD   R14, R12, R12;                      \
	CLAMP4(R12);                              \
	ADD   R10, R12, R12;                      \
	ADD   R12<<3, R25, R1;                    \
	MOVD  $3, R2;                             \
	BL    ·msacAdapt4Reg(SB);                 \
	MOVD  L_RCI, R9;                          \
	CMP   $3, R8;                             \
	BEQ   hi;                                 \
	LOTOK(R9, STORECF);                       \
	SUBS  $1, R19, R19;                       \
	BNE   loop;                               \
	B     out;                                \
hi:                                           \
	MOVD  L_SHIFT, R13;                       \
	LSR   R13, R9, R14;                       \
	MOVD  L_MASK, R13;                        \
	AND   R9, R13, R13;                       \
	ORR   R13, R14, R14;                      \
	MOVD  $7, R15;                            \
	MOVD  $14, R16;                           \
	CMP   $1, R14;                            \
	CSEL  HI, R16, R15, R15;                  \
	HITOK(R15);                               \
	MOVD  L_RCI, R9;                          \
	HISTORE(R9, STORECF);                     \
	SUBS  $1, R19, R19;                       \
	BNE   loop;                               \
out:                                          \
	MOVD  R20, ret+16(FP);                    \
	RET

#define COEFS1D(STORECF)                      \
	LOADARGS;                                 \
	CMP  $0, R19;                             \
	BLE  out;                                 \
loop:                                         \
	MOVD  L_MASK, R10;                        \
	AND   R19, R10, R10;                      \
	MOVD  L_SHIFT, R13;                       \
	LSR   R13, R19, R11;                      \
	MOVD  R11, L_Y;                           \
	MOVD  L_SHA, R13;                         \
	LSL   R13, R10, R9;                       \
	MOVD  L_SHB, R13;                         \
	LSL   R13, R11, R13;                      \
	ORR   R13, R9, R9;                        \
	MOVD  R9, L_RCI;                          \
	MUL   R26, R10, R10;                      \
	ADD   R11, R10, R10;                      \
	MOVD  R10, L_LEVEL;                       \
	ADD   R10, R23, R13;                      \
	MOVBU 1(R13), R12;                        \
	MOVBU (R13)(R26), R14;                    \
	ADD   R14, R12, R12;                      \
	MOVBU 2(R13), R14;                        \
	ADD   R14, R12, R12;                      \
	MOVD  R12, L_HIMAG;                       \
	MOVBU 3(R13), R14;                        \
	ADD   R14, R12, R12;                      \
	MOVBU 4(R13), R14;                        \
	ADD   R14, R12, R12;                      \
	CLAMP4(R12);                              \
	ADD   R11<<2, R11, R13;                   \
	MOVD  $10, R14;                           \
	CMP   $1, R11;                            \
	CSEL  HI, R14, R13, R13;                  \
	ADD   R13, R12, R12;                      \
	ADD   $26, R12, R12;                      \
	ADD   R12<<3, R25, R1;                    \
	MOVD  $3, R2;                             \
	BL    ·msacAdapt4Reg(SB);                 \
	MOVD  L_RCI, R9;                          \
	MOVD  L_LEVEL, R12;                       \
	CMP   $3, R8;                             \
	BEQ   hi;                                 \
	LOTOK(R12, STORECF);                      \
	SUBS  $1, R19, R19;                       \
	BNE   loop;                               \
	B     out;                                \
hi:                                           \
	MOVD  L_Y, R14;                           \
	MOVD  $7, R15;                            \
	MOVD  $14, R16;                           \
	CMP   $0, R14;                            \
	CSEL  NE, R16, R15, R15;                  \
	HITOK(R15);                               \
	MOVD  L_RCI, R9;                          \
	MOVD  L_LEVEL, R12;                       \
	HISTORE(R12, STORECF);                    \
	SUBS  $1, R19, R19;                       \
	BNE   loop;                               \
out:                                          \
	MOVD  R20, ret+16(FP);                    \
	RET

#define STORECF16 ADD R9<<1, R24, R11; MOVH R10, (R11)
#define STORECF32 ADD R9<<2, R24, R11; MOVW R10, (R11)

// func coefs2D16(s *msacContext, a *coefLoopArgs) int
TEXT ·coefs2D16(SB), NOSPLIT, $112-24
	COEFS2D(STORECF16)

// func coefs2D32(s *msacContext, a *coefLoopArgs) int
TEXT ·coefs2D32(SB), NOSPLIT, $112-24
	COEFS2D(STORECF32)

// func coefs1D16(s *msacContext, a *coefLoopArgs) int
TEXT ·coefs1D16(SB), NOSPLIT, $112-24
	COEFS1D(STORECF16)

// func coefs1D32(s *msacContext, a *coefLoopArgs) int
TEXT ·coefs1D32(SB), NOSPLIT, $112-24
	COEFS1D(STORECF32)
