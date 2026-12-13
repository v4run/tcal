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

// Kite counts, sizes, motion and colours, copied from
// internal/smooth/eventart's sankranti.go so the pixel kites fly where the
// braille ones do and bob at the same pace.
const (
	kiteMin  = 2
	kiteMax  = 4
	kiteColW = 18 // column width
	kiteMinH = 12
	kiteMaxH = 20

	kiteDW, kiteDH = 6, 10 // smooth's kite sprite, in dots

	kiteBobX    = 0.6 // columns a kite drifts either side of home
	kiteBobY    = 0.4 // rows it rises and dips
	kiteDriftX  = 5.0 // seconds per sideways drift
	kiteDriftY  = 3.7 // seconds per rise and dip
	kiteTailN   = 8   // dots in a tail
	kiteTailAmp = 0.4 // columns the tail's end swings
	kiteTailHz  = 1.2 // waves per second running down a tail

	kiteTilt = 0.08 // radians a kite leans into its drift
)

var (
	kiteCols = [...]scene.RGB{
		{R: 205, G: 80, B: 70},   // red
		{R: 230, G: 150, B: 60},  // saffron
		{R: 85, G: 145, B: 205},  // blue
		{R: 100, G: 170, B: 95},  // green
		{R: 200, G: 100, B: 160}, // pink
	}
	kiteString = scene.RGB{R: 175, G: 170, B: 160} // cotton manja

	kiteSpar = scene.RGB{R: 215, G: 195, B: 150} // split bamboo
)

// sankranti is a few diamond kites bobbing in the upper half of a column
// on the left, each with a rippling tail and a string running down to one
// flyer at the column's bottom edge.
type sankranti struct {
	w, h  int
	t     float64 // seconds
	n     int
	home  [kiteMax]int // home row of each kite, scaled to the column in pos
	phase [kiteMax][3]float64
	cols  [kiteMax]scene.RGB
	pts   [][2]float64 // scratch for polygons
}

func init() {
	arts[events.Sankranti] = func(rng *rand.Rand) Art {
		s := &sankranti{n: kiteMin + rng.IntN(kiteMax-kiteMin+1)}
		for i, p := range rng.Perm(len(kiteCols))[:kiteMax] {
			s.cols[i] = kiteCols[p]
		}
		for i := range s.home {
			s.home[i] = rng.IntN(1 << 16)
			for j := range s.phase[i] {
				s.phase[i][j] = rng.Float64() * 2 * math.Pi
			}
		}
		return s
	}
}

func (s *sankranti) Resize(w, h int) { s.w, s.h = max(w, 0), max(h, 0) }

func (s *sankranti) Step(dt time.Duration) { s.t += max(dt, 0).Seconds() }

func (s *sankranti) SetTime(time.Time, events.Occurrence) {}

// Bounds is a column down the left side, from near the top.
func (s *sankranti) Bounds() smootheventart.Region {
	return edgeRegion(s.w, s.h, kiteColW, columnHeight(s.h, kiteMinH, kiteMaxH), false, false)
}

// pos is kite i's top-left corner now, in region cells: spread across the
// column, in its upper half, drifting gently about home. Copied from
// internal/smooth/eventart.
func (s *sankranti) pos(r smootheventart.Region, i int) (x, y float64) {
	w, h := float64(r.W), r.H
	cx := float64(kiteDW)/4 + 1
	if s.n > 1 {
		cx += float64(i) * (w - 2*cx) / float64(s.n-1)
	}
	span := max(1, h/2-4)
	x = cx - float64(kiteDW)/4 + kiteBobX*math.Sin(2*math.Pi*s.t/kiteDriftX+s.phase[i][0])
	y = float64(s.home[i]%span+1) + kiteBobY*math.Sin(2*math.Pi*s.t/kiteDriftY+s.phase[i][1])
	return x, y
}

func (s *sankranti) Paint(c *pixels.Canvas, b scene.Box) {
	r := s.Bounds()
	if r.W == 0 || r.Touches(b) {
		return
	}
	cw, ch := c.Cell()
	du, dv := cw/2, ch/4 // one of smooth's dots
	ox, oy := float64(r.X0)*cw, float64(r.Y0)*ch
	// Every string meets at the flyer, at the bottom of the column.
	fx, fy := ox+float64(r.W)/2*cw, oy+(float64(r.H)-0.125)*ch

	var poses [kiteMax]pose
	for i := range s.n {
		x, y := s.pos(r, i)
		// The kite's middle, in pixels: its sprite is kiteDW×kiteDH dots.
		lean := kiteTilt * math.Cos(2*math.Pi*s.t/kiteDriftX+s.phase[i][0])
		poses[i] = newPose(ox+x*cw+kiteDW/2*du, oy+y*ch+kiteDH/2*dv, lean)
	}
	sw := max(0.35, 0.03*ch)
	for i := range s.n {
		tip := poses[i].at(0, 4*dv) // the diamond's bottom point
		c.Line(tip[0], tip[1], fx, fy, sw, kiteString, 0.4)
	}
	for i := range s.n {
		s.tail(c, poses[i], i, du, dv)
		s.kite(c, poses[i], s.cols[i], du, dv)
	}
}

// tail draws kite i's ribbon hanging from the bottom of its sprite, a
// wave running down it as smooth's does, tapering to its end.
func (s *sankranti) tail(c *pixels.Canvas, p pose, i int, du, dv float64) {
	col := lerp(s.cols[i], kiteSpar, 0.15)
	top := p.at(0, 5*dv)
	px, py := top[0], top[1]
	for j := 1; j <= kiteTailN; j++ {
		f := float64(j) / kiteTailN
		off := kiteTailAmp * f * math.Sin(2*math.Pi*(f-kiteTailHz*s.t)+s.phase[i][2])
		// Hang straight down from the tail's top, as smooth's does.
		x, y := top[0]+off*2*du, top[1]+float64(j)*dv
		c.Line(px, py, x, y, max(0.5, (1.3-0.8*f)*du/4), col, 0.85-0.35*f)
		px, py = x, y
	}
}

// kite draws a diamond kite centred on p: two tinted halves either side
// of a bamboo spine, an arched bow across its widest part and a small
// tail flap at its foot. Points are local pixel offsets, built from
// smooth's 6×10-dot sprite: top at dot row 0, widest at 3, point at 9.
func (s *sankranti) kite(c *pixels.Canvas, p pose, col scene.RGB, du, dv float64) {
	top, bot := [2]float64{0, -5 * dv}, [2]float64{0, 4 * dv}
	left, right := [2]float64{-3 * du, -2 * dv}, [2]float64{3 * du, -2 * dv}
	// The flap under the point.
	s.pts = p.poly(s.pts, [2]float64{0, 3.2 * dv}, [2]float64{-0.9 * du, 5 * dv}, [2]float64{0.9 * du, 5 * dv})
	c.Polygon(s.pts, scale(col, 0.65), 0.92)
	// The halves: one in the light, one turned slightly away.
	s.pts = p.poly(s.pts, top, left, bot)
	c.Polygon(s.pts, col, 0.92)
	s.pts = p.poly(s.pts, top, right, bot)
	c.Polygon(s.pts, scale(col, 0.78), 0.92)
	// A paler band across the upper half, as patangs often carry.
	s.pts = p.poly(s.pts, top, [2]float64{-1.5 * du, -3.5 * dv}, [2]float64{0, -3.2 * dv}, [2]float64{1.5 * du, -3.5 * dv})
	c.Polygon(s.pts, lerp(col, kiteSpar, 0.35), 0.6)

	sr := max(0.4, du/8)
	p.line(c, top[0], top[1], bot[0], bot[1], sr, kiteSpar, 0.7)
	// The bow arches up from corner to corner.
	const segs = 6
	px, py := left[0], left[1]
	for k := 1; k <= segs; k++ {
		f := float64(k) / segs
		x := left[0] + (right[0]-left[0])*f
		y := left[1] - 1.4*dv*4*f*(1-f)
		p.line(c, px, py, x, y, sr, kiteSpar, 0.7)
		px, py = x, y
	}
}
