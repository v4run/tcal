// Package kitty encodes RGBA frames as kitty graphics protocol commands and
// wraps them for direct output or tmux passthrough.
package kitty

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"slices"
	"strconv"
	"sync"
)

const (
	// ImageID is the single image id tcal uses.
	ImageID = 42
	// MaxPassthrough caps one tmux passthrough sequence.
	MaxPassthrough = 1 << 20

	chunkSize = 4096
)

// ErrTooLarge reports a frame that cannot be sent through tmux.
var ErrTooLarge = errors.New("kitty: frame exceeds the tmux passthrough limit")

// Placement describes how the image is shown. Virtual selects a Unicode
// placeholder placement (U=1, for tmux); otherwise the image sits behind text
// (z=-1) without moving the cursor (C=1).
type Placement struct {
	Cols, Rows int
	Virtual    bool
}

// segment is how many bytes of a frame each goroutine deflates.
const segment = 1 << 20

// deflater deflates one segment of a frame.
type deflater struct {
	buf bytes.Buffer
	w   *flate.Writer
}

// run deflates p into d.buf, ending the stream if last, otherwise with a
// sync flush so the next segment's stream can follow it.
func (d *deflater) run(p []byte, last bool) {
	d.buf.Reset()
	if d.w == nil {
		d.w, _ = flate.NewWriter(&d.buf, flate.BestSpeed)
	} else {
		d.w.Reset(&d.buf)
	}
	d.w.Write(p)
	if last {
		d.w.Close()
	} else {
		d.w.Flush()
	}
}

var (
	zmu  sync.Mutex // guards the reused buffers below
	zbuf bytes.Buffer
	defl []*deflater
	b64  []byte
)

// compress returns pix as a zlib stream at BestSpeed, in zbuf. A frame
// larger than a segment is deflated a segment per goroutine and the
// streams joined: each ends on a byte boundary with a sync flush, and none
// refers back past its own start, so together they are one valid deflate
// stream. A frame of one segment gives the same bytes as compress/zlib.
func compress(pix []byte) []byte {
	n := max((len(pix)+segment-1)/segment, 1)
	for len(defl) < n {
		defl = append(defl, &deflater{})
	}
	var wg sync.WaitGroup
	for i := 1; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defl[i].run(pix[i*segment:min((i+1)*segment, len(pix))], i == n-1)
		}()
	}
	defl[0].run(pix[:min(segment, len(pix))], n == 1)
	sum := adler32(pix)
	wg.Wait()

	zbuf.Reset()
	zbuf.Write([]byte{0x78, 0x01}) // deflate, 32K window, fastest
	for _, d := range defl[:n] {
		zbuf.Write(d.buf.Bytes())
	}
	zbuf.Write(binary.BigEndian.AppendUint32(nil, sum))
	return zbuf.Bytes()
}

// adler32 is hash/adler32's checksum, with runs of zero bytes added a word
// at a time: a zero leaves a as it is and adds a to b.
func adler32(p []byte) uint32 {
	const (
		mod = 65521
		// nmax is the most bytes before b can overflow, as in hash/adler32.
		nmax = 5552
	)
	a, b := uint32(1), uint32(0)
	for len(p) > 0 {
		q := p[:min(len(p), nmax&^7)]
		p = p[len(q):]
		for len(q) >= 8 {
			if binary.LittleEndian.Uint64(q) == 0 {
				b += 8 * a
			} else {
				for _, x := range q[:8] {
					a += uint32(x)
					b += a
				}
			}
			q = q[8:]
		}
		for _, x := range q {
			a += uint32(x)
			b += a
		}
		a %= mod
		b %= mod
	}
	return b<<16 | a
}

// Transmit appends the commands that upload and place a w*h RGBA image.
func Transmit(dst *bytes.Buffer, pix []byte, w, h int, p Placement) {
	zmu.Lock()
	defer zmu.Unlock()
	z := compress(pix)
	b64 = slices.Grow(b64[:0], base64.StdEncoding.EncodedLen(len(z)))[:base64.StdEncoding.EncodedLen(len(z))]
	base64.StdEncoding.Encode(b64, z)
	enc := b64
	for first := true; ; first = false {
		n := min(len(enc), chunkSize)
		chunk := enc[:n]
		enc = enc[n:]
		more := "0"
		if len(enc) > 0 {
			more = "1"
		}
		dst.WriteString("\x1b_G")
		if first {
			dst.WriteString("a=T,f=32,o=z,s=" + strconv.Itoa(w) + ",v=" + strconv.Itoa(h) +
				",i=" + strconv.Itoa(ImageID) + ",p=1,q=2,c=" + strconv.Itoa(p.Cols) +
				",r=" + strconv.Itoa(p.Rows))
			if p.Virtual {
				dst.WriteString(",U=1")
			} else {
				dst.WriteString(",z=-1,C=1")
			}
			dst.WriteString(",")
		}
		dst.WriteString("m=" + more + ";")
		dst.Write(chunk)
		dst.WriteString("\x1b\\")
		if len(enc) == 0 {
			return
		}
	}
}

// Delete appends the command that removes the image.
func Delete(dst *bytes.Buffer) {
	dst.WriteString("\x1b_Ga=d,d=I,i=" + strconv.Itoa(ImageID) + ",q=2\x1b\\")
}

// Frame wraps cmds in synchronized-update markers. Directly, the cursor is
// saved and homed around the commands; for tmux the whole thing is a single
// passthrough with every ESC doubled.
func Frame(cmds []byte, tmux bool) ([]byte, error) {
	if !tmux {
		out := make([]byte, 0, len(cmds)+32)
		out = append(out, "\x1b[?2026h\x1b7\x1b[H"...)
		out = append(out, cmds...)
		out = append(out, "\x1b8\x1b[?2026l"...)
		return out, nil
	}
	inner := append(append([]byte("\x1b[?2026h"), cmds...), "\x1b[?2026l"...)
	out := make([]byte, 0, len(inner)+len(inner)/4+16)
	out = append(out, "\x1bPtmux;"...)
	for _, c := range inner {
		if c == 0x1b {
			out = append(out, c)
		}
		out = append(out, c)
	}
	out = append(out, "\x1b\\"...)
	if len(out) > MaxPassthrough {
		return nil, ErrTooLarge
	}
	return out, nil
}
