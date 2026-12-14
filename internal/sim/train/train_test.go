package train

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

// Classic rolls one column per 100 ms tick.
func TestSim_SpeedMatchesClassic(t *testing.T) {
	if Speed != 10 {
		t.Fatalf("speed %v cols/s, want 10", Speed)
	}
}

// A train arrives within 3 s, rolls off, and the track then waits 60-240 s.
func TestSim_PassesAndTrackEmpties(t *testing.T) {
	for seed := uint64(0); seed < 10; seed++ {
		s := newTest(80, 24, seed)
		n := 0
		for !s.Passing() {
			s.Step(dt)
			n++
		}
		if el := time.Duration(n) * dt; el > FirstWait+dt {
			t.Fatalf("seed %d: first train after %v", seed, el)
		}
		if s.Wait() < MinWait.Seconds() || s.Wait() >= (MinWait+WaitSpread).Seconds() {
			t.Fatalf("seed %d: next wait %v s", seed, s.Wait())
		}
		for s.Passing() {
			s.Step(dt)
		}
		if s.Train() != nil {
			t.Fatalf("seed %d: train kept after leaving", seed)
		}
	}
}

// A train is its cars in a row, the locomotive last, with no two
// neighbouring paints the same.
func TestSim_TrainMakeUp(t *testing.T) {
	s := newTest(160, 30, 1)
	for i := range 200 {
		s.Depart(1 - 2*(i%2))
		tr := s.Train()
		if n := len(tr.Cars) - 1; n < minCars || n >= minCars+carSpread {
			t.Fatalf("%d cars", n)
		}
		x := 0
		prev := NoPaint
		for j, c := range tr.Cars {
			if c.X != x {
				t.Fatalf("car %d at %d, want %d", j, c.X, x)
			}
			x += c.Width() + Coupler
			if (c.Kind == Loco) != (j == len(tr.Cars)-1) {
				t.Fatalf("car %d kind %d: loco not last", j, c.Kind)
			}
			if (c.Paint != NoPaint) != (c.Kind == FlatSmall) {
				t.Fatalf("car %d kind %d paint %d", j, c.Kind, c.Paint)
			}
			if c.Paint != NoPaint {
				if c.Paint == prev {
					t.Fatalf("car %d repeats paint %d", j, c.Paint)
				}
				prev = c.Paint
			}
		}
		if tr.W != x-Coupler {
			t.Fatalf("width %d, want %d", tr.W, x-Coupler)
		}
		if tr.ChimX < 0 || tr.ChimX >= tr.W {
			t.Fatalf("chimney at %d of %d", tr.ChimX, tr.W)
		}
	}
}

// Smoke puffs rise and expire; none are made while the track is empty.
func TestSim_SmokeRisesAndExpires(t *testing.T) {
	s := newTest(160, 30, 2)
	s.Depart(1)
	s.HoldTrains()
	s.SetX(40)
	for range 30 {
		s.Step(dt)
	}
	if len(s.Puffs()) == 0 {
		t.Fatal("no smoke")
	}
	for _, p := range s.Puffs() {
		if p.Y < 0 || p.Y >= 1 || p.Age >= PuffLife {
			t.Fatalf("puff %+v", *p)
		}
	}
	s.cull()
	s.train = nil
	for range 40 {
		s.Step(dt)
	}
	if len(s.Puffs()) != 0 {
		t.Fatalf("%d puffs linger", len(s.Puffs()))
	}
}

func TestSim_ResizeAnySize(t *testing.T) {
	s := newTest(0, 0, 5)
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
	s.HoldTrains()
	if !math.IsInf(s.Wait(), 1) {
		t.Fatal("HoldTrains")
	}
}
