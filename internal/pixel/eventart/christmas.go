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

// Tree size, timing and colours, copied from internal/smooth/eventart's
// christmas.go so the pixel tree sits where the braille one does and its
// lights keep the same rhythm.
const (
	treeW      = 13 // cells
	treeH      = 8
	treeMargin = 1
	treeTiers  = 3

	twinkleRate   = 4.0 // radians per second of each light's brightness pulse
	twinkleChange = 1.5 // seconds each light holds a colour before crossfading
	twinkleBlend  = 0.4 // seconds of that crossfade
)

var (
	treeCol   = scene.RGB{R: 70, G: 145, B: 85}  // pine
	shadeCol  = scene.RGB{R: 50, G: 110, B: 65}  // pine in shadow
	trunkCol  = scene.RGB{R: 135, G: 95, B: 60}  // bark
	starCol   = scene.RGB{R: 240, G: 205, B: 95} // gold
	lightCols = [...]scene.RGB{
		{R: 225, G: 75, B: 65},   // red
		{R: 240, G: 195, B: 80},  // gold
		{R: 95, G: 145, B: 230},  // blue
		{R: 230, G: 230, B: 220}, // white
	}

	// treeLights is the cells inside the body that hold a light, scattered
	// down the tiers like a garland.
	treeLights = [][2]int{
		{6, 2},
		{7, 3},
		{5, 4}, {8, 4},
		{4, 5}, {7, 5},
		{3, 6}, {6, 6}, {9, 6},
	}
)

// Tier geometry in tree-local cells, matching smooth's inTree: tier k's
// apex is at tierTop(k), its hem at tierTop(k)+tierH, and its hem spans
// tierHalf(k) cells either side of the tree's centre line.
const (
	treeMid    = treeW / 2.0
	tierH      = 2.5
	edgePoints = 4 // jittered points down each side of a tier
	hemTips    = 5 // drooping branch tips along each tier's hem
	jitterAmp  = 0.14
)

func tierTop(k int) float64  { return 1 + 1.75*float64(k) }
func tierHalf(k int) float64 { return 3 + 1.5*float64(k) }

// christmas is a fir tree in the bottom-right corner with a glowing star
// and twinkling lights.
type christmas struct {
	w, h   int
	t      float64 // seconds
	phase  []float64
	jitter [treeTiers][2*edgePoints + hemTips]float64 // per tier, -1..1
}

func init() {
	arts[events.Christmas] = func(rng *rand.Rand) Art {
		c := &christmas{phase: make([]float64, len(treeLights))}
		for i := range c.phase {
			c.phase[i] = rng.Float64() * 2 * math.Pi
		}
		for k := range c.jitter {
			for i := range c.jitter[k] {
				c.jitter[k][i] = 2*rng.Float64() - 1
			}
		}
		return c
	}
}

func (c *christmas) Resize(w, h int) { c.w, c.h = max(w, 0), max(h, 0) }

func (c *christmas) Step(dt time.Duration) { c.t += max(dt, 0).Seconds() }

func (c *christmas) SetTime(time.Time, events.Occurrence) {}

// Bounds is the bottom-right corner, one cell in from each edge.
func (c *christmas) Bounds() smootheventart.Region {
	if c.w < treeW+2*treeMargin || c.h < treeH+2*treeMargin {
		return smootheventart.Region{}
	}
	return smootheventart.Region{X0: c.w - treeW - treeMargin, Y0: c.h - treeH - treeMargin, W: treeW, H: treeH}
}

func (c *christmas) Paint(cv *pixels.Canvas, b scene.Box) {
	r := c.Bounds()
	if r.W == 0 || r.Touches(b) {
		return
	}
	cw, ch := cv.Cell()
	// at maps tree-local cells to canvas pixels.
	at := func(x, y float64) (float64, float64) {
		return (float64(r.X0) + x) * cw, (float64(r.Y0) + y) * ch
	}
	pts := func(local [][2]float64) [][2]float64 {
		out := make([][2]float64, len(local))
		for i, p := range local {
			out[i][0], out[i][1] = at(p[0], p[1])
		}
		return out
	}

	// Trunk: a bark post under the bottom tier, its right side in shadow.
	cv.Polygon(pts([][2]float64{{5.95, 6.6}, {7.05, 6.6}, {7.15, 7.8}, {5.85, 7.8}}), trunkCol, 0.85)
	cv.Polygon(pts([][2]float64{{6.65, 6.6}, {7.05, 6.6}, {7.15, 7.8}, {6.7, 7.8}}), scale(trunkCol, 0.75), 0.85)

	// Tiers, top first so each lower tier overlaps the hem of the one above:
	// the whole tier in shadow, then a lit pine body pulled in from the
	// right side and up from the hem, leaving shade along both.
	for k := range treeTiers {
		cv.Polygon(pts(c.tier(k, 0, 0)), shadeCol, 0.9)
		cv.Polygon(pts(c.tier(k, 0.9, 0.35)), treeCol, 0.9)
	}

	// Star: five points above the top tier, with a soft halo kept inside
	// the bounds.
	sx, sy := at(treeMid, 0.62)
	ro := 0.45 * ch
	star := make([][2]float64, 10)
	for i := range star {
		rad := ro
		if i%2 == 1 {
			rad = ro * 0.42
		}
		s, co := math.Sincos(-math.Pi/2 + float64(i)*math.Pi/5)
		star[i] = [2]float64{sx + rad*co, sy + rad*s}
	}
	cv.Glow(sx, sy, 1.8*ro, min(1.4*ro, sy-float64(r.Y0)*ch), starCol, 0.35)
	cv.Polygon(star, starCol, 0.95)

	// Lights: a small bulb with a halo, pulsing and crossfading.
	for i, l := range treeLights {
		x, y := at(float64(l[0])+0.5+0.25*float64(i%2), float64(l[1])+0.55)
		col := c.light(i)
		cv.Glow(x, y, 0.75*cw, 0.375*ch, col, 0.6)
		cv.Disc(x, y, 0.24*cw, col, 1)
	}
}

// tier is tier k's outline in tree-local cells: an apex, slightly irregular
// sides and a hem of drooping branch tips. inset pulls the right side in
// and lift raises the hem, both in cells, for the lit inner body.
func (c *christmas) tier(k int, inset, lift float64) [][2]float64 {
	j := c.jitter[k][:]
	top, hw := tierTop(k), tierHalf(k)
	bot := top + tierH - lift
	left, right := treeMid-hw, treeMid+hw-inset
	pts := make([][2]float64, 0, 1+2*edgePoints+2*hemTips+2)
	pts = append(pts, [2]float64{treeMid - 0.15*inset, top + 0.6*lift})
	// Right side, apex to hem.
	for i := 1; i <= edgePoints; i++ {
		f := float64(i) / float64(edgePoints+1)
		pts = append(pts, [2]float64{treeMid + (right-treeMid)*f + jitterAmp*j[i-1], top + (bot-top)*f})
	}
	// Hem, right to left: drooping tips with shallow notches between.
	pts = append(pts, [2]float64{right, bot + 0.06})
	for i := hemTips - 1; i >= 0; i-- {
		f := (float64(i) + 0.5) / float64(hemTips)
		x := left + (right-left)*f
		pts = append(pts,
			[2]float64{x + 0.35*(right-left)/float64(hemTips), bot - 0.16},
			[2]float64{x, bot + 0.04*j[2*edgePoints+i]},
		)
	}
	pts = append(pts, [2]float64{left, bot + 0.06})
	// Left side, hem to apex.
	for i := edgePoints; i >= 1; i-- {
		f := float64(i) / float64(edgePoints+1)
		pts = append(pts, [2]float64{treeMid - (treeMid-left)*f + jitterAmp*j[edgePoints+i-1], top + (bot-top)*f})
	}
	return pts
}

// light is light i's colour now: it holds each colour for a while, then
// crossfades to the next, pulsing gently all the while. Same rhythm as
// smooth's christmas.light.
func (c *christmas) light(i int) scene.RGB {
	p := c.phase[i]
	s := c.t/twinkleChange + p
	n := int(math.Floor(s))
	from := lightCols[(n%len(lightCols)+len(lightCols))%len(lightCols)]
	to := lightCols[((n+1)%len(lightCols)+len(lightCols))%len(lightCols)]
	frac := s - float64(n)
	blend := max(0, (frac*twinkleChange-(twinkleChange-twinkleBlend))/twinkleBlend)
	return scale(lerp(from, to, blend), 0.7+0.3*math.Sin(twinkleRate*c.t+p))
}
