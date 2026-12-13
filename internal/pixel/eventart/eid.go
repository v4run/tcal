package eventart

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	smootheventart "github.com/v4run/tcal/internal/smooth/eventart"
)

// Moon and lantern sizes, layout and colours, copied from
// internal/smooth/eventart's eid.go so the pixel scene sits where the
// braille one does and its lanterns swing at the same pace.
const (
	moonW = 8 // cells
	moonH = 4

	fanousW      = 3 // cells
	fanousRows   = 3
	fanousMaxStr = 3
	fanousSlot   = fanousW + 3
	eidMaxLamps  = 3
	eidH         = fanousMaxStr + fanousRows
	eidMargin    = 2 // columns kept clear of the right edge
	eidGap       = 2 // columns between the last lantern and the moon

	// The crescent is a disc less an inner disc of moonInner its radius,
	// moved moonShift radii right, as smooth's sprite is.
	moonInner = 0.8
	moonShift = 0.5

	fanousGlow = 2.2 // radians per second of the lamplight's slow wobble
)

var (
	moonCol   = scene.RGB{R: 235, G: 232, B: 210} // pale moonlight
	fanousCol = scene.RGB{R: 225, G: 180, B: 90}  // brass

	fanousLight = scene.RGB{R: 250, G: 205, B: 120} // warm light in the windows
)

// eid is a pale crescent in the top-right corner with a few brass lanterns
// swinging beside it.
type eid struct {
	w, h  int
	t     float64 // seconds
	n     int
	str   [eidMaxLamps]int
	phase [eidMaxLamps]float64
	pts   [][2]float64 // scratch for polygons
}

func init() {
	arts[events.Eid] = func(rng *rand.Rand) Art {
		e := &eid{}
		for i := range e.str {
			e.str[i] = 1 + rng.IntN(fanousMaxStr)
			e.phase[i] = rng.Float64() * 2 * math.Pi
		}
		return e
	}
}

// fanousAnchor is the region-local column lantern i hangs from. Copied
// from internal/smooth/eventart.
func fanousAnchor(i int) float64 {
	return 1 + float64(i*fanousSlot) + float64(fanousSlot)/2
}

func (e *eid) lamps() int {
	if e.w >= 100 {
		return 3
	}
	return 2
}

func (e *eid) Resize(w, h int) {
	e.w, e.h = max(w, 0), max(h, 0)
	e.n = e.lamps()
}

func (e *eid) Step(dt time.Duration) { e.t += max(dt, 0).Seconds() }

func (e *eid) SetTime(time.Time, events.Occurrence) {}

// Bounds is the top-right corner: the lanterns, then the moon.
func (e *eid) Bounds() smootheventart.Region {
	bw := 1 + e.lamps()*fanousSlot + eidGap + moonW
	if e.w < bw+eidMargin+1 || e.h < 3*eidH {
		return smootheventart.Region{}
	}
	return smootheventart.Region{X0: e.w - eidMargin - bw, Y0: 0, W: bw, H: eidH}
}

func (e *eid) Paint(c *pixels.Canvas, b scene.Box) {
	r := e.Bounds()
	if r.W == 0 || r.Touches(b) {
		return
	}
	cw, ch := c.Cell()
	x0, y0 := float64(r.X0)*cw, float64(r.Y0)*ch
	x1, y1 := float64(r.X0+r.W)*cw, float64(r.Y0+r.H)*ch

	// The moon fills its 8×4 cells, one row down from the top.
	rad := min(moonW*cw, moonH*ch) / 2
	e.moon(c, x1-moonW/2.0*cw, y0+(1+moonH/2.0)*ch, rad, x0, y0, x1, y1)

	for i := range e.n {
		ax := x0 + fanousAnchor(i)*cw
		lx := ax + sway(e.t, e.phase[i])*cw
		hy := y0 + float64(e.str[i])*ch
		c.Line(ax, y0+0.5, lx, hy, max(0.45, 0.03*ch), scale(fanousCol, 0.7), 0.75)
		p := newPose(lx, hy, hangTilt(ax, y0, lx, hy))
		k := 0.5 + 0.5*math.Sin(fanousGlow*e.t+2*e.phase[i])
		e.fanous(c, p, cw, ch, k)
		// The lamplight through the windows and round the lantern.
		g := p.at(0, 1.35*ch)
		rx, ry := clampGlow(g[0], g[1], 2.4*cw, 1.15*ch, x0, y0, x1, y1)
		c.Glow(g[0], g[1], rx, ry, fanousLight, 0.26+0.08*k)
	}
}

// moon draws a soft crescent opening to the right, its outer disc centred
// at (x, y) with radius rad, haloed faintly within [x0, x1]×[y0, y1].
func (e *eid) moon(c *pixels.Canvas, x, y, rad, x0, y0, x1, y1 float64) {
	// The halo sits over the crescent's thick side, clear of the edges.
	gx := x - 0.3*rad
	rx, ry := clampGlow(gx, y, 1.35*rad, 1.35*rad, x0, y0, x1, y1)
	c.Glow(gx, y, rx, ry, moonCol, 0.1)
	// The dark disc, barely there, as in earthshine.
	c.Disc(x, y, rad, moonCol, 0.04)
	// The crescent, then a soft light over its thick middle, so it is
	// brightest where it is widest and dims toward the horns.
	c.Polygon(e.crescent(x, y, rad, moonInner*rad), scale(moonCol, 0.84), 0.9)
	c.Glow(x-0.62*rad, y, 0.36*rad, 0.85*rad, moonCol, 0.22)
}

// crescent is the outline of a disc of radius ro centred at (x, y) less a
// disc of radius ri moved moonShift×ro to the right.
func (e *eid) crescent(x, y, ro, ri float64) [][2]float64 {
	const n = 15 // points per arc
	d := moonShift * ro
	// Where the circles cross: (ix, ±iy) from the outer centre.
	ix := (d*d + ro*ro - ri*ri) / (2 * d)
	iy := math.Sqrt(max(ro*ro-ix*ix, 0))
	a0 := math.Atan2(iy, ix)   // on the outer circle
	b0 := math.Atan2(iy, ix-d) // on the inner circle
	p := e.pts[:0]
	for i := range n {
		a := a0 + (2*math.Pi-2*a0)*float64(i)/(n-1)
		p = append(p, [2]float64{x + ro*math.Cos(a), y + ro*math.Sin(a)})
	}
	for i := range n {
		a := (2*math.Pi - b0) - (2*math.Pi-2*b0)*float64(i)/(n-1)
		p = append(p, [2]float64{x + d + ri*math.Cos(a), y + ri*math.Sin(a)})
	}
	e.pts = p
	return p
}

// fanous draws a brass lantern hanging from its hook at p's origin: a ring,
// a domed roof, a body of lit windows between brass ribs, and a pointed
// base, its light at brightness k (0..1). It is 3 cells by 2.5 rows, as
// smooth's sprite is.
func (e *eid) fanous(c *pixels.Canvas, p pose, cw, ch, k float64) {
	dark, lit := scale(fanousCol, 0.55), lerp(fanousCol, fanousLight, 0.6)
	lw := max(0.5, 0.035*ch)
	// The ring.
	p.ellipse(c, 0, 0.2*ch, 0.28*cw, 0.13*ch, fanousCol, 0.9)
	p.ellipse(c, 0, 0.2*ch, 0.13*cw, 0.06*ch, dark, 0.9)
	// The dome, a half ellipse on a brim, with a lit crown.
	pts := e.pts[:0]
	const n = 8
	for i := 0; i <= n; i++ {
		a := math.Pi * float64(i) / n
		pts = append(pts, p.at(-1.15*cw*math.Cos(a), 0.74*ch-0.4*ch*math.Sin(a)))
	}
	pts = append(pts, p.at(1.4*cw, 0.8*ch), p.at(-1.4*cw, 0.8*ch))
	e.pts = pts
	c.Polygon(pts, fanousCol, 0.92)
	p.ellipse(c, -0.3*cw, 0.5*ch, 0.4*cw, 0.07*ch, lit, 0.6)

	// The body: a brass frame tapering a little, windows glowing in it.
	e.pts = p.poly(e.pts,
		[2]float64{-1.2 * cw, 0.8 * ch}, [2]float64{1.2 * cw, 0.8 * ch},
		[2]float64{1.0 * cw, 1.85 * ch}, [2]float64{-1.0 * cw, 1.85 * ch})
	c.Polygon(e.pts, dark, 0.92)
	win := lerp(fanousLight, flameCore, 0.15+0.35*k)
	side := lerp(scale(fanousLight, 0.7), fanousLight, 0.3*k)
	for j, w := range [...]struct {
		u0, u1 float64
		col    scene.RGB
	}{{-0.95, -0.4, side}, {-0.28, 0.28, win}, {0.4, 0.95, side}} {
		taper := 0.08 * float64(j-1) // the side panes lean in with the frame
		e.pts = p.poly(e.pts,
			[2]float64{w.u0 * cw, 0.92 * ch}, [2]float64{w.u1 * cw, 0.92 * ch},
			[2]float64{(w.u1 - taper) * cw, 1.74 * ch}, [2]float64{(w.u0 - taper) * cw, 1.74 * ch})
		c.Polygon(e.pts, w.col, 0.92)
	}
	// The brim and foot bands.
	p.line(c, -1.3*cw, 0.8*ch, 1.3*cw, 0.8*ch, lw*1.2, lit, 0.9)
	p.line(c, -1.05*cw, 1.88*ch, 1.05*cw, 1.88*ch, lw*1.4, fanousCol, 0.9)
	// The pointed base and its finial.
	e.pts = p.poly(e.pts,
		[2]float64{-0.95 * cw, 1.92 * ch}, [2]float64{0.95 * cw, 1.92 * ch}, [2]float64{0, 2.38 * ch})
	c.Polygon(e.pts, scale(fanousCol, 0.75), 0.92)
	p.ellipse(c, 0, 2.4*ch, 0.12*cw, 0.06*ch, fanousCol, 0.9)
}
