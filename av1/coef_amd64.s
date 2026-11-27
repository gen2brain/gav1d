//go:build amd64 && !noasm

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

#define L_SCAN   0(SP)
#define L_LOCTX  8(SP)
#define L_LEVELS 16(SP)
#define L_CF     24(SP)
#define L_LOCDF  32(SP)
#define L_HICDF  40(SP)
#define L_STRIDE 48(SP)
#define L_SHIFT  56(SP)
#define L_MASK   64(SP)
#define L_RCI    72(SP)
#define L_HIMAG  80(SP)
#define L_TOK    88(SP)
#define L_HIPTR  96(SP)
#define L_LEFT   104(SP)
#define L_SHA    112(SP)
#define L_SHB    120(SP)
#define L_Y      128(SP)
#define L_LEVEL  136(SP)

#define COEFS2D(STORECF)                    \
	MOVQ s+0(FP), DI;                       \
	MOVQ a+8(FP), AX;                       \
	MOVQ A_SCAN(AX), BX;   MOVQ BX, L_SCAN;   \
	MOVQ A_LOCTX(AX), BX;  MOVQ BX, L_LOCTX;  \
	MOVQ A_LEVELS(AX), BX; MOVQ BX, L_LEVELS; \
	MOVQ A_CF(AX), BX;     MOVQ BX, L_CF;     \
	MOVQ A_LOCDF(AX), BX;  MOVQ BX, L_LOCDF;  \
	MOVQ A_HICDF(AX), BX;  MOVQ BX, L_HICDF;  \
	MOVQ A_STRIDE(AX), BX; MOVQ BX, L_STRIDE; \
	MOVQ A_SHIFT(AX), BX;  MOVQ BX, L_SHIFT;  \
	MOVQ A_MASK(AX), BX;   MOVQ BX, L_MASK;   \
	MOVQ A_I(AX), R14;                      \
	MOVQ A_RC(AX), R15;                     \
	TESTQ R14, R14;                         \
	JLE  out;                               \
loop:                                       \
	MOVQ    L_SCAN, AX;                     \
	MOVWLZX (AX)(R14*2), BX;                \
	MOVQ    BX, L_RCI;                      \
	MOVQ    L_LOCTX, AX;                    \
	MOVBLZX (AX)(R14*1), R9;                \
	MOVQ    L_LEVELS, SI;                   \
	ADDQ    BX, SI;                         \
	MOVQ    L_STRIDE, CX;                   \
	MOVBLZX 1(SI), AX;                      \
	MOVBLZX (SI)(CX*1), DX;                 \
	ADDL    DX, AX;                         \
	MOVBLZX 1(SI)(CX*1), DX;                \
	ADDL    DX, AX;                         \
	MOVQ    AX, L_HIMAG;                    \
	MOVBLZX 2(SI), DX;                      \
	ADDL    DX, AX;                         \
	MOVBLZX (SI)(CX*2), DX;                 \
	ADDL    DX, AX;                         \
	ADDL    $64, AX;                        \
	SHRL    $7, AX;                         \
	MOVL    $4, DX;                         \
	CMPL    AX, DX;                         \
	CMOVLHI DX, AX;                         \
	ADDL    R9, AX;                         \
	MOVQ    L_LOCDF, SI;                    \
	LEAQ    (SI)(AX*8), SI;                 \
	MOVL    $3, DX;                         \
	CALL    ·msacAdapt4Reg(SB);             \
	MOVQ    L_RCI, BX;                      \
	CMPL    R8, $3;                         \
	JEQ     hi;                             \
	IMUL3L  $0x17ff41, R8, AX;              \
	MOVQ    L_LEVELS, SI;                   \
	MOVB    AX, (SI)(BX*1);                 \
	SHRL    $9, AX;                         \
	LEAL    -0x800(R15), DX;                \
	ANDL    DX, AX;                         \
	TESTL   AX, AX;                         \
	CMOVQNE BX, R15;                        \
	MOVQ    L_CF, SI;                       \
	STORECF;                                \
	DECQ    R14;                            \
	JNZ     loop;                           \
	JMP     out;                            \
hi:                                         \
	MOVQ    L_HIMAG, AX;                    \
	ANDL    $63, AX;                        \
	MOVQ    BX, DX;                         \
	MOVQ    L_SHIFT, CX;                    \
	SHRQ    CX, DX;                         \
	MOVQ    L_MASK, CX;                     \
	ANDQ    BX, CX;                         \
	ORQ     CX, DX;                         \
	MOVL    $7, R9;                         \
	MOVL    $14, CX;                        \
	CMPQ    DX, $1;                         \
	CMOVQHI CX, R9;                         \
	LEAL    1(AX), DX;                      \
	SHRL    $1, DX;                         \
	MOVL    $6, CX;                         \
	CMPL    AX, $12;                        \
	CMOVLHI CX, DX;                         \
	ADDL    R9, DX;                         \
	MOVQ    L_HICDF, SI;                    \
	LEAQ    (SI)(DX*8), SI;                 \
	MOVQ    SI, L_HIPTR;                    \
	MOVQ    $3, L_TOK;                      \
	MOVQ    $4, L_LEFT;                     \
hitok:                                      \
	MOVQ    L_HIPTR, SI;                    \
	MOVL    $3, DX;                         \
	CALL    ·msacAdapt4Reg(SB);             \
	ADDQ    R8, L_TOK;                      \
	CMPL    R8, $3;                         \
	JNE     hidone;                         \
	DECQ    L_LEFT;                         \
	JNZ     hitok;                          \
hidone:                                     \
	MOVQ    L_TOK, AX;                      \
	MOVQ    L_RCI, BX;                      \
	MOVQ    L_LEVELS, SI;                   \
	LEAL    192(AX), DX;                    \
	MOVB    DX, (SI)(BX*1);                 \
	SHLL    $11, AX;                        \
	ORL     R15, AX;                        \
	MOVQ    BX, R15;                        \
	MOVQ    L_CF, SI;                       \
	STORECF;                                \
	DECQ    R14;                            \
	JNZ     loop;                           \
out:                                        \
	MOVQ    R15, ret+16(FP);                \
	RET

#define COEFS1D(STORECF)                    \
	MOVQ s+0(FP), DI;                       \
	MOVQ a+8(FP), AX;                       \
	MOVQ A_LEVELS(AX), BX; MOVQ BX, L_LEVELS; \
	MOVQ A_CF(AX), BX;     MOVQ BX, L_CF;     \
	MOVQ A_LOCDF(AX), BX;  MOVQ BX, L_LOCDF;  \
	MOVQ A_HICDF(AX), BX;  MOVQ BX, L_HICDF;  \
	MOVQ A_STRIDE(AX), BX; MOVQ BX, L_STRIDE; \
	MOVQ A_SHIFT(AX), BX;  MOVQ BX, L_SHIFT;  \
	MOVQ A_MASK(AX), BX;   MOVQ BX, L_MASK;   \
	MOVQ A_SHA(AX), BX;    MOVQ BX, L_SHA;    \
	MOVQ A_SHB(AX), BX;    MOVQ BX, L_SHB;    \
	MOVQ A_I(AX), R14;                      \
	MOVQ A_RC(AX), R15;                     \
	TESTQ R14, R14;                         \
	JLE  out;                               \
loop:                                       \
	MOVQ    R14, R8;                        \
	ANDQ    L_MASK, R8;                     \
	MOVQ    R14, R9;                        \
	MOVQ    L_SHIFT, CX;                    \
	SHRQ    CX, R9;                         \
	MOVQ    R9, L_Y;                        \
	MOVQ    R8, BX;                         \
	MOVQ    L_SHA, CX;                      \
	SHLQ    CX, BX;                         \
	MOVQ    R9, DX;                         \
	MOVQ    L_SHB, CX;                      \
	SHLQ    CX, DX;                         \
	ORQ     DX, BX;                         \
	MOVQ    BX, L_RCI;                      \
	MOVQ    L_STRIDE, CX;                   \
	IMULQ   CX, R8;                         \
	ADDQ    R9, R8;                         \
	MOVQ    R8, L_LEVEL;                    \
	MOVQ    L_LEVELS, SI;                   \
	ADDQ    R8, SI;                         \
	MOVBLZX 1(SI), AX;                      \
	MOVBLZX (SI)(CX*1), DX;                 \
	ADDL    DX, AX;                         \
	MOVBLZX 2(SI), DX;                      \
	ADDL    DX, AX;                         \
	MOVQ    AX, L_HIMAG;                    \
	MOVBLZX 3(SI), DX;                      \
	ADDL    DX, AX;                         \
	MOVBLZX 4(SI), DX;                      \
	ADDL    DX, AX;                         \
	ADDL    $64, AX;                        \
	SHRL    $7, AX;                         \
	MOVL    $4, DX;                         \
	CMPL    AX, DX;                         \
	CMOVLHI DX, AX;                         \
	LEAL    (R9)(R9*4), DX;                 \
	MOVL    $10, CX;                        \
	CMPL    R9, $1;                         \
	CMOVLHI CX, DX;                         \
	LEAL    26(AX)(DX*1), AX;               \
	MOVQ    L_LOCDF, SI;                    \
	LEAQ    (SI)(AX*8), SI;                 \
	MOVL    $3, DX;                         \
	CALL    ·msacAdapt4Reg(SB);             \
	MOVQ    L_RCI, BX;                      \
	MOVQ    L_LEVEL, R9;                    \
	CMPL    R8, $3;                         \
	JEQ     hi;                             \
	IMUL3L  $0x17ff41, R8, AX;              \
	MOVQ    L_LEVELS, SI;                   \
	MOVB    AX, (SI)(R9*1);                 \
	SHRL    $9, AX;                         \
	LEAL    -0x800(R15), DX;                \
	ANDL    DX, AX;                         \
	TESTL   AX, AX;                         \
	CMOVQNE BX, R15;                        \
	MOVQ    L_CF, SI;                       \
	STORECF;                                \
	DECQ    R14;                            \
	JNZ     loop;                           \
	JMP     out;                            \
hi:                                         \
	MOVQ    L_HIMAG, AX;                    \
	ANDL    $63, AX;                        \
	MOVL    $7, R9;                         \
	MOVL    $14, CX;                        \
	CMPQ    L_Y, $0;                        \
	CMOVQNE CX, R9;                         \
	LEAL    1(AX), DX;                      \
	SHRL    $1, DX;                         \
	MOVL    $6, CX;                         \
	CMPL    AX, $12;                        \
	CMOVLHI CX, DX;                         \
	ADDL    R9, DX;                         \
	MOVQ    L_HICDF, SI;                    \
	LEAQ    (SI)(DX*8), SI;                 \
	MOVQ    SI, L_HIPTR;                    \
	MOVQ    $3, L_TOK;                      \
	MOVQ    $4, L_LEFT;                     \
hitok:                                      \
	MOVQ    L_HIPTR, SI;                    \
	MOVL    $3, DX;                         \
	CALL    ·msacAdapt4Reg(SB);             \
	ADDQ    R8, L_TOK;                      \
	CMPL    R8, $3;                         \
	JNE     hidone;                         \
	DECQ    L_LEFT;                         \
	JNZ     hitok;                          \
hidone:                                     \
	MOVQ    L_TOK, AX;                      \
	MOVQ    L_RCI, BX;                      \
	MOVQ    L_LEVEL, R9;                    \
	MOVQ    L_LEVELS, SI;                   \
	LEAL    192(AX), DX;                    \
	MOVB    DX, (SI)(R9*1);                 \
	SHLL    $11, AX;                        \
	ORL     R15, AX;                        \
	MOVQ    BX, R15;                        \
	MOVQ    L_CF, SI;                       \
	STORECF;                                \
	DECQ    R14;                            \
	JNZ     loop;                           \
out:                                        \
	MOVQ    R15, ret+16(FP);                \
	RET

#define STORECF16 MOVW AX, (SI)(BX*2)
#define STORECF32 MOVL AX, (SI)(BX*4)

// func coefs2D16(s *msacContext, a *coefLoopArgs) int
TEXT ·coefs2D16(SB), NOSPLIT, $144-24
	COEFS2D(STORECF16)

// func coefs2D32(s *msacContext, a *coefLoopArgs) int
TEXT ·coefs2D32(SB), NOSPLIT, $144-24
	COEFS2D(STORECF32)

// func coefs1D16(s *msacContext, a *coefLoopArgs) int
TEXT ·coefs1D16(SB), NOSPLIT, $144-24
	COEFS1D(STORECF16)

// func coefs1D32(s *msacContext, a *coefLoopArgs) int
TEXT ·coefs1D32(SB), NOSPLIT, $144-24
	COEFS1D(STORECF32)
