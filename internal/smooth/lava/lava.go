// Package lava is the smooth lava-lamp scene: metaballs drift slowly around
// the screen, bouncing off its edges, and merge and split as they pass each
// other. The field is sampled per braille dot and graded by heat.
//
// The simulation lives in sim/lava; this package draws it in braille dots.
package lava

import (
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/dots"
	"github.com/v4run/tcal/internal/scene"
	lavasim "github.com/v4run/tcal/internal/sim/lava"
)

var (
	_ scene.Scene       = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
)

const (
	step = lavasim.Step
	// rimLevel is the field threshold for the blob edge. heatLevel is the
	// field at which the colour is fully hot.
	rimLevel, heatLevel = lavasim.Threshold, 3.2
)

var (
	coolCol = scene.RGB{R: 150, G: 40, B: 20}
	hotCol  = scene.RGB{R: 230, G: 140, B: 40}
)

// Scene is a lava lamp filling the whole screen.
type Scene struct {
	sim    *lavasim.Sim
	own    bool      // whether the scene steps and resizes its sim
	field  []float32 // summed field per dot, row-major, 2w x 4h
	canvas dots.Canvas
}

// New returns a w×h lava lamp that draws randomness from rng.
func New(w, h int, rng *rand.Rand) *Scene {
	s := &Scene{sim: lavasim.New(w, h, rng), own: true}
	s.Render()
	return s
}

// NewFrom returns a scene that draws sim. It does not step or resize sim:
// whoever owns sim does, and calls Render after.
func NewFrom(sim *lavasim.Sim) *Scene {
	s := &Scene{sim: sim}
	s.Render()
	return s
}

// Sim is the simulation the scene draws.
func (s *Scene) Sim() *lavasim.Sim { return s.sim }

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

// Resize scatters a fresh set of blobs over a w×h screen. A scene from
// NewFrom leaves resizing to the sim's owner and only redraws.
func (s *Scene) Resize(w, h int) {
	if s.own {
		s.sim.Resize(w, h)
	}
	s.Render()
}

// Step moves every blob by dt, bouncing off the screen edges. A scene from
// NewFrom leaves stepping to the sim's owner and only redraws.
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
	if cw, ch := s.canvas.Size(); cw != w || ch != h || len(s.field) != w*2*h*4 {
		s.canvas.Reset(w, h)
		s.field = make([]float32, w*2*h*4)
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

// heat is the colour for field strength f: cool at the rim, hot in the core.
func heat(f float32) scene.RGB {
	t := (float64(f) - rimLevel) / (heatLevel - rimLevel)
	return mix(coolCol, hotCol, min(max(t, 0), 1))
}

// accumulate adds every blob's Σ r²/d² to the dot field, sampling only the
// dots inside each blob's bounding box.
func (s *Scene) accumulate() {
	clear(s.field)
	w, h := s.sim.Size()
	for _, b := range s.sim.Blobs() {
		lavasim.AddField(s.field, w*2, h*4, b)
	}
}

func (s *Scene) render() {
	s.canvas.Clear()
	w, h := s.sim.Size()
	if w == 0 || h == 0 {
		return
	}
	s.accumulate()
	dw := w * 2
	for cy := range h {
		for cx := range w {
			var on [8]bool
			peak, any := float32(0), false
			for r := range 4 {
				row := s.field[(cy*4+r)*dw+cx*2:]
				for c := range 2 {
					if f := row[c]; f >= rimLevel {
						on[r*2+c], any = true, true
						peak = max(peak, f)
					}
				}
			}
			if !any {
				continue
			}
			col := heat(peak)
			for i, d := range on {
				if d {
					s.canvas.Dot(float64(cx)+float64(i%2)/2, float64(cy)+float64(i/2)/4, col)
				}
			}
		}
	}
}
