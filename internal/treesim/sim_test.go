package treesim

import (
	"math/rand/v2"
	"reflect"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/scene"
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

var (
	bigBox   = scene.Box{X0: 35, X1: 65, Y0: 4, Y1: 20}
	emptyBox = scene.Box{Y0: -1, Y1: -1}
)

func TestSim_DeterministicFromSeed(t *testing.T) {
	now := time.Date(2026, time.October, 15, 12, 0, 0, 0, time.Local)
	run := func() *Sim {
		s := New(100, 30, rand.New(rand.NewPCG(1, 2)))
		s.SetTime(now, now)
		s.SetBox(bigBox)
		for range 300 {
			s.Step(33 * time.Millisecond)
		}
		return s
	}
	a, b := run(), run()
	if len(a.Leaves()) == 0 {
		t.Fatal("no leaves after 300 autumn steps")
	}
	if !reflect.DeepEqual(a.Trees(), b.Trees()) {
		t.Error("Trees differ")
	}
	if !reflect.DeepEqual(a.Leaves(), b.Leaves()) {
		t.Error("Leaves differ")
	}
	ba, oka := a.Bird()
	bb, okb := b.Bird()
	if !oka || !okb || ba != bb {
		t.Errorf("Bird differs: %v %v, %v %v", ba, oka, bb, okb)
	}
}

func TestSim_SetBoxRefitRule(t *testing.T) {
	s := New(100, 30, rand.New(rand.NewPCG(1, 2)))
	for i, step := range []struct {
		b    scene.Box
		want bool
	}{
		{emptyBox, true},  // the first box refits, even an empty one
		{emptyBox, false}, // the same box again does not
		{bigBox, true},    // a real box does
		{bigBox, false},
		{emptyBox, false}, // an empty box after a real one does not
		{scene.Box{X0: 30, X1: 70, Y0: 4, Y1: 20}, true},
	} {
		if got := s.SetBox(step.b); got != step.want {
			t.Errorf("step %d: SetBox(%v) = %v, want %v", i, step.b, got, step.want)
		}
	}
}

func TestSim_ParkFits(t *testing.T) {
	s := New(100, 30, rand.New(rand.NewPCG(1, 2)))
	s.SetBox(scene.Box{X0: 35, X1: 65, Y0: 4, Y1: 20})
	if !s.Park().Bench {
		t.Error("box ending at row 20: want a bench")
	}
	s.SetBox(scene.Box{X0: 35, X1: 65, Y0: 4, Y1: 27})
	if s.Park().Bench {
		t.Error("box ending at row 27: want no bench")
	}
}

func TestSim_FestoonNeedsTwoTrees(t *testing.T) {
	now := during(t, events.Christmas, nil)
	s := New(100, 30, rand.New(rand.NewPCG(1, 2)))
	s.EnableEvents(nil)
	s.SetTime(now, now)
	s.SetBox(bigBox)
	if len(s.Trees()) != 2 || s.Festoon() == nil {
		t.Fatalf("two trees (%d) and room below: want a festoon", len(s.Trees()))
	}
	s.SetBox(scene.Box{X0: 5, X1: 65, Y0: 4, Y1: 20}) // a 5-column left margin
	if len(s.Trees()) != 1 {
		t.Fatalf("%d trees, want 1", len(s.Trees()))
	}
	if f := s.Festoon(); f != nil {
		t.Errorf("one tree: Festoon() = %v, want nil", f)
	}
}
