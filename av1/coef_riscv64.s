//go:build riscv64 && riscv64.rva23u64 && go1.26 && !noasm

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

#define L_SCAN   8(X2)
#define L_LOCTX  16(X2)
#define L_LEVELS 24(X2)
#define L_CF     32(X2)
#define L_LOCDF  40(X2)
#define L_HICDF  48(X2)
#define L_STRIDE 56(X2)
#define L_SHIFT  64(X2)
#define L_MASK   72(X2)
#define L_RC     80(X2)
#define L_SHA    88(X2)
#define L_SHB    96(X2)
#define L_RCI    104(X2)
#define L_HIMAG  112(X2)
#define L_TOK    120(X2)
#define L_HIPTR  128(X2)
#define L_LEFT   136(X2)
#define L_Y      144(X2)
#define L_LEVEL  152(X2)

#define COPY(OFF, LOC) MOV OFF(X11), X12; MOV X12, LOC

#define LOADARGS                    \
	MOV  s+0(FP), X10;              \
	MOV  a+8(FP), X11;              \
	COPY(A_SCAN, L_SCAN);           \
	COPY(A_LOCTX, L_LOCTX);         \
	COPY(A_LEVELS, L_LEVELS);       \
	COPY(A_CF, L_CF);               \
	COPY(A_LOCDF, L_LOCDF);         \
	COPY(A_HICDF, L_HICDF);         \
	COPY(A_STRIDE, L_STRIDE);       \
	COPY(A_SHIFT, L_SHIFT);         \
	COPY(A_MASK, L_MASK);           \
	COPY(A_RC, L_RC);               \
	COPY(A_SHA, L_SHA);             \
	COPY(A_SHB, L_SHB);             \
	MOV  A_I(X11), X5

#define LOCTX(MAG)                  \
	ADDI $64, MAG, MAG;             \
	SRLI $7, MAG, MAG;              \
	MOV  $4, X18;                   \
	MINU X18, MAG, MAG

#define SYM(CTX)                    \
	SLLI $3, CTX, CTX;              \
	MOV  L_LOCDF, X19;              \
	ADD  CTX, X19, X19;             \
	MOV  $3, X18;                   \
	CALL ·msacAdapt4Reg(SB)

#define LOTOK(LEVEL, STORECF)       \
	MOV   $0x17ff41, X11;           \
	MULW  X8, X11, X11;             \
	MOV   L_LEVELS, X12;            \
	ADD   LEVEL, X12, X12;          \
	MOVB  X11, (X12);               \
	SRLIW $9, X11, X11;             \
	MOV   L_RC, X14;                \
	ADDI  $-2048, X14, X15;         \
	AND   X15, X11, X11;            \
	BEQZ  X11, keep;                \
	MOV   X13, X14;                 \
keep:                               \
	MOV   X14, L_RC;                \
	STORECF

#define HITOK(BASE)                 \
	MOV  L_HIMAG, X16;              \
	ANDI $63, X16, X16;             \
	ADDI $1, X16, X17;              \
	SRLI $1, X17, X17;              \
	MOV  $12, X18;                  \
	BGEU X18, X16, small;           \
	MOV  $6, X17;                   \
small:                              \
	ADD  BASE, X17, X17;            \
	SLLI $3, X17, X17;              \
	MOV  L_HICDF, X19;              \
	ADD  X17, X19, X19;             \
	MOV  X19, L_HIPTR;              \
	MOV  $3, X17;                   \
	MOV  X17, L_TOK;                \
	MOV  $4, X17;                   \
	MOV  X17, L_LEFT;               \
hitok:                              \
	MOV  L_HIPTR, X19;              \
	MOV  $3, X18;                   \
	CALL ·msacAdapt4Reg(SB);        \
	MOV  L_TOK, X11;                \
	ADD  X8, X11, X11;              \
	MOV  X11, L_TOK;                \
	MOV  $3, X12;                   \
	BNE  X8, X12, hidone;           \
	MOV  L_LEFT, X11;               \
	ADDI $-1, X11, X11;             \
	MOV  X11, L_LEFT;               \
	BNEZ X11, hitok;                \
hidone:                             \
	MOV  L_TOK, X11

#define HISTORE(LEVEL, STORECF)     \
	ADDI  $192, X11, X12;           \
	MOV   L_LEVELS, X14;            \
	ADD   LEVEL, X14, X14;          \
	MOVB  X12, (X14);               \
	SLLI  $11, X11, X11;            \
	MOV   L_RC, X14;                \
	OR    X14, X11, X11;            \
	MOV   X13, L_RC;                \
	STORECF

#define STORECF16 MOV L_CF, X12; SLLI $1, X13, X16; ADD X16, X12, X12; MOVH X11, (X12)
#define STORECF32 MOV L_CF, X12; SLLI $2, X13, X16; ADD X16, X12, X12; MOVW X11, (X12)

#define COEFS2D(STORECF)            \
	LOADARGS;                       \
	BLE  X5, ZERO, out;             \
loop:                               \
	MOV   L_SCAN, X11;              \
	SLLI  $1, X5, X12;              \
	ADD   X11, X12, X12;            \
	MOVHU (X12), X13;               \
	MOV   X13, L_RCI;               \
	MOV   L_LOCTX, X11;             \
	ADD   X5, X11, X11;             \
	MOVBU (X11), X14;               \
	MOV   L_LEVELS, X11;            \
	ADD   X13, X11, X11;            \
	MOV   L_STRIDE, X15;            \
	MOVBU 1(X11), X16;              \
	ADD   X15, X11, X17;            \
	MOVBU (X17), X18;               \
	ADD   X18, X16, X16;            \
	MOVBU 1(X17), X18;              \
	ADD   X18, X16, X16;            \
	MOV   X16, L_HIMAG;             \
	MOVBU 2(X11), X18;              \
	ADD   X18, X16, X16;            \
	ADD   X15, X17, X17;            \
	MOVBU (X17), X18;               \
	ADD   X18, X16, X16;            \
	LOCTX(X16);                     \
	ADD   X14, X16, X16;            \
	SYM(X16);                       \
	MOV   L_RCI, X13;               \
	MOV   $3, X11;                  \
	BEQ   X8, X11, hi;              \
	LOTOK(X13, STORECF);            \
	ADDI  $-1, X5, X5;              \
	BNEZ  X5, loop;                 \
	JMP   out;                      \
hi:                                 \
	MOV   L_SHIFT, X11;             \
	SRL   X11, X13, X12;            \
	MOV   L_MASK, X11;              \
	AND   X13, X11, X11;            \
	OR    X11, X12, X12;            \
	MOV   $7, X20;                  \
	MOV   $1, X11;                  \
	BGEU  X11, X12, base2;          \
	MOV   $14, X20;                 \
base2:                              \
	HITOK(X20);                     \
	MOV   L_RCI, X13;               \
	HISTORE(X13, STORECF);          \
	ADDI  $-1, X5, X5;              \
	BNEZ  X5, loop;                 \
out:                                \
	MOV   L_RC, X11;                \
	MOV   X11, ret+16(FP);          \
	RET

#define COEFS1D(STORECF)            \
	LOADARGS;                       \
	BLE  X5, ZERO, out;             \
loop:                               \
	MOV   L_MASK, X11;              \
	AND   X5, X11, X11;             \
	MOV   L_SHIFT, X12;             \
	SRL   X12, X5, X12;             \
	MOV   X12, L_Y;                 \
	MOV   L_SHA, X14;               \
	SLL   X14, X11, X13;            \
	MOV   L_SHB, X14;               \
	SLL   X14, X12, X14;            \
	OR    X14, X13, X13;            \
	MOV   X13, L_RCI;               \
	MOV   L_STRIDE, X15;            \
	MUL   X15, X11, X11;            \
	ADD   X12, X11, X11;            \
	MOV   X11, L_LEVEL;             \
	MOV   L_LEVELS, X17;            \
	ADD   X11, X17, X17;            \
	MOVBU 1(X17), X16;              \
	ADD   X15, X17, X18;            \
	MOVBU (X18), X18;               \
	ADD   X18, X16, X16;            \
	MOVBU 2(X17), X18;              \
	ADD   X18, X16, X16;            \
	MOV   X16, L_HIMAG;             \
	MOVBU 3(X17), X18;              \
	ADD   X18, X16, X16;            \
	MOVBU 4(X17), X18;              \
	ADD   X18, X16, X16;            \
	LOCTX(X16);                     \
	SLLI  $2, X12, X14;             \
	ADD   X12, X14, X14;            \
	MOV   $1, X18;                  \
	BGEU  X18, X12, offok;          \
	MOV   $10, X14;                 \
offok:                              \
	ADD   X14, X16, X16;            \
	ADDI  $26, X16, X16;            \
	SYM(X16);                       \
	MOV   L_RCI, X13;               \
	MOV   L_LEVEL, X20;             \
	MOV   $3, X11;                  \
	BEQ   X8, X11, hi;              \
	LOTOK(X20, STORECF);            \
	ADDI  $-1, X5, X5;              \
	BNEZ  X5, loop;                 \
	JMP   out;                      \
hi:                                 \
	MOV   $7, X21;                  \
	MOV   L_Y, X12;                 \
	BEQZ  X12, base1;               \
	MOV   $14, X21;                 \
base1:                              \
	HITOK(X21);                     \
	MOV   L_RCI, X13;               \
	MOV   L_LEVEL, X20;             \
	HISTORE(X20, STORECF);          \
	ADDI  $-1, X5, X5;              \
	BNEZ  X5, loop;                 \
out:                                \
	MOV   L_RC, X11;                \
	MOV   X11, ret+16(FP);          \
	RET

// func coefs2D16(s *msacContext, a *coefLoopArgs) int
TEXT ·coefs2D16(SB), NOSPLIT, $160-24
	COEFS2D(STORECF16)

// func coefs2D32(s *msacContext, a *coefLoopArgs) int
TEXT ·coefs2D32(SB), NOSPLIT, $160-24
	COEFS2D(STORECF32)

// func coefs1D16(s *msacContext, a *coefLoopArgs) int
TEXT ·coefs1D16(SB), NOSPLIT, $160-24
	COEFS1D(STORECF16)

// func coefs1D32(s *msacContext, a *coefLoopArgs) int
TEXT ·coefs1D32(SB), NOSPLIT, $160-24
	COEFS1D(STORECF32)
