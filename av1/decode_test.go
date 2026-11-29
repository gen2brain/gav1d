package av1

import (
	"bufio"
	"bytes"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"time"
	"unsafe"
)

func planeRows(pic *Picture, w io.Writer) {
	ssHor := b2i(pic.Layout != pixelLayoutI444)
	ssVer := b2i(pic.Layout == pixelLayoutI420)
	bpp := 1
	if pic.BitDepth > 8 {
		bpp = 2
	}

	for pl := range 3 {
		if pic.Data[pl] == nil {
			continue
		}
		pw, ph := pic.Width, pic.Height
		if pl != 0 {
			pw = (pw + ssHor) >> ssHor
			ph = (ph + ssVer) >> ssVer
		}
		for y := range ph {
			off := y * pic.Stride[pl]
			w.Write(pic.Data[pl][off : off+pw*bpp])
		}
	}
}

func decodeIVF(t *testing.T, path string, threads int) []byte {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 32 || string(data[:4]) != "DKIF" {
		t.Fatalf("%s: not an IVF file", path)
	}

	d := Decoder{Threads: threads}

	return decodeIVFWith(t, &d, path)
}

// decodeIVFWith decodes into a decoder the caller has already set up.
func decodeIVFWith(t *testing.T, d *Decoder, path string) []byte {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer

	for _, chunk := range ivfChunks(data) {
		pics, err := d.DecodeOBUs(chunk)
		if err != nil {
			t.Fatalf("%s: decode: %v", filepath.Base(path), err)
		}
		for _, pic := range pics {
			planeRows(pic, &out)
			pic.Release()
		}
	}

	return out.Bytes()
}

// poisonedScratch fills a task scratch with a byte no field would hold, so a
// decoder that reads any part of one before writing it cannot match dav1d.
func poisonedScratch[P pixel]() *scratch[P] {
	s := new(scratch[P])
	b := unsafe.Slice((*byte)(unsafe.Pointer(s)), unsafe.Sizeof(*s))
	for i := range b {
		b[i] = 0xa5
	}

	return s
}

// TestScratchReuse decodes with a scratch pool that is already full of dirty
// buffers, which is what every frame after the first gets once the pool is
// warm. The streams still have to match dav1d.
func TestScratchReuse(t *testing.T) {
	dir := "testdata/streams"

	f, err := os.Open(filepath.Join(dir, "md5.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) != 2 {
			continue
		}
		name, want := fields[0], fields[1]

		t.Run(name, func(t *testing.T) {
			d := Decoder{Threads: 1}
			for range 8 {
				d.tc.Put(poisonedScratch[uint8]())
				d.tc.Put(poisonedScratch[uint16]())
			}

			sum := md5.Sum(decodeIVFWith(t, &d, filepath.Join(dir, name)))
			if hex.EncodeToString(sum[:]) != want {
				t.Fatalf("md5 = %s, want %s", hex.EncodeToString(sum[:]), want)
			}
		})
	}
}

// TestDecodeStreams decodes intra-only streams encoded with all post-filters
// disabled, so reconstruction output equals dav1d's final output.
func TestDecodeStreams(t *testing.T) {
	dir := "testdata/streams"

	f, err := os.Open(filepath.Join(dir, "md5.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) != 2 {
			continue
		}
		name, want := fields[0], fields[1]

		t.Run(name, func(t *testing.T) {
			for _, threads := range []int{1, 0} {
				got := decodeIVF(t, filepath.Join(dir, name), threads)
				sum := md5.Sum(got)
				if hex.EncodeToString(sum[:]) != want {
					t.Fatalf("threads=%d: md5 = %s, want %s (%d bytes)",
						threads, hex.EncodeToString(sum[:]), want, len(got))
				}
			}
		})
		n++
	}

	if n == 0 {
		t.Fatal("no streams listed")
	}
}

func annexB(units [][]byte) []byte {
	var out []byte
	for _, u := range units {
		var fu []byte
		for p := 0; p < len(u); {
			h := u[p]
			hl := 1 + int(h>>2&1)
			size, n := uleb(u[p+hl:])
			if n < 0 {
				break
			}
			obu := append([]byte{h &^ 2}, u[p+1:p+hl]...)
			obu = append(obu, u[p+hl+n:p+hl+n+int(size)]...)
			fu = appendLeb(fu, uint64(len(obu)))
			fu = append(fu, obu...)
			p += hl + n + int(size)
		}
		tu := appendLeb(nil, uint64(len(fu)))
		tu = append(tu, fu...)
		out = appendLeb(out, uint64(len(tu)))
		out = append(out, tu...)
	}

	return out
}

func ivfTimes(data []byte) []time.Duration {
	if len(data) < 32 || string(data[:4]) != "DKIF" {
		return nil
	}
	rate, scale := int64(binary.LittleEndian.Uint32(data[16:])), int64(binary.LittleEndian.Uint32(data[20:]))
	var pts []time.Duration
	for p := 32; p+12 <= len(data); {
		n := int(binary.LittleEndian.Uint32(data[p:]))
		pts = append(pts, time.Duration(int64(binary.LittleEndian.Uint64(data[p+4:]))*scale)*time.Second/time.Duration(rate))
		p += 12 + n
	}

	return pts
}

func TestReader(t *testing.T) {
	paths, _ := filepath.Glob("testdata/streams/*.ivf")
	if testing.Short() {
		paths = paths[:min(len(paths), 6)]
	}
	for _, path := range paths {
		want := decodeIVF(t, path, 1)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		units := ivfChunks(data)
		timebase := bytes.Clone(data)
		binary.LittleEndian.PutUint32(timebase[16:], 1000)
		binary.LittleEndian.PutUint32(timebase[20:], 7)
		empty := append(bytes.Repeat([]byte{obuTd<<3 | 2, 0}, 12), bytes.Join(units, nil)...)
		for _, f := range []struct {
			name string
			data []byte
		}{{"ivf", data}, {"ivf-timebase", timebase}, {"section5", bytes.Join(units, nil)}, {"section5-empty", empty}, {"annexb", annexB(units)}} {
			pts := ivfTimes(f.data)
			for _, wrap := range []func(io.Reader) io.Reader{func(r io.Reader) io.Reader { return r }, iotest.OneByteReader, iotest.HalfReader} {
				for _, frames := range []int{1, 3} {
					r, err := NewReader(wrap(bytes.NewReader(f.data)))
					if err != nil {
						t.Fatalf("%s %s: %v", filepath.Base(path), f.name, err)
					}
					r.Decoder.FrameThreads = frames
					var got bytes.Buffer
					var prev *Picture
					n := 0
					for {
						pic, at, err := r.Next()
						if err == io.EOF {
							break
						}
						if err != nil {
							t.Fatalf("%s %s: %v", filepath.Base(path), f.name, err)
						}
						if prev != nil && prev.Data[0] != nil {
							t.Fatalf("%s %s: the previous picture was not released", filepath.Base(path), f.name)
						}
						if n == 0 && frames > 1 && len(units) > 4 && r.Decoder.sent < 3 {
							t.Fatalf("%s %s: %d units sent before the first picture with %d frame threads", filepath.Base(path), f.name, r.Decoder.sent, frames)
						}
						if pts != nil && pic.Seq < len(pts) && at != pts[pic.Seq] {
							t.Fatalf("%s %s: picture %d at %v, want %v", filepath.Base(path), f.name, n, at, pts[pic.Seq])
						}
						planeRows(pic, &got)
						prev = pic
						n++
					}
					if !bytes.Equal(got.Bytes(), want) {
						t.Fatalf("%s %s frames=%d: %d bytes of pictures, want %d", filepath.Base(path), f.name, frames, got.Len(), len(want))
					}
				}
			}
		}
	}
}

func TestReaderFraming(t *testing.T) {
	td := []byte{obuTd<<3 | 2, 0}
	ext := []byte{0x36, 0x08, 0x02, 0xab, 0xcd}
	open := func(format int, data []byte) *Reader {
		return &Reader{Decoder: &Decoder{}, br: bufio.NewReader(bytes.NewReader(data)), format: format, limit: maxUnit}
	}

	r := open(streamSection5, slices.Concat(td, ext, td))
	for i, want := range [][]byte{slices.Concat(td, ext), td} {
		u, err := r.section5Unit()
		if err != nil || !bytes.Equal(u, want) {
			t.Fatalf("section 5 unit %d: %x, %v, want %x", i, u, err, want)
		}
	}
	if _, err := r.section5Unit(); err != io.EOF {
		t.Fatalf("after the last section 5 unit: %v", err)
	}
	if _, err := open(streamSection5, slices.Concat(td, []byte{0x30, 0x01, 0xaa})).section5Unit(); err != errInvalid {
		t.Fatalf("a section 5 OBU without a size: %v", err)
	}

	fu := []byte{0x01, obuTd << 3, 0x05}
	fu = append(fu, ext...)
	fu = append(fu, 0x04, 0x34, 0x08, 0xab, 0xcd)
	tu := append([]byte{byte(len(fu))}, fu...)
	r = open(streamAnnexB, append([]byte{byte(len(tu))}, tu...))
	if u, err := r.annexBUnit(); err != nil || !bytes.Equal(u, slices.Concat(td, ext, ext)) {
		t.Fatalf("Annex B unit: %x, %v, want %x", u, err, slices.Concat(td, ext, ext))
	}
}

func TestReaderErrors(t *testing.T) {
	data, err := os.ReadFile("testdata/streams/cdef-q60.ivf")
	if err != nil {
		t.Fatal(err)
	}
	vp8 := bytes.Clone(data)
	copy(vp8[8:], "VP80")
	for _, b := range [][]byte{nil, []byte("not a stream"), vp8, {0x12}, {0x12, 0x05, 0x00}, {0x03, 0x02, 0x01, 0x30}} {
		if _, err := NewReader(bytes.NewReader(b)); err == nil {
			t.Fatalf("%q opened", b[:min(len(b), 12)])
		}
	}
	r, err := NewReader(bytes.NewReader(data[:len(data)-5]))
	if err != nil {
		t.Fatal(err)
	}
	var last error
	for range 1000 {
		if _, _, last = r.Next(); last != nil {
			break
		}
	}
	if last == nil || last == io.EOF {
		t.Fatalf("a truncated last frame gave %v", last)
	}
	tail := 32
	for p := 32; p+12 <= len(data); p += 12 + int(binary.LittleEndian.Uint32(data[p:])) {
		tail = p
	}
	r, err = NewReader(bytes.NewReader(data[:tail+6]))
	if err != nil {
		t.Fatal(err)
	}
	var end error
	for range 1000 {
		if _, _, end = r.Next(); end != nil {
			break
		}
	}
	if end != errInvalid {
		t.Fatalf("a truncated frame header gave %v", end)
	}
	units := ivfChunks(data)
	r, err = NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	r.limit = len(units[0]) / 2
	if _, _, err := r.Next(); err != errInvalid {
		t.Fatalf("an IVF unit past the limit gave %v", err)
	}
	r, err = NewReader(bytes.NewReader(bytes.Join(units, nil)))
	if err != nil {
		t.Fatal(err)
	}
	r.limit = len(units[0]) / 2
	if _, _, err := r.Next(); err != errInvalid {
		t.Fatalf("a unit past the limit gave %v", err)
	}
}

// TestFrameParallel checks that keeping frames in flight decodes to the same
// bytes as one frame at a time, at several tile and frame thread counts.
func TestFrameParallel(t *testing.T) {
	dir := "testdata/streams"

	names, err := filepath.Glob(filepath.Join(dir, "*.ivf"))
	if err != nil {
		t.Fatal(err)
	}
	if len(names) == 0 {
		t.Fatal("no streams found")
	}

	for _, path := range names {
		t.Run(filepath.Base(path), func(t *testing.T) {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			chunks := ivfChunks(data)
			want := streamMD5(t, chunks, 1, 1)

			for _, tiles := range []int{1, 0} {
				for _, frames := range []int{2, 4, 0} {
					got := streamMD5(t, chunks, tiles, frames)
					if got != want {
						t.Fatalf("tiles=%d frames=%d: md5 = %s, want %s",
							tiles, frames, got, want)
					}
				}
			}
		})
	}
}

func streamMD5(t *testing.T, chunks [][]byte, tiles, frames int) string {
	t.Helper()

	var out bytes.Buffer
	d := Decoder{Threads: tiles, FrameThreads: frames}
	n := 0
	emit := func(pic *Picture) {
		if pic.Seq != n {
			t.Errorf("tiles=%d frames=%d: picture %d has Seq %d", tiles, frames, n, pic.Seq)
		}
		n++
		planeRows(pic, &out)
	}
	if err := decodeStreaming(&d, chunks, emit); err != nil {
		t.Fatalf("tiles=%d frames=%d: %v", tiles, frames, err)
	}
	sum := md5.Sum(out.Bytes())

	return hex.EncodeToString(sum[:])
}

func ivfChunks(data []byte) [][]byte {
	var chunks [][]byte

	for p := 32; p+12 <= len(data); {
		n := int(binary.LittleEndian.Uint32(data[p:]))
		p += 12
		if n < 0 || p+n > len(data) {
			break
		}
		chunks = append(chunks, data[p:p+n])
		p += n
	}

	return chunks
}

// TestDecodeExternal decodes an arbitrary stream and compares against a live
// dav1d run. Set STREAM_PATH to use it.
func TestDecodeExternal(t *testing.T) {
	path := os.Getenv("STREAM_PATH")
	if path == "" {
		t.Skip("set STREAM_PATH")
	}

	got := decodeIVF(t, path, 0)
	want := dav1dYUV(t, path)

	if len(got) != len(want) {
		t.Fatalf("got %d bytes, want %d", len(got), len(want))
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("byte %d: got %d, want %d", i, got[i], want[i])
		}
	}
	t.Logf("%d bytes bit-exact", len(got))
}

// dav1dBin is DAV1D_BIN, or dav1d on PATH, or empty to skip.
var dav1dBin = func() string {
	name := os.Getenv("DAV1D_BIN")
	if name == "" {
		name = "dav1d"
	}
	bin, err := exec.LookPath(name)
	if err != nil {
		return ""
	}

	return bin
}()

func dav1dYUV(t *testing.T, path string) []byte {
	t.Helper()

	if dav1dBin == "" {
		t.Skip("dav1d not found (set DAV1D_BIN)")
	}
	tmp := filepath.Join(t.TempDir(), "ref.yuv")
	cmd := exec.Command(dav1dBin, "-i", path, "-o", tmp, "--muxer", "yuv")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("dav1d: %v\n%s", err, out)
	}
	data, err := os.ReadFile(tmp)
	if err != nil {
		t.Fatal(err)
	}

	return data
}

// FuzzDecodeOBUs feeds arbitrary bytes to the bitstream decoder. Nothing may
// panic, whatever the input; an error is a fine outcome. The seeds are real
// streams so the mutator starts from something that parses.
func FuzzDecodeOBUs(f *testing.F) {
	// Seed with the smallest streams. A 1080p seed costs seconds per execution
	// and the fuzzer barely explores; the small ones still carry a sequence
	// header, a frame header and real tile data.
	streams, _ := filepath.Glob(filepath.Join("testdata", "streams", "*.ivf"))
	sort.Slice(streams, func(i, j int) bool {
		a, _ := os.Stat(streams[i])
		b, _ := os.Stat(streams[j])

		return a.Size() < b.Size()
	})
	for i, p := range streams {
		if i == 12 {
			break
		}
		if b, err := os.ReadFile(p); err == nil {
			f.Add(b)
		}
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		var chunks [][]byte
		if len(data) >= 32 && string(data[:4]) == "DKIF" {
			chunks = ivfChunks(data)
		} else {
			chunks = obuChunks(data)
		}

		// A small limit keeps a mutated header from asking for a frame that
		// costs seconds to allocate and decode.
		d := Decoder{FrameSizeLimit: 1 << 16}
		for _, chunk := range chunks {
			pics, err := d.DecodeOBUs(chunk)
			if err != nil {
				return
			}
			for _, pic := range pics {
				if pic.Width < 0 || pic.Height < 0 {
					t.Fatalf("negative dimensions %dx%d", pic.Width, pic.Height)
				}
			}
		}
	})
}

func FuzzReader(f *testing.F) {
	streams, _ := filepath.Glob(filepath.Join("testdata", "streams", "*.ivf"))
	sort.Slice(streams, func(i, j int) bool {
		a, _ := os.Stat(streams[i])
		b, _ := os.Stat(streams[j])

		return a.Size() < b.Size()
	})
	for _, p := range streams[:min(4, len(streams))] {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		units := ivfChunks(b)
		f.Add(b)
		f.Add(bytes.Join(units, nil))
		f.Add(annexB(units))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		r, err := NewReader(bytes.NewReader(data))
		if err != nil {
			return
		}
		r.Decoder.FrameSizeLimit = 1 << 16
		r.Decoder.FrameThreads = 1
		for range 1000 {
			if _, _, err := r.Next(); err == io.EOF {
				return
			}
		}
	})
}

// TestMalformedStreams truncates and corrupts the bundled streams and requires
// the decoder to return rather than crash. It is the in-repo stand-in for an
// invalid-file corpus: deterministic, and it runs everywhere the tests do.
func TestMalformedStreams(t *testing.T) {
	streams, err := filepath.Glob(filepath.Join("testdata", "streams", "*.ivf"))
	if err != nil || len(streams) == 0 {
		t.Skip("no bundled streams")
	}
	sort.Strings(streams)
	if len(streams) > 6 {
		streams = streams[:6]
	}

	for _, p := range streams {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.Base(p)

		// Every prefix boundary the container cares about, plus a spread of
		// arbitrary ones.
		for _, frac := range []int{1, 2, 3, 5, 7, 11, 16, 32, 48, 63} {
			n := len(data) * frac / 64
			if msg := decodeSurvives(data[:n]); msg != "" {
				t.Errorf("%s truncated to %d/%d: %s", name, n, len(data), msg)
			}
		}

		// Corruption inside the payload, at a spread of offsets and bit
		// positions, so header fields and coefficient data both get hit.
		for _, off := range []int{33, 97, 401, 1013, 4099} {
			if off >= len(data) {
				continue
			}
			for _, bit := range []uint{0, 3, 7} {
				bad := make([]byte, len(data))
				copy(bad, data)
				bad[off] ^= 1 << bit
				if msg := decodeSurvives(bad); msg != "" {
					t.Errorf("%s bit %d of byte %d flipped: %s", name, bit, off, msg)
				}
			}
		}
	}
}

// decodeSurvives reports a panic as a message, and treats any error as fine.
func decodeSurvives(data []byte) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			msg = "panic: " + firstLine(r)
		}
	}()

	d := Decoder{FrameSizeLimit: 1 << 20}
	for _, chunk := range ivfChunks(data) {
		if _, err := d.DecodeOBUs(chunk); err != nil {
			return ""
		}
	}

	return ""
}

// conformanceDirs returns the corpora named by CONFORMANCE_DIR, a colon
// separated list shared with the avif package and the sibling codecs. Each
// test picks the entries it recognises; the rest contribute nothing.
func conformanceDirs(t *testing.T) []string {
	t.Helper()

	env := os.Getenv("CONFORMANCE_DIR")
	if env == "" {
		t.Skip("set CONFORMANCE_DIR")
	}

	return strings.Split(env, ":")
}

// argonRoots picks out the entries holding an Argon Streams tree: a directory
// of profileN_* suites, each with a streams subdirectory.
func argonRoots(dirs []string) []string {
	var out []string
	for _, d := range dirs {
		if m, _ := filepath.Glob(filepath.Join(d, "profile*", "streams")); len(m) > 0 {
			out = append(out, d)
		}
	}

	return out
}

// TestConformance decodes the dav1d conformance suite and reports how many
// streams are bit-exact. Set CONFORMANCE_DIR to run it.
func TestConformance(t *testing.T) {
	dirs := conformanceDirs(t)
	if dav1dBin == "" {
		t.Skip("dav1d not found (set DAV1D_BIN)")
	}

	argon := map[string]bool{}
	for _, d := range argonRoots(dirs) {
		argon[d] = true
	}

	var streams []string
	for _, dir := range dirs {
		if argon[dir] {
			// TestArgon covers these, against their own references.
			continue
		}
		filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
			if err == nil && !fi.IsDir() &&
				(strings.HasSuffix(p, ".ivf") || strings.HasSuffix(p, ".obu")) {
				streams = append(streams, p)
			}

			return nil
		})
	}
	if len(streams) == 0 {
		t.Skip("no AV1 streams in CONFORMANCE_DIR")
	}
	sort.Strings(streams)

	var exact, mismatch int
	fails := map[string]int{}

	for _, p := range streams {
		name := filepath.Base(p)
		res := conformanceOne(p, false)
		switch res {
		case "":
			exact++
		default:
			mismatch++
			key := res
			if i := strings.IndexByte(key, '\n'); i >= 0 {
				key = key[:i]
			}
			if len(key) > 90 {
				key = key[:90]
			}
			fails[key]++
			if os.Getenv("CONFORMANCE_VERBOSE") != "" || fails[key] <= 2 {
				t.Logf("%s: %s", name, key)
			}
		}
	}

	t.Logf("%d/%d bit-exact, %d mismatched", exact, len(streams), mismatch)
	keys := make([]string, 0, len(fails))
	for k := range fails {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return fails[keys[i]] > fails[keys[j]] })
	for _, k := range keys {
		t.Logf("%4d  %s", fails[k], k)
	}
}

// TestSkipFilmGrain decodes the corpus's film grain streams with grain
// synthesis off and on, against dav1d's --filmgrain 0 and 1.
func TestSkipFilmGrain(t *testing.T) {
	dirs := conformanceDirs(t)
	if dav1dBin == "" {
		t.Skip("dav1d not found (set DAV1D_BIN)")
	}

	var streams []string
	for _, dir := range dirs {
		filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
			name := strings.ToLower(filepath.Base(p))
			if err == nil && !fi.IsDir() && strings.Contains(name, "grain") &&
				(strings.HasSuffix(name, ".ivf") || strings.HasSuffix(name, ".obu")) {
				streams = append(streams, p)
			}

			return nil
		})
	}
	if len(streams) == 0 {
		t.Skip("no film grain streams in CONFORMANCE_DIR")
	}

	for _, p := range streams {
		for _, skip := range []bool{true, false} {
			if res := conformanceOne(p, skip); res != "" {
				t.Errorf("%s skip=%v: %s", filepath.Base(p), skip, res)
			}
		}
	}
	t.Logf("%d streams", len(streams))
}

// TestArgon decodes the Argon Streams conformance suite against its own md5
// references. Directories without md5_ref hold deliberately corrupt streams,
// where the requirement is only that the decoder returns rather than crashing.
// The large_scale_tile suites are skipped: their references come from libaom's
// lightfield_tile_list_decoder, a tile-list mode no ordinary AV1 decoder
// implements -- dav1d does not match them either.
// Set CONFORMANCE_DIR to run it; one suite alone is -run TestArgon/profile0_core.
func TestArgon(t *testing.T) {
	roots := argonRoots(conformanceDirs(t))
	if len(roots) == 0 {
		t.Skip("no Argon Streams tree in CONFORMANCE_DIR")
	}

	var suites []string
	for _, root := range roots {
		m, _ := filepath.Glob(filepath.Join(root, "profile*"))
		suites = append(suites, m...)
	}
	sort.Strings(suites)

	var totExact, totMiss, totRej int
	for _, suite := range suites {
		streams, _ := filepath.Glob(filepath.Join(suite, "streams", "*.obu"))
		if len(streams) == 0 {
			continue
		}
		sort.Strings(streams)

		t.Run(filepath.Base(suite), func(t *testing.T) {
			if strings.Contains(filepath.Base(suite), "large_scale_tile") {
				t.Skip("needs libaom's lightfield tile list decoder")
			}

			var exact, mismatch, rejected int
			fails := map[string]int{}
			for _, p := range streams {
				name := strings.TrimSuffix(filepath.Base(p), ".obu")
				ref := ""
				if b, err := os.ReadFile(filepath.Join(suite, "md5_ref", name+".md5")); err == nil {
					ref = strings.Fields(string(b))[0]
				}
				res := argonOne(p, ref)
				switch {
				case res == "":
					exact++
				case ref == "" && !strings.HasPrefix(res, "panic"):
					// No reference: a corrupt stream may be rejected, so long
					// as the decoder returns rather than crashing.
					rejected++
				default:
					mismatch++
					key := res
					if i := strings.IndexByte(key, '\n'); i >= 0 {
						key = key[:i]
					}
					if len(key) > 80 {
						key = key[:80]
					}
					fails[key]++
					if os.Getenv("CONFORMANCE_VERBOSE") != "" || fails[key] <= 2 {
						t.Logf("%s: %s", name, key)
					}
				}
			}
			totExact, totMiss, totRej = totExact+exact, totMiss+mismatch, totRej+rejected

			if rejected == 0 {
				t.Logf("%4d/%4d bit-exact, %4d mismatch", exact, len(streams), mismatch)
			} else {
				t.Logf("%4d/%4d decoded, %4d rejected, %4d bad",
					exact, len(streams), rejected, mismatch)
			}
			keys := make([]string, 0, len(fails))
			for k := range fails {
				keys = append(keys, k)
			}
			sort.Slice(keys, func(i, j int) bool { return fails[keys[i]] > fails[keys[j]] })
			for _, k := range keys {
				t.Logf("    %4d  %s", fails[k], k)
			}
		})
	}
	t.Logf("TOTAL %d bit-exact or decoded, %d mismatch, %d rejected without reference",
		totExact, totMiss, totRej)
}

func argonOne(path, ref string) (res string) {
	defer func() {
		if r := recover(); r != nil {
			res = "panic: " + firstLine(r)
		}
	}()

	data, err := os.ReadFile(path)
	if err != nil {
		return "read: " + err.Error()
	}
	chunks := obuChunks(data)
	if chunks == nil {
		return "unknown container"
	}

	// Hash as the frames arrive: a stress stream's raw output is gigabytes.
	h := md5.New()
	var d Decoder
	for _, chunk := range chunks {
		pics, err := d.DecodeOBUs(chunk)
		if err != nil {
			return "decode: " + err.Error()
		}
		for _, pic := range pics {
			planeRows(pic, h)
		}
	}
	if ref == "" {
		return ""
	}
	if hex.EncodeToString(h.Sum(nil)) != ref {
		return "md5 mismatch"
	}

	return ""
}

func uleb(data []byte) (v uint64, n int) {
	for n < len(data) && n < 8 {
		b := data[n]
		v |= uint64(b&0x7f) << (7 * n)
		n++
		if b&0x80 == 0 {
			return v, n
		}
	}

	return 0, -1
}

// obuChunks splits a section 5 or Annex-B bitstream into runs to hand to DecodeOBUs.
func obuChunks(data []byte) [][]byte {
	var chunks [][]byte

	if tu := section5Chunks(data); tu != nil {
		return tu
	}

	for len(data) > 0 {
		tuSize, n := uleb(data)
		if n < 0 || uint64(len(data)-n) < tuSize {
			return nil
		}
		tu := data[n : n+int(tuSize)]
		data = data[n+int(tuSize):]

		for len(tu) > 0 {
			fuSize, n := uleb(tu)
			if n < 0 || uint64(len(tu)-n) < fuSize {
				return nil
			}
			fu := tu[n : n+int(fuSize)]
			tu = tu[n+int(fuSize):]

			for len(fu) > 0 {
				obuSize, n := uleb(fu)
				if n < 0 || uint64(len(fu)-n) < obuSize {
					return nil
				}
				chunks = append(chunks, fu[n:n+int(obuSize)])
				fu = fu[n+int(obuSize):]
			}
		}
	}

	return chunks
}

func section5Chunks(data []byte) [][]byte {
	var chunks [][]byte
	start := 0

	for p := 0; p < len(data); {
		if data[p]&0x80 != 0 {
			return nil
		}
		typ := data[p] >> 3 & 0xf
		hasExtension := data[p]>>2&1 != 0
		hasSize := data[p]>>1&1 != 0
		if !hasSize {
			return nil
		}
		hdr := p + 1
		if hasExtension {
			hdr++
		}
		if hdr > len(data) {
			return nil
		}
		size, n := uleb(data[hdr:])
		if n < 0 || uint64(len(data)-hdr-n) < size {
			return nil
		}
		if typ == obuTd && p > start {
			chunks = append(chunks, data[start:p])
			start = p
		}
		p = hdr + n + int(size)
	}

	if start < len(data) {
		chunks = append(chunks, data[start:])
	}

	return chunks
}

// decodeStreaming feeds the decoder the way a player would, keeping several
// temporal units in flight instead of draining each one.
func decodeStreaming(d *Decoder, chunks [][]byte, emit func(*Picture)) error {
	depth := max(d.FrameThreads, 1)

	var buf []byte
	for i, chunk := range chunks {
		buf = append(buf[:0], chunk...)
		err := d.Send(buf)
		for j := range buf {
			buf[j] = 0xa5
		}
		if err != nil {
			return err
		}
		if i < depth {
			continue
		}
		pic, err := d.Receive()
		if err != nil {
			return err
		}
		if pic != nil {
			emit(pic)
		}
	}

	for {
		pic, err := d.Receive()
		if err != nil {
			return err
		}
		if pic == nil {
			return nil
		}
		emit(pic)
	}
}

func conformanceOne(path string, skipGrain bool) (res string) {
	defer func() {
		if r := recover(); r != nil {
			res = "panic: " + firstLine(r)
		}
	}()

	data, err := os.ReadFile(path)
	if err != nil {
		return "read: " + err.Error()
	}

	var chunks [][]byte
	if len(data) >= 32 && string(data[:4]) == "DKIF" {
		chunks = ivfChunks(data)
	} else if chunks = obuChunks(data); chunks == nil {
		return "unknown container"
	}

	var out bytes.Buffer
	d := Decoder{SkipFilmGrain: skipGrain}
	if n, _ := strconv.Atoi(os.Getenv("FRAME_THREADS")); n != 0 {
		d.FrameThreads = n
		emit := func(pic *Picture) {
			planeRows(pic, &out)
			pic.Release()
		}
		if err := decodeStreaming(&d, chunks, emit); err != nil {
			return "decode: " + err.Error()
		}
	} else {
		for _, chunk := range chunks {
			pics, err := d.DecodeOBUs(chunk)
			if err != nil {
				return "decode: " + err.Error()
			}
			for _, pic := range pics {
				planeRows(pic, &out)
				pic.Release()
			}
		}
	}

	grain := "1"
	if skipGrain {
		grain = "0"
	}
	cmd := exec.Command(dav1dBin, "-i", path, "-o", "-", "--muxer", "md5", "--filmgrain", grain)
	ref, err := cmd.Output()
	if err != nil {
		return "dav1d: " + err.Error()
	}
	sum := md5.Sum(out.Bytes())
	if !strings.Contains(string(ref), hex.EncodeToString(sum[:])) {
		return "md5 mismatch"
	}

	return ""
}

// BenchmarkDecode decodes a stream at a range of thread counts. Set STREAM_PATH.
func BenchmarkDecode(b *testing.B) {
	path := os.Getenv("STREAM_PATH")
	if path == "" {
		b.Skip("set STREAM_PATH")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		b.Fatal(err)
	}

	chunks := ivfChunks(data)

	counts := []int{1, 2, 4, 8, 0}

	for _, n := range counts {
		b.Run("tiles="+countName(n), func(b *testing.B) {
			var pixels int64
			for b.Loop() {
				d := Decoder{Threads: n, FrameThreads: 1}
				for _, chunk := range chunks {
					pics, err := d.DecodeOBUs(chunk)
					if err != nil {
						b.Fatal(err)
					}
					for _, pic := range pics {
						pixels += int64(pic.Width * pic.Height)
						pic.Release()
					}
				}
			}
			b.ReportMetric(float64(pixels)/b.Elapsed().Seconds()/1e6, "Mpixel/s")
		})
	}

	stream := func(b *testing.B, tiles, frames int) {
		var pixels int64
		emit := func(pic *Picture) {
			pixels += int64(pic.Width * pic.Height)
			pic.Release()
		}
		for b.Loop() {
			d := Decoder{Threads: tiles, FrameThreads: frames}
			if err := decodeStreaming(&d, chunks, emit); err != nil {
				b.Fatal(err)
			}
		}
		b.ReportMetric(float64(pixels)/b.Elapsed().Seconds()/1e6, "Mpixel/s")
	}

	for _, n := range counts {
		b.Run("frames="+countName(n), func(b *testing.B) { stream(b, 1, n) })
	}

	for _, n := range counts {
		b.Run("both="+countName(n), func(b *testing.B) { stream(b, n, n) })
	}
}

func countName(n int) string {
	if n == 0 {
		return "max"
	}

	return strconv.Itoa(n)
}

func firstLine(v any) string {
	s := strings.TrimSpace(strings.SplitN(fmt.Sprint(v), "\n", 2)[0])
	if len(s) > 90 {
		s = s[:90]
	}

	return s
}

// TestFrameSizeLimit checks the guard that keeps a corrupt header from asking
// for an unbounded allocation.
func TestFrameSizeLimit(t *testing.T) {
	huge := &frameHeader{width: [2]int{100000, 100000}, height: 100000}
	hd := &frameHeader{width: [2]int{1920, 1920}, height: 1080}

	for _, c := range []struct {
		name  string
		limit int
		hdr   *frameHeader
		want  error
	}{
		{"default rejects huge", 0, huge, ErrFrameTooLarge},
		{"default allows 1080p", 0, hd, nil},
		{"negative is unlimited", -1, huge, nil},
		{"explicit limit", 1000, &frameHeader{width: [2]int{100, 100}, height: 11}, ErrFrameTooLarge},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := Decoder{FrameSizeLimit: c.limit}
			d.frameHdr = c.hdr
			if err := d.checkFrameSize(); !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
		})
	}
}
