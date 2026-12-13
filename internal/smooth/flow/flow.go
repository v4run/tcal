// Package flow is the smooth flow-field scene: particles glide along a
// smoothly varying, slowly changing vector field, each leaving a short
// trail that fades toward dim.
//
// The simulation lives in sim/flow; this package draws it in braille dots.
package flow

import (
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/dots"
	"github.com/v4run/tcal/internal/scene"
	flowsim "github.com/v4run/tcal/internal/sim/flow"
)

var (
	_ scene.Scene       = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
)

const step = flowsim.Step

var (
	particleCols = [flowsim.Hues]scene.RGB{{R: 80, G: 190, B: 220}, {R: 80, G: 110, B: 230}}
	dimCol       = scene.RGB{R: 40, G: 45, B: 70}
	// trailFade is how far toward dimCol each trail dot has faded.
	trailFade = [flowsim.TrailLen]float64{0.35, 0.6, 0.8}
)

// Scene is a flow field filling the whole screen.
type Scene struct {
	sim    *flowsim.Sim
	own    bool // whether the scene steps and resizes its sim
	canvas dots.Canvas
}

// New returns a w×h flow field that draws randomness from rng.
func New(w, h int, rng *rand.Rand) *Scene {
	s := &Scene{sim: flowsim.New(w, h, rng), own: true}
	s.canvas.Reset(s.sim.Size())
	s.render()
	return s
}

// NewFrom returns a scene that draws sim. It does not step or resize sim:
// whoever owns sim does, and calls Render after.
func NewFrom(sim *flowsim.Sim) *Scene {
	s := &Scene{sim: sim}
	s.Render()
	return s
}

// Sim is the simulation the scene draws.
func (s *Scene) Sim() *flowsim.Sim { return s.sim }

// Own makes a scene from NewFrom the owner of its sim: from then on its
// Step and Resize step and resize the sim too, as a scene from New does.
// Whoever owned the sim before must stop driving it.
func (s *Scene) Own() {
	s.own = true
	s.Render()
}

// Interval is the delay between Ticks.
func (s *Scene) Interval() time.Duration { return step }

// Tick advances one interval.
func (s *Scene) Tick() { s.Step(step) }

// Resize respawns the particles for a w×h screen. A scene from NewFrom
// leaves resizing to the sim's owner and only redraws.
func (s *Scene) Resize(w, h int) {
	if s.own {
		s.sim.Resize(w, h)
	}
	s.Render()
}

// Step advances the animation by dt. A scene from NewFrom leaves stepping to
// the sim's owner and only redraws.
func (s *Scene) Step(dt time.Duration) {
	if s.own {
		s.sim.Step(dt)
	}
	s.Render()
}

// Render redraws the canvas from the sim as it is now, first resizing the
// canvas if the sim's size has changed.
func (s *Scene) Render() {
	w, h := s.sim.Size()
	if cw, ch := s.canvas.Size(); cw != w || ch != h {
		s.canvas.Reset(w, h)
	}
	s.render()
}

// Glyph returns the rune at screen (x, y), or 0 for empty.
func (s *Scene) Glyph(x, y int, _ scene.Box) rune { return s.canvas.Glyph(x, y) }

// RGB returns the colour of the glyph at (x, y).
func (s *Scene) RGB(x, y int, _ scene.Box) scene.RGB { return s.canvas.RGB(x, y) }

func mix(a, b scene.RGB, t float64) scene.RGB {
	f := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t + 0.5) }
	return scene.RGB{R: f(a.R, b.R), G: f(a.G, b.G), B: f(a.B, b.B)}
}

func (s *Scene) render() {
	s.canvas.Clear()
	for _, p := range s.sim.Particles() {
		col := particleCols[p.Hue%len(particleCols)]
		// Oldest first so the head wins a shared cell.
		for i := p.N - 1; i >= 0; i-- {
			s.canvas.Dot(p.Trail[i][0], p.Trail[i][1], mix(col, dimCol, trailFade[i]))
		}
		s.canvas.Dot(p.X, p.Y, col)
	}
}
