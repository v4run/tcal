// Package trees is the pixel trees background: the trees simulation
// (internal/treesim) drawn as soft shapes into a pixels.Canvas. Branches are
// anti-aliased lines, crowns are clusters of soft leaf discs, and the bench,
// lamp, falling leaves, snow and bird are small shapes. The lamp lights
// what is near it, and it alone tints what it lights.
//
// Every holiday the trees celebrate is painted where smooth trees draws it:
// fairy lights and a star at Christmas, the lights and fireworks at New
// Year, diyas at Diwali, a pookalam at Onam, a jack-o'-lantern, spiders and
// a bat at Halloween, and balloons and a cake on the birthday. The flames,
// the pumpkin's candle, the bulbs and the bursts glow only around
// themselves.
//
// A holiday the pixel scene had no art for would be handed to a braille
// renderer (internal/smooth/trees) drawing the same simulation, so nothing
// jumps when the handoff starts or ends. No known holiday is handed off
// now; the path stays for new ones.
package trees

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/pixel/art"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	"github.com/v4run/tcal/internal/smooth/seasons"
	smoothtrees "github.com/v4run/tcal/internal/smooth/trees"
	"github.com/v4run/tcal/internal/treesim"
)

var (
	_ pixels.Scene      = (*Scene)(nil)
	_ pixels.Fallbacker = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.Clocked     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
)

const step = 33 * time.Millisecond

// Colours. The simulation gives the season's leaves, ground and lamp; these
// are the rest, close to smooth trees' so both styles read alike.
var (
	barkCol  = scene.RGB{R: 105, G: 80, B: 60}
	snowCol  = scene.RGB{R: 220, G: 225, B: 235}
	woodCol  = scene.RGB{R: 140, G: 102, B: 68}
	ironCol  = scene.RGB{R: 100, G: 100, B: 110}
	flakeCol = scene.RGB{R: 205, G: 210, B: 222}
)

// Opacities: the whole image is capped at pixels.MaxAlpha on export, and
// these keep it calm beneath the calendar.
const (
	barkA   = 0.85
	leafA   = 0.55 // each crown leaf disc; overlaps build up the crown
	groundA = 0.6
	parkA   = 0.85
	fallA   = 0.85
)

// Scene is the pair of trees painted in pixels.
//
// It owns its *treesim.Sim and a braille renderer built around it with
// smoothtrees.NewFrom. The braille renderer never steps, times or resizes
// the sim; this scene does, once per Step, whichever renderer shows.
//
// The braille renderer's Glyph calls SetBox on the shared sim, which could
// refit the trees in the middle of drawing glyphs. So this scene calls
// sim.SetBox itself, in Paint and in Glyph while handing off, before the
// braille renderer sees the box; it then always sees an unchanged box and
// never refits.
type Scene struct {
	sim     *treesim.Sim
	braille *smoothtrees.Scene

	leafPts [6][2]float64 // scratch outline, reused every Paint
	light   lamp          // the lamp's light this frame
	pen     art.Pen       // draws the holidays' shared shapes
}

// New returns a w×h scene that draws randomness from rng, exactly as
// smooth trees' New would.
func New(w, h int, rng *rand.Rand) *Scene {
	sim := treesim.New(w, h, rng)
	return &Scene{sim: sim, braille: smoothtrees.NewFrom(sim), pen: art.Pen{Lite: true}}
}

// EnableEvents turns on holiday events, including the birthday if non-nil.
func (s *Scene) EnableEvents(birthday *events.MonthDay) { s.sim.EnableEvents(birthday) }

// Sim returns the shared simulation.
func (s *Scene) Sim() *treesim.Sim { return s.sim }

// Interval is the delay between Ticks.
func (s *Scene) Interval() time.Duration { return step }

// Tick advances one interval.
func (s *Scene) Tick() { s.Step(step) }

// Step advances the simulation by dt, and redraws the braille renderer
// while handing off.
func (s *Scene) Step(dt time.Duration) {
	s.sim.Step(dt)
	if !s.Painting() {
		s.braille.Render()
	}
}

// SetTime switches to the season of the shown month and, with events
// enabled, to the holiday active at now.
func (s *Scene) SetTime(now, shown time.Time) {
	if s.sim.SetTime(now, shown) && !s.Painting() {
		s.braille.Render()
	}
}

// Resize changes the screen size and refits the trees.
func (s *Scene) Resize(w, h int) {
	s.sim.Resize(w, h)
	s.braille.Resize(w, h) // a NewFrom scene only resizes its canvas
}

// handsOff reports whether the trees hand holiday k to the braille
// renderer, having no pixel art for it. Every holiday the trees celebrate
// has art now; tests replace this to exercise the handoff.
var handsOff = func(events.Kind) bool { return false }

// Painting reports whether the scene paints pixels: false while the trees
// celebrate a holiday that only the braille renderer draws.
func (s *Scene) Painting() bool {
	k, ok := s.sim.Event()
	return !ok || !handsOff(k)
}

// Smooth returns the braille renderer, now the owner of the simulation:
// it steps, times and resizes it from here on, and this scene must not be
// stepped again.
func (s *Scene) Smooth() scene.Scene {
	s.braille.Own()
	return s.braille
}

// Glyph returns 0 while painting; while handing off, the braille glyph,
// after fitting the trees to b.
func (s *Scene) Glyph(x, y int, b scene.Box) rune {
	if s.Painting() {
		return 0
	}
	if s.sim.SetBox(b) {
		s.braille.Render()
	}
	return s.braille.Glyph(x, y, b)
}

// RGB returns the colour of the braille glyph at (x, y) while handing off.
func (s *Scene) RGB(x, y int, b scene.Box) scene.RGB {
	if s.Painting() {
		return scene.RGB{}
	}
	return s.braille.RGB(x, y, b)
}

// Paint fits the trees to the calendar box b and draws the frame onto c.
// It only draws: the caller clears c first. While handing off it draws
// nothing.
func (s *Scene) Paint(c *pixels.Canvas, b scene.Box) {
	if s.sim.SetBox(b) && !s.Painting() {
		s.braille.Render()
	}
	w, h := s.sim.Size()
	if !s.Painting() || w == 0 || h == 0 {
		return
	}
	p := s.painter(c)
	lk := s.sim.Look()

	// The lamp's glow and pool go down first, under all they light.
	s.setLight(p)
	s.paintGround(p, lk, w)
	s.paintLight(p)
	s.paintSky(c)
	s.paintCarpet(p, lk)
	xmas := s.sim.Celebrating(events.Christmas)
	lights := xmas || s.sim.Celebrating(events.NewYear)
	spiders := s.sim.Celebrating(events.Halloween)
	for i, t := range s.sim.Trees() {
		s.paintTree(p, lk, t)
		if lights {
			s.paintLights(p, t, xmas)
		}
		if spiders {
			s.paintSpiders(p, i, t)
		}
	}
	if lights {
		s.paintFestoon(p) // behind the lamp post it hangs from
	}
	s.paintPark(p, lk)
	s.paintEvent(p)
	s.paintFalling(p, lk)
	s.paintBird(p)
}

// painter returns the painter for c.
func (s *Scene) painter(c *pixels.Canvas) painter {
	cw, ch := c.Cell()
	return painter{c: c, kx: cw / 2, ky: ch / 4, u: math.Min(cw/2, ch/4)}
}

// painter converts the simulation's dots to canvas pixels: dot (x, y)
// covers pixels [x*kx, (x+1)*kx) × [y*ky, (y+1)*ky). u is one dot as a
// length, for radii, so shapes stay round on tall cells.
type painter struct {
	c         *pixels.Canvas
	kx, ky, u float64
}

// at is the pixel position of dot (x, y)'s top-left corner.
func (p painter) at(x, y float64) (float64, float64) { return x * p.kx, y * p.ky }

// mid is the pixel position of dot (x, y)'s centre.
func (p painter) mid(x, y float64) (float64, float64) { return (x + 0.5) * p.kx, (y + 0.5) * p.ky }

// paintGround draws the ground band, under a layer of snow in winter.
func (s *Scene) paintGround(p painter, lk treesim.Look, w int) {
	ground := s.sim.Ground()
	_, top := p.at(0, ground+0.7)
	_, bot := p.at(0, ground+2)
	W := float64(w*2) * p.kx
	p.c.Polygon([][2]float64{{0, top}, {W, top}, {W, bot}, {0, bot}}, scale(lk.Ground, 0.8), groundA)
	if lk.Bare {
		// A soft band of snow lying on the ground, with low drifts.
		_, st := p.at(0, ground+0.2)
		p.c.Polygon([][2]float64{{0, st}, {W, st}, {W, top}, {0, top}}, snowCol, 0.35)
	}
}

// paintCarpet draws the season's carpet of fallen leaves, or soft drifts
// of snow in winter.
func (s *Scene) paintCarpet(p painter, lk treesim.Look) {
	for _, l := range s.sim.Carpet() {
		x, y := p.mid(l.X+0.5, l.Y)
		if lk.Bare {
			col, a := s.lit(snowCol, 0.3, x, y, 1)
			p.c.Ellipse(x, y+0.4*p.u, 2.4*p.u, 0.7*p.u, 0, col, a)
			continue
		}
		h := treesim.Hash(int(l.X*7), int(l.Y), 3)
		col, a := s.lit(l.Col, 0.8, x, y, 1)
		p.c.Ellipse(x, y+0.15*p.u, 1.1*p.u, 0.45*p.u, (h-0.5)*0.6, col, a)
	}
}

// Crowns: each tip gets a dim shadow disc, the shade inside the foliage,
// then about leafPerArea soft leaf discs per square dot of its circle,
// thinned by the season's fill and lit a little more on top.
const (
	shadeA      = 0.4
	leafPerArea = 0.14
	leafMinR    = 0.28 // a leaf disc's radius, as a fraction of the tip's
	leafVarR    = 0.16
	maxLeaves   = 16 // per tip, to bound the cost on large screens
)

// paintTree draws one tree: its limbs, then its crown, or snow along its
// bare branches in winter.
func (s *Scene) paintTree(p painter, lk treesim.Look, t treesim.Tree) {
	place := s.sim.Placer(t)
	px := func(x, y float64) (float64, float64) {
		sx, sy := place(x, y)
		return p.at(sx, sy)
	}
	for i, l := range t.Limbs {
		ax, ay := px(l.X0, l.Y0)
		bx, by := px(l.X1, l.Y1)
		r := math.Max(0.6, l.Width*p.u*0.45)
		bark, ba := s.lit(barkCol, barkA, (ax+bx)/2, (ay+by)/2, 0.5)
		if i == 0 {
			// The trunk tapers up from a flared foot.
			p.c.Polygon([][2]float64{{ax - 1.8*r, ay}, {ax + 1.8*r, ay}, {ax + 1.15*r, ay - 2*r}, {bx + 0.8*r, by}, {bx - 0.8*r, by}, {ax - 1.15*r, ay - 2*r}}, bark, ba)
			continue
		}
		p.c.Line(ax, ay, bx, by, r, bark, ba)
		if lk.Bare && l.Width < 3 {
			// Snow settles on the upper side of the thinner branches, the
			// more the flatter they lie.
			dx, dy := bx-ax, by-ay
			flat := math.Abs(dx) / math.Max(math.Hypot(dx, dy), 1e-9)
			if flat > 0.3 {
				lift := r * 0.7
				col, a := s.lit(snowCol, 0.75*flat, (ax+bx)/2, (ay+by)/2, 1)
				p.c.Line(ax, ay-lift, bx, by-lift, math.Max(0.5, r*0.55), col, a)
			}
		}
	}
	if lk.Bare || len(lk.Crown) == 0 {
		return
	}
	shade := scale(lk.Crown[len(lk.Crown)-1], 0.6)
	for _, tp := range t.Tips {
		x, y := px(tp.X, tp.Y+tp.R*0.05)
		col, a := s.lit(shade, shadeA, x, y, 1)
		p.c.Disc(x, y, tp.R*0.75*p.u, col, a)
	}
	for i, tp := range t.Tips {
		area := math.Pi * tp.R * tp.R
		n := min(maxLeaves, max(2, int(area*leafPerArea*lk.Fill+0.5)))
		for j := range n {
			h0 := treesim.Hash(t.Seed, i, j*4)
			h1 := treesim.Hash(t.Seed, i, j*4+1)
			h2 := treesim.Hash(t.Seed, i, j*4+2)
			h3 := treesim.Hash(t.Seed, i, j*4+3)
			// Spread evenly over the tip's circle, a little more above.
			a, rr := h0*2*math.Pi, tp.R*0.85*math.Sqrt(h1)
			up := math.Sin(a) * math.Sqrt(h1) // -1 below .. 1 on top
			x, y := px(tp.X+rr*math.Cos(a), tp.Y+rr*math.Sin(a)*0.85+tp.R*0.1)
			col := scale(lk.Crown[int(h2*1000)%len(lk.Crown)], 0.9+0.2*up)
			r := tp.R * (leafMinR + leafVarR*h3) * p.u
			l := s.lightAt(x, y)
			if lk.AccentP > 0 && h2 < lk.AccentP {
				// Blossom: smaller and a little brighter.
				bc, ba := s.tint(lk.Accent, 0.75, l)
				p.c.Disc(x, y, r*0.55, bc, ba)
				continue
			}
			col, la := s.tint(col, leafA, l)
			p.c.Disc(x, y, r, col, la)
		}
	}
}

// paintPark draws the bench and, when there is room, the lamp post, with
// snow on both in winter.
func (s *Scene) paintPark(p painter, lk treesim.Look) {
	pk := s.sim.Park()
	if !pk.Bench {
		return
	}
	bx, by := pk.BenchX, pk.BenchY
	bw := float64(treesim.BenchW)
	// The bench takes half the lamp's light, as the limbs do.
	mx, my := p.mid(bx+bw/2, by+float64(treesim.BenchH)/2)
	bl := s.lightAt(mx, my) * 0.5
	wood, wa := s.tint(woodCol, parkA, bl)
	iron, ia := s.tint(ironCol, parkA, bl)
	slat := func(y, h float64) {
		x0, y0 := p.at(bx+0.3, by+y)
		x1, y1 := p.at(bx+bw-0.3, by+y+h)
		r := (y1 - y0) / 2
		p.c.Line(x0+r, (y0+y1)/2, x1-r, (y0+y1)/2, r, wood, wa)
	}
	post := func(x, y0, y1 float64) {
		ax, ay := p.mid(bx+x, by+y0)
		_, by1 := p.mid(bx+x, by+y1)
		p.c.Line(ax, ay, ax, by1, 0.45*p.u, iron, ia)
	}
	// Back posts and legs first, the slats over them.
	post(2, 0.5, 6)
	post(bw-3, 0.5, 6)
	post(1, 7, float64(treesim.BenchH)-0.7)
	post(bw-2, 7, float64(treesim.BenchH)-0.7)
	slat(0.1, 0.8)
	slat(2.1, 0.8)
	slat(6, 1.8)
	if lk.Bare {
		x0, y := p.at(bx+0.5, by-0.3)
		x1, _ := p.at(bx+bw-0.5, by-0.3)
		col, a := s.tint(snowCol, 0.85, 2*bl)
		p.c.Line(x0, y, x1, y, 0.5*p.u, col, a)
	}
	if !pk.Lamp {
		return
	}
	lx, top, ground := pk.LampX, pk.LampTop, s.sim.Ground()
	cx, _ := p.mid(lx, 0)
	_, gy := p.at(0, ground+1)
	_, ty := p.at(0, top+4)
	p.c.Line(cx, gy, cx, ty, 0.4*p.u, ironCol, parkA)
	// A flared foot.
	p.c.Polygon([][2]float64{{cx - 1.4*p.u, gy}, {cx + 1.4*p.u, gy}, {cx + 0.5*p.u, gy - 2.5*p.ky}, {cx - 0.5*p.u, gy - 2.5*p.ky}}, ironCol, parkA)
	// The lantern: a warm glass under an iron cap.
	_, g0 := p.at(0, top+0.8)
	_, g1 := p.at(0, top+4)
	glass := scale(s.sim.Glow(), s.sim.Flicker())
	p.c.Polygon([][2]float64{{cx - 1.3*p.u, g0}, {cx + 1.3*p.u, g0}, {cx + 0.9*p.u, g1}, {cx - 0.9*p.u, g1}}, glass, 0.9)
	_, cy := p.mid(0, top)
	p.c.Polygon([][2]float64{{cx - 2.2*p.u, cy + 0.4*p.u}, {cx + 2.2*p.u, cy + 0.4*p.u}, {cx, cy - 1.2*p.u}}, ironCol, parkA)
	if lk.Bare {
		p.c.Ellipse(cx, cy-0.9*p.u, 1.6*p.u, 0.55*p.u, 0, snowCol, 0.85)
	}
}

// paintFalling draws the snowfall and what falls from the trees: leaves
// turning as they sway, petals tumbling, clumps of snow, and those resting
// on the ground fading away.
func (s *Scene) paintFalling(p painter, lk treesim.Look) {
	for _, f := range s.sim.Flakes() {
		x, y := p.mid(f.X, f.Y)
		// Faster flakes are nearer: a little larger and brighter.
		k := math.Min(1, math.Max(0, (f.Rest-3.5)/3))
		col, a := s.lit(flakeCol, 0.55+0.35*k, x, y, 1)
		p.c.Disc(x, y, (0.35+0.25*k)*p.u, col, a)
	}
	petals := s.sim.Season() == seasons.Spring || s.sim.Celebrating(events.Onam)
	for i, l := range s.sim.Leaves() {
		s.paintLeaf(p, lk, i, l, petals)
	}
}

// paintLeaf draws the i-th falling or resting leaf l: a petal when petals,
// a clump of snow in winter.
func (s *Scene) paintLeaf(p painter, lk treesim.Look, i int, l treesim.Leaf, petals bool) {
	a := fallA
	if l.Rest > treesim.RestTime {
		a *= math.Max(0, 1-(l.Rest-treesim.RestTime)/treesim.FadeTime)
	}
	if a <= 0 {
		return
	}
	x, y := p.mid(l.X+0.5, l.Y)
	col, a := s.lit(l.Col, a, x, y, 1)
	resting := l.Rest >= 0
	switch {
	case lk.Bare:
		p.c.Disc(x, y, 0.6*p.u, col, a)
	case petals:
		if resting {
			p.c.Ellipse(x, y, 0.9*p.u, 0.4*p.u, 0, col, a)
			return
		}
		// Tumbling: it turns and foreshortens as it flips edge-on.
		ry := 0.5 * p.u * (0.4 + 0.6*math.Abs(math.Cos(l.Phase*1.7)))
		p.c.Ellipse(x, y, 0.9*p.u, ry, l.Phase, col, a)
	default:
		angle := float64(i%3-1) * 0.3
		flip := 1.0
		if !resting {
			angle = 0.9*math.Cos(l.Phase) + float64(i%3-1)*0.4
			flip = 0.35 + 0.65*math.Abs(math.Cos(l.Phase*1.3))
		}
		p.c.Polygon(s.leaf(x, y, 1.2*p.u, 0.55*p.u*flip, angle), col, a)
	}
}

// leaf returns a pointed leaf outline centred at (x, y) with half length l
// and half width hw, rotated by angle. The slice is a scratch buffer,
// overwritten by the next call.
func (s *Scene) leaf(x, y, l, hw, angle float64) [][2]float64 {
	sin, cos := math.Sincos(angle)
	local := [...][2]float64{
		{-l, 0}, {-l * 0.2, -hw}, {l * 0.5, -hw * 0.7},
		{l, 0}, {l * 0.5, hw * 0.7}, {-l * 0.2, hw},
	}
	pts := s.leafPts[:]
	for i, q := range local {
		pts[i] = [2]float64{x + q[0]*cos - q[1]*sin, y + q[0]*sin + q[1]*cos}
	}
	return pts
}

// paintBird draws the bird: a round body, a head, a tail and a wing,
// facing where it goes. Perched it rests its wing and now and then pecks;
// flying, its wings beat. At Halloween it is a bat.
func (s *Scene) paintBird(p painter) {
	b, ok := s.sim.Bird()
	if !ok {
		return
	}
	if s.sim.Celebrating(events.Halloween) {
		s.paintBat(p, b)
		return
	}
	d, u := b.Dir, p.u
	// Feet at the bottom of dot row b.Y.
	fx, fy := p.mid(b.X, b.Y)
	fy += 0.5 * p.ky
	l := s.lightAt(fx, fy-1.5*u)
	col, _ := s.tint(s.sim.BirdColor(), 1, l)
	dark, _ := s.tint(scale(s.sim.BirdColor(), 0.7), 1, l)
	if b.Flying {
		bx, by := fx, fy-1.5*u
		beat := math.Sin(b.Flap * 14)
		p.c.Line(bx-1.6*d*u, by-0.2*u, bx-2.8*d*u, by-0.9*u, 0.45*u, col, 0.9) // tail
		p.c.Ellipse(bx, by, 1.5*u, 0.8*u, 0, col, 0.95)
		p.c.Disc(bx+1.4*d*u, by-0.5*u, 0.7*u, col, 0.95)
		p.c.Line(bx+2.0*d*u, by-0.5*u, bx+2.6*d*u, by-0.4*u, 0.22*u, dark, 0.9) // beak
		for _, side := range []float64{-1, 1} {
			p.c.Line(bx, by-0.3*u, bx+side*1.9*u, by-0.3*u-2.2*beat*u, 0.4*u, dark, 0.9)
		}
		return
	}
	bx, by := fx, fy-1.7*u
	tilt := -0.35 * d
	hx, hy := bx+1.2*d*u, by-1.2*u
	if b.Peck > 0 {
		hx, hy, tilt = bx+1.9*d*u, by+0.6*u, 0.3*d
	}
	p.c.Line(bx-0.2*u, by+0.6*u, bx-0.2*u, fy, 0.18*u, dark, 0.8) // legs
	p.c.Line(bx+0.4*u, by+0.6*u, bx+0.4*u, fy, 0.18*u, dark, 0.8)
	p.c.Line(bx-1.2*d*u, by-0.1*u, bx-2.8*d*u, by-1.0*u, 0.45*u, col, 0.9) // tail
	p.c.Ellipse(bx, by, 1.5*u, 0.95*u, tilt, col, 0.95)
	p.c.Line(bx+0.5*d*u, by-0.4*u, bx-1.2*d*u, by+0.1*u, 0.4*u, dark, 0.9) // wing
	p.c.Disc(hx, hy, 0.75*u, col, 0.95)
	p.c.Line(hx+0.6*d*u, hy+0.1*u, hx+1.3*d*u, hy+0.3*u, 0.22*u, dark, 0.9) // beak
}

func scale(c scene.RGB, k float64) scene.RGB {
	f := func(x uint8) uint8 { return uint8(math.Min(255, float64(x)*k+0.5)) }
	return scene.RGB{R: f(c.R), G: f(c.G), B: f(c.B)}
}
