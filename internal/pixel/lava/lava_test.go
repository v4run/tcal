package lava

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	lavasim "github.com/v4run/tcal/internal/sim/lava"
	smoothlava "github.com/v4run/tcal/internal/smooth/lava"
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

// lone returns a scene whose only blob sits still at (x, y) cells with
// radius r rows.
func lone(x, y, r float64) *Scene {
	s := New(cols, rows, seed())
	s.Sim().SetBlobs([]lavasim.Blob{{X: x, Y: y, R: r}})
	return s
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

func TestPixelLava_Paints(t *testing.T) {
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

func TestPixelLava_ZeroAndTiny(t *testing.T) {
	for _, sz := range [][2]int{{0, 0}, {1, 1}, {3, 2}} {
		s := New(cols, rows, seed())
		s.Resize(sz[0], sz[1])
		s.Step(time.Second)
		img := paint(s, sz[0], sz[1])
		// Smooth lava draws nothing only when the screen has no cells: any
		// cell at all gets blobs at least a row across, which light it.
		if sz[0] == 0 || sz[1] == 0 {
			if n := lit(img); n != 0 {
				t.Errorf("%v: %d lit pixels, want none", sz, n)
			}
		}
	}
}

func TestPixelLava_LongStep(t *testing.T) {
	s := New(cols, rows, seed())
	s.Step(time.Minute)
	if n := lit(paint(s, cols, rows)); n < 50 {
		t.Errorf("%d lit pixels after a minute's step, want >= 50", n)
	}
}

func TestPixelLava_SmoothContinues(t *testing.T) {
	s := New(cols, rows, seed())
	steps(s, time.Second)
	sm, ok := s.Smooth().(*smoothlava.Scene)
	if !ok {
		t.Fatalf("Smooth() is %T, want *smoothlava.Scene", s.Smooth())
	}
	if sm.Sim() != s.Sim() {
		t.Fatal("Smooth() draws a different sim")
	}
	before := slices.Clone(s.Sim().Blobs())
	for range 10 {
		sm.Step(dt)
	}
	if slices.Equal(before, s.Sim().Blobs()) {
		t.Fatal("stepping Smooth() did not advance the sim")
	}
	ref := smoothlava.NewFrom(s.Sim())
	for y := range rows {
		for x := range cols {
			if g, w := sm.Glyph(x, y, emptyBox), ref.Glyph(x, y, emptyBox); g != w {
				t.Fatalf("cell %d,%d is %q, want %q", x, y, g, w)
			}
		}
	}
}

// The per-pixel field is the sim's own field, sampled at pixel centres,
// wherever no blob is fading out near its reach.
func TestPixelLava_FieldMatchesSim(t *testing.T) {
	s := New(cols, rows, seed())
	steps(s, 2*time.Second)
	paint(s, cols, rows)
	pw := cols * cellW
	n := 0
	for py := 0; py < rows*cellH; py += 7 {
		for px := 0; px < pw; px += 5 {
			if s.lo[py] > px || px >= s.hi[py] {
				continue // outside every blob's reach: never sampled
			}
			xd := (float64(px) + 0.5) / cellW * 2
			yd := (float64(py) + 0.5) / cellH * 4
			fading := false
			for _, b := range s.Sim().Blobs() {
				d := math.Hypot((xd/2-b.X)/lavasim.Aspect, yd/4-b.Y) / b.R
				fading = fading || (d > fadeFrom && d < lavasim.Reach)
			}
			if fading {
				continue
			}
			n++
			got, want := s.field[py*pw+px], s.Sim().Field(xd, yd)
			if math.Abs(float64(got-want)) > 1e-4*max(1, float64(want)) {
				t.Fatalf("field at pixel %d,%d = %v, want %v", px, py, got, want)
			}
		}
	}
	if n < 100 {
		t.Fatalf("only %d pixels compared", n)
	}
}

// Where two blobs' fields overlap, the field has no step where one of them
// stops reaching: the sim's cut-off would show as a sharp seam.
func TestPixelLava_NoSeams(t *testing.T) {
	s := New(cols, rows, seed())
	s.Sim().SetBlobs([]lavasim.Blob{{X: 20, Y: 10, R: 3}, {X: 33, Y: 9, R: 2.5}})
	paint(s, cols, rows)
	// Along row 13, blob 0's reach ends near column 30 and blob 1's near
	// column 27, while both stay at least a radius away.
	pw, py := cols*cellW, 13*cellH
	row := s.field[py*pw : (py+1)*pw]
	for px := 20 * cellW; px < 40*cellW; px++ {
		if d := math.Abs(float64(row[px+1] - row[px])); d > 0.1 {
			t.Fatalf("field steps by %.3f between x %d and %d", d, px, px+1)
		}
	}
}

func TestPixelLava_EdgeIsSoft(t *testing.T) {
	s := lone(40, 12, 3)
	img := paint(s, cols, rows)
	py := 12 * cellH
	line := make([]int, cols*cellW)
	for px := range line {
		line[px] = alphaAt(img, px, py)
	}
	peak := slices.Max(line)
	first := slices.IndexFunc(line, func(a int) bool { return a > 0 })
	top := slices.Index(line, peak)
	if first < 0 || peak == 0 {
		t.Fatal("the blob is unpainted")
	}
	if top-first < 3 {
		t.Errorf("alpha rises from 0 to its peak %d over %d pixels (x %d..%d), want >= 3", peak, top-first, first, top)
	}
	// Rising, never falling, on the way in.
	for px := first; px < top; px++ {
		if line[px+1] < line[px] {
			t.Fatalf("alpha falls from %d to %d at x %d on the way in", line[px], line[px+1], px)
		}
	}
	// No single step does all the work at the edge itself: the blob's
	// edge lies at 6 columns (3 rows at aspect 2) left of the centre.
	edge := (40 - 6) * cellW
	for px := edge - 1; px <= edge; px++ {
		if d := line[px+1] - line[px]; d > peak/2 {
			t.Errorf("alpha jumps by %d of %d at x %d", d, peak, px)
		}
	}
}

func TestPixelLava_GlowOutside(t *testing.T) {
	s := lone(40, 12, 3)
	img := paint(s, cols, rows)
	// The edge is 3 rows (48 px) above and below the centre at y 192.
	cx := 40 * cellW
	inside := regionAlpha(img, cx-16, 12*cellH-16, cx+16, 12*cellH+16)
	top := 12*cellH - 3*cellH
	outside := regionAlpha(img, cx-16, top-10, cx+16, top-4)
	if outside <= 0 {
		t.Errorf("mean alpha just outside the edge is %v, want a glow", outside)
	}
	if outside >= inside {
		t.Errorf("mean alpha just outside %v >= inside %v, want the glow fainter", outside, inside)
	}
	// And it fades: well away from the blob there is nothing.
	if far := regionAlpha(img, cx-16, 0, cx+16, 4); far != 0 {
		t.Errorf("mean alpha far above the blob is %v, want 0", far)
	}
}

// TestPixelLava_EdgeIsotropicOnTallCells checks that on cells taller than
// 1:2 (15×38, as some terminals have) the soft edge and glow are as wide
// in pixels across a blob as they are up and down it.
func TestPixelLava_EdgeIsotropicOnTallCells(t *testing.T) {
	const cw, ch = 8, 8 * 38.0 / 15
	s := lone(40, 12, 3)
	var c pixels.Canvas
	c.Reset(cols, rows, cw, ch)
	s.Paint(&c, emptyBox)
	pw, _ := c.Size()
	img := c.Export(nil, pixels.Mask{})
	at := func(x, y int) int { return int(img[(y*pw+x)*4+3]) }
	_, cellH := c.Cell()
	cx, cy := int(40*cw), int(12*cellH)
	// ramp is how many pixels the alpha takes, coming in from outside along
	// a line toward the centre, to go from 0 to its peak.
	ramp := func(n int, a func(i int) int) int {
		peak, first, top := 0, -1, 0
		for i := 0; i < n; i++ {
			v := a(i)
			if v > 0 && first < 0 {
				first = i
			}
			if v > peak {
				peak, top = v, i
			}
		}
		if first < 0 {
			t.Fatal("the blob is unpainted")
		}
		return top - first
	}
	across := ramp(cx, func(i int) int { return at(i, cy) })
	down := ramp(cy, func(i int) int { return at(cx, i) })
	t.Logf("ramp across %d px, down %d px", across, down)
	if r := float64(across) / float64(down); r < 0.85 || r > 1.15 {
		t.Errorf("edge ramp across %d px, down %d px; want within 15%%", across, down)
	}
}
