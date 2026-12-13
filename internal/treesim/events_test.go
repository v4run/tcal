package treesim

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/scene"
)

func TestEvents_OnamPetalsFall(t *testing.T) {
	s := New(120, 36, rand.New(rand.NewPCG(1, 2)))
	s.EnableEvents(nil)
	now := during(t, events.Onam, nil)
	s.SetTime(now, now)
	for _, c := range s.Look().Fall {
		if c != petals[0] && c != petals[1] && c != petals[2] {
			t.Fatalf("falling %v at Onam, want petals", c)
		}
	}
}

func TestEvents_HalloweenBatHangsInTheTrees(t *testing.T) {
	now := during(t, events.Halloween, nil)
	s := New(120, 36, rand.New(rand.NewPCG(1, 2)))
	s.EnableEvents(nil)
	s.SetTime(now, now)
	s.SetBox(scene.Box{X0: 34, X1: 86, Y0: 4, Y1: 22})
	if got := s.Glow(); got != eerieGlow {
		t.Errorf("lamp glow %v, want the eerie green", got)
	}
	for range 30 * 120 {
		s.Step(33 * time.Millisecond)
		if b := s.bird; b != nil && len(b.path) == 0 && b.kind != perchCrown {
			t.Fatalf("the bat landed on a %d, want only the trees", b.kind)
		}
	}
	for _, sp := range s.spots() {
		if sp.kind != perchCrown {
			t.Fatalf("Halloween offers a perch of kind %d", sp.kind)
		}
	}
	if _, ok := s.Bird(); !ok || s.BirdColor() != batCol {
		t.Error("want a bat")
	}
}
