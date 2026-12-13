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

// Flag size, ripple and colours, copied from internal/smooth/eventart's
// independence.go so the pixel flag flies where the braille one does and
// ripples at the same pace.
const (
	flagW     = 9 // cloth cells; 18×12 dots, the flag's 3:2
	flagBandN = 3
	flagPole  = 4 // pole rows below the cloth
	flagH     = flagBandN + flagPole

	flagWave   = 12.0 // dots from one ripple crest to the next
	flagPeriod = 1.4  // seconds for a crest to run the cloth's length of one wave
	flagShade  = 0.2  // how much the folds darken the cloth

	flagSpokes = 12 // the wheel's 24 spokes, halved to read at this size
)

var (
	flagSaffron = scene.RGB{R: 225, G: 145, B: 70}
	flagWhite   = scene.RGB{R: 225, G: 222, B: 212}
	flagGreen   = scene.RGB{R: 70, G: 145, B: 85}
	chakraCol   = scene.RGB{R: 60, G: 75, B: 160} // navy
	poleCol     = scene.RGB{R: 150, G: 120, B: 90}

	poleLight = scene.RGB{R: 205, G: 180, B: 145} // the staff's lit side
	finialCol = scene.RGB{R: 215, G: 180, B: 95}  // brass
)

// independence is a flag on a pole in the top-left corner: three bands
// with the wheel in the centre, a ripple running out to its free edge.
type independence struct {
	w, h int
	t    float64 // seconds
	pts  [][2]float64
}

func init() {
	arts[events.IndependenceDay] = func(*rand.Rand) Art { return &independence{} }
}

func (f *independence) Resize(w, h int) { f.w, f.h = max(w, 0), max(h, 0) }

func (f *independence) Step(dt time.Duration) { f.t += max(dt, 0).Seconds() }

func (f *independence) SetTime(time.Time, events.Occurrence) {}

// Bounds is the top-left corner: the pole and the cloth beside it.
func (f *independence) Bounds() smootheventart.Region {
	return edgeRegion(f.w, f.h, 1+flagW, flagH, false, false)
}

// wave is the ripple at cloth dot column x: 0..1, growing from nothing at
// the pole to full at the free edge. Copied from internal/smooth/eventart.
func (f *independence) wave(x float64) float64 {
	env := x / (2*flagW - 1)
	return env * (0.5 + 0.5*math.Sin(2*math.Pi*(x/flagWave-f.t/flagPeriod)))
}

func (f *independence) Paint(c *pixels.Canvas, b scene.Box) {
	r := f.Bounds()
	if r.W == 0 || r.Touches(b) {
		return
	}
	cw, ch := c.Cell()
	ox, oy := float64(r.X0)*cw, float64(r.Y0)*ch

	// The pole down the first cell's right half, as smooth's staff, with a
	// brass finial on top.
	px := ox + 0.75*cw
	pw := max(0.8, 0.09*ch)
	top, foot := oy+0.2*ch, oy+float64(r.H)*ch-pw-0.5
	c.Line(px, top, px, foot, pw, scale(poleCol, 0.75), 0.95)
	c.Line(px-0.4*pw, top, px-0.4*pw, foot, 0.4*pw, poleLight, 0.55)
	fr := min(1.6*pw, 0.25*cw-0.5)
	c.Disc(px, oy+fr+0.5, fr, finialCol, 0.95)
	c.Disc(px-0.35*fr, oy+0.6*fr+0.5, 0.4*fr, lerp(finialCol, flagWhite, 0.5), 0.7)

	// The cloth, in thin upright strips on whole pixels so they tile with
	// no seams: each lifted by the ripple at its edges and shaded by it.
	// It fills 3 rows less one dot, the room the ripple lifts it by.
	x0, x1 := math.Round(ox+cw), math.Round(ox+(1+flagW)*cw)
	y0 := oy + 0.5
	lift := ch / 4
	ht := 3*ch - lift - 1
	bh := ht / flagBandN
	dot := func(x float64) float64 { return max((x-x0)/(cw/2)-0.5, 0) } // cloth dot column at pixel x
	const sw = 2
	for xa := x0; xa < x1; xa += sw {
		xb := min(xa+sw, x1)
		ya, yb := y0+lift*f.wave(dot(xa)), y0+lift*f.wave(dot(xb))
		k := 1 - flagShade*f.wave(dot((xa+xb)/2))
		f.strip(c, xa, xb, ya, yb, ht, scale(flagWhite, k))
		f.strip(c, xa, xb, ya, yb, bh, scale(flagSaffron, k))
		f.strip(c, xa, xb, ya+2*bh, yb+2*bh, bh, scale(flagGreen, k))
	}

	// The wheel, in the middle of the white band, riding the ripple.
	wx := (x0 + x1) / 2
	k := 1 - flagShade*f.wave(dot(wx))
	wy := y0 + lift*f.wave(dot(wx)) + 1.5*bh
	wr := 0.42 * bh
	navy := scale(chakraCol, k)
	c.Disc(wx, wy, wr, navy, 0.95)
	c.Disc(wx, wy, wr-max(0.8, 0.15*wr), scale(flagWhite, k), 1)
	for i := range flagSpokes {
		s, co := math.Sincos(2 * math.Pi * float64(i) / flagSpokes)
		c.Line(wx, wy, wx+co*0.85*wr, wy+s*0.85*wr, max(0.3, 0.05*wr), navy, 0.75)
	}
	c.Disc(wx, wy, max(0.8, 0.18*wr), navy, 0.95)
}

// strip fills the quad from (xa, ya)–(xb, yb) down by height h.
func (f *independence) strip(c *pixels.Canvas, xa, xb, ya, yb, h float64, col scene.RGB) {
	f.pts = append(f.pts[:0], [2]float64{xa, ya}, [2]float64{xb, yb}, [2]float64{xb, yb + h}, [2]float64{xa, ya + h})
	c.Polygon(f.pts, col, 1)
}
