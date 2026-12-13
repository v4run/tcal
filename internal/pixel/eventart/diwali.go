package eventart

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/pixel/art"
	"github.com/v4run/tcal/internal/pixel/fx"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	smootheventart "github.com/v4run/tcal/internal/smooth/eventart"
)

// Lamp layout, timing and colours, copied from internal/smooth/eventart's
// diwali.go so the pixel diyas sit where the braille ones do and flicker
// at the same pace.
const (
	diyaW         = 3 // cells; the flame sits over the middle one
	diyaSpacing   = 7 // columns from one diya to the next
	diyaMin       = 5
	diyaMax       = 9
	diyaMaxH      = 6   // lamps plus room for bursts above them
	diyaFlicker   = 3.5 // flame shape changes per second, each
	diyaGlow      = 9.0 // radians per second of the flame's brightness wobble
	diyaBurstRate = 0.5 // bursts per second
	diyaMargin    = 1   // columns kept clear at each side
	diyaBurstR    = 1   // largest burst radius, in rows
)

// Flame colours and shapes, shared with the pixel trees.
var (
	flameCol    = art.FlameCol
	flameTip    = art.FlameTip
	flameCore   = art.FlameCore
	flameShapes = art.FlameShapes
)

// diwali is a row of diyas along the bottom edge with flickering flames,
// and the odd small burst above them.
type diwali struct {
	w, h  int
	rng   *rand.Rand
	t     float64 // seconds
	n     int     // diyas
	shape [diyaMax]int
	glow  [diyaMax]float64 // brightness wobble phase
	fw    *smootheventart.Fireworks
	pen   art.Pen
}

func init() {
	arts[events.Diwali] = func(rng *rand.Rand) Art {
		d := &diwali{rng: rng, fw: smootheventart.NewFireworksColors(rng, diyaBurstR, smootheventart.DiwaliCols...)}
		for i := range d.shape {
			d.shape[i] = rng.IntN(len(flameShapes))
			d.glow[i] = rng.Float64() * 2 * math.Pi
		}
		return d
	}
}

func (d *diwali) Resize(w, h int) {
	d.w, d.h = max(w, 0), max(h, 0)
	d.n = min(diyaMax, max(diyaMin, d.w/14))
	r := d.Bounds()
	d.fw.Resize(r.W, max(r.H-2, 0))
}

func (d *diwali) Step(dt time.Duration) {
	dt = max(dt, 0)
	d.t += dt.Seconds()
	p := 1 - math.Exp(-diyaFlicker*dt.Seconds())
	for i := range d.n {
		if d.rng.Float64() < p {
			d.shape[i] = (d.shape[i] + 1 + d.rng.IntN(len(flameShapes)-1)) % len(flameShapes)
		}
	}
	d.fw.Step(dt, diyaBurstRate)
}

func (d *diwali) SetTime(time.Time, events.Occurrence) {}

// Bounds is a strip centered on the bottom edge: the lamps on the last two
// rows and burst room above, shrinking on short screens.
func (d *diwali) Bounds() smootheventart.Region {
	bw := (d.n-1)*diyaSpacing + diyaW
	bh := min(diyaMaxH, d.h/6)
	if bh < 2 || d.w < bw+2*diyaMargin {
		return smootheventart.Region{}
	}
	return smootheventart.Region{X0: (d.w - bw) / 2, Y0: d.h - bh, W: bw, H: bh}
}

func (d *diwali) Paint(c *pixels.Canvas, b scene.Box) {
	r := d.Bounds()
	if r.W == 0 || r.Touches(b) {
		return
	}
	fx.Fireworks(c, d.fw.Bursts(), float64(r.X0), float64(r.Y0))
	cw, ch := c.Cell()
	top := float64(r.Y0) * ch // the region's top edge, in pixels
	base := float64(r.Y0 + r.H - 1)
	for i := range d.n {
		x := float64(r.X0 + i*diyaSpacing)
		k := 0.5 + 0.5*math.Sin(diyaGlow*d.t+d.glow[i])
		d.pen.Diya(c, x*cw, base*ch, cw, ch)
		d.pen.DiyaFlame(c, (x+1.5)*cw, (base+0.1)*ch, cw, ch, top, flameShapes[d.shape[i]], k)
	}
}
