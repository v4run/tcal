package harbor

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

const dt = 33 * time.Millisecond

func newTest(w, h int, seed uint64) *Sim {
	return New(w, h, rand.New(rand.NewPCG(seed, seed^0x9e37)))
}

// Speeds come from classic: a ship moves one column every 2-4 ticks of
// 50 ms, and a companion is never faster than its leader.
func TestHarbor_SpeedsMatchClassic(t *testing.T) {
	allowed := []float64{10, 20.0 / 3, 5}
	s := newTest(120, 30, 3)
	for range 300 {
		s.ships, s.pending = nil, nil
		s.launch()
		lead := s.ships[0].Speed
		ok := false
		for _, a := range allowed {
			ok = ok || math.Abs(lead-a) < 1e-9
		}
		if !ok {
			t.Fatalf("lead speed %v, want one of %v", lead, allowed)
		}
		if s.pending != nil && s.pending.Speed > lead+1e-9 {
			t.Fatalf("companion %v faster than lead %v", s.pending.Speed, lead)
		}
	}
}

// The first ship sails within 2.25 s, and an empty sea then waits
// 22.5-90 s before the next.
func TestHarbor_Waits(t *testing.T) {
	for seed := uint64(0); seed < 20; seed++ {
		s := newTest(120, 30, seed)
		n := 0
		for len(s.ships) == 0 {
			s.Step(dt)
			n++
		}
		if el := time.Duration(n) * dt; el > firstWait+dt {
			t.Fatalf("seed %d: first ship after %v", seed, el)
		}
		if s.wait < minWait.Seconds() || s.wait >= (minWait+waitSpread).Seconds() {
			t.Fatalf("seed %d: next wait %v s", seed, s.wait)
		}
	}
}

func TestHarbor_ShipsNeverOverlap(t *testing.T) {
	for seed := uint64(0); seed < 20; seed++ {
		s := newTest(120, 30, seed)
		for i := 0; i < 6000; i++ {
			s.Step(dt)
			if len(s.ships) > 2 {
				t.Fatalf("seed %d: %d ships at once", seed, len(s.ships))
			}
			if len(s.ships) == 2 {
				a, b := s.ships[0], s.ships[1]
				if a.Dir != b.Dir {
					t.Fatalf("seed %d: ships sailing opposite ways together", seed)
				}
				if a.X < b.X+b.Width() && b.X < a.X+a.Width() {
					t.Fatalf("seed %d: ships overlap at step %d", seed, i)
				}
			}
		}
	}
}

func TestHarbor_ResizeAnySize(t *testing.T) {
	s := newTest(0, 0, 5)
	for _, sz := range [][2]int{{0, 0}, {1, 1}, {3, 2}, {200, 60}, {10, 3}, {0, 50}, {-1, -1}, {80, 24}} {
		s.Resize(sz[0], sz[1])
		for range 50 {
			s.Step(100 * time.Millisecond)
		}
		if w, h := s.Size(); w < 0 || h < 0 {
			t.Fatalf("size %dx%d", w, h)
		}
	}
	s.Step(-time.Second)
}

// Ships are culled once fully off screen, and a resize drops those now off.
func TestHarbor_CullsOffScreen(t *testing.T) {
	s := newTest(100, 30, 1)
	s.Sail(1, 10, 99)
	s.Step(time.Second)
	if len(s.Ships()) != 0 {
		t.Fatal("ship sailed off the right edge but was kept")
	}
	s.Sail(1, 10, 60)
	s.Resize(50, 30)
	if len(s.Ships()) != 0 {
		t.Fatal("ship beyond the new width was kept")
	}
}
