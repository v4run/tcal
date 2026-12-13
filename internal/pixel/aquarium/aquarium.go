// Package aquarium is the pixel fish tank: the aquarium simulation
// (internal/sim/aquarium) drawn into a pixels.Canvas. Fish are real fish
// shapes, a tapered body with a forked tail, a dorsal, belly and side fin
// and an eye, at the sim's sizes, colours, direction and bob, mirrored when
// they turn. Bubbles are small rings with a highlight that grow as they rise
// and burst into droplets at the surface. Seaweed is swaying tapered strands
// with leaves. Faint light shafts fall from the surface and slowly drift.
//
// The braille renderer of the same simulation is internal/smooth/aquarium;
// it takes over, continuing the same fish, when pixels cannot be shown.
package aquarium

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/pixel/art"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	aquariumsim "github.com/v4run/tcal/internal/sim/aquarium"
	smoothaquarium "github.com/v4run/tcal/internal/smooth/aquarium"
)

var (
	_ pixels.Scene      = (*Scene)(nil)
	_ pixels.Fallbacker = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
)

// Scene is the fish tank painted in pixels. It owns its simulation and
// steps it once per Step.
type Scene struct {
	sim *aquariumsim.Sim
	pts [][2]float64 // a scratch outline, reused per shape
}

// New returns a w×h scene that draws randomness from rng, exactly as smooth
// aquarium's New would.
func New(w, h int, rng *rand.Rand) *Scene {
	return &Scene{sim: aquariumsim.New(w, h, rng)}
}

// Sim returns the simulation the scene paints.
func (s *Scene) Sim() *aquariumsim.Sim { return s.sim }

// Interval is the delay between Ticks.
func (s *Scene) Interval() time.Duration { return aquariumsim.Step }

// Tick advances one interval.
func (s *Scene) Tick() { s.Step(aquariumsim.Step) }

// Step moves fish and bubbles and sways the seaweed by dt.
func (s *Scene) Step(dt time.Duration) { s.sim.Step(dt) }

// Resize changes the screen size: fish that still fit keep swimming, the
// population follows the new area, stray bubbles go and seaweed is
// replanted.
func (s *Scene) Resize(w, h int) { s.sim.Resize(w, h) }

// Painting reports that the scene always paints pixels.
func (s *Scene) Painting() bool { return true }

// Smooth returns a braille renderer that owns the simulation from here on,
// so the same fish keep swimming. This scene must not be stepped again.
func (s *Scene) Smooth() scene.Scene {
	sm := smoothaquarium.NewFrom(s.sim)
	sm.Own()
	return sm
}

// Glyph returns 0: the scene paints instead.
func (s *Scene) Glyph(int, int, scene.Box) rune { return 0 }

// RGB returns zero: the scene paints instead.
func (s *Scene) RGB(int, int, scene.Box) scene.RGB { return scene.RGB{} }

// The palette. fishCols, bubbleCol and weedCol are smooth aquarium's
// (unexported there); the rest shade them.
var (
	fishCols = []scene.RGB{
		{R: 210, G: 165, B: 80},
		{R: 205, G: 120, B: 95},
		{R: 180, G: 120, B: 160},
	}
	bubbleCol = scene.RGB{R: 150, G: 195, B: 215}
	weedCol   = scene.RGB{R: 80, G: 145, B: 95}

	bellyCol  = scene.RGB{R: 245, G: 232, B: 205} // the light a fish's belly leans to
	eyeCol    = scene.RGB{R: 25, G: 25, B: 35}
	glintCol  = scene.RGB{R: 240, G: 248, B: 252} // eye and bubble highlights
	weedDeep  = scene.RGB{R: 40, G: 90, B: 60}    // a strand's base
	weedTip   = scene.RGB{R: 135, G: 185, B: 110} // and its tip
	shaftCol  = scene.RGB{R: 190, G: 225, B: 235}
	bubbleRim = scene.RGB{R: 190, G: 225, B: 240}
)

// Fish proportions, as fractions of the sprite's box: u runs from the tail
// end (0) to the nose (1), v from the top (0) to the bottom (1).
const (
	peduncle = 0.30 // where the tail meets the body
	widest   = 0.62 // where the body is deepest; the nose is round beyond it
	bodyHH   = 0.36 // the body's half-height at its deepest
	waist    = 0.28 // the half-height at the peduncle, as a share of bodyHH
	bodyPts  = 8    // outline points along each side
)

// The look. Sizes are in cell widths unless named otherwise, so they keep
// their look at any pixels per cell.
const (
	finShade  = 0.72 // fins and tail are the body colour scaled by this
	backShade = 0.8  // and the back
	shadeA    = 0.55 // the back's and belly's opacity over the body
	bellyMix  = 0.4  // how far the belly leans toward bellyCol

	bubbleMinR = 0.1  // a bubble's radius on the floor
	bubbleMaxR = 0.38 // and at the surface
	bubbleFill = 0.18 // a bubble's inside opacity
	dropR      = 0.07 // a burst droplet's radius

	weedBaseR = 0.24 // a strand's half-width at its base
	weedTipR  = 0.05 // and at its tip
	leafL     = 0.6  // a leaf's half-length
	leafW     = 0.16 // and half-width

	colsPerShaft = 40   // screen columns per light shaft
	shaftA       = 0.14 // a shaft's opacity at the surface, at its middle
	shaftW       = 1.2  // a shaft's least half-width at the surface
	shaftSlant   = 0.3  // pixels across per pixel down
	shaftDrift   = 3.0  // columns a shaft drifts either side
)

// Paint draws the frame onto c. It only draws: the caller clears c first.
// The tank ignores the calendar box, as smooth aquarium does; the
// pipeline's mask keeps it clear.
func (s *Scene) Paint(c *pixels.Canvas, _ scene.Box) {
	w, h := s.sim.Size()
	pw, ph := c.Size()
	if w == 0 || h == 0 || pw == 0 || ph == 0 {
		return
	}
	cw, ch := c.Cell()
	t := s.sim.T()
	s.paintShafts(c, w, h, t, cw, ch)
	for _, wd := range s.sim.Weeds() {
		paintWeed(c, wd, h, t, cw, ch)
	}
	for _, b := range s.sim.Bubbles() {
		paintBubble(c, b, h, cw, ch)
	}
	for _, f := range s.sim.Fish() {
		s.paintFish(c, f, t, cw, ch)
	}
}

// paintShafts draws the light falling from the surface: soft slanting
// beams that widen and fade with depth, drift slowly and shimmer. Each is a
// few soft glows down a slanting line, which sum to one smooth beam; glows
// cost a fraction of what filled shapes do over the same area.
func (s *Scene) paintShafts(c *pixels.Canvas, w, h int, t, cw, ch float64) {
	n := max(1, (w+colsPerShaft/2)/colsPerShaft)
	span := float64(w) / float64(n)
	for i := range n {
		h1, h2, h3 := hash(i, 1), hash(i, 2), hash(i, 3)
		x := ((float64(i)+0.5+(h1-0.5)*0.6)*span +
			shaftDrift*math.Sin(2*math.Pi*t/(40+20*h2)+2*math.Pi*h3)) * cw
		hw := (shaftW + shaftW*h2) * cw // half-width at the surface
		depth := float64(h) * ch * (0.45 + 0.3*h3)
		a := shaftA * (0.75 + 0.25*math.Sin(2*math.Pi*t/(7+5*h1)+2*math.Pi*h2))
		for _, g := range shaftGlows {
			y := g.at * depth
			c.Glow(x+shaftSlant*y, y, g.w*hw, g.reach*depth, shaftCol, g.a*a)
		}
	}
}

// shaftGlows are the glows a light shaft is made of, down its slanting
// line: each centred at a share at of its depth, g.w times its surface
// half-width across, reaching a share reach of its depth up and down, at a
// share a of its opacity.
var shaftGlows = [...]struct{ at, w, reach, a float64 }{
	{0, 1.4, 0.6, 1},
	{0.25, 2, 0.5, 0.5},
	{0.5, 2.6, 0.45, 0.3},
}

// paintWeed draws a seaweed strand through the points smooth draws it at, a
// dot apart: thick and dark at its root, thin and light at its tip, with a
// leaf on alternate sides each row.
func paintWeed(c *pixels.Canvas, wd aquariumsim.Weed, h int, t, cw, ch float64) {
	n := wd.H * 4
	if n == 0 {
		return
	}
	floor := h*4 - 1
	at := func(i int) (x, y float64) {
		frac := float64(i) / float64(n)
		xc := float64(wd.X) + 0.5 + aquariumsim.SwayAmp*frac*math.Sin(2*math.Pi*t/aquariumsim.SwayPeriod+wd.Phase-float64(i)*0.15)
		return xc * cw, (float64(floor-i) + 0.5) * ch / 4
	}
	x0, y0 := at(0)
	y0 += ch / 8 // root it on the floor
	for i := range n {
		x1, y1 := at(i + 1)
		frac := (float64(i) + 0.5) / float64(n)
		r := (weedBaseR + (weedTipR-weedBaseR)*frac) * cw
		c.Line(x0, y0, x1, y1, r, art.Lerp(weedDeep, weedTip, frac*0.6+0.2), 1)
		if i%4 == 2 && i < n-1 {
			side := 1.0
			if (i/4)%2 == 1 {
				side = -1
			}
			l := leafL * cw * (1 - 0.4*frac)
			c.Ellipse(x1+side*l*0.8, y1-l*0.35, l, leafW*cw, -side*0.45, art.Lerp(weedCol, weedTip, frac), 1)
		}
		x0, y0 = x1, y1
	}
}

// paintBubble draws a bubble that grows as it rises, a speck near the floor
// to a ring with a highlight near the surface, or the droplets of its burst
// once it pops.
func paintBubble(c *pixels.Canvas, b aquariumsim.Bubble, h int, cw, ch float64) {
	x, y := (b.X+0.25)*cw, (b.Y+0.125)*ch
	if b.Popped > 0 {
		k := min(b.Popped/aquariumsim.PopLife, 1)
		rr := bubbleMaxR * cw * (1 + 1.5*k)
		for j := range 6 {
			ang := math.Pi * (float64(j)/5 - 0.05) // a spray along the surface and below
			c.Disc(x+rr*math.Cos(ang), y+0.6*rr*math.Sin(ang), dropR*cw, bubbleRim, 1-k)
		}
		return
	}
	rise := min(max(1-b.Y/float64(h), 0), 1)
	r := (bubbleMinR + (bubbleMaxR-bubbleMinR)*rise) * cw
	if r < 1.5 {
		c.Disc(x, y, max(r, 0.6), bubbleRim, 1)
		return
	}
	c.Disc(x, y, r, bubbleCol, bubbleFill)
	const segs = 14
	lw := max(0.5, 0.14*r)
	for j := range segs {
		a0, a1 := 2*math.Pi*float64(j)/segs, 2*math.Pi*float64(j+1)/segs
		c.Line(x+r*math.Cos(a0), y+r*math.Sin(a0), x+r*math.Cos(a1), y+r*math.Sin(a1), lw, bubbleRim, 1)
	}
	c.Disc(x-0.4*r, y-0.4*r, max(0.6, 0.25*r), glintCol, 0.95)
}

// halfHeight is the fish body's half-height, as a share of the box's
// height, at u: tapering from the peduncle to the deepest point, then round
// to the nose.
func halfHeight(u float64) float64 {
	if u >= widest {
		q := (u - widest) / (1 - widest)
		return bodyHH * math.Sqrt(max(1-q*q, 0))
	}
	q := min(max((u-peduncle)/(widest-peduncle), 0), 1)
	q = q * q * (3 - 2*q)
	return bodyHH * (waist + (1-waist)*math.Sqrt(q))
}

// fishPen maps a fish's (u, v) box coordinates to pixels, mirrored for a
// fish swimming left.
type fishPen struct {
	x0, y0, w, h float64
	dir          int
}

func (p fishPen) at(u, v float64) [2]float64 {
	if p.dir < 0 {
		u = 1 - u
	}
	return [2]float64{p.x0 + u*p.w, p.y0 + v*p.h}
}

// paintFish draws fish f at its bobbed depth: the tail and fins behind, the
// body shaded dark along the back and light along the belly, a gill line
// and an eye near the nose.
func (s *Scene) paintFish(c *pixels.Canvas, f aquariumsim.Fish, t, cw, ch float64) {
	y := f.Base + aquariumsim.BobAmp*math.Sin(2*math.Pi*t/f.Period+f.Phase)
	p := fishPen{
		x0: f.X * cw, y0: y * ch,
		w:   float64(aquariumsim.ShapeWidth(f.Shape)) / 2 * cw,
		h:   float64(aquariumsim.ShapeHeight(f.Shape)) / 4 * ch,
		dir: f.Dir,
	}
	col := fishCols[f.Hue%len(fishCols)]
	fin := art.Scale(col, finShade)

	// The forked tail, its tips at the box's corners.
	s.shape(c, fin, 1, p,
		[2]float64{peduncle + 0.05, 0.5 - bodyHH*waist},
		[2]float64{0.0, 0.03},
		[2]float64{0.11, 0.5},
		[2]float64{0.0, 0.97},
		[2]float64{peduncle + 0.05, 0.5 + bodyHH*waist})
	// The dorsal fin, swept back, and the belly fin.
	s.shape(c, fin, 1, p,
		[2]float64{0.42, 0.5 - halfHeight(0.42) + 0.04},
		[2]float64{0.5, 0.02},
		[2]float64{0.74, 0.5 - halfHeight(0.74) + 0.04})
	s.shape(c, fin, 1, p,
		[2]float64{0.44, 0.5 + halfHeight(0.44) - 0.04},
		[2]float64{0.42, 0.98},
		[2]float64{0.6, 0.5 + halfHeight(0.6) - 0.04})

	// The body, then its back and belly as bands within it.
	s.band(c, p, col, 1, -1, 1)
	s.band(c, p, art.Scale(col, backShade), shadeA, -1, -0.45)
	s.band(c, p, art.Lerp(col, bellyCol, bellyMix), shadeA, 0.3, 1)

	// The side fin, a gill line and the eye.
	pf := p.at(0.6, 0.6)
	ang := 0.5
	if f.Dir < 0 {
		ang = -ang
	}
	c.Ellipse(pf[0], pf[1], 0.09*p.w, 0.08*p.h, ang, fin, 0.8)
	g0, g1, g2 := p.at(0.75, 0.5-0.6*halfHeight(0.75)), p.at(0.72, 0.5), p.at(0.75, 0.5+0.6*halfHeight(0.75))
	lw := max(0.4, 0.03*p.h)
	gill := art.Scale(col, 0.65)
	c.Line(g0[0], g0[1], g1[0], g1[1], lw, gill, 0.6)
	c.Line(g1[0], g1[1], g2[0], g2[1], lw, gill, 0.6)
	er := max(0.8, 0.085*p.h)
	e := p.at(0.86, 0.43)
	c.Disc(e[0], e[1], er, eyeCol, 1)
	c.Disc(e[0]-0.3*er*float64(-f.Dir), e[1]-0.3*er, max(0.4, 0.35*er), glintCol, 0.9)
}

// shape fills the polygon through the (u, v) points with col.
func (s *Scene) shape(c *pixels.Canvas, col scene.RGB, a float64, p fishPen, uv ...[2]float64) {
	s.pts = s.pts[:0]
	for _, q := range uv {
		s.pts = append(s.pts, p.at(q[0], q[1]))
	}
	c.Polygon(s.pts, col, a)
}

// band fills the part of the fish body between lo and hi, each a share of
// its half-height from -1 (the back) to 1 (the belly), with col.
func (s *Scene) band(c *pixels.Canvas, p fishPen, col scene.RGB, a, lo, hi float64) {
	s.pts = s.pts[:0]
	u := func(i int) float64 { return peduncle + (1-peduncle)*float64(i)/bodyPts }
	for i := 0; i <= bodyPts; i++ {
		s.pts = append(s.pts, p.at(u(i), 0.5+lo*halfHeight(u(i))))
	}
	for i := bodyPts; i >= 0; i-- {
		s.pts = append(s.pts, p.at(u(i), 0.5+hi*halfHeight(u(i))))
	}
	c.Polygon(s.pts, col, a)
}

// hash is a fixed pseudo-random number in [0, 1) for (i, j).
func hash(i, j int) float64 {
	z := uint64(i)*0x9e3779b97f4a7c15 ^ uint64(j)*0xbf58476d1ce4e5b9 ^ 0xa9a41a8
	z ^= z >> 30
	z *= 0xbf58476d1ce4e5b9
	z ^= z >> 27
	z *= 0x94d049bb133111eb
	z ^= z >> 31
	return float64(z>>11) / (1 << 53)
}
