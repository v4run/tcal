package rain

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

const dt = 33 * time.Millisecond

func TestRain_WindSlantsAndChanges(t *testing.T) {
	s := New(80, 24, rand.New(rand.NewPCG(7, 8)))
	goals := map[float64]bool{}
	for range int(20 * time.Second / dt) {
		s.Step(dt)
		goals[s.windGoal] = true
		if math.Abs(s.wind) > 1.2 {
			t.Fatalf("wind %v exceeds 1.2", s.wind)
		}
	}
	if len(goals) < 2 {
		t.Fatalf("only %d wind goals in 20s", len(goals))
	}
}

func TestRain_WrapsHorizontally(t *testing.T) {
	s := New(40, 30, rand.New(rand.NewPCG(1, 2)))
	s.wind, s.windGoal, s.windLeft = 1.2, 1.2, time.Hour
	s.drops = []Drop{{FX: 39.99, Y: 1, Speed: 10}}
	s.Step(dt)
	if fx := s.drops[0].FX; fx < 0 || fx > 2 {
		t.Fatalf("fx = %v, want wrapped near the left edge", fx)
	}
}

func TestRain_DensityAndResize(t *testing.T) {
	s := New(80, 24, rand.New(rand.NewPCG(1, 2)))
	for _, sz := range [][2]int{{80, 24}, {200, 60}, {30, 10}, {5, 3}} {
		s.Resize(sz[0], sz[1])
		want := max(1, sz[0]*(sz[1]-1)/70)
		if len(s.drops) != want {
			t.Errorf("%v: %d drops, want %d", sz, len(s.drops), want)
		}
	}
	s.Resize(0, 0)
	s.Step(dt)
	s.Resize(1, 1)
	s.Step(dt)
}

func TestRain_GroundRespawnsAndSplashes(t *testing.T) {
	s := New(40, 20, rand.New(rand.NewPCG(1, 2)))
	s.Calm()
	s.Place(Drop{FX: 20.5, Y: float64(s.Ground()) - 0.05, Speed: 10})
	s.Step(dt)
	if s.drops[0].Y >= 0 {
		t.Fatalf("drop y = %v, want respawned above the screen", s.drops[0].Y)
	}
	if len(s.Splashes()) != 1 || s.Splashes()[0].X != 20.5 {
		t.Fatalf("splashes = %+v, want one at 20.5", s.Splashes())
	}
	for range int(SplashLife/dt) + 1 {
		s.Step(dt)
	}
	if len(s.Splashes()) != 0 {
		t.Fatalf("splash outlived SplashLife: %+v", s.Splashes())
	}
}
