package eventart

import (
	"bytes"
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

var emptyBox = scene.Box{X0: 0, X1: 0, Y0: -1, Y1: -1}

func newChristmas(t *testing.T, w, h int) Art {
	t.Helper()
	a := New(events.Christmas, rand.New(rand.NewPCG(1, 2)))
	if a == nil {
		t.Fatal("New(Christmas) = nil")
	}
	now := time.Date(2026, time.December, 25, 12, 0, 0, 0, time.UTC)
	a.SetTime(now, events.Occurrence{Kind: events.Christmas, Start: now.Add(-12 * time.Hour), End: now.Add(12 * time.Hour)})
	a.Resize(w, h)
	return a
}

// paint paints a onto a fresh w×h-cell canvas and exports it unmasked.
func paint(a Art, w, h int, b scene.Box) []byte {
	var c pixels.Canvas
	c.Reset(w, h, cellW, cellH)
	a.Paint(&c, b)
	return c.Export(nil, pixels.Mask{})
}

func TestNew_OnlyChristmas(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	if New(events.Christmas, rng) == nil {
		t.Error("New(Christmas) = nil")
	}
	if a := New(events.Diwali, rng); a != nil {
		t.Errorf("New(Diwali) = %T, want nil", a)
	}
	if got, want := Kinds(), []events.Kind{events.Christmas}; !slices.Equal(got, want) {
		t.Errorf("Kinds() = %v, want %v", got, want)
	}
}

func TestChristmas_BoundsMatchSmooth(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {200, 60}} {
		a := newChristmas(t, sz[0], sz[1])
		s := smootheventart.New(events.Christmas, rand.New(rand.NewPCG(1, 2)))
		s.Resize(sz[0], sz[1])
		if got, want := a.Bounds(), s.Bounds(); got != want {
			t.Errorf("%dx%d: Bounds() = %+v, want %+v", sz[0], sz[1], got, want)
		}
	}
}

func TestChristmas_PaintsOnlyInsideBounds(t *testing.T) {
	const w, h = 80, 24
	a := newChristmas(t, w, h)
	r := a.Bounds()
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
	if n < 200 {
		t.Errorf("painted %d pixels, want at least 200", n)
	}
}

func TestChristmas_HidesWholeWhenTouchingBox(t *testing.T) {
	const w, h = 80, 24
	a := newChristmas(t, w, h)
	r := a.Bounds()
	// A box whose bottom-right cell is the top-left cell of the bounds.
	b := scene.Box{X0: r.X0 - 10, X1: r.X0 + 1, Y0: r.Y0 - 5, Y1: r.Y0}
	if !r.Touches(b) {
		t.Fatalf("test box %+v does not touch %+v", b, r)
	}
	px := paint(a, w, h, b)
	for i := 3; i < len(px); i += 4 {
		if px[i] != 0 {
			t.Fatalf("pixel %d painted while bounds touch the box", i/4)
		}
	}
}

func TestChristmas_LightsChangeOverTime(t *testing.T) {
	const w, h = 80, 24
	a := newChristmas(t, w, h)
	before := paint(a, w, h, emptyBox)
	a.Step(2 * time.Second)
	after := paint(a, w, h, emptyBox)
	r := a.Bounds()
	stride := w * cellW * 4
	for y := r.Y0 * cellH; y < (r.Y0+r.H)*cellH; y++ {
		row := y * stride
		lo, hi := row+r.X0*cellW*4, row+(r.X0+r.W)*cellW*4
		if !bytes.Equal(before[lo:hi], after[lo:hi]) {
			return
		}
	}
	t.Error("tree pixels identical after 2s; lights should change")
}

func TestChristmas_TooSmallPaintsNothing(t *testing.T) {
	a := newChristmas(t, 14, 24)
	if r := a.Bounds(); r.W != 0 || r.H != 0 {
		t.Errorf("Bounds() = %+v, want empty", r)
	}
	px := paint(a, 14, 24, emptyBox)
	for i := 3; i < len(px); i += 4 {
		if px[i] != 0 {
			t.Fatalf("pixel %d painted at 14x24", i/4)
		}
	}
}
