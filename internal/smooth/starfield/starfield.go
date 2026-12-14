// Package starfield is the smooth starfield scene: stars in three depth
// layers glide sideways with parallax at sub-cell resolution, and a shooting
// slow comet with a spreading tail crosses the sky now and then.
//
// The simulation lives in sim/starfield; this package draws it in braille dots.
package starfield

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/dots"
	"github.com/v4run/tcal/internal/scene"
	starfieldsim "github.com/v4run/tcal/internal/sim/starfield"
)

var (
	_ scene.Scene       = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
)

const step = starfieldsim.Step

// layerCol is the colour of each starfieldsim.Layers entry, far to near.
var layerCol = []scene.RGB{
	{R: 90, G: 90, B: 120},
	{R: 140, G: 140, B: 175},
	{R: 200, G: 200, B: 230},
}

var (
	coreCol     = scene.RGB{R: 235, G: 240, B: 250}
	ringCol     = scene.RGB{R: 205, G: 218, B: 242}
	tailNearCol = scene.RGB{R: 200, G: 215, B: 240}
)

// Scene is the starfield.
type Scene struct {
	sim    *starfieldsim.Sim
	own    bool // whether the scene steps and resizes its sim
	canvas dots.Canvas
}

// New returns a w×h scene that draws randomness from rng.
func New(w, h int, rng *rand.Rand) *Scene {
	s := &Scene{sim: starfieldsim.New(w, h, rng), own: true}
	s.canvas.Reset(s.sim.Size())
	s.render()
	return s
}

// NewFrom returns a scene that draws sim. It does not step or resize sim:
// whoever owns sim does, and calls Render after.
func NewFrom(sim *starfieldsim.Sim) *Scene {
	s := &Scene{sim: sim}
	s.Render()
	return s
}

// Sim is the simulation the scene draws.
func (s *Scene) Sim() *starfieldsim.Sim { return s.sim }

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

// Resize changes the screen size, keeping the star density constant. A scene
// from NewFrom leaves resizing to the sim's owner and only redraws.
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

func scale(c scene.RGB, k float64) scene.RGB {
	f := func(x uint8) uint8 { return uint8(float64(x)*k + 0.5) }
	return scene.RGB{R: f(c.R), G: f(c.G), B: f(c.B)}
}

func mix(a, b scene.RGB, t float64) scene.RGB {
	f := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t + 0.5) }
	return scene.RGB{R: f(a.R, b.R), G: f(a.G, b.G), B: f(a.B, b.B)}
}

func (s *Scene) render() {
	s.canvas.Clear()
	if w, h := s.sim.Size(); w == 0 || h == 0 {
		return
	}
	for _, st := range s.sim.Stars() {
		s.canvas.Dot(st.X, st.Y, layerCol[st.Layer])
	}
	c := s.sim.Comet()
	if c == nil {
		return
	}
	dir := 1.0
	if c.VX < 0 {
		dir = -1
	}
	slope := c.VY / max(dir*c.VX, 1e-9)
	flick := float64(c.Age) / float64(time.Second)
	// Tail first, head last. Dots are sampled one dot (half a column) apart
	// along the path; the tail widens and thins with distance.
	n := int(starfieldsim.TailCols * 2)
	for i := n; i >= 1; i-- {
		u := float64(i) / float64(n)
		k := int(1 + 4*u + 0.5)
		dens := 1 - 0.7*u + 0.06*math.Sin(flick*4+float64(i)*0.7)
		col := scale(mix(tailNearCol, layerCol[0], min(1, u*1.5)), 1-0.35*u)
		bx := c.X - dir*float64(i)*0.5
		by := c.Y - slope*float64(i)*0.5
		for jj := range k {
			if starfieldsim.Hash(c.Seed, i, jj) >= dens {
				continue
			}
			j := float64(jj) - float64(k-1)/2
			s.canvas.Dot(bx, by+j*0.25, col)
		}
	}
	for _, d := range [4][2]float64{{-0.5, 0}, {0.5, 0}, {0, -0.25}, {0, 0.25}} {
		s.canvas.Dot(c.X+d[0], c.Y+d[1], ringCol)
	}
	s.canvas.Dot(c.X, c.Y, coreCol)
}
