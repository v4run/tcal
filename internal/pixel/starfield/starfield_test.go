package starfield

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	starfieldsim "github.com/v4run/tcal/internal/sim/starfield"
	smoothstarfield "github.com/v4run/tcal/internal/smooth/starfield"
)

const (
	cols, rows   = 80, 24
	cellW, cellH = 8, 16
	dt           = 33 * time.Millisecond
)

var emptyBox = scene.Box{Y0: -1, Y1: -1}

func seed() *rand.Rand { return rand.New(rand.NewPCG(1, 2)) }

// paint paints s onto a fresh w×h-cell canvas and exports it unmasked.
func paint(s *Scene, w, h int) []byte {
	var c pixels.Canvas
	c.Reset(w, h, cellW, cellH)
	s.Paint(&c, emptyBox)
	return c.Export(nil, pixels.Mask{})
}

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

func TestPixelStarfield_Paints(t *testing.T) {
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

func TestPixelStarfield_ZeroAndTiny(t *testing.T) {
	for _, sz := range [][2]int{{0, 0}, {1, 1}, {3, 2}} {
		s := New(cols, rows, seed())
		s.Resize(sz[0], sz[1])
		s.Step(time.Second)
		img := paint(s, sz[0], sz[1])
		// Smooth starfield draws nothing only when the screen has no cells;
		// any screen with a cell keeps at least one star.
		if sz[0] == 0 || sz[1] == 0 {
			if n := lit(img); n != 0 {
				t.Errorf("%v: %d lit pixels, want none", sz, n)
			}
		}
	}
}

func TestPixelStarfield_LongStep(t *testing.T) {
	s := New(cols, rows, seed())
	s.Step(time.Minute)
	if n := lit(paint(s, cols, rows)); n < 50 {
		t.Errorf("%d lit pixels after a minute's step, want >= 50", n)
	}
}

func TestPixelStarfield_SmoothContinues(t *testing.T) {
	s := New(cols, rows, seed())
	steps(s, time.Second)
	sm, ok := s.Smooth().(*smoothstarfield.Scene)
	if !ok {
		t.Fatalf("Smooth() is %T, want *smoothstarfield.Scene", s.Smooth())
	}
	if sm.Sim() != s.Sim() {
		t.Fatal("Smooth() draws a different sim")
	}
	before := slices.Clone(s.Sim().Stars())
	for range 10 {
		sm.Step(dt)
	}
	if slices.Equal(before, s.Sim().Stars()) {
		t.Fatal("stepping Smooth() did not advance the sim")
	}
	ref := smoothstarfield.NewFrom(s.Sim())
	for y := range rows {
		for x := range cols {
			if g, w := sm.Glyph(x, y, emptyBox), ref.Glyph(x, y, emptyBox); g != w {
				t.Fatalf("cell %d,%d is %q, want %q", x, y, g, w)
			}
		}
	}
}

// peak returns the highest alpha within r pixels of pixel (px, py) of a
// w-pixel-wide image.
func peak(img []byte, w, px, py, r int) int {
	h := len(img) / 4 / w
	best := 0
	for y := max(py-r, 0); y <= min(py+r, h-1); y++ {
		for x := max(px-r, 0); x <= min(px+r, w-1); x++ {
			best = max(best, int(img[(y*w+x)*4+3]))
		}
	}
	return best
}

func TestPixelStarfield_NearStarsBrighter(t *testing.T) {
	s := New(cols, rows, seed())
	steps(s, 3*time.Second)
	if s.Sim().Comet() != nil {
		t.Fatal("a comet is up; want only stars")
	}
	img := paint(s, cols, rows)
	var far, near []starfieldsim.Star
	for _, st := range s.Sim().Stars() {
		switch st.Layer {
		case 0:
			far = append(far, st)
		case 2:
			near = append(near, st)
		}
	}
	if len(far) == 0 || len(near) == 0 {
		t.Fatalf("%d far and %d near stars; want some of each", len(far), len(near))
	}
	mean := func(layer string, stars []starfieldsim.Star) float64 {
		sum := 0
		for _, st := range stars {
			sum += peak(img, cols*cellW, int(st.X*cellW), int(st.Y*cellH), 2)
		}
		m := float64(sum) / float64(len(stars))
		t.Logf("%s: %d stars, mean peak alpha %.1f", layer, len(stars), m)
		return m
	}
	if f, n := mean("far", far), mean("near", near); n <= f {
		t.Errorf("near stars' mean peak alpha %.1f, far %.1f; want near brighter", n, f)
	}
}

// brightness is the mean of alpha times luma over the cells [x0,x1)×[y0,y1).
func brightness(img []byte, x0, y0, x1, y1 int) float64 {
	w := cols * cellW
	var sum float64
	n := 0
	for y := y0 * cellH; y < y1*cellH; y++ {
		for x := x0 * cellW; x < x1*cellW; x++ {
			p := img[(y*w+x)*4:][:4]
			luma := (0.2126*float64(p[0]) + 0.7152*float64(p[1]) + 0.0722*float64(p[2])) / 255
			sum += luma * float64(p[3]) / 255
			n++
		}
	}
	return sum / float64(n)
}

func TestPixelStarfield_CometGlows(t *testing.T) {
	s := New(cols, rows, seed())
	// Step the real sim until its comet's head is well inside the screen.
	for range 10000 {
		if c := s.Sim().Comet(); c != nil && c.X >= 8 && c.X < cols-8 && c.Y >= 3 && c.Y < rows-3 {
			break
		}
		s.Step(dt)
	}
	c := s.Sim().Comet()
	if c == nil {
		t.Fatal("no comet came")
	}
	img := paint(s, cols, rows)
	hx, hy := int(c.X), int(c.Y)
	head := brightness(img, hx-2, hy-2, hx+3, hy+3)
	// A star-free region of the same size, clear of the comet and its tail.
	free := func(x0, y0 int) bool {
		if math.Abs(float64(x0+2)-c.X) < 30 && math.Abs(float64(y0+2)-c.Y) < 8 {
			return false
		}
		for _, st := range s.Sim().Stars() {
			if st.X >= float64(x0-1) && st.X < float64(x0+6) && st.Y >= float64(y0-1) && st.Y < float64(y0+6) {
				return false
			}
		}
		return true
	}
	for y0 := 0; y0+5 <= rows; y0++ {
		for x0 := 0; x0+5 <= cols; x0++ {
			if !free(x0, y0) {
				continue
			}
			dark := brightness(img, x0, y0, x0+5, y0+5)
			t.Logf("head region %.4f, star-free region at %d,%d %.4f", head, x0, y0, dark)
			if head <= dark {
				t.Errorf("head region %.4f, star-free region %.4f; want the head brighter", head, dark)
			}
			return
		}
	}
	t.Fatal("no star-free region found")
}
