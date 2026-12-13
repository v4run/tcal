package trees

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/scene"
	"github.com/v4run/tcal/internal/treesim"
)

// during returns a time inside kind's 2026 occurrence.
func during(t *testing.T, k events.Kind, bday *events.MonthDay) time.Time {
	t.Helper()
	for _, o := range events.Occurrences(2026, bday) {
		if o.Kind == k {
			return o.Start.Add(time.Hour)
		}
	}
	t.Fatalf("no %v in 2026", k)
	return time.Time{}
}

// shows reports whether any cell of the scene is in one of cols, after a
// few seconds at now with the calendar box b.
func shows(s *Scene, b scene.Box, now time.Time, cols ...scene.RGB) bool {
	s.SetTime(now, now)
	s.Glyph(0, 0, b)
	for range 60 {
		s.Step(33 * time.Millisecond)
	}
	w, h := s.canvas.Size()
	for y := range h {
		for x := range w {
			if s.canvas.Glyph(x, y) == 0 {
				continue
			}
			for _, c := range cols {
				if s.canvas.RGB(x, y) == c {
					return true
				}
			}
		}
	}
	return false
}

func TestEvents_EachCelebratedEventShows(t *testing.T) {
	bday := &events.MonthDay{Month: time.May, Day: 17}
	b := scene.Box{X0: 34, X1: 86, Y0: 4, Y1: 22}
	for _, tc := range []struct {
		k    events.Kind
		cols []scene.RGB
	}{
		{events.Diwali, []scene.RGB{clayCol, flameCol}},
		{events.Onam, pookalam},
		{events.Christmas, append([]scene.RGB{starCol}, fairyCols...)},
		{events.Birthday, balloonCols},
		{events.Halloween, []scene.RGB{silkCol, stemCol}},
	} {
		now := during(t, tc.k, bday)
		s := New(120, 36, rand.New(rand.NewPCG(1, 2)))
		if shows(s, b, now, tc.cols...) {
			t.Errorf("%v: shown with events off", tc.k)
		}
		s = New(120, 36, rand.New(rand.NewPCG(1, 2)))
		s.EnableEvents(bday)
		if !shows(s, b, now, tc.cols...) {
			t.Errorf("%v: not shown with events on", tc.k)
		}
		if k, ok := s.Event(); !ok || k != tc.k {
			t.Errorf("%v: Event() = %v, %v", tc.k, k, ok)
		}
	}
}

func TestEvents_OthersAreIgnored(t *testing.T) {
	s := New(120, 36, rand.New(rand.NewPCG(1, 2)))
	s.EnableEvents(nil)
	now := during(t, events.Holi, nil)
	s.SetTime(now, now)
	if _, ok := s.Event(); ok {
		t.Error("trees has nothing for Holi; it should not report it")
	}
}

func TestEvents_NewYearFireworksInTheSky(t *testing.T) {
	now := time.Date(2026, 12, 31, 23, 55, 0, 0, time.Local)
	for _, tc := range []struct {
		b    scene.Box
		desc string
	}{
		{scene.Box{X0: 34, X1: 86, Y0: 8, Y1: 24}, "band above the calendar"},
		{scene.Box{X0: 34, X1: 86, Y0: 1, Y1: 33}, "above each tree"},
	} {
		s := New(120, 36, rand.New(rand.NewPCG(1, 2)))
		s.EnableEvents(nil)
		s.SetTime(now, now)
		s.Glyph(0, 0, tc.b)
		if len(s.sim.Sky()) == 0 {
			t.Fatalf("%s: no sky for fireworks", tc.desc)
		}
		burst := false
		for range 90 {
			s.Step(33 * time.Millisecond)
			for _, f := range s.sim.Sky() {
				for y := f.Y0; y < f.Y0+3; y++ {
					for x := f.X0; x < f.X0+20; x++ {
						if s.canvas.Glyph(x, y) != 0 && s.canvas.RGB(x, y) != flakeCol {
							burst = true
						}
					}
				}
			}
		}
		if !burst {
			t.Errorf("%s: no bursts", tc.desc)
		}
		for _, f := range s.sim.Sky() {
			if tc.b.Contains(f.X0, f.Y0) {
				t.Errorf("%s: fireworks start inside the calendar at %d,%d", tc.desc, f.X0, f.Y0)
			}
		}
	}
}

func TestNewFrom_SharesSim(t *testing.T) {
	now := during(t, events.Christmas, nil)
	b := scene.Box{X0: 35, X1: 65, Y0: 4, Y1: 20}
	owned := New(100, 30, rand.New(rand.NewPCG(1, 2)))
	owned.EnableEvents(nil)
	owned.SetTime(now, now)
	owned.Glyph(0, 0, b)

	sim := treesim.New(100, 30, rand.New(rand.NewPCG(1, 2)))
	sim.EnableEvents(nil)
	sim.SetTime(now, now)
	sim.SetBox(b)
	shared := NewFrom(sim)
	if shared.Sim() != sim {
		t.Fatal("Sim() is not the sim NewFrom was given")
	}
	for i := range 200 {
		owned.Step(33 * time.Millisecond)
		sim.Step(33 * time.Millisecond)
		shared.Render()
		for y := range 30 {
			for x := range 100 {
				if g, w := shared.Glyph(x, y, b), owned.Glyph(x, y, b); g != w || shared.RGB(x, y, b) != owned.RGB(x, y, b) {
					t.Fatalf("step %d: cell %d,%d is %q %v, want %q %v", i, x, y, g, shared.RGB(x, y, b), w, owned.RGB(x, y, b))
				}
			}
		}
	}
	// Stepping a NewFrom scene redraws but leaves the sim alone.
	before := sim.Time()
	shared.Step(time.Second)
	if sim.Time() != before {
		t.Error("a NewFrom scene stepped its sim")
	}
}
