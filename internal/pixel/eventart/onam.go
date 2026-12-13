package eventart

import (
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/pixel/art"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	smootheventart "github.com/v4run/tcal/internal/smooth/eventart"
)

// Pookalam size, ring layout and flower colours, copied from
// internal/smooth/eventart's onam.go so the pixel pookalam sits where the
// braille one does and gains its rings on the same days.
// Pookalam size, copied from internal/smooth/eventart's onam.go so the
// pixel pookalam sits where the braille one does and gains its rings on the
// same days.
const (
	onamRings = art.PookalamRings
	onamW     = 21 // cells
	onamH     = 11
)

// onam is a round pookalam in the bottom-left corner that gains rings day
// by day, from the centre out, and is complete on the last day.
type onam struct {
	w, h  int
	t     float64 // seconds
	rings int
	pen   art.Pen
}

func init() {
	arts[events.Onam] = func(*rand.Rand) Art { return &onam{rings: onamRings} }
}

func (o *onam) Resize(w, h int) { o.w, o.h = max(w, 0), max(h, 0) }

func (o *onam) Step(dt time.Duration) { o.t += max(dt, 0).Seconds() }

// SetTime fills ceil((day+1)/days × onamRings) rings, as smooth does.
func (o *onam) SetTime(now time.Time, occ events.Occurrence) {
	o.rings = onamRings
	if day, days := occ.Day(now); days > 0 {
		day = min(max(day, 0), days-1)
		o.rings = ((day+1)*onamRings + days - 1) / days
	}
}

// Bounds is the bottom-left corner.
func (o *onam) Bounds() smootheventart.Region {
	return edgeRegion(o.w, o.h, onamW, onamH, false, true)
}

// Paint lays the pookalam's rings in the middle of its region.
func (o *onam) Paint(c *pixels.Canvas, b scene.Box) {
	r := o.Bounds()
	if r.W == 0 || r.Touches(b) {
		return
	}
	cw, ch := c.Cell()
	pw, ph := float64(r.W)*cw, float64(r.H)*ch
	cx, cy := float64(r.X0)*cw+pw/2, float64(r.Y0)*ch+ph/2
	o.pen.Pookalam(c, cx, cy, min(pw, ph)/2-0.5, 1, o.rings, o.t)
}
