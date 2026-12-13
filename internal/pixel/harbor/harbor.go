// Package harbor is the pixel harbour: the harbour simulation
// (internal/sim/harbor) drawn into a pixels.Canvas. Container ships are real
// shapes, a shaded hull with a raked bow and a dark boot-top, a deck edge,
// the sim's containers stacked on deck in its paints with ribs and lit
// tops, a white bridge with windows and a raked funnel, at the sim's sizes
// and positions, mirrored for a ship sailing left. They float on a
// shimmering water line with foam glints, over soft, broken reflections of
// their hulls.
//
// The braille renderer of the same simulation is internal/smooth/harbor; it
// takes over, continuing the same ships, when pixels cannot be shown.
package harbor

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/pixel/art"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	harborsim "github.com/v4run/tcal/internal/sim/harbor"
	smoothharbor "github.com/v4run/tcal/internal/smooth/harbor"
)

var (
	_ pixels.Scene      = (*Scene)(nil)
	_ pixels.Fallbacker = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
)

// Scene is the harbour painted in pixels. It owns its simulation and steps
// it once per Step.
type Scene struct {
	sim *harborsim.Sim
	pts [][2]float64 // a scratch outline, reused per shape
}

// New returns a w×h scene that draws randomness from rng, exactly as smooth
// harbor's New would.
func New(w, h int, rng *rand.Rand) *Scene {
	return &Scene{sim: harborsim.New(w, h, rng)}
}

// Sim returns the simulation the scene paints.
func (s *Scene) Sim() *harborsim.Sim { return s.sim }

// Interval is the delay between Ticks.
func (s *Scene) Interval() time.Duration { return harborsim.Step }

// Tick advances one interval.
func (s *Scene) Tick() { s.Step(harborsim.Step) }

// Step advances the ships and the water by dt.
func (s *Scene) Step(dt time.Duration) { s.sim.Step(dt) }

// Resize changes the screen size, dropping ships now off screen.
func (s *Scene) Resize(w, h int) { s.sim.Resize(w, h) }

// Painting reports that the scene always paints pixels.
func (s *Scene) Painting() bool { return true }

// Smooth returns a braille renderer that owns the simulation from here on,
// so the same ships keep sailing. This scene must not be stepped again.
func (s *Scene) Smooth() scene.Scene {
	sm := smoothharbor.NewFrom(s.sim)
	sm.Own()
	return sm
}

// Glyph returns 0: the scene paints instead.
func (s *Scene) Glyph(int, int, scene.Box) rune { return 0 }

// RGB returns zero: the scene paints instead.
func (s *Scene) RGB(int, int, scene.Box) scene.RGB { return scene.RGB{} }

// The palette. hullCol, sailCol, waterCol, bigCol and boxCols are smooth
// harbor's (unexported there); the rest shade them.
var (
	hullCol  = scene.RGB{R: 150, G: 110, B: 80}
	sailCol  = scene.RGB{R: 220, G: 220, B: 215}
	waterCol = scene.RGB{R: 80, G: 120, B: 170}
	bigCol   = scene.RGB{R: 175, G: 80, B: 65}
	boxCols  = [harborsim.Paints]scene.RGB{
		{R: 170, G: 85, B: 70},
		{R: 190, G: 150, B: 80},
		{R: 90, G: 125, B: 160},
		{R: 105, G: 145, B: 100},
		{R: 110, G: 150, B: 150},
		{R: 145, G: 105, B: 135},
	}

	white     = scene.RGB{R: 255, G: 255, B: 255}
	bootCol   = scene.RGB{R: 120, G: 52, B: 44}   // the hull below its load line
	deckCol   = scene.RGB{R: 205, G: 200, B: 190} // the deck edge
	glassCol  = scene.RGB{R: 40, G: 58, B: 80}    // bridge windows
	funnelCol = scene.RGB{R: 185, G: 75, B: 60}
	capCol    = scene.RGB{R: 38, G: 38, B: 42} // the funnel's sooty top
	deepCol   = scene.RGB{R: 45, G: 75, B: 120}
	foamCol   = scene.RGB{R: 205, G: 228, B: 242}
)

// The ship, in the strip's dots (2 per column, 4 per row), right-facing:
// smooth's bridge and hull rows, and the hull's outline points.
const (
	deckRow   = harborsim.DeckRow
	bridgeX   = 4 // the bridge's left wall
	bridgeW   = 6
	keelY     = 21.2 // the hull's bottom, just in the water
	sternKnee = 17.0 // where the stern starts to curve in
	sternRake = 2.8  // how far in the stern is at the keel
	bowFlare  = 0.4  // how far the bow juts past the ship's width at the deck
	bowRake   = 11.0 // how far in the bow is at the keel, from the ship's width
	bootTop   = 18.2 // where the boot-top starts
)

// The water, in the strip's dots and smooth's timing.
const (
	waterLine  = 21.0                          // smooth's ripple crest
	waterSpeed = 1 / (15 * 0.05)               // columns per second, smooth's drift
	rippleLen  = 6.0                           // dots per ripple
	rippleAmp  = 0.45                          // dots either side
	glintTime  = 0.4                           // seconds a glint lasts
	stripDots  = float64(harborsim.Height * 4) // the strip's height
	reflTop    = waterLine + 0.3               // where reflections start
	reflSlices = 5                             // bands a reflection breaks into
	reflDash   = 3.0                           // dots per reflection dash
	reflA      = 0.6                           // a reflection's opacity at the line
)

// Paint draws the frame onto c. It only draws: the caller clears c first.
// Like smooth's Glyph, it hides the whole strip on a screen narrower than
// MinWidth or when the calendar box b reaches the strip.
func (s *Scene) Paint(c *pixels.Canvas, b scene.Box) {
	w, h := s.sim.Size()
	pw, ph := c.Size()
	if w < harborsim.MinWidth || b.Y1 >= h-harborsim.Height || pw == 0 || ph == 0 {
		return
	}
	cw, ch := c.Cell()
	top := float64(h-harborsim.Height) * ch
	t := s.sim.T()
	ships := s.sim.Ships()

	s.paintWater(c, w, top, t, cw, ch)
	for _, sh := range ships {
		s.paintReflection(c, sh, top, t, cw, ch)
	}
	for _, sh := range ships {
		s.paintShip(c, sh, top, cw, ch)
	}
	paintRipple(c, w, top, t, cw, ch)
}

// pen maps a ship's dots, right-facing, to pixels, mirrored for a ship
// sailing left.
type pen struct {
	x0, top, cw, ch, w float64
	dir                int
}

func (p pen) at(x, y float64) [2]float64 {
	if p.dir < 0 {
		x = p.w - x
	}
	return [2]float64{p.x0 + x*p.cw/2, p.top + y*p.ch/4}
}

func newPen(sh *harborsim.Ship, top, cw, ch float64) pen {
	return pen{x0: sh.X * cw, top: top, cw: cw, ch: ch, w: float64(sh.W), dir: sh.Dir}
}

// poly fills the polygon through the ship's dot points.
func (s *Scene) poly(c *pixels.Canvas, p pen, col scene.RGB, a float64, xy ...[2]float64) {
	s.pts = s.pts[:0]
	for _, q := range xy {
		s.pts = append(s.pts, p.at(q[0], q[1]))
	}
	c.Polygon(s.pts, col, a)
}

// rect fills the dot rectangle [x0, x1]×[y0, y1].
func (s *Scene) rect(c *pixels.Canvas, p pen, x0, y0, x1, y1 float64, col scene.RGB, a float64) {
	s.poly(c, p, col, a, [2]float64{x0, y0}, [2]float64{x1, y0}, [2]float64{x1, y1}, [2]float64{x0, y1})
}

// hullSpan is the hull's left and right edge, in dots, at dot row y.
func hullSpan(w, y float64) (l, r float64) {
	if y > sternKnee {
		l = sternRake * (y - sternKnee) / (keelY - sternKnee)
	}
	r = w + bowFlare - (bowRake+bowFlare)*(y-deckRow)/(keelY-deckRow)
	return l, r
}

// hullBand fills the hull between dot rows y0 and y1.
func (s *Scene) hullBand(c *pixels.Canvas, p pen, y0, y1 float64, col scene.RGB, a float64) {
	l0, r0 := hullSpan(p.w, y0)
	l1, r1 := hullSpan(p.w, y1)
	if y0 < sternKnee && y1 > sternKnee {
		s.poly(c, p, col, a, [2]float64{l0, y0}, [2]float64{r0, y0}, [2]float64{r1, y1}, [2]float64{l1, y1}, [2]float64{0, sternKnee})
		return
	}
	s.poly(c, p, col, a, [2]float64{l0, y0}, [2]float64{r0, y0}, [2]float64{r1, y1}, [2]float64{l1, y1})
}

// paintShip draws sh: funnel and bridge at the stern, its containers on
// deck, then the hull over their feet.
func (s *Scene) paintShip(c *pixels.Canvas, sh *harborsim.Ship, top, cw, ch float64) {
	p := newPen(sh, top, cw, ch)
	thin := max(0.5, 0.06*cw)

	// The funnel, raked aft, with a sooty cap and a light band.
	s.poly(c, p, funnelCol, 1, [2]float64{0.9, 3.4}, [2]float64{3.1, 3.4}, [2]float64{3.7, deckRow}, [2]float64{1.1, deckRow})
	s.poly(c, p, capCol, 1, [2]float64{0.9, 3.4}, [2]float64{3.1, 3.4}, [2]float64{3.2, 4.8}, [2]float64{0.9, 4.8})
	s.poly(c, p, sailCol, 0.9, [2]float64{0.9, 6.2}, [2]float64{3.3, 6.2}, [2]float64{3.4, 7.2}, [2]float64{0.95, 7.2})

	// The bridge: a tower with deck lines, a row of windows and an
	// overhanging roof.
	s.rect(c, p, bridgeX, 1, bridgeX+bridgeW, deckRow, sailCol, 1)
	s.rect(c, p, bridgeX+bridgeW-1.2, 1, bridgeX+bridgeW, deckRow, art.Scale(sailCol, 0.85), 1)
	for _, y := range []float64{5.5, 8.5} {
		l, r := p.at(bridgeX+0.3, y), p.at(bridgeX+bridgeW-0.3, y)
		c.Line(l[0], l[1], r[0], r[1], thin, art.Scale(sailCol, 0.75), 0.8)
	}
	for x := bridgeX + 0.6; x < bridgeX+bridgeW-0.5; x += 1.7 {
		s.rect(c, p, x, 2.1, x+1.2, 3.7, glassCol, 1)
	}
	s.rect(c, p, bridgeX-1, 0, bridgeX+bridgeW+1, 1.1, art.Lerp(sailCol, white, 0.4), 1)

	for _, k := range sh.Cargo {
		s.paintContainer(c, p, k, thin)
	}

	// The hull: plating, a lit gunwale, a deck edge and a dark boot-top.
	s.hullBand(c, p, deckRow, keelY, hullCol, 1)
	s.hullBand(c, p, deckRow, deckRow+1.2, art.Lerp(hullCol, white, 0.25), 1)
	s.hullBand(c, p, deckRow+3.5, bootTop, art.Scale(hullCol, 0.85), 0.45)
	s.hullBand(c, p, bootTop, keelY, bootCol, 1)
	l, r := hullSpan(p.w, deckRow)
	a, b := p.at(l, deckRow+0.15), p.at(r, deckRow+0.15)
	c.Line(a[0], a[1], b[0], b[1], max(0.5, ch/40), deckCol, 1)
}

// paintContainer draws a container: its paint with a lit top, a shaded
// foot, corrugation ribs and door frames at its ends.
func (s *Scene) paintContainer(c *pixels.Canvas, p pen, k harborsim.Container, thin float64) {
	col := bigCol
	if k.Col != harborsim.BigCol {
		col = boxCols[k.Col]
	}
	x0, y0 := float64(k.X)+0.1, float64(k.Y)+0.12
	x1, y1 := float64(k.X+k.W)-0.1, float64(k.Y+k.H)-0.05
	s.rect(c, p, x0, y0, x1, y1, col, 1)
	s.rect(c, p, x0, y0, x1, y0+0.55, art.Lerp(col, white, 0.3), 1)
	s.rect(c, p, x0, y1-0.6, x1, y1, art.Scale(col, 0.72), 1)
	rib := art.Scale(col, 0.75)
	for x := x0 + 1.5; x < x1-1; x += 2 {
		a, b := p.at(x, y0+0.6), p.at(x, y1-0.6)
		c.Line(a[0], a[1], b[0], b[1], thin, rib, 0.85)
	}
	frame := art.Scale(col, 0.6)
	for _, x := range []float64{x0 + 0.35, x1 - 0.35} {
		a, b := p.at(x, y0+0.3), p.at(x, y1-0.1)
		c.Line(a[0], a[1], b[0], b[1], thin*1.4, frame, 1)
	}
}

// paintReflection draws sh's hull mirrored in the water below it: broken
// dashes, offset by the ripple, that fade with depth.
func (s *Scene) paintReflection(c *pixels.Canvas, sh *harborsim.Ship, top, t, cw, ch float64) {
	p := newPen(sh, top, cw, ch)
	id := shipID(sh)
	band := (stripDots - reflTop) / reflSlices
	phase := int(t / glintTime)
	for k := range reflSlices {
		y0 := reflTop + float64(k)*band
		y1 := y0 + band*0.8
		my := 2*keelY - (y0+y1)/2 - 1 // the hull row it mirrors
		l, r := hullSpan(p.w, min(my, keelY))
		col := art.Lerp(hullCol, waterCol, 0.3)
		if my > bootTop {
			col = art.Lerp(bootCol, waterCol, 0.3)
		}
		a := reflA * (1 - float64(k)/reflSlices*0.7)
		shift := 0.7 * math.Sin(2*math.Pi*(t*0.8+float64(k)*0.37))
		for x := l; x < r; x += reflDash {
			if hash(id*97+k, int(x)+31*phase) < 0.18 {
				continue
			}
			s.rect(c, p, x+shift, y0, min(x+reflDash-0.4, r)+shift, y1, col, a)
		}
	}
}

// paintWater draws the water under the line: a band that deepens and
// fades towards the bottom of the screen.
func (s *Scene) paintWater(c *pixels.Canvas, w int, top, t, cw, ch float64) {
	x1 := float64(w) * cw
	y := func(d float64) float64 { return top + d*ch/4 }
	mid := (waterLine + stripDots) / 2
	s.pts = append(s.pts[:0], [2]float64{0, y(waterLine)}, [2]float64{x1, y(waterLine)}, [2]float64{x1, y(mid)}, [2]float64{0, y(mid)})
	c.Polygon(s.pts, waterCol, 0.32)
	s.pts = append(s.pts[:0], [2]float64{0, y(mid)}, [2]float64{x1, y(mid)}, [2]float64{x1, y(stripDots)}, [2]float64{0, y(stripDots)})
	c.Polygon(s.pts, deepCol, 0.26)
}

// paintRipple draws the shimmering water line: a ripple drifting at
// smooth's speed, with foam glints that come and go where smooth's do.
func paintRipple(c *pixels.Canvas, w int, top, t, cw, ch float64) {
	drift := t * waterSpeed * 2 // dots
	y := func(dx float64) float64 {
		return top + (waterLine+0.5+rippleAmp*math.Sin(2*math.Pi*(dx+drift)/rippleLen))*ch/4
	}
	lw := max(0.6, ch/22)
	line := art.Lerp(waterCol, foamCol, 0.25)
	px, py := 0.0, y(0)
	for dx := 1; dx <= w*2; dx++ {
		nx, ny := float64(dx)*cw/2, y(float64(dx))
		c.Line(px, py, nx, ny, lw, line, 0.95)
		px, py = nx, ny
	}

	// Glints, at smooth's places, each swelling and fading over its life.
	shift := int(math.Floor(drift))
	glint := int(t / glintTime)
	life := math.Sin(math.Pi * (t/glintTime - float64(glint)))
	for dx := range w * 2 {
		var gy float64
		switch h := hashU(dx+shift, glint); {
		case h%23 == 0:
			gy = waterLine - 0.6
		case h%31 == 0:
			gy = waterLine + 2.3
		default:
			continue
		}
		x := (float64(dx) + 0.5) * cw / 2
		c.Ellipse(x, top+gy*ch/4, 0.45*cw, max(0.6, ch/28), 0, foamCol, 0.85*life)
	}
}

// shipID is a number fixed for sh's life, from its fixed cargo, so its
// reflection's dashes do not jump when the ships ahead of it leave.
func shipID(sh *harborsim.Ship) int {
	id := sh.W
	for _, k := range sh.Cargo {
		id = id*31 + k.X*7 + k.Y*3 + k.Col
	}
	return id
}

// hashU is smooth harbor's hash, so glints fall where smooth's do.
func hashU(a, b int) uint32 {
	k := uint32(a)*0x9E3779B1 ^ uint32(b)*0x85EBCA77
	k ^= k >> 15
	k *= 0x2C1B3C6D
	k ^= k >> 12
	return k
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
