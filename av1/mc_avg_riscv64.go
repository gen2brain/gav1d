//go:build riscv64 && riscv64.rva23u64 && go1.26 && !noasm

package av1

//go:noescape
func mcAvg8RVV(dst *uint8, dstStride int, t1, t2 *int16, w, h int)

//go:noescape
func mcAvg16RVV(dst *uint16, dstStride int, t1, t2 *int16, w, h int, rnd int32, sh int, max int32)

func mcAvg8Asm(dst []uint8, dstOff, dstStride int, tmp1, tmp2 []int16, w, h int, bitdepthMax int32) {
	if w <= 0 || h <= 0 {
		return
	}
	_ = dst[dstOff+(h-1)*dstStride+w-1]
	_ = tmp1[w*h-1]
	_ = tmp2[w*h-1]
	mcAvg8RVV(&dst[dstOff], dstStride, &tmp1[0], &tmp2[0], w, h)
}

func mcAvg16Asm(dst []uint16, dstOff, dstStride int, tmp1, tmp2 []int16, w, h int, bitdepthMax int32) {
	if w <= 0 || h <= 0 {
		return
	}
	_ = dst[dstOff+(h-1)*dstStride+w-1]
	_ = tmp1[w*h-1]
	_ = tmp2[w*h-1]
	ib := intermediateBits(bitdepthMax)
	mcAvg16RVV(&dst[dstOff], dstStride*2, &tmp1[0], &tmp2[0], w, h,
		int32(1<<ib)+prepBias(bitdepthMax)*2, ib+1, bitdepthMax)
}
