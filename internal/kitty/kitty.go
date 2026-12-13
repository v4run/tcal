// Package kitty encodes RGBA frames as kitty graphics protocol commands and
// wraps them for direct output or tmux passthrough.
package kitty

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"errors"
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

var (
	zmu  sync.Mutex
	zbuf bytes.Buffer
	zw   *zlib.Writer
)

func compress(pix []byte) []byte {
	zmu.Lock()
	defer zmu.Unlock()
	zbuf.Reset()
	if zw == nil {
		zw, _ = zlib.NewWriterLevel(&zbuf, zlib.BestSpeed)
	} else {
		zw.Reset(&zbuf)
	}
	zw.Write(pix)
	zw.Close()
	return append([]byte(nil), zbuf.Bytes()...)
}

// Transmit appends the commands that upload and place a w*h RGBA image.
func Transmit(dst *bytes.Buffer, pix []byte, w, h int, p Placement) {
	z := compress(pix)
	enc := make([]byte, base64.StdEncoding.EncodedLen(len(z)))
	base64.StdEncoding.Encode(enc, z)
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
