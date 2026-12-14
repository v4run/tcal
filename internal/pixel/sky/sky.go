// Package sky is the pixel day/night sky: the sky simulation
// (internal/sim/sky) painted as soft light into a pixels.Canvas. By day the
// sun is a soft disc with a halo and faint shimmering radial rays, and the
// clouds are clusters of overlapping ellipses, lit on top, shaded
// underneath and rimmed warm near the sun; near sunrise and sunset it all
// warms as smooth's sun does. By night the moon shows its real phase inside
// a faint halo, among soft twinkling stars. Like smooth, it keeps to the
// upper third of the screen.
//
// The braille renderer of the same simulation is internal/smooth/sky; it
// takes over, continuing the same sky, when pixels cannot be shown.
package sky

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/pixel/art"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	skysim "github.com/v4run/tcal/internal/sim/sky"
	smoothsky "github.com/v4run/tcal/internal/smooth/sky"
)

var (
	_ pixels.Scene      = (*Scene)(nil)
	_ pixels.Fallbacker = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
	_ scene.Clocked     = (*Scene)(nil)
)

// Scene is the sky painted in pixels. It owns its simulation and steps it
// once per Step.
type Scene struct {
	sim *skysim.Sim
	pts [][2]float64 // the moon's lit polygon, reused
}

// New returns a w×h scene that draws randomness from rng, exactly as smooth
// sky's New would. Nothing is painted until the first SetTime.
func New(w, h int, rng *rand.Rand) *Scene {
	return &Scene{sim: skysim.New(w, h, rng)}
}

// Sim returns the simulation the scene paints.
func (s *Scene) Sim() *skysim.Sim { return s.sim }

// Interval is the delay between Ticks.
func (s *Scene) Interval() time.Duration { return skysim.Step }

// Tick advances one interval.
func (s *Scene) Tick() { s.Step(skysim.Step) }

// Step drifts the clouds and advances the shimmer and twinkle clock by dt.
func (s *Scene) Step(dt time.Duration) { s.sim.Step(dt) }

// Resize changes the screen size and rescatters stars and clouds.
func (s *Scene) Resize(w, h int) { s.sim.Resize(w, h) }

// SetTime positions the sun or moon for now. The shown month is ignored.
func (s *Scene) SetTime(now, shown time.Time) { s.sim.SetTime(now, shown) }

// Painting reports that the scene always paints pixels.
func (s *Scene) Painting() bool { return true }

// Smooth returns a braille renderer that owns the simulation from here on,
// so the same clouds keep drifting. This scene must not be stepped again.
func (s *Scene) Smooth() scene.Scene {
	sm := smoothsky.NewFrom(s.sim)
	sm.Own()
	return sm
}

// Glyph returns 0: the scene paints instead.
func (s *Scene) Glyph(int, int, scene.Box) rune { return 0 }

// RGB returns zero: the scene paints instead.
func (s *Scene) RGB(int, int, scene.Box) scene.RGB { return scene.RGB{} }

// Colours. The sun, moon and star colours are smooth sky's; the clouds
// gain a lit top, a shaded underside and a warm rim.
var (
	sunNoon    = scene.RGB{R: 240, G: 200, B: 90}
	sunLow     = scene.RGB{R: 240, G: 140, B: 70}
	sunCore    = scene.RGB{R: 255, G: 246, B: 215}
	moonCol    = scene.RGB{R: 210, G: 210, B: 225}
	moonDark   = scene.RGB{R: 70, G: 75, B: 95}
	moonHalo   = scene.RGB{R: 170, G: 180, B: 215}
	starCol    = scene.RGB{R: 190, G: 190, B: 210}
	starBright = scene.RGB{R: 240, G: 225, B: 150}

	cloudShade = scene.RGB{R: 128, G: 131, B: 148}
	cloudLit   = scene.RGB{R: 198, G: 200, B: 210}
	cloudTop   = scene.RGB{R: 236, G: 237, B: 243}
	duskShade  = scene.RGB{R: 125, G: 105, B: 125}
	duskLit    = scene.RGB{R: 235, G: 178, B: 140}
	rimCol     = scene.RGB{R: 255, G: 190, B: 110}
)

// Shapes, in dots (2 per column, 4 per row), so they keep smooth's sizes.
const (
	sunRadius = 4.0  // the disc, as smooth's
	sunHalo   = 11.0 // the outer halo's radius
	sunInner  = 6.5  // the inner glow's radius
	rayIn     = 5.5  // rays start this far from the centre
	rayOut    = 8.5  // and end this far out
	rayShort  = 6.6  // side rays shrink to this while shimmering
	rayWidth  = 0.3  // a ray's half-width
	moonHaloR = 9.0  // the moon's halo radius
	rimReach  = 48.0 // clouds within this of the sun get a warm rim
)

// Paint draws the frame onto c. It only draws: the caller clears c first.
// The sky ignores the calendar box; the pipeline's mask keeps it clear.
// Nothing reaches the sim's Limit, the first dot row below the upper
// third, where smooth clips.
func (s *Scene) Paint(c *pixels.Canvas, _ scene.Box) {
	w, h := s.sim.Size()
	if !s.sim.HasTime() || w == 0 || h == 0 || s.sim.Limit() <= 0 {
		return
	}
	cw, ch := c.Cell()
	dx, dy := cw/2, ch/4
	p := painter{c: c, dx: dx, dy: dy, r: min(dx, dy), limit: float64(s.sim.Limit()) * ch / 4}
	now := s.sim.Now()
	if skysim.IsDay(now) {
		s.paintDay(&p, now)
		return
	}
	s.paintNight(&p, now)
}

// painter maps dots to pixels and keeps shapes above the limit, in pixels.
type painter struct {
	c          *pixels.Canvas
	dx, dy     float64 // a dot's size in pixels
	r          float64 // the pixels per dot of round things' radii, so they stay round on any cell
	limit      float64
	sunX, sunY float64   // the sun's centre in dots, for the clouds' rims
	sunCol     scene.RGB // and its tint
	warmth     float64   // skysim.Warmth now: 1 by day, 0 at the horizon
}

// px converts a dot-space point to pixels.
func (p *painter) px(x, y float64) (float64, float64) { return x * p.dx, y * p.dy }

// room is how far below pixel row y a shape may reach, anti-aliasing
// included, before it touches the limit.
func (p *painter) room(y float64) float64 { return p.limit - y - 1 }

// glow is a round soft light of radius r dots at dot point (x, y),
// squashed vertically where it would cross the limit.
func (p *painter) glow(x, y, r float64, col scene.RGB, a float64) {
	X, Y := p.px(x, y)
	ry := min(r*p.r, p.limit-Y)
	if ry <= 0 {
		return
	}
	p.c.Glow(X, Y, r*p.r, ry, col, a)
}

// sunColour is the sun's tint at t: warm near the horizon, yellow by noon,
// as smooth's.
func sunColour(t time.Time) scene.RGB {
	return art.Lerp(sunLow, sunNoon, skysim.Warmth(t))
}

func (s *Scene) paintDay(p *painter, now time.Time) {
	warm := skysim.Warmth(now)
	col := sunColour(now)
	cxi, cyi := s.sim.SunCentre()
	cx, cy := float64(cxi), float64(cyi) // a dot corner: the disc's centre
	p.sunX, p.sunY, p.sunCol, p.warmth = cx, cy, col, warm

	// The halo: a wide faint glow and a tighter brighter one.
	p.glow(cx, cy, sunHalo, col, 0.4)
	p.glow(cx, cy, sunInner, art.Lerp(col, sunCore, 0.3), 0.35)

	// The rays: faint radial strokes in smooth's eight directions. While
	// shimmering, the side rays shorten and the diagonals fade to their tips.
	faded := s.sim.ShimmerFrame() == 1
	X, Y := p.px(cx, cy)
	for i := range 8 {
		ang := float64(i) * math.Pi / 4
		in, out, a := rayIn, rayOut, 0.45
		switch {
		case i%4 == 0 && faded: // side rays
			out = rayShort
		case i%2 == 1 && faded: // diagonals
			in, a = rayOut-1.5, 0.3
		}
		ux, uy := math.Cos(ang), math.Sin(ang) // in dots, as smooth's reach
		x0, y0 := X+ux*in*p.r, Y+uy*in*p.r
		x1, y1 := X+ux*out*p.r, Y+uy*out*p.r
		r := rayWidth * p.r
		// Keep the lower rays' tips above the limit.
		if lim := p.limit - 1 - r; y1 > lim {
			if y0 >= lim {
				continue
			}
			t := (lim - y0) / (y1 - y0)
			x1, y1 = x0+(x1-x0)*t, lim
		}
		p.c.Line(x0, y0, x1, y1, max(r, 0.5), col, a)
	}

	// The disc: smooth's radius, with a paler core.
	R := sunRadius * p.r
	p.c.Disc(X, Y, R, col, 1)
	p.c.Disc(X, Y-0.4*p.r, 0.7*R, art.Lerp(col, sunCore, 0.5), 0.55)
	p.glow(cx, cy, sunRadius*0.9, sunCore, 0.3)

	for i, cl := range s.sim.Clouds() {
		paintCloud(p, cl.Shape, float64(s.sim.CloudDot(i)), float64(cl.Y))
	}
}

// puff is one ellipse of a cloud, in dots from the sprite's top left.
type puff struct{ x, y, rx, ry float64 }

// cloudPuffs are smooth's three cloud shapes (internal/smooth/sky's
// sprites) rebuilt from overlapping ellipses inside the same boxes.
var cloudPuffs = [skysim.CloudShapes][]puff{
	{ // 14×6
		{7, 4.3, 6.6, 1.3},
		{4.2, 3.4, 3, 2},
		{7.5, 2.7, 3.6, 2.5},
		{10.6, 3.5, 2.8, 1.9},
	},
	{ // 17×7
		{8.5, 5.3, 8, 1.3},
		{4, 4.3, 3.2, 2},
		{7.5, 3.1, 3.4, 2.9},
		{11.6, 3.8, 3, 2.3},
		{14.3, 4.8, 2.3, 1.7},
	},
	{ // 8×4
		{4, 2.9, 3.6, 0.7},
		{3, 2.2, 2, 1.4},
		{5, 1.9, 2.2, 1.7},
	},
}

// cloudRim is how strong the warm rim is on a cloud centred at the dot
// point cl with the sun at the dot point sun: 1 touching, 0 from rimReach.
func cloudRim(sun, cl [2]float64) float64 {
	d := math.Hypot(cl[0]-sun[0], cl[1]-sun[1])
	return max(0, 1-d/rimReach)
}

// paintCloud draws a cloud of the given shape with its sprite's top left at
// dot point (x0, y0): a warm rim toward a nearby sun, the shaded body, a lit
// upper layer and a pale crown.
func paintCloud(p *painter, shape int, x0, y0 float64) {
	puffs := cloudPuffs[shape]
	dusk := (1 - p.warmth) * 0.9
	shade := art.Lerp(cloudShade, duskShade, dusk)
	litc := art.Lerp(cloudLit, duskLit, dusk)
	top := art.Lerp(cloudTop, duskLit, dusk*0.6)

	cw := float64(skysim.CloudWidth(shape))
	ccx, ccy := x0+cw/2, y0+3
	if rim := cloudRim([2]float64{p.sunX, p.sunY}, [2]float64{ccx, ccy}); rim > 0 {
		// Offset toward the sun, but never down, so the rim stays above
		// the limit with the cloud.
		ox, oy := p.sunX-ccx, min(p.sunY-ccy, 0)
		n := math.Hypot(ox, oy)
		if n > 0 {
			ox, oy = ox/n*1.1, oy/n*1.1
		}
		rc := art.Lerp(rimCol, p.sunCol, 0.3)
		for _, q := range puffs {
			X, Y := p.px(x0+q.x+ox, y0+q.y+oy)
			p.c.Ellipse(X, Y, q.rx*p.dx, q.ry*p.dy, 0, rc, min(1, 1.6*rim))
		}
	}
	for _, q := range puffs {
		X, Y := p.px(x0+q.x, y0+q.y)
		p.c.Ellipse(X, Y, q.rx*p.dx, q.ry*p.dy, 0, shade, 0.9)
	}
	for _, q := range puffs {
		X, Y := p.px(x0+q.x, y0+q.y-q.ry*0.28)
		p.c.Ellipse(X, Y, q.rx*0.86*p.dx, q.ry*0.72*p.dy, 0, litc, 0.95)
	}
	for _, q := range puffs {
		X, Y := p.px(x0+q.x-q.rx*0.1, y0+q.y-q.ry*0.5)
		p.c.Ellipse(X, Y, q.rx*0.55*p.dx, q.ry*0.4*p.dy, 0, top, 0.6)
	}
}

func (s *Scene) paintNight(p *painter, now time.Time) {
	mxi, myi := s.sim.MoonOrigin()
	mx, my := float64(mxi), float64(myi)
	const md = skysim.MoonDots
	// The moon blots out the stars behind it, lit or not, as in smooth.
	for i, st := range s.sim.Stars() {
		if st.X >= mxi-2 && st.X < mxi+md+2 && st.Y >= myi-4 && st.Y < myi+md+4 {
			continue
		}
		if st.Y >= s.sim.Limit() {
			continue
		}
		paintStar(p, i, st, s.sim.Twinkling(st))
	}

	phase := skysim.MoonPhase(now)
	illum := (1 - math.Cos(2*math.Pi*phase)) / 2
	cx, cy := mx+md/2, my+md/2
	p.glow(cx, cy, moonHaloR, moonHalo, 0.12+0.25*illum)
	X, Y := p.px(cx, cy)
	rx, ry := md/2*p.r, md/2*p.r
	// The dark limb, faintly in earthshine, then the lit part on top.
	p.c.Ellipse(X, Y, rx, ry, 0, moonDark, 0.35)
	s.pts = moonLit(s.pts[:0], phase, X, Y, rx, ry)
	p.c.Polygon(s.pts, moonCol, 1)
	// A faint brighter middle on the lit side, so it reads as a sphere.
	if illum > 0.05 {
		lx := X + rx*0.25*litSide(phase)*(1-illum)
		p.c.Glow(lx, Y, rx*0.7, ry*0.7, scene.RGB{R: 245, G: 245, B: 250}, 0.12*illum)
	}
}

// litSide is +1 when the lit part is on the right (waxing), -1 on the left.
func litSide(phase float64) float64 {
	if phase < 0.5 {
		return 1
	}
	return -1
}

// moonSteps is how many points each edge of the lit polygon has.
const moonSteps = 24

// moonLit appends the outline of the moon's lit part at phase to pts: the
// limb on the lit side and the terminator, an ellipse half, back. It is
// the region skysim.MoonLit describes, for a disc of radii rx, ry at (x, y).
func moonLit(pts [][2]float64, phase, x, y, rx, ry float64) [][2]float64 {
	side := litSide(phase)
	k := math.Cos(2 * math.Pi * phase) // the terminator's u at v=0, waxing
	for i := range moonSteps + 1 {
		a := math.Pi * float64(i) / moonSteps // top to bottom
		v, w := -math.Cos(a), math.Sin(a)
		pts = append(pts, [2]float64{x + side*w*rx, y + v*ry})
	}
	for i := moonSteps; i >= 0; i-- {
		a := math.Pi * float64(i) / moonSteps
		v, w := -math.Cos(a), math.Sin(a)
		pts = append(pts, [2]float64{x + side*k*w*rx, y + v*ry})
	}
	return pts
}

// hash is a fixed value in [0, 1) for the ids i and j.
func hash(i, j int) float64 {
	z := uint64(i)*0x9e3779b97f4a7c15 ^ uint64(j)*0xbf58476d1ce4e5b9 ^ 0x5ca1ab1e
	z ^= z >> 30
	z *= 0xbf58476d1ce4e5b9
	z ^= z >> 27
	z *= 0x94d049bb133111eb
	z ^= z >> 31
	return float64(z>>11) / (1 << 53)
}

// paintStar draws star i as a soft point, its brightness varied by a hash
// of its index so nothing flickers; a twinkling star flares into a small
// four-pointed glint, as smooth's does.
func paintStar(p *painter, i int, st skysim.Star, twinkling bool) {
	x, y := float64(st.X)+0.5, float64(st.Y)+0.5 // the dot's centre
	X, Y := p.px(x, y)
	k := hash(i, 1)
	room := p.room(Y)
	if room <= 0 {
		return
	}
	if !twinkling {
		p.glow(x, y, 1.4, starCol, 0.25+0.2*k)
		p.c.Disc(X, Y, min(0.28*p.dx*(0.8+0.4*k), room), starCol, 0.6+0.35*k)
		return
	}
	p.glow(x, y, 3, starBright, 0.5)
	arm := 1.6
	r := max(0.12*p.dx, 0.4)
	p.c.Line(X-arm*p.dx, Y, X+arm*p.dx, Y, r, starBright, 0.7)
	down := min(arm*p.dy, room-r)
	p.c.Line(X, Y-arm*p.dy, X, Y+max(down, 0), r, starBright, 0.7)
	p.c.Disc(X, Y, min(0.4*p.dx, room), starBright, 1)
}
