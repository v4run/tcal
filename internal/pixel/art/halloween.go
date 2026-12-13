package art

import (
	"math"

	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
)

// Pumpkin colours, after internal/smooth/eventart's halloween.go.
var (
	PumpkinCol = scene.RGB{R: 210, G: 120, B: 50}
	StemCol    = scene.RGB{R: 110, G: 140, B: 70}
	FaceDim    = scene.RGB{R: 225, G: 135, B: 55} // candlelight through the carving
	FaceBright = scene.RGB{R: 240, G: 190, B: 90} // and as it flares
)

var (
	// The carved face, in units of the body's radii from its centre: two
	// eyes pointing up, a small nose and a jagged grin.
	pumpkinEye  = [][2]float64{{-0.56, -0.02}, {-0.16, -0.02}, {-0.36, -0.42}}
	pumpkinEyeR = mirror(pumpkinEye)
	pumpkinNose = [][2]float64{{-0.09, 0.14}, {0.09, 0.14}, {0, -0.02}}
	pumpkinGrin = [][2]float64{
		// Upper lip left to right, a tooth hanging in the middle.
		{-0.68, 0.16}, {-0.3, 0.3}, {-0.12, 0.31}, {-0.12, 0.44}, {0.04, 0.44}, {0.04, 0.31}, {0.3, 0.29}, {0.68, 0.16},
		// Lower lip right to left, two teeth standing up.
		{0.44, 0.5}, {0.3, 0.57}, {0.3, 0.46}, {0.17, 0.48}, {0.17, 0.62}, {-0.26, 0.62}, {-0.26, 0.5}, {-0.4, 0.49}, {-0.44, 0.52},
	}
)

// Pumpkin draws a round, ribbed jack-o'-lantern centred at (cx, cy) with
// radii rx, ry in pixels, its carved face lit in col, flaring with k.
func (p *Pen) Pumpkin(c *pixels.Canvas, cx, cy, rx, ry float64, col scene.RGB, k float64) {
	// Stem first, so the body's top overlaps its foot.
	st := Scale(StemCol, 0.75)
	c.Polygon([][2]float64{
		{cx - 0.1*rx, cy - 0.78*ry}, {cx - 0.12*rx, cy - 1.05*ry}, {cx - 0.04*rx, cy - 1.28*ry},
		{cx + 0.12*rx, cy - 1.36*ry}, {cx + 0.14*rx, cy - 1.24*ry}, {cx + 0.06*rx, cy - 1.12*ry},
		{cx + 0.1*rx, cy - 0.78*ry},
	}, st, 0.92)
	c.Line(cx-0.03*rx, cy-0.82*ry, cx+0.02*rx, cy-1.2*ry, max(0.6, 0.03*rx), StemCol, 0.8)

	// Lobes from the outside in, each with a dark groove around it, so
	// the ribs show where they overlap; the front lobes are the lightest.
	lobes := [...]struct{ x, rx, ry, lit float64 }{
		{-0.56, 0.44, 0.86, 0.62}, {0.56, 0.44, 0.86, 0.55},
		{-0.3, 0.42, 0.96, 0.8}, {0.3, 0.42, 0.96, 0.74},
		{0, 0.36, 1, 0.95},
	}
	groove := Scale(PumpkinCol, 0.42)
	for _, l := range lobes {
		x, lrx, lry := cx+l.x*rx, l.rx*rx, l.ry*ry
		c.Ellipse(x, cy, lrx+0.9, lry+0.6, 0, groove, 0.92)
		c.Ellipse(x, cy, lrx, lry, 0, Scale(PumpkinCol, l.lit), 0.92)
	}
	// A soft sheen high on the front lobe and the dip round the stem.
	c.Ellipse(cx-0.12*rx, cy-0.55*ry, 0.1*rx, 0.22*ry, -0.3, Lerp(PumpkinCol, FaceBright, 0.5), 0.45)
	c.Ellipse(cx, cy-0.9*ry, 0.14*rx, 0.08*ry, 0, groove, 0.8)

	// Candlelight glowing through and around the face.
	c.Glow(cx, cy+0.15*ry, 0.85*rx, 0.75*ry, col, 0.1+0.1*k)

	// The face: each hole cut dark, then lit from inside, dropped a pixel
	// so the cut wall shows along its top.
	hole := Scale(PumpkinCol, 0.22)
	lit := Lerp(col, FaceBright, 0.3)
	for _, shp := range [][][2]float64{pumpkinEye, pumpkinEyeR, pumpkinNose, pumpkinGrin} {
		c.Polygon(p.place(shp, cx, cy, rx, ry, 0), hole, 0.95)
		c.Polygon(p.place(shp, cx, cy+1, rx, ry, 0.12), lit, 0.95)
	}
	// The flame's own light spilling out of the carving.
	c.Glow(cx, cy+0.2*ry, 0.6*rx, 0.5*ry, col, 0.12+0.12*k)
}

// mirror flips a face shape left to right.
func mirror(s [][2]float64) [][2]float64 {
	out := make([][2]float64, len(s))
	for i, p := range s {
		out[i] = [2]float64{-p[0], p[1]}
	}
	return out
}

// place maps a face shape onto the body centred at (cx, cy) with radii
// rx, ry, shrunk toward its own centroid by inset (a fraction), in pixels.
func (p *Pen) place(s [][2]float64, cx, cy, rx, ry, inset float64) [][2]float64 {
	var mx, my float64
	for _, q := range s {
		mx += q[0] / float64(len(s))
		my += q[1] / float64(len(s))
	}
	out := p.pts[:0]
	for _, q := range s {
		x := mx + (q[0]-mx)*(1-inset)
		y := my + (q[1]-my)*(1-inset)
		out = append(out, [2]float64{cx + x*rx, cy + y*ry})
	}
	p.pts = out
	return out
}

// Bat draws a bat in colour col with its wings spread, its body centred at
// (x, y) in pixels and its span 3cw, beat (in wing positions, four to a
// beat) setting its wings: up, level, down, level, as smooth's frames go,
// but swept smoothly between.
func Bat(c *pixels.Canvas, x, y, cw, ch, beat float64, col scene.RGB) {
	lift := math.Cos(2 * math.Pi * beat / 4) // 1 up, -1 down
	span := 3 / 2.0 * cw * (0.92 - 0.12*math.Abs(lift))
	tip := -lift * 0.42 * ch
	wing := Scale(col, 0.85)
	for _, s := range [2]float64{-1, 1} {
		at := func(u, v float64) [2]float64 { return [2]float64{x + s*u*span, y + v} }
		// From the shoulder up to the wrist and out to the tip, then back
		// along a scalloped trailing edge between the finger bones.
		c.Polygon([][2]float64{
			at(0.1, -0.08*ch),
			at(0.48, tip*0.55-0.12*ch),
			at(1, tip),
			at(0.74, tip*0.7+0.16*ch),
			at(0.64, tip*0.6+0.07*ch),
			at(0.46, tip*0.45+0.2*ch),
			at(0.34, tip*0.3+0.1*ch),
			at(0.14, 0.17*ch),
		}, wing, 0.88)
		// The arm along the leading edge.
		w0, w1 := at(0.1, -0.08*ch), at(0.48, tip*0.55-0.12*ch)
		w2 := at(1, tip)
		r := max(0.5, 0.025*ch)
		c.Line(w0[0], w0[1], w1[0], w1[1], r, col, 0.9)
		c.Line(w1[0], w1[1], w2[0], w2[1], r, col, 0.9)
		// Ears.
		c.Polygon([][2]float64{
			{x + s*0.05*cw, y - 0.2*ch}, {x + s*0.3*cw, y - 0.2*ch}, {x + s*0.24*cw, y - 0.36*ch},
		}, Scale(col, 0.7), 0.9)
	}
	body := Scale(col, 0.65)
	c.Ellipse(x, y+0.04*ch, 0.24*cw, 0.18*ch, 0, body, 0.92)
	c.Disc(x, y-0.15*ch, 0.2*cw, body, 0.92)
}
