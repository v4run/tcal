package train

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	trainsim "github.com/v4run/tcal/internal/sim/train"
	smoothtrain "github.com/v4run/tcal/internal/smooth/train"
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

func TestPixelTrain_Paints(t *testing.T) {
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

func TestPixelTrain_ZeroAndTiny(t *testing.T) {
	for _, sz := range [][2]int{{0, 0}, {1, 1}, {3, 2}} {
		s := New(cols, rows, seed())
		s.Resize(sz[0], sz[1])
		s.Step(time.Second)
		img := paint(s, sz[0], sz[1])
		// Smooth train draws nothing narrower than MinWidth, which all of
		// these are.
		if n := lit(img); n != 0 {
			t.Errorf("%v: %d lit pixels, want none", sz, n)
		}
	}
}

func TestPixelTrain_LongStep(t *testing.T) {
	s := New(cols, rows, seed())
	s.Step(time.Minute)
	// The rails always paint, train or not.
	if n := lit(paint(s, cols, rows)); n < 50 {
		t.Errorf("%d lit pixels after a minute's step, want >= 50", n)
	}
}

func TestPixelTrain_SmoothContinues(t *testing.T) {
	s := New(cols, rows, seed())
	s.Sim().HoldTrains()
	s.Sim().Depart(1)
	steps(s, 3*time.Second)
	sm, ok := s.Smooth().(*smoothtrain.Scene)
	if !ok {
		t.Fatalf("Smooth() is %T, want *smoothtrain.Scene", s.Smooth())
	}
	if sm.Sim() != s.Sim() {
		t.Fatal("Smooth() draws a different sim")
	}
	before := s.Sim().X()
	for range 10 {
		sm.Step(dt)
	}
	if s.Sim().X() == before {
		t.Fatal("stepping Smooth() did not advance the sim")
	}
	ref := smoothtrain.NewFrom(s.Sim())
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
func TestPixelTrain_HidesWhenNoRoom(t *testing.T) {
	s := New(cols, rows, seed())
	s.Sim().HoldTrains()
	s.Sim().Depart(1)
	s.Sim().SetX(10)
	low := scene.Box{X0: 30, X1: 50, Y0: 2, Y1: rows - trainsim.Height - 1}
	high := scene.Box{X0: 30, X1: 50, Y0: 2, Y1: rows - trainsim.Height}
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

// light is the mean premultiplied brightness of the pixels in [x0, x1) ×
// [y0, y1) of a w-cell-wide image.
func light(img []byte, w, x0, x1, y0, y1 int) float64 {
	sum, n := 0.0, 0
	for py := y0; py < y1; py++ {
		for px := x0; px < x1; px++ {
			p := img[(py*w*cellW+px)*4:]
			a := float64(p[3]) / 255
			sum += a * (0.2126*float64(p[0]) + 0.7152*float64(p[1]) + 0.0722*float64(p[2]))
			n++
		}
	}
	return sum / float64(n)
}

// The headlight lights the track ahead of the locomotive: the region just
// ahead of the nose is brighter than the same region as far behind the
// last car.
func TestPixelTrain_HeadlightAhead(t *testing.T) {
	const w, h = 200, 60
	for _, dir := range []int{1, -1} {
		s := New(w, h, seed())
		s.Sim().HoldTrains()
		s.Sim().Depart(dir)
		s.Sim().SetX(30)
		steps(s, 300*time.Millisecond) // some smoke
		if !s.Sim().Passing() {
			t.Fatalf("dir %d: no train", dir)
		}
		img := paint(s, w, h)
		tr := s.Sim().Train()
		left := int(s.Sim().X() * cellW)
		right := int((s.Sim().X() + float64(tr.W)/2) * cellW)
		top := (h - trainsim.Height) * cellH
		y0, y1 := top+trainsim.BodyTop*cellH/4, top+12*cellH/4 // the body rows
		const gap, size = cellW, 4 * cellW
		front := [2]int{right + gap, right + gap + size}
		back := [2]int{left - gap - size, left - gap}
		if dir < 0 {
			front = [2]int{left - gap - size, left - gap}
			back = [2]int{right + gap, right + gap + size}
		}
		ahead := light(img, w, front[0], front[1], y0, y1)
		behind := light(img, w, back[0], back[1], y0, y1)
		t.Logf("dir %d: light ahead %.2f, behind %.2f", dir, ahead, behind)
		if ahead <= behind || ahead < 5 {
			t.Errorf("dir %d: light ahead %.2f, behind %.2f; want ahead brighter", dir, ahead, behind)
		}
	}
}
