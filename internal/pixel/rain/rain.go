// Package rain is the pixel rain background: the rain simulation
// (internal/sim/rain) drawn as soft shapes into a pixels.Canvas. Drops are
// thin anti-aliased streaks along the wind's slant, brighter at the head
// and longer the faster they fall; splashes throw small arcs of droplets
// that fade, over a ripple on a soft wet ground band. There is no light.
//
// The braille renderer of the same simulation is internal/smooth/rain; it
// takes over, continuing the same drops, when pixels cannot be shown.
package rain

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	rainsim "github.com/v4run/tcal/internal/sim/rain"
	smoothrain "github.com/v4run/tcal/internal/smooth/rain"
)

var (
	_ pixels.Scene      = (*Scene)(nil)
	_ pixels.Fallbacker = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
)

// Scene is the rain painted in pixels. It owns its simulation and steps it
// once per Step.
type Scene struct {
	sim *rainsim.Sim
}

// New returns a w×h scene that draws randomness from rng, exactly as
// smooth rain's New would.
func New(w, h int, rng *rand.Rand) *Scene {
	return &Scene{sim: rainsim.New(w, h, rng)}
}

// Sim returns the simulation the scene paints.
func (s *Scene) Sim() *rainsim.Sim { return s.sim }

// Interval is the delay between Ticks.
func (s *Scene) Interval() time.Duration { return rainsim.Step }

// Tick advances one interval.
func (s *Scene) Tick() { s.Step(rainsim.Step) }

// Step advances the simulation by dt.
func (s *Scene) Step(dt time.Duration) { s.sim.Step(dt) }

// Resize changes the screen size, keeping the drop density constant.
func (s *Scene) Resize(w, h int) { s.sim.Resize(w, h) }

// Painting reports that the scene always paints pixels.
func (s *Scene) Painting() bool { return true }

// Smooth returns a braille renderer that owns the simulation from here on,
// so the same drops keep falling. This scene must not be stepped again.
func (s *Scene) Smooth() scene.Scene {
	sm := smoothrain.NewFrom(s.sim)
	sm.Own()
	return sm
}

// Glyph returns 0: the scene paints instead.
func (s *Scene) Glyph(int, int, scene.Box) rune { return 0 }

// RGB returns zero: the scene paints instead.
func (s *Scene) RGB(int, int, scene.Box) scene.RGB { return scene.RGB{} }

// Paint draws the frame onto c. It only draws: the caller clears c first.
// Rain ignores the calendar box; the pipeline's mask keeps it clear.
func (s *Scene) Paint(c *pixels.Canvas, _ scene.Box) {
	w, h := s.sim.Size()
	if w == 0 || h == 0 {
		return
	}
	cw, ch := c.Cell()
	g := float64(s.sim.Ground())
	surface := (g + surfaceAt) * ch
	paintGround(c, float64(w)*cw, surface, float64(h)*ch, ch)
	for _, sp := range s.sim.Splashes() {
		paintSplash(c, sp, surface, cw, ch)
	}
	wind := s.sim.Wind()
	for _, d := range s.sim.Drops() {
		if d.Y < 0 {
			continue // still above the screen
		}
		paintDrop(c, d, wind, float64(w)*cw, cw, ch)
	}
}

// Colours, after smooth rain's: blue-grey drops with paler heads, pale
// teal splashes, and wet dark ground with a sheen of the sky on top.
var (
	tailCol   = scene.RGB{R: 110, G: 150, B: 230}
	headCol   = scene.RGB{R: 200, G: 218, B: 245}
	splashCol = scene.RGB{R: 150, G: 210, B: 220}
	rippleCol = scene.RGB{R: 120, G: 170, B: 200}
	groundCol = scene.RGB{R: 58, G: 66, B: 84}
	sheenCol  = scene.RGB{R: 140, G: 160, B: 195}
)

// Shapes. Lengths in rows or columns, scaled by the cell; radii in cell
// widths, so they keep their look at any pixels per cell.
const (
	blur      = 0.055 // seconds of fall a streak shows: its length
	streakR   = 0.055 // streak half-width
	headR     = 0.07
	nearA     = 0.95 // opacity of the fastest (nearest) drop; slower ones fade
	farA      = 0.55
	surfaceAt = 0.25 // the ground's wet surface, down into the ground row
	feather   = 0.2  // rows over which the band fades in above the surface
	bandA     = 0.65
	sheenA    = 0.5
	dropletR  = 0.085
	droplets  = 3 // per side of a splash
)

// paintDrop draws one drop as a streak from its tail, up the wind's slant,
// to its head, which is brightest. A streak crossing the left or right edge
// is drawn again on the other side, as the drop wraps.
func paintDrop(c *pixels.Canvas, d rainsim.Drop, wind, width, cw, ch float64) {
	near := clamp01((d.Speed - rainsim.MinSpeed) / (rainsim.MaxSpeed - rainsim.MinSpeed))
	a := farA + (nearA-farA)*near
	r := max(streakR*cw*(0.8+0.4*near), 0.35)
	l := d.Speed * blur // rows
	hx, hy := d.FX*cw, d.Y*ch
	dx, dy := -wind*l*cw, -l*ch
	for _, off := range [...]float64{0, -width, width} {
		x := hx + off
		if off != 0 && (x+dx < -r-1 || x+dx > width+r+1) && (x < -r-1 || x > width+r+1) {
			continue // this copy is off the canvas
		}
		// Nested segments ending at the head, so it builds up brighter
		// toward the head without beads at the joins.
		c.Line(x+dx, hy+dy, x, hy, r, tailCol, a*0.45)
		c.Line(x+dx*0.6, hy+dy*0.6, x, hy, r, tailCol, a*0.4)
		c.Line(x+dx*0.25, hy+dy*0.25, x, hy, r, headCol, a*0.6)
		c.Disc(x, hy, max(headR*cw, 0.4), headCol, a*0.6)
	}
}

// paintSplash draws a splash: a few droplets each side thrown up in arcs
// that widen and fall back as it ages, over a flat ripple, all fading.
// Each droplet's reach and height come from a hash of the splash's column,
// which it keeps all its life, so nothing flickers.
func paintSplash(c *pixels.Canvas, sp rainsim.Splash, surface, cw, ch float64) {
	p := clamp01(float64(sp.Age) / float64(rainsim.SplashLife))
	fade := 1 - p
	x := sp.X * cw
	rx := (0.3 + 1.1*p) * cw
	c.Ellipse(x, surface, rx, max(rx*0.12, 0.6), 0, rippleCol, 0.45*fade)
	hash := math.Float64bits(sp.X) * 0x9e3779b97f4a7c15
	r := max(dropletR*cw, 0.4)
	for side := -1.0; side <= 1; side += 2 {
		for i := range droplets {
			hash ^= hash >> 29
			hash *= 0xbf58476d1ce4e5b9
			k := float64(hash>>40) / (1 << 24) // 0..1
			reach := (0.4 + 1.2*(float64(i)+k)/droplets) * p
			lift := (0.55 - 0.15*float64(i) + 0.15*k) * math.Sin(math.Pi*p)
			c.Disc(x+side*reach*cw, surface-lift*ch, r, splashCol, 0.8*fade)
		}
	}
}

// paintGround draws the wet ground band: it fades in over feather rows
// down to the surface, which carries a faint sheen, and fills the rest of
// the ground row below.
func paintGround(c *pixels.Canvas, width, surface, bottom, ch float64) {
	top := surface - feather*ch
	for y := math.Floor(top); y < bottom; y++ {
		a := bandA
		if y < surface {
			t := (y + 0.5 - top) / (surface - top)
			a *= t * t
		}
		c.Polygon([][2]float64{{0, y}, {width, y}, {width, y + 1}, {0, y + 1}}, groundCol, a)
	}
	c.Line(0, surface, width, surface, 0.3, sheenCol, sheenA)
}

func clamp01(v float64) float64 { return min(max(v, 0), 1) }
