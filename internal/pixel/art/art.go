// Package art holds the holiday shapes that both pixel backgrounds draw:
// the clay diya and its flame, the candle flame, the jack-o'-lantern, the
// bat, the pookalam's petal rings and the cake's tiers and candles. The
// seasons arts (internal/pixel/eventart) and the trees scene
// (internal/pixel/trees) draw them at their own sizes, so a holiday looks
// alike in both.
//
// Each shape is sized by a unit cell (cw, ch) in pixels, the cell of the
// seasons art it came from; the trees scene passes a smaller one to fit
// its dots.
package art

import (
	"math"

	"github.com/v4run/tcal/internal/scene"
)

// Pen draws the shapes, keeping a scratch buffer for their outlines. The
// zero Pen is ready to use.
type Pen struct {
	// Lite draws outlines with fewer points and leaves out the finest
	// layers, for shapes only a few pixels across, where they would not
	// show but would cost as much as ever.
	Lite bool

	pts [][2]float64
}

// Teardrop appends to p[:0] a flame outline with its round bottom at
// (x, y), half-width hw, height h and its tip pushed sideways by lean, all
// in pixels, and returns it.
func Teardrop(p [][2]float64, x, y, hw, h, lean float64) [][2]float64 {
	return teardropN(p, 18, x, y, hw, h, lean)
}

// teardropN is Teardrop traced with steps points.
func teardropN(p [][2]float64, steps int, x, y, hw, h, lean float64) [][2]float64 {
	p = p[:0]
	for i := range steps {
		u := 2 * math.Pi * float64(i) / float64(steps)
		// X peaks near 0.77 at u≈2.2; normalise to hw. Y runs -1 (tip) to 1.
		X := math.Sin(u) * math.Pow(math.Sin(u/2), 1.4) / 0.77
		Y := -math.Cos(u)
		up := (1 - Y) / 2 // 0 at the bottom, 1 at the tip
		p = append(p, [2]float64{x + hw*X + lean*up*up, y - h*up})
	}
	return p
}

// teardrop is Teardrop into the pen's scratch buffer, with fewer points
// when Lite.
func (p *Pen) teardrop(x, y, hw, h, lean float64) [][2]float64 {
	p.pts = teardropN(p.pts, p.steps(18, 8), x, y, hw, h, lean)
	return p.pts
}

// steps is full, or lite when the pen is Lite.
func (p *Pen) steps(full, lite int) int {
	if p.Lite {
		return lite
	}
	return full
}

// Scale multiplies a colour's channels by k (0..1).
func Scale(c scene.RGB, k float64) scene.RGB {
	k = min(max(k, 0), 1)
	f := func(v uint8) uint8 { return uint8(math.Round(float64(v) * k)) }
	return scene.RGB{R: f(c.R), G: f(c.G), B: f(c.B)}
}

// Lerp blends a toward b by t (0..1).
func Lerp(a, b scene.RGB, t float64) scene.RGB {
	t = min(max(t, 0), 1)
	f := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	return scene.RGB{R: f(a.R, b.R), G: f(a.G, b.G), B: f(a.B, b.B)}
}
