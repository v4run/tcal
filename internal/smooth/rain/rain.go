// Package rain is the smooth rain scene: two-dot streaks falling at
// sub-cell resolution, slanted by a gusting wind, splashing on a ground line.
//
// The simulation lives in sim/rain; this package draws it in braille dots.
package rain

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/dots"
	"github.com/v4run/tcal/internal/scene"
	rainsim "github.com/v4run/tcal/internal/sim/rain"
)

const step = rainsim.Step

var (
	_ scene.Scene       = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
)

var (
	dropCol   = scene.RGB{R: 110, G: 150, B: 230}
	splashCol = scene.RGB{R: 120, G: 200, B: 210}
	groundCol = scene.RGB{R: 55, G: 55, B: 60}
	noBox     = scene.Box{Y0: -1, Y1: -1}
)

// Scene is the rain animation.
type Scene struct {
	sim    *rainsim.Sim
	own    bool // whether the scene steps and resizes its sim
	canvas dots.Canvas
}

// New returns a w×h scene that draws randomness from rng.
func New(w, h int, rng *rand.Rand) *Scene {
	s := &Scene{sim: rainsim.New(w, h, rng), own: true}
	s.canvas.Reset(s.sim.Size())
	s.render()
	return s
}

// NewFrom returns a scene that draws sim. It does not step or resize sim:
// whoever owns sim does, and calls Render after.
func NewFrom(sim *rainsim.Sim) *Scene {
	s := &Scene{sim: sim}
	s.Render()
	return s
}

// Sim is the simulation the scene draws.
func (s *Scene) Sim() *rainsim.Sim { return s.sim }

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

// Resize changes the screen size, keeping the drop density constant. A scene
// from NewFrom leaves resizing to the sim's owner and only redraws.
func (s *Scene) Resize(w, h int) {
	if s.own {
		s.sim.Resize(w, h)
	}
	s.Render()
}

// Step advances the animation by dt. A scene from NewFrom leaves stepping to
// the sim's owner and only redraws, at the sim's current size.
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

func (s *Scene) render() {
	s.canvas.Clear()
	w, h := s.sim.Size()
	if h == 0 || w == 0 {
		return
	}
	g := s.sim.Ground()
	gy := float64(g)
	wind := s.sim.Wind()
	for _, d := range s.sim.Drops() {
		if d.Y < 0 {
			continue
		}
		for i := range 2 {
			y := d.Y - float64(i)*rainsim.StreakGap
			if y >= gy {
				continue
			}
			s.canvas.Dot(rainsim.Wrap(d.FX-wind*float64(i)*rainsim.StreakGap, float64(w)), y, dropCol)
		}
	}
	for _, sp := range s.sim.Splashes() {
		p := float64(sp.Age) / float64(rainsim.SplashLife)
		spread := 0.4 + 1.6*p
		y := gy - rainsim.StreakGap - 0.5*math.Sin(math.Pi*p)
		s.canvas.Dot(sp.X-spread, y, splashCol)
		s.canvas.Dot(sp.X+spread, y, splashCol)
	}
	for x := range w {
		s.canvas.Text(x, g, "─", groundCol)
	}
}
