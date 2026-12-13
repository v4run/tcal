package seasons

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/pixel/eventart"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	smoothseasons "github.com/v4run/tcal/internal/smooth/seasons"
)

const (
	cols, rows   = 80, 24
	cellW, cellH = 8, 16
)

var emptyBox = scene.Box{X0: 0, X1: 0, Y0: -1, Y1: -1}

func seed() *rand.Rand { return rand.New(rand.NewPCG(1, 2)) }

func day(m time.Month, d int) time.Time { return time.Date(2026, m, d, 12, 0, 0, 0, time.Local) }

// paint paints s onto a fresh cols×rows canvas and exports it unmasked.
func paint(s *Scene) []byte {
	var c pixels.Canvas
	c.Reset(cols, rows, cellW, cellH)
	s.Paint(&c, emptyBox)
	return c.Export(nil, pixels.Mask{})
}

// lit counts pixels with any alpha in the pixel rect [x0,x1)×[y0,y1].
func lit(img []byte, x0, y0, x1, y1 int) int {
	w := cols * cellW
	n := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if img[(y*w+x)*4+3] > 0 {
				n++
			}
		}
	}
	return n
}

func steps(s interface{ Step(time.Duration) }, total time.Duration) {
	for t := time.Duration(0); t < total; t += 33 * time.Millisecond {
		s.Step(33 * time.Millisecond)
	}
}

// unported forces a handoff for Diwali by making its pixel art unavailable,
// and returns a moment in 2026 inside Diwali and a later day with no holiday.
func unported(t *testing.T) (now, after time.Time) {
	t.Helper()
	old := newArt
	newArt = func(k events.Kind, r *rand.Rand) eventart.Art {
		if k == events.Diwali {
			return nil
		}
		return old(k, r)
	}
	t.Cleanup(func() { newArt = old })
	for _, o := range events.Occurrences(2026, nil) {
		if o.Kind != events.Diwali {
			continue
		}
		now = o.Start.Add(12 * time.Hour)
		if a, ok := events.Active(now, nil); !ok || a.Kind != o.Kind {
			continue
		}
		for after = o.End.Add(12 * time.Hour); ; after = after.Add(24 * time.Hour) {
			if _, ok := events.Active(after, nil); !ok {
				return now, after
			}
		}
	}
	t.Fatal("no Diwali in 2026")
	return
}

func TestSeasons_EachSeasonPaints(t *testing.T) {
	for _, m := range []time.Month{time.January, time.April, time.July, time.October} {
		s := New(cols, rows, seed())
		s.SetTime(day(m, 10), day(m, 10))
		d := time.Second
		if m == time.July {
			d = 6 * time.Second // fireflies spend most of their time dark
		}
		steps(s, d)
		if !s.Painting() {
			t.Errorf("%v: Painting() = false", m)
		}
		if n := lit(paint(s), 0, 0, cols*cellW, rows*cellH); n == 0 {
			t.Errorf("%v: no lit pixels", m)
		}
	}
}

func TestSeasons_SeasonFollowsShownMonth(t *testing.T) {
	s := New(cols, rows, seed())
	for m := time.January; m <= time.December; m++ {
		s.SetTime(day(time.March, 1), day(m, 1))
		if got, want := s.Season(), smoothseasons.SeasonOf(m); got != want {
			t.Errorf("%v: Season() = %v, want %v", m, got, want)
		}
	}
}

func TestSeasons_ChristmasPaintsArt(t *testing.T) {
	now := day(time.December, 13)
	on := New(cols, rows, seed())
	on.EnableEvents(nil)
	on.SetTime(now, now)
	if !on.Painting() {
		t.Fatal("Painting() = false on Christmas")
	}
	// Without events the same seed scatters the same particles, so any
	// difference inside the tree's bounds is the art.
	off := New(cols, rows, seed())
	off.SetTime(now, now)

	a := eventart.New(events.Christmas, seed())
	a.Resize(cols, rows)
	r := a.Bounds()
	x0, y0, x1, y1 := r.X0*cellW, r.Y0*cellH, (r.X0+r.W)*cellW, (r.Y0+r.H)*cellH
	withArt, without := paint(on), paint(off)
	if n := lit(withArt, x0, y0, x1, y1); n == 0 {
		t.Fatalf("no lit pixels inside Christmas bounds %+v", r)
	}
	if lit(withArt, x0, y0, x1, y1) <= lit(without, x0, y0, x1, y1) {
		t.Errorf("art adds no lit pixels inside bounds %+v", r)
	}
}

func TestSeasons_UnportedHolidayHandsOff(t *testing.T) {
	now, _ := unported(t)
	s := New(cols, rows, seed())
	s.EnableEvents(nil)
	s.SetTime(now, now)
	if s.Painting() {
		t.Fatalf("Painting() = true on %v, want handoff", now)
	}
	// The pixel scene seeds its inner smooth scene from the first two
	// Uint64s of its own rng, so a smooth scene seeded the same way from a
	// same-seed rng must match cell for cell.
	r := seed()
	want := smoothseasons.New(cols, rows, rand.New(rand.NewPCG(r.Uint64(), r.Uint64())))
	want.EnableEvents(nil)
	want.SetTime(now, now)
	steps(s, 2*time.Second)
	steps(want, 2*time.Second)

	drawn := 0
	for y := range rows {
		for x := range cols {
			g, wg := s.Glyph(x, y, emptyBox), want.Glyph(x, y, emptyBox)
			if g != wg {
				t.Fatalf("Glyph(%d,%d) = %q, want %q", x, y, g, wg)
			}
			if g == 0 {
				continue
			}
			drawn++
			if c, wc := s.RGB(x, y, emptyBox), want.RGB(x, y, emptyBox); c != wc {
				t.Fatalf("RGB(%d,%d) = %v, want %v", x, y, c, wc)
			}
		}
	}
	if drawn == 0 {
		t.Error("handoff drew no glyphs")
	}
}

func TestSeasons_HandoffEndsWithHoliday(t *testing.T) {
	s := New(cols, rows, seed())
	s.EnableEvents(nil)
	now, after := unported(t)
	s.SetTime(now, now)
	steps(s, time.Second)
	s.SetTime(after, after)
	if !s.Painting() {
		t.Fatal("Painting() = false after the holiday ended")
	}
	steps(s, time.Second)
	for y := range rows {
		for x := range cols {
			if g := s.Glyph(x, y, emptyBox); g != 0 {
				t.Fatalf("Glyph(%d,%d) = %q while painting, want 0", x, y, g)
			}
		}
	}
}

func TestSeasons_EventsOffNeverHandsOff(t *testing.T) {
	s := New(cols, rows, seed())
	now, _ := unported(t)
	s.SetTime(now, now)
	if !s.Painting() {
		t.Error("Painting() = false with events off")
	}
}

func TestSeasons_ZeroSize(t *testing.T) {
	s := New(0, 0, seed())
	s.EnableEvents(nil)
	now := day(time.December, 13)
	s.SetTime(now, now)
	s.Step(time.Second)
	var c pixels.Canvas
	c.Reset(0, 0, cellW, cellH)
	s.Paint(&c, emptyBox)
	_ = c.Export(nil, pixels.Mask{})
}

func TestSeasons_SmoothContinuesState(t *testing.T) {
	now, _ := unported(t)
	s := New(cols, rows, seed())
	s.EnableEvents(nil)
	s.SetTime(now, now)
	if got := s.Smooth(); got != scene.Scene(s.inner) {
		t.Errorf("Smooth() = %p, want the handoff inner scene %p", got, s.inner)
	}

	o := New(cols, rows, seed())
	o.SetTime(day(time.October, 5), day(time.October, 5))
	sm, ok := o.Smooth().(*smoothseasons.Scene)
	if !ok {
		t.Fatalf("Smooth() is %T, want smooth seasons", o.Smooth())
	}
	if sm.Season() != o.Season() {
		t.Errorf("smooth season %v, want %v", sm.Season(), o.Season())
	}
}

func TestSeasons_EveryHolidayPaints(t *testing.T) {
	bd := events.MonthDay{Month: time.June, Day: 1}
	for _, k := range eventart.Kinds() {
		t.Run(k.String(), func(t *testing.T) {
			var occ *events.Occurrence
			for _, o := range events.Occurrences(2026, &bd) {
				if o.Kind == k {
					occ = &o
					break
				}
			}
			if occ == nil {
				t.Fatalf("no 2026 occurrence of %v", k)
			}
			now := occ.Start.Add(12 * time.Hour)
			if a, ok := events.Active(now, &bd); !ok || a.Kind != k {
				t.Skipf("%v not active at %v", k, now)
			}
			s := New(cols, rows, seed())
			s.EnableEvents(&bd)
			s.SetTime(now, now)
			steps(s, time.Second)
			if !s.Painting() {
				t.Fatal("Painting() = false")
			}
			a := eventart.New(k, seed())
			a.Resize(cols, rows)
			r := a.Bounds()
			if r.W == 0 || r.H == 0 {
				t.Fatalf("empty bounds %+v", r)
			}
			if n := lit(paint(s), r.X0*cellW, r.Y0*cellH, (r.X0+r.W)*cellW, (r.Y0+r.H)*cellH); n == 0 {
				t.Errorf("no lit pixels inside bounds %+v", r)
			}
		})
	}
}

func TestSeasons_NoBirthdayConfigured(t *testing.T) {
	now := day(time.June, 1)
	on := New(cols, rows, seed())
	on.EnableEvents(nil)
	off := New(cols, rows, seed())
	for _, s := range []*Scene{on, off} {
		s.SetTime(now, now)
		steps(s, time.Second)
	}
	if !on.Painting() {
		t.Fatal("Painting() = false")
	}
	a := eventart.New(events.Birthday, seed())
	a.Resize(cols, rows)
	r := a.Bounds()
	x0, y0, x1, y1 := r.X0*cellW, r.Y0*cellH, (r.X0+r.W)*cellW, (r.Y0+r.H)*cellH
	if x1 <= x0 || y1 <= y0 {
		t.Fatalf("empty birthday bounds %+v", r)
	}
	pa, pb := paint(on), paint(off)
	w := cols * cellW
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			for i := range 4 {
				if pa[(y*w+x)*4+i] != pb[(y*w+x)*4+i] {
					t.Fatalf("pixel (%d,%d) differs: birthday art drawn without a birthday", x, y)
				}
			}
		}
	}
}
