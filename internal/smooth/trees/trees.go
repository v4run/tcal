// Package trees is the smooth trees scene: a large tree in each margin
// beside the calendar that follows the season of the month on screen.
// Blossoms drift off them in spring, a leaf now and then in summer, many in
// autumn, and snow slips off bare branches in winter. Fallen leaves rest on
// the ground for a while, then fade.
//
// The simulation lives in treesim; this package draws it in braille dots.
package trees

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/dots"
	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/palette"
	"github.com/v4run/tcal/internal/scene"
	"github.com/v4run/tcal/internal/treesim"
)

const step = 33 * time.Millisecond

var (
	_ scene.Scene       = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
	_ scene.Clocked     = (*Scene)(nil)
	_ scene.Colored     = (*Scene)(nil)
)

var (
	trunkCol = scene.RGB{R: 115, G: 85, B: 60}
	snowCol  = scene.RGB{R: 220, G: 225, B: 235}
	woodCol  = scene.RGB{R: 150, G: 108, B: 70}
	ironCol  = scene.RGB{R: 110, G: 110, B: 118}
	flakeCol = scene.RGB{R: 205, G: 210, B: 222}
)

// benchArt is the bench seen from the front; '#' is wood, '|' iron.
var benchArt = []string{
	"############################",
	"..|......................|..",
	"############################",
	"..|......................|..",
	"..|......................|..",
	"..|......................|..",
	"############################",
	"############################",
	".|........................|.",
	".|........................|.",
	".|........................|.",
	".|........................|.",
}

// Scene draws the pair of trees.
type Scene struct {
	sim *treesim.Sim
	own bool // whether the scene steps and times its sim
	// birdCells are the cells the bird is in while a frame is drawn;
	// nothing else draws there, so leaves never hide it.
	birdCells map[[2]int]bool
	solid     bool // drawing the bench or lamp, which the bird may share cells with
	canvas    dots.Canvas
}

// New returns a w×h scene that draws randomness from rng.
func New(w, h int, rng *rand.Rand) *Scene {
	s := &Scene{sim: treesim.New(w, h, rng), own: true}
	s.canvas.Reset(s.sim.Size())
	s.render()
	return s
}

// NewFrom returns a scene that draws sim. It does not step sim or set its
// time: whoever owns sim does, and calls Render after.
func NewFrom(sim *treesim.Sim) *Scene {
	s := &Scene{sim: sim}
	s.Render()
	return s
}

// Sim is the simulation the scene draws.
func (s *Scene) Sim() *treesim.Sim { return s.sim }

// Own makes a scene from NewFrom the owner of its sim: from then on its
// Step, SetTime and Resize step, time and resize the sim too, as a scene
// from New does. Whoever owned the sim before must stop driving it. The
// pixel trees scene uses this to hand its sim over when it falls back to
// braille.
func (s *Scene) Own() {
	s.own = true
	s.Render()
}

// Celebrates reports whether the scene has a way to mark the event.
func Celebrates(k events.Kind) bool { return treesim.Celebrates(k) }

// EnableEvents turns on holiday events, including the birthday if non-nil.
func (s *Scene) EnableEvents(birthday *events.MonthDay) { s.sim.EnableEvents(birthday) }

// Event returns the active holiday event the scene is celebrating, if any.
func (s *Scene) Event() (events.Kind, bool) { return s.sim.Event() }

// SetTime switches to the season of the shown month and, with events
// enabled, to the holiday active at now. A scene from NewFrom leaves that
// to the sim's owner and only redraws.
func (s *Scene) SetTime(now, shown time.Time) {
	if !s.own {
		s.Render()
		return
	}
	if s.sim.SetTime(now, shown) {
		s.render()
	}
}

// Interval is the delay between Ticks.
func (s *Scene) Interval() time.Duration { return step }

// Tick advances one interval.
func (s *Scene) Tick() { s.Step(step) }

// Step advances the animation by dt. A scene from NewFrom leaves stepping
// to the sim's owner and only redraws, at the sim's current size.
func (s *Scene) Step(dt time.Duration) {
	if !s.own {
		s.Render()
		return
	}
	s.sim.Step(dt)
	s.render()
}

// Resize changes the screen size and refits the trees. A scene from
// NewFrom leaves resizing to the sim's owner and only redraws.
func (s *Scene) Resize(w, h int) {
	if !s.own {
		s.Render()
		return
	}
	s.sim.Resize(w, h)
	s.canvas.Reset(s.sim.Size())
	s.render()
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

// Glyph returns the rune at screen (x, y), or 0 for empty. When it sees a
// new calendar box it refits the trees around it.
func (s *Scene) Glyph(x, y int, b scene.Box) rune {
	if s.sim.SetBox(b) {
		s.render()
	}
	return s.canvas.Glyph(x, y)
}

// RGB returns the colour of the glyph at (x, y).
func (s *Scene) RGB(x, y int, _ scene.Box) scene.RGB { return s.canvas.RGB(x, y) }

// Color returns the palette colour nearest the glyph's, for the classic
// style.
func (s *Scene) Color(x, y int, b scene.Box) scene.Color { return palette.Nearest(s.RGB(x, y, b)) }

// drawPark draws the bench, the lamp post beside it when there is room,
// and snow on both in winter, centred on the ground below the calendar.
func (s *Scene) drawPark(lk treesim.Look, ground float64) {
	pk := s.sim.Park()
	if !pk.Bench {
		return
	}
	bx, by, lx, top := pk.BenchX, pk.BenchY, pk.LampX, pk.LampTop
	s.solid = true
	defer func() { s.solid = false }()
	for dy, row := range benchArt {
		for dx, ch := range row {
			switch ch {
			case '#':
				s.dot(bx+float64(dx), by+float64(dy), woodCol)
			case '|':
				s.dot(bx+float64(dx), by+float64(dy), ironCol)
			}
		}
	}
	if lk.Bare {
		for dx := range treesim.BenchW {
			s.dot(bx+float64(dx), by-1, snowCol)
		}
	}
	if !pk.Lamp {
		return
	}
	s.line(lx, ground, lx, top+4, 1, ironCol)
	s.line(lx+1, ground, lx+1, ground-2, 1, ironCol)
	s.line(lx-1, ground, lx-1, ground-2, 1, ironCol)
	// The lantern: an iron cap over a warm glass.
	s.line(lx-2, top, lx+2, top, 1, ironCol)
	for y := top + 1; y <= top+3; y++ {
		s.line(lx-1, y, lx+1, y, 1, scale(s.sim.Glow(), s.sim.Flicker()))
	}
	if lk.Bare {
		s.line(lx-2, top-1, lx+2, top-1, 1, snowCol)
	}
}

func (s *Scene) dot(x, y float64, col scene.RGB) {
	if y < 0 || x < 0 {
		return
	}
	if !s.solid && s.birdCells[cellOf(pt{x, y})] {
		return // the bird's cells hold only the bird and solid things
	}
	s.canvas.Dot(x/2, y/4, col)
}

// line plots a line of dots from (x0, y0) to (x1, y1), width dots wide.
func (s *Scene) line(x0, y0, x1, y1, width float64, col scene.RGB) {
	n := int(math.Max(math.Abs(x1-x0), math.Abs(y1-y0))) + 1
	for i := 0; i <= n; i++ {
		u := float64(i) / float64(n)
		x, y := x0+(x1-x0)*u, y0+(y1-y0)*u
		for d := 0.0; d < width; d++ {
			s.dot(x+d-(width-1)/2, y, col)
		}
	}
}

func scale(c scene.RGB, k float64) scene.RGB {
	f := func(x uint8) uint8 { return uint8(float64(x)*k + 0.5) }
	return scene.RGB{R: f(c.R), G: f(c.G), B: f(c.B)}
}

func (s *Scene) render() {
	s.canvas.Clear()
	bird := s.birdDots()
	s.birdCells = map[[2]int]bool{}
	for _, p := range bird {
		s.birdCells[cellOf(p)] = true
	}
	defer func() {
		s.birdCells = nil
		for _, p := range bird {
			s.dot(p.x, p.y, s.sim.BirdColor())
		}
	}()
	w, h := s.sim.Size()
	if w == 0 || h == 0 {
		return
	}
	lk := s.sim.Look()
	ground := s.sim.Ground()

	for x := range w * 2 {
		// Straight to the canvas: the ground runs under the bird's feet.
		s.canvas.Dot(float64(x)/2, (ground+1)/4, scale(lk.Ground, 0.8))
	}

	for i, t := range s.sim.Trees() {
		at := s.sim.Placer(t)

		for _, l := range t.Limbs {
			ax, ay := at(l.X0, l.Y0)
			bx, by := at(l.X1, l.Y1)
			s.line(ax, ay, bx, by, l.Width, trunkCol)
			if lk.Bare && l.Width < 3 {
				// Snow lies along the upper side of the thinner branches.
				s.line(ax, ay-1, bx, by-1, 1, snowCol)
			}
		}
		if lk.Bare {
			s.drawTreeEvent(i, t, at)
			continue
		}
		for _, tp := range t.Tips {
			cx, cy := at(tp.X, tp.Y)
			for y := int(cy - tp.R); y <= int(cy+tp.R); y++ {
				for x := int(cx - tp.R); x <= int(cx+tp.R); x++ {
					dx, dy := float64(x)-cx, float64(y)-cy
					if dx*dx+dy*dy > tp.R*tp.R {
						continue
					}
					// Dots come in vertical pairs within a cell, fixed to
					// the tree, so no cell holds a lone dot.
					hx := x - int(math.Floor(cx-tp.X-t.BaseX))
					h := treesim.Hash(t.Seed, hx, y/2)
					if h >= lk.Fill {
						continue
					}
					col := lk.Crown[int(h*1000)%len(lk.Crown)]
					if lk.AccentP > 0 && h < lk.Fill*lk.AccentP {
						col = lk.Accent
					}
					s.dot(float64(x), float64(y), col)
				}
			}
		}
		// Lights go over the leaves.
		s.drawTreeEvent(i, t, at)
	}

	for _, f := range s.sim.Flakes() {
		s.dot(f.X, f.Y, flakeCol)
	}
	for _, l := range s.sim.Carpet() {
		s.dot(l.X, l.Y, l.Col)
		s.dot(l.X+1, l.Y, l.Col)
	}
	s.drawPark(lk, ground)
	s.drawEvent(ground)

	for _, l := range s.sim.Leaves() {
		col := l.Col
		if l.Rest > treesim.RestTime {
			col = scale(col, 1-(l.Rest-treesim.RestTime)/treesim.FadeTime)
		}
		s.dot(l.X, l.Y, col)
		if l.Rest < 0 && math.Sin(l.Phase*2) <= 0 {
			// A falling leaf turns: two dots, side by side or stacked.
			s.dot(l.X, l.Y+1, col)
		} else {
			s.dot(l.X+1, l.Y, col)
		}
	}
}
