package aquarium

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

const dt = Step

func newTest(w, h int, seed uint64) *Sim {
	return New(w, h, rand.New(rand.NewPCG(seed, seed^0x9e37)))
}

// Fish turn at random, in place: a high rate turns a lone fish within one
// frame, and the classic rate turns some fish within a few minutes.
func TestSim_FishTurn(t *testing.T) {
	s := newTest(120, 40, 3)
	s.Hold([]Fish{{X: 30.25, Base: 10, Dir: 1, Speed: 2, Period: 5}}, nil)
	s.SetTurnRate(1e6)
	s.Step(dt)
	if f := s.Fish()[0]; f.Dir != -1 || math.Abs(f.X-(30.25+2*dt.Seconds())) > 1e-9 {
		t.Fatalf("fish did not turn in place: dir %d x %v", f.Dir, f.X)
	}
	s = newTest(120, 40, 4)
	for range int(3 * time.Minute / dt) {
		s.Step(dt)
	}
	if s.Turns() == 0 {
		t.Fatal("no fish turned in three minutes")
	}
}

// Bubbles rise a fraction of a row per frame and pop at the surface.
func TestSim_BubblesRise(t *testing.T) {
	s := newTest(80, 30, 4)
	const v = 2.0
	s.Hold(nil, []Bubble{{X: 40.25, X0: 40.25, Y: 28, Speed: v}})
	prev := 28.0
	for i := 1; ; i++ {
		s.Step(dt)
		b := s.Bubbles()[0]
		if b.Popped > 0 {
			break
		}
		if d := prev - b.Y; math.Abs(d-v*dt.Seconds()) > 1e-9 || d >= 1 {
			t.Fatalf("step %d: rose %v rows, want %v", i, d, v*dt.Seconds())
		}
		prev = b.Y
		if i > 1000 {
			t.Fatal("bubble never popped")
		}
	}
	for range 20 {
		s.Step(dt)
	}
	if n := len(s.Bubbles()); n != 0 {
		t.Fatalf("%d bubbles left after popping", n)
	}
}

func TestSim_FishCount(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {200, 60}, {20, 10}} {
		s := newTest(sz[0], sz[1], 6)
		want := min(maxFish, max(1, sz[0]*sz[1]/cellsPerFish))
		if n := len(s.Fish()); n != want || s.Target() != want {
			t.Errorf("%v: %d fish, target %d, want %d", sz, n, s.Target(), want)
		}
		for _, f := range s.Fish() {
			if f.Hue < 0 || f.Hue >= Hues || f.Shape < 0 || f.Shape >= Shapes {
				t.Errorf("%v: fish %+v out of range", sz, f)
			}
		}
	}
}

func TestSim_ResizeAnySize(t *testing.T) {
	s := newTest(0, 0, 8)
	for _, sz := range [][2]int{{0, 0}, {1, 1}, {3, 2}, {200, 60}, {10, 3}, {0, 50}, {-1, -1}, {80, 24}} {
		s.Resize(sz[0], sz[1])
		for range 50 {
			s.Step(100 * time.Millisecond)
		}
		if w, h := s.Size(); w < 0 || h < 0 {
			t.Fatalf("size %d×%d", w, h)
		}
	}
	s.Step(-time.Second)
}
