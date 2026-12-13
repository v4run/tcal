package eventart

import (
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/pixel/fx"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	smootheventart "github.com/v4run/tcal/internal/smooth/eventart"
)

// Band size and burst radius, copied from internal/smooth/eventart's
// newyear.go so the pixel band sits where the braille one does.
const (
	nyMaxH   = 6   // band height on tall screens
	nyMinH   = 3   // below this the band is too thin for bursts
	nyMinW   = 20  // narrower screens get no fireworks
	nyMargin = 1   // columns kept clear at each side
	nyMaxR   = 2.0 // largest burst radius, in rows

	// nyOpen is a launch rate high enough that the first step launches
	// for certain, as smooth opens with a burst so the art shows at once.
	nyOpen = 1e9
)

// newYear is fireworks in a band across the top, busiest around midnight.
type newYear struct {
	w, h int
	rate float64 // launches per second, from smooth's NewYearRate
	shot bool    // the first burst has gone up
	fw   *smootheventart.Fireworks
}

func init() {
	arts[events.NewYear] = func(rng *rand.Rand) Art {
		return &newYear{
			rate: smootheventart.NewYearRate(time.Time{}), // midnight: the peak
			fw:   smootheventart.NewFireworksColors(rng, nyMaxR, smootheventart.NewYearCols...),
		}
	}
}

func (n *newYear) Resize(w, h int) {
	n.w, n.h = max(w, 0), max(h, 0)
	n.shot = false // the bursts are gone, so open with a fresh one
	r := n.Bounds()
	n.fw.Resize(r.W, r.H)
}

func (n *newYear) Step(dt time.Duration) {
	rate := n.rate
	if !n.shot && n.Bounds().W > 0 && dt > 0 {
		rate, n.shot = nyOpen, true
	}
	n.fw.Step(dt, rate)
}

// SetTime sets the launch rate from now's distance to the nearest
// midnight, as smooth does.
func (n *newYear) SetTime(now time.Time, _ events.Occurrence) {
	n.rate = smootheventart.NewYearRate(now)
}

// Bounds is a band across the top edge.
func (n *newYear) Bounds() smootheventart.Region {
	bh := min(nyMaxH, n.h/6)
	if n.w < nyMinW || bh < nyMinH {
		return smootheventart.Region{}
	}
	return smootheventart.Region{X0: nyMargin, Y0: 0, W: n.w - 2*nyMargin, H: bh}
}

func (n *newYear) Paint(c *pixels.Canvas, b scene.Box) {
	r := n.Bounds()
	if r.W == 0 || r.Touches(b) {
		return
	}
	fx.Fireworks(c, n.fw.Bursts(), float64(r.X0), float64(r.Y0))
}
