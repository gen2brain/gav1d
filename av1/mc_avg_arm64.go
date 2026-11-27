//go:build arm64 && !noasm

package av1

//go:noescape
func mcAvg8NEON(dst *uint8, dstStride int, t1, t2 *int16, w, h int)

//go:noescape
func mcAvg16NEON(dst *uint16, dstStride int, t1, t2 *int16, w, h int, rnd int32, sh int, max int32)

func mcAvg8Asm(dst []uint8, dstOff, dstStride int, tmp1, tmp2 []int16, w, h int, bitdepthMax int32) {
	if w < 4 || w&3 != 0 || w > 8 && w&15 != 0 || h <= 0 {
		mcAvg(dst, dstOff, dstStride, tmp1, tmp2, w, h, bitdepthMax)

		return
	}
	_ = dst[dstOff+(h-1)*dstStride+w-1]
	_ = tmp1[w*h-1]
	_ = tmp2[w*h-1]
	mcAvg8NEON(&dst[dstOff], dstStride, &tmp1[0], &tmp2[0], w, h)
}

func mcAvg16Asm(dst []uint16, dstOff, dstStride int, tmp1, tmp2 []int16, w, h int, bitdepthMax int32) {
	if w < 4 || w&3 != 0 || w > 4 && w&7 != 0 || h <= 0 {
		mcAvg(dst, dstOff, dstStride, tmp1, tmp2, w, h, bitdepthMax)

		return
	}
	_ = dst[dstOff+(h-1)*dstStride+w-1]
	_ = tmp1[w*h-1]
	_ = tmp2[w*h-1]
	ib := intermediateBits(bitdepthMax)
	mcAvg16NEON(&dst[dstOff], dstStride*2, &tmp1[0], &tmp2[0], w, h,
		int32(1<<ib)+prepBias(bitdepthMax)*2, ib+1, bitdepthMax)
}
