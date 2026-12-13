// Package hourglass is the smooth hourglass scene: sand piles up in braille
// dot rows along the bottom of the screen over the current hour, a thin
// stream of grains falls onto it, and it empties on the hour. The pile's
// volume is the elapsed fraction of the hour, so it is right from the first
// frame.
//
// The simulation lives in sim/hourglass; this package draws it in braille dots.
package hourglass

import (
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/dots"
	"github.com/v4run/tcal/internal/scene"
	hourglasssim "github.com/v4run/tcal/internal/sim/hourglass"
)

var (
	_ scene.Scene       = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
	_ scene.Clocked     = (*Scene)(nil)
)

const step = hourglasssim.Step

var (
	sandCol  = scene.RGB{R: 205, G: 170, B: 80}
	grainCol = scene.RGB{R: 230, G: 200, B: 110}
)

// Scene is the sand over a w×h screen.
type Scene struct {
	sim    *hourglasssim.Sim
	own    bool // whether the scene steps, resizes and sets the time of its sim
	canvas dots.Canvas
}

// New returns a w×h scene that draws randomness from rng. Nothing is drawn
// until the first SetTime.
func New(w, h int, rng *rand.Rand) *Scene {
	s := &Scene{sim: hourglasssim.New(w, h, rng), own: true}
	s.canvas.Reset(s.sim.Size())
	s.render()
	return s
}

// NewFrom returns a scene that draws sim. It does not step, resize or set
// the time of sim: whoever owns sim does, and calls Render after.
func NewFrom(sim *hourglasssim.Sim) *Scene {
	s := &Scene{sim: sim}
	s.Render()
	return s
}

// Sim is the simulation the scene draws.
func (s *Scene) Sim() *hourglasssim.Sim { return s.sim }

// Own makes a scene from NewFrom the owner of its sim: from then on its
// Step, Resize and SetTime drive the sim too, as a scene from New does.
// Whoever owned the sim before must stop driving it.
func (s *Scene) Own() {
	s.own = true
	s.Render()
}

// Interval is the delay between Ticks.
func (s *Scene) Interval() time.Duration { return step }

// Tick advances one interval.
func (s *Scene) Tick() { s.Step(step) }

// Resize changes the screen size and restarts the falling grains. A scene
// from NewFrom leaves resizing to the sim's owner and only redraws.
func (s *Scene) Resize(w, h int) {
	if s.own {
		s.sim.Resize(w, h)
	}
	s.Render()
}

// SetTime sizes the pile for the minute and second of now. shown is ignored.
func (s *Scene) SetTime(now, shown time.Time) {
	if s.own {
		s.sim.SetTime(now, shown)
	}
	s.Render()
}

// Step drops the grains by dt. A scene from NewFrom leaves stepping to the
// sim's owner and only redraws.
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

// HourFraction is the elapsed fraction of t's hour, in [0, 1).
func HourFraction(t time.Time) float64 { return hourglasssim.HourFraction(t) }

func (s *Scene) render() {
	s.canvas.Clear()
	w, h := s.sim.Size()
	if !s.sim.HasTime() || w == 0 || h == 0 {
		return
	}
	for dx, ht := range s.sim.Heights() {
		for r := range ht {
			s.canvas.Dot(float64(dx)/2, float64(h*4-1-r)/4, sandCol)
		}
	}
	for _, g := range s.sim.Grains() {
		if g.Y >= 0 && int(g.Y*4) < s.sim.Surface(g.X) && g.X < w*2 {
			s.canvas.Dot(float64(g.X)/2, g.Y, grainCol)
		}
	}
}
