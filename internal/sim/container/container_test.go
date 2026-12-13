package container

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

// The narrowest gap leaves room to land before the next takeoff.
func TestContainer_MinGapLeavesRoomToLand(t *testing.T) {
	maxLead := 0.0
	for i := range Shapes {
		maxLead = max(maxLead, Lead(i))
	}
	if need := DotSpeed*JumpDur + maxLead; float64(MinGap*2) < need {
		t.Fatalf("MinGap %d dots < jump span %.1f", MinGap*2, need)
	}
}

// Whatever the frame rate, the container is above a bush's whole width
// while it passes: the bush's left edge never reaches the container's
// front before takeoff, and its right edge has left the container's back
// only after the container has landed or is still above it.
func TestContainer_HopCoversEveryBush(t *testing.T) {
	for _, step := range []time.Duration{16 * time.Millisecond, dt, 50 * time.Millisecond, 100 * time.Millisecond} {
		for shape := range Shapes {
			s := newTest(80, 20, 1)
			s.Script([]Bush{{X: 120, Shape: shape}})
			jumped := false
			for i := 0; i < 400 && len(s.Bushes()) > 0; i++ {
				s.Step(step)
				jumped = jumped || s.Jumping()
				b := s.Bushes()
				if len(b) == 0 {
					break
				}
				left := float64(b[0].X) - s.Offset()
				right := left + float64(BushWidth(shape))
				overlap := left < SpriteX+SpriteW && right > SpriteX
				if overlap && s.Top() >= GroundRow-1 {
					t.Fatalf("step %v shape %d: container on the ground over the bush at step %d", step, shape, i)
				}
			}
			if !jumped || len(s.Bushes()) != 0 {
				t.Fatalf("step %v shape %d: jumped %v, bushes left %d", step, shape, jumped, len(s.Bushes()))
			}
		}
	}
}

func TestContainer_LongRunHops(t *testing.T) {
	for seed := uint64(0); seed < 20; seed++ {
		s := newTest(120, 30, seed)
		jumps := 0
		for range 5000 {
			was := s.Jumping()
			s.Step(dt)
			if !was && s.Jumping() {
				jumps++
			}
		}
		if jumps < 10 {
			t.Fatalf("seed %d: only %d jumps", seed, jumps)
		}
	}
}

// The jump follows a parabola and lands.
func TestContainer_JumpParabola(t *testing.T) {
	s := newTest(120, 30, 3)
	s.Script(nil)
	s.Hop(0)
	if s.Lift() != 0 || s.Top() != RestTop {
		t.Fatalf("start: lift %v top %d", s.Lift(), s.Top())
	}
	peak := 0.0
	for i := 1; s.Jumping(); i++ {
		s.Step(dt)
		peak = max(peak, s.Lift())
		if tau := float64(i) * dt.Seconds() / JumpDur; tau < 1 {
			want := 4 * JumpH * tau * (1 - tau)
			if math.Abs(s.Lift()-want) > 1e-6 {
				t.Fatalf("step %d: lift %v, want %v", i, s.Lift(), want)
			}
		}
	}
	if peak < JumpH-1 || s.Top() != RestTop {
		t.Fatalf("peak %v, landed top %d", peak, s.Top())
	}
}

func TestContainer_ScrollSpeed(t *testing.T) {
	s := newTest(120, 30, 2)
	s.Step(time.Second)
	if got := s.Offset(); math.Abs(got-DotSpeed) > 1e-9 {
		t.Fatalf("offset after 1 s = %v, want %v", got, DotSpeed)
	}
	s.Step(-time.Second)
	if s.Offset() != DotSpeed {
		t.Fatal("negative step moved the world")
	}
}

func TestContainer_ResizeAnySize(t *testing.T) {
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
}
