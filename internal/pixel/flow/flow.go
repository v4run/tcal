// Package flow is the pixel flow-field background: the flow simulation
// (internal/sim/flow) drawn as soft light into a pixels.Canvas. Particles
// are soft glowing dots, each trailing a tapering anti-aliased line that
// fades along its length, in smooth flow's colours. There is no light.
//
// The braille renderer of the same simulation is internal/smooth/flow; it
// takes over, continuing the same particles, when pixels cannot be shown.
package flow

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/pixel/art"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	flowsim "github.com/v4run/tcal/internal/sim/flow"
	smoothflow "github.com/v4run/tcal/internal/smooth/flow"
)

var (
	_ pixels.Scene      = (*Scene)(nil)
	_ pixels.Fallbacker = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
)

// Scene is the flow field painted in pixels. It owns its simulation and
// steps it once per Step.
type Scene struct {
	sim  *flowsim.Sim
	path [][3]float64 // scratch: a trail's points in pixels, with fade
}

// New returns a w×h scene that draws randomness from rng, exactly as
// smooth flow's New would.
func New(w, h int, rng *rand.Rand) *Scene {
	return &Scene{sim: flowsim.New(w, h, rng)}
}

// Sim returns the simulation the scene paints.
func (s *Scene) Sim() *flowsim.Sim { return s.sim }

// Interval is the delay between Ticks.
func (s *Scene) Interval() time.Duration { return flowsim.Step }

// Tick advances one interval.
func (s *Scene) Tick() { s.Step(flowsim.Step) }

// Step advances the simulation by dt.
func (s *Scene) Step(dt time.Duration) { s.sim.Step(dt) }

// Resize respawns the particles for a w×h screen.
func (s *Scene) Resize(w, h int) { s.sim.Resize(w, h) }

// Painting reports that the scene always paints pixels.
func (s *Scene) Painting() bool { return true }

// Smooth returns a braille renderer that owns the simulation from here on,
// so the same particles keep gliding. This scene must not be stepped again.
func (s *Scene) Smooth() scene.Scene {
	sm := smoothflow.NewFrom(s.sim)
	sm.Own()
	return sm
}

// Glyph returns 0: the scene paints instead.
func (s *Scene) Glyph(int, int, scene.Box) rune { return 0 }

// RGB returns zero: the scene paints instead.
func (s *Scene) RGB(int, int, scene.Box) scene.RGB { return scene.RGB{} }

// Colours, mirroring smooth flow's (unexported there): one colour per hue,
// and the dim colour trail dots fade toward, by trailFade at each trail
// point, newest first.
var (
	particleCols = [flowsim.Hues]scene.RGB{{R: 80, G: 190, B: 220}, {R: 80, G: 110, B: 230}}
	dimCol       = scene.RGB{R: 40, G: 45, B: 70}
	trailFade    = [flowsim.TrailLen]float64{0.35, 0.6, 0.8}
)

// Shapes. Radii are in cell widths, so they keep their look at any pixels
// per cell.
const (
	headR    = 0.18 // the head's core
	headA    = 0.95
	glowR    = 0.6 // the head's soft halo
	glowA    = 0.45
	trailR0  = 0.14 // the trail's half-width at the head
	trailR1  = 0.03 // and at its oldest point
	trailA0  = 0.85 // the trail's opacity at the head
	trailA1  = 0.2  // and at its oldest point
	minR     = 0.35 // the thinnest stroke, in pixels
	stampGap = 0.4  // stamp spacing along a trail, in pixels
)

// Paint draws the frame onto c. It only draws: the caller clears c first.
// The flow field ignores the calendar box; the pipeline's mask keeps it
// clear.
func (s *Scene) Paint(c *pixels.Canvas, _ scene.Box) {
	w, h := s.sim.Size()
	if w == 0 || h == 0 {
		return
	}
	cw, ch := c.Cell()
	ps := s.sim.Particles()
	for i := range ps {
		s.paintTrail(c, &ps[i], cw, ch)
	}
	// Heads on top of every trail, as smooth's head dot wins a shared cell.
	for i := range ps {
		p := &ps[i]
		col := particleCols[p.Hue%len(particleCols)]
		x, y := p.X*cw, p.Y*ch
		g := glowR * cw
		c.Glow(x, y, g, g, col, glowA)
		c.Disc(x, y, max(headR*cw, 0.5), col, headA)
	}
}

// paintTrail draws p's trail as a line from the head back through its
// trail points, tapering and fading toward dimCol along its length. The
// line is laid down as round stamps much closer together than they are
// wide, so the overlaps build up evenly instead of beading at joins; each
// stamp's opacity is set so the build-up reaches the wanted opacity.
func (s *Scene) paintTrail(c *pixels.Canvas, p *flowsim.Particle, cw, ch float64) {
	if p.N == 0 {
		return
	}
	// The path in pixels, each point with its fade toward dimCol.
	s.path = append(s.path[:0], [3]float64{p.X * cw, p.Y * ch, 0})
	for i := range p.N {
		s.path = append(s.path, [3]float64{p.Trail[i][0] * cw, p.Trail[i][1] * ch, trailFade[i]})
	}
	total := 0.0
	for i := 1; i < len(s.path); i++ {
		total += math.Hypot(s.path[i][0]-s.path[i-1][0], s.path[i][1]-s.path[i-1][1])
	}
	if total <= 0 {
		return
	}
	col := particleCols[p.Hue%len(particleCols)]
	done := 0.0
	for i := 1; i < len(s.path); i++ {
		a, b := s.path[i-1], s.path[i]
		seg := math.Hypot(b[0]-a[0], b[1]-a[1])
		n := max(int(math.Ceil(seg/stampGap)), 1)
		// Stamp i's own end point too only on the last segment; otherwise
		// the next segment starts there.
		last := n
		if i == len(s.path)-1 {
			last = n + 1
		}
		for k := range last {
			f := float64(k) / float64(n)
			u := (done + f*seg) / total // 0 at the head, 1 at the oldest point
			r := max((trailR0+(trailR1-trailR0)*u)*cw, minR)
			target := trailA0 + (trailA1-trailA0)*u
			// About 2(r+0.5)/gap stamps cover a pixel on the centre line.
			layers := max(2*(r+0.5)/stampGap, 1)
			alpha := 1 - math.Pow(1-target, 1/layers)
			fade := a[2] + (b[2]-a[2])*f
			c.Disc(a[0]+(b[0]-a[0])*f, a[1]+(b[1]-a[1])*f, r, art.Lerp(col, dimCol, fade), alpha)
		}
		done += seg
	}
}
