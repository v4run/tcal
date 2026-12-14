package flow

import (
	"math/rand/v2"
	"testing"
	"time"
)

const dt = 33 * time.Millisecond

func TestFlow_DensityRespawnAndResize(t *testing.T) {
	s := New(80, 24, rand.New(rand.NewPCG(1, 2)))
	for range 1000 {
		s.Step(dt)
	}
	for _, p := range s.Particles() {
		if p.X < 0 || p.Y < 0 || p.X >= 80 || p.Y >= 24 {
			t.Fatalf("particle out of bounds: %+v", p)
		}
	}
	for _, sz := range [][2]int{{200, 60}, {30, 10}, {5, 3}, {0, 0}, {1, 1}} {
		s.Resize(sz[0], sz[1])
		s.Step(dt)
		want := 0
		if sz[0] > 0 && sz[1] > 0 {
			want = min(max(sz[0]*sz[1]/cellsPerParticle, minParticles), maxParticles)
		}
		if len(s.Particles()) != want {
			t.Errorf("%v: %d particles, want %d", sz, len(s.Particles()), want)
		}
	}
}

func TestFlow_TrailGap(t *testing.T) {
	s := New(10, 10, rand.New(rand.NewPCG(1, 2)))
	if s.gap != TrailGap {
		t.Fatalf("gap %v, want %v", s.gap, TrailGap)
	}
}
