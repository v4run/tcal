package aquarium

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	aquariumsim "github.com/v4run/tcal/internal/sim/aquarium"
	smoothaquarium "github.com/v4run/tcal/internal/smooth/aquarium"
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

// alphaAt returns the exported alpha of pixel (px, py) in a cols-wide image.
func alphaAt(img []byte, px, py int) int { return int(img[(py*cols*cellW+px)*4+3]) }

// regionAlpha is the mean alpha over pixels [x0, x1)×[y0, y1).
func regionAlpha(img []byte, x0, y0, x1, y1 int) float64 {
	sum, n := 0, 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			sum += alphaAt(img, x, y)
			n++
		}
	}
	return float64(sum) / float64(n)
}

func TestPixelAquarium_Paints(t *testing.T) {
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

func TestPixelAquarium_ZeroAndTiny(t *testing.T) {
	for _, sz := range [][2]int{{0, 0}, {1, 1}, {3, 2}} {
		s := New(cols, rows, seed())
		s.Resize(sz[0], sz[1])
		s.Step(time.Second)
		img := paint(s, sz[0], sz[1])
		// Smooth aquarium draws nothing only when the screen has no cells:
		// any cell at all holds a fish, which it draws, clipped.
		if sz[0] == 0 || sz[1] == 0 {
			if n := lit(img); n != 0 {
				t.Errorf("%v: %d lit pixels, want none", sz, n)
			}
		}
	}
}

func TestPixelAquarium_LongStep(t *testing.T) {
	s := New(cols, rows, seed())
	s.Step(time.Minute)
	if n := lit(paint(s, cols, rows)); n < 50 {
		t.Errorf("%d lit pixels after a minute's step, want >= 50", n)
	}
}

func TestPixelAquarium_SmoothContinues(t *testing.T) {
	s := New(cols, rows, seed())
	steps(s, time.Second)
	sm, ok := s.Smooth().(*smoothaquarium.Scene)
	if !ok {
		t.Fatalf("Smooth() is %T, want *smoothaquarium.Scene", s.Smooth())
	}
	if sm.Sim() != s.Sim() {
		t.Fatal("Smooth() draws a different sim")
	}
	before := slices.Clone(s.Sim().Fish())
	for range 10 {
		sm.Step(dt)
	}
	if slices.Equal(before, s.Sim().Fish()) {
		t.Fatal("stepping Smooth() did not advance the sim")
	}
	ref := smoothaquarium.NewFrom(s.Sim())
	for y := range rows {
		for x := range cols {
			if g, w := sm.Glyph(x, y, emptyBox), ref.Glyph(x, y, emptyBox); g != w {
				t.Fatalf("cell %d,%d is %q, want %q", x, y, g, w)
			}
		}
	}
}

// tailSide reports which end of the solid fish in img its tail is on: -1
// for the left, +1 for the right. The forked tail spreads nearly the fish's
// full height right at its end, while the rounded nose narrows to a point,
// so the tail end is the one whose outermost columns span more rows. Only
// solid pixels count, so the faint light shafts do not.
func tailSide(t *testing.T, img []byte) int {
	t.Helper()
	const solid = 128
	pw, ph := cols*cellW, rows*cellH
	x0, x1 := pw, -1
	for py := range ph {
		for px := range pw {
			if alphaAt(img, px, py) > solid {
				x0, x1 = min(x0, px), max(x1, px)
			}
		}
	}
	if x1 < 0 {
		t.Fatal("no solid fish pixels")
	}
	edge := max((x1-x0+1)/12, 1)
	span := func(from, to int) int {
		y0, y1 := ph, -1
		for px := from; px < to; px++ {
			for py := range ph {
				if alphaAt(img, px, py) > solid {
					y0, y1 = min(y0, py), max(y1, py)
				}
			}
		}
		return y1 - y0
	}
	left, right := span(x0, x0+edge), span(x1+1-edge, x1+1)
	switch {
	case left > right:
		return -1
	case right > left:
		return 1
	}
	t.Fatalf("both ends span %d rows", left)
	return 0
}

// A lone fish's tail trails it: on the left while it swims right, and on
// the right once it has turned.
func TestPixelAquarium_FishFacesTravel(t *testing.T) {
	for shape := range aquariumsim.Shapes {
		s := New(cols, rows, seed())
		s.Sim().Hold([]aquariumsim.Fish{{X: 30.25, Base: 10, Dir: 1, Speed: 2, Shape: shape, Period: 5}}, nil)
		s.Sim().ClearWeeds()
		if got := tailSide(t, paint(s, cols, rows)); got != -1 {
			t.Errorf("shape %d swimming right: tail on side %d, want -1 (left)", shape, got)
		}
		s.Sim().SetTurnRate(1e6)
		s.Step(dt)
		if d := s.Sim().Fish()[0].Dir; d != -1 {
			t.Fatalf("shape %d: fish did not turn (dir %d)", shape, d)
		}
		if got := tailSide(t, paint(s, cols, rows)); got != 1 {
			t.Errorf("shape %d swimming left: tail on side %d, want 1 (right)", shape, got)
		}
	}
}

// Light shafts fall from the surface and fade with depth: in an empty tank,
// the column a shaft lights most near the top is fainter near the floor.
func TestPixelAquarium_LightShafts(t *testing.T) {
	s := New(cols, rows, seed())
	s.Sim().Hold(nil, nil)
	s.Sim().ClearWeeds()
	steps(s, 2*time.Second)
	img := paint(s, cols, rows)
	ph := rows * cellH
	const band = cellW // a cell-wide column
	best, bestX := 0.0, 0
	for px := 0; px+band <= cols*cellW; px += band / 2 {
		if a := regionAlpha(img, px, 0, px+band, 2*cellH); a > best {
			best, bestX = a, px
		}
	}
	if best == 0 {
		t.Fatal("nothing lit near the surface")
	}
	floor := regionAlpha(img, bestX, ph-2*cellH, bestX+band, ph)
	if floor >= best {
		t.Errorf("column at x %d: mean alpha %v near the floor, want less than %v near the top", bestX, floor, best)
	}
	// Faint: well under the solid fish.
	if best > 0.25*255 {
		t.Errorf("shaft mean alpha %v near the top, want faint (<= %v)", best, 0.25*255)
	}
}
