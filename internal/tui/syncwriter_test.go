package tui

import (
	"bytes"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/charmbracelet/x/term"
)

var _ term.File = (*syncFile)(nil)
var _ GraphicsWriter = (*syncFile)(nil)

func syncPipe(t *testing.T) (*syncFile, *os.File) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close(); w.Close() })
	return NewSyncWriter(w), r
}

func readN(t *testing.T, r *os.File, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSyncWriter_BracketsEachFlush(t *testing.T) {
	w, r := syncPipe(t)
	n, err := w.Write([]byte("frame"))
	if err != nil || n != 5 {
		t.Fatalf("Write = %d, %v; want 5, nil", n, err)
	}
	want := "\x1b[?2026hframe\x1b[?2026l"
	if got := readN(t, r, len(want)); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	w.Write([]byte("a"))
	w.Write([]byte("b"))
	want = "\x1b[?2026ha\x1b[?2026l\x1b[?2026hb\x1b[?2026l"
	if got := readN(t, r, len(want)); got != want {
		t.Errorf("two writes: got %q, want %q", got, want)
	}
	if n, err := w.Write(nil); n != 0 || err != nil {
		t.Errorf("empty write: %d, %v", n, err)
	}
}

func TestSyncWriter_WriteStringBrackets(t *testing.T) {
	w, r := syncPipe(t)
	n, err := io.WriteString(w, "hi")
	if err != nil || n != 2 {
		t.Fatalf("WriteString = %d, %v; want 2, nil", n, err)
	}
	want := "\x1b[?2026hhi\x1b[?2026l"
	if got := readN(t, r, len(want)); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestSyncWriter_KeepsFd(t *testing.T) {
	w, _ := syncPipe(t)
	if w.Fd() != w.File.Fd() {
		t.Errorf("Fd = %d, want %d", w.Fd(), w.File.Fd())
	}
}

func TestSyncWriter_GraphicsWrittenRaw(t *testing.T) {
	w, r := syncPipe(t)
	if err := w.WriteGraphics([]byte("G")); err != nil {
		t.Fatal(err)
	}
	if got := readN(t, r, 1); got != "G" {
		t.Errorf("got %q, want %q", got, "G")
	}
}

// chunkWriter splits every Write into small pieces and yields between them,
// like a terminal fd whose writes are partial; without the syncFile mutex,
// concurrent writers interleave.
type chunkWriter struct{ w io.Writer }

func (c chunkWriter) Write(p []byte) (int, error) {
	for off := 0; off < len(p); off += 4096 {
		end := min(off+4096, len(p))
		if _, err := c.w.Write(p[off:end]); err != nil {
			return off, err
		}
		runtime.Gosched()
	}
	return len(p), nil
}

func TestSyncWriter_NoInterleave(t *testing.T) {
	var sink bytes.Buffer
	w := NewSyncWriter(os.Stdout)
	w.out = chunkWriter{&sink}
	const iters = 40
	const body = 256 << 10
	gfx := []byte("\x1b_G" + strings.Repeat("x", body) + "\x1b\\")

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < iters; i++ {
			if _, err := w.Write([]byte("TEXT")); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < iters; i++ {
			if err := w.WriteGraphics(gfx); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	wg.Wait()
	out := sink.String()

	if c := strings.Count(out, string(gfx)); c != iters {
		t.Errorf("intact graphics frames = %d, want %d (interleaved)", c, iters)
	}
	if c := strings.Count(out, syncBegin+"TEXT"+syncEnd); c != iters {
		t.Errorf("intact text flushes = %d, want %d", c, iters)
	}
	if want := iters*len(gfx) + iters*len(syncBegin+"TEXT"+syncEnd); len(out) != want {
		t.Errorf("len = %d, want %d", len(out), want)
	}
}
