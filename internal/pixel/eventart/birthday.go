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

// Cake, candle and confetti sizes, timings and colours, copied from
// internal/smooth/eventart's birthday.go so the pixel cake sits where the
// braille one does and its candles and confetti keep the same pace. The
// flames flicker at diyaFlicker and wobble at diyaGlow, as smooth's do.
const (
	cakeW     = 13 // cells
	cakeH     = 7  // a flame row, a candle row and five rows of cake
	candleMin = 3
	candleMax = 5
	candleX0  = 3 // first and last candle cells, on the top tier
	candleX1  = 9

	confettiN     = 14
	confettiFall  = 1.0 // slowest rows per second; each piece adds up to confettiFallX more
	confettiFallX = 0.8
	confettiSway  = 0.5 // columns a piece flutters either side
	confettiSpin  = 4.0 // turns per second, flipping a fleck between flat and upright
	bdayColW      = 15
	bdayMinH      = 12
	bdayMaxH      = 22

	// confettiTwirl is radians per second a fleck turns in the plane as it
	// tumbles, either way.
	confettiTwirl = 1.6
)

var (
	frostingCol = scene.RGB{R: 230, G: 222, B: 210} // cream
	spongeCol   = scene.RGB{R: 200, G: 120, B: 140} // rose
	candleCols  = [...]scene.RGB{
		{R: 120, G: 165, B: 210}, // blue
		{R: 215, G: 135, B: 165}, // pink
		{R: 125, G: 190, B: 150}, // mint
		{R: 225, G: 200, B: 110}, // lemon
		{R: 170, G: 140, B: 205}, // lilac
	}
	confettiCols = [...]scene.RGB{
		{R: 210, G: 95, B: 90},
		{R: 225, G: 190, B: 85},
		{R: 105, G: 175, B: 115},
		{R: 95, G: 150, B: 210},
		{R: 190, G: 115, B: 200},
		{R: 95, G: 185, B: 190},
	}
	plateCol = scene.RGB{R: 175, G: 180, B: 195} // a pale china plate
)

type confetto struct {
	x, y  float64 // home column and row, in region cells
	speed float64 // rows per second
	phase float64
	twirl float64 // radians per second it turns in the plane
	col   scene.RGB
}

// birthdayArt is a cake in the bottom-right corner with flickering candles,
// and confetti tumbling down the column above it.
type birthdayArt struct {
	w, h     int
	t        float64 // seconds
	rng      *rand.Rand
	n        int
	shape    [candleMax]int
	glow     [candleMax]float64
	cols     [candleMax]scene.RGB
	confetti [confettiN]confetto
	pts      [][2]float64 // scratch for polygons
}

func init() {
	arts[events.Birthday] = func(rng *rand.Rand) Art {
		b := &birthdayArt{rng: rng, n: candleMin + rng.IntN(candleMax-candleMin+1)}
		for i := range b.shape {
			b.shape[i] = rng.IntN(len(flameShapes))
			b.glow[i] = rng.Float64() * 2 * math.Pi
			b.cols[i] = candleCols[(i+rng.IntN(2))%len(candleCols)]
		}
		return b
	}
}

func (b *birthdayArt) Resize(w, h int) {
	b.w, b.h = max(w, 0), max(h, 0)
	// Spread the confetti over the whole fall so it shows at once.
	for i := range b.confetti {
		b.drop(&b.confetti[i])
		b.confetti[i].y = b.rng.Float64() * b.fallH()
	}
}

// fallH is the rows above the cake that confetti falls through; a piece is
// taken away half a row early, so it stays clear of the cake.
func (b *birthdayArt) fallH() float64 { return max(float64(b.Bounds().H-cakeH)-0.5, 0) }

// drop restarts a confetto at the top of the column.
func (b *birthdayArt) drop(p *confetto) {
	*p = confetto{
		x:     confettiSway + b.rng.Float64()*max(float64(b.Bounds().W)-1-2*confettiSway, 0),
		speed: confettiFall + confettiFallX*b.rng.Float64(),
		phase: b.rng.Float64() * 2 * math.Pi,
		twirl: confettiTwirl * (2*b.rng.Float64() - 1),
		col:   confettiCols[b.rng.IntN(len(confettiCols))],
	}
}

func (b *birthdayArt) Step(dt time.Duration) {
	dt = max(dt, 0)
	b.t += dt.Seconds()
	p := chance(diyaFlicker, dt)
	for i := range b.n {
		if b.rng.Float64() < p {
			b.shape[i] = (b.shape[i] + 1 + b.rng.IntN(len(flameShapes)-1)) % len(flameShapes)
		}
	}
	for i := range b.confetti {
		c := &b.confetti[i]
		if c.y += c.speed * dt.Seconds(); c.y >= b.fallH() {
			b.drop(c)
		}
	}
}

func (b *birthdayArt) SetTime(time.Time, events.Occurrence) {}

// Bounds is a column up the right side, down to the bottom corner.
func (b *birthdayArt) Bounds() smootheventart.Region {
	return edgeRegion(b.w, b.h, bdayColW, columnHeight(b.h, bdayMinH, bdayMaxH), true, true)
}

// candleX is the cake-local cell of candle i.
func (b *birthdayArt) candleX(i int) int {
	return candleX0 + i*(candleX1-candleX0)/max(b.n-1, 1)
}

func (b *birthdayArt) Paint(c *pixels.Canvas, bx scene.Box) {
	r := b.Bounds()
	if r.W == 0 || r.Touches(bx) {
		return
	}
	cw, ch := c.Cell()
	for _, p := range b.confetti {
		b.confetto(c, p, float64(r.X0), float64(r.Y0), cw, ch)
	}
	// at maps cake-local cells to canvas pixels.
	x0, y0 := float64(r.X0+r.W-cakeW), float64(r.Y0+r.H-cakeH)
	at := func(x, y float64) [2]float64 { return [2]float64{(x0 + x) * cw, (y0 + y) * ch} }

	// A plate under the cake, then the bottom tier and the top tier, the
	// lower drawn first so the upper's base sits on its icing.
	pl := at(cakeW/2.0, 6.8)
	c.Ellipse(pl[0], pl[1], 0.48*cakeW*cw, 0.12*ch, 0, scale(plateCol, 0.75), 0.9)
	c.Ellipse(pl[0], pl[1]-0.03*ch, 0.45*cakeW*cw, 0.07*ch, 0, plateCol, 0.9)
	b.tier(c, at, 0.25, 12.75, 4, 6.72, 6.2, 5)
	b.tier(c, at, 2.1, 10.9, 2, 3.98, 0, 4)

	// Candles on the top tier, each flame with its own small glow kept
	// inside the region.
	top := float64(r.Y0) * ch
	for i := range b.n {
		x := float64(b.candleX(i)) + 0.5
		k := 0.5 + 0.5*math.Sin(diyaGlow*b.t+b.glow[i])
		b.candle(c, at, x, b.cols[i])
		f := at(x, 1.06)
		b.flame(c, f[0], f[1], cw, ch, top, flameShapes[b.shape[i]], k)
	}
}

// tier draws a cake tier spanning cake-local columns x0..x1 and rows
// y0..y1: rose sponge shaded toward the right, a cream filling at row fill
// (0 for none), and cream icing over the top with drips of uneven length,
// drips of them in all.
func (b *birthdayArt) tier(c *pixels.Canvas, at func(x, y float64) [2]float64, x0, x1, y0, y1, fill float64, drips int) {
	cw, ch := (at(1, 0)[0] - at(0, 0)[0]), (at(0, 1)[1] - at(0, 0)[1])
	rnd := 0.12 // corner rounding, in rows
	body := []([2]float64){
		at(x0, y0+0.1), at(x1, y0+0.1), at(x1, y1-rnd), at(x1-0.15, y1), at(x0+0.15, y1), at(x0, y1-rnd),
	}
	c.Polygon(body, scale(spongeCol, 0.8), 0.92)
	w := x1 - x0
	c.Polygon([][2]float64{at(x0, y0+0.1), at(x1-0.22*w, y0+0.1), at(x1-0.22*w, y1), at(x0+0.15, y1), at(x0, y1-rnd)}, spongeCol, 0.92)
	c.Polygon([][2]float64{at(x0+0.04*w, y0+0.1), at(x0+0.1*w, y0+0.1), at(x0+0.1*w, y1-0.05), at(x0+0.04*w, y1-0.08)},
		lerp(spongeCol, frostingCol, 0.25), 0.6)
	if fill > 0 {
		l, rr := at(x0+0.05, fill), at(x1-0.05, fill)
		c.Line(l[0], l[1], rr[0], rr[1], 0.07*ch, scale(frostingCol, 0.85), 0.85)
	}
	// Icing: a band over the top with a rounded lip, and drips hanging
	// from it at a hashed length each.
	ice := [][2]float64{at(x0-0.05, y0+0.05), at(x0+0.1, y0-0.02), at(x1-0.1, y0-0.02), at(x1+0.05, y0+0.05), at(x1+0.05, y0+0.36), at(x0-0.05, y0+0.36)}
	c.Polygon(ice, scale(frostingCol, 0.85), 0.94)
	c.Polygon([][2]float64{at(x0+0.05, y0), at(x1-0.3, y0), at(x1-0.3, y0+0.22), at(x0+0.05, y0+0.22)}, frostingCol, 0.94)
	rad := 0.11 * ch
	for i := range drips {
		f := (float64(i) + 0.5) / float64(drips)
		x := x0 + 0.3 + (w-0.6)*f
		l := 0.5 + 0.28*math.Sin(float64(i)*2.4+x0)
		p, q := at(x, y0+0.3), at(x, y0+l)
		col := frostingCol
		if f > 0.78 {
			col = scale(frostingCol, 0.85)
		}
		c.Line(p[0], p[1], q[0], q[1], min(rad, 0.3*cw), col, 0.94)
	}
}

// candle draws a striped candle standing on the top tier at cake-local
// column x.
func (b *birthdayArt) candle(c *pixels.Canvas, at func(x, y float64) [2]float64, x float64, col scene.RGB) {
	p0, p1 := at(x-0.17, 1.08), at(x+0.17, 2.02)
	c.Polygon([][2]float64{p0, {p1[0], p0[1]}, p1, {p0[0], p1[1]}}, col, 0.92)
	c.Polygon([][2]float64{{p0[0] + 0.62*(p1[0]-p0[0]), p0[1]}, {p1[0], p0[1]}, p1, {p0[0] + 0.62*(p1[0]-p0[0]), p1[1]}}, scale(col, 0.75), 0.92)
	// Two light stripes winding round it.
	h, wd := p1[1]-p0[1], p1[0]-p0[0]
	for _, v := range []float64{0.3, 0.7} {
		c.Line(p0[0]+0.1*wd, p0[1]+(v+0.12)*h, p1[0]-0.1*wd, p0[1]+(v-0.12)*h, max(0.4, 0.04*h), lerp(col, frostingCol, 0.6), 0.75)
	}
}

// flame draws a candle flame standing at pixel (x, y), in shape s with
// brightness k (0..1), the colour lerped as smooth's is, with a glow that
// stays below the region's top edge at pixel row top.
func (b *birthdayArt) flame(c *pixels.Canvas, x, y, cw, ch, top float64, s struct{ lean, h float64 }, k float64) {
	h := 0.85 * s.h * ch
	col := lerp(flameTip, flameCol, 0.4+0.6*k)
	cy := y - 0.45*h
	c.Glow(x, cy, 1.2*cw, min(0.75*ch, cy-top), col, 0.28+0.14*k)
	b.pts = teardrop(b.pts, x, y, 0.3*cw, h, 0.8*s.lean*cw)
	c.Polygon(b.pts, col, 0.95)
	b.pts = teardrop(b.pts, x, y-0.04*ch, 0.14*cw, 0.5*h, 0.4*s.lean*cw)
	c.Polygon(b.pts, lerp(flameCol, flameCore, 0.5+0.4*k), 0.9)
	c.Line(x, y+0.02*ch, x, y-0.06*ch, max(0.4, 0.03*ch), scale(flameTip, 0.25), 0.9) // the wick
}

// confetto draws one fleck as a small rectangle tumbling as it falls: it
// turns in the plane and flips end over end at smooth's spin, its face
// foreshortening and darkening as it turns away.
func (b *birthdayArt) confetto(c *pixels.Canvas, p confetto, rx, ry, cw, ch float64) {
	x := p.x + confettiSway*math.Sin(2*math.Pi*b.t/2.5+p.phase)
	px, py := (rx+x+0.5)*cw, (ry+p.y+0.35)*ch
	flip := math.Cos(2*math.Pi*confettiSpin/2*b.t + p.phase) // -1..1, the face's tilt
	a := p.phase + p.twirl*b.t
	hl, hw := 0.42*cw, 0.13*ch*max(math.Abs(flip), 0.15)
	sa, ca := math.Sincos(a)
	pts := b.pts[:0]
	for _, q := range [4][2]float64{{-hl, -hw}, {hl, -hw}, {hl, hw}, {-hl, hw}} {
		pts = append(pts, [2]float64{px + q[0]*ca - q[1]*sa, py + q[0]*sa + q[1]*ca})
	}
	b.pts = pts
	col := p.col
	if flip < 0 {
		col = scale(col, 0.7) // the back of the paper, in shade
	}
	c.Polygon(pts, scale(col, 0.75+0.25*math.Abs(flip)), 0.9)
}
