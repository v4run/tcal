package coast

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	coastsim "github.com/v4run/tcal/internal/sim/coast"
	smoothcoast "github.com/v4run/tcal/internal/smooth/coast"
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

// litRows counts the pixels with any alpha in pixel rows [y0, y1) of a
// w-cell-wide image.
func litRows(img []byte, w, y0, y1 int) int {
	n := 0
	for py := y0; py < y1; py++ {
		for px := range w * cellW {
			if img[(py*w*cellW+px)*4+3] > 0 {
				n++
			}
		}
	}
	return n
}

func steps(s *Scene, total time.Duration) {
	for t := time.Duration(0); t < total; t += dt {
		s.Step(dt)
	}
}

func TestPixelCoast_Paints(t *testing.T) {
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

func TestPixelCoast_ZeroAndTiny(t *testing.T) {
	for _, sz := range [][2]int{{0, 0}, {1, 1}, {3, 2}} {
		s := New(cols, rows, seed())
		s.Resize(sz[0], sz[1])
		s.Step(time.Second)
		img := paint(s, sz[0], sz[1])
		// Smooth coast draws nothing narrower than MinWidth, which all of
		// these are.
		if n := lit(img); n != 0 {
			t.Errorf("%v: %d lit pixels, want none", sz, n)
		}
	}
}

func TestPixelCoast_LongStep(t *testing.T) {
	s := New(cols, rows, seed())
	s.Step(time.Minute)
	// The sand and the sea always paint.
	if n := lit(paint(s, cols, rows)); n < 50 {
		t.Errorf("%d lit pixels after a minute's step, want >= 50", n)
	}
}

func TestPixelCoast_SmoothContinues(t *testing.T) {
	s := New(cols, rows, seed())
	steps(s, 3*time.Second)
	sm, ok := s.Smooth().(*smoothcoast.Scene)
	if !ok {
		t.Fatalf("Smooth() is %T, want *smoothcoast.Scene", s.Smooth())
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
	ref := smoothcoast.NewFrom(s.Sim())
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
func TestPixelCoast_HidesWhenNoRoom(t *testing.T) {
	s := New(cols, rows, seed())
	steps(s, 3*time.Second)
	low := scene.Box{X0: 30, X1: 50, Y0: 2, Y1: rows - coastsim.Height - 1}
	high := scene.Box{X0: 30, X1: 50, Y0: 2, Y1: rows - coastsim.Height}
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

// skyLit sums, over a few seconds at now, the lit pixels in the strip's
// firework band, above the sea.
func skyLit(now time.Time) int {
	const w, h = 120, 36
	s := New(w, h, seed())
	s.EnableEvents(nil)
	s.SetTime(now, now)
	top := (h - coastsim.Height) * cellH
	n := 0
	for i := range 150 {
		s.Step(dt)
		if i%10 == 9 {
			n += litRows(paint(s, w, h), w, top, top+coastsim.SkyRows*cellH)
		}
	}
	return n
}

func TestPixelCoast_NewYearFireworks(t *testing.T) {
	ordinary := skyLit(time.Date(2026, 4, 1, 23, 55, 0, 0, time.Local))
	newYear := skyLit(time.Date(2026, 12, 31, 23, 55, 0, 0, time.Local))
	if newYear <= ordinary {
		t.Errorf("New Year sky has %d lit pixels, an ordinary day's %d: want more", newYear, ordinary)
	}
}

// The sand darkens where the run-up has wet it.
func TestPixelCoast_WetSand(t *testing.T) {
	s := New(cols, rows, seed())
	sim := s.Sim()
	// Step until a wash has climbed the beach.
	for i := 0; i < 2000 && !sim.Running(); i++ {
		s.Step(dt)
	}
	if !sim.Running() {
		t.Fatal("no run-up in 66 s")
	}
	steps(s, 2*time.Second)
	wet := sim.Wet()
	dry, damp := -1, -1
	for x := 2; x < int(sim.ShoreCol())-2; x++ {
		if wet[x] == 0 && dry < 0 {
			dry = x
		}
		if wet[x] > 0.3 && damp < 0 {
			damp = x
		}
	}
	if dry < 0 || damp < 0 {
		t.Fatalf("want both dry and wet sand, got dry %d wet %d", dry, damp)
	}
	img := paint(s, cols, rows)
	top := float64((rows - coastsim.Height) * cellH)
	lum := func(dx int) int {
		// A pixel a little under the sand's surface at dot column dx.
		px := int((float64(dx) + 0.5) * cellW / 2)
		py := int(top + (sim.SandRow(float64(dx))+2)*cellH/4)
		i := (py*cols*cellW + px) * 4
		return int(img[i]) + int(img[i+1]) + int(img[i+2])
	}
	if lum(damp) >= lum(dry) {
		t.Errorf("wet sand (column %d) lum %d, dry (column %d) %d: want darker", damp, lum(damp), dry, lum(dry))
	}
}
