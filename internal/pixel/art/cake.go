package art

import (
	"math"

	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
)

// Cake colours, after internal/smooth/eventart's birthday.go.
var (
	FrostingCol = scene.RGB{R: 230, G: 222, B: 210} // cream
	SpongeCol   = scene.RGB{R: 200, G: 120, B: 140} // rose
)

// CakeTier draws a cake tier spanning cake-local columns x0..x1 and rows
// y0..y1, at mapping cake-local cells to pixels: rose sponge shaded toward
// the right, a cream filling at row fill (0 for none), and cream icing
// over the top with drips of uneven length, drips of them in all.
func (p *Pen) CakeTier(c *pixels.Canvas, at func(x, y float64) [2]float64, x0, x1, y0, y1, fill float64, drips int) {
	cw, ch := (at(1, 0)[0] - at(0, 0)[0]), (at(0, 1)[1] - at(0, 0)[1])
	rnd := 0.12 // corner rounding, in rows
	body := []([2]float64){
		at(x0, y0+0.1), at(x1, y0+0.1), at(x1, y1-rnd), at(x1-0.15, y1), at(x0+0.15, y1), at(x0, y1-rnd),
	}
	c.Polygon(body, Scale(SpongeCol, 0.8), 0.92)
	w := x1 - x0
	c.Polygon([][2]float64{at(x0, y0+0.1), at(x1-0.22*w, y0+0.1), at(x1-0.22*w, y1), at(x0+0.15, y1), at(x0, y1-rnd)}, SpongeCol, 0.92)
	c.Polygon([][2]float64{at(x0+0.04*w, y0+0.1), at(x0+0.1*w, y0+0.1), at(x0+0.1*w, y1-0.05), at(x0+0.04*w, y1-0.08)},
		Lerp(SpongeCol, FrostingCol, 0.25), 0.6)
	if fill > 0 {
		l, rr := at(x0+0.05, fill), at(x1-0.05, fill)
		c.Line(l[0], l[1], rr[0], rr[1], 0.07*ch, Scale(FrostingCol, 0.85), 0.85)
	}
	// Icing: a band over the top with a rounded lip, and drips hanging
	// from it at a hashed length each.
	ice := [][2]float64{at(x0-0.05, y0+0.05), at(x0+0.1, y0-0.02), at(x1-0.1, y0-0.02), at(x1+0.05, y0+0.05), at(x1+0.05, y0+0.36), at(x0-0.05, y0+0.36)}
	c.Polygon(ice, Scale(FrostingCol, 0.85), 0.94)
	c.Polygon([][2]float64{at(x0+0.05, y0), at(x1-0.3, y0), at(x1-0.3, y0+0.22), at(x0+0.05, y0+0.22)}, FrostingCol, 0.94)
	rad := 0.11 * ch
	for i := range drips {
		f := (float64(i) + 0.5) / float64(drips)
		x := x0 + 0.3 + (w-0.6)*f
		l := 0.5 + 0.28*math.Sin(float64(i)*2.4+x0)
		a, b := at(x, y0+0.3), at(x, y0+l)
		col := FrostingCol
		if f > 0.78 {
			col = Scale(FrostingCol, 0.85)
		}
		c.Line(a[0], a[1], b[0], b[1], min(rad, 0.3*cw), col, 0.94)
	}
}

// Candle draws a striped candle in col at cake-local column x, standing
// from row 2.02 up to row 1.08, at mapping cake-local cells to pixels; its
// flame stands at (x, 1.06).
func (p *Pen) Candle(c *pixels.Canvas, at func(x, y float64) [2]float64, x float64, col scene.RGB) {
	p0, p1 := at(x-0.17, 1.08), at(x+0.17, 2.02)
	c.Polygon([][2]float64{p0, {p1[0], p0[1]}, p1, {p0[0], p1[1]}}, col, 0.92)
	c.Polygon([][2]float64{{p0[0] + 0.62*(p1[0]-p0[0]), p0[1]}, {p1[0], p0[1]}, p1, {p0[0] + 0.62*(p1[0]-p0[0]), p1[1]}}, Scale(col, 0.75), 0.92)
	// Two light stripes winding round it.
	h, wd := p1[1]-p0[1], p1[0]-p0[0]
	for _, v := range []float64{0.3, 0.7} {
		c.Line(p0[0]+0.1*wd, p0[1]+(v+0.12)*h, p1[0]-0.1*wd, p0[1]+(v-0.12)*h, max(0.4, 0.04*h), Lerp(col, FrostingCol, 0.6), 0.75)
	}
}
