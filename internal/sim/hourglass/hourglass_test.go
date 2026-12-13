package hourglass

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

const dt = 33 * time.Millisecond

func newTest(w, h int) *Sim { return New(w, h, rand.New(rand.NewPCG(1, 2))) }

func at(min, sec int) time.Time { return time.Date(2024, 4, 23, 14, min, sec, 0, time.UTC) }

func TestHourFraction(t *testing.T) {
	for _, tc := range []struct {
		t    time.Time
		want float64
	}{{at(0, 0), 0}, {at(15, 0), 0.25}, {at(30, 0), 0.5}, {at(59, 59), 3599.0 / 3600}} {
		if got := HourFraction(tc.t); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("HourFraction(%s) = %v, want %v", tc.t.Format("15:04:05"), got, tc.want)
		}
	}
}

func TestHourglass_FillFollowsTime(t *testing.T) {
	const w, h = 80, 24
	s := newTest(w, h)
	if s.HasTime() || s.Volume() != 0 {
		t.Fatal("pile before the first SetTime")
	}
	prev := -1
	for _, tc := range []struct {
		t    time.Time
		frac float64
	}{{at(0, 0), 0}, {at(15, 0), 0.25}, {at(30, 0), 0.5}, {at(59, 0), 59.0 / 60}} {
		s.SetTime(tc.t, tc.t)
		want := tc.frac * s.Capacity()
		// Per-column rounding is off by at most half a dot per dot column.
		if got := float64(s.Volume()); math.Abs(got-want) > float64(w) {
			t.Errorf("%s: volume %v, want ~%v", tc.t.Format("04:05"), got, want)
		}
		if v := s.Volume(); v <= prev {
			t.Errorf("%s: volume %d did not grow past %d", tc.t.Format("04:05"), v, prev)
		} else {
			prev = v
		}
	}
	s.SetTime(at(0, 0), at(0, 0))
	if v := s.Volume(); v != 0 {
		t.Errorf("on the hour: volume %d, want 0", v)
	}
	// SetTime ignores the shown month.
	s.SetTime(at(30, 0), at(0, 0).AddDate(0, 3, 0))
	a := s.Volume()
	s.SetTime(at(30, 0), at(30, 0))
	if s.Volume() != a {
		t.Error("shown time changed the fill")
	}
}

func TestHourglass_GrainsLandAndRespawn(t *testing.T) {
	const w, h = 80, 24
	s := newTest(w, h)
	s.SetTime(at(30, 0), at(0, 0))
	seen := 0
	for range 500 {
		s.Step(dt)
		for _, g := range s.Grains() {
			if int(g.Y*4) >= s.Surface(g.X) {
				t.Fatalf("grain at dot row %d inside the pile (surface %d)", int(g.Y*4), s.Surface(g.X))
			}
			seen++
		}
	}
	if seen == 0 {
		t.Error("no grains ever drawn")
	}
}

func TestHourglass_TinyAndUnset(t *testing.T) {
	for _, sz := range [][2]int{{0, 0}, {1, 1}, {0, 10}, {10, 0}, {3, 2}, {1, 30}, {200, 1}, {-1, -1}} {
		s := newTest(sz[0], sz[1])
		s.Step(Step)
		for m := range 60 {
			s.SetTime(at(m, 30), at(0, 0))
			s.Step(dt)
		}
		s.Resize(0, 0)
		s.Step(Step)
		s.Resize(40, 12)
		s.Step(Step)
	}
}
