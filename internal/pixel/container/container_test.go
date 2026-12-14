package container

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	containersim "github.com/v4run/tcal/internal/sim/container"
	smoothcontainer "github.com/v4run/tcal/internal/smooth/container"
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

func TestPixelContainer_Paints(t *testing.T) {
	for _, sz := range [][2]int{{cols, rows}, {200, 60}} {
		s := New(sz[0], sz[1], seed())
		steps(s, 3*time.Second)
		if !s.Painting() {
			t.Fatalf("%v: Painting() = false", sz)
		}
		if n := lit(paint(s, sz[0], sz[1])); n < 50 {
			t.Errorf("%v: %d lit pixels, want >= 50", sz, n)
		}
	}
}

func TestPixelContainer_ZeroAndTiny(t *testing.T) {
	for _, sz := range [][2]int{{0, 0}, {1, 1}, {3, 2}} {
		s := New(cols, rows, seed())
		s.Resize(sz[0], sz[1])
		s.Step(time.Second)
		img := paint(s, sz[0], sz[1])
		// Smooth container draws nothing narrower than MinWidth, which all
		// of these are.
		if n := lit(img); n != 0 {
			t.Errorf("%v: %d lit pixels, want none", sz, n)
		}
	}
}

func TestPixelContainer_LongStep(t *testing.T) {
	s := New(cols, rows, seed())
	s.Step(time.Minute)
	if n := lit(paint(s, cols, rows)); n < 50 {
		t.Errorf("%d lit pixels after a minute's step, want >= 50", n)
	}
}

func TestPixelContainer_SmoothContinues(t *testing.T) {
	s := New(cols, rows, seed())
	steps(s, 3*time.Second)
	sm, ok := s.Smooth().(*smoothcontainer.Scene)
	if !ok {
		t.Fatalf("Smooth() is %T, want *smoothcontainer.Scene", s.Smooth())
	}
	if sm.Sim() != s.Sim() {
		t.Fatal("Smooth() draws a different sim")
	}
	before := s.Sim().Offset()
	for range 10 {
		sm.Step(dt)
	}
	if s.Sim().Offset() == before {
		t.Fatal("stepping Smooth() did not advance the sim")
	}
	ref := smoothcontainer.NewFrom(s.Sim())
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
func TestPixelContainer_HidesWhenNoRoom(t *testing.T) {
	s := New(cols, rows, seed())
	s.Sim().Script([]containersim.Bush{{X: 60, Shape: 2}})
	low := scene.Box{X0: 30, X1: 50, Y0: 2, Y1: rows - containersim.Height - 1}
	high := scene.Box{X0: 30, X1: 50, Y0: 2, Y1: rows - containersim.Height}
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

// shadowWidth paints only the container's ground shadow and returns how
// many pixel columns it lights.
func shadowWidth(s *Scene) int {
	var c pixels.Canvas
	c.Reset(cols, rows, cellW, cellH)
	s.paintShadow(&c, float64(rows-containersim.Height)*cellH, cellW, cellH)
	img := c.Export(nil, pixels.Mask{})
	pw, ph := c.Size()
	n := 0
	for px := range pw {
		for py := range ph {
			if img[(py*pw+px)*4+3] > 0 {
				n++
				break
			}
		}
	}
	return n
}

// The shadow on the ground shrinks while the container is in the air.
func TestPixelContainer_ShadowShrinks(t *testing.T) {
	s := New(cols, rows, seed())
	s.Sim().Script(nil)
	rest := shadowWidth(s)
	s.Sim().Hop(containersim.JumpDur / 2)
	mid := shadowWidth(s)
	t.Logf("shadow width at rest %d, mid-hop %d", rest, mid)
	if rest == 0 {
		t.Fatal("no shadow at rest")
	}
	if mid >= rest {
		t.Errorf("shadow mid-hop is %d px wide, at rest %d; want narrower", mid, rest)
	}
}
