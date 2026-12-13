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

// Pookalam size, ring layout and flower colours, copied from
// internal/smooth/eventart's onam.go so the pixel pookalam sits where the
// braille one does and gains its rings on the same days.
const (
	onamRings = 11
	onamW     = 21 // cells
	onamH     = 11

	// onamShimmer is radians per second of the slow light that ripples
	// outward through the rings, so the flowers seem fresh.
	onamShimmer = 0.9
)

var (
	onamPetals = [onamRings]int{0, 0, 6, 0, 8, 0, 12, 0, 16, 0, 20} // 0 = solid ring
	ringCols   = [onamRings]scene.RGB{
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

// onam is a round pookalam in the bottom-left corner that gains rings day
// by day, from the centre out, and is complete on the last day.
type onam struct {
	w, h  int
	t     float64 // seconds
	rings int
	pts   [][2]float64 // scratch for polygons
}

func init() {
	arts[events.Onam] = func(*rand.Rand) Art { return &onam{rings: onamRings} }
}

func (o *onam) Resize(w, h int) { o.w, o.h = max(w, 0), max(h, 0) }

func (o *onam) Step(dt time.Duration) { o.t += max(dt, 0).Seconds() }

// SetTime fills ceil((day+1)/days × onamRings) rings, as smooth does.
func (o *onam) SetTime(now time.Time, occ events.Occurrence) {
	o.rings = onamRings
	if day, days := occ.Day(now); days > 0 {
		day = min(max(day, 0), days-1)
		o.rings = ((day+1)*onamRings + days - 1) / days
	}
}

// Bounds is the bottom-left corner.
func (o *onam) Bounds() smootheventart.Region {
	return edgeRegion(o.w, o.h, onamW, onamH, false, true)
}

// Paint lays the rings from the outside in, so each inner ring covers the
// base of the one around it. A solid ring is a disc with a shaded rim; a
// petal ring is a band of soft petals whose tips reach its outer edge,
// over a solid base as smooth's petal rings have.
func (o *onam) Paint(c *pixels.Canvas, b scene.Box) {
	r := o.Bounds()
	if r.W == 0 || r.Touches(b) {
		return
	}
	cw, ch := c.Cell()
	pw, ph := float64(r.W)*cw, float64(r.H)*ch
	cx, cy := float64(r.X0)*cw+pw/2, float64(r.Y0)*ch+ph/2
	rad := min(pw, ph)/2 - 0.5
	band := rad / onamRings
	for k := o.rings - 1; k >= 0; k-- {
		// A slow ripple of light moving outward through the rings.
		lit := 0.9 + 0.1*math.Sin(onamShimmer*o.t-0.7*float64(k))
		col := scale(ringCols[k], lit)
		shade := scale(col, 0.72)
		outer := float64(k+1) * band
		p := onamPetals[k]
		if p == 0 {
			c.Disc(cx, cy, outer, shade, 0.92)
			c.Disc(cx, cy, outer-0.3*band, col, 0.92)
			continue
		}
		// Petals scallop outward from the band's inner edge to round
		// tips on its outer edge, as smooth's |cos| petals do: each one in
		// shade, then a narrower lit body and a pale sheen near its tip,
		// alternate petals a touch darker for depth.
		base := float64(k) * band
		half := math.Pi / float64(p) // half the angle each petal owns
		for i := range p {
			a := 2 * math.Pi * float64(i) / float64(p)
			pc := col
			if i%2 == 1 {
				pc = scale(col, 0.88)
			}
			c.Polygon(o.petal(cx, cy, a, half, base, band), scale(pc, 0.62), 0.92)
			c.Polygon(o.petal(cx, cy, a, 0.7*half, base+0.1*band, band*0.8), pc, 0.92)
			hm := base + 0.62*band
			sa, ca := math.Sincos(a)
			c.Ellipse(cx+hm*ca, cy+hm*sa, 0.15*band, 0.22*half*hm, a, lerp(pc, petalLight, 0.4), 0.55)
		}
		c.Disc(cx, cy, base+0.15*band, shade, 0.92)
	}
}

// petal is a petal's outline around centre (cx, cy), pointing at angle a:
// its round tip reaches radius r0+h on the centre line and its sides fall
// back to r0 at a±half, all in pixels.
func (o *onam) petal(cx, cy, a, half, r0, h float64) [][2]float64 {
	const steps = 4
	p := o.pts[:0]
	for i := 0; i <= steps; i++ {
		th := half * (2*float64(i)/steps - 1)
		r := r0 + h*math.Cos(math.Pi/2*th/half)
		s, c := math.Sincos(a + th)
		p = append(p, [2]float64{cx + r*c, cy + r*s})
	}
	s, c := math.Sincos(a)
	p = append(p, [2]float64{cx + (r0-0.1*h)*c, cy + (r0-0.1*h)*s})
	o.pts = p
	return p
}
