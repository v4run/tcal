// Package container is the smooth side-scroller: a ribbed shipping
// container, drawn in braille dots, slides along the bottom of the screen
// and hops over bushes on a parabola.
package container

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/dots"
	"github.com/v4run/tcal/internal/scene"
	containersim "github.com/v4run/tcal/internal/sim/container"
)

// Height is the number of rows the strip occupies at the bottom of the
// screen, the same as classic: the ground plus the container at peak jump.
const Height = containersim.Height

// MinWidth is the narrowest screen the scene will draw on.
const MinWidth = containersim.MinWidth

const (
	step     = containersim.Step
	dotSpeed = containersim.DotSpeed
)

// Strip geometry in dots, from the sim.
const (
	spriteX   = containersim.SpriteX
	spriteW   = containersim.SpriteW
	spriteH   = containersim.SpriteH
	groundRow = containersim.GroundRow
	restTop   = containersim.RestTop
	jumpH     = containersim.JumpH
	jumpDur   = containersim.JumpDur
)

// bushShapes are drawn bottom-aligned on the ground; '#' is a dot.
var bushShapes = [][]string{
	{
		".####.",
		"######",
		"######",
	},
	{
		"..##....",
		".######.",
		"########",
		"########",
	},
	{
		"..##..##..",
		".########.",
		"##########",
		"##########",
		"##########",
	},
	{
		"...##...",
		"..####..",
		".######.",
		"########",
		"########",
	},
}

var (
	containerCol = scene.RGB{R: 175, G: 80, B: 65}
	bushCol      = scene.RGB{R: 95, G: 140, B: 85}
	groundCol    = scene.RGB{R: 140, G: 130, B: 110}
)

var (
	_ scene.Scene       = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
)

// Scene is the scrolling world.
type Scene struct {
	sim    *containersim.Sim
	own    bool        // whether the scene steps and resizes its sim
	canvas dots.Canvas // the strip, Height rows
}

// New returns a w×h scene that draws randomness from rng.
func New(w, h int, rng *rand.Rand) *Scene {
	s := &Scene{sim: containersim.New(w, h, rng), own: true}
	s.Render()
	return s
}

// NewFrom returns a scene that draws sim. It does not step or resize sim:
// whoever owns sim does, and calls Render after.
func NewFrom(sim *containersim.Sim) *Scene {
	s := &Scene{sim: sim}
	s.Render()
	return s
}

// Sim is the simulation the scene draws.
func (s *Scene) Sim() *containersim.Sim { return s.sim }

// Own makes a scene from NewFrom the owner of its sim: from then on its
// Step and Resize drive the sim too, as a scene from New does. Whoever
// owned the sim before must stop driving it.
func (s *Scene) Own() {
	s.own = true
	s.Render()
}

// Interval is the delay between Ticks.
func (s *Scene) Interval() time.Duration { return step }

// Tick advances one interval.
func (s *Scene) Tick() { s.Step(step) }

// Resize changes the screen size without resetting the world. A scene
// from NewFrom leaves resizing to the sim's owner and only redraws.
func (s *Scene) Resize(w, h int) {
	if s.own {
		s.sim.Resize(w, h)
	}
	s.Render()
}

// Step scrolls the world by dt and flies or lands the container. A scene
// from NewFrom leaves stepping to the sim's owner and only redraws.
func (s *Scene) Step(dt time.Duration) {
	if s.own {
		s.sim.Step(dt)
	}
	s.Render()
}

// Glyph returns the rune at screen (x, y), or 0 for empty. The scene hides
// whole when its strip would touch the calendar box b.
func (s *Scene) Glyph(x, y int, b scene.Box) rune {
	w, h := s.sim.Size()
	if w < MinWidth || b.Y1 >= h-Height {
		return 0
	}
	return s.canvas.Glyph(x, y-(h-Height))
}

// RGB returns the colour of the glyph at (x, y).
func (s *Scene) RGB(x, y int, _ scene.Box) scene.RGB {
	_, h := s.sim.Size()
	return s.canvas.RGB(x, y-(h-Height))
}

// dot plots strip dot (dx, dy).
func (s *Scene) dot(dx, dy int, col scene.RGB) {
	s.canvas.Dot(float64(dx)/2, float64(dy)/4, col)
}

// bushLeft is the screen dot column of a bush's left edge.
func (s *Scene) bushLeft(b containersim.Bush) int {
	return int(math.Floor(float64(b.X) - s.sim.Offset()))
}

// Render redraws the strip from the sim as it is now.
func (s *Scene) Render() {
	w, _ := s.sim.Size()
	if cw, ch := s.canvas.Size(); cw != w || ch != Height {
		s.canvas.Reset(w, Height)
	}
	s.canvas.Clear()
	if w == 0 {
		return
	}
	// Ground: a line with pebbles fixed to the world.
	gy := float64(groundRow) / 4
	for dx := range w * 2 {
		s.canvas.Dot(float64(dx)/2, gy, groundCol)
	}
	offset := s.sim.Offset()
	first := int(math.Floor(offset))
	for wx := first; wx <= first+w*2; wx++ {
		if h := hash(wx); h%11 == 0 {
			s.canvas.Dot((float64(wx)-offset)/2, float64(groundRow+1+int(h>>8)%2)/4, groundCol)
		}
	}

	// Bushes and the container are placed on whole dots, the same ones
	// the collision tests check.
	for _, b := range s.sim.Bushes() {
		sh := bushShapes[b.Shape]
		left := s.bushLeft(b)
		for dy, row := range sh {
			for dx, ch := range row {
				if ch == '#' {
					s.dot(left+dx, groundRow-len(sh)+dy, bushCol)
				}
			}
		}
	}

	// The container: solid outline with a rib on every other dot column.
	top := s.sim.Top()
	for dy := range spriteH {
		for dx := range spriteW {
			if dy == 0 || dy == spriteH-1 || dx%2 == 0 {
				s.dot(spriteX+dx, top+dy, containerCol)
			}
		}
	}
}

// hash scrambles a world column into a pseudo-random value.
func hash(a int) uint32 {
	k := uint32(a) * 0x9E3779B1
	k ^= k >> 15
	k *= 0x2C1B3C6D
	k ^= k >> 12
	return k
}
