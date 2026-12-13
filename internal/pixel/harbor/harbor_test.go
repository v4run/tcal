package harbor

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	harborsim "github.com/v4run/tcal/internal/sim/harbor"
	smoothharbor "github.com/v4run/tcal/internal/smooth/harbor"
)

const (
	cols, rows   = 80, 24
	cellW, cellH = 8, 16
	dt           = 33 * time.Millisecond
)

var emptyBox = scene.Box{Y0: -1, Y1: -1}

func seed() *rand.Rand { return rand.New(rand.NewPCG(1, 2)) }

// paintBox paints s onto a fresh w×h-cell canvas with box b and exports it
// unmasked.
func paintBox(s *Scene, w, h int, b scene.Box) []byte {
	var c pixels.Canvas
	c.Reset(w, h, cellW, cellH)
	s.Paint(&c, b)
	return c.Export(nil, pixels.Mask{})
}

func paint(s *Scene, w, h int) []byte { return paintBox(s, w, h, emptyBox) }

// lit counts the pixels with any alpha.
func lit(img []byte) int {
	n := 0
	for i := 3; i < len(img); i += 4 {
		if img[i] > 0 {
			n++
		}
	}
	return n
}

func steps(s *Scene, total time.Duration) {
	for t := time.Duration(0); t < total; t += dt {
		s.Step(dt)
	}
}

// alphaAt returns the exported alpha of pixel (px, py) in a cols-wide image.
func alphaAt(img []byte, px, py int) int { return int(img[(py*cols*cellW+px)*4+3]) }

func TestPixelHarbor_Paints(t *testing.T) {
	for _, sz := range [][2]int{{cols, rows}, {200, 60}} {
		s := New(sz[0], sz[1], seed())
		steps(s, 3*time.Second)
		if !s.Painting() {
			t.Fatalf("%v: Painting() = false", sz)
		}
		if len(s.Sim().Ships()) == 0 {
			t.Fatalf("%v: no ship after 3 s", sz)
		}
		if n := lit(paint(s, sz[0], sz[1])); n < 50 {
			t.Errorf("%v: %d lit pixels, want >= 50", sz, n)
		}
	}
}

func TestPixelHarbor_ZeroAndTiny(t *testing.T) {
	for _, sz := range [][2]int{{0, 0}, {1, 1}, {3, 2}} {
		s := New(cols, rows, seed())
		s.Resize(sz[0], sz[1])
		s.Step(time.Second)
		img := paint(s, sz[0], sz[1])
		// Smooth harbor draws nothing narrower than MinWidth, which all of
		// these are.
		if n := lit(img); n != 0 {
			t.Errorf("%v: %d lit pixels, want none", sz, n)
		}
	}
}

func TestPixelHarbor_LongStep(t *testing.T) {
	s := New(cols, rows, seed())
	s.Step(time.Minute)
	// The water line always paints, ship or not.
	if n := lit(paint(s, cols, rows)); n < 50 {
		t.Errorf("%d lit pixels after a minute's step, want >= 50", n)
	}
}

func TestPixelHarbor_SmoothContinues(t *testing.T) {
	s := New(cols, rows, seed())
	steps(s, 3*time.Second)
	sm, ok := s.Smooth().(*smoothharbor.Scene)
	if !ok {
		t.Fatalf("Smooth() is %T, want *smoothharbor.Scene", s.Smooth())
	}
	if sm.Sim() != s.Sim() {
		t.Fatal("Smooth() draws a different sim")
	}
	before := s.Sim().T()
	for range 10 {
		sm.Step(dt)
	}
	if s.Sim().T() == before {
		t.Fatal("stepping Smooth() did not advance the sim")
	}
	ref := smoothharbor.NewFrom(s.Sim())
	for y := range rows {
		for x := range cols {
			if g, w := sm.Glyph(x, y, emptyBox), ref.Glyph(x, y, emptyBox); g != w {
				t.Fatalf("cell %d,%d is %q, want %q", x, y, g, w)
			}
		}
	}
}

// The strip hides whole when the calendar box reaches it, and comes back
// when the box leaves, as smooth's does.
func TestPixelHarbor_HidesWhenNoRoom(t *testing.T) {
	s := New(cols, rows, seed())
	s.Sim().Sail(1, 5, 20)
	low := scene.Box{X0: 30, X1: 50, Y0: 2, Y1: rows - harborsim.Height - 1}
	high := scene.Box{X0: 30, X1: 50, Y0: 2, Y1: rows - harborsim.Height}
	if n := lit(paintBox(s, cols, rows, low)); n < 50 {
		t.Fatalf("low box: %d lit pixels, want >= 50", n)
	}
	if n := lit(paintBox(s, cols, rows, high)); n != 0 {
		t.Fatalf("high box: %d lit pixels, want none", n)
	}
	if n := lit(paintBox(s, cols, rows, low)); n < 50 {
		t.Fatalf("low box again: %d lit pixels, want >= 50", n)
	}
}

// shipSpan is the x range of lit pixels above the water line: the ship's.
func shipSpan(t *testing.T, img []byte) (x0, x1 int) {
	t.Helper()
	top := (rows - harborsim.Height) * cellH
	water := top + harborsim.DeckRow*cellH/4 // the hull's top: ship only above
	x0, x1 = cols*cellW, -1
	for py := top; py < water; py++ {
		for px := range cols * cellW {
			if alphaAt(img, px, py) > 0 {
				x0, x1 = min(x0, px), max(x1, px)
			}
		}
	}
	if x1 < 0 {
		t.Fatal("no ship pixels")
	}
	return x0, x1
}

func TestPixelHarbor_ShipMoves(t *testing.T) {
	for _, dir := range []int{1, -1} {
		s := New(cols, rows, seed())
		s.Sim().Sail(dir, 5, 30)
		a0, a1 := shipSpan(t, paint(s, cols, rows))
		steps(s, time.Second)
		b0, b1 := shipSpan(t, paint(s, cols, rows))
		if d0, d1 := (b0-a0)*dir, (b1-a1)*dir; d0 < 3*cellW || d1 < 3*cellW {
			t.Errorf("dir %d: ship went from [%d, %d] to [%d, %d], want it %d px along", dir, a0, a1, b0, b1, 5*cellW)
		}
	}
}
