package coast

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/events"
)

func newSim(w, h int) *Sim { return New(w, h, rand.New(rand.NewPCG(1, 2))) }

func TestRocksByWidth(t *testing.T) {
	for _, tc := range []struct{ w, want int }{{39, 0}, {40, 2}, {99, 2}, {100, 3}} {
		if got := len(newSim(tc.w, 30).Rocks()); got != tc.want {
			t.Errorf("width %d: %d rocks, want %d", tc.w, got, tc.want)
		}
	}
}

func TestSwellsSprayAndWash(t *testing.T) {
	s := newSim(100, 30)
	spray, wash := false, false
	for range 900 {
		s.Step(Step)
		spray = spray || len(s.Drops()) > 0
		wash = wash || s.Running()
	}
	if !spray || !wash {
		t.Errorf("spray = %v, wash = %v after 900 steps", spray, wash)
	}
}

func TestNarrowDoesNotStep(t *testing.T) {
	s := newSim(30, 30)
	for range 600 {
		s.Step(Step)
	}
	if len(s.Swells()) != 0 || len(s.Drops()) != 0 {
		t.Error("a screen under MinWidth grew swells or spray")
	}
}

func TestEvents(t *testing.T) {
	if !Celebrates(events.NewYear) || Celebrates(events.Christmas) {
		t.Error("Celebrates should be true for New Year only")
	}
	ny := time.Date(2026, 1, 1, 0, 30, 0, 0, time.Local)
	s := newSim(100, 30)
	s.SetTime(ny, ny)
	if s.Fireworks() != nil {
		t.Error("fireworks with events off")
	}
	s.EnableEvents(nil)
	s.SetTime(ny, ny)
	if s.Fireworks() == nil {
		t.Fatal("no fireworks at New Year with events on")
	}
	s.SetTime(time.Date(2026, 12, 25, 12, 0, 0, 0, time.Local), time.Time{})
	if s.Fireworks() != nil {
		t.Error("fireworks still on at Christmas")
	}
}
