package sky

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

func newTest(w, h int) *Sim { return New(w, h, rand.New(rand.NewPCG(1, 2))) }

func at(hour, min int) time.Time {
	return time.Date(2024, time.April, 23, hour, min, 0, 0, time.UTC)
}

func TestIsDay(t *testing.T) {
	for h, want := range map[int]bool{0: false, 5: false, 6: true, 12: true, 17: true, 18: false, 23: false} {
		if got := IsDay(at(h, 0)); got != want {
			t.Errorf("IsDay(%02d:00) = %v, want %v", h, got, want)
		}
	}
}

func TestArc(t *testing.T) {
	s := newTest(81, 30)
	bottom := float64(s.ArcBottom())
	for _, tc := range []struct {
		name string
		t    time.Time
		x, y float64
	}{
		{"sunrise", at(6, 0), 0, bottom},
		{"noon", at(12, 0), 40, ArcTop},
		{"midnight moon", at(0, 0), 40, ArcTop},
		{"moonrise", at(18, 0), 0, bottom},
	} {
		x, y := s.ArcPos(ArcFraction(tc.t))
		if math.Abs(x-tc.x) > 1e-9 || math.Abs(y-tc.y) > 1e-9 {
			t.Errorf("%s: got (%.2f, %.2f), want (%.0f, %.0f)", tc.name, x, y, tc.x, tc.y)
		}
	}
	if b := newTest(80, 40).ArcBottom(); b != MaxArcRows {
		t.Errorf("tall screen arc bottom %d, want %d", b, MaxArcRows)
	}
}

func TestMoonPhase(t *testing.T) {
	for _, tc := range []struct {
		t    time.Time
		want float64
	}{
		{time.Date(2024, 4, 8, 18, 21, 0, 0, time.UTC), 0},
		{time.Date(2024, 4, 15, 19, 13, 0, 0, time.UTC), 0.25},
		{time.Date(2024, 4, 23, 23, 49, 0, 0, time.UTC), 0.5},
		{time.Date(2024, 5, 1, 11, 27, 0, 0, time.UTC), 0.75},
	} {
		d := MoonPhase(tc.t) - tc.want
		if d > 0.5 {
			d--
		}
		if d < -0.05 || d > 0.05 {
			t.Errorf("%v: phase %.3f, want ~%.2f", tc.t, MoonPhase(tc.t), tc.want)
		}
	}
	if !MoonLit(0.5, 0, 0) || MoonLit(0, 0, 0) || MoonLit(0.5, 2, 0) {
		t.Error("full moon centre should be lit, new moon dark, outside the disc dark")
	}
}

func TestStepDriftsAndWraps(t *testing.T) {
	s := newTest(200, 40)
	if len(s.Clouds()) == 0 || len(s.Stars()) == 0 {
		t.Fatal("no clouds or stars")
	}
	c := &s.Clouds()[0]
	c.X = float64(s.w) - 0.01
	s.Step(time.Second)
	if c.X >= 0 {
		t.Errorf("cloud did not wrap: x = %v", c.X)
	}
	s.Step(-time.Hour)
	if s.Seconds() != 1 {
		t.Errorf("negative step moved the clock: %v", s.Seconds())
	}
}

func TestResizeTiny(t *testing.T) {
	s := newTest(-1, -1)
	for _, sz := range [][2]int{{0, 0}, {1, 1}, {3, 2}, {200, 3}, {120, 40}} {
		s.Resize(sz[0], sz[1])
		s.SetTime(at(7, 0), at(7, 0))
		s.Step(time.Second)
		s.SunCentre()
		s.MoonOrigin()
	}
}
