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

// Lantern sizes, layout and colours, copied from internal/smooth/eventart's
// lunarnewyear.go so the pixel lanterns hang where the braille ones do and
// swing at the same pace.
const (
	lanternW      = 5 // cells
	lanternRows   = 4 // cap, two rows of body, tassel
	lanternMaxStr = 2 // longest string above a lantern, in rows
	lanternSlot   = lanternW + 3
	lanternMin    = 3
	lanternMax    = 5
	lnyH          = lanternMaxStr + lanternRows
	lnyMargin     = 2 // columns kept clear at each side

	lnyGlow = 2.2 // radians per second of the candlelight's slow wobble
)

var (
	lanternRed  = scene.RGB{R: 205, G: 65, B: 55}
	lanternGold = scene.RGB{R: 220, G: 180, B: 85}

	lanternWarm = scene.RGB{R: 250, G: 150, B: 80} // candlelight through red paper
)

// lunarNewYear is a row of red lanterns hanging from the top edge, each
// swinging gently on its string and glowing from within.
type lunarNewYear struct {
	w, h  int
	t     float64 // seconds
	n     int
	str   [lanternMax]int // string length per lantern, 1..lanternMaxStr rows
	phase [lanternMax]float64
	pts   [][2]float64 // scratch for polygons
}

func init() {
	arts[events.LunarNewYear] = func(rng *rand.Rand) Art {
		l := &lunarNewYear{}
		for i := range lanternMax {
			l.str[i] = 1 + rng.IntN(lanternMaxStr)
			l.phase[i] = rng.Float64() * 2 * math.Pi
		}
		return l
	}
}

// lanternAnchor is the column lantern i of n hangs from in a band w wide:
// centred in its share of the band, so lanterns spread evenly. Copied from
// internal/smooth/eventart.
func lanternAnchor(i, n, w int) float64 {
	return float64((2*i+1)*w) / float64(2*n)
}

func (l *lunarNewYear) Resize(w, h int) {
	l.w, l.h = max(w, 0), max(h, 0)
	l.n = min(lanternMax, max(lanternMin, l.w/30))
}

func (l *lunarNewYear) Step(dt time.Duration) { l.t += max(dt, 0).Seconds() }

func (l *lunarNewYear) SetTime(time.Time, events.Occurrence) {}

// Bounds is a band across the top edge.
func (l *lunarNewYear) Bounds() smootheventart.Region {
	bw := l.w - 2*lnyMargin
	if bw < l.n*lanternSlot || l.h < 3*lnyH {
		return smootheventart.Region{}
	}
	return smootheventart.Region{X0: lnyMargin, Y0: 0, W: bw, H: lnyH}
}

func (l *lunarNewYear) Paint(c *pixels.Canvas, b scene.Box) {
	r := l.Bounds()
	if r.W == 0 || r.Touches(b) {
		return
	}
	cw, ch := c.Cell()
	x0, y0 := float64(r.X0)*cw, float64(r.Y0)*ch
	x1, y1 := float64(r.X0+r.W)*cw, float64(r.Y0+r.H)*ch
	for i := range l.n {
		ax := (float64(r.X0) + lanternAnchor(i, l.n, r.W)) * cw
		lx := ax + sway(l.t, l.phase[i])*cw
		hy := y0 + (float64(l.str[i])+0.5)*ch // the hook, where smooth's string ends
		// The string swings from a fixed point on the top edge.
		c.Line(ax, y0+0.5, lx, hy, max(0.45, 0.03*ch), scale(lanternGold, 0.8), 0.75)
		p := newPose(lx, hy, hangTilt(ax, y0, lx, hy))
		k := 0.5 + 0.5*math.Sin(lnyGlow*l.t+2*l.phase[i])
		l.lantern(c, p, cw, ch, k, sway(l.t-0.35, l.phase[i])-sway(l.t, l.phase[i]))
		// The candle's light through the paper and round the lantern,
		// kept inside the band.
		g := p.at(0, 1.5*ch)
		rx, ry := clampGlow(g[0], g[1], 3.6*cw, 1.6*ch, x0, y0, x1, y1)
		c.Glow(g[0], g[1], rx, ry, lerp(lanternRed, lanternWarm, 0.6), 0.3+0.1*k)
	}
}

// lantern draws a round red paper lantern hanging from its hook at p's
// origin: a gold cap, a ribbed body lit from inside with brightness k
// (0..1), a gold foot and a tassel whose threads trail by lag cells.
func (l *lunarNewYear) lantern(c *pixels.Canvas, p pose, cw, ch, k, lag float64) {
	goldDark := scale(lanternGold, 0.72)
	// The tassel first, so the foot covers its top: a knot, then threads
	// fanning down, trailing the swing a little.
	tr := max(0.45, 0.025*ch)
	for j := -3; j <= 3; j++ {
		u := float64(j) * 0.1 * cw
		col := lanternGold
		if j%2 != 0 {
			col = goldDark
		}
		p.line(c, u*0.3, 2.85*ch, u+lag*0.5*cw, 3.42*ch, tr, col, 0.85)
	}
	p.ellipse(c, 0, 2.8*ch, 0.16*cw, 0.1*ch, lanternGold, 0.92)

	// The body: from the rim in, each rib a shade lighter, with a dark seam
	// round it, so the paper glows brighter toward the candle in the middle.
	rx, ry := 2.45*cw, 1.0*ch
	ribs := [...]struct{ f, lit float64 }{{1, 0}, {0.76, 0.3}, {0.5, 0.55}, {0.24, 0.8}}
	seam := scale(lanternRed, 0.5)
	for _, rb := range ribs {
		col := lerp(scale(lanternRed, 0.72), lerp(lanternRed, lanternWarm, 0.3+0.2*k), rb.lit)
		p.ellipse(c, 0, 1.5*ch, rb.f*rx+0.9, ry, seam, 0.92)
		p.ellipse(c, 0, 1.5*ch, rb.f*rx, ry-0.5, col, 0.92)
	}
	// A sheen high on the left where the light catches the curve.
	p.ellipse(c, -1.1*cw, 1.1*ch, 0.35*cw, 0.14*ch, lerp(lanternRed, lanternWarm, 0.6), 0.25)

	// The gold cap and foot, shaded below and lit along the top.
	for _, band := range [...]struct{ v0, v1, hw float64 }{{0, 0.6, 0.95}, {2.38, 2.7, 0.85}} {
		l.pts = p.poly(l.pts,
			[2]float64{-band.hw * cw, band.v0 * ch}, [2]float64{band.hw * cw, band.v0 * ch},
			[2]float64{(band.hw + 0.12) * cw, band.v1 * ch}, [2]float64{-(band.hw + 0.12) * cw, band.v1 * ch})
		c.Polygon(l.pts, goldDark, 0.92)
		p.line(c, -band.hw*cw+1, band.v0*ch+1.2, band.hw*cw-1, band.v0*ch+1.2, max(0.5, 0.03*ch), lanternGold, 0.85)
	}
}
