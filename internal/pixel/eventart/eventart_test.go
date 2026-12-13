package eventart

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	smootheventart "github.com/v4run/tcal/internal/smooth/eventart"
)

const cellW, cellH = 8, 16

var (
	emptyBox = scene.Box{X0: 0, X1: 0, Y0: -1, Y1: -1}
	sizes    = [][2]int{{80, 24}, {200, 60}}
	birthday = events.MonthDay{Month: time.June, Day: 1}
)

// occurrence is k's 2026 occurrence, with the birthday on June 1.
func occurrence(t *testing.T, k events.Kind) events.Occurrence {
	t.Helper()
	for _, o := range events.Occurrences(2026, &birthday) {
		if o.Kind == k {
			return o
		}
	}
	t.Fatalf("no 2026 occurrence of %v", k)
	return events.Occurrence{}
}

// newArt returns k's art sized w×h, its time set six hours into k's 2026
// occurrence (midnight for New Year), stepped for 3 s at 20 fps.
func newArt(t *testing.T, k events.Kind, w, h int) Art {
	t.Helper()
	a := New(k, rand.New(rand.NewPCG(1, 2)))
	if a == nil {
		t.Fatalf("New(%v) = nil", k)
	}
	o := occurrence(t, k)
	a.SetTime(o.Start.Add(6*time.Hour), o)
	a.Resize(w, h)
	for range 60 {
		a.Step(50 * time.Millisecond)
	}
	return a
}

// paint paints a onto a fresh w×h-cell canvas and exports it unmasked.
func paint(a Art, w, h int, b scene.Box) []byte {
	var c pixels.Canvas
	c.Reset(w, h, cellW, cellH)
	a.Paint(&c, b)
	return c.Export(nil, pixels.Mask{})
}

// eachArt runs f for every kind with pixel art at every test size.
func eachArt(t *testing.T, f func(t *testing.T, k events.Kind, w, h int)) {
	for _, k := range Kinds() {
		for _, sz := range sizes {
			t.Run(fmt.Sprintf("%v/%dx%d", k, sz[0], sz[1]), func(t *testing.T) { f(t, k, sz[0], sz[1]) })
		}
	}
}

func TestNew_MatchesKinds(t *testing.T) {
	ks := Kinds()
	for _, want := range []events.Kind{events.Christmas, events.Diwali, events.NewYear, events.Vishu, events.Eid, events.LunarNewYear} {
		if !slices.Contains(ks, want) {
			t.Errorf("Kinds() = %v, missing %v", ks, want)
		}
	}
	smooth := smootheventart.Kinds()
	for _, k := range ks {
		if New(k, rand.New(rand.NewPCG(1, 2))) == nil {
			t.Errorf("New(%v) = nil", k)
		}
		if !slices.Contains(smooth, k) {
			t.Errorf("%v has pixel art but no smooth art", k)
		}
	}
	if a := New(events.Kind(-1), rand.New(rand.NewPCG(1, 2))); a != nil {
		t.Errorf("New(unknown) = %T, want nil", a)
	}
}

func TestArts_BoundsMatchSmooth(t *testing.T) {
	eachArt(t, func(t *testing.T, k events.Kind, w, h int) {
		a := newArt(t, k, w, h)
		s := smootheventart.New(k, rand.New(rand.NewPCG(1, 2)))
		s.Resize(w, h)
		if got, want := a.Bounds(), s.Bounds(); got != want {
			t.Errorf("Bounds() = %+v, want %+v", got, want)
		}
	})
}

func TestArts_PaintsOnlyInsideBounds(t *testing.T) {
	eachArt(t, func(t *testing.T, k events.Kind, w, h int) {
		a := newArt(t, k, w, h)
		r := a.Bounds()
		if r.W == 0 {
			t.Fatalf("Bounds() empty at %dx%d", w, h)
		}
		px := paint(a, w, h, emptyBox)
		x0, y0 := r.X0*cellW, r.Y0*cellH
		x1, y1 := (r.X0+r.W)*cellW, (r.Y0+r.H)*cellH
		n := 0
		for i := 3; i < len(px); i += 4 {
			if px[i] == 0 {
				continue
			}
			p := i / 4
			x, y := p%(w*cellW), p/(w*cellW)
			if x < x0 || x >= x1 || y < y0 || y >= y1 {
				t.Fatalf("pixel (%d, %d) painted outside bounds %+v", x, y, r)
			}
			n++
		}
		if n == 0 {
			t.Error("nothing painted")
		}
	})
}

func TestArts_HideWholeAndTooSmall(t *testing.T) {
	blank := func(t *testing.T, px []byte, what string) {
		t.Helper()
		for i := 3; i < len(px); i += 4 {
			if px[i] != 0 {
				t.Fatalf("pixel %d painted %s", i/4, what)
			}
		}
	}
	eachArt(t, func(t *testing.T, k events.Kind, w, h int) {
		a := newArt(t, k, w, h)
		r := a.Bounds()
		// A box whose bottom-right cell is the top-left cell of the bounds.
		b := scene.Box{X0: r.X0 - 10, X1: r.X0 + 1, Y0: r.Y0 - 5, Y1: r.Y0}
		if !r.Touches(b) {
			t.Fatalf("test box %+v does not touch %+v", b, r)
		}
		blank(t, paint(a, w, h, b), "while bounds touch the box")

		a = newArt(t, k, 10, 5)
		blank(t, paint(a, 10, 5, emptyBox), "at 10x5")
	})
}

func TestArts_Animates(t *testing.T) {
	eachArt(t, func(t *testing.T, k events.Kind, w, h int) {
		a := newArt(t, k, w, h)
		before := paint(a, w, h, emptyBox)
		for range 40 {
			a.Step(50 * time.Millisecond)
		}
		if bytes.Equal(before, paint(a, w, h, emptyBox)) {
			t.Error("frame identical after 2s")
		}
	})
}

func TestChristmas_PaintsWholeTree(t *testing.T) {
	const w, h = 80, 24
	px := paint(newArt(t, events.Christmas, w, h), w, h, emptyBox)
	n := 0
	for i := 3; i < len(px); i += 4 {
		if px[i] != 0 {
			n++
		}
	}
	if n < 200 {
		t.Errorf("painted %d pixels, want at least 200", n)
	}
}

func TestOnam_RingsGrowByDay(t *testing.T) {
	const w, h = 80, 24
	o := occurrence(t, events.Onam)
	lit := func(now time.Time) int {
		a := New(events.Onam, rand.New(rand.NewPCG(1, 2)))
		a.SetTime(now, o)
		a.Resize(w, h)
		px := paint(a, w, h, emptyBox)
		n := 0
		for i := 3; i < len(px); i += 4 {
			if px[i] != 0 {
				n++
			}
		}
		return n
	}
	first, last := lit(o.Start.Add(6*time.Hour)), lit(o.End.Add(-6*time.Hour))
	if first == 0 || first >= last {
		t.Errorf("lit pixels on day 1 = %d, last day = %d; want 0 < day 1 < last day", first, last)
	}
}

func TestKinds_All13(t *testing.T) {
	ks := Kinds()
	if len(ks) != 13 {
		t.Errorf("len(Kinds()) = %d, want 13: %v", len(ks), ks)
	}
	if smooth := smootheventart.Kinds(); !slices.Equal(ks, smooth) {
		t.Errorf("Kinds() = %v, want smooth's %v", ks, smooth)
	}
}
