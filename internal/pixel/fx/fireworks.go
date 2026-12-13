// Package fx holds pixel effects shared by the pixel backgrounds.
package fx

import (
	"math"

	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	"github.com/v4run/tcal/internal/smooth/eventart"
)

const (
	sparkFrac  = 0.085 // a spark's radius, as a fraction of the cell height
	sparkMin   = 0.8   // pixels; the smallest spark radius
	glowScale  = 2.6   // a spark's glow radius, in spark radii
	trailFly   = 0.4   // trail length while flying out, as a fraction of the reach (smooth's 1 - fwInner)
	trailRest  = 0.2   // trail length once grown, as a fraction of the reach
	trailSteps = 3     // segments in a trail, each fainter and thinner toward the centre
	flashScale = 0.45  // the launch flash's radius, as a fraction of the burst's reach
	haloAlpha  = 0.10  // the faint light over a whole burst
)

// white is what a spark's core is tinted toward.
var white = scene.RGB{R: 255, G: 255, B: 255}

// Fireworks paints the bursts onto c, with the area's top-left at (ox, oy)
// in cells. Sparks sit where smooth's fireworks puts them (the spin, the
// eased reach, the droop and the golden-ratio fade order), each a bright
// disc with a short trail toward the centre and a soft glow. Everything
// stays inside the ellipse of radius 2R columns by R rows around the
// drooped centre, so a burst that fits its area paints only there.
func Fireworks(c *pixels.Canvas, bs []eventart.Burst, ox, oy float64) {
	cw, ch := c.Cell()
	if cw <= 0 || ch <= 0 {
		return
	}
	sr := max(sparkMin, sparkFrac*ch)
	for _, b := range bs {
		if b.R <= 0 || b.Sparks <= 0 {
			continue
		}
		// The ellipse the burst may paint in, and the reach of its sparks'
		// centres within it, kept a glow's width in from the edge. A burst
		// too small for full-size sparks shrinks them to fit.
		ex, ey := 2*b.R*cw, b.R*ch
		s := min(sr, min(ex, ey)/(2*glowScale))
		m := max(s*glowScale, s+0.5) // the disc's anti-aliased edge reaches s+0.5
		rx, ry := max(ex-m, 0), max(ey-m, 0)
		cx, cy := (ox+b.X)*cw, (oy+b.Y+b.Droop)*ch
		live := 1 - b.Fade

		c.Glow(cx, cy, ex, ey, b.Col, haloAlpha*live*b.Grow)
		if b.Flash {
			fr := flashScale * min(rx, ry)
			c.Glow(cx, cy, 2*fr, 2*fr, b.Col, 0.6)
			c.Disc(cx, cy, max(fr*0.5, s), mix(b.Col, white, 0.7), 1)
		}

		trail := trailRest
		if b.Grow < 1 {
			trail = trailFly
		}
		a := 0.55 + 0.45*live // sparks dim as they thin out
		for i := range b.Sparks {
			if eventart.SparkGone(i, b.Fade) {
				continue
			}
			ang := b.Spin + 2*math.Pi*float64(i)/float64(b.Sparks)
			ux, uy := math.Cos(ang), math.Sin(ang)
			g := b.Grow
			x, y := cx+ux*rx*g, cy+uy*ry*g
			// The trail runs back toward the centre in fading segments.
			t0 := g
			for k := range trailSteps {
				t1 := max(g-trail*float64(k+1)/trailSteps, 0)
				w := 1 - float64(k)/trailSteps
				c.Line(cx+ux*rx*t0, cy+uy*ry*t0, cx+ux*rx*t1, cy+uy*ry*t1, s*0.55*w, b.Col, a*0.5*w)
				t0 = t1
			}
			c.Glow(x, y, m, m, b.Col, 0.55*a)
			c.Disc(x, y, s, mix(b.Col, white, 0.45), a)
		}
	}
}

// mix blends a toward b by t.
func mix(a, b scene.RGB, t float64) scene.RGB {
	l := func(p, q uint8) uint8 { return uint8(math.Round(float64(p) + (float64(q)-float64(p))*t)) }
	return scene.RGB{R: l(a.R, b.R), G: l(a.G, b.G), B: l(a.B, b.B)}
}
