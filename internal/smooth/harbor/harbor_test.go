package harbor

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/v4run/tcal/internal/scene"
	harborsim "github.com/v4run/tcal/internal/sim/harbor"
)

const dt = 33 * time.Millisecond

var noBox = scene.Box{Y0: -1, Y1: -1}

func newTest(w, h int, seed uint64) *Scene {
	return New(w, h, rand.New(rand.NewPCG(seed, seed^0x9e37)))
}

// lowBox is a calendar box whose bottom sits well clear of the strip.
func lowBox(h int) scene.Box { return scene.Box{X0: 20, X1: 60, Y0: 1, Y1: h - Height - 1} }

// lit reports whether strip dot (dx, dy) is plotted.
func lit(s *Scene, dx, dy int) bool {
	g := s.canvas.Glyph(dx/2, dy/4)
	if g < 0x2800 || g > 0x28ff {
		return false
	}
	return (g-0x2800)&rune([4][2]int{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}[dy&3][dx&1]) != 0
}

// leftmost returns the leftmost plotted dot column in strip dot row dy, or -1.
func leftmost(s *Scene, dy int) int {
	w, _ := s.Sim().Size()
	for dx := 0; dx < w*2; dx++ {
		if lit(s, dx, dy) {
			return dx
		}
	}
	return -1
}

func TestHarbor_ShipGlides(t *testing.T) {
	const v, x0 = 6.5, 30.0
	for _, dir := range []int{1, -1} {
		s := newTest(120, 30, 1)
		s.Sim().Sail(dir, v, x0)
		s.Step(0)
		prev := leftmost(s, deckRow)
		for i := 1; i <= 100; i++ {
			s.Step(dt)
			tt := float64(i) * dt.Seconds()
			want := int(math.Floor(2 * (x0 + float64(dir)*v*tt)))
			got := leftmost(s, deckRow)
			if d := got - want; d < -1 || d > 1 {
				t.Fatalf("dir %d step %d: deck starts at dot %d, ideal %d", dir, i, got, want)
			}
			if (got-prev)*dir < 0 || abs(got-prev) > int(math.Ceil(v*0.033*2))+1 {
				t.Fatalf("dir %d step %d: jumped %d -> %d", dir, i, prev, got)
			}
			prev = got
		}
	}
}

func TestHarbor_HidesWhenNoRoom(t *testing.T) {
	const w, h = 100, 30
	s := newTest(w, h, 2)
	for len(s.Sim().Ships()) == 0 {
		s.Step(dt)
	}
	s.Step(time.Second)
	touching := scene.Box{X0: 20, X1: 60, Y0: 2, Y1: h - Height}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if r := s.Glyph(x, y, touching); r != 0 {
				t.Fatalf("drew %q at (%d,%d) with the box in the strip", r, x, y)
			}
		}
	}
	// With room, the strip shows: water across the bottom row.
	for x := 0; x < w; x++ {
		if s.Glyph(x, h-1, lowBox(h)) == 0 {
			t.Fatalf("no water at column %d", x)
		}
	}
	n := newTest(MinWidth-1, 30, 3)
	n.Step(dt)
	for x := 0; x < MinWidth-1; x++ {
		if r := n.Glyph(x, 29, noBox); r != 0 {
			t.Fatalf("drew %q on a narrow screen", r)
		}
	}
}

// Only the strip is drawn; the deck and hull are hull-coloured, the bridge
// sail-coloured and the bottom row water.
func TestHarbor_StripAndPalette(t *testing.T) {
	const w, h = 120, 30
	s := newTest(w, h, 4)
	s.Sim().Sail(1, 5, 40)
	s.Step(0)
	b := lowBox(h)
	saw := map[scene.RGB]bool{}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r := s.Glyph(x, y, b)
			if r == 0 {
				continue
			}
			if y < h-Height {
				t.Fatalf("glyph %q above the strip at (%d,%d)", r, x, y)
			}
			if ansi.StringWidth(string(r)) != 1 {
				t.Fatalf("glyph %q is not single width", r)
			}
			saw[s.RGB(x, y, b)] = true
		}
	}
	for _, c := range []scene.RGB{hullCol, sailCol, waterCol} {
		if !saw[c] {
			t.Errorf("colour %v not drawn", c)
		}
	}
	if c := s.RGB(41, h-Height+3, b); c != hullCol {
		t.Errorf("deck cell is %v, want hull %v", c, hullCol)
	}
	if c := s.RGB(41, h-1, b); c != waterCol {
		t.Errorf("water cell is %v, want %v", c, waterCol)
	}
}

func TestHarbor_ResizeAnySize(t *testing.T) {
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

func TestHarbor_Interface(t *testing.T) {
	s := newTest(80, 24, 6)
	if s.Interval() != dt {
		t.Fatal("interval")
	}
	s.Tick()
	s.Step(-time.Second)
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// The sim decides each ship's width and cargo from its own size table; the
// art built from them must fill exactly that width, with the hull's stern
// wall at the left (right for a ship sailing left).
func TestHarbor_SimKnowsShipSizes(t *testing.T) {
	if got := harborsim.SmallWidths(); len(got) != 2 || got[0] != 9 || got[1] != 11 {
		t.Fatalf("small widths %v", got)
	}
	s := newTest(120, 30, 7)
	for range 200 {
		for _, dir := range []int{1, -1} {
			sh := s.Sim().Sail(dir, 5, 40)
			art := buildArt(sh)
			lo, hi, top, bot := 1<<30, -1, 1<<30, -1
			for _, p := range art {
				lo, hi = min(lo, p.dx), max(hi, p.dx)
				top, bot = min(top, p.dy), max(bot, p.dy)
			}
			if lo != 0 || hi != sh.W-1 {
				t.Fatalf("dir %d: art spans dots %d..%d, sim says width %d", dir, lo, hi, sh.W)
			}
			if top != 0 || bot != hullBot {
				t.Fatalf("art spans rows %d..%d, want 0..%d", top, bot, hullBot)
			}
			for _, c := range sh.Cargo {
				if c.X+c.W > sh.W || c.Y < 0 || c.Y+c.H > deckRow {
					t.Fatalf("container %+v outside ship of width %d", c, sh.W)
				}
			}
		}
	}
}

// A scene from NewFrom draws the sim but leaves stepping to its owner until
// Own is called.
func TestHarbor_NewFromAndOwn(t *testing.T) {
	sim := harborsim.New(100, 30, rand.New(rand.NewPCG(1, 2)))
	s := NewFrom(sim)
	if s.Sim() != sim {
		t.Fatal("Sim is not the shared sim")
	}
	for range 400 {
		s.Step(dt)
	}
	if len(sim.Ships()) != 0 || sim.T() != 0 {
		t.Fatal("a NewFrom scene stepped the sim")
	}
	s.Own()
	for range 400 {
		s.Step(dt)
	}
	if sim.T() == 0 {
		t.Fatal("an owning scene did not step the sim")
	}
}
