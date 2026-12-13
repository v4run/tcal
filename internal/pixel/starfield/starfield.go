// Package starfield is the pixel starfield background: the starfield
// simulation (internal/sim/starfield) drawn as soft light into a
// pixels.Canvas. Stars are soft points sized and dimmed by their depth
// layer, the nearest with a slight glow; the comet is a bright glowing head
// trailing a tail that widens and fades, sprinkled with the same dust smooth
// draws.
//
// The braille renderer of the same simulation is internal/smooth/starfield;
// it takes over, continuing the same stars, when pixels cannot be shown.
package starfield

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/pixel/art"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	starfieldsim "github.com/v4run/tcal/internal/sim/starfield"
	smoothstarfield "github.com/v4run/tcal/internal/smooth/starfield"
)

var (
	_ pixels.Scene      = (*Scene)(nil)
	_ pixels.Fallbacker = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
)

// Scene is the starfield painted in pixels. It owns its simulation and
// steps it once per Step.
type Scene struct {
	sim *starfieldsim.Sim
}

// New returns a w×h scene that draws randomness from rng, exactly as
// smooth starfield's New would.
func New(w, h int, rng *rand.Rand) *Scene {
	return &Scene{sim: starfieldsim.New(w, h, rng)}
}

// Sim returns the simulation the scene paints.
func (s *Scene) Sim() *starfieldsim.Sim { return s.sim }

// Interval is the delay between Ticks.
func (s *Scene) Interval() time.Duration { return starfieldsim.Step }

// Tick advances one interval.
func (s *Scene) Tick() { s.Step(starfieldsim.Step) }

// Step advances the simulation by dt.
func (s *Scene) Step(dt time.Duration) { s.sim.Step(dt) }

// Resize changes the screen size, keeping the star density constant.
func (s *Scene) Resize(w, h int) { s.sim.Resize(w, h) }

// Painting reports that the scene always paints pixels.
func (s *Scene) Painting() bool { return true }

// Smooth returns a braille renderer that owns the simulation from here on,
// so the same stars keep gliding. This scene must not be stepped again.
func (s *Scene) Smooth() scene.Scene {
	sm := smoothstarfield.NewFrom(s.sim)
	sm.Own()
	return sm
}

// Glyph returns 0: the scene paints instead.
func (s *Scene) Glyph(int, int, scene.Box) rune { return 0 }

// RGB returns zero: the scene paints instead.
func (s *Scene) RGB(int, int, scene.Box) scene.RGB { return scene.RGB{} }

// Paint draws the frame onto c. It only draws: the caller clears c first.
// The starfield ignores the calendar box; the pipeline's mask keeps it
// clear.
func (s *Scene) Paint(c *pixels.Canvas, _ scene.Box) {
	w, h := s.sim.Size()
	if w == 0 || h == 0 {
		return
	}
	cw, ch := c.Cell()
	for i, st := range s.sim.Stars() {
		paintStar(c, i, st, cw, ch)
	}
	if cm := s.sim.Comet(); cm != nil {
		paintComet(c, cm, cw, ch)
	}
}

// Colours, after smooth starfield's: stars bluer and dimmer the farther
// they are, a near-white comet head with a pale blue halo, and a tail that
// cools toward the far stars' colour as it thins.
var (
	layerCol = []scene.RGB{
		{R: 150, G: 155, B: 195},
		{R: 190, G: 195, B: 225},
		{R: 230, G: 232, B: 250},
	}
	warmTint   = scene.RGB{R: 255, G: 228, B: 196}
	coolTint   = scene.RGB{R: 196, G: 214, B: 255}
	coreCol    = scene.RGB{R: 250, G: 252, B: 255}
	haloCol    = scene.RGB{R: 205, G: 218, B: 242}
	tailCol    = scene.RGB{R: 200, G: 215, B: 240}
	tailFarCol = scene.RGB{R: 90, G: 90, B: 120}
)

// Star looks per layer, far to near. Radii are in cell widths, so stars
// keep their size at any pixels per cell.
var layerLook = []struct {
	r, a  float64 // core radius and opacity
	glow  float64 // halo radius; 0 for none
	glowA float64
}{
	{r: 0.06, a: 0.6},
	{r: 0.085, a: 0.8},
	{r: 0.11, a: 1, glow: 0.5, glowA: 0.4},
}

// paintStar draws star i as a soft point. Its size, brightness and tint
// vary a little, from a hash of its index, so nothing flickers.
func paintStar(c *pixels.Canvas, i int, st starfieldsim.Star, cw, ch float64) {
	lk := layerLook[st.Layer]
	k := starfieldsim.Hash(0x5eed, i, 0)
	tint := starfieldsim.Hash(0x5eed, i, 1)
	col := layerCol[st.Layer]
	switch {
	case tint < 0.15:
		col = art.Lerp(col, warmTint, 0.35)
	case tint > 0.85:
		col = art.Lerp(col, coolTint, 0.35)
	}
	x, y := st.X*cw, st.Y*ch
	r := max(lk.r*cw*(0.8+0.4*k), 0.25)
	if lk.glow > 0 {
		g := lk.glow * cw * (0.85 + 0.3*k)
		c.Glow(x, y, g, g, col, lk.glowA)
	}
	c.Disc(x, y, r, col, lk.a*(0.85+0.15*k))
}

// Comet shapes, in cell widths (radii) and rows (spread).
const (
	headCore   = 0.16
	headHalo   = 1.4 // the head's glow radius
	headHaloA  = 0.8
	headInner  = 0.4
	tailSpread = 0.55 // the tail's half-height at its end, in rows
	tailGlowA  = 0.3
	dustR      = 0.05
	dustSalt   = 0xd057
)

// paintComet draws the comet: a widening, fading glow along its tail, a
// thin bright streak near the head, the tail's dust (the same dots smooth
// draws, as soft specks), and the glowing head on top.
func paintComet(c *pixels.Canvas, cm *starfieldsim.Comet, cw, ch float64) {
	dir := 1.0
	if cm.VX < 0 {
		dir = -1
	}
	slope := cm.VY / max(dir*cm.VX, 1e-9)
	at := func(i float64) (x, y float64) { // i half-columns behind the head
		return (cm.X - dir*i*0.5) * cw, (cm.Y - slope*i*0.5) * ch
	}
	n := int(starfieldsim.TailCols * 2)
	hx, hy := cm.X*cw, cm.Y*ch

	// The tail's body: soft glows every half column, wider and fainter
	// with distance, cooling toward the far stars' colour.
	for i := n; i >= 1; i-- {
		u := float64(i) / float64(n)
		x, y := at(float64(i))
		col := art.Lerp(tailCol, tailFarCol, min(1, u*1.5))
		ry := (0.12 + tailSpread*u) * ch
		rx := max(0.75*cw, ry*0.8)
		c.Glow(x, y, rx, ry, col, tailGlowA*(1-u))
	}
	// A bright streak tapering into the head, nested so it builds toward
	// the head without beads at the joins.
	for _, sg := range [...]struct{ len, r, a float64 }{
		{0.6, 0.05, 0.25}, {0.3, 0.07, 0.3}, {0.12, 0.1, 0.4},
	} {
		x, y := at(sg.len * float64(n))
		c.Line(x, y, hx, hy, max(sg.r*cw, 0.3), tailCol, sg.a)
	}
	// Dust: smooth's tail dots, chosen by the same hash and density, so the
	// two renderers sparkle alike.
	flick := float64(cm.Age) / float64(time.Second)
	for i := n; i >= 1; i-- {
		u := float64(i) / float64(n)
		k := int(1 + 4*u + 0.5)
		dens := 1 - 0.7*u + 0.06*math.Sin(flick*4+float64(i)*0.7)
		col := art.Lerp(tailCol, tailFarCol, min(1, u*1.5))
		bx, by := at(float64(i))
		for jj := range k {
			if starfieldsim.Hash(cm.Seed, i, jj) >= dens {
				continue
			}
			// Jittered off smooth's grid by a hash of the same ids, so
			// the specks scatter without flickering.
			j := float64(jj) - float64(k-1)/2
			jx := (starfieldsim.Hash(cm.Seed^dustSalt, i, jj) - 0.5) * 0.5 * cw
			jy := (starfieldsim.Hash(cm.Seed^dustSalt, i, jj+8) - 0.5) * 0.2 * ch
			c.Disc(bx+jx, by+j*0.25*ch+jy, max(dustR*cw, 0.25), col, 0.5*(1-0.6*u))
		}
	}
	// The head: a wide halo, a tighter inner glow and a white core.
	hr := headHalo * cw
	c.Glow(hx, hy, hr, hr, haloCol, headHaloA)
	ir := headInner * cw
	c.Glow(hx, hy, ir, ir, coreCol, 0.9)
	c.Disc(hx, hy, max(headCore*cw, 0.5), coreCol, 1)
}
