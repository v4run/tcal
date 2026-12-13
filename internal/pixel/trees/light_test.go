package trees

import (
	"testing"
	"time"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	"github.com/v4run/tcal/internal/treesim"
)

// glassAt is the pixel centre of the lamp's glass.
func glassAt(s *Scene) (x, y float64) {
	pk := s.sim.Park()
	return (pk.LampX + 0.5) * cellW / 2, (pk.LampTop + 2.4) * cellH / 4
}

// pixelAt returns the exported RGBA of pixel (x, y).
func pixelAt(img []byte, x, y float64) [4]byte {
	i := (int(y)*cols*cellW + int(x)) * 4
	return [4]byte{img[i], img[i+1], img[i+2], img[i+3]}
}

func TestPixelTrees_LampWarmsNearby(t *testing.T) {
	s := New(cols, rows, seed())
	now := day(time.October, 15)
	s.SetTime(now, now)
	c := canvas()
	s.Paint(c, box)
	pk := s.sim.Park()
	if !pk.Lamp {
		t.Fatal("no lamp at 100×30 with the box")
	}
	gx, gy := glassAt(s)
	far := 4.0 // dots from the left edge, well beyond the lamp's reach
	if l := s.lightAt(gx, gy); l <= 0.5 {
		t.Errorf("lightAt(glass) = %v, want > 0.5", l)
	}
	if l := s.lightAt(far*cellW/2, gy); l != 0 {
		t.Errorf("lightAt(far) = %v, want 0", l)
	}

	// The same leaf, falling just beside the glass and far away. Its colour
	// is a neutral grey, so the lamp's warmth shows plainly in R−B.
	grey := scene.RGB{R: 150, G: 150, B: 150}
	warmth := func(x float64) (rb int, al byte) {
		c.Clear()
		p := s.painter(c)
		l := treesim.Leaf{X: x, Y: pk.LampTop + 2, Col: grey, Rest: -1}
		s.paintLeaf(p, s.sim.Look(), 0, l, false)
		img := c.Export(nil, pixels.Mask{})
		px, py := p.mid(l.X+0.5, l.Y)
		v := pixelAt(img, px, py)
		if v[3] == 0 {
			t.Fatalf("no leaf at dot %v", x)
		}
		return int(v[0]) - int(v[2]), v[3]
	}
	nearRB, nearA := warmth(pk.LampX + 3)
	farRB, farA := warmth(far)
	if nearRB <= farRB {
		t.Errorf("near leaf R−B = %d, far = %d: want warmer near the lamp", nearRB, farRB)
	}
	if nearA < farA {
		t.Errorf("near leaf alpha %d < far %d: want brighter near the lamp", nearA, farA)
	}
}

func TestPixelTrees_NoLampNoLight(t *testing.T) {
	s := New(cols, rows, seed())
	now := day(time.October, 15)
	s.SetTime(now, now)
	b := scene.Box{X0: 35, X1: 65, Y0: 4, Y1: 27}
	c := canvas()
	s.Paint(c, b)
	if s.sim.Park().Lamp {
		t.Fatal("the lamp fits with the box at row 27")
	}
	for y := 0.0; y < rows*cellH; y += 3 {
		for x := 0.0; x < cols*cellW; x += 3 {
			if l := s.lightAt(x, y); l != 0 {
				t.Fatalf("lightAt(%v, %v) = %v with no lamp", x, y, l)
			}
		}
	}
}

// litNear sums the alpha of the pixels within r pixels of (x, y): how much
// is painted there. (A count of painted pixels saturates beside the lamp,
// whose glow reaches every pixel around it.)
func litNear(img []byte, x, y, r float64) int {
	n := 0
	for py := max(0, int(y-r)); py < min(rows*cellH, int(y+r)); py++ {
		for px := max(0, int(x-r)); px < min(cols*cellW, int(x+r)); px++ {
			n += int(img[(py*cols*cellW+px)*4+3])
		}
	}
	return n
}

// christmasPair paints the same scene at Christmas, once with events on and
// once with them off, and returns both exports and the evented scene.
func christmasPair(t *testing.T, b scene.Box) (xmas, plain []byte, s *Scene) {
	t.Helper()
	now := during(t, events.Christmas)
	var out [2][]byte
	var scenes [2]*Scene
	for i, on := range []bool{true, false} {
		sc := New(cols, rows, seed())
		if on {
			sc.EnableEvents(nil)
		}
		sc.SetTime(now, now)
		c := canvas()
		sc.Paint(c, b)
		for range 30 {
			sc.Step(dt)
		}
		c.Clear()
		sc.Paint(c, b)
		out[i], scenes[i] = c.Export(nil, pixels.Mask{}), sc
	}
	if !scenes[0].sim.Celebrating(events.Christmas) {
		t.Fatal("not celebrating Christmas")
	}
	return out[0], out[1], scenes[0]
}

func TestPixelTrees_ChristmasPaintsLightsAndStar(t *testing.T) {
	xmas, plain, s := christmasPair(t, box)
	const r = 2 * cellW
	for i, tr := range s.sim.Trees() {
		top := s.sim.Star(tr)
		dx, dy := s.sim.Placer(tr)(top.X, top.Y+2)
		x, y := (dx+0.5)*cellW/2, (dy+0.5)*cellH/4
		if a, b := litNear(xmas, x, y, r), litNear(plain, x, y, r); a <= b {
			t.Errorf("tree %d: alpha %d near the star at Christmas, %d without", i, a, b)
		}
	}
	anchors := s.sim.Festoon()
	if len(anchors) < 2 {
		t.Fatalf("festoon anchors = %v", anchors)
	}
	for _, a := range anchors {
		x, y := (a[0]+0.5)*cellW/2, (a[1]+0.5)*cellH/4
		if n, m := litNear(xmas, x, y, r), litNear(plain, x, y, r); n <= m {
			t.Errorf("anchor %v: alpha %d at Christmas, %d without", a, n, m)
		}
	}
}

func TestPixelTrees_OneTreeNoFestoon(t *testing.T) {
	b := scene.Box{X0: 5, X1: 65, Y0: 4, Y1: 20}
	xmas, plain, s := christmasPair(t, b)
	if n := len(s.sim.Trees()); n != 1 {
		t.Fatalf("%d trees, want 1", n)
	}
	if f := s.sim.Festoon(); f != nil {
		t.Errorf("Festoon() = %v, want nil", f)
	}
	tr := s.sim.Trees()[0]
	top := s.sim.Star(tr)
	dx, dy := s.sim.Placer(tr)(top.X, top.Y+2)
	x, y := (dx+0.5)*cellW/2, (dy+0.5)*cellH/4
	if a, b := litNear(xmas, x, y, 2*cellW), litNear(plain, x, y, 2*cellW); a <= b {
		t.Errorf("alpha %d near the star at Christmas, %d without", a, b)
	}
	strands := s.sim.Strands(tr)
	if len(strands) == 0 {
		t.Fatal("no strands")
	}
	more := 0
	for _, st := range strands {
		dx, dy := s.sim.Placer(tr)(st.Twig.X, st.Twig.Y-6)
		x, y := (dx+0.5)*cellW/2, (dy+0.5)*cellH/4
		if litNear(xmas, x, y, cellW) > litNear(plain, x, y, cellW) {
			more++
		}
	}
	if more == 0 {
		t.Error("no strand adds paint")
	}
}

func TestPixelTrees_LightUnderBoxMask(t *testing.T) {
	s := New(cols, rows, seed())
	now := day(time.October, 15)
	s.SetTime(now, now)
	c := canvas()
	s.Paint(c, box)
	if !s.sim.Park().Lamp {
		t.Fatal("no lamp")
	}
	for range 60 {
		s.Step(dt)
	}
	c.Clear()
	s.Paint(c, box)
	m := pixels.Mask{Cols: cols, Rows: rows, A: make([]float32, cols*rows)}
	for y := range rows {
		for x := range cols {
			if x < box.X0 || x >= box.X1 || y < box.Y0 || y > box.Y1 {
				m.A[y*cols+x] = 1
			}
		}
	}
	img := c.Export(nil, m)
	for py := box.Y0 * cellH; py < (box.Y1+1)*cellH; py++ {
		for px := box.X0 * cellW; px < box.X1*cellW; px++ {
			if a := img[(py*cols*cellW+px)*4+3]; a != 0 {
				t.Fatalf("pixel %d,%d in the box has alpha %d", px, py, a)
			}
		}
	}
}
