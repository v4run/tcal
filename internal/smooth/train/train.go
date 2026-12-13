// Package train is the smooth railway scene: a rail line along the bottom
// of the screen that sits empty most of the time, with a freight train of
// braille-dot cars gliding through every few minutes, trailing smoke.
package train

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/dots"
	"github.com/v4run/tcal/internal/scene"
	trainsim "github.com/v4run/tcal/internal/sim/train"
)

// Height is the number of rows the strip occupies at the bottom of the
// screen, the same as classic: the rail, three rows of car and the smoke.
const Height = trainsim.Height

// MinWidth is the narrowest screen the scene will draw on.
const MinWidth = trainsim.MinWidth

const (
	step  = trainsim.Step
	speed = trainsim.Speed
)

// Strip dot rows (Height*4 = 20): smoke 0-3, car bodies 4-11, frame and
// wheels 12-15, rail 16-19.
const (
	bodyTop  = trainsim.BodyTop
	frameRow = 12
	railRow  = 16
	tieEvery = 8                // dots between rail ties (classic: 4 columns)
	coupler  = trainsim.Coupler // dots between cars
)

var (
	locoCol  = scene.RGB{R: 185, G: 155, B: 85}
	ironCol  = scene.RGB{R: 105, G: 105, B: 110}
	railCol  = scene.RGB{R: 130, G: 125, B: 115}
	bigCol   = scene.RGB{R: 175, G: 80, B: 65} // the container scene's container
	smokeNew = scene.RGB{R: 200, G: 200, B: 195}
	smokeOld = scene.RGB{R: 105, G: 105, B: 105}
	// boxCols are a flatcar's container paints, the harbour's.
	boxCols = [trainsim.Paints]scene.RGB{
		{R: 170, G: 85, B: 70},
		{R: 190, G: 150, B: 80},
		{R: 90, G: 125, B: 160},
		{R: 105, G: 145, B: 100},
		{R: 110, G: 150, B: 150},
		{R: 145, G: 105, B: 135},
	}
)

var (
	_ scene.Scene       = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
)

// part is a right-facing body sprite: rows bodyTop..frameRow-1, '#' a dot.
type part struct {
	body   []string
	col    scene.RGB // body colour, unless paint is set
	wheels []int     // dot columns of each wheel's left edge
}

// loco is the locomotive: cab at the rear, boiler and chimney ahead.
var loco = part{
	body: []string{
		".................####.....",
		"#########.........##......",
		"#.......#.........##......",
		"#.......##############....",
		"#.......#.............##..",
		"#.......#..............##.",
		"#.......#...............#.",
		"##########################",
	},
	col:    locoCol,
	wheels: []int{2, 9, 16, 21},
}

// cars are the rolling stock, indexed by the sim's car kinds (Box ..
// Big). A car of kind FlatSmall takes the container paint its Car carries.
var cars = [...]part{
	{ // boxcar with sliding doors
		body: []string{
			"################",
			"#..............#",
			"#...#......#...#",
			"#...#......#...#",
			"#...#......#...#",
			"#...#......#...#",
			"#..............#",
			"################",
		},
		col:    scene.RGB{R: 155, G: 85, B: 70},
		wheels: []int{2, 10},
	},
	{ // tanker with a dome
		body: []string{
			".......####.......",
			"..##############..",
			".#..............#.",
			"#................#",
			"#................#",
			".#..............#.",
			"..##############..",
			"..................",
		},
		col:    scene.RGB{R: 175, G: 175, B: 170},
		wheels: []int{2, 12},
	},
	{ // hopper
		body: []string{
			"################",
			"#..............#",
			"#..............#",
			".#............#.",
			"..#..........#..",
			"...#........#...",
			"....########....",
			"................",
		},
		col:    scene.RGB{R: 125, G: 110, B: 95},
		wheels: []int{1, 11},
	},
	{ // flatcar with a small container
		body: []string{
			"................",
			"................",
			"................",
			"................",
			".#############..",
			".#.#.#.#.#.#.#..",
			".#.#.#.#.#.#.#..",
			".#############..",
		},
		wheels: []int{2, 10},
	},
	{ // flatcar with the big container
		body: []string{
			"#############################",
			"#.#.#.#.#.#.#.#.#.#.#.#.#.#.#",
			"#.#.#.#.#.#.#.#.#.#.#.#.#.#.#",
			"#.#.#.#.#.#.#.#.#.#.#.#.#.#.#",
			"#.#.#.#.#.#.#.#.#.#.#.#.#.#.#",
			"#.#.#.#.#.#.#.#.#.#.#.#.#.#.#",
			"#.#.#.#.#.#.#.#.#.#.#.#.#.#.#",
			"#############################",
		},
		col:    bigCol,
		wheels: []int{3, 22},
	},
}

// wheel is a small ring under the frame.
var wheel = []string{".##.", "#..#", ".##."}

// pix is one dot of the train, offset from its left edge and the strip top.
type pix struct {
	dx, dy int
	col    scene.RGB
}

// Scene is the railway.
type Scene struct {
	sim      *trainsim.Sim
	own      bool            // whether the scene steps and resizes its sim
	art      []pix           // the passing train's art, built once per train
	artTrain *trainsim.Train // the train art was built for
	canvas   dots.Canvas     // the strip, Height rows
}

// New returns a w×h scene that draws randomness from rng. The first train
// arrives within a few seconds.
func New(w, h int, rng *rand.Rand) *Scene {
	s := &Scene{sim: trainsim.New(w, h, rng), own: true}
	s.Render()
	return s
}

// NewFrom returns a scene that draws sim. It does not step or resize sim:
// whoever owns sim does, and calls Render after.
func NewFrom(sim *trainsim.Sim) *Scene {
	s := &Scene{sim: sim}
	s.Render()
	return s
}

// Sim is the simulation the scene draws.
func (s *Scene) Sim() *trainsim.Sim { return s.sim }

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

// Resize changes the screen size. A train in progress keeps rolling. A scene
// from NewFrom leaves resizing to the sim's owner and only redraws.
func (s *Scene) Resize(w, h int) {
	if s.own {
		s.sim.Resize(w, h)
	}
	s.Render()
}

// Step advances the train and its smoke by dt, or counts down to the next.
// A scene from NewFrom leaves stepping to the sim's owner and only redraws.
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

// Passing reports whether a train is on the screen or entering it.
func (s *Scene) Passing() bool { return s.sim.Passing() }

// buildArt draws a train, right-facing and mirrored for Dir < 0, from the
// sim's cars.
func buildArt(t *trainsim.Train) []pix {
	var art []pix
	add := func(p part, x int, body scene.RGB) {
		for r, row := range p.body {
			for c, ch := range row {
				if ch == '#' {
					art = append(art, pix{x + c, bodyTop + r, body})
				}
			}
		}
		w := len(p.body[0])
		for c := 1; c < w-1; c++ {
			art = append(art, pix{x + c, frameRow, ironCol})
		}
		for _, wx := range p.wheels {
			for r, row := range wheel {
				for c, ch := range row {
					if ch == '#' {
						art = append(art, pix{x + wx + c, frameRow + 1 + r, ironCol})
					}
				}
			}
		}
	}
	for _, c := range t.Cars {
		if c.Kind == trainsim.Loco {
			add(loco, c.X, loco.col)
			continue
		}
		col := cars[c.Kind].col
		if c.Paint != trainsim.NoPaint {
			col = boxCols[c.Paint]
		}
		add(cars[c.Kind], c.X, col)
		x := c.X + c.Width()
		for d := range coupler + 2 {
			art = append(art, pix{x - 1 + d, frameRow + 1, ironCol})
		}
	}
	if t.Dir < 0 {
		for i := range art {
			art[i].dx = t.W - 1 - art[i].dx
		}
	}
	return art
}

// smokeColour fades a puff from near white to grey over its life (f 0..1).
func smokeColour(f float64) scene.RGB {
	f = min(max(f, 0), 1)
	l := func(a, b uint8) uint8 { return uint8(math.Round(float64(a) + (float64(b)-float64(a))*f)) }
	return scene.RGB{R: l(smokeNew.R, smokeOld.R), G: l(smokeNew.G, smokeOld.G), B: l(smokeNew.B, smokeOld.B)}
}

// Render redraws the strip from the sim as it is now: rail, train, then
// smoke.
func (s *Scene) Render() {
	w, _ := s.sim.Size()
	if cw, ch := s.canvas.Size(); cw != w || ch != Height {
		s.canvas.Reset(w, Height)
	}
	s.canvas.Clear()
	if w == 0 {
		return
	}
	for dx := range w * 2 {
		x := float64(dx) / 2
		s.canvas.Dot(x, float64(railRow)/4, railCol)
		if dx%tieEvery >= tieEvery-2 {
			s.canvas.Dot(x, float64(railRow+1)/4, railCol)
			s.canvas.Dot(x, float64(railRow+2)/4, railCol)
		}
	}
	if t := s.sim.Train(); t != nil {
		if t != s.artTrain {
			s.art, s.artTrain = buildArt(t), t
		}
		x := s.sim.X()
		for _, p := range s.art {
			s.canvas.Dot(x+float64(p.dx)/2, float64(p.dy)/4, p.col)
		}
	} else {
		s.art, s.artTrain = nil, nil
	}
	for _, p := range s.sim.Puffs() {
		f := p.Age / trainsim.PuffLife
		c := smokeColour(f)
		s.canvas.Dot(p.X, p.Y, c)
		if f < 0.45 { // a young puff is a little cluster
			s.canvas.Dot(p.X+0.5, p.Y, c)
			s.canvas.Dot(p.X, p.Y+0.25, c)
		}
	}
}
