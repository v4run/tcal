package starfield

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

const dt = 33 * time.Millisecond

func newSim(w, h int) *Sim { return New(w, h, rand.New(rand.NewPCG(1, 2))) }

func TestStarfield_DensityAndResize(t *testing.T) {
	s := newSim(80, 24)
	for _, sz := range [][2]int{{200, 60}, {30, 10}, {5, 3}, {0, 0}, {1, 1}, {80, 24}} {
		s.Resize(sz[0], sz[1])
		s.Step(dt)
		want := 0
		if sz[0] > 0 && sz[1] > 0 {
			want = max(1, sz[0]*sz[1]/70)
		}
		if len(s.Stars()) != want {
			t.Errorf("%v: %d stars, want %d", sz, len(s.Stars()), want)
		}
		for _, st := range s.Stars() {
			if st.X < 0 || st.X >= float64(sz[0]) || st.Y < 0 || st.Y >= float64(sz[1]) {
				t.Fatalf("%v: star off screen %+v", sz, st)
			}
		}
	}
}

func TestStarfield_LayerShares(t *testing.T) {
	s := newSim(400, 200)
	var n [3]float64
	for _, st := range s.Stars() {
		n[st.Layer]++
	}
	for l := range Layers {
		if f := n[l] / float64(len(s.Stars())); math.Abs(f-Layers[l].Share) > 0.03 {
			t.Errorf("layer %d share %.2f, want %.2f", l, f, Layers[l].Share)
		}
	}
}

func TestStarfield_CometTiming(t *testing.T) {
	const w = 120
	s := newSim(w, 40)
	s.Place()
	var (
		now, lastEnd, crossIn, crossOut time.Duration
		starts                          int
		wasOn, entered                  bool
	)
	for now < 400*time.Second {
		s.Step(dt)
		now += dt
		c := s.Comet()
		if c == nil {
			if wasOn {
				lastEnd = now
			}
			wasOn = false
			continue
		}
		if !wasOn {
			starts++
			entered = false
			if starts == 1 {
				if now < 30*time.Second-dt || now > 50*time.Second+dt {
					t.Fatalf("first comet at %v, want 30-50 s", now)
				}
			} else if gap := now - lastEnd; gap < 30*time.Second-dt {
				t.Fatalf("gap %v < 30 s", gap)
			}
		}
		wasOn = true
		if c.X >= 0 && c.X <= w {
			if !entered {
				crossIn, entered = now, true
			}
			crossOut = now
			if d := (crossOut - crossIn).Seconds(); d > 10.1 {
				t.Fatalf("crossing %v s > 10", d)
			}
		} else if entered && (c.X < 0) == (c.VX < 0) {
			if d := (crossOut - crossIn).Seconds(); d < 5.9 {
				t.Fatalf("crossing %v s < 6", d)
			}
			entered = false
		}
	}
	if starts < 5 {
		t.Fatalf("only %d comets in 400 s", starts)
	}
}

func TestStarfield_StepSizeIndependent(t *testing.T) {
	a, b := newSim(100, 40), newSim(100, 40)
	sawComet := false
	for range 3000 {
		a.Step(2 * dt)
		b.Step(dt)
		b.Step(dt)
		if (a.Comet() == nil) != (b.Comet() == nil) {
			t.Fatal("comet state differs")
		}
		if a.Comet() != nil {
			sawComet = true
			if math.Abs(a.Comet().X-b.Comet().X) > 1e-6 || math.Abs(a.Comet().Y-b.Comet().Y) > 1e-6 {
				t.Fatalf("comet position differs %+v %+v", *a.Comet(), *b.Comet())
			}
		}
	}
	if !sawComet {
		t.Fatal("no comet seen")
	}
	for i := range a.Stars() {
		if math.Abs(a.Stars()[i].X-b.Stars()[i].X) > 1e-6 || a.Stars()[i].Y != b.Stars()[i].Y {
			t.Fatalf("star %d differs: %+v vs %+v", i, a.Stars()[i], b.Stars()[i])
		}
	}
}
