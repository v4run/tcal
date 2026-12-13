package trees

import (
	"math"

	"github.com/v4run/tcal/internal/scene"
	"github.com/v4run/tcal/internal/treesim"
)

// Christmas colours, copied from internal/smooth/trees's events.go so both
// styles light up alike.
var (
	fairyCols = []scene.RGB{
		{R: 230, G: 80, B: 70},
		{R: 110, G: 200, B: 110},
		{R: 240, G: 200, B: 90},
		{R: 110, G: 160, B: 235},
	}
	starCol = scene.RGB{R: 250, G: 220, B: 120}
	wireCol = scene.RGB{R: 95, G: 100, B: 95}
)

// Strands and the festoon, in dots, as smooth trees hangs them: a strand
// is strandLen dots long with a bulb every bulbGap dots; the festoon has a
// bulb every festoonGap dots.
const (
	strandLen  = 12
	bulbGap    = 3
	festoonGap = 5
)

// Bulbs, the wire and the star, in dots (p.u).
const (
	bulbR  = 0.55
	bulbA  = 0.95
	haloR  = 2.6
	haloA  = 0.3
	wireR  = 0.16
	wireA  = 0.6
	starRo = 1.9
	starRi = 0.8
	starGR = 4.5
	starGA = 0.3
)

// bulb draws light i at dot (x, y), filling dots y and y+1 as smooth's
// does: a small bulb with a soft glow of its own colour, or nothing while
// it is off.
func (s *Scene) bulb(p painter, x, y float64, i int) {
	k := s.sim.Twinkle(i)
	if k <= 0 {
		return
	}
	col := scale(fairyCols[i%len(fairyCols)], k)
	cx, cy := p.mid(x, y+0.5)
	p.c.Glow(cx, cy, haloR*p.u, haloR*p.u, col, haloA*k)
	p.c.Disc(cx, cy, bulbR*p.u, col, bulbA)
}

// paintLights hangs t's strands of fairy lights from its lowest twigs, on a
// thin wire, and with star crowns its highest twig with a star.
func (s *Scene) paintLights(p painter, t treesim.Tree, star bool) {
	place := s.sim.Placer(t)
	for _, st := range s.sim.Strands(t) {
		// The wire, through the strand's dots so it follows the sway. It
		// runs through the points themselves, which lie in the dots smooth
		// draws the wire in.
		px, py := place(st.Twig.X, st.Twig.Y)
		x0, y0 := p.at(px, py)
		for d := bulbGap; d <= strandLen; d += bulbGap {
			qx, qy := place(st.Twig.X, st.Twig.Y-float64(d))
			x1, y1 := p.at(qx, qy)
			p.c.Line(x0, y0, x1, y1, wireR*p.u, wireCol, wireA)
			x0, y0 = x1, y1
		}
		for d := bulbGap - 1; d <= strandLen; d += bulbGap {
			x, y := place(st.Twig.X, st.Twig.Y-float64(d))
			s.bulb(p, x, y, t.Seed*100+st.Slice*10+d)
		}
	}
	if !star {
		return
	}
	top := s.sim.Star(t)
	x, y := place(top.X, top.Y+2)
	s.star(p, x, y)
}

// star draws a gold 5-point star centred on dot (x, y), with a soft glow.
func (s *Scene) star(p painter, x, y float64) {
	cx, cy := p.mid(x, y)
	p.c.Glow(cx, cy, starGR*p.u, starGR*p.u, starCol, starGA)
	var pts [10][2]float64
	for i := range pts {
		r := starRo * p.u
		if i%2 == 1 {
			r = starRi * p.u
		}
		sin, cos := math.Sincos(-math.Pi/2 + float64(i)*math.Pi/5)
		pts[i] = [2]float64{cx + r*cos, cy + r*sin}
	}
	p.c.Polygon(pts[:], starCol, 0.95)
}

// paintFestoon strings lights between the festoon's anchors under the
// calendar, sagging between them as smooth's festoon does, with a bulb
// every festoonGap dots.
func (s *Scene) paintFestoon(p painter) {
	anchors := s.sim.Festoon()
	ground := s.sim.Ground()
	n := 0
	for i := 0; i+1 < len(anchors); i++ {
		a, b := anchors[i], anchors[i+1]
		span := b[0] - a[0]
		sag := min(span*0.1, ground-4-max(a[1], b[1]))
		at := func(d float64) (float64, float64) {
			u := d / span
			return a[0] + d, a[1] + (b[1]-a[1])*u + sag*4*u*(1-u)
		}
		x0, y0 := p.at(at(0))
		for d := 2.0; d < span+2; d += 2 {
			x1, y1 := p.at(at(math.Min(d, span)))
			p.c.Line(x0, y0, x1, y1, wireR*p.u, wireCol, wireA)
			x0, y0 = x1, y1
		}
		for d := 0.0; d <= span; d++ {
			if int(d)%festoonGap == 2 {
				x, y := at(d)
				s.bulb(p, x, y, 7000+n)
				n++
			}
		}
	}
}
