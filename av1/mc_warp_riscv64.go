//go:build riscv64 && riscv64.rva23u64 && go1.26 && !noasm

package av1

//go:noescape
func warp8RVV(dst *uint8, dstStride int, src *uint8, srcStride int, abcd *[4]int16,
	mx, my int, mid *int16, filters *[8]int8, rndH, rndV int32, shH, shV int)

//go:noescape
func warp16RVV(dst *uint16, dstStride int, src *uint16, srcStride int, abcd *[4]int16,
	mx, my int, mid *int16, filters *[8]int8, rndH, rndV int32, shH, shV int, max int)

func warpAffine8x8Asm8(dst []uint8, dstOff, dstStride int, src []uint8, srcOff, srcStride int,
	abcd *[4]int16, mx, my int, bitdepthMax int32,
) {
	_ = dst[dstOff+7*dstStride+7]
	_ = src[srcOff+11*srcStride+11]
	_ = src[srcOff-3*srcStride-3]
	var mid [8 * 16]int16
	shH, shV := 7-intermediateBits(bitdepthMax), 7+intermediateBits(bitdepthMax)
	warp8RVV(&dst[dstOff], dstStride, &src[srcOff-3*srcStride-3], srcStride, abcd, mx, my,
		&mid[0], &mcWarpFilter[0], int32(1<<shH>>1), int32(1<<(shV-1)), shH, shV)
}

func warpAffine8x8Asm16(dst []uint16, dstOff, dstStride int, src []uint16, srcOff, srcStride int,
	abcd *[4]int16, mx, my int, bitdepthMax int32,
) {
	_ = dst[dstOff+7*dstStride+7]
	_ = src[srcOff+11*srcStride+11]
	_ = src[srcOff-3*srcStride-3]
	var mid [8 * 16]int16
	shH, shV := 7-intermediateBits(bitdepthMax), 7+intermediateBits(bitdepthMax)
	warp16RVV(&dst[dstOff], dstStride*2, &src[srcOff-3*srcStride-3], srcStride*2, abcd, mx, my,
		&mid[0], &mcWarpFilter[0], int32(1<<shH>>1), int32(1<<(shV-1)), shH, shV, int(bitdepthMax))
}

//go:noescape
func warpT8RVV(dst *int16, dstStride int, src *uint8, srcStride int, abcd *[4]int16,
	mx, my int, mid *int16, filters *[8]int8, rndH, rndV int32, shH, shV int, bias int)

//go:noescape
func warpT16RVV(dst *int16, dstStride int, src *uint16, srcStride int, abcd *[4]int16,
	mx, my int, mid *int16, filters *[8]int8, rndH, rndV int32, shH, shV int, bias int)

func warpAffine8x8tAsm8(tmp []int16, tmpStride int, src []uint8, srcOff, srcStride int,
	abcd *[4]int16, mx, my int, bitdepthMax int32,
) {
	_ = tmp[7*tmpStride+7]
	_ = src[srcOff+11*srcStride+11]
	_ = src[srcOff-3*srcStride-3]
	var mid [8 * 16]int16
	shH := 7 - intermediateBits(bitdepthMax)
	warpT8RVV(&tmp[0], tmpStride*2, &src[srcOff-3*srcStride-3], srcStride, abcd, mx, my,
		&mid[0], &mcWarpFilter[0], int32(1<<shH>>1), 64, shH, 7, int(prepBias(bitdepthMax)))
}

func warpAffine8x8tAsm16(tmp []int16, tmpStride int, src []uint16, srcOff, srcStride int,
	abcd *[4]int16, mx, my int, bitdepthMax int32,
) {
	_ = tmp[7*tmpStride+7]
	_ = src[srcOff+11*srcStride+11]
	_ = src[srcOff-3*srcStride-3]
	var mid [8 * 16]int16
	shH := 7 - intermediateBits(bitdepthMax)
	warpT16RVV(&tmp[0], tmpStride*2, &src[srcOff-3*srcStride-3], srcStride*2, abcd, mx, my,
		&mid[0], &mcWarpFilter[0], int32(1<<shH>>1), 64, shH, 7, int(prepBias(bitdepthMax)))
}
