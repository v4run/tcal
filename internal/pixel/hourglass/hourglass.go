// Package hourglass is the pixel hourglass background: the hourglass
// simulation (internal/sim/hourglass) drawn into a pixels.Canvas. The pile
// is a smooth mound through the sim's column heights, filled with a fixed
// grainy sand texture, and the falling grains are tiny soft discs.
//
// The braille renderer of the same simulation is internal/smooth/hourglass;
// it takes over, continuing the same sand, when pixels cannot be shown.
package hourglass

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/pixel/art"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	hourglasssim "github.com/v4run/tcal/internal/sim/hourglass"
	smoothhourglass "github.com/v4run/tcal/internal/smooth/hourglass"
)

var (
	_ pixels.Scene      = (*Scene)(nil)
	_ pixels.Fallbacker = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
	_ scene.Clocked     = (*Scene)(nil)
)

// Scene is the hourglass painted in pixels. It owns its simulation and
// steps it once per Step.
type Scene struct {
	sim *hourglasssim.Sim
	top []float64 // each pixel column's pile top, in pixels; reused per frame
}

// New returns a w×h scene that draws randomness from rng, exactly as smooth
// hourglass's New would. Nothing is painted until the first SetTime.
func New(w, h int, rng *rand.Rand) *Scene {
	return &Scene{sim: hourglasssim.New(w, h, rng)}
}

// Sim returns the simulation the scene paints.
func (s *Scene) Sim() *hourglasssim.Sim { return s.sim }

// Interval is the delay between Ticks.
func (s *Scene) Interval() time.Duration { return hourglasssim.Step }

// Tick advances one interval.
func (s *Scene) Tick() { s.Step(hourglasssim.Step) }

// Step drops the grains by dt.
func (s *Scene) Step(dt time.Duration) { s.sim.Step(dt) }

// Resize changes the screen size and restarts the falling grains.
func (s *Scene) Resize(w, h int) { s.sim.Resize(w, h) }

// SetTime sizes the pile for the minute and second of now. shown is ignored.
func (s *Scene) SetTime(now, shown time.Time) { s.sim.SetTime(now, shown) }

// Painting reports that the scene always paints pixels.
func (s *Scene) Painting() bool { return true }

// Smooth returns a braille renderer that owns the simulation from here on,
// so the same sand keeps falling. This scene must not be stepped again.
func (s *Scene) Smooth() scene.Scene {
	sm := smoothhourglass.NewFrom(s.sim)
	sm.Own()
	return sm
}

// Glyph returns 0: the scene paints instead.
func (s *Scene) Glyph(int, int, scene.Box) rune { return 0 }

// RGB returns zero: the scene paints instead.
func (s *Scene) RGB(int, int, scene.Box) scene.RGB { return scene.RGB{} }

// The palette. sandCol and grainCol are smooth hourglass's (unexported
// there); the texture darkens sand toward deepCol and lights the odd grain
// toward glintCol.
var (
	sandCol  = scene.RGB{R: 205, G: 170, B: 80}
	grainCol = scene.RGB{R: 230, G: 200, B: 110}
	deepCol  = scene.RGB{R: 150, G: 115, B: 50}
	glintCol = scene.RGB{R: 250, G: 232, B: 170}
)

// The look. Sizes are in cell widths, so they keep their look at any
// pixels per cell.
const (
	speck  = 0.25 // a texture speck's size
	coreR  = 0.18 // a falling grain's solid core radius
	haloR  = 0.36 // and its soft halo's
	haloA  = 0.3  // the halo's opacity
	crest  = 1.5  // pixels of lighter sand along the mound's top
	depthK = 0.5  // how far toward deepCol the sand is at the bottom of a full pile
	alphaQ = 64   // opacity steps of the top edge when joining pixels into runs
)

// Paint draws the frame onto c. It only draws: the caller clears c first.
// The sand ignores the calendar box, as smooth hourglass does; the
// pipeline's mask keeps it clear.
func (s *Scene) Paint(c *pixels.Canvas, _ scene.Box) {
	w, h := s.sim.Size()
	pw, ph := c.Size()
	if !s.sim.HasTime() || w == 0 || h == 0 || pw == 0 || ph == 0 {
		return
	}
	cw, ch := c.Cell()
	s.paintPile(c, min(pw, int(float64(w)*cw)), float64(h)*ch, cw, ch)
	s.paintGrains(c, w, cw, ch)
}

// paintPile draws the mound over pixel columns [0, pw) standing on pixel
// row bottom.
func (s *Scene) paintPile(c *pixels.Canvas, pw int, bottom, cw, ch float64) {
	heights := s.sim.Heights()
	if len(heights) == 0 || pw <= 0 {
		return
	}
	if cap(s.top) < pw {
		s.top = make([]float64, pw)
	}
	top := s.top[:pw]
	peak := bottom
	dotW, dotH := cw/2, ch/4
	scale := s.scale()
	last := len(heights) - 1
	for px := range top {
		// The sim's mound before it rounds each dot column to whole dot
		// rows, between the dot columns' centres and flat beyond the ends:
		// a smooth slope instead of the sim's dot stairs.
		u := (float64(px)+0.5)/dotW - 0.5
		i := int(math.Floor(u))
		t := u - float64(i)
		p0 := s.sim.Profile(min(max(i, 0), last))
		p1 := s.sim.Profile(min(max(i+1, 0), last))
		top[px] = bottom - scale*(p0+(p1-p0)*t)*dotH
		peak = min(peak, top[px])
	}
	if peak >= bottom {
		return
	}
	_, cph := c.Size()
	full := float64(s.sim.MaxRows()) * ch
	g := max(math.Round(speck*cw), 1)
	for py := max(int(math.Floor(peak)), 0); py < min(int(math.Ceil(bottom)), cph); py++ {
		run := runner{c: c, y: float64(py) + 0.5}
		yc := float64(py) + 0.5
		for px, tp := range top {
			cov := min(float64(py)+1-tp, 1, bottom-float64(py))
			if cov <= 0 {
				run.flush()
				continue
			}
			run.add(px, sand(int(float64(px)/g), int(float64(py)/g), yc-tp, (bottom-yc)/full), math.Round(cov*alphaQ)/alphaQ)
		}
		run.flush()
	}
}

// scale is the mound's peak height, in dot rows, that the sim's heights
// were rounded from: the least-squares fit of scale·Profile to them, so it
// is within half a dot row of the sim's own.
func (s *Scene) scale() float64 {
	num, den := 0.0, 0.0
	for x, h := range s.sim.Heights() {
		p := s.sim.Profile(x)
		num += float64(h) * p
		den += p * p
	}
	if den == 0 {
		return 0
	}
	return num / den
}

// sand is the colour of the speck at (i, j), depth pixels below the
// mound's top and height (0 at the bottom, 1 at a full pile's peak) above
// its floor. The speck's hash fixes its shade, so the sand never flickers.
func sand(i, j int, depth, height float64) scene.RGB {
	// Four bands of depth shading, so runs of equal sand stay long.
	col := art.Lerp(sandCol, deepCol, depthK*math.Round((1-min(max(height, 0), 1))*3)/3)
	switch v := hash(i, j); {
	case v < 0.18:
		col = art.Lerp(col, deepCol, 0.6)
	case v < 0.55:
	case v < 0.92:
		col = art.Lerp(col, glintCol, 0.25)
	default:
		col = art.Lerp(col, glintCol, 0.8)
	}
	if depth < crest {
		col = art.Lerp(col, glintCol, 0.3)
	}
	return col
}

// paintGrains draws each falling grain as a small soft disc, where smooth
// hourglass draws its dot.
func (s *Scene) paintGrains(c *pixels.Canvas, w int, cw, ch float64) {
	for _, g := range s.sim.Grains() {
		if g.Y < 0 || int(g.Y*4) >= s.sim.Surface(g.X) || g.X >= w*2 {
			continue
		}
		x, y := (float64(g.X)+0.5)*cw/2, g.Y*ch+ch/8
		c.Disc(x, y, haloR*cw, grainCol, haloA)
		c.Disc(x, y, coreR*cw, grainCol, 1)
	}
}

// hash is a fixed value in [0, 1) for the ids i and j.
func hash(i, j int) float64 {
	z := uint64(i)*0x9e3779b97f4a7c15 ^ uint64(j)*0xbf58476d1ce4e5b9 ^ 0x5a2d5a2d
	z ^= z >> 30
	z *= 0xbf58476d1ce4e5b9
	z ^= z >> 27
	z *= 0x94d049bb133111eb
	z ^= z >> 31
	return float64(z>>11) / (1 << 53)
}

// runner collects the pixels of one row into runs of equal colour and
// opacity, and paints each run as one exact pixel-wide stroke.
type runner struct {
	c      *pixels.Canvas
	y      float64
	x0, x1 int // the run's columns [x0, x1); empty when x0 == x1
	col    scene.RGB
	a      float64
}

func (r *runner) add(x int, col scene.RGB, a float64) {
	if r.x0 < r.x1 && x == r.x1 && col == r.col && a == r.a {
		r.x1++
		return
	}
	r.flush()
	r.x0, r.x1, r.col, r.a = x, x+1, col, a
}

// flush paints the run, if any. A stroke of radius ½ between pixel
// centres covers exactly those pixels, and a disc of radius ½ one pixel.
func (r *runner) flush() {
	switch n := r.x1 - r.x0; {
	case n == 1:
		r.c.Disc(float64(r.x0)+0.5, r.y, 0.5, r.col, r.a)
	case n > 1:
		r.c.Line(float64(r.x0)+0.5, r.y, float64(r.x1)-0.5, r.y, 0.5, r.col, r.a)
	}
	r.x0, r.x1 = 0, 0
}
