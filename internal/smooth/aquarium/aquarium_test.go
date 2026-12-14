package aquarium

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/v4run/tcal/internal/scene"
	aquariumsim "github.com/v4run/tcal/internal/sim/aquarium"
)

const dt = 33 * time.Millisecond

var noBox = scene.Box{Y0: -1, Y1: -1}

func newTest(w, h int, seed uint64) *Scene {
	return New(w, h, rand.New(rand.NewPCG(seed, seed^0x9e37)))
}

// lit reports whether dot (dx, dy) is plotted.
func lit(s *Scene, dx, dy int) bool {
	g := s.canvas.Glyph(dx/2, dy/4)
	if g < 0x2800 || g > 0x28ff {
		return false
	}
	return (g-0x2800)&rune([4][2]int{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}[dy&3][dx&1]) != 0
}

// litDots returns every plotted dot.
func litDots(s *Scene) [][2]int {
	var out [][2]int
	w, h := s.sim.Size()
	for dy := 0; dy < h*4; dy++ {
		for dx := 0; dx < w*2; dx++ {
			if lit(s, dx, dy) {
				out = append(out, [2]int{dx, dy})
			}
		}
	}
	return out
}

// lone empties the tank but for one fish, with no bubbles, weeds or turns.
func (s *Scene) lone(f aquariumsim.Fish) {
	s.sim.Hold([]aquariumsim.Fish{f}, nil)
	s.sim.ClearWeeds()
}

func TestAquarium_FishGlide(t *testing.T) {
	for _, dir := range []int{1, -1} {
		s := newTest(120, 40, 1)
		const x0, base, v = 50.25, 12.0, 2.5
		f := aquariumsim.Fish{X: x0, Base: base, Dir: dir, Speed: v, Shape: 3, Period: 4, Phase: 0.3}
		s.lone(f)
		s.Step(0)
		for i := 1; i <= 100; i++ {
			s.Step(dt)
			tt := float64(i) * dt.Seconds()
			wantX := int(math.Floor(2 * (x0 + float64(dir)*v*tt)))
			wantY := int(math.Floor(4 * (base + aquariumsim.BobAmp*math.Sin(2*math.Pi*tt/f.Period+f.Phase))))
			ds := litDots(s)
			gx, gy := math.MaxInt, math.MaxInt
			for _, d := range ds {
				gx, gy = min(gx, d[0]), min(gy, d[1])
			}
			if d := gx - wantX; d < -1 || d > 1 {
				t.Fatalf("dir %d step %d: fish left at dot %d, ideal %d", dir, i, gx, wantX)
			}
			if d := gy - wantY; d < -1 || d > 1 {
				t.Fatalf("dir %d step %d: fish top at dot %d, ideal %d", dir, i, gy, wantY)
			}
		}
	}
}

// A turning fish is drawn as the mirror image of itself, in place.
func TestAquarium_FishTurnMirrored(t *testing.T) {
	for shape := range shapes {
		s := newTest(120, 40, 2)
		s.lone(aquariumsim.Fish{X: 30.25, Base: 10, Dir: 1, Speed: 2, Shape: shape, Period: 5})
		s.Step(0)
		right := litDots(s)
		x0 := int(math.Floor(2 * s.sim.Fish()[0].X))
		s.sim.Fish()[0].Turn()
		if x := s.sim.Fish()[0].X; x != 30.25 {
			t.Fatalf("shape %d: turning moved the fish to %v", shape, x)
		}
		s.Step(0)
		left := map[[2]int]bool{}
		for _, d := range litDots(s) {
			left[d] = true
		}
		w := shapes[shape].w
		if len(left) != len(right) || len(right) == 0 {
			t.Fatalf("shape %d: %d dots facing right, %d facing left", shape, len(right), len(left))
		}
		symmetric := true
		for _, d := range right {
			m := [2]int{x0 + w - 1 - (d[0] - x0), d[1]}
			if !left[m] {
				t.Fatalf("shape %d: mirror of %v (%v) not drawn", shape, d, m)
			}
			symmetric = symmetric && left[d]
		}
		if symmetric {
			t.Fatalf("shape %d: fish looks the same both ways", shape)
		}
	}
}

// A rising bubble is drawn every frame until it pops, and a burst after.
func TestAquarium_BubblesDrawn(t *testing.T) {
	s := newTest(80, 30, 4)
	s.sim.Hold(nil, []aquariumsim.Bubble{{X: 40.25, X0: 40.25, Y: 28, Speed: 2}})
	s.sim.ClearWeeds()
	for i := 1; ; i++ {
		s.Step(dt)
		if len(s.sim.Bubbles()) == 0 {
			break
		}
		if len(litDots(s)) == 0 {
			t.Fatalf("step %d: bubble not drawn", i)
		}
		if i > 1000 {
			t.Fatal("bubble never popped")
		}
	}
	if len(litDots(s)) != 0 {
		t.Fatal("dots left after the bubble went")
	}
}

func TestAquarium_SeaweedSways(t *testing.T) {
	s := newTest(80, 30, 5)
	s.sim.Hold(nil, nil)
	if len(s.sim.Weeds()) == 0 {
		t.Fatal("no seaweed")
	}
	wd := s.sim.Weeds()[0]
	w, h := s.sim.Size()
	tipRow := h*4 - wd.H*4
	tips := map[int]bool{}
	for range 100 {
		s.Step(dt)
		for dx := 0; dx < w*2; dx++ {
			if lit(s, dx, tipRow) && abs(dx-wd.X*2) < 6 {
				tips[dx] = true
			}
		}
		if !lit(s, wd.X*2, h*4-1) && !lit(s, wd.X*2+1, h*4-1) {
			t.Fatal("seaweed base moved")
		}
	}
	if len(tips) < 2 {
		t.Fatalf("seaweed tip never moved: %v", tips)
	}
}

func TestAquarium_Palette(t *testing.T) {
	if len(fishCols) != aquariumsim.Hues {
		t.Fatalf("%d fish colours, sim has %d hues", len(fishCols), aquariumsim.Hues)
	}
	s := newTest(120, 40, 7)
	allowed := map[scene.RGB]bool{bubbleCol: true, weedCol: true}
	for _, c := range fishCols {
		allowed[c] = true
	}
	for range 200 {
		s.Step(dt)
	}
	for y := 0; y < 40; y++ {
		for x := 0; x < 120; x++ {
			r := s.Glyph(x, y, noBox)
			if r == 0 {
				continue
			}
			if ansi.StringWidth(string(r)) != 1 {
				t.Fatalf("glyph %q not single width", r)
			}
			if c := s.RGB(x, y, noBox); !allowed[c] {
				t.Fatalf("(%d,%d) colour %v not in the palette", x, y, c)
			}
		}
	}
}

func TestAquarium_ResizeAnySize(t *testing.T) {
	s := newTest(0, 0, 8)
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

func TestAquarium_Interface(t *testing.T) {
	s := newTest(80, 24, 9)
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

// The sim steps fish using its own table of fish sizes; they must match the
// sprites.
func TestAquarium_SimKnowsShapeSizes(t *testing.T) {
	if len(shapes) != aquariumsim.Shapes {
		t.Fatalf("%d shapes, sim has %d", len(shapes), aquariumsim.Shapes)
	}
	for i, sh := range shapes {
		if sh.w != aquariumsim.ShapeWidth(i) || sh.h != aquariumsim.ShapeHeight(i) {
			t.Errorf("shape %d is %d×%d dots, sim says %d×%d", i, sh.w, sh.h, aquariumsim.ShapeWidth(i), aquariumsim.ShapeHeight(i))
		}
	}
}
