// Package lava is the pixel lava-lamp background: the lava simulation
// (internal/sim/lava) drawn into a pixels.Canvas. The metaball field is
// sampled at every pixel and graded by heat as smooth lava grades it, cool
// at the rim and hot in the core. The blobs have a soft edge at the field's
// threshold instead of a dot edge, and a faint warm glow just outside it.
//
// The braille renderer of the same simulation is internal/smooth/lava; it
// takes over, continuing the same blobs, when pixels cannot be shown.
package lava

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/pixel/art"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	lavasim "github.com/v4run/tcal/internal/sim/lava"
	smoothlava "github.com/v4run/tcal/internal/smooth/lava"
)

var (
	_ pixels.Scene      = (*Scene)(nil)
	_ pixels.Fallbacker = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
)

// Scene is the lava lamp painted in pixels. It owns its simulation and
// steps it once per Step.
type Scene struct {
	sim *lavasim.Sim

	// Per-pixel buffers, row-major over the canvas, valid only inside each
	// row's span [lo[y], hi[y]) of this frame: field is the sim's Σ r²/d²
	// over the blobs (each faded out near its reach; see fadeFrom), and
	// rField is Σ r·r²/d², so rField/field is the radius of the blobs that
	// make the field there, weighted by their share.
	field, rField []float32
	// gx and gy are Σ r²·d⃗/d⁴, in rows, which points the way the field
	// falls, so shade can measure the edge in pixels along it. They are
	// only kept when a row is not as tall in pixels as Aspect columns are
	// wide; otherwise every direction has the same scale.
	gx, gy []float32
	lo, hi []int
	// colX and rowY are each pixel column's and row's centre in columns and
	// rows, worked out as the sim's Field does from dots, for the canvas
	// size and cell size they were made for.
	colX, rowY []float64
	pw, ph     int
	cw, ch     float64
}

// New returns a w×h scene that draws randomness from rng, exactly as
// smooth lava's New would.
func New(w, h int, rng *rand.Rand) *Scene {
	return &Scene{sim: lavasim.New(w, h, rng)}
}

// Sim returns the simulation the scene paints.
func (s *Scene) Sim() *lavasim.Sim { return s.sim }

// Interval is the delay between Ticks.
func (s *Scene) Interval() time.Duration { return lavasim.Step }

// Tick advances one interval.
func (s *Scene) Tick() { s.Step(lavasim.Step) }

// Step moves every blob by dt.
func (s *Scene) Step(dt time.Duration) { s.sim.Step(dt) }

// Resize scatters a fresh set of blobs over a w×h screen.
func (s *Scene) Resize(w, h int) { s.sim.Resize(w, h) }

// Painting reports that the scene always paints pixels.
func (s *Scene) Painting() bool { return true }

// Smooth returns a braille renderer that owns the simulation from here on,
// so the same blobs keep drifting. This scene must not be stepped again.
func (s *Scene) Smooth() scene.Scene {
	sm := smoothlava.NewFrom(s.sim)
	sm.Own()
	return sm
}

// Glyph returns 0: the scene paints instead.
func (s *Scene) Glyph(int, int, scene.Box) rune { return 0 }

// RGB returns zero: the scene paints instead.
func (s *Scene) RGB(int, int, scene.Box) scene.RGB { return scene.RGB{} }

// The heat ramp, mirroring smooth lava's (unexported there): the colour
// runs from coolCol at the threshold to hotCol where the field reaches
// heatLevel. The glow outside the edge is glowCol.
const heatLevel = 3.2

var (
	coolCol = scene.RGB{R: 150, G: 40, B: 20}
	hotCol  = scene.RGB{R: 230, G: 140, B: 40}
	glowCol = scene.RGB{R: 200, G: 70, B: 25}
)

// The look. Widths are in cell widths, so they keep their look at any
// pixels per cell.
const (
	bodyA   = 1.0  // the blobs' opacity
	edgeW   = 0.5  // the soft edge's width, centred on the threshold
	minEdge = 3.0  // and its least width, in pixels
	glowW   = 1.5  // how far the glow reaches beyond the edge
	glowA   = 0.3  // the glow's opacity at the edge
	minA    = 1e-3 // fainter than this is left unpainted
	alphaQ  = 1024 // opacity steps when joining equal pixels into runs
)

// fadeFrom is the distance, in radii, beyond which a blob's share of the
// field fades smoothly to nothing at lavasim.Reach. The sim cuts it off
// there instead, a step of 1/Reach² that braille dots hide but that shows
// in pixels as sharp seams where blobs merge. Within fadeFrom the field is
// the sim's own, so a lone blob's edge and glow are exactly where the sim
// puts them.
const fadeFrom = 1.5

// heat is the colour for field strength f, as smooth lava's heat.
func heat(f float32) scene.RGB {
	t := (float64(f) - lavasim.Threshold) / (heatLevel - lavasim.Threshold)
	t = min(max(t, 0), 1)
	m := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t + 0.5) }
	return scene.RGB{R: m(coolCol.R, hotCol.R), G: m(coolCol.G, hotCol.G), B: m(coolCol.B, hotCol.B)}
}

// Paint draws the frame onto c. It only draws: the caller clears c first.
// The lamp ignores the calendar box, as smooth lava does; the pipeline's
// mask keeps it clear.
func (s *Scene) Paint(c *pixels.Canvas, _ scene.Box) {
	w, h := s.sim.Size()
	pw, ph := c.Size()
	if w == 0 || h == 0 || pw == 0 || ph == 0 {
		return
	}
	cw, ch := c.Cell()
	s.size(pw, ph, cw, ch)
	s.accumulate()
	s.draw(c)
}

// size makes the buffers fit a pw×ph-pixel canvas of cw×ch-pixel cells.
func (s *Scene) size(pw, ph int, cw, ch float64) {
	if s.pw == pw && s.ph == ph && s.cw == cw && s.ch == ch {
		return
	}
	s.pw, s.ph, s.cw, s.ch = pw, ph, cw, ch
	s.field = make([]float32, pw*ph)
	s.rField = make([]float32, pw*ph)
	s.gx, s.gy = nil, nil
	if !s.isotropic() {
		s.gx, s.gy = make([]float32, pw*ph), make([]float32, pw*ph)
	}
	s.lo, s.hi = make([]int, ph), make([]int, ph)
	s.colX, s.rowY = make([]float64, pw), make([]float64, ph)
	// The sim samples at dots, 2 per column and 4 per row; going through
	// dots keeps the arithmetic, and so the field, exactly the sim's.
	for x := range s.colX {
		s.colX[x] = (float64(x) + 0.5) / cw * 2 / 2
	}
	for y := range s.rowY {
		s.rowY[y] = (float64(y) + 0.5) / ch * 4 / 4
	}
}

// reach returns the pixel rows [y0, y1) that blob b's field reaches.
func (s *Scene) reach(b lavasim.Blob) (y0, y1 int) {
	r := b.R * lavasim.Reach * s.ch
	y0 = max(int(math.Floor(b.Y*s.ch-r)), 0)
	y1 = min(int(math.Ceil(b.Y*s.ch+r))+1, s.ph)
	return y0, y1
}

// accumulate sums every blob's field into the buffers, visiting only the
// pixels within its reach, and records each row's span of them.
func (s *Scene) accumulate() {
	for y := range s.lo {
		s.lo[y], s.hi[y] = s.pw, 0
	}
	blobs := s.sim.Blobs()
	// The spans first, so each is cleared once before any blob adds to it.
	for _, b := range blobs {
		y0, y1 := s.reach(b)
		for y := y0; y < y1; y++ {
			x0, x1, ok := s.rowReach(b, y)
			if ok {
				s.lo[y], s.hi[y] = min(s.lo[y], x0), max(s.hi[y], x1)
			}
		}
	}
	for y, lo := range s.lo {
		if hi := s.hi[y]; lo < hi {
			clear(s.field[y*s.pw+lo : y*s.pw+hi])
			clear(s.rField[y*s.pw+lo : y*s.pw+hi])
			if s.gx != nil {
				clear(s.gx[y*s.pw+lo : y*s.pw+hi])
				clear(s.gy[y*s.pw+lo : y*s.pw+hi])
			}
		}
	}
	for _, b := range blobs {
		cut := (b.R * lavasim.Reach) * (b.R * lavasim.Reach)
		fade := (b.R * fadeFrom) * (b.R * fadeFrom)
		r2 := b.R * b.R
		y0, y1 := s.reach(b)
		for y := y0; y < y1; y++ {
			x0, x1, ok := s.rowReach(b, y)
			if !ok {
				continue
			}
			dy := s.rowY[y] - b.Y
			dy2 := dy * dy
			f, rf := s.field[y*s.pw:(y+1)*s.pw], s.rField[y*s.pw:(y+1)*s.pw]
			var gx, gy []float32
			if s.gx != nil {
				gx, gy = s.gx[y*s.pw:(y+1)*s.pw], s.gy[y*s.pw:(y+1)*s.pw]
			}
			for x := x0; x < x1; x++ {
				dx := (s.colX[x] - b.X) / lavasim.Aspect
				// The sim's contribution, term for term, faded out toward
				// the edge of its reach.
				if d2 := dx*dx + dy2; d2 < cut {
					v := r2 / (d2 + 1e-6)
					if d2 > fade {
						v *= smoothstep((lavasim.Reach - math.Sqrt(d2)/b.R) / (lavasim.Reach - fadeFrom))
					}
					f[x] += float32(v)
					rf[x] += float32(v * b.R)
					if gx != nil {
						k := v / (d2 + 1e-6)
						gx[x] += float32(k * dx)
						gy[x] += float32(k * dy)
					}
				}
			}
		}
	}
}

// rowReach returns the pixel columns [x0, x1) of row y that blob b's field
// may reach, with a pixel to spare each side, or false if none.
func (s *Scene) rowReach(b lavasim.Blob, y int) (x0, x1 int, ok bool) {
	rr := b.R * lavasim.Reach
	dy := s.rowY[y] - b.Y
	if dy*dy >= rr*rr {
		return 0, 0, false
	}
	half := math.Sqrt(rr*rr-dy*dy) * lavasim.Aspect * s.cw
	x0 = max(int(math.Floor(b.X*s.cw-half))-1, 0)
	x1 = min(int(math.Ceil(b.X*s.cw+half))+2, s.pw)
	return x0, x1, x0 < x1
}

// draw paints the field: the body coloured by heat with a soft edge, and the
// glow beyond it. Pixels of one colour and opacity side by side are painted
// as one run.
func (s *Scene) draw(c *pixels.Canvas) {
	edge := max(edgeW*s.cw, minEdge)
	glow := glowW * s.cw
	for y, lo := range s.lo {
		hi := s.hi[y]
		f, rf := s.field[y*s.pw:(y+1)*s.pw], s.rField[y*s.pw:(y+1)*s.pw]
		var gx, gy []float32
		if s.gx != nil {
			gx, gy = s.gx[y*s.pw:(y+1)*s.pw], s.gy[y*s.pw:(y+1)*s.pw]
		}
		run := runner{c: c, y: float64(y) + 0.5}
		for x := lo; x < hi; x++ {
			unit := s.ch
			if gx != nil {
				unit = s.unit(gx[x], gy[x])
			}
			col, a, ok := s.shade(f[x], rf[x], unit, edge, glow)
			if !ok {
				run.flush()
				continue
			}
			run.add(x, col, a)
		}
		run.flush()
	}
}

// isotropic reports whether a row is as tall in pixels as Aspect columns
// are wide, as on 1:2 cells, so a distance in rows is the same number of
// pixels in every direction.
func (s *Scene) isotropic() bool { return lavasim.Aspect*s.cw == s.ch }

// unit is how many pixels one row of distance to the edge spans at a pixel
// where the field falls along (gx, gy), in rows. The edge's normal there is
// that direction, and a distance d along a normal n in rows is
// d / |(nx/ax, ny/ch)| pixels, for a row Aspect columns wide (ax pixels) and
// ch pixels tall.
func (s *Scene) unit(gx, gy float32) float64 {
	ax := lavasim.Aspect * s.cw
	x, y := float64(gx), float64(gy)
	n := math.Hypot(x, y)
	if n == 0 {
		return min(ax, s.ch)
	}
	return n / math.Hypot(x/ax, y/s.ch)
}

// shade returns the colour and opacity of a pixel with field f and
// radius-weighted field rf, or false if it is left unpainted. A row of
// distance to the edge spans unit pixels there.
func (s *Scene) shade(f, rf float32, unit, edge, glow float64) (scene.RGB, float64, bool) {
	if f <= 0 {
		return scene.RGB{}, 0, false
	}
	// The distance inside the edge, in pixels. For a lone blob of radius
	// r the field at distance d is (r/d)², so this is exactly r-d; where
	// blobs merge, r is their radius weighted by their share of the field.
	r := float64(rf / f)
	sd := r * (1 - math.Sqrt(lavasim.Threshold/float64(f))) * unit
	if sd <= -glow {
		return scene.RGB{}, 0, false
	}
	k := smoothstep((sd + edge/2) / edge)
	g := 1 - min(max(-sd/glow, 0), 1)
	g = glowA * g * g
	body := k * bodyA
	a := body + (1-k)*g
	if a < minA {
		return scene.RGB{}, 0, false
	}
	col := heat(f)
	if k < 1 {
		col = art.Lerp(glowCol, col, body/a)
	}
	return col, math.Round(a*alphaQ) / alphaQ, true
}

// smoothstep eases t, clamped to [0, 1], from 0 to 1.
func smoothstep(t float64) float64 {
	t = min(max(t, 0), 1)
	return t * t * (3 - 2*t)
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
