package eventart

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/pixel/art"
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

// batCol is the bats' dusk violet.
var batCol = scene.RGB{R: 125, G: 110, B: 150}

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
	pen  art.Pen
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
		art.Bat(c, (float64(r.X0)+bt.x+batW/2.0)*cw, (float64(r.Y0)+bt.y+0.5)*ch, cw, ch, hw.t/batBeat+bt.phase, batCol)
	}
	// The pumpkin fills its 9×4 cells at the bottom-left of the column.
	rx, ry := 0.47*pumpkinW*cw, 0.4*pumpkinH*ch
	cx := (float64(r.X0) + pumpkinW/2.0) * cw
	cy := float64(r.Y0+r.H)*ch - ry - 1.5
	k := 0.5 + 0.25*math.Sin(pumpkinFl*hw.t) + 0.25*math.Sin(2.3*pumpkinFl*hw.t+1)
	hw.pen.Pumpkin(c, cx, cy, rx, ry, lerp(art.FaceDim, art.FaceBright, k), k)
}
