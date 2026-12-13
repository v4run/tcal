package art

import (
	"math"

	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
)

// PookalamRings is how many rings a whole pookalam has, after
// internal/smooth/eventart's onam.go.
const PookalamRings = 11

// pookalamShimmer is radians per second of the slow light that ripples
// outward through the rings, so the flowers seem fresh.
const pookalamShimmer = 0.9

var (
	ringPetals = [PookalamRings]int{0, 0, 6, 0, 8, 0, 12, 0, 16, 0, 20} // 0 = solid ring
	ringCols   = [PookalamRings]scene.RGB{
		{R: 230, G: 195, B: 80},  // yellow heart
		{R: 225, G: 140, B: 60},  // marigold
		{R: 220, G: 215, B: 200}, // jasmine
		{R: 190, G: 70, B: 75},   // crimson
		{R: 230, G: 195, B: 80},  // yellow
		{R: 150, G: 105, B: 170}, // violet
		{R: 225, G: 140, B: 60},  // marigold
		{R: 220, G: 215, B: 200}, // jasmine
		{R: 190, G: 70, B: 75},   // crimson
		{R: 230, G: 195, B: 80},  // yellow
		{R: 95, G: 150, B: 85},   // leaf green, the outer border
	}
	petalLight = scene.RGB{R: 255, G: 250, B: 235} // the sheen on a petal
)

// Pookalam lays the first rings rings of a flower carpet of radius rad
// centred at (cx, cy), in pixels, from the outside in, so each inner ring
// covers the base of the one around it; t (seconds) moves its shimmer.
// sy squashes it vertically, 1 seen from above, less seen from the side.
//
// A solid ring is a disc with a shaded rim; a petal ring is a band of soft
// petals whose tips reach its outer edge, over a solid base as smooth's
// petal rings have.
func (p *Pen) Pookalam(c *pixels.Canvas, cx, cy, rad, sy float64, rings int, t float64) {
	disc := func(r float64, col scene.RGB) {
		if sy == 1 {
			c.Disc(cx, cy, r, col, 0.92)
			return
		}
		c.Ellipse(cx, cy, r, r*sy, 0, col, 0.92)
	}
	band := rad / PookalamRings
	for k := min(rings, PookalamRings) - 1; k >= 0; k-- {
		// A slow ripple of light moving outward through the rings.
		lit := 0.9 + 0.1*math.Sin(pookalamShimmer*t-0.7*float64(k))
		col := Scale(ringCols[k], lit)
		shade := Scale(col, 0.72)
		outer := float64(k+1) * band
		n := ringPetals[k]
		if n == 0 {
			if p.Lite { // one flat ring, told apart from the next by colour
				disc(outer, Lerp(shade, col, 0.6))
				continue
			}
			disc(outer, shade)
			disc(outer-0.3*band, col)
			continue
		}
		// Petals scallop outward from the band's inner edge to round
		// tips on its outer edge, as smooth's |cos| petals do: each one in
		// shade, then a narrower lit body and a pale sheen near its tip,
		// alternate petals a touch darker for depth.
		base := float64(k) * band
		half := math.Pi / float64(n) // half the angle each petal owns
		for i := range n {
			a := 2 * math.Pi * float64(i) / float64(n)
			pc := col
			if i%2 == 1 {
				pc = Scale(col, 0.88)
			}
			if p.Lite {
				// One petal each, unshaded.
				c.Polygon(p.petal(cx, cy, sy, a, half, base, band), pc, 0.92)
				continue
			}
			c.Polygon(p.petal(cx, cy, sy, a, half, base, band), Scale(pc, 0.62), 0.92)
			c.Polygon(p.petal(cx, cy, sy, a, 0.7*half, base+0.1*band, band*0.8), pc, 0.92)
			hm := base + 0.62*band
			sa, ca := math.Sincos(a)
			rx, ry, ang := 0.15*band, 0.22*half*hm, a
			if sy != 1 {
				rx *= math.Hypot(ca, sa*sy)
				ry *= math.Hypot(sa, ca*sy)
				ang = math.Atan2(sa*sy, ca)
			}
			// Seen low, the sheen fades rather than streak across the rings.
			c.Ellipse(cx+hm*ca, cy+hm*sa*sy, rx, ry, ang, Lerp(pc, petalLight, 0.4), 0.55*sy*sy)
		}
		if !p.Lite { // a thin rim the next ring in all but covers
			disc(base+0.15*band, shade)
		}
	}
}

// petal is a petal's outline around centre (cx, cy), pointing at angle a:
// its round tip reaches radius r0+h on the centre line and its sides fall
// back to r0 at a±half, all in pixels, squashed vertically by sy.
func (p *Pen) petal(cx, cy, sy, a, half, r0, h float64) [][2]float64 {
	const steps = 4
	q := p.pts[:0]
	for i := 0; i <= steps; i++ {
		th := half * (2*float64(i)/steps - 1)
		r := r0 + h*math.Cos(math.Pi/2*th/half)
		s, c := math.Sincos(a + th)
		q = append(q, [2]float64{cx + r*c, cy + r*s*sy})
	}
	s, c := math.Sincos(a)
	q = append(q, [2]float64{cx + (r0-0.1*h)*c, cy + (r0-0.1*h)*s*sy})
	p.pts = q
	return q
}
