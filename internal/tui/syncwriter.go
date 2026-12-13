package tui

import (
	"io"
	"os"
	"sync"
)

const (
	syncBegin = "\x1b[?2026h"
	syncEnd   = "\x1b[?2026l"
)

// syncFile embeds the *os.File so Fd, Read and Close pass through: Bubble
// Tea only treats its output as a terminal (size, restore) when it
// implements term.File.
type syncFile struct {
	*os.File
	out io.Writer  // destination of all writes; the File itself unless a test substitutes one
	mu  sync.Mutex // serialises Write with WriteGraphics
}

// GraphicsWriter takes complete, self-synchronised graphics frames
// (kitty.Frame output).
type GraphicsWriter interface{ WriteGraphics(p []byte) error }

// WriteGraphics writes p as-is, serialised with Write so a frame never
// interleaves with one of Bubble Tea's flushes.
func (s *syncFile) WriteGraphics(p []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.out.Write(p)
	return err
}

// NewSyncWriter wraps f so every Write and WriteString is bracketed by DEC
// mode 2026 (synchronized output). Bubble Tea's renderer flushes once per
// frame, so each frame is applied atomically by terminals that support the
// mode; others ignore it. Empty writes pass through untouched.
func NewSyncWriter(f *os.File) *syncFile { return &syncFile{File: f, out: f} }

func (s *syncFile) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return s.out.Write(p)
	}
	buf := make([]byte, 0, len(syncBegin)+len(p)+len(syncEnd))
	buf = append(buf, syncBegin...)
	buf = append(buf, p...)
	buf = append(buf, syncEnd...)
	s.mu.Lock()
	n, err := s.out.Write(buf)
	s.mu.Unlock()
	if err != nil {
		return max(n-len(syncBegin), 0), err
	}
	return len(p), nil
}

func (s *syncFile) WriteString(str string) (int, error) { return s.Write([]byte(str)) }
