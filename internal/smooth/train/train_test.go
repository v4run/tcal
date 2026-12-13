package train

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/v4run/tcal/internal/scene"
	trainsim "github.com/v4run/tcal/internal/sim/train"
)

const dt = 33 * time.Millisecond

var noBox = scene.Box{Y0: -1, Y1: -1}

func newTest(w, h int, seed uint64) *Scene {
	return New(w, h, rand.New(rand.NewPCG(seed, seed^0x9e37)))
}

func lowBox(h int) scene.Box { return scene.Box{X0: 20, X1: 60, Y0: 1, Y1: h - Height - 1} }

// lit reports whether strip dot (dx, dy) is plotted.
func lit(s *Scene, dx, dy int) bool {
	g := s.canvas.Glyph(dx/2, dy/4)
	if g < 0x2800 || g > 0x28ff {
		return false
	}
	return (g-0x2800)&rune([4][2]int{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}[dy&3][dx&1]) != 0
}

func leftmost(s *Scene, dy int) int {
	w, _ := s.Sim().Size()
	for dx := 0; dx < w*2; dx++ {
		if lit(s, dx, dy) {
			return dx
		}
	}
	return -1
}

// artLeft is the smallest dot offset of the train art in strip dot row dy.
func artLeft(s *Scene, dy int) int {
	m := math.MaxInt
	for _, p := range s.art {
		if p.dy == dy {
			m = min(m, p.dx)
		}
	}
	return m
}

func TestTrain_Glides(t *testing.T) {
	const x0 = 40.0
	const row = 12 // the frame under the car bodies
	for _, dir := range []int{1, -1} {
		s := newTest(160, 30, 1)
		s.Sim().Depart(dir)
		s.Sim().HoldTrains()
		s.Sim().SetX(x0)
		s.Step(0)
		off := artLeft(s, row)
		for i := 1; i <= 100; i++ {
			s.Step(dt)
			tt := float64(i) * dt.Seconds()
			want := int(math.Floor(2*(x0+float64(dir)*speed*tt))) + off
			got := leftmost(s, row)
			if d := got - want; d < -1 || d > 1 {
				t.Fatalf("dir %d step %d: train starts at dot %d, ideal %d", dir, i, got, want)
			}
		}
	}
}

// Classic rolls one column per 100 ms tick.
func TestTrain_SpeedMatchesClassic(t *testing.T) {
	if speed != 10 || trainsim.Speed != 10 {
		t.Fatalf("speed %v cols/s, want 10", speed)
	}
}

// Smoke puffs rise from the chimney, fade as they age and stay on the
// smoke row.
func TestTrain_SmokeRisesAndFades(t *testing.T) {
	s := newTest(160, 30, 2)
	s.Sim().Depart(1)
	s.Sim().HoldTrains()
	s.Sim().SetX(40)
	for range 30 {
		s.Step(dt)
	}
	if len(s.Sim().Puffs()) == 0 {
		t.Fatal("no smoke")
	}
	type seen struct{ y, age float64 }
	before := map[*trainsim.Puff]seen{}
	for _, p := range s.Sim().Puffs() {
		before[p] = seen{p.Y, p.Age}
		if p.Y < 0 || p.Y >= 1 {
			t.Fatalf("puff at row %v, want the smoke row", p.Y)
		}
	}
	s.Step(dt)
	for _, p := range s.Sim().Puffs() {
		if b, ok := before[p]; ok && p.Y >= b.y {
			t.Fatalf("puff did not rise: %v -> %v", b.y, p.Y)
		}
	}
	young, old := smokeColour(0), smokeColour(1)
	lum := func(c scene.RGB) int { return int(c.R) + int(c.G) + int(c.B) }
	if lum(old) >= lum(young) {
		t.Fatalf("smoke does not fade: %v -> %v", young, old)
	}
}

// A train arrives within 3 s, rolls off, and the track then waits 60-240 s.
func TestTrain_PassesAndTrackEmpties(t *testing.T) {
	const w, h = 80, 24
	for seed := uint64(0); seed < 10; seed++ {
		s := newTest(w, h, seed)
		n := 0
		for !s.Passing() {
			s.Step(dt)
			n++
		}
		if el := time.Duration(n) * dt; el > trainsim.FirstWait+dt {
			t.Fatalf("seed %d: first train after %v", seed, el)
		}
		if wait := s.Sim().Wait(); wait < trainsim.MinWait.Seconds() || wait >= (trainsim.MinWait+trainsim.WaitSpread).Seconds() {
			t.Fatalf("seed %d: next wait %v s", seed, wait)
		}
		sawBody := false
		for s.Passing() {
			s.Step(dt)
			for x := 0; x < w; x++ {
				if s.Glyph(x, h-3, lowBox(h)) != 0 {
					sawBody = true
				}
			}
		}
		if !sawBody {
			t.Fatalf("seed %d: train never drawn", seed)
		}
		for range 10 {
			s.Step(dt)
		}
		for y := h - Height; y < h-1; y++ {
			for x := 0; x < w; x++ {
				if r := s.Glyph(x, y, lowBox(h)); r != 0 && len(s.Sim().Puffs()) == 0 {
					t.Fatalf("seed %d: %q left at (%d,%d) after the train", seed, r, x, y)
				}
			}
		}
		for x := 0; x < w; x++ {
			if s.Glyph(x, h-1, lowBox(h)) == 0 {
				t.Fatalf("seed %d: no rail at column %d", seed, x)
			}
		}
	}
}

func TestTrain_HidesWhenNoRoom(t *testing.T) {
	const w, h = 100, 30
	s := newTest(w, h, 3)
	s.Sim().Depart(1)
	s.Sim().SetX(30)
	s.Step(dt)
	touching := scene.Box{X0: 20, X1: 60, Y0: 2, Y1: h - Height}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if r := s.Glyph(x, y, touching); r != 0 {
				t.Fatalf("drew %q at (%d,%d) with the box in the strip", r, x, y)
			}
		}
	}
	if s.Glyph(31, h-3, lowBox(h)) == 0 {
		t.Fatal("train not drawn with room")
	}
	n := newTest(MinWidth-1, 30, 3)
	n.Step(dt)
	for x := 0; x < MinWidth-1; x++ {
		if r := n.Glyph(x, 29, noBox); r != 0 {
			t.Fatalf("drew %q on a narrow screen", r)
		}
	}
}

func TestTrain_StripAndGlyphs(t *testing.T) {
	const w, h = 160, 30
	s := newTest(w, h, 4)
	for seed := range 20 {
		s.Sim().Depart(1 - 2*(seed%2))
		s.Sim().SetX(10)
		s.Step(dt)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				r := s.Glyph(x, y, lowBox(h))
				if r == 0 {
					continue
				}
				if y < h-Height {
					t.Fatalf("glyph %q above the strip at (%d,%d)", r, x, y)
				}
				if ansi.StringWidth(string(r)) != 1 {
					t.Fatalf("glyph %q not single width", r)
				}
			}
		}
	}
	if c := s.RGB(0, h-1, lowBox(h)); c != railCol {
		t.Errorf("rail is %v, want %v", c, railCol)
	}
}

func TestTrain_ResizeAnySize(t *testing.T) {
	s := newTest(0, 0, 5)
	for _, sz := range [][2]int{{0, 0}, {1, 1}, {3, 2}, {200, 60}, {10, 3}, {0, 50}, {-1, -1}, {80, 24}} {
		s.Resize(sz[0], sz[1])
		for range 50 {
			s.Step(100 * time.Millisecond)
		}
		for y := -1; y <= sz[1]; y++ {
			for x := -1; x <= sz[0]; x++ {
				s.Glyph(x, y, noBox)
				s.RGB(x, y, noBox)
			}
		}
	}
}

func TestTrain_Interface(t *testing.T) {
	s := newTest(80, 24, 6)
	if s.Interval() != dt {
		t.Fatal("interval")
	}
	s.Tick()
	s.Step(-time.Second)
}

// The sim's car widths are the widths of the art the renderer draws.
func TestTrain_SimSizesMatchArt(t *testing.T) {
	for kind, p := range cars {
		if got, want := len(p.body[0]), trainsim.KindWidth(kind); got != want {
			t.Errorf("kind %d: art is %d dots wide, sim says %d", kind, got, want)
		}
		if len(p.body) != frameRow-bodyTop {
			t.Errorf("kind %d: art is %d rows, want %d", kind, len(p.body), frameRow-bodyTop)
		}
	}
	if got, want := len(loco.body[0]), trainsim.KindWidth(trainsim.Loco); got != want {
		t.Errorf("loco: art is %d dots wide, sim says %d", got, want)
	}
	if len(cars) != int(trainsim.Big)+1 {
		t.Errorf("%d car arts for kinds 0..%d", len(cars), trainsim.Big)
	}
	if len(boxCols) != trainsim.Paints {
		t.Errorf("%d paints, sim has %d", len(boxCols), trainsim.Paints)
	}
	// The built art fits the train's width, whichever way it faces.
	for _, dir := range []int{1, -1} {
		s := newTest(160, 30, 7)
		s.Sim().Depart(dir)
		tr := s.Sim().Train()
		lo, hi := math.MaxInt, math.MinInt
		for _, p := range buildArt(tr) {
			lo, hi = min(lo, p.dx), max(hi, p.dx)
		}
		if lo < 0 || hi > tr.W-1 || hi < tr.W-4 {
			t.Errorf("dir %d: art spans dots %d..%d, want within 0..%d", dir, lo, hi, tr.W-1)
		}
	}
}

func TestTrain_NewFromDrawsOnly(t *testing.T) {
	sim := trainsim.New(100, 30, rand.New(rand.NewPCG(1, 2)))
	s := NewFrom(sim)
	if s.Sim() != sim {
		t.Fatal("Sim() is not the shared sim")
	}
	for range 100 {
		s.Step(dt)
	}
	if sim.Passing() {
		t.Fatal("a NewFrom scene stepped the sim")
	}
	s.Own()
	for !s.Passing() {
		s.Step(dt)
	}
}
