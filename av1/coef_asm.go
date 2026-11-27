//go:build (amd64 || arm64 || (riscv64 && riscv64.rva23u64 && go1.26)) && !noasm

package av1

import "unsafe"

const hasCoefAsm = true

type coefLoopArgs struct {
	scan     *uint16
	loCtxOff *uint8
	levels   *uint8
	cf       unsafe.Pointer
	loCdf    *[4]uint16
	hiCdf    *[4]uint16
	i        int
	stride   int
	shift    int
	mask     int
	rc       int
	shA      int
	shB      int
}

//go:noescape
func coefs2D16(s *msacContext, a *coefLoopArgs) int

//go:noescape
func coefs2D32(s *msacContext, a *coefLoopArgs) int

//go:noescape
func coefs1D16(s *msacContext, a *coefLoopArgs) int

//go:noescape
func coefs1D32(s *msacContext, a *coefLoopArgs) int

func coefs2DAsm[C coef](s *msacContext, cf []C, scan []uint16, loCtxOff []uint8, levels *[32 * 34]uint8,
	loCdf *[41][4]uint16, hiCdf *[21][4]uint16, eob, stride, shift int, mask, rc uint32,
) uint32 {
	_ = scan[eob-1]
	_ = loCtxOff[eob-1]
	_ = cf[len(scan)-1]
	a := coefLoopArgs{
		scan: &scan[0], loCtxOff: &loCtxOff[0], levels: &levels[0], cf: unsafe.Pointer(&cf[0]),
		loCdf: &loCdf[0], hiCdf: &hiCdf[0], i: eob - 1, stride: stride, shift: shift,
		mask: int(mask), rc: int(rc),
	}
	if unsafe.Sizeof(cf[0]) == 2 {
		return uint32(coefs2D16(s, &a))
	}

	return uint32(coefs2D32(s, &a))
}

func coefs1DAsm[C coef](s *msacContext, cf []C, levels *[32 * 34]uint8,
	loCdf *[41][4]uint16, hiCdf *[21][4]uint16, n, eob, stride, shift, shA, shB int, mask, rc uint32,
) uint32 {
	_ = cf[n-1]
	if eob > n || (int(mask)*stride+(eob>>shift)+4+stride) >= len(levels) {
		panic("coefs1DAsm: block out of range")
	}
	a := coefLoopArgs{
		levels: &levels[0], cf: unsafe.Pointer(&cf[0]), loCdf: &loCdf[0], hiCdf: &hiCdf[0],
		i: eob - 1, stride: stride, shift: shift, mask: int(mask), rc: int(rc), shA: shA, shB: shB,
	}
	if unsafe.Sizeof(cf[0]) == 2 {
		return uint32(coefs1D16(s, &a))
	}

	return uint32(coefs1D32(s, &a))
}
