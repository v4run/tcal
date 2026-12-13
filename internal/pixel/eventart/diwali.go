package eventart

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/pixel/fx"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	smootheventart "github.com/v4run/tcal/internal/smooth/eventart"
)

// Lamp layout, timing and colours, copied from internal/smooth/eventart's
// diwali.go so the pixel diyas sit where the braille ones do and flicker
// at the same pace.
const (
	diyaW         = 3 // cells; the flame sits over the middle one
	diyaSpacing   = 7 // columns from one diya to the next
	diyaMin       = 5
	diyaMax       = 9
	diyaMaxH      = 6   // lamps plus room for bursts above them
	diyaFlicker   = 3.5 // flame shape changes per second, each
	diyaGlow      = 9.0 // radians per second of the flame's brightness wobble
	diyaBurstRate = 0.5 // bursts per second
	diyaMargin    = 1   // columns kept clear at each side
	diyaBurstR    = 1   // largest burst radius, in rows
)

var (
	diyaCol  = scene.RGB{R: 190, G: 105, B: 65} // terracotta
	flameCol = scene.RGB{R: 240, G: 185, B: 80} // warm gold
	flameTip = scene.RGB{R: 235, G: 120, B: 60} // orange, as a flame burns low

	flameCore = scene.RGB{R: 255, G: 240, B: 200} // the pale heart of a flame
	clayRim   = lerp(diyaCol, flameCol, 0.55)     // the lit lip of the bowl

	// flameShapes are the shapes a flame flickers between, after smooth's
	// four flame sprites: tall leaning right, tall leaning left, then short
	// leaning left and right. Lean is in cells at the tip, height in rows.
	flameShapes = [...]struct{ lean, h float64 }{
		{0.28, 0.82},
		{-0.28, 0.82},
		{-0.2, 0.62},
		{0.2, 0.62},
	}
)

// diwali is a row of diyas along the bottom edge with flickering flames,
// and the odd small burst above them.
type diwali struct {
	w, h  int
	rng   *rand.Rand
	t     float64 // seconds
	n     int     // diyas
	shape [diyaMax]int
	glow  [diyaMax]float64 // brightness wobble phase
	fw    *smootheventart.Fireworks
	pts   [][2]float64 // scratch for polygons
}

func init() {
	arts[events.Diwali] = func(rng *rand.Rand) Art {
		d := &diwali{rng: rng, fw: smootheventart.NewFireworksColors(rng, diyaBurstR, smootheventart.DiwaliCols...)}
		for i := range d.shape {
			d.shape[i] = rng.IntN(len(flameShapes))
			d.glow[i] = rng.Float64() * 2 * math.Pi
		}
		return d
	}
}

func (d *diwali) Resize(w, h int) {
	d.w, d.h = max(w, 0), max(h, 0)
	d.n = min(diyaMax, max(diyaMin, d.w/14))
	r := d.Bounds()
	d.fw.Resize(r.W, max(r.H-2, 0))
}

func (d *diwali) Step(dt time.Duration) {
	dt = max(dt, 0)
	d.t += dt.Seconds()
	p := 1 - math.Exp(-diyaFlicker*dt.Seconds())
	for i := range d.n {
		if d.rng.Float64() < p {
			d.shape[i] = (d.shape[i] + 1 + d.rng.IntN(len(flameShapes)-1)) % len(flameShapes)
		}
	}
	d.fw.Step(dt, diyaBurstRate)
}

func (d *diwali) SetTime(time.Time, events.Occurrence) {}

// Bounds is a strip centered on the bottom edge: the lamps on the last two
// rows and burst room above, shrinking on short screens.
func (d *diwali) Bounds() smootheventart.Region {
	bw := (d.n-1)*diyaSpacing + diyaW
	bh := min(diyaMaxH, d.h/6)
	if bh < 2 || d.w < bw+2*diyaMargin {
		return smootheventart.Region{}
	}
	return smootheventart.Region{X0: (d.w - bw) / 2, Y0: d.h - bh, W: bw, H: bh}
}

func (d *diwali) Paint(c *pixels.Canvas, b scene.Box) {
	r := d.Bounds()
	if r.W == 0 || r.Touches(b) {
		return
	}
	fx.Fireworks(c, d.fw.Bursts(), float64(r.X0), float64(r.Y0))
	cw, ch := c.Cell()
	top := float64(r.Y0) * ch // the region's top edge, in pixels
	base := float64(r.Y0 + r.H - 1)
	for i := range d.n {
		x := float64(r.X0 + i*diyaSpacing)
		k := 0.5 + 0.5*math.Sin(diyaGlow*d.t+d.glow[i])
		d.lamp(c, x*cw, base*ch, cw, ch)
		d.flame(c, (x+1.5)*cw, (base+0.1)*ch, cw, ch, top, flameShapes[d.shape[i]], k)
	}
}

// lamp draws a clay diya whose 3-cell row starts at pixel (x, y): a
// shallow bowl with raised tips, shaded underneath, on a small foot, its
// rim catching the flame's light.
func (d *diwali) lamp(c *pixels.Canvas, x, y, cw, ch float64) {
	at := func(u, v float64) [2]float64 { return [2]float64{x + u*cw, y + v*ch} }
	// bowl traces the rim from tip to tip, then the underside back, a half
	// ellipse of depth deep (rows) below rim height v0.
	bowl := func(inset, v0, deep float64) [][2]float64 {
		p := d.pts[:0]
		p = append(p, at(0.05+inset, v0-0.14), at(0.75, v0+0.04), at(2.25, v0+0.04), at(2.95-inset, v0-0.16))
		const steps = 10
		for s := 0; s <= steps; s++ {
			a := math.Pi * float64(s) / steps // 0 at the right tip, π at the left
			p = append(p, at(1.5+(1.42-inset)*math.Cos(a), v0+deep*math.Sin(a)))
		}
		d.pts = p
		return p
	}
	shade := scale(diyaCol, 0.62)
	// Foot, then the bowl in shade, then its lit upper body.
	c.Polygon([][2]float64{at(1.05, 0.62), at(1.95, 0.62), at(2.1, 0.9), at(0.9, 0.9)}, scale(diyaCol, 0.5), 0.9)
	c.Polygon(bowl(0, 0.24, 0.52), shade, 0.92)
	c.Polygon(bowl(0.12, 0.24, 0.34), diyaCol, 0.92)
	// The dark inside of the bowl showing past the rim, and the lit lip.
	c.Ellipse(x+1.5*cw, y+0.27*ch, 1.22*cw, 0.07*ch, 0, scale(diyaCol, 0.4), 0.9)
	r := max(0.6, 0.06*ch)
	c.Line(x+0.12*cw, y+0.12*ch, x+0.8*cw, y+0.31*ch, r, clayRim, 0.85)
	c.Line(x+0.8*cw, y+0.31*ch, x+2.2*cw, y+0.31*ch, r, clayRim, 0.85)
	c.Line(x+2.2*cw, y+0.31*ch, x+2.88*cw, y+0.1*ch, r, clayRim, 0.85)
}

// flame draws a teardrop flame standing on the wick at pixel (x, y), in
// shape s with brightness k (0..1), and its glow, which stays below the
// region's top edge at pixel row top.
func (d *diwali) flame(c *pixels.Canvas, x, y, cw, ch, top float64, s struct{ lean, h float64 }, k float64) {
	h := s.h * ch
	col := lerp(flameTip, flameCol, 0.4+0.6*k)
	cy := y - 0.45*h
	c.Glow(x, cy, 1.5*cw, min(0.9*ch, cy-top), col, 0.3+0.15*k)
	c.Polygon(d.teardrop(x, y, 0.42*cw, h, s.lean*cw), col, 0.95)
	c.Polygon(d.teardrop(x, y-0.06*ch, 0.2*cw, 0.5*h, 0.5*s.lean*cw), lerp(flameCol, flameCore, 0.5+0.4*k), 0.9)
	c.Line(x, y, x, y-0.08*ch, max(0.5, 0.04*ch), scale(diyaCol, 0.3), 0.9) // the wick
}

// teardrop is a flame outline with its round bottom at (x, y), half-width
// hw, height h and its tip pushed sideways by lean, all in pixels.
func (d *diwali) teardrop(x, y, hw, h, lean float64) [][2]float64 {
	const steps = 18
	p := d.pts[:0]
	for i := range steps {
		u := 2 * math.Pi * float64(i) / steps
		// X peaks near 0.77 at u≈2.2; normalise to hw. Y runs -1 (tip) to 1.
		X := math.Sin(u) * math.Pow(math.Sin(u/2), 1.4) / 0.77
		Y := -math.Cos(u)
		up := (1 - Y) / 2 // 0 at the bottom, 1 at the tip
		p = append(p, [2]float64{x + hw*X + lean*up*up, y - h*up})
	}
	d.pts = p
	return p
}
