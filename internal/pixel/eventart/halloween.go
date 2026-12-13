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

// Pumpkin and bat sizes, timings and colours, copied from
// internal/smooth/eventart's halloween.go so the pixel scene sits where
// the braille one does and its bats fly and beat at the same pace.
const (
	pumpkinW = 9 // cells
	pumpkinH = 4

	batW       = 3 // cells
	batMax     = 2
	batBeat    = 0.08 // seconds per wing position; four make a beat
	batSpeed   = 3.0  // columns per second (rows count double)
	batTurn    = 1.2  // new headings per second, besides on arrival
	pumpkinFl  = 7.0  // radians per second of the candle's flicker
	hallowColW = 14
	hallowMinH = 10
	hallowMaxH = 22
)

var (
	pumpkinCol = scene.RGB{R: 210, G: 120, B: 50}
	stemCol    = scene.RGB{R: 110, G: 140, B: 70}
	faceDim    = scene.RGB{R: 225, G: 135, B: 55}  // candlelight through the carving
	faceBright = scene.RGB{R: 240, G: 190, B: 90}  // and as it flares
	batCol     = scene.RGB{R: 125, G: 110, B: 150} // dusk violet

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

type bat struct {
	x, y   float64 // top-left, in region cells
	tx, ty float64 // where it is heading
	phase  float64 // wing beats
}

// halloween is a jack-o'-lantern in the bottom-left corner with a bat or
// two flitting about the upper half of the column above it.
type halloween struct {
	w, h int
	t    float64 // seconds
	rng  *rand.Rand
	bats []bat
	pts  [][2]float64 // scratch for polygons
}

func init() {
	arts[events.Halloween] = func(rng *rand.Rand) Art {
		hw := &halloween{rng: rng, bats: make([]bat, 1+rng.IntN(batMax))}
		for i := range hw.bats {
			hw.bats[i].phase = rng.Float64() * 4
		}
		return hw
	}
}

// sky is the area a bat's top-left corner may be in: the upper half.
func (hw *halloween) sky() (w, h float64) {
	r := hw.Bounds()
	return max(float64(r.W-batW), 0), max(float64(r.H/2-1), 0)
}

func (hw *halloween) Resize(w, h int) {
	hw.w, hw.h = max(w, 0), max(h, 0)
	// Scatter the bats over the new upper half.
	sw, sh := hw.sky()
	for i := range hw.bats {
		b := &hw.bats[i]
		b.x, b.y = hw.rng.Float64()*sw, hw.rng.Float64()*sh
		b.tx, b.ty = b.x, b.y
	}
}

// Step flies the bats as smooth's do: straight toward a target at
// batSpeed, picking a new one on arrival or now and then on a whim.
func (hw *halloween) Step(dt time.Duration) {
	dt = max(dt, 0)
	s := dt.Seconds()
	hw.t += s
	sw, sh := hw.sky()
	p := chance(batTurn, dt)
	for i := range hw.bats {
		b := &hw.bats[i]
		// Distance in columns, a row counting as two.
		dx, dy := b.tx-b.x, 2*(b.ty-b.y)
		d := math.Hypot(dx, dy)
		if d < 0.1 || hw.rng.Float64() < p {
			b.tx, b.ty = hw.rng.Float64()*sw, hw.rng.Float64()*sh
			continue
		}
		k := min(batSpeed*s/d, 1)
		b.x = min(max(b.x+dx*k, 0), sw)
		b.y = min(max(b.y+dy/2*k, 0), sh)
	}
}

func (hw *halloween) SetTime(time.Time, events.Occurrence) {}

// Bounds is a column up the left side, down to the bottom corner.
func (hw *halloween) Bounds() smootheventart.Region {
	return edgeRegion(hw.w, hw.h, hallowColW, columnHeight(hw.h, hallowMinH, hallowMaxH), false, true)
}

func (hw *halloween) Paint(c *pixels.Canvas, b scene.Box) {
	r := hw.Bounds()
	if r.W == 0 || r.Touches(b) {
		return
	}
	cw, ch := c.Cell()
	for _, bt := range hw.bats {
		hw.bat(c, (float64(r.X0)+bt.x+batW/2.0)*cw, (float64(r.Y0)+bt.y+0.5)*ch, cw, ch, hw.t/batBeat+bt.phase)
	}
	// The pumpkin fills its 9×4 cells at the bottom-left of the column.
	rx, ry := 0.47*pumpkinW*cw, 0.4*pumpkinH*ch
	cx := (float64(r.X0) + pumpkinW/2.0) * cw
	cy := float64(r.Y0+r.H)*ch - ry - 1.5
	k := 0.5 + 0.25*math.Sin(pumpkinFl*hw.t) + 0.25*math.Sin(2.3*pumpkinFl*hw.t+1)
	hw.pumpkin(c, cx, cy, rx, ry, lerp(faceDim, faceBright, k), k)
}

// pumpkin draws a round, ribbed jack-o'-lantern centred at (cx, cy) with
// radii rx, ry in pixels, its carved face lit in col, flaring with k.
func (hw *halloween) pumpkin(c *pixels.Canvas, cx, cy, rx, ry float64, col scene.RGB, k float64) {
	// Stem first, so the body's top overlaps its foot.
	st := scale(stemCol, 0.75)
	c.Polygon([][2]float64{
		{cx - 0.1*rx, cy - 0.78*ry}, {cx - 0.12*rx, cy - 1.05*ry}, {cx - 0.04*rx, cy - 1.28*ry},
		{cx + 0.12*rx, cy - 1.36*ry}, {cx + 0.14*rx, cy - 1.24*ry}, {cx + 0.06*rx, cy - 1.12*ry},
		{cx + 0.1*rx, cy - 0.78*ry},
	}, st, 0.92)
	c.Line(cx-0.03*rx, cy-0.82*ry, cx+0.02*rx, cy-1.2*ry, max(0.6, 0.03*rx), stemCol, 0.8)

	// Lobes from the outside in, each with a dark groove around it, so
	// the ribs show where they overlap; the front lobes are the lightest.
	lobes := [...]struct{ x, rx, ry, lit float64 }{
		{-0.56, 0.44, 0.86, 0.62}, {0.56, 0.44, 0.86, 0.55},
		{-0.3, 0.42, 0.96, 0.8}, {0.3, 0.42, 0.96, 0.74},
		{0, 0.36, 1, 0.95},
	}
	groove := scale(pumpkinCol, 0.42)
	for _, l := range lobes {
		x, lrx, lry := cx+l.x*rx, l.rx*rx, l.ry*ry
		c.Ellipse(x, cy, lrx+0.9, lry+0.6, 0, groove, 0.92)
		c.Ellipse(x, cy, lrx, lry, 0, scale(pumpkinCol, l.lit), 0.92)
	}
	// A soft sheen high on the front lobe and the dip round the stem.
	c.Ellipse(cx-0.12*rx, cy-0.55*ry, 0.1*rx, 0.22*ry, -0.3, lerp(pumpkinCol, faceBright, 0.5), 0.45)
	c.Ellipse(cx, cy-0.9*ry, 0.14*rx, 0.08*ry, 0, groove, 0.8)

	// Candlelight glowing through and around the face.
	c.Glow(cx, cy+0.15*ry, 0.85*rx, 0.75*ry, col, 0.1+0.1*k)

	// The face: each hole cut dark, then lit from inside, dropped a pixel
	// so the cut wall shows along its top.
	hole := scale(pumpkinCol, 0.22)
	lit := lerp(col, faceBright, 0.3)
	for _, shp := range [][][2]float64{pumpkinEye, pumpkinEyeR, pumpkinNose, pumpkinGrin} {
		c.Polygon(hw.place(shp, cx, cy, rx, ry, 0), hole, 0.95)
		c.Polygon(hw.place(shp, cx, cy+1, rx, ry, 0.12), lit, 0.95)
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
func (hw *halloween) place(s [][2]float64, cx, cy, rx, ry, inset float64) [][2]float64 {
	var mx, my float64
	for _, q := range s {
		mx += q[0] / float64(len(s))
		my += q[1] / float64(len(s))
	}
	p := hw.pts[:0]
	for _, q := range s {
		x := mx + (q[0]-mx)*(1-inset)
		y := my + (q[1]-my)*(1-inset)
		p = append(p, [2]float64{cx + x*rx, cy + y*ry})
	}
	hw.pts = p
	return p
}

// bat draws a bat centred at (x, y) in pixels, beat (in wing positions,
// four to a beat) setting its wings: up, level, down, level, as smooth's
// frames go, but swept smoothly between.
func (hw *halloween) bat(c *pixels.Canvas, x, y, cw, ch, beat float64) {
	lift := math.Cos(2 * math.Pi * beat / 4) // 1 up, -1 down
	span := batW / 2.0 * cw * (0.92 - 0.12*math.Abs(lift))
	tip := -lift * 0.42 * ch
	wing := scale(batCol, 0.85)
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
		c.Line(w0[0], w0[1], w1[0], w1[1], r, batCol, 0.9)
		c.Line(w1[0], w1[1], w2[0], w2[1], r, batCol, 0.9)
		// Ears.
		c.Polygon([][2]float64{
			{x + s*0.05*cw, y - 0.2*ch}, {x + s*0.3*cw, y - 0.2*ch}, {x + s*0.24*cw, y - 0.36*ch},
		}, scale(batCol, 0.7), 0.9)
	}
	body := scale(batCol, 0.65)
	c.Ellipse(x, y+0.04*ch, 0.24*cw, 0.18*ch, 0, body, 0.92)
	c.Disc(x, y-0.15*ch, 0.2*cw, body, 0.92)
}
