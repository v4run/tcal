package sky

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	skysim "github.com/v4run/tcal/internal/sim/sky"
	smoothsky "github.com/v4run/tcal/internal/smooth/sky"
)

const (
	cols, rows   = 80, 24
	cellW, cellH = 8, 16
	dt           = 33 * time.Millisecond
)

var emptyBox = scene.Box{Y0: -1, Y1: -1}

func seed() *rand.Rand { return rand.New(rand.NewPCG(1, 2)) }

// at is hh:mm on a fixed local day.
func at(h, m int) time.Time { return time.Date(2026, time.December, 13, h, m, 0, 0, time.Local) }

var noon = at(12, 0)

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

// litIn counts the lit pixels in the pixel rectangle [x0,x1)×[y0,y1) of a
// w-pixel-wide image.
func litIn(img []byte, w, x0, y0, x1, y1 int) int {
	h := len(img) / 4 / w
	n := 0
	for y := max(y0, 0); y < min(y1, h); y++ {
		for x := max(x0, 0); x < min(x1, w); x++ {
			if img[(y*w+x)*4+3] > 0 {
				n++
			}
		}
	}
	return n
}

// strongIn counts the nearly opaque pixels in the pixel rectangle.
func strongIn(img []byte, w, x0, y0, x1, y1 int) int {
	h := len(img) / 4 / w
	n := 0
	for y := max(y0, 0); y < min(y1, h); y++ {
		for x := max(x0, 0); x < min(x1, w); x++ {
			if img[(y*w+x)*4+3] >= 150 {
				n++
			}
		}
	}
	return n
}

// lumaIn is the mean of alpha times luma over the pixel rectangle.
func lumaIn(img []byte, w, x0, y0, x1, y1 int) float64 {
	var sum float64
	n := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			p := img[(y*w+x)*4:][:4]
			luma := (0.2126*float64(p[0]) + 0.7152*float64(p[1]) + 0.0722*float64(p[2])) / 255
			sum += luma * float64(p[3]) / 255
			n++
		}
	}
	return sum / float64(max(n, 1))
}

// sunRect is the pixel rectangle around the sun's disc, halo and rays.
func sunRect(s *Scene) (x0, y0, x1, y1 int) {
	cx, cy := s.Sim().SunCentre()
	px, py := cx*cellW/2, cy*cellH/4
	const r = 14 // dots, past the halo
	return px - r*cellW/2, py - r*cellH/4, px + r*cellW/2, py + r*cellH/4
}

// moonRect is the pixel rectangle of the moon's bounding square.
func moonRect(s *Scene) (x0, y0, x1, y1 int) {
	mx, my := s.Sim().MoonOrigin()
	return mx * cellW / 2, my * cellH / 4, (mx + skysim.MoonDots) * cellW / 2, (my + skysim.MoonDots) * cellH / 4
}

func TestPixelSky_Paints(t *testing.T) {
	for _, now := range []time.Time{noon, at(23, 0)} {
		s := New(cols, rows, seed())
		s.SetTime(now, now)
		steps(s, 3*time.Second)
		if !s.Painting() {
			t.Fatal("Painting() = false")
		}
		if n := lit(paint(s, cols, rows)); n < 50 {
			t.Errorf("%v: %d lit pixels, want >= 50", now, n)
		}
	}
}

func TestPixelSky_ZeroAndTiny(t *testing.T) {
	for _, sz := range [][2]int{{0, 0}, {1, 1}, {3, 2}} {
		for _, now := range []time.Time{noon, at(23, 0)} {
			s := New(cols, rows, seed())
			s.SetTime(now, now)
			s.Resize(sz[0], sz[1])
			s.Step(time.Second)
			img := paint(s, sz[0], sz[1])
			// Smooth sky draws nothing below the upper third, which has no
			// rows at all on a screen under 3 rows tall: every size here.
			if n := lit(img); n != 0 {
				t.Errorf("%v at %v: %d lit pixels, want none", sz, now, n)
			}
		}
	}
}

func TestPixelSky_NoTimeNoPaint(t *testing.T) {
	s := New(cols, rows, seed())
	steps(s, time.Second)
	// Smooth sky draws nothing until the first SetTime.
	if n := lit(paint(s, cols, rows)); n != 0 {
		t.Errorf("%d lit pixels before SetTime, want none", n)
	}
}

func TestPixelSky_LongStep(t *testing.T) {
	s := New(cols, rows, seed())
	s.SetTime(noon, noon)
	s.Step(time.Minute)
	if n := lit(paint(s, cols, rows)); n < 50 {
		t.Errorf("%d lit pixels after a minute's step, want >= 50", n)
	}
}

func TestPixelSky_SmoothContinues(t *testing.T) {
	s := New(cols, rows, seed())
	s.SetTime(noon, noon)
	steps(s, time.Second)
	sm, ok := s.Smooth().(*smoothsky.Scene)
	if !ok {
		t.Fatalf("Smooth() is %T, want *smoothsky.Scene", s.Smooth())
	}
	if sm.Sim() != s.Sim() {
		t.Fatal("Smooth() draws a different sim")
	}
	before := s.Sim().Seconds()
	for range 10 {
		sm.Step(dt)
	}
	if s.Sim().Seconds() <= before {
		t.Fatal("stepping Smooth() did not advance the sim")
	}
	ref := smoothsky.NewFrom(s.Sim())
	for y := range rows {
		for x := range cols {
			if g, w := sm.Glyph(x, y, emptyBox), ref.Glyph(x, y, emptyBox); g != w {
				t.Fatalf("cell %d,%d is %q, want %q", x, y, g, w)
			}
		}
	}
}

func TestPixelSky_SunInUpperThird(t *testing.T) {
	s := New(cols, rows, seed())
	s.SetTime(noon, noon)
	steps(s, time.Second)
	img := paint(s, cols, rows)
	w, h := cols*cellW, rows*cellH
	x0, y0, x1, y1 := sunRect(s)
	if litIn(img, w, x0, y0, x1, y1) == 0 {
		t.Fatal("no sun painted at noon")
	}
	if n := litIn(img, w, x0, h/3, x1, y1); n != 0 {
		t.Errorf("%d sun pixels at or below y = %d, want none", n, h/3)
	}
}

// TestPixelSky_StaysInUpperThird checks every hour, at a few sizes, as
// smooth clips everything to the upper third.
func TestPixelSky_StaysInUpperThird(t *testing.T) {
	for _, sz := range [][2]int{{cols, rows}, {200, 60}, {40, 9}, {30, 4}} {
		for hr := range 24 {
			for _, m := range []int{0, 30} {
				now := at(hr, m)
				s := New(sz[0], sz[1], seed())
				s.SetTime(now, now)
				steps(s, 2*time.Second)
				img := paint(s, sz[0], sz[1])
				w, h := sz[0]*cellW, sz[1]*cellH
				limit := s.Sim().Limit() * cellH / 4
				if limit > h/3+cellH {
					t.Fatalf("limit %d past a third of %d", limit, h)
				}
				if n := litIn(img, w, 0, limit, w, h); n != 0 {
					t.Fatalf("%v at %v: %d lit pixels at or below y = %d", sz, now, n, limit)
				}
			}
		}
	}
}

// moonDate finds a night whose moon phase lies in (lo, hi).
func moonDate(t *testing.T, lo, hi float64) time.Time {
	d := at(23, 0)
	for range 60 {
		if p := skysim.MoonPhase(d); p > lo && p < hi {
			t.Logf("%v: phase %.3f", d, p)
			return d
		}
		d = d.AddDate(0, 0, 1)
	}
	t.Fatalf("no date with phase in (%v, %v)", lo, hi)
	return d
}

func TestPixelSky_MoonPhaseSide(t *testing.T) {
	for _, tc := range []struct {
		name     string
		lo, hi   float64
		rightLit bool
	}{
		{"waxing", 0.1, 0.4, true},
		{"waning", 0.6, 0.9, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := moonDate(t, tc.lo, tc.hi)
			s := New(cols, rows, seed())
			s.SetTime(now, now)
			steps(s, time.Second)
			img := paint(s, cols, rows)
			x0, y0, x1, y1 := moonRect(s)
			mid := (x0 + x1) / 2
			l := lumaIn(img, cols*cellW, x0, y0, mid, y1)
			r := lumaIn(img, cols*cellW, mid, y0, x1, y1)
			t.Logf("left %.4f right %.4f", l, r)
			if tc.rightLit != (r > l) {
				t.Errorf("left %.4f, right %.4f; want the %s half brighter", l, r, map[bool]string{true: "right", false: "left"}[tc.rightLit])
			}
		})
	}
}

func TestPixelSky_DayToNight(t *testing.T) {
	s := New(cols, rows, seed())
	w := cols * cellW
	// 17:00 is still day: the sun is up and there is no moon.
	day := at(17, 0)
	s.SetTime(day, day)
	steps(s, time.Second)
	if !skysim.IsDay(s.Sim().Now()) {
		t.Fatal("17:00 is not day")
	}
	dayImg := paint(s, cols, rows)
	sx0, sy0, sx1, sy1 := sunRect(s)
	if litIn(dayImg, w, sx0, sy0, sx1, sy1) == 0 {
		t.Fatal("no sun at 17:00")
	}
	// From 18:00 the same scene is night: the moon rises, and by 23:00
	// it is well up with no sun where the sun was.
	for _, now := range []time.Time{at(18, 0), at(23, 0)} {
		s.SetTime(now, now)
		steps(s, time.Second)
		if skysim.IsDay(s.Sim().Now()) {
			t.Fatalf("%v is day", now)
		}
	}
	img := paint(s, cols, rows)
	mx0, my0, mx1, my1 := moonRect(s)
	if litIn(img, w, mx0, my0, mx1, my1) == 0 {
		t.Error("no moon at 23:00")
	}
	if mx1 > sx0 {
		t.Fatalf("moon at x %d..%d overlaps the sun's old place from x %d", mx0, mx1, sx0)
	}
	// Stars may sit where the sun was, but nothing as bright as the
	// sun's disc, which alone covers hundreds of strong pixels.
	if n, d := strongIn(img, w, sx0, sy0, sx1, sy1), strongIn(dayImg, w, sx0, sy0, sx1, sy1); n*10 > d {
		t.Errorf("%d strong pixels where the sun was at night, %d by day; want only stars", n, d)
	}
}

// TestPixelSky_CloudRimNearSun checks the warm rim: a cloud near the sun is
// redder on the side facing it than a cloud far away.
func TestPixelSky_CloudRimNearSun(t *testing.T) {
	sun := [2]float64{100, 40}
	near := cloudRim(sun, [2]float64{120, 40})
	far := cloudRim(sun, [2]float64{400, 40})
	if near <= far {
		t.Errorf("rim strength near %.3f, far %.3f; want near stronger", near, far)
	}
	if far != 0 {
		t.Errorf("rim strength far away %.3f, want 0", far)
	}
}

// bbox is the bounding box of the pixels of a w-pixel-wide image whose
// alpha is at least floor.
func bbox(img []byte, w int, floor byte) (x0, y0, x1, y1 int) {
	x0, y0 = w, len(img)/4/w
	for i := 3; i < len(img); i += 4 {
		if img[i] >= floor {
			x, y := (i/4)%w, (i/4)/w
			x0, y0 = min(x0, x), min(y0, y)
			x1, y1 = max(x1, x+1), max(y1, y+1)
		}
	}
	return x0, y0, x1, y1
}

// TestPixelSky_SunRoundOnTallCells checks that on cells taller than 1:2
// (15×38, as some terminals have) the sun is round, not an upright oval:
// its disc and its whole lit extent, halo and rays included, are about as
// tall as they are wide.
func TestPixelSky_SunRoundOnTallCells(t *testing.T) {
	const cols, rows = 120, 45
	const cw, ch = 8, 8 * 38.0 / 15
	s := New(cols, rows, seed())
	s.SetTime(noon, noon)
	steps(s, time.Second)
	s.Sim().ClearClouds()
	var c pixels.Canvas
	c.Reset(cols, rows, cw, ch)
	s.Paint(&c, emptyBox)
	w, _ := c.Size()
	img := c.Export(nil, pixels.Mask{})
	for _, tc := range []struct {
		name  string
		floor byte
	}{{"disc", 150}, {"lit", 1}} {
		x0, y0, x1, y1 := bbox(img, w, tc.floor)
		bw, bh := float64(x1-x0), float64(y1-y0)
		if bw <= 0 || bh <= 0 {
			t.Fatalf("%s: nothing painted", tc.name)
		}
		t.Logf("%s: %v×%v px", tc.name, bw, bh)
		if r := bh / bw; r < 0.9 || r > 1.1 {
			t.Errorf("%s: %v×%v px, height/width %.2f, want within 10%% of 1", tc.name, bw, bh, r)
		}
	}
}
