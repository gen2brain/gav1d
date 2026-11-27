//go:build !(amd64 || arm64 || (riscv64 && riscv64.rva23u64 && go1.26)) || noasm

package av1

const hasCoefAsm = false

func coefs2DAsm[C coef](s *msacContext, cf []C, scan []uint16, loCtxOff []uint8, levels *[32 * 34]uint8,
	loCdf *[41][4]uint16, hiCdf *[21][4]uint16, eob, stride, shift int, mask, rc uint32,
) uint32 {
	panic("unreachable")
}

func coefs1DAsm[C coef](s *msacContext, cf []C, levels *[32 * 34]uint8,
	loCdf *[41][4]uint16, hiCdf *[21][4]uint16, n, eob, stride, shift, shA, shB int, mask, rc uint32,
) uint32 {
	panic("unreachable")
}
