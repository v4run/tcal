// Package container is the pixel side-scroller: the container simulation
// (internal/sim/container) drawn into a pixels.Canvas. A ribbed shipping
// container, lit along its top and shaded at its foot, with corner castings
// and door bars, slides along the bottom of the screen and hops over bushes
// on the sim's parabola. Its soft shadow on the ground shrinks and fades
// while it is in the air. The bushes are clusters of soft leaf discs at the
// sim's widths and smooth's heights, each with its own fixed shape, and the
// ground is a fine line with pebbles fixed to the world.
//
// The braille renderer of the same simulation is internal/smooth/container;
// it takes over, continuing the same world, when pixels cannot be shown.
package container

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/pixel/art"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	containersim "github.com/v4run/tcal/internal/sim/container"
	smoothcontainer "github.com/v4run/tcal/internal/smooth/container"
)

var (
	_ pixels.Scene      = (*Scene)(nil)
	_ pixels.Fallbacker = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
)

// Scene is the side-scroller painted in pixels. It owns its simulation and
// steps it once per Step.
type Scene struct {
	sim *containersim.Sim
	pts [][2]float64 // a scratch outline, reused per shape
}

// New returns a w×h scene that draws randomness from rng, exactly as smooth
// container's New would.
func New(w, h int, rng *rand.Rand) *Scene {
	return &Scene{sim: containersim.New(w, h, rng)}
}

// Sim returns the simulation the scene paints.
func (s *Scene) Sim() *containersim.Sim { return s.sim }

// Interval is the delay between Ticks.
func (s *Scene) Interval() time.Duration { return containersim.Step }

// Tick advances one interval.
func (s *Scene) Tick() { s.Step(containersim.Step) }

// Step scrolls the world by dt and flies or lands the container.
func (s *Scene) Step(dt time.Duration) { s.sim.Step(dt) }

// Resize changes the screen size without resetting the world.
func (s *Scene) Resize(w, h int) { s.sim.Resize(w, h) }

// Painting reports that the scene always paints pixels.
func (s *Scene) Painting() bool { return true }

// Smooth returns a braille renderer that owns the simulation from here on,
// so the same world keeps scrolling. This scene must not be stepped again.
func (s *Scene) Smooth() scene.Scene {
	sm := smoothcontainer.NewFrom(s.sim)
	sm.Own()
	return sm
}

// Glyph returns 0: the scene paints instead.
func (s *Scene) Glyph(int, int, scene.Box) rune { return 0 }

// RGB returns zero: the scene paints instead.
func (s *Scene) RGB(int, int, scene.Box) scene.RGB { return scene.RGB{} }

// The palette. containerCol, bushCol and groundCol are smooth container's
// (unexported there); the rest shade them.
var (
	containerCol = scene.RGB{R: 175, G: 80, B: 65}
	bushCol      = scene.RGB{R: 95, G: 140, B: 85}
	groundCol    = scene.RGB{R: 140, G: 130, B: 110}

	white     = scene.RGB{R: 255, G: 255, B: 255}
	shadowCol = scene.RGB{R: 20, G: 18, B: 16}
	ironCol   = scene.RGB{R: 70, G: 62, B: 58} // corner castings, door bars
	leafDark  = scene.RGB{R: 52, G: 92, B: 50}
	leafLight = scene.RGB{R: 150, G: 190, B: 120}
)

// bushHeights are the dot heights of smooth's bush shapes, by Bush.Shape;
// the widths are the sim's.
var bushHeights = [containersim.Shapes]int{3, 4, 5, 5}

// Paint draws the frame onto c. It only draws: the caller clears c first.
// Like smooth's Glyph, it hides the whole strip on a screen narrower than
// MinWidth or when the calendar box b reaches the strip.
func (s *Scene) Paint(c *pixels.Canvas, b scene.Box) {
	w, h := s.sim.Size()
	pw, ph := c.Size()
	if w < containersim.MinWidth || b.Y1 >= h-containersim.Height || pw == 0 || ph == 0 {
		return
	}
	cw, ch := c.Cell()
	top := float64(h-containersim.Height) * ch

	s.paintGround(c, w, top, cw, ch)
	s.paintShadow(c, top, cw, ch)
	for _, bush := range s.sim.Bushes() {
		left := float64(bush.X) - s.sim.Offset()
		if left > float64(w*2) {
			break
		}
		s.paintBush(c, bush, left, top, cw, ch)
	}
	s.paintContainer(c, top, cw, ch)
}

// rect fills the strip dot rectangle [x0, x1]×[y0, y1].
func (s *Scene) rect(c *pixels.Canvas, top, cw, ch, x0, y0, x1, y1 float64, col scene.RGB, a float64) {
	X0, X1 := x0*cw/2, x1*cw/2
	Y0, Y1 := top+y0*ch/4, top+y1*ch/4
	s.pts = append(s.pts[:0], [2]float64{X0, Y0}, [2]float64{X1, Y0}, [2]float64{X1, Y1}, [2]float64{X0, Y1})
	c.Polygon(s.pts, col, a)
}

// paintGround draws the ground line, shaded below, and pebbles fixed to the
// world where smooth puts them.
func (s *Scene) paintGround(c *pixels.Canvas, w int, top, cw, ch float64) {
	x1 := float64(w) * cw
	gy := top + (containersim.GroundRow+0.5)*ch/4
	c.Line(0, gy+0.35*ch/4, x1, gy+0.35*ch/4, max(0.5, ch/40), art.Scale(groundCol, 0.6), 0.8)
	c.Line(0, gy, x1, gy, max(0.6, ch/28), groundCol, 1)
	c.Line(0, gy-0.3*ch/4, x1, gy-0.3*ch/4, max(0.4, ch/60), art.Lerp(groundCol, white, 0.35), 0.7)
	offset := s.sim.Offset()
	first := int(math.Floor(offset))
	d := min(cw/2, ch/4)
	for wx := first; wx <= first+w*2; wx++ {
		h := hash(wx)
		if h%11 != 0 {
			continue
		}
		x := (float64(wx) - offset + 0.5) * cw / 2
		y := top + (float64(containersim.GroundRow+1+int(h>>8)%2)+0.5)*ch/4
		r := d * (0.35 + 0.2*float64(h>>12%4)/3)
		c.Ellipse(x, y, r*1.3, r, 0, art.Scale(groundCol, 0.8), 0.9)
		c.Disc(x-0.3*r, y-0.35*r, r*0.45, art.Lerp(groundCol, white, 0.3), 0.8)
	}
}

// paintShadow draws the container's soft shadow on the ground: as wide as
// the container at rest, narrower and fainter the higher it flies.
func (s *Scene) paintShadow(c *pixels.Canvas, top, cw, ch float64) {
	k := 1 - s.sim.Lift()/containersim.JumpH // 1 at rest, 0 at the peak
	x := (containersim.SpriteX + containersim.SpriteW/2.0) * cw / 2
	y := top + (containersim.GroundRow+0.55)*ch/4
	rx := (containersim.SpriteW/2.0 + 1) * (0.45 + 0.55*k) * cw / 2
	ry := (0.6 + 0.4*k) * ch / 4
	a := 0.25 + 0.35*k
	c.Ellipse(x, y, rx, ry, 0, shadowCol, a*0.5)
	c.Ellipse(x, y, rx*0.8, ry*0.75, 0, shadowCol, a*0.6)
}

// paintContainer draws the container: its paint with a lit top rail and a
// shaded foot, corrugation ribs on smooth's columns, end posts, door bars
// at the rear and corner castings.
func (s *Scene) paintContainer(c *pixels.Canvas, top, cw, ch float64) {
	const x0, x1 = float64(containersim.SpriteX), float64(containersim.SpriteX + containersim.SpriteW)
	y0 := containersim.RestTop - s.sim.Lift()
	y1 := y0 + containersim.SpriteH
	thin := max(0.5, 0.07*cw)
	at := func(x, y float64) (float64, float64) { return x * cw / 2, top + y*ch/4 }
	line := func(xa, ya, xb, yb, r float64, col scene.RGB, a float64) {
		p, q := [2]float64{}, [2]float64{}
		p[0], p[1] = at(xa, ya)
		q[0], q[1] = at(xb, yb)
		c.Line(p[0], p[1], q[0], q[1], r, col, a)
	}

	// The body, lit above and shaded below in soft bands.
	s.rect(c, top, cw, ch, x0, y0, x1, y1, containerCol, 1)
	s.rect(c, top, cw, ch, x0, y0, x1, y0+3, art.Lerp(containerCol, white, 0.12), 0.8)
	s.rect(c, top, cw, ch, x0, y1-3.5, x1, y1, art.Scale(containerCol, 0.85), 0.8)
	s.rect(c, top, cw, ch, x0, y1-1.6, x1, y1, art.Scale(containerCol, 0.75), 0.8)

	// The ribs: a shaded groove with a lit edge beside it, on every other
	// dot column as smooth's.
	for dx := 2; dx < containersim.SpriteW-1; dx += 2 {
		x := x0 + float64(dx) + 0.5
		line(x, y0+1.1, x, y1-1.1, thin*1.2, art.Scale(containerCol, 0.7), 0.9)
		line(x+0.45, y0+1.1, x+0.45, y1-1.1, thin*0.8, art.Lerp(containerCol, white, 0.22), 0.7)
	}

	// The rails top and bottom, and the end posts.
	s.rect(c, top, cw, ch, x0, y0, x1, y0+0.9, art.Lerp(containerCol, white, 0.32), 1)
	s.rect(c, top, cw, ch, x0, y1-0.9, x1, y1, art.Scale(containerCol, 0.6), 1)
	for _, x := range []float64{x0, x1 - 1} {
		s.rect(c, top, cw, ch, x, y0, x+1, y1, art.Scale(containerCol, 0.78), 1)
		line(x+0.2, y0+0.9, x+0.2, y1-0.9, thin*0.8, art.Lerp(containerCol, white, 0.2), 0.7)
	}

	// The doors at the rear: two locking bars with handles.
	for _, x := range []float64{x0 + 2.4, x0 + 4.4} {
		line(x, y0+1.2, x, y1-1.2, thin*1.3, ironCol, 0.95)
		line(x, y0+5.2, x+0.9, y0+5.6, thin*1.1, ironCol, 0.95)
	}

	// Corner castings.
	for _, x := range []float64{x0, x1 - 1.3} {
		for _, y := range []float64{y0, y1 - 0.9} {
			s.rect(c, top, cw, ch, x, y, x+1.3, y+0.9, ironCol, 1)
		}
	}
}

// paintBush draws bush b, its left edge at screen dot column left, as a
// cluster of soft leaf discs filling smooth's shape: dark leaves at the
// back and foot, brighter ones over them, and a few lit leaf tips on top.
// Its layout comes from a hash of its world column, so it never changes.
func (s *Scene) paintBush(c *pixels.Canvas, b containersim.Bush, left, top, cw, ch float64) {
	bw := float64(containersim.BushWidth(b.Shape))
	bh := float64(bushHeights[b.Shape])
	ground := float64(containersim.GroundRow)
	d := min(cw/2, ch/4) // a dot, in pixels
	at := func(x, y float64) (float64, float64) { return (left + x) * cw / 2, top + y*ch/4 }
	n := int(bw) + 2
	seed := uint32(b.X)*0x85EBCA6B ^ uint32(b.Shape)

	// dome is the bush's height above the ground at x, in dots.
	dome := func(x float64) float64 {
		u := (x - bw/2) / (bw / 2)
		return bh * math.Sqrt(max(0, 1-0.75*u*u))
	}
	for pass := range 3 {
		for i := range n {
			h := hash(int(seed) + i*7919 + pass*104729)
			f1 := float64(h&0xff) / 255
			f2 := float64(h>>8&0xff) / 255
			f3 := float64(h>>16&0xff) / 255
			x := bw * (0.12 + 0.76*(float64(i)+f1)/float64(n))
			r := 1.0 + 0.45*f3
			hgt := dome(x)
			var y float64
			var col scene.RGB
			var a float64
			switch pass {
			case 0: // the back and foot, dark and broad
				r *= 1.15
				y = ground - r*0.9 - f2*max(0, hgt-2.2*r)
				col, a = art.Lerp(leafDark, bushCol, 0.3*f3), 0.95
			case 1: // the body, upper leaves brighter
				y = ground - r - (0.3+0.7*f2)*max(0, hgt-2*r)
				up := (ground - y) / bh
				col, a = art.Lerp(bushCol, leafLight, 0.35*up+0.15*f3), 0.9
				r *= 0.9
			case 2: // lit leaf tips along the top
				r *= 0.45
				y = ground - hgt + r*1.2 + f2*0.8
				col, a = art.Lerp(bushCol, leafLight, 0.6+0.3*f3), 0.85
			}
			px, py := at(x, y)
			c.Disc(px, py, r*d, col, a)
		}
	}
}

// hash scrambles an integer into a pseudo-random value, as smooth's does.
func hash(a int) uint32 {
	k := uint32(a) * 0x9E3779B1
	k ^= k >> 15
	k *= 0x2C1B3C6D
	k ^= k >> 12
	return k
}
