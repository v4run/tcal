package trees

import (
	"math/rand/v2"
	"reflect"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	smoothtrees "github.com/v4run/tcal/internal/smooth/trees"
	"github.com/v4run/tcal/internal/treesim"
)

const (
	cols, rows   = 100, 30
	cellW, cellH = 8, 16
	dt           = 33 * time.Millisecond
)

var (
	box      = scene.Box{X0: 35, X1: 65, Y0: 4, Y1: 20}
	emptyBox = scene.Box{Y0: -1, Y1: -1}
)

func seed() *rand.Rand { return rand.New(rand.NewPCG(1, 2)) }

func day(m time.Month, d int) time.Time { return time.Date(2026, m, d, 12, 0, 0, 0, time.Local) }

// during returns a time inside kind's 2026 occurrence.
func during(t *testing.T, k events.Kind) time.Time {
	t.Helper()
	for _, o := range events.Occurrences(2026, nil) {
		if o.Kind == k {
			return o.Start.Add(time.Hour)
		}
	}
	t.Fatalf("no %v in 2026", k)
	return time.Time{}
}

func canvas() *pixels.Canvas {
	var c pixels.Canvas
	c.Reset(cols, rows, cellW, cellH)
	return &c
}

// lit counts pixels with any alpha in the pixel columns [x0,x1).
func lit(img []byte, x0, x1 int) int {
	w := cols * cellW
	n := 0
	for y := range rows * cellH {
		for x := x0; x < x1; x++ {
			if img[(y*w+x)*4+3] > 0 {
				n++
			}
		}
	}
	return n
}

func TestPixelTrees_EachSeasonPaints(t *testing.T) {
	for _, m := range []time.Month{time.January, time.April, time.July, time.October} {
		s := New(cols, rows, seed())
		s.SetTime(day(m, 15), day(m, 15))
		c := canvas()
		s.Paint(c, box)
		for range 60 {
			s.Step(dt)
		}
		if !s.Painting() {
			t.Errorf("%v: Painting() = false", m)
		}
		c.Clear()
		s.Paint(c, box)
		img := c.Export(nil, pixels.Mask{})
		if n := lit(img, 0, box.X0*cellW); n == 0 {
			t.Errorf("%v: nothing in the left margin", m)
		}
		if n := lit(img, box.X1*cellW, cols*cellW); n == 0 {
			t.Errorf("%v: nothing in the right margin", m)
		}
	}
}

func TestPixelTrees_BoxRefitMatchesSmooth(t *testing.T) {
	p := New(cols, rows, seed())
	sm := smoothtrees.New(cols, rows, seed())
	now := day(time.July, 15)
	p.SetTime(now, now)
	sm.SetTime(now, now)
	c := canvas()
	p.Paint(c, box)
	sm.Glyph(0, 0, box)
	if !reflect.DeepEqual(p.sim.Trees(), sm.Sim().Trees()) {
		t.Fatal("trees differ after the box")
	}
	for range 30 {
		p.Step(dt)
		sm.Step(dt)
	}
	p.Paint(c, emptyBox)
	sm.Glyph(0, 0, emptyBox)
	if !reflect.DeepEqual(p.sim.Trees(), sm.Sim().Trees()) {
		t.Fatal("trees differ after an empty box")
	}
}

func TestPixelTrees_MotionMatchesSmooth(t *testing.T) {
	for _, m := range []time.Month{time.January, time.October} {
		p := New(cols, rows, seed())
		sm := smoothtrees.New(cols, rows, seed())
		now := day(m, 15)
		p.SetTime(now, now)
		sm.SetTime(now, now)
		c := canvas()
		p.Paint(c, box)
		sm.Glyph(0, 0, box)
		for i := range 600 {
			p.Step(dt)
			sm.Step(dt)
			if i%50 == 0 {
				c.Clear()
				p.Paint(c, box)
				sm.Glyph(0, 0, box)
			}
		}
		ps, ss := p.sim, sm.Sim()
		if !reflect.DeepEqual(ps.Leaves(), ss.Leaves()) {
			t.Errorf("%v: leaves differ", m)
		}
		if !reflect.DeepEqual(ps.Flakes(), ss.Flakes()) {
			t.Errorf("%v: flakes differ", m)
		}
		pb, pok := ps.Bird()
		sb, sok := ss.Bird()
		if pb != sb || pok != sok {
			t.Errorf("%v: bird %+v %v, want %+v %v", m, pb, pok, sb, sok)
		}
	}
}

// diwaliHandsOff makes the scene hand Diwali to the braille renderer, as
// it would a holiday it had no art for, until the test ends.
func diwaliHandsOff(t *testing.T) {
	t.Helper()
	old := handsOff
	handsOff = func(k events.Kind) bool { return k == events.Diwali }
	t.Cleanup(func() { handsOff = old })
}

func TestPixelTrees_HandoffKeepsSim(t *testing.T) {
	diwaliHandsOff(t)
	xmas, diwali := during(t, events.Christmas), during(t, events.Diwali)
	p := New(cols, rows, seed())
	p.EnableEvents(nil)
	sm := smoothtrees.New(cols, rows, seed())
	sm.EnableEvents(nil)
	c := canvas()
	var trees []treesim.Tree
	for round, now := range []time.Time{xmas, diwali, xmas, diwali} {
		p.SetTime(now, now)
		sm.SetTime(now, now)
		if now == xmas {
			p.Paint(c, box)
		} else {
			p.Glyph(0, 0, box)
		}
		sm.Glyph(0, 0, box)
		for range 40 {
			p.Step(dt)
			sm.Step(dt)
		}
		if trees == nil {
			trees = p.sim.Trees()
		} else if !reflect.DeepEqual(p.sim.Trees(), trees) {
			t.Fatalf("round %d: the trees changed", round)
		}
		if now == xmas {
			if !p.Painting() {
				t.Errorf("round %d: not painting at Christmas", round)
			}
			if g := p.Glyph(3, 3, box); g != 0 {
				t.Errorf("round %d: Glyph = %q while painting", round, g)
			}
			continue
		}
		if p.Painting() {
			t.Errorf("round %d: painting at Diwali", round)
		}
		for y := range rows {
			for x := range cols {
				g, w := p.Glyph(x, y, box), sm.Glyph(x, y, box)
				if g != w || p.RGB(x, y, box) != sm.RGB(x, y, box) {
					t.Fatalf("round %d: cell %d,%d is %q %v, want %q %v", round, x, y, g, p.RGB(x, y, box), w, sm.RGB(x, y, box))
				}
			}
		}
	}
}

func TestPixelTrees_SeasonChangeDuringHandoff(t *testing.T) {
	diwaliHandsOff(t)
	diwali := during(t, events.Diwali)
	s := New(cols, rows, seed())
	s.EnableEvents(nil)
	s.SetTime(diwali, diwali)
	s.Glyph(0, 0, box)
	for range 10 {
		s.Step(dt)
	}
	s.SetTime(diwali, day(time.January, 15))
	s.Step(dt)
	crown := map[scene.RGB]bool{}
	for _, m := range []time.Month{time.April, time.July, time.October} {
		sim := treesim.New(cols, rows, seed())
		sim.SetTime(day(m, 15), day(m, 15))
		for _, col := range sim.Look().Crown {
			crown[col] = true
		}
	}
	any := false
	for y := range rows {
		for x := range cols {
			if s.Glyph(x, y, box) == 0 {
				continue
			}
			any = true
			if col := s.RGB(x, y, box); crown[col] {
				t.Fatalf("cell %d,%d has crown colour %v in winter", x, y, col)
			}
		}
	}
	if !any {
		t.Fatal("no glyphs during the handoff")
	}
}

func TestPixelTrees_SmoothContinues(t *testing.T) {
	s := New(cols, rows, seed())
	now := day(time.October, 15)
	s.SetTime(now, now)
	s.Paint(canvas(), box)
	s.Step(dt)
	sm := s.Smooth()
	st, ok := sm.(*smoothtrees.Scene)
	if !ok {
		t.Fatalf("Smooth() is %T, want *smoothtrees.Scene", sm)
	}
	if st.Sim() != s.sim {
		t.Fatal("Smooth() draws a different simulation")
	}
	before := s.sim.Time()
	st.Step(dt)
	if s.sim.Time() <= before {
		t.Error("stepping the smooth scene did not advance the simulation")
	}
	if st.Glyph(0, 0, box); st.Sim().Trees() == nil {
		t.Error("no trees after the handoff")
	}
}

func TestPixelTrees_ZeroSize(t *testing.T) {
	s := New(0, 0, seed())
	s.SetTime(day(time.October, 15), day(time.October, 15))
	s.Step(dt)
	var c pixels.Canvas
	c.Reset(0, 0, cellW, cellH)
	s.Paint(&c, emptyBox)
	s.Glyph(0, 0, emptyBox)
	s.Resize(10, 5)
	s.Step(dt)
	c.Reset(10, 5, cellW, cellH)
	s.Paint(&c, emptyBox)
}
