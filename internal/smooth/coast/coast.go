// Package coast is the smooth coast scene, seen from the side along the
// bottom of the screen: a sandy beach on the left, the sea on the right
// with rocks standing in it. Swells roll in from the right, burst into
// spray against the rocks and wash up the sand.
package coast

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/dots"
	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/palette"
	"github.com/v4run/tcal/internal/scene"
	coastsim "github.com/v4run/tcal/internal/sim/coast"
	"github.com/v4run/tcal/internal/smooth/eventart"
)

// Height is the number of rows the strip occupies at the bottom of the
// screen.
const Height = coastsim.Height

// MinWidth is the narrowest screen the scene will draw on.
const MinWidth = coastsim.MinWidth

const (
	step    = coastsim.Step
	skyRows = coastsim.SkyRows
)

var (
	surfCol  = scene.RGB{R: 95, G: 145, B: 195}
	seaCol   = scene.RGB{R: 55, G: 95, B: 145}
	deepCol  = scene.RGB{R: 40, G: 70, B: 115}
	sandCol  = scene.RGB{R: 185, G: 165, B: 120}
	wetCol   = scene.RGB{R: 125, G: 110, B: 85}
	rockCol  = scene.RGB{R: 105, G: 105, B: 112}
	edgeCol  = scene.RGB{R: 150, G: 150, B: 158}
	sprayCol = scene.RGB{R: 225, G: 235, B: 245}
	foamCol  = scene.RGB{R: 200, G: 215, B: 228}
)

var (
	_ scene.Scene       = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
	_ scene.Colored     = (*Scene)(nil)
	_ scene.Clocked     = (*Scene)(nil)
)

// Scene is the coast.
type Scene struct {
	sim    *coastsim.Sim
	own    bool        // whether the scene steps and resizes its sim
	canvas dots.Canvas // the strip, Height rows
	glows  []eventart.Glow
}

// New returns a w×h scene that draws randomness from rng.
func New(w, h int, rng *rand.Rand) *Scene {
	s := &Scene{sim: coastsim.New(w, h, rng), own: true}
	s.Render()
	return s
}

// NewFrom returns a scene that draws sim. It does not step or resize sim:
// whoever owns sim does, and calls Render after.
func NewFrom(sim *coastsim.Sim) *Scene {
	s := &Scene{sim: sim}
	s.Render()
	return s
}

// Sim is the simulation the scene draws.
func (s *Scene) Sim() *coastsim.Sim { return s.sim }

// Own makes a scene from NewFrom the owner of its sim: from then on its
// Step, Resize and SetTime drive the sim too, as a scene from New does. Whoever
// owned the sim before must stop driving it.
func (s *Scene) Own() {
	s.own = true
	s.Render()
}

// Interval is the delay between Ticks.
func (s *Scene) Interval() time.Duration { return step }

// Tick advances one interval.
func (s *Scene) Tick() { s.Step(step) }

// Resize lays the coast out afresh for the new width. A scene from NewFrom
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

// Color returns the palette colour nearest the glyph's, for the classic
// style.
func (s *Scene) Color(x, y int, b scene.Box) scene.Color { return palette.Nearest(s.RGB(x, y, b)) }

func (s *Scene) dot(x, y float64, col scene.RGB) {
	if y < 0 || y >= Height*4 {
		return
	}
	s.canvas.Dot(x/2, y/4, col)
}

func scale(c scene.RGB, k float64) scene.RGB {
	f := func(x uint8) uint8 { return uint8(float64(x)*k + 0.5) }
	return scene.RGB{R: f(c.R), G: f(c.G), B: f(c.B)}
}

func mix(a, b scene.RGB, t float64) scene.RGB {
	f := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t + 0.5) }
	return scene.RGB{R: f(a.R, b.R), G: f(a.G, b.G), B: f(a.B, b.B)}
}

// hash maps (x, y) to a stable value in [0, 1).
func hash(x, y int) float64 {
	z := uint64(x)*0x9e3779b97f4a7c15 ^ uint64(y)*0xbf58476d1ce4e5b9
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	z ^= z >> 31
	return float64(z>>11) / (1 << 53)
}

// Render redraws the strip from the sim as it is now.
func (s *Scene) Render() {
	sim := s.sim
	w, _ := sim.Size()
	if cw, ch := s.canvas.Size(); cw != w || ch != Height {
		s.canvas.Reset(w, Height)
	}
	s.canvas.Clear()
	fw := sim.Fireworks()
	s.glows = nil
	if fw != nil {
		s.glows = fw.Glows()
	}
	if w < MinWidth {
		return
	}
	shoreCol := sim.ShoreCol()
	wet := sim.Wet()
	W := w * 2
	H := Height * 4

	for x := range W {
		fx := float64(x)
		top := float64(H)
		if fx < shoreCol+6 {
			top = sim.SandRow(fx)
		}
		// Sea: a bright surface line over sparse, darkening dots.
		if fx >= shoreCol-4 {
			sy := sim.Surface(fx)
			if sy < top {
				s.dot(fx, sy, s.surfCol(fx))
				for y := int(sy) + 2; y < min(H, int(top)); y++ {
					depth := float64(y) - sy
					if hash(x, y) < 0.16-depth*0.005 {
						s.dot(fx, float64(y), mix(seaCol, deepCol, min(1, depth/10)))
					}
				}
			}
		}
		// Sand: a solid surface over speckles, darker where wet.
		if fx < shoreCol+6 {
			wetness := 0.0
			if x < len(wet) {
				wetness = wet[x]
			}
			col := mix(sandCol, wetCol, wetness)
			s.dot(fx, top, col)
			for y := int(top) + 1; y < H; y++ {
				if hash(x, y) < 0.1 {
					s.dot(fx, float64(y), col)
				}
			}
		}
	}

	// The wash: a thin sheet with foam at its leading edge.
	if sim.Running() {
		for x := int(max(sim.Runup(), 0)); x < int(shoreCol); x++ {
			fx := float64(x)
			col := surfCol
			if fx < sim.Runup()+3 {
				col = foamCol
			}
			s.dot(fx, sim.SandRow(fx)-1, col)
		}
	}

	for _, rk := range sim.Rocks() {
		for i, top := range rk.Tops {
			x := rk.Cx - rk.R + float64(i)
			sy := sim.Surface(x)
			s.dot(x, top, edgeCol)
			// Speckle in vertical pairs of dots within a cell, so no cell
			// holds a lone dot. Below the moving surface the rock fades
			// into the sea.
			for y := int(top) + 1; y < H; y++ {
				col, p := rockCol, 0.3
				if float64(y) > sy {
					col, p = mix(rockCol, deepCol, 0.6), 0.14
				}
				if hash(int(x), y/2) < p {
					s.dot(x, float64(y), col)
				}
			}
			if sy > top {
				s.dot(x, sy, s.surfCol(x))
			}
		}
	}

	for _, d := range sim.Drops() {
		k := 1 - d.Age/d.Life
		s.dot(d.X, d.Y, scale(d.Col, 0.4+0.6*k))
	}
	if fw != nil {
		fw.Draw(&s.canvas, 0, 0)
	}
}

// Celebrates reports whether the scene has a way to mark the event.
func Celebrates(k events.Kind) bool { return coastsim.Celebrates(k) }

// EnableEvents turns on holiday events, including the birthday if non-nil.
func (s *Scene) EnableEvents(birthday *events.MonthDay) { s.sim.EnableEvents(birthday) }

// SetTime starts New Year fireworks over the sea while New Year is the
// active event at now, and stops them after. A scene from NewFrom leaves the
// clock to the sim's owner.
func (s *Scene) SetTime(now, shown time.Time) {
	if s.own {
		s.sim.SetTime(now, shown)
	}
}

// surfCol is the sea surface's colour at dot column x, catching the light
// of any burst above it.
func (s *Scene) surfCol(x float64) scene.RGB {
	col := surfCol
	for _, g := range s.glows {
		if d := math.Abs(x/2-g.X) / g.R; d < 1 {
			col = mix(col, g.Col, g.K*(1-d)*0.7)
		}
	}
	return col
}
