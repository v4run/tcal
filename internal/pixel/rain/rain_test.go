package rain

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	rainsim "github.com/v4run/tcal/internal/sim/rain"
	smoothrain "github.com/v4run/tcal/internal/smooth/rain"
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

func TestPixelRain_Paints(t *testing.T) {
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

func TestPixelRain_ZeroAndTiny(t *testing.T) {
	for _, sz := range [][2]int{{0, 0}, {1, 1}, {3, 2}} {
		s := New(cols, rows, seed())
		s.Resize(sz[0], sz[1])
		s.Step(time.Second)
		img := paint(s, sz[0], sz[1])
		// Smooth rain draws nothing only when the screen has no cells.
		if sz[0] == 0 || sz[1] == 0 {
			if n := lit(img); n != 0 {
				t.Errorf("%v: %d lit pixels, want none", sz, n)
			}
		}
	}
}

func TestPixelRain_LongStep(t *testing.T) {
	s := New(cols, rows, seed())
	s.Step(time.Minute)
	if n := lit(paint(s, cols, rows)); n < 50 {
		t.Errorf("%d lit pixels after a minute's step, want >= 50", n)
	}
}

func TestPixelRain_SmoothContinues(t *testing.T) {
	s := New(cols, rows, seed())
	steps(s, time.Second)
	sm, ok := s.Smooth().(*smoothrain.Scene)
	if !ok {
		t.Fatalf("Smooth() is %T, want *smoothrain.Scene", s.Smooth())
	}
	if sm.Sim() != s.Sim() {
		t.Fatal("Smooth() draws a different sim")
	}
	before := slices.Clone(s.Sim().Drops())
	for range 10 {
		sm.Step(dt)
	}
	if slices.Equal(before, s.Sim().Drops()) {
		t.Fatal("stepping Smooth() did not advance the sim")
	}
	ref := smoothrain.NewFrom(s.Sim())
	for y := range rows {
		for x := range cols {
			if g, w := sm.Glyph(x, y, emptyBox), ref.Glyph(x, y, emptyBox); g != w {
				t.Fatalf("cell %d,%d is %q, want %q", x, y, g, w)
			}
		}
	}
}

// stream returns the lit pixels at or above pixel row y1, as (x, y, alpha).
func stream(img []byte, w, y1 int) [][3]int {
	var px [][3]int
	for y := range y1 {
		for x := range w {
			if a := img[(y*w+x)*4+3]; a > 0 {
				px = append(px, [3]int{x, y, int(a)})
			}
		}
	}
	return px
}

// gusted steps a fixed-seed scene until its wind slants at least as far as
// goal (rightward for goal > 0, leftward for goal < 0), then leaves it one
// drop, mid-screen. It drives the sim only through its own Step and Place,
// so the wind is a real gust; the seed is fixed, so it is the same gust
// every run.
func gusted(t *testing.T, goal float64) *Scene {
	t.Helper()
	s := New(cols, rows, seed())
	for range 10000 {
		if w := s.Sim().Wind(); goal > 0 && w >= goal || goal < 0 && w <= goal {
			s.Sim().Place(rainsim.Drop{FX: cols / 2, Y: rows / 2, Speed: 12})
			return s
		}
		s.Step(dt)
	}
	t.Fatalf("the wind never reached %v", goal)
	return nil
}

// ends returns the mean x of the top and bottom lit rows of px, the mean
// alpha of the top and bottom thirds of the run, and the run's height.
func ends(px [][3]int) (topX, botX, topA, botA float64, height int) {
	y0, y1 := px[0][1], px[len(px)-1][1]
	height = y1 - y0 + 1
	var tx, bx, ta, ba, tn, bn, tan, ban float64
	for _, p := range px {
		x, y, a := float64(p[0]), p[1], float64(p[2])
		switch y {
		case y0:
			tx, tn = tx+x, tn+1
		case y1:
			bx, bn = bx+x, bn+1
		}
		switch {
		case (y-y0)*3 < height:
			ta, tan = ta+a, tan+1
		case (y1-y)*3 < height:
			ba, ban = ba+a, ban+1
		}
	}
	return tx / tn, bx / bn, ta / tan, ba / ban, height
}

func TestPixelRain_StreaksFollowWind(t *testing.T) {
	for _, goal := range []float64{0.6, -0.6} {
		s := gusted(t, goal)
		// Above the ground band and anything a splash throws up.
		px := stream(paint(s, cols, rows), cols*cellW, (rows-2)*cellH)
		if len(px) == 0 {
			t.Fatalf("wind %v: the drop painted nothing", goal)
		}
		topX, botX, topA, botA, height := ends(px)
		if height < cellH/4 {
			t.Fatalf("wind %v: streak %d px tall, want a streak", goal, height)
		}
		if goal > 0 && topX >= botX || goal < 0 && topX <= botX {
			t.Errorf("wind %v: streak top at x=%.1f, bottom at x=%.1f; want it slanting with the wind", s.Sim().Wind(), topX, botX)
		}
		if botA <= topA {
			t.Errorf("wind %v: head alpha %.0f, tail %.0f; want a brighter head", goal, botA, topA)
		}
	}
}

func TestPixelRain_SplashesFade(t *testing.T) {
	s := New(cols, rows, seed())
	s.Sim().Calm()
	g := s.Sim().Ground()
	s.Sim().Place(rainsim.Drop{FX: cols / 2, Y: float64(g) - 0.01, Speed: 12})
	s.Step(dt)      // the drop lands and splashes
	s.Sim().Place() // no more drops, so nothing else falls in
	if len(s.Sim().Splashes()) != 1 {
		t.Fatalf("splashes = %+v, want one", s.Sim().Splashes())
	}
	at := func(age time.Duration) []byte {
		for len(s.Sim().Splashes()) > 0 && s.Sim().Splashes()[0].Age < age {
			s.Step(dt)
		}
		return paint(s, cols, rows)
	}
	young, old := at(rainsim.SplashLife/3), at(rainsim.SplashLife*5/6)
	ground := at(rainsim.SplashLife) // the splash is gone; the ground stays
	if len(s.Sim().Splashes()) != 0 {
		t.Fatalf("splashes = %+v, want none", s.Sim().Splashes())
	}
	// excess sums how much more opaque img is than the bare ground.
	excess := func(img []byte) int {
		n := 0
		for i := 3; i < len(img); i += 4 {
			n += max(int(img[i])-int(ground[i]), 0)
		}
		return n
	}
	if y, o := excess(young), excess(old); o <= 0 || y <= o {
		t.Errorf("splash alpha over the ground: %d at a third of its life, %d at five sixths; want it fading", y, o)
	}
}
