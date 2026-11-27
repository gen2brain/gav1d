package av1

import (
	"strconv"
	"strings"
	"testing"
)

const (
	mcStride = 256
	mcRows   = 192
	mcPad    = 16
)

func mcGen(iter, kind, i int) uint16 {
	v := uint32(i)*2654435761 + uint32(kind)*2246822519 + uint32(iter)*3266489917
	v ^= v >> 15
	v *= 2654435761

	return uint16(v >> 16)
}

type mcBufs[P pixel] struct {
	src, dst   []P
	t1, t2     []int16
	msk, wmask []uint8
	blendTmp   []P
}

func mcFill[P pixel](b, iter int, bitdepthMax int32) *mcBufs[P] {
	m := &mcBufs[P]{
		src:      make([]P, mcRows*mcStride),
		dst:      make([]P, mcRows*mcStride),
		t1:       make([]int16, 128*128),
		t2:       make([]int16, 128*128),
		msk:      make([]uint8, 128*128),
		wmask:    make([]uint8, 128*128),
		blendTmp: make([]P, 128*128),
	}
	for i := range m.src {
		m.src[i] = P(mcGen(iter, b*8+0, i) & uint16(bitdepthMax))
		m.dst[i] = P(mcGen(iter, b*8+1, i) & uint16(bitdepthMax))
	}
	ib := intermediateBits(bitdepthMax)
	bias := prepBias(bitdepthMax)
	for i := range m.t1 {
		a := int32(mcGen(iter, b*8+2, i) & uint16(bitdepthMax))
		c := int32(mcGen(iter, b*8+3, i) & uint16(bitdepthMax))
		m.t1[i] = int16(a<<ib - bias)
		m.t2[i] = int16(c<<ib - bias)
		m.msk[i] = uint8(mcGen(iter, b*8+4, i) & 63)
		m.blendTmp[i] = P(mcGen(iter, b*8+5, i) & uint16(bitdepthMax))
	}

	return m
}

func (m *mcBufs[P]) dump(w, h int) []int {
	base := mcPad*mcStride + mcPad
	out := make([]int, 0, w*h)
	for y := range h {
		for x := range w {
			out = append(out, int(m.dst[base+y*mcStride+x]))
		}
	}

	return out
}

func runMC[P pixel](b, iter, filter2d, isPrep, w, h, mx, my int, bitdepthMax int32) []int {
	m := mcFill[P](b, iter, bitdepthMax)
	src := m.src
	base := mcPad*mcStride + mcPad

	out := make([]int, 0, w*h)
	if isPrep != 0 {
		tmp := make([]int16, 128*128)
		mct(newDspGo[P](), mcMidBuf[:], tmp, src, base, mcStride, w, h, mx, my, filter2d, bitdepthMax)
		for i := range w * h {
			out = append(out, int(tmp[i]))
		}

		return out
	}

	mc(newDspGo[P](), mcMidBuf[:], m.dst, base, mcStride, src, base, mcStride, w, h, mx, my,
		filter2d, bitdepthMax)

	return m.dump(w, h)
}

func runMCCompound[P pixel](b, iter, kind, w, h, weight int, bitdepthMax int32) []int {
	m := mcFill[P](b, iter, bitdepthMax)
	base := mcPad*mcStride + mcPad

	switch kind {
	case 0:
		mcAvg(m.dst, base, mcStride, m.t1, m.t2, w, h, bitdepthMax)
	case 1:
		mcWAvg(m.dst, base, mcStride, m.t1, m.t2, w, h, weight, bitdepthMax)
	default:
		mcMask(m.dst, base, mcStride, m.t1, m.t2, w, h, m.msk, bitdepthMax)
	}

	return m.dump(w, h)
}

func runMCWMask[P pixel](b, iter, ss, sign, w, h int, bitdepthMax int32) []int {
	m := mcFill[P](b, iter, bitdepthMax)
	base := mcPad*mcStride + mcPad
	ssHor, ssVer := b2i(ss > 0), b2i(ss > 1)

	mcWMask(m.dst, base, mcStride, m.t1, m.t2, w, h, m.wmask, sign, ssHor, ssVer,
		bitdepthMax)

	out := m.dump(w, h)
	for i := range (w >> ssHor) * (h >> ssVer) {
		out = append(out, int(m.wmask[i]))
	}

	return out
}

func runMCBlend[P pixel](b, iter, kind, w, h int, bitdepthMax int32) []int {
	m := mcFill[P](b, iter, bitdepthMax)
	base := mcPad*mcStride + mcPad

	switch kind {
	case 0:
		mcBlend(m.dst, base, mcStride, m.blendTmp, w, h, m.msk)
	case 1:
		mcBlendV(m.dst, base, mcStride, m.blendTmp, w, h)
	default:
		mcBlendH(m.dst, base, mcStride, m.blendTmp, w, h)
	}

	return m.dump(w, h)
}

func runMCWarp[P pixel](b, iter int, abcd *[4]int16, mx, my int, bitdepthMax int32) []int {
	m := mcFill[P](b, iter, bitdepthMax)
	base := mcPad*mcStride + mcPad

	warpAffine8x8(m.dst, base, mcStride, m.src, base, mcStride, abcd, mx, my, bitdepthMax)

	return m.dump(8, 8)
}

func runMCScaled[P pixel](b, iter, filter2d, isPrep, w, h, mx, my, dx, dy int,
	bitdepthMax int32,
) []int {
	m := mcFill[P](b, iter, bitdepthMax)
	base := mcPad*mcStride + mcPad

	if isPrep != 0 {
		tmp := make([]int16, 128*128)
		mctScaled(tmp, m.src, base, mcStride, w, h, mx, my, dx, dy, filter2d, bitdepthMax)
		out := make([]int, 0, w*h)
		for i := range w * h {
			out = append(out, int(tmp[i]))
		}

		return out
	}

	mcScaled(m.dst, base, mcStride, m.src, base, mcStride, w, h, mx, my, dx, dy,
		filter2d, bitdepthMax)

	return m.dump(w, h)
}

func runMCWarpT[P pixel](b, iter int, abcd *[4]int16, mx, my int, bitdepthMax int32) []int {
	m := mcFill[P](b, iter, bitdepthMax)
	base := mcPad*mcStride + mcPad

	tmp := make([]int16, 64)
	warpAffine8x8t(tmp, 8, m.src, base, mcStride, abcd, mx, my, bitdepthMax)

	out := make([]int, 0, 64)
	for i := range 64 {
		out = append(out, int(tmp[i]))
	}

	return out
}

func runMCEmuEdge[P pixel](b, iter, w, h, iw, ih, x, y int, bitdepthMax int32) []int {
	m := mcFill[P](b, iter, bitdepthMax)
	base := mcPad*mcStride + mcPad

	emuEdge(w, h, iw, ih, x, y, m.dst, base, mcStride, m.src, base, mcStride)

	return m.dump(w, h)
}

var mcMidBuf [135 * mcMidStride]int16

func TestMC(t *testing.T) {
	sc, closeFixture := openFixture(t, "mc.txt")
	defer closeFixture()

	var cases int

	for line := 1; sc.Scan(); line++ {
		fields := strings.Fields(sc.Text())
		if len(fields) == 0 || fields[0] == "mc" {
			continue
		}

		num := func(s string) int {
			v, err := strconv.Atoi(s)
			if err != nil {
				t.Fatalf("line %d: %v", line, err)
			}

			return v
		}

		kind := fields[0]
		bpc := num(fields[1])
		iter := num(fields[2])
		bitdepthMax := int32(1<<bpc - 1)
		b := (bpc - 8) / 2
		hi := bpc != 8

		var nArgs int
		switch kind {
		case "M":
			nArgs = 6
		case "A":
			nArgs = 4
		case "W":
			nArgs = 4
		case "B":
			nArgs = 3
		case "P":
			nArgs = 6
		case "E":
			nArgs = 6
		case "S":
			nArgs = 8
		case "T2":
			nArgs = 6
		default:
			t.Fatalf("line %d: unknown record %q", line, kind)
		}
		if fields[3+nArgs] != "=" {
			t.Fatalf("line %d: malformed %s record", line, kind)
		}
		a := fields[3 : 3+nArgs]
		want := fields[4+nArgs:]

		var got []int
		var w int

		switch kind {
		case "M":
			filter2d, isPrep := num(a[0]), num(a[1])
			h, mx, my := num(a[3]), num(a[4]), num(a[5])
			w = num(a[2])
			if hi {
				got = runMC[uint16](b, iter, filter2d, isPrep, w, h, mx, my, bitdepthMax)
			} else {
				got = runMC[uint8](b, iter, filter2d, isPrep, w, h, mx, my, bitdepthMax)
			}
		case "A":
			ck, h, weight := num(a[0]), num(a[2]), num(a[3])
			w = num(a[1])
			if hi {
				got = runMCCompound[uint16](b, iter, ck, w, h, weight, bitdepthMax)
			} else {
				got = runMCCompound[uint8](b, iter, ck, w, h, weight, bitdepthMax)
			}
		case "W":
			ss, sign, h := num(a[0]), num(a[1]), num(a[3])
			w = num(a[2])
			if hi {
				got = runMCWMask[uint16](b, iter, ss, sign, w, h, bitdepthMax)
			} else {
				got = runMCWMask[uint8](b, iter, ss, sign, w, h, bitdepthMax)
			}
		case "B":
			ck, h := num(a[0]), num(a[2])
			w = num(a[1])
			if hi {
				got = runMCBlend[uint16](b, iter, ck, w, h, bitdepthMax)
			} else {
				got = runMCBlend[uint8](b, iter, ck, w, h, bitdepthMax)
			}
		case "P":
			abcd := [4]int16{
				int16(num(a[0])), int16(num(a[1])), int16(num(a[2])), int16(num(a[3])),
			}
			mx, my := num(a[4]), num(a[5])
			w = 8
			if hi {
				got = runMCWarp[uint16](b, iter, &abcd, mx, my, bitdepthMax)
			} else {
				got = runMCWarp[uint8](b, iter, &abcd, mx, my, bitdepthMax)
			}
		case "S":
			filter2d, isPrep := num(a[0]), num(a[1])
			h := num(a[3])
			mx, my := num(a[4]), num(a[5])
			dx, dy := num(a[6]), num(a[7])
			w = num(a[2])
			if hi {
				got = runMCScaled[uint16](b, iter, filter2d, isPrep, w, h, mx, my, dx, dy, bitdepthMax)
			} else {
				got = runMCScaled[uint8](b, iter, filter2d, isPrep, w, h, mx, my, dx, dy, bitdepthMax)
			}
		case "T2":
			abcd := [4]int16{
				int16(num(a[0])), int16(num(a[1])), int16(num(a[2])), int16(num(a[3])),
			}
			mx, my := num(a[4]), num(a[5])
			w = 8
			if hi {
				got = runMCWarpT[uint16](b, iter, &abcd, mx, my, bitdepthMax)
			} else {
				got = runMCWarpT[uint8](b, iter, &abcd, mx, my, bitdepthMax)
			}
		case "E":
			h, iw, ih := num(a[1]), num(a[2]), num(a[3])
			x, y := num(a[4]), num(a[5])
			w = num(a[0])
			if hi {
				got = runMCEmuEdge[uint16](b, iter, w, h, iw, ih, x, y, bitdepthMax)
			} else {
				got = runMCEmuEdge[uint8](b, iter, w, h, iw, ih, x, y, bitdepthMax)
			}
		}

		if len(got) != len(want) {
			t.Fatalf("line %d: %s: %d outputs, want %d", line, kind, len(got), len(want))
		}
		for i, v := range got {
			if v != num(want[i]) {
				t.Fatalf("line %d: %s bpc=%d args=%v out[%d][%d] = %d, want %s",
					line, kind, bpc, a, i/w, i%w, v, want[i])
			}
		}

		cases++
	}

	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}

	if cases == 0 {
		t.Fatal("no fixture records")
	}

	t.Logf("%d cases", cases)
}

// TestPut8tapAsm checks the architecture-specific put8tap against the pure Go
// one over every block shape, filter type and subpel position. The whole
// destination buffer is compared, so a kernel that writes outside the block
// fails.
func TestPut8tapAsm(t *testing.T) {
	d, ref := newDsp[uint8](), newDspGo[uint8]()
	base := mcPad*mcStride + mcPad
	widths := []int{2, 4, 8, 16, 32, 64, 128}
	heights := []int{2, 4, 8, 16, 64}
	subpel := []int{0, 1, 7, 15}
	cases := 0

	got := make([]uint8, mcRows*mcStride)
	want := make([]uint8, mcRows*mcStride)

	for iter := range 2 {
		m := mcFill[uint8](0, iter, 255)
		for _, filter2d := range filter2dFilterType {
			for _, mx := range subpel {
				for _, my := range subpel {
					for _, w := range widths {
						for _, h := range heights {
							copy(got, m.dst)
							copy(want, m.dst)
							d.put8tap(mcMidBuf[:], got, base, mcStride, m.src, base, mcStride,
								w, h, mx, my, filter2d, 255)
							ref.put8tap(mcMidBuf[:], want, base, mcStride, m.src, base, mcStride,
								w, h, mx, my, filter2d, 255)

							for i := range want {
								if got[i] == want[i] {
									continue
								}
								t.Fatalf("%dx%d mx=%d my=%d filter=%d: [%d,%d] = %d, want %d",
									w, h, mx, my, filter2d,
									(i-base)/mcStride, (i-base)%mcStride, got[i], want[i])
							}
							cases++
						}
					}
				}
			}
		}
	}

	t.Logf("%d cases", cases)
}

// TestPut8tap16Asm checks the same filter at high bit depth, where the byte
// multiply of the 8-bit kernel cannot carry the samples.
func TestPut8tap16Asm(t *testing.T) {
	d, ref := newDsp[uint16](), newDspGo[uint16]()
	base := mcPad*mcStride + mcPad
	widths := []int{2, 4, 8, 16, 32, 64, 128}
	heights := []int{2, 4, 8, 16, 64}
	subpel := []int{0, 1, 7, 15}
	cases := 0

	got := make([]uint16, mcRows*mcStride)
	want := make([]uint16, mcRows*mcStride)

	for _, pixMax := range []int32{1023, 4095} {
		for iter := range 2 {
			m := mcFill[uint16](0, iter, pixMax)
			for _, filter2d := range filter2dFilterType {
				for _, mx := range subpel {
					for _, my := range subpel {
						for _, w := range widths {
							for _, h := range heights {
								copy(got, m.dst)
								copy(want, m.dst)
								d.put8tap(mcMidBuf[:], got, base, mcStride, m.src, base, mcStride,
									w, h, mx, my, filter2d, pixMax)
								ref.put8tap(mcMidBuf[:], want, base, mcStride, m.src, base, mcStride,
									w, h, mx, my, filter2d, pixMax)

								for i := range want {
									if got[i] == want[i] {
										continue
									}
									t.Fatalf("bpc=%d %dx%d mx=%d my=%d filter=%d: [%d,%d] = %d, want %d",
										pixMax, w, h, mx, my, filter2d,
										(i-base)/mcStride, (i-base)%mcStride, got[i], want[i])
								}
								cases++
							}
						}
					}
				}
			}
		}
	}

	t.Logf("%d cases", cases)
}

func TestBilin16Asm(t *testing.T) {
	d, ref := newDsp[uint16](), newDspGo[uint16]()
	base := mcPad*mcStride + mcPad
	widths := []int{2, 4, 8, 16, 32, 64, 128}
	heights := []int{2, 4, 8, 16, 64}
	subpel := []int{0, 1, 7, 15}
	cases := 0

	got := make([]uint16, mcRows*mcStride)
	want := make([]uint16, mcRows*mcStride)
	gotT := make([]int16, 128*128+64)
	wantT := make([]int16, 128*128+64)

	for _, pixMax := range []int32{1023, 4095} {
		for iter := range 2 {
			m := mcFill[uint16](0, iter, pixMax)
			for _, mx := range subpel {
				for _, my := range subpel {
					for _, w := range widths {
						for _, h := range heights {
							copy(got, m.dst)
							copy(want, m.dst)
							d.putBilin(mcMidBuf[:], got, base, mcStride, m.src, base,
								mcStride, w, h, mx, my, pixMax)
							ref.putBilin(mcMidBuf[:], want, base, mcStride, m.src, base,
								mcStride, w, h, mx, my, pixMax)

							for i := range want {
								if got[i] == want[i] {
									continue
								}
								t.Fatalf("put bpc=%d %dx%d mx=%d my=%d: [%d,%d] = %d, want %d",
									pixMax, w, h, mx, my, (i-base)/mcStride,
									(i-base)%mcStride, got[i], want[i])
							}

							for i := range gotT {
								gotT[i], wantT[i] = -1, -1
							}
							d.prepBilin(mcMidBuf[:], gotT, m.src, base, mcStride,
								w, h, mx, my, pixMax)
							ref.prepBilin(mcMidBuf[:], wantT, m.src, base, mcStride,
								w, h, mx, my, pixMax)

							for i := range wantT {
								if gotT[i] == wantT[i] {
									continue
								}
								t.Fatalf("prep bpc=%d %dx%d mx=%d my=%d: [%d,%d] = %d, want %d",
									pixMax, w, h, mx, my, i/w, i%w, gotT[i], wantT[i])
							}
							cases++
						}
					}
				}
			}
		}
	}

	t.Logf("%d cases", cases)
}

func BenchmarkPut8tap(b *testing.B) {
	d := newDsp[uint8]()
	base := mcPad*mcStride + mcPad
	m := mcFill[uint8](0, 0, 255)
	dst := make([]uint8, mcRows*mcStride)

	for _, w := range []int{2, 4, 8, 16} {
		for _, sub := range []struct {
			name   string
			mx, my int
		}{{"h", 7, 0}, {"v", 0, 7}, {"hv", 7, 7}} {
			b.Run(strconv.Itoa(w)+"x"+strconv.Itoa(w)+"-"+sub.name, func(b *testing.B) {
				for b.Loop() {
					d.put8tap(mcMidBuf[:], dst, base, mcStride, m.src, base, mcStride,
						w, w, sub.mx, sub.my, filter2dFilterType[0], 255)
				}
				b.ReportMetric(float64(w*w)*float64(b.N)/b.Elapsed().Seconds()/1e6, "Mpixel/s")
			})
		}
	}
}

func BenchmarkPrep8tap(b *testing.B) {
	base := mcPad*mcStride + mcPad
	m := mcFill[uint8](0, 0, 255)
	tmp := make([]int16, 128*128)

	for _, w := range []int{4, 8, 16} {
		b.Run(strconv.Itoa(w)+"x"+strconv.Itoa(w), func(b *testing.B) {
			for b.Loop() {
				mct(newDsp[uint8](), mcMidBuf[:], tmp, m.src, base, mcStride, w, w, 7, 7,
					filter2dFilterType[0], 255)
			}
			b.ReportMetric(float64(w*w)*float64(b.N)/b.Elapsed().Seconds()/1e6, "Mpixel/s")
		})
	}
}

// TestPrep8tapAsm checks the compound filter against the pure Go one.
func TestPrep8tapAsm(t *testing.T) {
	d, ref := newDsp[uint8](), newDspGo[uint8]()
	base := mcPad*mcStride + mcPad
	widths := []int{2, 4, 8, 16, 32, 64, 128}
	heights := []int{2, 4, 8, 16, 64}
	subpel := []int{0, 1, 7, 15}
	cases := 0

	got := make([]int16, 128*128+64)
	want := make([]int16, 128*128+64)

	for iter := range 2 {
		m := mcFill[uint8](0, iter, 255)
		for _, filter2d := range filter2dFilterType {
			for _, mx := range subpel {
				for _, my := range subpel {
					for _, w := range widths {
						for _, h := range heights {
							for i := range got {
								got[i], want[i] = -1, -1
							}
							d.prep8tap(mcMidBuf[:], got, m.src, base, mcStride,
								w, h, mx, my, filter2d, 255)
							ref.prep8tap(mcMidBuf[:], want, m.src, base, mcStride,
								w, h, mx, my, filter2d, 255)

							for i := range want {
								if got[i] == want[i] {
									continue
								}
								t.Fatalf("%dx%d mx=%d my=%d filter=%d: [%d,%d] = %d, want %d",
									w, h, mx, my, filter2d, i/w, i%w, got[i], want[i])
							}
							cases++
						}
					}
				}
			}
		}
	}

	t.Logf("%d cases", cases)
}

func TestPrep8tap16Asm(t *testing.T) {
	d, ref := newDsp[uint16](), newDspGo[uint16]()
	base := mcPad*mcStride + mcPad
	widths := []int{2, 4, 8, 16, 32, 64, 128}
	heights := []int{2, 4, 8, 16, 64}
	subpel := []int{0, 1, 7, 15}
	cases := 0

	got := make([]int16, 128*128+64)
	want := make([]int16, 128*128+64)

	for _, pixMax := range []int32{1023, 4095} {
		for iter := range 2 {
			m := mcFill[uint16](0, iter, pixMax)
			for _, filter2d := range filter2dFilterType {
				for _, mx := range subpel {
					for _, my := range subpel {
						for _, w := range widths {
							for _, h := range heights {
								for i := range got {
									got[i], want[i] = -1, -1
								}
								d.prep8tap(mcMidBuf[:], got, m.src, base, mcStride,
									w, h, mx, my, filter2d, pixMax)
								ref.prep8tap(mcMidBuf[:], want, m.src, base, mcStride,
									w, h, mx, my, filter2d, pixMax)

								for i := range want {
									if got[i] == want[i] {
										continue
									}
									t.Fatalf("bpc=%d %dx%d mx=%d my=%d filter=%d: [%d,%d] = %d, want %d",
										pixMax, w, h, mx, my, filter2d, i/w, i%w,
										got[i], want[i])
								}
								cases++
							}
						}
					}
				}
			}
		}
	}

	t.Logf("%d cases", cases)
}

// TestBilinAsm checks the bilinear filters against the pure Go ones.
func TestBilinAsm(t *testing.T) {
	d, ref := newDsp[uint8](), newDspGo[uint8]()
	base := mcPad*mcStride + mcPad
	widths := []int{2, 4, 8, 16, 32, 64, 128}
	heights := []int{2, 4, 8, 16, 64}
	subpel := []int{0, 1, 7, 15}
	cases := 0

	for iter := range 2 {
		m := mcFill[uint8](0, iter, 255)
		for _, mx := range subpel {
			for _, my := range subpel {
				for _, w := range widths {
					for _, h := range heights {
						got := make([]uint8, mcRows*mcStride)
						want := make([]uint8, mcRows*mcStride)
						copy(got, m.dst)
						copy(want, m.dst)
						d.putBilin(mcMidBuf[:], got, base, mcStride, m.src, base, mcStride,
							w, h, mx, my, 255)
						ref.putBilin(mcMidBuf[:], want, base, mcStride, m.src, base, mcStride,
							w, h, mx, my, 255)
						for i := range want {
							if got[i] != want[i] {
								t.Fatalf("put %dx%d mx=%d my=%d: [%d,%d] = %d, want %d",
									w, h, mx, my, (i-base)/mcStride, (i-base)%mcStride,
									got[i], want[i])
							}
						}

						pg := make([]int16, 128*128+64)
						pw := make([]int16, 128*128+64)
						for i := range pg {
							pg[i], pw[i] = -1, -1
						}
						d.prepBilin(mcMidBuf[:], pg, m.src, base, mcStride, w, h, mx, my, 255)
						ref.prepBilin(mcMidBuf[:], pw, m.src, base, mcStride, w, h, mx, my, 255)
						for i := range pw {
							if pg[i] != pw[i] {
								t.Fatalf("prep %dx%d mx=%d my=%d: [%d,%d] = %d, want %d",
									w, h, mx, my, i/w, i%w, pg[i], pw[i])
							}
						}
						cases++
					}
				}
			}
		}
	}

	t.Logf("%d cases", cases)
}

func testAvgAsm[P pixel](t *testing.T, d, ref *dspContext[P], bitdepthMax int32, lo, hi int) {
	t.Helper()

	base := mcPad*mcStride + mcPad
	t1 := make([]int16, 128*128)
	t2 := make([]int16, 128*128)
	got := make([]P, mcRows*mcStride)
	want := make([]P, mcRows*mcStride)
	cases := 0

	for iter := range 3 {
		for i := range t1 {
			t1[i] = int16(lo + int(mcGen(iter, 2, i))%(hi-lo+1))
			t2[i] = int16(lo + int(mcGen(iter, 3, i))%(hi-lo+1))
			if iter == 2 {
				t1[i], t2[i] = int16([]int{lo, hi}[i&1]), int16([]int{lo, hi}[i>>1&1])
			}
		}
		for i := range got {
			got[i] = P(mcGen(iter, 1, i) & uint16(bitdepthMax))
		}
		copy(want, got)

		for _, w := range []int{2, 4, 8, 16, 32, 64, 128} {
			for _, h := range []int{2, 4, 8, 16, 32, 64, 128} {
				d.avg(got, base, mcStride, t1, t2, w, h, bitdepthMax)
				ref.avg(want, base, mcStride, t1, t2, w, h, bitdepthMax)
				for i := range want {
					if got[i] != want[i] {
						t.Fatalf("%dx%d max=%d: [%d,%d] = %d, want %d", w, h, bitdepthMax,
							(i-base)/mcStride, (i-base)%mcStride, got[i], want[i])
					}
				}
				cases++
			}
		}
	}

	t.Logf("%d cases", cases)
}

func TestAvgAsm(t *testing.T) {
	testAvgAsm(t, newDsp[uint8](), newDspGo[uint8](), 255, -8192, 8191)
	testAvgAsm(t, newDsp[uint16](), newDspGo[uint16](), 1023, -32768, 32767)
	testAvgAsm(t, newDsp[uint16](), newDspGo[uint16](), 4095, -32768, 32767)
}

func testWarpAsm[P pixel](t *testing.T, d, ref *dspContext[P], bitdepthMax int32) {
	t.Helper()

	base := mcPad*mcStride + mcPad
	got := make([]P, mcRows*mcStride)
	want := make([]P, mcRows*mcStride)
	cases := 0

	inRange := func(v0, step0, step1 int, n0, n1 int) bool {
		for _, i := range []int{0, n0 - 1} {
			for _, j := range []int{0, n1 - 1} {
				k := 64 + ((v0 + i*step0 + j*step1 + 512) >> 10)
				if k < 0 || k > 192 {
					return false
				}
			}
		}

		return true
	}

	for iter := range 4 {
		m := mcFill[P](0, iter, bitdepthMax)
		if iter == 3 {
			for i := range m.src {
				m.src[i] = P(int32(i>>1&1^i/mcStride&1) * bitdepthMax)
			}
		}

		for k := range 3000 {
			r := func(kind, lim int) int {
				return int(mcGen(iter*7919+k, kind, k))%(2*lim+1) - lim
			}
			abcd := [4]int16{int16(r(10, 1200)), int16(r(11, 1200)), int16(r(12, 1200)), int16(r(13, 1200))}
			mx, my := r(14, 70000), r(15, 70000)
			if k < 193 {
				abcd = [4]int16{}
				mx, my = (k-64)<<10, (192-k-64)<<10
			}
			if !inRange(mx, int(abcd[0]), int(abcd[1]), 8, 15) || !inRange(my, int(abcd[2]), int(abcd[3]), 8, 8) {
				continue
			}

			copy(got, m.dst)
			copy(want, m.dst)
			d.warp8x8(got, base, mcStride, m.src, base, mcStride, &abcd, mx, my, bitdepthMax)
			ref.warp8x8(want, base, mcStride, m.src, base, mcStride, &abcd, mx, my, bitdepthMax)

			for i := range want {
				if got[i] != want[i] {
					t.Fatalf("abcd=%v mx=%d my=%d max=%d: [%d,%d] = %d, want %d", abcd, mx, my,
						bitdepthMax, (i-base)/mcStride, (i-base)%mcStride, got[i], want[i])
				}
			}

			var gotT, wantT [8 * 12]int16
			d.warp8x8t(gotT[:], 12, m.src, base, mcStride, &abcd, mx, my, bitdepthMax)
			ref.warp8x8t(wantT[:], 12, m.src, base, mcStride, &abcd, mx, my, bitdepthMax)
			if gotT != wantT {
				t.Fatalf("prep abcd=%v mx=%d my=%d max=%d: %v, want %v", abcd, mx, my, bitdepthMax, gotT, wantT)
			}
			cases++
		}
	}

	t.Logf("%d cases", cases)
}

func TestWarpAsm(t *testing.T) {
	testWarpAsm(t, newDsp[uint8](), newDspGo[uint8](), 255)
	testWarpAsm(t, newDsp[uint16](), newDspGo[uint16](), 1023)
	testWarpAsm(t, newDsp[uint16](), newDspGo[uint16](), 4095)
}
