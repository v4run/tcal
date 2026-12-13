package art

import (
	"math"

	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
)

// Flame and clay colours, after internal/smooth/eventart's diwali.go.
var (
	DiyaCol   = scene.RGB{R: 190, G: 105, B: 65}  // terracotta
	FlameCol  = scene.RGB{R: 240, G: 185, B: 80}  // warm gold
	FlameTip  = scene.RGB{R: 235, G: 120, B: 60}  // orange, as a flame burns low
	FlameCore = scene.RGB{R: 255, G: 240, B: 200} // the pale heart of a flame
	clayRim   = Lerp(DiyaCol, FlameCol, 0.55)     // the lit lip of the bowl
)

// FlameShape is a flame's lean at the tip, in cells, and its height, in
// rows.
type FlameShape struct{ Lean, H float64 }

// FlameShapes are the shapes a flame flickers between, after smooth's four
// flame sprites: tall leaning right, tall leaning left, then short leaning
// left and right.
var FlameShapes = [...]FlameShape{
	{0.28, 0.82},
	{-0.28, 0.82},
	{-0.2, 0.62},
	{0.2, 0.62},
}

// Diya draws a clay diya whose 3-cell row starts at pixel (x, y): a
// shallow bowl with raised tips, shaded underneath, on a small foot, its
// rim catching the flame's light. Its wick is at (x+1.5cw, y+0.1ch).
func (p *Pen) Diya(c *pixels.Canvas, x, y, cw, ch float64) {
	at := func(u, v float64) [2]float64 { return [2]float64{x + u*cw, y + v*ch} }
	// bowl traces the rim from tip to tip, then the underside back, a half
	// ellipse of depth deep (rows) below rim height v0.
	bowl := func(inset, v0, deep float64) [][2]float64 {
		q := p.pts[:0]
		q = append(q, at(0.05+inset, v0-0.14), at(0.75, v0+0.04), at(2.25, v0+0.04), at(2.95-inset, v0-0.16))
		steps := p.steps(10, 3)
		for s := 0; s <= steps; s++ {
			a := math.Pi * float64(s) / float64(steps) // 0 at the right tip, π at the left
			q = append(q, at(1.5+(1.42-inset)*math.Cos(a), v0+deep*math.Sin(a)))
		}
		p.pts = q
		return q
	}
	shade := Scale(DiyaCol, 0.62)
	// Foot, then the bowl in shade, then its lit upper body; a lite bowl
	// is one shape, a shade between the two.
	c.Polygon([][2]float64{at(1.05, 0.62), at(1.95, 0.62), at(2.1, 0.9), at(0.9, 0.9)}, Scale(DiyaCol, 0.5), 0.9)
	if p.Lite {
		c.Polygon(bowl(0, 0.24, 0.48), Lerp(shade, DiyaCol, 0.6), 0.92)
	} else {
		c.Polygon(bowl(0, 0.24, 0.52), shade, 0.92)
		c.Polygon(bowl(0.12, 0.24, 0.34), DiyaCol, 0.92)
	}
	// The dark inside of the bowl showing past the rim, and the lit lip.
	c.Ellipse(x+1.5*cw, y+0.27*ch, 1.22*cw, 0.07*ch, 0, Scale(DiyaCol, 0.4), 0.9)
	r := max(0.6, 0.06*ch)
	c.Line(x+0.12*cw, y+0.12*ch, x+0.8*cw, y+0.31*ch, r, clayRim, 0.85)
	c.Line(x+0.8*cw, y+0.31*ch, x+2.2*cw, y+0.31*ch, r, clayRim, 0.85)
	c.Line(x+2.2*cw, y+0.31*ch, x+2.88*cw, y+0.1*ch, r, clayRim, 0.85)
}

// DiyaFlame draws a teardrop flame standing on the wick at pixel (x, y),
// in shape s with brightness k (0..1), and its glow, which stays below
// pixel row top.
func (p *Pen) DiyaFlame(c *pixels.Canvas, x, y, cw, ch, top float64, s FlameShape, k float64) {
	h := s.H * ch
	col := Lerp(FlameTip, FlameCol, 0.4+0.6*k)
	cy := y - 0.45*h
	c.Glow(x, cy, 1.5*cw, min(0.9*ch, cy-top), col, 0.3+0.15*k)
	c.Polygon(p.teardrop(x, y, 0.42*cw, h, s.Lean*cw), col, 0.95)
	core := Lerp(FlameCol, FlameCore, 0.5+0.4*k)
	if p.Lite {
		// The heart as a small oval: too small to tell from a teardrop.
		c.Ellipse(x+0.12*s.Lean*cw, y-0.06*ch-0.22*h, 0.2*cw, 0.25*h, 0, core, 0.9)
	} else {
		c.Polygon(p.teardrop(x, y-0.06*ch, 0.2*cw, 0.5*h, 0.5*s.Lean*cw), core, 0.9)
	}
	c.Line(x, y, x, y-0.08*ch, max(0.5, 0.04*ch), Scale(DiyaCol, 0.3), 0.9) // the wick
}

// CandleFlame draws a candle flame standing at pixel (x, y), in shape s
// with brightness k (0..1), with a glow that stays below pixel row top.
func (p *Pen) CandleFlame(c *pixels.Canvas, x, y, cw, ch, top float64, s FlameShape, k float64) {
	h := 0.85 * s.H * ch
	col := Lerp(FlameTip, FlameCol, 0.4+0.6*k)
	cy := y - 0.45*h
	c.Glow(x, cy, 1.2*cw, min(0.75*ch, cy-top), col, 0.28+0.14*k)
	c.Polygon(p.teardrop(x, y, 0.3*cw, h, 0.8*s.Lean*cw), col, 0.95)
	c.Polygon(p.teardrop(x, y-0.04*ch, 0.14*cw, 0.5*h, 0.4*s.Lean*cw), Lerp(FlameCol, FlameCore, 0.5+0.4*k), 0.9)
	c.Line(x, y+0.02*ch, x, y-0.06*ch, max(0.4, 0.03*ch), Scale(FlameTip, 0.25), 0.9) // the wick
}
