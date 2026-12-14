// Package sky is the smooth day/night sky: by day a dot-disc sun with
// shimmering rays glides along an arc from sunrise on the left to sunset on
// the right while clouds drift past; by night the moon, in its real lunar
// phase, follows the same arc among twinkling stars. It keeps to the upper
// third of the screen, like the classic sky.
package sky

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/dots"
	"github.com/v4run/tcal/internal/scene"
	skysim "github.com/v4run/tcal/internal/sim/sky"
)

var (
	_ scene.Scene       = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
	_ scene.Clocked     = (*Scene)(nil)
)

const (
	step = skysim.Step

	// The sun disc's centre sits skysim.SunDrop dots below the arc point.
	sunRadius = 4.0 // disc radius in dots: 4 cells wide
	rayIn     = 5.5 // rays start this far from the centre, in dots
	rayOut    = 8.5 // and end this far out
	rayShort  = 6.6 // side rays shrink to this while shimmering

	moonDots = skysim.MoonDots
)

var (
	sunNoon    = scene.RGB{R: 240, G: 200, B: 90}
	sunLow     = scene.RGB{R: 240, G: 140, B: 70}
	moonCol    = scene.RGB{R: 210, G: 210, B: 225}
	cloudCol   = scene.RGB{R: 170, G: 170, B: 180}
	starCol    = scene.RGB{R: 190, G: 190, B: 210}
	starBright = scene.RGB{R: 240, G: 225, B: 150}
)

// sunFrames are the sun's dots as offsets from its centre, which lies on a
// dot corner: frame 0 has full rays, frame 1 short side rays and diagonals
// faded to a single dot, as classic's rays shimmer. The vertical rays stay.
var sunFrames = [2][][2]int{sunDots(false), sunDots(true)}

func sunDots(faded bool) [][2]int {
	var out [][2]int
	const n = 10 // half the grid, in dots
	for j := -n; j < n; j++ {
		for i := -n; i < n; i++ {
			u, v := float64(i)+0.5, float64(j)+0.5
			r := math.Hypot(u, v)
			if r <= sunRadius {
				out = append(out, [2]int{i, j})
				continue
			}
			if r < rayIn || r > rayOut {
				continue
			}
			vert := math.Abs(u) < 1
			side := math.Abs(v) < 1
			diag := math.Abs(u) == math.Abs(v)
			switch {
			case vert, side && (!faded || r <= rayShort):
				out = append(out, [2]int{i, j})
			case diag && (!faded || r > rayOut-1.5):
				out = append(out, [2]int{i, j})
			}
		}
	}
	return out
}

// cloudSprites echo classic's three cloud shapes as dot outlines.
var cloudSprites = []sprite{
	parseSprite(
		"....######....",
		"..##......##..",
		".#..........#.",
		"#............#",
		"#............#",
		".############.",
	),
	parseSprite(
		"......####.......",
		"....##....##.....",
		".###........#....",
		"#............###.",
		"#...............#",
		"#...............#",
		".###############.",
	),
	parseSprite(
		"..####..",
		".#....#.",
		"#......#",
		".######.",
	),
}

// sprite is dot art as offsets from its top left, with its width in dots.
type sprite struct {
	w    int
	dots [][2]int
}

// parseSprite reads rows where '#' is a dot.
func parseSprite(rows ...string) sprite {
	var sp sprite
	for y, row := range rows {
		sp.w = max(sp.w, len(row))
		for x, r := range row {
			if r == '#' {
				sp.dots = append(sp.dots, [2]int{x, y})
			}
		}
	}
	return sp
}

// Scene is a sky over a w×h screen.
type Scene struct {
	sim    *skysim.Sim
	own    bool // whether the scene steps, resizes and sets the time of its sim
	canvas dots.Canvas
}

// New returns a w×h sky that draws randomness from rng. Nothing is drawn
// until the first SetTime.
func New(w, h int, rng *rand.Rand) *Scene {
	s := &Scene{sim: skysim.New(w, h, rng), own: true}
	s.canvas.Reset(s.sim.Size())
	s.render()
	return s
}

// NewFrom returns a scene that draws sim. It does not step, resize or set
// the time of sim: whoever owns sim does, and calls Render after.
func NewFrom(sim *skysim.Sim) *Scene {
	s := &Scene{sim: sim}
	s.Render()
	return s
}

// Sim is the simulation the scene draws.
func (s *Scene) Sim() *skysim.Sim { return s.sim }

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

// Resize changes the screen size and rescatters stars and clouds. A scene
// from NewFrom leaves resizing to the sim's owner and only redraws.
func (s *Scene) Resize(w, h int) {
	if s.own {
		s.sim.Resize(w, h)
	}
	s.Render()
}

// SetTime positions the sun or moon for now. The shown month is ignored.
func (s *Scene) SetTime(now, shown time.Time) {
	if s.own {
		s.sim.SetTime(now, shown)
	}
	s.Render()
}

// Step drifts the clouds and advances the shimmer and twinkle clock by dt. A
// scene from NewFrom leaves stepping to the sim's owner and only redraws.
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

// IsDay reports whether t falls in the sun's half of the day.
func IsDay(t time.Time) bool { return skysim.IsDay(t) }

// MoonPhase returns the lunar phase at t in [0, 1): 0 is new, 0.25 first
// quarter, 0.5 full and 0.75 last quarter.
func MoonPhase(t time.Time) float64 { return skysim.MoonPhase(t) }

// sunColour is the sun's tint at t: warm near the horizon, yellow by noon.
func sunColour(t time.Time) scene.RGB {
	d := skysim.Warmth(t)
	if d >= 1 {
		return sunNoon
	}
	mix := func(a, b uint8) uint8 { return uint8(math.Round(float64(a) + (float64(b)-float64(a))*d)) }
	return scene.RGB{R: mix(sunLow.R, sunNoon.R), G: mix(sunLow.G, sunNoon.G), B: mix(sunLow.B, sunNoon.B)}
}

// dot plots the dot at dot column dx, dot row dy, clipped to the upper third.
func (s *Scene) dot(dx, dy int, col scene.RGB) {
	if dy < s.sim.Limit() {
		s.canvas.Dot(float64(dx)/2, float64(dy)/4, col)
	}
}

func (s *Scene) render() {
	s.canvas.Clear()
	w, h := s.sim.Size()
	if !s.sim.HasTime() || w == 0 || h == 0 {
		return
	}
	now := s.sim.Now()
	if skysim.IsDay(now) {
		cx, cy := s.sim.SunCentre()
		col := sunColour(now)
		for _, d := range sunFrames[s.sim.ShimmerFrame()] {
			s.dot(cx+d[0], cy+d[1], col)
		}
		for _, c := range s.sim.Clouds() {
			x0 := int(math.Floor(c.X * 2))
			for _, d := range cloudSprites[c.Shape].dots {
				s.dot(x0+d[0], c.Y+d[1], cloudCol)
			}
		}
		return
	}
	// The moon blots out the stars behind it, lit or not.
	mx, my := s.sim.MoonOrigin()
	for _, st := range s.sim.Stars() {
		if st.X >= mx-2 && st.X < mx+moonDots+2 && st.Y >= my-4 && st.Y < my+moonDots+4 {
			continue
		}
		if s.sim.Twinkling(st) {
			for _, d := range [][2]int{{0, 0}, {-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
				s.dot(st.X+d[0], st.Y+d[1], starBright)
			}
			continue
		}
		s.dot(st.X, st.Y, starCol)
	}
	p := skysim.MoonPhase(now)
	for dy := range moonDots {
		for dx := range moonDots {
			u := (float64(dx)+0.5)/(moonDots/2) - 1
			v := (float64(dy)+0.5)/(moonDots/2) - 1
			if skysim.MoonLit(p, u, v) {
				s.dot(mx+dx, my+dy, moonCol)
			}
		}
	}
}
