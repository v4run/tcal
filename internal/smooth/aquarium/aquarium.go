// Package aquarium is the smooth fish tank: braille-dot fish glide left and
// right with a gentle bob, turning now and then; bubbles rise at sub-cell
// speed and pop at the surface; seaweed sways along the floor.
package aquarium

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/dots"
	"github.com/v4run/tcal/internal/scene"
	aquariumsim "github.com/v4run/tcal/internal/sim/aquarium"
)

const step = aquariumsim.Step

var (
	// fishCols are muted goldfish hues.
	fishCols = []scene.RGB{
		{R: 210, G: 165, B: 80},
		{R: 205, G: 120, B: 95},
		{R: 180, G: 120, B: 160},
	}
	bubbleCol = scene.RGB{R: 150, G: 195, B: 215}
	weedCol   = scene.RGB{R: 80, G: 145, B: 95}
)

var (
	_ scene.Scene       = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
)

// shape is a right-facing fish sprite.
type shape struct {
	w, h int
	dots [][2]int
}

func parse(rows ...string) shape {
	s := shape{h: len(rows)}
	for y, row := range rows {
		s.w = max(s.w, len(row))
		for x, ch := range row {
			if ch == '#' {
				s.dots = append(s.dots, [2]int{x, y})
			}
		}
	}
	return s
}

// shapes echo classic's ><>, ><))> and ><(((('>: a forked tail on the left,
// an eye gap near the nose on the right. Small fish are twice as common.
// The sim keeps each shape's size, which its stepping needs; a test pins
// them to these.
var shapes = []shape{
	parse(
		"#...####.",
		".#.####.#",
		".#.######",
		"#...####.",
	),
	parse(
		"#...####.",
		".#.####.#",
		".#.######",
		"#...####.",
	),
	parse(
		"#.....####...",
		".#..######.#.",
		"..###########",
		".#..########.",
		"#.....####...",
	),
	parse(
		"#.......#####....",
		"##....#########..",
		".##..########.##.",
		"..###############",
		".##..###########.",
		"##....#########..",
		"#.......#####....",
	),
}

// Scene is the tank.
type Scene struct {
	sim    *aquariumsim.Sim
	own    bool // whether the scene steps and resizes its sim
	canvas dots.Canvas
}

// New returns a w×h scene that draws randomness from rng.
func New(w, h int, rng *rand.Rand) *Scene {
	s := &Scene{sim: aquariumsim.New(w, h, rng), own: true}
	s.canvas.Reset(s.sim.Size())
	s.render()
	return s
}

// NewFrom returns a scene that draws sim. It does not step or resize sim:
// whoever owns sim does, and calls Render after.
func NewFrom(sim *aquariumsim.Sim) *Scene {
	s := &Scene{sim: sim}
	s.Render()
	return s
}

// Sim is the simulation the scene draws.
func (s *Scene) Sim() *aquariumsim.Sim { return s.sim }

// Own makes a scene from NewFrom the owner of its sim: from then on its
// Step and Resize drive the sim too, as a scene from New does. Whoever owned
// the sim before must stop driving it.
func (s *Scene) Own() {
	s.own = true
	s.Render()
}

// Interval is the delay between Ticks.
func (s *Scene) Interval() time.Duration { return step }

// Tick advances one interval.
func (s *Scene) Tick() { s.Step(step) }

// Resize changes the screen size: fish that still fit keep swimming, the
// population follows the new area, stray bubbles go and seaweed is
// replanted. A scene from NewFrom leaves resizing to the sim's owner and
// only redraws.
func (s *Scene) Resize(w, h int) {
	if s.own {
		s.sim.Resize(w, h)
	}
	s.Render()
}

// Step moves fish and bubbles and sways the seaweed by dt. A scene from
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
	if w == 0 || h == 0 {
		return
	}
	t := s.sim.T()
	floor := h*4 - 1
	for _, wd := range s.sim.Weeds() {
		n := wd.H * 4
		for i := range n {
			frac := float64(i) / float64(n)
			x := float64(wd.X) + 0.5 + aquariumsim.SwayAmp*frac*math.Sin(2*math.Pi*t/aquariumsim.SwayPeriod+wd.Phase-float64(i)*0.15)
			y := float64(floor-i) / 4
			s.canvas.Dot(x, y, weedCol)
			if i%4 == 2 && i < n-1 { // leaves on alternate sides
				side := 0.5
				if (i/4)%2 == 1 {
					side = -0.5
				}
				s.canvas.Dot(x+side, y, weedCol)
			}
		}
	}
	for _, b := range s.sim.Bubbles() {
		s.drawBubble(b)
	}
	for _, f := range s.sim.Fish() {
		sh := shapes[f.Shape]
		y := f.Base + aquariumsim.BobAmp*math.Sin(2*math.Pi*t/f.Period+f.Phase)
		c := fishCols[f.Hue%len(fishCols)]
		for _, d := range sh.dots {
			dx := d[0]
			if f.Dir < 0 {
				dx = sh.w - 1 - dx
			}
			s.canvas.Dot(f.X+float64(dx)/2, y+float64(d[1])/4, c)
		}
	}
}

// drawBubble grows a bubble as it rises, a dot near the floor to a ring
// near the surface, and draws a burst once it pops.
func (s *Scene) drawBubble(b aquariumsim.Bubble) {
	c := s.canvas.Dot
	_, rows := s.sim.Size()
	h := float64(rows)
	switch {
	case b.Popped > 0:
		r := 0.5 + b.Popped/aquariumsim.PopLife
		c(b.X-r/2, b.Y, bubbleCol)
		c(b.X+r/2, b.Y, bubbleCol)
		c(b.X-r/4, b.Y+0.25, bubbleCol)
		c(b.X+r/4, b.Y+0.25, bubbleCol)
	case b.Y > h*2/3:
		c(b.X, b.Y, bubbleCol)
	case b.Y > h/3:
		c(b.X, b.Y, bubbleCol)
		c(b.X+0.5, b.Y, bubbleCol)
		c(b.X, b.Y+0.25, bubbleCol)
		c(b.X+0.5, b.Y+0.25, bubbleCol)
	default:
		c(b.X, b.Y-0.25, bubbleCol)
		c(b.X-0.5, b.Y, bubbleCol)
		c(b.X+0.5, b.Y, bubbleCol)
		c(b.X, b.Y+0.25, bubbleCol)
	}
}
