package av1

import (
	"bufio"
	"encoding/binary"
	"io"
	"time"
)

const (
	streamIVF = iota + 1
	streamSection5
	streamAnnexB
)

const maxUnit = 1 << 26

// Reader decodes an IVF, low overhead (section 5) or Annex B stream read from an io.Reader.
type Reader struct {
	// Decoder decodes the temporal units; set its options before the first Next.
	Decoder *Decoder

	br     *bufio.Reader
	format int
	rate   int64
	scale  int64
	unit   []byte
	cur    []byte
	obu    []byte
	times  []time.Duration
	base   int
	queued int
	shown  *Picture
	eof    bool
	limit  int
}

// NewReader detects the format of r and returns a Reader for it.
func NewReader(r io.Reader) (*Reader, error) {
	m := &Reader{Decoder: &Decoder{}, br: bufio.NewReaderSize(r, 1<<16), limit: maxUnit}

	head, _ := m.br.Peek(32)

	switch {
	case len(head) >= 32 && string(head[:4]) == "DKIF":
		if string(head[8:12]) != "AV01" {
			return nil, errInvalid
		}
		m.format = streamIVF
		m.rate, m.scale = int64(binary.LittleEndian.Uint32(head[16:])), int64(binary.LittleEndian.Uint32(head[20:]))
		if m.rate == 0 || m.scale == 0 {
			m.rate, m.scale = 30, 1
		}
		if _, err := m.br.Discard(max(32, int(binary.LittleEndian.Uint16(head[6:])))); err != nil {
			return nil, errInvalid
		}
	case len(head) >= 2 && head[0] == obuTd<<3|2 && head[1] == 0:
		m.format = streamSection5
	case annexBStart(head):
		m.format = streamAnnexB
	default:
		return nil, errInvalid
	}

	return m, nil
}

func lebBytes(b []byte) (uint64, int) {
	var v uint64
	for n := 0; n < len(b) && n < 8; n++ {
		v |= uint64(b[n]&0x7f) << (7 * n)
		if b[n]&0x80 == 0 {
			return v, n + 1
		}
	}

	return 0, -1
}

func appendLeb(b []byte, v uint64) []byte {
	for v >= 0x80 {
		b = append(b, byte(v)|0x80)
		v >>= 7
	}

	return append(b, byte(v))
}

func annexBStart(b []byte) bool {
	tu, n := lebBytes(b)
	if n < 0 || tu == 0 {
		return false
	}
	b = b[n:]
	fu, n := lebBytes(b)
	if n < 0 || fu == 0 || fu > tu {
		return false
	}
	b = b[n:]
	obu, n := lebBytes(b)
	if n < 0 || obu == 0 || obu > fu || n >= len(b) {
		return false
	}

	return b[n]&0x80 == 0 && b[n]>>3&0xf == obuTd
}

func (m *Reader) readLeb() (uint64, error) {
	var v uint64
	for n := range 8 {
		b, err := m.br.ReadByte()
		if err != nil {
			if n > 0 && err == io.EOF {
				return 0, errInvalid
			}
			return 0, err
		}
		v |= uint64(b&0x7f) << (7 * n)
		if b&0x80 == 0 {
			return v, nil
		}
	}

	return 0, errInvalid
}

func (m *Reader) read(dst []byte, n uint64) ([]byte, error) {
	if n > uint64(m.limit) {
		return dst, errInvalid
	}
	l := len(dst)
	if cap(dst)-l < int(n) {
		d := make([]byte, l, l+int(n))
		copy(d, dst)
		dst = d
	}
	dst = dst[:l+int(n)]
	if _, err := io.ReadFull(m.br, dst[l:]); err != nil {
		return dst[:l], errInvalid
	}

	return dst, nil
}

func (m *Reader) nextUnit() ([]byte, time.Duration, error) {
	switch m.format {
	case streamIVF:
		return m.ivfUnit()
	case streamSection5:
		u, err := m.section5Unit()
		return u, 0, err
	}
	u, err := m.annexBUnit()

	return u, 0, err
}

func (m *Reader) ivfUnit() ([]byte, time.Duration, error) {
	var h [12]byte
	if _, err := io.ReadFull(m.br, h[:]); err != nil {
		if err == io.ErrUnexpectedEOF {
			return nil, 0, errInvalid
		}
		return nil, 0, err
	}
	pts := int64(binary.LittleEndian.Uint64(h[4:]))
	u, err := m.read(m.unit[:0], uint64(binary.LittleEndian.Uint32(h[:])))
	m.unit = u
	if err != nil {
		return nil, 0, err
	}
	t := pts * m.scale

	return m.unit, time.Duration(t/m.rate)*time.Second + time.Duration(t%m.rate)*time.Second/time.Duration(m.rate), nil
}

func (m *Reader) readOBU() (byte, error) {
	h, err := m.br.ReadByte()
	if err != nil {
		return 0, err
	}
	m.obu = append(m.obu[:0], h)
	if h&0x80 != 0 || h&2 == 0 {
		return 0, errInvalid
	}
	if h&4 != 0 {
		e, err := m.br.ReadByte()
		if err != nil {
			return 0, errInvalid
		}
		m.obu = append(m.obu, e)
	}
	n, err := m.readLeb()
	if err == io.EOF {
		err = errInvalid
	}
	if err != nil {
		return 0, err
	}
	m.obu = appendLeb(m.obu, n)
	if m.obu, err = m.read(m.obu, n); err != nil {
		return 0, err
	}

	return h >> 3 & 0xf, nil
}

func (m *Reader) section5Unit() ([]byte, error) {
	for {
		typ, err := m.readOBU()
		if err == io.EOF {
			if len(m.cur) == 0 {
				return nil, io.EOF
			}
			m.unit, m.cur = m.cur, m.unit[:0]
			return m.unit, nil
		}
		if err != nil {
			return nil, err
		}
		if typ == obuTd && len(m.cur) > 0 {
			m.unit, m.cur = m.cur, append(m.unit[:0], m.obu...)
			return m.unit, nil
		}
		if len(m.cur)+len(m.obu) > m.limit {
			m.cur = m.cur[:0]
			return nil, errInvalid
		}
		m.cur = append(m.cur, m.obu...)
	}
}

func (m *Reader) annexBUnit() ([]byte, error) {
	size, err := m.readLeb()
	if err != nil {
		return nil, err
	}
	if m.cur, err = m.read(m.cur[:0], size); err != nil {
		return nil, err
	}
	u := m.unit[:0]
	for tu := m.cur; len(tu) > 0; {
		fs, n := lebBytes(tu)
		if n < 0 || uint64(len(tu)-n) < fs {
			return nil, errInvalid
		}
		fu := tu[n : n+int(fs)]
		tu = tu[n+int(fs):]
		for len(fu) > 0 {
			size, n := lebBytes(fu)
			if n < 0 || size == 0 || uint64(len(fu)-n) < size {
				return nil, errInvalid
			}
			obu := fu[n : n+int(size)]
			fu = fu[n+int(size):]
			h := obu[0]
			hl := 1 + int(h>>2&1)
			if h&0x80 != 0 || len(obu) < hl {
				return nil, errInvalid
			}
			payload := obu[hl:]
			if h&2 != 0 {
				ps, n := lebBytes(payload)
				if n < 0 || uint64(len(payload)-n) < ps {
					return nil, errInvalid
				}
				payload = payload[n : n+int(ps)]
			}
			u = append(u, h|2)
			u = append(u, obu[1:hl]...)
			u = appendLeb(u, uint64(len(payload)))
			u = append(u, payload...)
		}
	}
	m.unit = u

	return u, nil
}

func (m *Reader) rawTime(seq int) time.Duration {
	h := m.Decoder.seqHdr
	if h == nil || h.timingInfoPresent == 0 || h.equalPictureInterval == 0 || h.timeScale == 0 {
		return 0
	}
	t := int64(seq) * int64(h.numUnitsInTick) * int64(h.numTicksPerPicture)
	r := int64(h.timeScale)

	return time.Duration(t/r)*time.Second + time.Duration(t%r)*time.Second/time.Duration(r)
}

// Next returns the next picture in output order and its time; it releases the previous picture.
func (m *Reader) Next() (*Picture, time.Duration, error) {
	if m.shown != nil {
		m.shown.Release()
		m.shown = nil
	}
	depth := m.Decoder.FrameThreads
	if depth <= 0 {
		depth = 8
	}
	for {
		for !m.eof && m.queued <= depth {
			u, at, err := m.nextUnit()
			if err == io.EOF {
				m.eof = true
				break
			}
			if err != nil {
				m.eof = true
				return nil, 0, err
			}
			m.times = append(m.times, at)
			m.queued++
			if err := m.Decoder.Send(u); err != nil {
				return nil, 0, err
			}
		}
		p, err := m.Decoder.Receive()
		if p == nil {
			if err != nil {
				m.queued--
				return nil, 0, err
			}
			if !m.eof {
				m.queued = 0
				continue
			}
			return nil, 0, io.EOF
		}
		m.queued--
		var at time.Duration
		if i := p.Seq - m.base; i >= 0 && i < len(m.times) {
			at = m.times[i]
			m.times, m.base = m.times[i:], p.Seq
		}
		if m.format != streamIVF {
			at = m.rawTime(p.Seq)
		}
		m.shown = p

		return p, at, nil
	}
}
