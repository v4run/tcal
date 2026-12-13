// Package seasons is the pixel seasons background: the smooth seasons
// particles (snow, tumbling petals, blinking fireflies, swaying leaves, by
// the month the calendar shows) drawn as soft shapes into a pixels.Canvas,
// plus pixel holiday art where it exists. On an active holiday that has no
// pixel art, the whole background is handed to the smooth seasons scene, so
// the holiday still gets its braille art.
package seasons

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/pixel/eventart"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	smoothseasons "github.com/v4run/tcal/internal/smooth/seasons"
)

var (
	_ pixels.Scene      = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.Clocked     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
)

// newArt makes the pixel art for a holiday, nil if it has none. A variable so
// tests can force the handoff to smooth seasons, which no known holiday needs
// now but a future one without pixel art would.
var newArt = eventart.New

// SetArtForTest replaces the art constructor and returns a function that
// restores it. It exists only so other packages' tests can force a handoff;
// do not call it elsewhere.
func SetArtForTest(f func(events.Kind, *rand.Rand) eventart.Art) (restore func()) {
	old := newArt
	newArt = f
	return func() { newArt = old }
}

const step = 33 * time.Millisecond

// Particle density and motion, copied from internal/smooth/seasons so both
// backgrounds move alike. Positions are in cells, speeds per second.
var cellsPer = map[smoothseasons.Season]int{
	smoothseasons.Winter: 90,
	smoothseasons.Spring: 150,
	smoothseasons.Summer: 150,
	smoothseasons.Autumn: 160,
}

const (
	snowMinSpeed, snowSpread = 1.2, 1.2 // rows
	snowSway, snowRate       = 0.8, 0.5 // columns, radians
	petalMinSpeed            = 0.6      // rows
	petalSpread              = 0.6
	petalDrift               = 0.6 // columns, rightward breeze
	petalSway, petalRate     = 1.5, 0.8
	leafMinSpeed, leafSpread = 0.8, 0.6 // rows
	leafSway, leafRate       = 3.0, 1.0

	flySpeed   = 0.8 // cells per second
	flyTurn    = 2.0 // radians per second, at most
	flyGlow    = 1.2 // seconds a blink lasts
	flyMinWait = 1.5 // seconds dark between blinks
	flyWait    = 4.0
)

// Colours, copied from internal/smooth/seasons.
var (
	snowCol  = scene.RGB{R: 220, G: 225, B: 235}
	petalCol = scene.RGB{R: 230, G: 160, B: 190}
	flyCol   = scene.RGB{R: 230, G: 220, B: 120}
	leafCols = []scene.RGB{{R: 210, G: 120, B: 50}, {R: 190, G: 150, B: 60}}
)

// Shape sizes, in cell widths so shapes stay round on tall cells.
const (
	snowMinR, snowMaxR = 0.12, 0.3 // flake radius, far to near
	petalRX, petalRY   = 0.45, 0.24
	flyR, flyGlowR     = 0.16, 1.6
	leafLen, leafHalf  = 0.75, 0.3 // tip to centre, half width
)

type particle struct {
	x, y  float64 // position in cells
	x0    float64 // sway centre column
	speed float64 // rows per second (fireflies: cells per second)
	depth float64 // 0 far .. 1 near; scales snow size, alpha and speed
	phase float64 // sway / tumble phase, radians
	head  float64 // fireflies: heading, radians
	glow  float64 // fireflies: seconds into the blink cycle; <0 is dark wait
}

// Scene is a field of seasonal particles over a w×h-cell screen.
type Scene struct {
	rng    *rand.Rand
	w, h   int
	season smoothseasons.Season
	ps     []particle

	events   bool
	birthday *events.MonthDay
	event    events.Kind
	hasEvent bool
	art      eventart.Art

	// handoff is set while a holiday without pixel art is active; inner,
	// created on the first handoff from innerRng, then draws everything.
	handoff  bool
	innerRng *rand.Rand
	inner    *smoothseasons.Scene

	// now and shown are SetTime's last arguments, for Smooth.
	now, shown time.Time
	timed      bool

	leafPts [8][2]float64 // scratch outline, reused every Paint
}

// New returns a w×h scene that draws randomness from rng. Nothing is drawn
// until the first SetTime. The first two values drawn from rng seed the
// smooth scene used for handoffs.
func New(w, h int, rng *rand.Rand) *Scene {
	s := &Scene{rng: rng, innerRng: rand.New(rand.NewPCG(rng.Uint64(), rng.Uint64()))}
	s.Resize(w, h)
	return s
}

// Interval is the delay between Ticks.
func (s *Scene) Interval() time.Duration { return step }

// Tick advances one interval.
func (s *Scene) Tick() { s.Step(step) }

// Resize changes the screen size and rescatters the particles.
func (s *Scene) Resize(w, h int) {
	s.w, s.h = max(w, 0), max(h, 0)
	s.reset()
	if s.art != nil {
		s.art.Resize(s.w, s.h)
	}
	if s.inner != nil {
		s.inner.Resize(s.w, s.h)
	}
}

// EnableEvents turns on holiday events, including the birthday if non-nil.
func (s *Scene) EnableEvents(birthday *events.MonthDay) {
	s.events = true
	s.birthday = birthday
}

// Season returns the season of the shown month.
func (s *Scene) Season() smoothseasons.Season { return s.season }

// Painting reports whether the scene paints pixels; false while a holiday
// without pixel art is active and the smooth scene draws glyphs instead.
func (s *Scene) Painting() bool { return !s.handoff }

// SetTime switches the season to that of the shown month and, with events
// enabled, the holiday to the one active at now, handing off to the smooth
// scene when that holiday has no pixel art.
func (s *Scene) SetTime(now, shown time.Time) {
	s.now, s.shown, s.timed = now, shown, true
	if se := smoothseasons.SeasonOf(shown.Month()); se != s.season {
		s.season = se
		s.reset()
	}
	if !s.events {
		return
	}
	occ, ok := events.Active(now, s.birthday)
	if ok != s.hasEvent || occ.Kind != s.event {
		s.event, s.hasEvent = occ.Kind, ok
		s.art = nil
		if ok {
			s.art = newArt(occ.Kind, rand.New(rand.NewPCG(s.rng.Uint64(), s.rng.Uint64())))
		}
		if s.art != nil {
			s.art.Resize(s.w, s.h)
		}
	}
	if s.art != nil {
		s.art.SetTime(now, occ)
	}
	s.handoff = ok && s.art == nil
	if s.handoff && s.inner == nil {
		s.inner = smoothseasons.New(s.w, s.h, s.innerRng)
		s.inner.EnableEvents(s.birthday)
	}
	if s.inner != nil {
		s.inner.SetTime(now, shown)
	}
}

// Smooth returns the smooth scene that continues this one: the inner scene
// used for handoffs, created if need be, sized to the current screen and set
// to the last time. The caller steps it from then on.
func (s *Scene) Smooth() scene.Scene {
	if s.inner == nil {
		s.inner = smoothseasons.New(s.w, s.h, s.innerRng)
		if s.events {
			s.inner.EnableEvents(s.birthday)
		}
		if s.timed {
			s.inner.SetTime(s.now, s.shown)
		}
	}
	return s.inner
}

// Glyph returns 0 while painting; during a handoff, the smooth scene's glyph.
func (s *Scene) Glyph(x, y int, b scene.Box) rune {
	if !s.handoff {
		return 0
	}
	return s.inner.Glyph(x, y, b)
}

// RGB returns the colour of the glyph at (x, y) during a handoff.
func (s *Scene) RGB(x, y int, b scene.Box) scene.RGB {
	if !s.handoff {
		return scene.RGB{}
	}
	return s.inner.RGB(x, y, b)
}

// reset scatters a fresh set of particles over the whole screen.
func (s *Scene) reset() {
	s.ps = s.ps[:0]
	if s.season != smoothseasons.None && s.w > 0 && s.h > 0 {
		for range max(1, s.w*s.h/cellsPer[s.season]) {
			s.ps = append(s.ps, s.spawn(s.rng.Float64()*float64(s.h)))
		}
	}
}

// spawn returns a new particle at row y and a random column.
func (s *Scene) spawn(y float64) particle {
	x := s.rng.Float64() * float64(s.w)
	p := particle{x: x, y: y, x0: x, phase: s.rng.Float64() * 2 * math.Pi}
	switch s.season {
	case smoothseasons.Winter:
		p.depth = s.rng.Float64()
		p.speed = snowMinSpeed + snowSpread*p.depth
	case smoothseasons.Spring:
		p.speed = petalMinSpeed + petalSpread*s.rng.Float64()
	case smoothseasons.Summer:
		p.speed = flySpeed
		p.head = p.phase
		p.glow = -s.rng.Float64() * (flyMinWait + flyWait)
	case smoothseasons.Autumn:
		p.speed = leafMinSpeed + leafSpread*s.rng.Float64()
	}
	return p
}

// Step advances every particle and the holiday art by dt; during a handoff
// it advances the smooth scene instead.
func (s *Scene) Step(dt time.Duration) {
	dt = max(dt, 0)
	if s.handoff {
		s.inner.Step(dt)
		return
	}
	if s.art != nil {
		s.art.Step(dt)
	}
	sec := dt.Seconds()
	w, h := float64(s.w), float64(s.h)
	for i := range s.ps {
		p := &s.ps[i]
		switch s.season {
		case smoothseasons.Winter:
			p.y += p.speed * sec
			p.phase += snowRate * sec
			p.x = p.x0 + snowSway*math.Sin(p.phase)
		case smoothseasons.Spring:
			p.y += p.speed * sec
			p.x0 += petalDrift * sec
			p.phase += petalRate * sec
			p.x = p.x0 + petalSway*math.Sin(p.phase)
		case smoothseasons.Summer:
			p.head += (s.rng.Float64()*2 - 1) * flyTurn * sec
			p.x = wrap(p.x+math.Cos(p.head)*p.speed*sec, w)
			p.y = wrap(p.y+math.Sin(p.head)*p.speed*sec*0.5, h)
			if p.glow += sec; p.glow > flyGlow {
				p.glow = -(flyMinWait + flyWait*s.rng.Float64())
			}
		case smoothseasons.Autumn:
			p.y += p.speed * sec
			p.phase += leafRate * sec
			p.x = p.x0 + leafSway*math.Sin(p.phase)
		}
		if s.season != smoothseasons.Summer {
			if p.y >= h {
				*p = s.spawn(0)
			}
			p.x0 = wrap(p.x0, w)
		}
	}
}

func wrap(x, w float64) float64 {
	if w <= 0 {
		return 0
	}
	x = math.Mod(x, w)
	if x < 0 {
		x += w
	}
	return x
}

// Paint draws the particles, then the holiday art, onto c. It only draws:
// the caller clears c before each frame. It draws nothing during a handoff.
func (s *Scene) Paint(c *pixels.Canvas, b scene.Box) {
	if s.handoff {
		return
	}
	cw, ch := c.Cell()
	for i := range s.ps {
		p := &s.ps[i]
		x, y := wrap(p.x, float64(s.w))*cw, p.y*ch
		switch s.season {
		case smoothseasons.Winter:
			r := (snowMinR + (snowMaxR-snowMinR)*p.depth) * cw
			a := 0.45 + 0.5*p.depth
			c.Glow(x, y, r*3, r*3, snowCol, 0.18*a)
			c.Disc(x, y, r, snowCol, a)
		case smoothseasons.Spring:
			// Tumbling: the petal turns with the phase and foreshortens
			// as it flips edge-on.
			ry := petalRY * cw * (0.45 + 0.55*math.Abs(math.Cos(p.phase*1.7)))
			c.Ellipse(x, y, petalRX*cw, ry, p.phase, petalCol, 0.8)
		case smoothseasons.Summer:
			if p.glow < 0 {
				continue
			}
			env := math.Sin(math.Pi * p.glow / flyGlow)
			// A wide faint halo around a tighter bright one.
			c.Glow(x, y, flyGlowR*cw, flyGlowR*cw, flyCol, 0.5*env)
			c.Glow(x, y, flyGlowR*cw/3, flyGlowR*cw/3, flyCol, 0.6*env)
			c.Disc(x, y, flyR*cw, flyCol, env)
		case smoothseasons.Autumn:
			// Lean with the sway (cos is the sideways velocity), each leaf
			// with one of three resting tilts.
			c.Polygon(s.leaf(x, y, cw, 0.7*math.Cos(p.phase)+float64(i%3-1)*0.5), leafCols[i%len(leafCols)], 0.85)
		}
	}
	if s.art != nil {
		s.art.Paint(c, b)
	}
}

// leaf returns a pointed leaf outline centred at (x, y), rotated by angle.
// The slice is a scratch buffer, overwritten by the next call.
func (s *Scene) leaf(x, y, cw, angle float64) [][2]float64 {
	l, hw := leafLen*cw, leafHalf*cw
	sin, cos := math.Sincos(angle)
	// Along the midrib from tip to tip, bulging on both sides.
	local := [...][2]float64{
		{-l, 0}, {-l / 2, -hw * 0.85}, {0, -hw}, {l / 2, -hw * 0.6},
		{l, 0}, {l / 2, hw * 0.6}, {0, hw}, {-l / 2, hw * 0.85},
	}
	pts := s.leafPts[:]
	for i, q := range local {
		pts[i] = [2]float64{x + q[0]*cos - q[1]*sin, y + q[0]*sin + q[1]*cos}
	}
	return pts
}
