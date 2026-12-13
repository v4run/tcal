// Package coast is the pixel coast: the coast simulation (internal/sim/coast)
// drawn into a pixels.Canvas along the bottom of the screen. A textured
// beach of grains slopes down into the sea, darker in a wet strip where the
// run-up has reached and running on under the water as a tinted sea floor.
// The sea is graded by depth under a lit surface line, with glints. Rocks
// are shaded outcrops, lit from the upper left and fading into the water.
// Swells carry curling foam crests, the wash climbs the sand as a thin
// sheet with a foamy front, and spray falls back as soft droplets. At New
// Year, fireworks go off over the sea, where smooth puts them, and their
// light falls on the water.
//
// The braille renderer of the same simulation is internal/smooth/coast; it
// takes over, continuing the same swells, when pixels cannot be shown.
package coast

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/pixel/art"
	"github.com/v4run/tcal/internal/pixel/fx"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	coastsim "github.com/v4run/tcal/internal/sim/coast"
	smoothcoast "github.com/v4run/tcal/internal/smooth/coast"
	"github.com/v4run/tcal/internal/smooth/eventart"
)

var (
	_ pixels.Scene      = (*Scene)(nil)
	_ pixels.Fallbacker = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
	_ scene.Clocked     = (*Scene)(nil)
)

// Scene is the coast painted in pixels. It owns its simulation and steps it
// once per Step.
type Scene struct {
	sim *coastsim.Sim

	// Per-frame scratch: the sea surface, the sand's surface and the
	// water's top as drawn, in dot rows, at each dot-column boundary; a
	// rock's softened tops; a reused outline; the bursts' light on the
	// water.
	surf, sand, water []float64
	tops              []float64
	pts               [][2]float64
	glows             []eventart.Glow

	// ground is the dry sand, its grains and the sea floor, which only
	// change with the canvas, the cell size or the layout: painted once
	// for groundKey and drawn each frame.
	ground    pixels.Canvas
	groundKey groundKey
	groundOK  bool
}

// groundKey is what the ground layer depends on.
type groundKey struct {
	pw, ph       int
	cw, ch, top  float64
	w, h         int
	shore, start float64
}

// New returns a w×h scene that draws randomness from rng, exactly as smooth
// coast's New would.
func New(w, h int, rng *rand.Rand) *Scene {
	return &Scene{sim: coastsim.New(w, h, rng)}
}

// Sim returns the simulation the scene paints.
func (s *Scene) Sim() *coastsim.Sim { return s.sim }

// Interval is the delay between Ticks.
func (s *Scene) Interval() time.Duration { return coastsim.Step }

// Tick advances one interval.
func (s *Scene) Tick() { s.Step(coastsim.Step) }

// Step advances the swells, the wash and the spray by dt.
func (s *Scene) Step(dt time.Duration) { s.sim.Step(dt) }

// Resize lays the coast out afresh for the new width.
func (s *Scene) Resize(w, h int) { s.sim.Resize(w, h) }

// EnableEvents turns on holiday events, including the birthday if non-nil.
func (s *Scene) EnableEvents(birthday *events.MonthDay) { s.sim.EnableEvents(birthday) }

// SetTime starts New Year fireworks over the sea while New Year is the
// active event at now, and stops them after.
func (s *Scene) SetTime(now, shown time.Time) { s.sim.SetTime(now, shown) }

// Painting reports that the scene always paints pixels: even the New Year
// fireworks are drawn here.
func (s *Scene) Painting() bool { return true }

// Smooth returns a braille renderer that owns the simulation from here on,
// so the same swells keep rolling in. This scene must not be stepped again.
func (s *Scene) Smooth() scene.Scene {
	sm := smoothcoast.NewFrom(s.sim)
	sm.Own()
	return sm
}

// Glyph returns 0: the scene paints instead.
func (s *Scene) Glyph(int, int, scene.Box) rune { return 0 }

// RGB returns zero: the scene paints instead.
func (s *Scene) RGB(int, int, scene.Box) scene.RGB { return scene.RGB{} }

// The palette. The first nine are smooth coast's (unexported there); the
// rest shade them.
var (
	surfCol  = scene.RGB{R: 95, G: 145, B: 195}
	seaCol   = scene.RGB{R: 55, G: 95, B: 145}
	deepCol  = scene.RGB{R: 40, G: 70, B: 115}
	sandCol  = scene.RGB{R: 185, G: 165, B: 120}
	wetCol   = scene.RGB{R: 125, G: 110, B: 85}
	rockCol  = scene.RGB{R: 105, G: 105, B: 112}
	edgeCol  = scene.RGB{R: 150, G: 150, B: 158}
	sprayCol = coastsim.SprayCol
	foamCol  = scene.RGB{R: 200, G: 215, B: 228}

	white    = scene.RGB{R: 255, G: 255, B: 255}
	litRock  = art.Lerp(rockCol, edgeCol, 0.45) // a rock's face toward the light
	darkRock = art.Scale(rockCol, 0.55)         // and away from it
	drySand  = art.Lerp(sandCol, white, 0.22)   // the sun on the dry crest
)

// The look, in the strip's dots (2 per column, 4 per row) and seconds.
const (
	stripDots = float64(coastsim.Height * 4)
	swellAmp  = 3.2 // the sim's full swell height, so crests foam by size
	seaA      = 0.5 // the sea's opacity under the surface
	shallow   = 3.0 // dots under the surface where the sea starts to darken
	deep      = 7.5 // and where it darkens again
	sandA     = 0.85
	wetDepth  = 1.5 // dots of wet sand under a just-washed surface, at least
	wetMore   = 5.0 // and how much deeper it soaks when just washed
	grainP    = 0.13
	glintTime = 0.4  // seconds a glint lasts
	lapSlope  = 0.6  // dots the water deepens per dot off its start
	lapIn     = 6.0  // dots over which the sea floor's tint comes in
	sunkA     = 0.55 // the water's tint over the sea floor
)

// over is col at opacity a laid over base at opacity ba: the colour and
// opacity the canvas would hold after drawing both.
func over(base scene.RGB, ba float64, col scene.RGB, a float64) (scene.RGB, float64) {
	oa := a + ba*(1-a)
	if oa <= 0 {
		return col, 0
	}
	f := func(t, b uint8) uint8 {
		return uint8(math.Round((float64(t)*a + float64(b)*ba*(1-a)) / oa))
	}
	return scene.RGB{R: f(col.R, base.R), G: f(col.G, base.G), B: f(col.B, base.B)}, oa
}

// pen maps the strip's dots to pixels. x is a dot-column boundary: dot
// column i spans [i, i+1]. y is a dot row, its dot centred half a dot down.
type pen struct{ top, bot, cw, ch float64 }

func (p pen) x(dx float64) float64 { return dx * p.cw / 2 }
func (p pen) y(dy float64) float64 { return p.top + (dy+0.5)*p.ch/4 }

// at is the pixel centre of the dot at (dx, dy).
func (p pen) at(dx, dy float64) (float64, float64) { return p.x(dx + 0.5), p.y(dy) }

// Paint draws the frame onto c. It only draws: the caller clears c first.
// Like smooth's Glyph, it hides the whole strip, fireworks and all, on a
// screen narrower than MinWidth or when the calendar box b reaches the
// strip.
func (s *Scene) Paint(c *pixels.Canvas, b scene.Box) {
	w, h := s.sim.Size()
	pw, ph := c.Size()
	if w < coastsim.MinWidth || b.Y1 >= h-coastsim.Height || pw == 0 || ph == 0 {
		return
	}
	cw, ch := c.Cell()
	p := pen{top: float64(h-coastsim.Height) * ch, bot: float64(h) * ch, cw: cw, ch: ch}
	W := w * 2
	s.sample(W)
	s.glows = s.glows[:0]
	fw := s.sim.Fireworks()
	if fw != nil {
		s.glows = append(s.glows, fw.Glows()...)
	}

	s.paintGround(c, p, W)
	s.paintSand(c, p)
	s.paintRocks(c, p)
	s.paintSea(c, p, W)
	s.paintWash(c, p)
	s.paintSurface(c, p, W)
	s.paintSwells(c, p, W)
	s.paintSpray(c, p)
	if fw != nil {
		fx.Fireworks(c, fw.Bursts(), 0, float64(h-coastsim.Height))
	}
}

// sample fills s.surf, s.sand and s.water at the W+1 dot-column
// boundaries. Smooth samples column i at x = i, which sits at the column's
// centre, i+0.5.
//
// The water starts where smooth's does, a little up the beach from the
// shore. From there it deepens over a few dots, lapping the sand, instead
// of starting with a wall.
func (s *Scene) sample(W int) {
	if cap(s.surf) < W+1 {
		s.surf, s.sand, s.water = make([]float64, W+1), make([]float64, W+1), make([]float64, W+1)
	}
	s.surf, s.sand, s.water = s.surf[:W+1], s.sand[:W+1], s.water[:W+1]
	x0 := s.waterStart()
	for i := range W + 1 {
		x := float64(i) - 0.5
		s.surf[i] = s.sim.Surface(x)
		s.sand[i] = s.sim.SandRow(x)
		s.water[i] = stripDots
		if d := float64(i) - x0; d >= 0 {
			s.water[i] = max(s.surf[i], s.sand[i]-d*lapSlope)
		}
	}
}

// at interpolates v, sampled at integer boundaries, at boundary x.
func at(v []float64, x float64) float64 {
	x = min(max(x, 0), float64(len(v)-1))
	i := min(int(x), len(v)-2)
	f := x - float64(i)
	return v[i]*(1-f) + v[i+1]*f
}

// slab fills the strip between dot boundaries x0 and x1, from the top
// rows t0, t1 (at x0, x1) down to the bottom rows b0, b1, clipped to the
// strip. Its sides fall on whole pixels, so slabs side by side meet without
// a seam.
func (s *Scene) slab(c *pixels.Canvas, p pen, x0, x1, t0, t1, b0, b1 float64, col scene.RGB, a float64) {
	px0, px1 := math.Round(p.x(x0)), math.Round(p.x(x1))
	if px1 <= px0 || a <= 0 {
		return
	}
	clip := func(v float64) float64 { return min(max(v, p.top), p.bot) }
	y0, y1 := clip(p.y(t0)), clip(p.y(t1))
	z0, z1 := clip(p.y(b0)), clip(p.y(b1))
	if b0 >= stripDots {
		z0 = p.bot
	}
	if b1 >= stripDots {
		z1 = p.bot
	}
	y0, y1 = min(y0, z0), min(y1, z1)
	if y0 >= z0 && y1 >= z1 {
		return
	}
	s.pts = append(s.pts[:0], [2]float64{px0, y0}, [2]float64{px1, y1}, [2]float64{px1, z1}, [2]float64{px0, z0})
	c.Polygon(s.pts, col, a)
}

// band fills, column by column from dot boundary x0 to x1, between the rows
// top(x) and bot(x), each a function of the boundary.
func (s *Scene) band(c *pixels.Canvas, p pen, x0, x1 float64, top, bot func(x float64) float64, col scene.RGB, a float64) {
	for x := x0; x < x1; {
		nx := min(math.Floor(x)+1, x1)
		s.slab(c, p, x, nx, top(x), top(nx), bot(x), bot(nx), col, a)
		x = nx
	}
}

// floorEnd is the dot boundary where the sloping sea floor reaches the
// bottom of the strip.
func (s *Scene) floorEnd(W int) float64 {
	sh := s.sim.ShoreCol()
	return min(float64(W), sh*(stripDots-coastsim.SandTop)/(coastsim.SeaRow+3-coastsim.SandTop)+1)
}

// paintGround draws the ground layer onto c, painting it afresh first if
// the canvas or the layout has changed since it was last painted.
func (s *Scene) paintGround(c *pixels.Canvas, p pen, W int) {
	pw, ph := c.Size()
	w, h := s.sim.Size()
	k := groundKey{pw: pw, ph: ph, cw: p.cw, ch: p.ch, top: p.top, w: w, h: h, shore: s.sim.ShoreCol(), start: s.waterStart()}
	if !s.groundOK || k != s.groundKey {
		cw, ch := c.Cell()
		s.ground.Reset(w, h, cw, ch)
		if gw, gh := s.ground.Size(); gw != pw || gh != ph {
			// Not a canvas this scene's own layout can match; paint
			// straight onto it.
			s.groundOK = false
			s.paintGroundOn(c, p, W)
			return
		}
		s.paintGroundOn(&s.ground, p, W)
		s.groundKey, s.groundOK = k, true
	}
	c.Draw(&s.ground)
}

// paintGroundOn paints the beach's unchanging part onto c: a solid band of
// sand darkening with depth, scattered with light and dark grains, running
// on under the sea as the floor, which the water tints.
func (s *Scene) paintGroundOn(c *pixels.Canvas, p pen, W int) {
	end := s.floorEnd(W)
	sunk := min(s.waterStart()+lapIn, end) // where the water's tint is full
	sand := func(x float64) float64 { return at(s.sand, x) }
	low := func(x float64) float64 { return at(s.sand, x) + 4 }
	bottom := func(float64) float64 { return stripDots }
	// Each band is drawn once, in the colour its layers make together, so
	// no pixel is filled twice.
	lowCol, lowA := over(sandCol, sandA, art.Scale(sandCol, 0.82), 0.45)
	s.band(c, p, 0, sunk, sand, low, sandCol, sandA)
	s.band(c, p, 0, sunk, low, bottom, lowCol, lowA)
	// The sea floor, under the water.
	topCol, topA := over(sandCol, sandA, seaCol, sunkA)
	lowCol, lowA = over(lowCol, lowA, seaCol, sunkA)
	s.band(c, p, sunk, end, sand, low, topCol, topA)
	s.band(c, p, sunk, end, low, bottom, lowCol, lowA)

	// Grains: fixed specks, a little off their dot's centre.
	r := max(0.5, 0.16*p.cw)
	for x := range int(sunk) {
		top := s.sand[x]
		for y := int(top) + 1; y < int(stripDots); y++ {
			if hash(x, y) >= grainP {
				continue
			}
			k := hash(y, x)
			col := art.Lerp(sandCol, white, 0.3)
			if k < 0.5 {
				col = art.Scale(sandCol, 0.68)
			}
			px, py := p.at(float64(x)+k-0.5, float64(y)+hash(x+7, y)-0.5)
			c.Disc(px, py, r, col, 0.7)
		}
	}
}

// paintSand draws the beach's changing part over the ground: darker where
// the wash has wet it, and a sunlit crest where it is dry.
func (s *Scene) paintSand(c *pixels.Canvas, p pen) {
	end := s.floorEnd(len(s.sand) - 1)

	// The wet strip: as deep and as dark as the sand is wet.
	wet := s.sim.Wet()
	shore := s.sim.ShoreCol()
	for x := 0; x < len(wet) && float64(x) < shore; x++ {
		k := wet[x]
		if k < 0.01 {
			continue
		}
		x0, x1 := float64(x), float64(x+1)
		t0, t1 := s.sand[x], s.sand[x+1]
		d := wetDepth + wetMore*k
		s.slab(c, p, x0, x1, t0, t1, t0+d, t1+d, wetCol, 0.8*k)
		s.slab(c, p, x0, x1, t0-0.15, t1-0.15, t0+0.6, t1+0.6, art.Scale(wetCol, 0.8), 0.5*k)
	}

	// The dry crest catches the sun.
	lw := max(0.5, p.ch/28)
	for x := 0; x < int(min(shore, end)); x++ {
		k := 1.0
		if x < len(wet) {
			k = 1 - wet[x]
		}
		if k <= 0.05 {
			continue
		}
		ax, ay := p.x(float64(x)), p.y(s.sand[x])
		bx, by := p.x(float64(x+1)), p.y(s.sand[x+1])
		c.Line(ax, ay, bx, by, lw, drySand, 0.8*k)
	}
}

// paintRocks draws each outcrop column by column from its tops to the sea
// floor: a weathered outline (the sim's tops, softened), lit from the upper
// left and darkening down its face, with fixed specks and a lit edge.
func (s *Scene) paintRocks(c *pixels.Canvas, p pen) {
	lw := max(0.5, p.ch/24)
	r := max(0.5, 0.14*p.cw)
	for ri, rk := range s.sim.Rocks() {
		tops := s.soften(rk.Tops)
		n := len(tops)
		top := func(i int) float64 { return tops[min(max(i, 0), n-1)] }
		x0 := rk.Cx - rk.R
		for i := range n {
			x := x0 + float64(i)
			l, rr := (top(i-1)+top(i))/2, (top(i)+top(i+1))/2
			slope := (top(i+2) - top(i-2)) / 4 // > 0 where the face turns away
			u := float64(i) / float64(max(n-1, 1))
			col := art.Lerp(litRock, darkRock, u*0.75+slope*0.15+0.05)
			// Solid down to just under the water, then fading into it.
			w0, w1 := at(s.water, x)+1, at(s.water, x+1)+1
			// Bands drawn once each, darkening down the face.
			c1, a1 := over(col, 0.95, darkRock, 0.3)
			c2, a2 := over(c1, a1, darkRock, 0.3)
			s.slab(c, p, x, x+1, l, rr, min(l+3, w0), min(rr+3, w1), col, 0.95)
			s.slab(c, p, x, x+1, l+3, rr+3, min(l+7, w0), min(rr+7, w1), c1, a1)
			s.slab(c, p, x, x+1, l+7, rr+7, w0, w1, c2, a2)
			t0, t1 := max(l, w0), max(rr, w1)
			s.slab(c, p, x, x+1, t0, t1, t0+3, t1+3, darkRock, 0.5)
			s.slab(c, p, x, x+1, t0+3, t1+3, t0+8, t1+8, darkRock, 0.22)
			sea := s.sim.Surface(x) + 2
			for y := int(top(i)) + 1; float64(y) < min(stripDots, sea); y++ {
				hk := hash(ri*1009+i, y)
				if hk >= 0.16 {
					continue
				}
				sc := art.Scale(col, 0.7)
				if hk < 0.05 {
					sc = art.Lerp(col, edgeCol, 0.6)
				}
				px, py := p.at(x, float64(y)+hash(y, ri*1009+i)-0.5)
				c.Disc(px, py, r, sc, 0.8)
			}
		}
		// The edge: bright where it faces the light, dimmer beyond.
		for i := range n - 1 {
			ax, ay := p.at(x0+float64(i), tops[i])
			bx, by := p.at(x0+float64(i+1), tops[i+1])
			k := 1 - float64(i)/float64(n)*0.6
			c.Line(ax, ay, bx, by, lw, art.Lerp(edgeCol, white, 0.2), 0.9*k)
		}
	}
}

// soften returns tops smoothed twice by a 1-2-1 average, into s.tops, so
// the sim's dot-sized bumps read as weathered stone rather than spikes.
func (s *Scene) soften(tops []float64) []float64 {
	n := len(tops)
	if cap(s.tops) < 2*n {
		s.tops = make([]float64, 2*n)
	}
	a, b := s.tops[:n], s.tops[n:2*n]
	copy(a, tops)
	for range 2 {
		for i := range n {
			b[i] = (a[max(i-1, 0)] + 2*a[i] + a[min(i+1, n-1)]) / 4
		}
		a, b = b, a
	}
	return a
}

// paintSea draws the water between its surface and the sea floor, lighter
// just under the surface and darker with depth, then tints the sea floor
// and the rocks' feet under it.
func (s *Scene) paintSea(c *pixels.Canvas, p pen, W int) {
	x0 := s.waterStart()
	x1 := float64(W)
	surf := func(x float64) float64 { return at(s.water, x) }
	floor := func(x float64) float64 { return min(at(s.sand, x), stripDots) }
	under := func(d float64) func(float64) float64 {
		return func(x float64) float64 { return surf(x) + d }
	}
	above := func(d float64) func(float64) float64 {
		return func(x float64) float64 { return min(surf(x)+d, floor(x)) }
	}
	// Bands, each drawn once in the colour its layers make together: a
	// lit skin, the sea, and the sea darkening twice with depth.
	litCol, litA := over(seaCol, seaA, surfCol, 0.4)
	midCol, midA := over(seaCol, seaA, deepCol, 0.35)
	lowCol, lowA := over(midCol, midA, deepCol, 0.4)
	s.band(c, p, x0, x1, surf, above(1.6), litCol, litA)
	s.band(c, p, x0, x1, under(1.6), above(shallow), seaCol, seaA)
	s.band(c, p, x0, x1, under(shallow), above(deep), midCol, midA)
	s.band(c, p, x0, x1, under(deep), floor, lowCol, lowA)
	// The sea floor near the beach, tinted more as the water deepens off
	// it; beyond, paintSand tinted it.
	sunk := func(x float64) float64 { return at(s.sand, x) + max(0, x0+lapIn-x)*3 }
	bottom := func(float64) float64 { return stripDots }
	s.band(c, p, x0, min(x0+lapIn, s.floorEnd(W)), sunk, bottom, seaCol, sunkA)
	// The bursts' light on the water.
	for _, g := range s.glows {
		if 2*g.X < x0 {
			continue // over the beach
		}
		gx, gy := g.X*p.cw, p.y(coastsim.SeaRow+1.5)
		c.Glow(gx, gy, g.R*p.cw, 0.45*p.ch, g.Col, 0.35*g.K)
	}
}

// waterStart is the dot boundary where the sea begins, as in smooth: four
// dots up the beach from the shore.
func (s *Scene) waterStart() float64 { return max(s.sim.ShoreCol()-4, 0) }

// paintWash draws the run-up: a thin sheet of water over the sand, with
// foam along its climbing front.
func (s *Scene) paintWash(c *pixels.Canvas, p pen) {
	if !s.sim.Running() {
		return
	}
	front, shore := max(s.sim.Runup(), 0), s.sim.ShoreCol()
	if front >= shore {
		return
	}
	sand := func(d float64) func(float64) float64 {
		return func(x float64) float64 { return at(s.sand, x) + d }
	}
	s.band(c, p, front, shore, sand(-1.3), sand(0.3), surfCol, 0.7)
	// The front: a soft roll of foam along its first few dots.
	for x := front; x < min(front+3, shore); x += 0.5 {
		k := 1 - (x-front)/3
		px, py := p.x(x+0.25), p.y(at(s.sand, x+0.25)-0.9)
		c.Ellipse(px, py, 0.45*p.cw, max(0.7, 0.1*p.ch), 0, art.Lerp(foamCol, white, 0.4*k), 0.5+0.4*k)
	}
}

// paintSurface draws the bright surface line where the sea is above the
// sand, catching the light of any burst over it, with glints that come and
// go.
func (s *Scene) paintSurface(c *pixels.Canvas, p pen, W int) {
	x0 := int(s.waterStart())
	lw := max(0.6, p.ch/20)
	for x := x0; x < W; x++ {
		sy, ny := s.water[x], s.water[x+1]
		// Not where the water laps up the sand, nor over the sand above it.
		if sy > s.surf[x]+0.05 || ny > s.surf[x+1]+0.05 || (sy >= s.sand[x] && ny >= s.sand[x+1]) {
			continue
		}
		col := s.surfCol(float64(x) + 0.5)
		c.Line(p.x(float64(x)), p.y(sy), p.x(float64(x+1)), p.y(ny), lw, art.Lerp(col, foamCol, 0.2), 0.95)
	}

	t := s.sim.T()
	g := int(t / glintTime)
	life := math.Sin(math.Pi * (t/glintTime - float64(g)))
	for x := x0; x < W; x++ {
		if hash(x, g) >= 0.035 || s.water[x] >= s.sand[x] {
			continue
		}
		px, py := p.at(float64(x), s.sim.Surface(float64(x))+0.2)
		c.Ellipse(px, py, 0.4*p.cw, max(0.6, p.ch/30), 0, foamCol, 0.8*life)
	}
}

// surfCol is the sea surface's colour at dot column x, catching the light
// of any burst above it, as smooth's does.
func (s *Scene) surfCol(x float64) scene.RGB {
	col := surfCol
	for _, g := range s.glows {
		if d := math.Abs(x/2-g.X) / g.R; d < 1 {
			col = art.Lerp(col, g.Col, g.K*(1-d)*0.7)
		}
	}
	return col
}

// paintSwells draws each swell's crest curling forward, to the left: a
// shadowed hollow under a foam lip that runs from the back of the swell
// over its crest, more of it the bigger the swell.
func (s *Scene) paintSwells(c *pixels.Canvas, p pen, W int) {
	lw := max(0.6, p.ch/16)
	for _, sw := range s.sim.Swells() {
		X := sw.X
		if X < -coastsim.WaveSigma || X > float64(W)+coastsim.WaveSigma {
			continue
		}
		k := min(sw.Amp/swellAmp, 1.2)
		if k < 0.08 {
			continue
		}
		r := 1.2 + 0.9*sw.Amp // the curl's size, in dots
		cy := s.sim.Surface(X)

		// The lip, in dots: up the back, over the crest, forward and down.
		var lip [8][2]float64
		for j, f := range []float64{0.9, 0.55, 0.25} {
			bx := X + f*coastsim.WaveSigma*0.6
			lip[j] = [2]float64{bx, s.sim.Surface(bx) - 0.1}
		}
		lip[3] = [2]float64{X, cy - 0.25*r}
		lip[4] = [2]float64{X - 0.55*r, cy - 0.2*r}
		lip[5] = [2]float64{X - 0.95*r, cy + 0.15*r}
		lip[6] = [2]float64{X - 1.05*r, cy + 0.55*r}
		lip[7] = [2]float64{X - 0.8*r, cy + 0.8*r}

		// The water of the curl, closed through the tube's inside and down
		// into the sea behind it.
		s.pts = s.pts[:0]
		for _, q := range lip {
			px, py := p.at(q[0], q[1])
			s.pts = append(s.pts, [2]float64{px, py})
		}
		for _, q := range [][2]float64{
			{X - 0.5*r, cy + 0.45*r},
			{X - 0.2*r, s.sim.Surface(X-0.2*r) + 1.5},
			{lip[0][0], lip[0][1] + 1.5},
		} {
			px, py := p.at(q[0], q[1])
			s.pts = append(s.pts, [2]float64{px, py})
		}
		c.Polygon(s.pts, art.Lerp(seaCol, surfCol, 0.6), min(0.9, 0.85*k))

		// The shadowed hollow inside the tube.
		hx, hy := p.at(X-0.6*r, cy+0.5*r)
		c.Ellipse(hx, hy, 0.3*r*p.cw/2, 0.3*r*p.ch/4, 0, deepCol, 0.7*k)

		// Foam along the lip: thin at the back, thickest at the crest,
		// thinning to the tip.
		for i := range len(lip) - 1 {
			a, b := lip[i], lip[i+1]
			u := float64(i) / float64(len(lip)-2)
			th := lw * (0.5 + 0.7*math.Sin(math.Pi*min(u*1.25, 1)))
			ax, ay := p.at(a[0], a[1])
			bx, by := p.at(b[0], b[1])
			c.Line(ax, ay, bx, by, th, art.Lerp(foamCol, white, 0.4), min(1, 0.95*k))
		}
		// Flecks of foam blown off the crest.
		for j := range 4 {
			lx := X + 0.5*r - float64(j)*0.6*r + 0.4*math.Sin(s.sim.T()*3+float64(j))
			fy := cy - 0.35*r - 0.25*r*float64(j%3)
			px, py := p.at(lx, fy)
			c.Disc(px, py, max(0.5, 0.08*p.ch), foamCol, 0.6*k)
		}
	}
}

// paintSpray draws each drop as a soft droplet with a short streak behind
// it along its flight, fading as it ages.
func (s *Scene) paintSpray(c *pixels.Canvas, p pen) {
	r := max(0.6, 0.075*p.ch)
	for _, d := range s.sim.Drops() {
		if d.Y < -1 || d.Y >= stripDots {
			continue
		}
		k := 1 - d.Age/d.Life
		a := 0.4 + 0.6*k
		col := art.Lerp(d.Col, sprayCol, 0.5)
		px, py := p.at(d.X, d.Y)
		tx, ty := p.at(d.X-d.VX*0.03, d.Y-d.VY*0.03)
		c.Line(tx, ty, px, py, r*0.6, col, 0.35*a)
		c.Glow(px, py, 2.6*r, 2.6*r, col, 0.25*a)
		c.Disc(px, py, r, art.Lerp(col, white, 0.3), a)
	}
}

// hash is a fixed pseudo-random number in [0, 1) for (i, j).
func hash(i, j int) float64 {
	z := uint64(i)*0x9e3779b97f4a7c15 ^ uint64(j)*0xbf58476d1ce4e5b9 ^ 0x5c0a57
	z ^= z >> 30
	z *= 0xbf58476d1ce4e5b9
	z ^= z >> 27
	z *= 0x94d049bb133111eb
	z ^= z >> 31
	return float64(z>>11) / (1 << 53)
}
