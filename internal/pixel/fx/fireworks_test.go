package fx

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	"github.com/v4run/tcal/internal/smooth/eventart"
)

const cw, ch = 8.0, 16.0

// lit calls f with every pixel of c that has any alpha.
func lit(c *pixels.Canvas, f func(x, y int)) int {
	w, h := c.Size()
	px := c.Export(nil, pixels.Mask{})
	n := 0
	for y := range h {
		for x := range w {
			if px[(y*w+x)*4+3] > 0 {
				n++
				f(x, y)
			}
		}
	}
	return n
}

func TestFX_PaintsWithinRadius(t *testing.T) {
	col := scene.RGB{R: 230, G: 180, B: 90}
	ages := []eventart.Burst{
		{Grow: 0, Flash: true},
		{Grow: 0.5, Flash: false},
		{Grow: 1},
		{Grow: 1, Fade: 0.5, Droop: 0.3},
		{Grow: 1, Fade: 0.95, Droop: 0.7},
	}
	for _, a := range ages {
		b := a
		b.X, b.Y, b.R, b.Spin, b.Col, b.Sparks = 20, 6, 2, 0.4, col, 16
		var c pixels.Canvas
		c.Reset(40, 12, cw, ch)
		const ox, oy = 1, 0.5
		Fireworks(&c, []eventart.Burst{b}, ox, oy)
		cx, cy := (ox+b.X)*cw, (oy+b.Y+b.Droop)*ch
		n := lit(&c, func(x, y int) {
			// Round on screen: R rows of radius is 2R columns.
			dx := (float64(x) + 0.5 - cx) / (2 * cw)
			dy := (float64(y) + 0.5 - cy) / ch
			if d := math.Hypot(dx, dy); d > b.R+1 {
				t.Errorf("%+v: pixel (%d, %d) is %.2f cells from the centre, past R+1", b, x, y, d)
			}
		})
		if n == 0 {
			t.Errorf("%+v: nothing painted", b)
		}
	}
}

// Every burst a small patch can hold paints inside the patch, across its
// whole life.
func TestFX_SmallPatch(t *testing.T) {
	for seed := range uint64(20) {
		f := eventart.NewFireworksColors(rand.New(rand.NewPCG(seed, 9)), 1, eventart.NewYearCols...)
		f.Resize(8, 3)
		const ox, oy = 3, 2
		painted := 0
		for range 120 {
			f.Step(25*time.Millisecond, 4)
			var c pixels.Canvas
			c.Reset(16, 8, cw, ch)
			Fireworks(&c, f.Bursts(), ox, oy)
			painted += lit(&c, func(x, y int) {
				if x < ox*cw || x >= (ox+8)*cw || y < oy*ch || y >= (oy+3)*ch {
					t.Fatalf("seed %d: pixel (%d, %d) outside the patch", seed, x, y)
				}
			})
		}
		if painted == 0 {
			t.Errorf("seed %d: nothing painted in the patch", seed)
		}
	}
}

func TestFX_EmptyAndZeroCell(t *testing.T) {
	var c pixels.Canvas
	Fireworks(&c, []eventart.Burst{{X: 1, Y: 1, R: 1, Grow: 1, Sparks: 12}}, 0, 0)
	c.Reset(4, 4, 0, 0)
	Fireworks(&c, []eventart.Burst{{X: 1, Y: 1, R: 1, Grow: 1, Sparks: 12}}, 0, 0)
	c.Reset(4, 4, cw, ch)
	Fireworks(&c, nil, 0, 0)
	if n := lit(&c, func(int, int) {}); n != 0 {
		t.Errorf("no bursts lit %d pixels", n)
	}
}

// Sparks thin out in the golden-ratio order as the fade advances.
func TestFX_FadeThins(t *testing.T) {
	count := func(fade float64) int {
		var c pixels.Canvas
		c.Reset(40, 12, cw, ch)
		Fireworks(&c, []eventart.Burst{{X: 20, Y: 6, R: 2, Col: scene.RGB{R: 255}, Grow: 1, Fade: fade, Sparks: 16}}, 0, 0)
		return lit(&c, func(int, int) {})
	}
	if full, late := count(0), count(0.8); late >= full {
		t.Errorf("lit at no fade %d, late fade %d; want fewer late", full, late)
	}
}
