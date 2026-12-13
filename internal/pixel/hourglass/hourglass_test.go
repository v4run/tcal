package hourglass

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	hourglasssim "github.com/v4run/tcal/internal/sim/hourglass"
	smoothhourglass "github.com/v4run/tcal/internal/smooth/hourglass"
)

const (
	cols, rows   = 80, 24
	cellW, cellH = 8, 16
	dt           = 33 * time.Millisecond
)

var emptyBox = scene.Box{Y0: -1, Y1: -1}

func seed() *rand.Rand { return rand.New(rand.NewPCG(1, 2)) }

func at(min, sec int) time.Time { return time.Date(2024, 4, 23, 14, min, sec, 0, time.UTC) }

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

// litRows counts the lit pixels in the bottom n cell rows of a cols-wide image.
func litRows(img []byte, n int) int {
	from := (rows - n) * cellH * cols * cellW * 4
	return lit(img[from:])
}

// steps advances s by total, moving its clock on from start as the TUI does.
func steps(s *Scene, start time.Time, total time.Duration) {
	now := start
	s.SetTime(now, now)
	for t := time.Duration(0); t < total; t += dt {
		s.Step(dt)
		now = now.Add(dt)
		s.SetTime(now, now)
	}
}

func TestPixelHourglass_Paints(t *testing.T) {
	for _, sz := range [][2]int{{cols, rows}, {200, 60}} {
		s := New(sz[0], sz[1], seed())
		steps(s, at(30, 0), 3*time.Second)
		if !s.Painting() {
			t.Fatalf("%v: Painting() = false", sz)
		}
		if n := lit(paint(s, sz[0], sz[1])); n < 50 {
			t.Errorf("%v: %d lit pixels, want >= 50", sz, n)
		}
	}
}

func TestPixelHourglass_ZeroAndTiny(t *testing.T) {
	for _, sz := range [][2]int{{0, 0}, {1, 1}, {3, 2}} {
		s := New(cols, rows, seed())
		s.Resize(sz[0], sz[1])
		s.Step(time.Second)
		// Smooth hourglass draws nothing before the first SetTime.
		if n := lit(paint(s, sz[0], sz[1])); n != 0 {
			t.Errorf("%v before SetTime: %d lit pixels, want none", sz, n)
		}
		s.SetTime(at(30, 0), at(30, 0))
		s.Step(time.Second)
		img := paint(s, sz[0], sz[1])
		// Once timed it draws nothing only when the screen has no cells:
		// any cell holds a pile at least a dot row high by the half hour.
		if sz[0] == 0 || sz[1] == 0 {
			if n := lit(img); n != 0 {
				t.Errorf("%v: %d lit pixels, want none", sz, n)
			}
		}
	}
}

func TestPixelHourglass_LongStep(t *testing.T) {
	s := New(cols, rows, seed())
	s.SetTime(at(30, 0), at(30, 0))
	s.Step(time.Minute)
	s.SetTime(at(31, 0), at(31, 0))
	if n := lit(paint(s, cols, rows)); n < 50 {
		t.Errorf("%d lit pixels after a minute's step, want >= 50", n)
	}
}

func TestPixelHourglass_SmoothContinues(t *testing.T) {
	s := New(cols, rows, seed())
	steps(s, at(30, 0), time.Second)
	sm, ok := s.Smooth().(*smoothhourglass.Scene)
	if !ok {
		t.Fatalf("Smooth() is %T, want *smoothhourglass.Scene", s.Smooth())
	}
	if sm.Sim() != s.Sim() {
		t.Fatal("Smooth() draws a different sim")
	}
	before := slices.Clone(s.Sim().Grains())
	for range 10 {
		sm.Step(dt)
	}
	if slices.Equal(before, s.Sim().Grains()) {
		t.Fatal("stepping Smooth() did not advance the sim")
	}
	v := s.Sim().Volume()
	sm.SetTime(at(45, 0), at(45, 0))
	if s.Sim().Volume() <= v {
		t.Fatal("Smooth().SetTime did not move the sim's clock")
	}
	ref := smoothhourglass.NewFrom(s.Sim())
	for y := range rows {
		for x := range cols {
			if g, w := sm.Glyph(x, y, emptyBox), ref.Glyph(x, y, emptyBox); g != w {
				t.Fatalf("cell %d,%d is %q, want %q", x, y, g, w)
			}
		}
	}
}

// The pile in the bottom rows grows with the hour.
func TestPixelHourglass_PileFollowsHour(t *testing.T) {
	s := New(cols, rows, seed())
	s.Sim().SetGrains(nil) // only the pile counts
	s.SetTime(at(15, 0), at(15, 0))
	early := litRows(paint(s, cols, rows), s.Sim().MaxRows())
	s.SetTime(at(45, 0), at(45, 0))
	late := litRows(paint(s, cols, rows), s.Sim().MaxRows())
	if late <= early {
		t.Errorf("lit pile pixels at 14:45 = %d, want more than at 14:15 (%d)", late, early)
	}
}

// Stepping past the hour empties the pile.
func TestPixelHourglass_EmptiesOnHour(t *testing.T) {
	s := New(cols, rows, seed())
	start := at(59, 50)
	steps(s, start, 5*time.Second)
	s.Sim().SetGrains(nil)
	before := litRows(paint(s, cols, rows), s.Sim().MaxRows())
	steps(s, start.Add(5*time.Second), 10*time.Second) // to 15:00:05
	s.Sim().SetGrains(nil)
	after := litRows(paint(s, cols, rows), s.Sim().MaxRows())
	if before == 0 || after >= before {
		t.Errorf("lit pile pixels %d after the hour, want fewer than %d before", after, before)
	}
}

// The mound has a smooth top: a pixel column's height changes little from
// one column to the next, though the sim's heights step a dot row at a time.
func TestPixelHourglass_SmoothMound(t *testing.T) {
	s := New(cols, rows, seed())
	s.Sim().SetGrains(nil)
	s.SetTime(at(40, 0), at(40, 0))
	img := paint(s, cols, rows)
	pw, ph := cols*cellW, rows*cellH
	coverage := func(px int) int {
		sum := 0
		for py := ph - 3*cellH; py < ph; py++ {
			sum += int(img[(py*pw+px)*4+3])
		}
		return sum
	}
	// A dot row is cellH/4 pixels: a stair would jump by that much alpha.
	stair := cellH / 4 * 255
	for px := 1; px < pw; px++ {
		if d := coverage(px) - coverage(px-1); d > stair/2 || -d > stair/2 {
			t.Fatalf("mound height jumps by %d alpha between x %d and %d", d, px-1, px)
		}
	}
	// Nor does it stand in flat terraces: up the left slope, it rises
	// across every cell's width.
	for px := pw / 10; px+2*cellW < pw*4/10; px++ {
		if coverage(px+2*cellW) <= coverage(px) {
			t.Fatalf("mound is flat from x %d to %d", px, px+2*cellW)
		}
	}
}

// The sand has a texture: the pile is not one flat colour.
func TestPixelHourglass_Textured(t *testing.T) {
	s := New(cols, rows, seed())
	s.Sim().SetGrains(nil)
	s.SetTime(at(50, 0), at(50, 0))
	img := paint(s, cols, rows)
	pw, ph := cols*cellW, rows*cellH
	seen := map[[3]byte]bool{}
	for px := pw/2 - 40; px < pw/2+40; px++ {
		i := ((ph-2)*pw + px) * 4
		seen[[3]byte{img[i], img[i+1], img[i+2]}] = true
	}
	if len(seen) < 3 {
		t.Errorf("%d colours along the pile's bottom row, want a texture of >= 3", len(seen))
	}
}

// A falling grain is a small soft disc: lit in the middle, fainter at its rim.
func TestPixelHourglass_GrainIsSoftDisc(t *testing.T) {
	s := New(cols, rows, seed())
	s.SetTime(at(0, 1), at(0, 1)) // the pile is all but empty
	s.Sim().SetGrains([]hourglasssim.Grain{{X: 80, Y: 10}})
	img := paint(s, cols, rows)
	pw := cols * cellW
	cx, cy := int((80+0.5)*cellW/2), int(10*cellH+cellH/8)
	alpha := func(x, y int) int { return int(img[(y*pw+x)*4+3]) }
	solid := int(math.Round(pixels.MaxAlpha*255)) - 2 // the export's opaque, give or take rounding
	if alpha(cx, cy) < solid {
		t.Errorf("grain centre alpha %d, want >= %d", alpha(cx, cy), solid)
	}
	soft := false
	for d := 1; d < cellW; d++ {
		if a := alpha(cx+d, cy); a > 0 && a < solid/2 {
			soft = true
		}
	}
	if !soft {
		t.Error("the grain has no soft rim")
	}
	if n := lit(img) - litRows(img, s.Sim().MaxRows()); n > 2*cellW*cellW {
		t.Errorf("grain lights %d pixels, want a tiny disc", n)
	}
}
