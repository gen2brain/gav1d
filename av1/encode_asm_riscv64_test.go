//go:build riscv64 && riscv64.rva23u64 && go1.26 && !noasm

package av1

func hasAsmResidual() bool { return true }

func hasAsmSatd4() bool { return true }

func hasAsmSatd8() bool { return true }

func hasAsmSse() bool { return true }
