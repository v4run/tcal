// Package treesim is the trees simulation: a large tree in each margin
// beside the calendar that follows the season of the month on screen.
// Blossoms drift off them in spring, a leaf now and then in summer, many in
// autumn, and snow slips off bare branches in winter. Fallen leaves rest on
// the ground for a while, then fade. A bird hops between perches, and
// holidays add their own things.
//
// It holds the state and stepping only; renderers read it through its
// accessors and draw it. All positions are in dots: two per column and
// four per row of the screen.
package treesim

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/scene"
	"github.com/v4run/tcal/internal/smooth/eventart"
	"github.com/v4run/tcal/internal/smooth/seasons"
)

// minMargin is the narrowest margin, in columns, that gets a tree.
const minMargin = 12

// A tree is at most maxTreeCols columns wide and maxTreeH of the screen
// tall, however wide its margin.
const (
	maxTreeCols = 36
	maxTreeH    = 0.75
)

// A fallen leaf rests RestTime seconds on the ground, then fades over
// FadeTime seconds.
const RestTime, FadeTime = 8.0, 3.0

const (
	fallSpeed = 6.0  // dots per second, downwards
	swayAmp   = 3.0  // dots
	gustMin   = 8.0  // seconds between gusts, at least
	gustVar   = 10.0 // extra random seconds
	gustLen   = 2.5  // seconds a gust lasts
	gustPush  = 10.0 // dots per second of sideways push at a gust's peak
	maxDepth  = 5    // branchings from trunk to twig
)

// look is how a season dresses the trees.
type look struct {
	crown   []scene.RGB // leaf colours, picked per dot pair
	fill    float64     // fraction of a cluster's dot pairs drawn
	accent  scene.RGB   // blossoms in spring
	accentP float64     // fraction of drawn pairs in the accent colour
	fall    []scene.RGB // colours of what falls
	rate    float64     // falling things per tree per second
	ground  scene.RGB
	bare    bool // winter: no leaves, snow along the branches
	// carpet is how thickly fallen leaves already cover the ground, and
	// carpetCol their colours.
	carpet    float64
	carpetCol []scene.RGB
	snow      bool // snow falls across the screen
}

var looks = map[seasons.Season]look{
	seasons.Spring: {
		crown:  []scene.RGB{{R: 120, G: 170, B: 90}, {R: 100, G: 155, B: 80}},
		fill:   0.42,
		accent: scene.RGB{R: 230, G: 170, B: 190}, accentP: 0.4,
		fall:   []scene.RGB{{R: 230, G: 170, B: 190}, {R: 240, G: 200, B: 210}},
		rate:   0.5,
		ground: scene.RGB{R: 85, G: 125, B: 65},
		carpet: 0.35, carpetCol: []scene.RGB{{R: 230, G: 170, B: 190}, {R: 240, G: 200, B: 210}},
	},
	seasons.Summer: {
		crown:  []scene.RGB{{R: 60, G: 120, B: 60}, {R: 80, G: 140, B: 70}, {R: 50, G: 105, B: 55}},
		fill:   0.6,
		fall:   []scene.RGB{{R: 90, G: 145, B: 70}},
		rate:   0.08,
		ground: scene.RGB{R: 75, G: 120, B: 60},
		carpet: 0.15, carpetCol: []scene.RGB{{R: 90, G: 145, B: 70}, {R: 125, G: 100, B: 60}},
	},
	seasons.Autumn: {
		crown:  []scene.RGB{{R: 200, G: 110, B: 45}, {R: 210, G: 160, B: 60}, {R: 170, G: 70, B: 40}},
		fill:   0.38,
		fall:   []scene.RGB{{R: 200, G: 110, B: 45}, {R: 210, G: 160, B: 60}, {R: 170, G: 70, B: 40}},
		rate:   1.2,
		ground: scene.RGB{R: 125, G: 100, B: 65},
		carpet: 1, carpetCol: []scene.RGB{{R: 200, G: 110, B: 45}, {R: 210, G: 160, B: 60}, {R: 170, G: 70, B: 40}, {R: 140, G: 90, B: 50}},
	},
	seasons.Winter: {
		fall:   []scene.RGB{{R: 220, G: 225, B: 235}},
		rate:   0.3,
		ground: scene.RGB{R: 195, G: 200, B: 210},
		bare:   true,
		carpet: 0.9, carpetCol: []scene.RGB{{R: 215, G: 220, B: 230}, {R: 200, G: 205, B: 218}},
		snow: true,
	},
}

// Look is how the season (and holiday) dresses the trees.
type Look struct {
	Crown   []scene.RGB // leaf colours, picked per dot pair
	Fill    float64     // fraction of a cluster's dot pairs drawn
	Accent  scene.RGB   // blossoms in spring
	AccentP float64     // fraction of drawn pairs in the accent colour
	Fall    []scene.RGB // colours of what falls
	Ground  scene.RGB
	Bare    bool // winter: no leaves, snow along the branches
	Snow    bool // snow falls across the screen
}

// Limb is one branch segment, in dots relative to the tree's foot, y up.
type Limb struct {
	X0, Y0, X1, Y1 float64
	Width          float64 // dots
}

// Tip is a leaf cluster at the end of a twig, in dots relative to the
// tree's foot, y up.
type Tip struct{ X, Y, R float64 }

// Tree is one tree.
type Tree struct {
	BaseX  float64 // dot column of the trunk's foot
	Height float64 // dots from foot to the top of the crown
	Phase  float64 // of its sway
	Seed   int     // fixes its leaf pattern and decorations
	Limbs  []Limb
	Tips   []Tip
}

// Leaf is something falling from a tree, or resting on the ground, in
// screen dots.
type Leaf struct {
	X, Y  float64
	Phase float64 // of its sway, or turning
	Col   scene.RGB
	Rest  float64 // seconds on the ground; < 0 while falling
	x0    float64 // where it sways about
}

// Sim is the trees simulation.
type Sim struct {
	rng    *rand.Rand
	w, h   int
	t      float64
	season seasons.Season
	box    scene.Box // the calendar box the trees are fitted around
	boxSet bool
	seeds  [2]uint64 // tree shapes, fixed per side across re-layouts
	trees  []Tree
	leaves []Leaf
	carpet []Leaf  // leaves already on the ground; they stay
	flakes []Leaf  // falling snow, in winter; Rest holds each flake's speed
	gustIn float64 // seconds until the next gust
	gustT  float64 // seconds into the current gust, or -1
	bird   *bird   // nil until there is somewhere to perch

	// Holiday events: whether they are on, the birthday, and the active
	// event that the trees celebrate, if any.
	events   bool
	birthday *events.MonthDay
	event    events.Kind
	hasEvent bool
	sky      []SkyFire // New Year fireworks, while they go off
	fwRate   float64   // their launches per second
}

// New returns a simulation for a w×h cell screen that draws randomness
// from rng.
func New(w, h int, rng *rand.Rand) *Sim {
	s := &Sim{rng: rng, season: seasons.SeasonOf(time.Now().Month()), gustT: -1}
	s.seeds = [2]uint64{rng.Uint64(), rng.Uint64()}
	s.gustIn = gustMin + rng.Float64()*gustVar
	s.Resize(w, h)
	return s
}

// SetTime switches to the season of the shown month and, with events
// enabled, to the holiday active at now. It reports whether the season or
// event changed, after which renderers should redraw.
func (s *Sim) SetTime(now, shown time.Time) (changed bool) {
	if se := seasons.SeasonOf(shown.Month()); se != s.season {
		s.season = se
		s.leaves, s.flakes = nil, nil
		changed = true
	}
	if s.events {
		occ, ok := events.Active(now, s.birthday)
		if ok && !Celebrates(occ.Kind) {
			ok = false
		}
		if ok != s.hasEvent || occ.Kind != s.event {
			s.event, s.hasEvent = occ.Kind, ok
			s.placeFireworks()
			changed = true
		}
		if ok && occ.Kind == events.NewYear {
			s.fwRate = eventart.NewYearRate(now)
		}
	}
	if changed {
		s.spread()
	}
	return changed
}

// Resize changes the screen size, in cells, and refits the trees.
func (s *Sim) Resize(w, h int) {
	s.w, s.h = max(w, 0), max(h, 0)
	s.layout()
}

// SetBox tells the simulation where the calendar box is, and refits the
// trees around a new one, reporting whether it did. An empty box also
// comes from cells drawn behind the calendar, so it only counts before any
// real box has been seen.
func (s *Sim) SetBox(b scene.Box) (refit bool) {
	if b == s.box || (b.Y0 == -1 && s.boxSet) {
		return false
	}
	s.box, s.boxSet = b, true
	s.layout()
	return true
}

// Size is the screen size, in cells.
func (s *Sim) Size() (w, h int) { return s.w, s.h }

// Time is the seconds simulated so far.
func (s *Sim) Time() float64 { return s.t }

// Season is the season shown.
func (s *Sim) Season() seasons.Season { return s.season }

// Ground is the dot row the trees stand on.
func (s *Sim) Ground() float64 { return float64(s.h*4 - 2) }

// Look is how the trees are dressed now.
func (s *Sim) Look() Look {
	lk := s.look()
	return Look{
		Crown:   append([]scene.RGB(nil), lk.crown...),
		Fill:    lk.fill,
		Accent:  lk.accent,
		AccentP: lk.accentP,
		Fall:    append([]scene.RGB(nil), lk.fall...),
		Ground:  lk.ground,
		Bare:    lk.bare,
		Snow:    lk.snow,
	}
}

// Trees are the trees, left first. The slice and the trees' limbs and tips
// are the simulation's own: read them, don't change them.
func (s *Sim) Trees() []Tree { return s.trees }

// Leaves are the leaves falling and resting on the ground. The slice is
// the simulation's own: read it, don't change it.
func (s *Sim) Leaves() []Leaf { return s.leaves }

// Carpet is the season's fallen leaves, which stay on the ground. The
// slice is the simulation's own: read it, don't change it.
func (s *Sim) Carpet() []Leaf { return s.carpet }

// Flakes is the falling snow in winter; each flake's Rest is its speed.
// The slice is the simulation's own: read it, don't change it.
func (s *Sim) Flakes() []Leaf { return s.flakes }

// layout fits a tree into each margin beside the calendar box, or into the
// outer thirds of an empty screen.
func (s *Sim) layout() {
	s.trees, s.leaves, s.bird = nil, nil, nil
	if s.w == 0 || s.h < 6 {
		return
	}
	left, right := [2]int{0, s.w * 35 / 100}, [2]int{s.w * 65 / 100, s.w}
	if s.boxSet && s.box.Y0 != -1 {
		left, right = [2]int{0, s.box.X0}, [2]int{s.box.X1, s.w}
	}
	for i, m := range [][2]int{left, right} {
		if m[1]-m[0] < minMargin {
			continue
		}
		rng := rand.New(rand.NewPCG(s.seeds[i], 7))
		s.trees = append(s.trees, grow(rng, float64(m[0]*2), float64(m[1]*2), float64(s.h*4-2)))
	}
	s.spread()
	s.placeFireworks()
}

// Snowfall: one flake per flakeArea cells, falling flakeSpeed dots per
// second (give or take 30%), swaying as they go.
const (
	flakeArea  = 60
	flakeSpeed = 5.0
)

// stepSnow keeps the winter snowfall going: flakes fall and sway, drift in
// gusts, and start again at the top once they reach the ground.
func (s *Sim) stepSnow(sec float64) {
	if !s.look().snow || s.w == 0 || s.h == 0 {
		s.flakes = nil
		return
	}
	W, ground := float64(s.w*2), float64(s.h*4-2)
	// The first flakes fill the sky; later ones start at the top.
	first := len(s.flakes) == 0
	for range s.w*s.h/flakeArea - len(s.flakes) {
		x, y := s.rng.Float64()*W, -s.rng.Float64()*4
		if first {
			y = s.rng.Float64() * ground
		}
		s.flakes = append(s.flakes, Leaf{X: x, x0: x, Y: y,
			Phase: s.rng.Float64() * 2 * math.Pi,
			Rest:  flakeSpeed * (0.7 + 0.6*s.rng.Float64())})
	}
	wind := s.wind()
	for i := range s.flakes {
		f := &s.flakes[i]
		f.Phase += 0.9 * sec
		f.Y += f.Rest * sec
		f.x0 += wind * 0.8 * sec
		f.X = f.x0 + 1.5*math.Sin(f.Phase)
		if f.Y >= ground || f.X < -3 || f.X > W+3 {
			f.x0 = s.rng.Float64() * W
			f.X, f.Y = f.x0, -s.rng.Float64()*4
		}
	}
}

// spread scatters the season's fallen leaves on the ground: piled around
// each trunk, thinning out between the trees. The same layout and season
// always give the same carpet.
func (s *Sim) spread() {
	s.carpet = nil
	lk := s.look()
	if lk.carpet == 0 {
		return
	}
	rng := rand.New(rand.NewPCG(s.seeds[0]^s.seeds[1], uint64(s.season)))
	ground := float64(s.h*4 - 2)
	add := func(x, y float64) {
		if x >= 0 && x < float64(s.w*2-1) {
			s.carpet = append(s.carpet, Leaf{X: x, Y: y, Col: lk.carpetCol[rng.IntN(len(lk.carpetCol))]})
		}
	}
	for _, t := range s.trees {
		spread := 0.0
		for _, tp := range t.Tips {
			spread = max(spread, math.Abs(tp.X)+tp.R)
		}
		for range int(lk.carpet * spread * 0.8) {
			dx := rng.NormFloat64() * spread * 0.5
			y := ground
			if math.Abs(dx) < spread*0.25 && rng.Float64() < 0.35 {
				y-- // a little pile near the trunk
			}
			add(t.BaseX+dx, y)
		}
	}
	for range int(lk.carpet * float64(s.w) * 0.12) {
		add(rng.Float64()*float64(s.w*2), ground)
	}
}

// grow builds a branching tree that fits between dot columns x0 and x1 and
// is at most maxH dots tall, its foot on the ground.
func grow(rng *rand.Rand, x0, x1, maxH float64) Tree {
	t := Tree{Phase: rng.Float64() * 2 * math.Pi, Seed: rng.IntN(1 << 20)}
	var branch func(x, y, angle, length, width float64, depth int)
	branch = func(x, y, angle, length, width float64, depth int) {
		ex, ey := x+length*math.Sin(angle), y+length*math.Cos(angle)
		t.Limbs = append(t.Limbs, Limb{x, y, ex, ey, width})
		if depth == maxDepth {
			t.Tips = append(t.Tips, Tip{ex, ey, length * 0.9})
			return
		}
		if depth >= maxDepth-1 {
			t.Tips = append(t.Tips, Tip{ex, ey, length * 0.7})
		}
		n := 2
		if depth > 0 && rng.Float64() < 0.35 {
			n = 3
		}
		spread := 0.3 + 0.15*rng.Float64()
		for k := range n {
			a := angle + spread*(2*float64(k)/float64(n-1)-1)
			a += (rng.Float64() - 0.5) * 0.25
			a *= 0.92 // lean back toward upright
			branch(ex, ey, a, length*(0.72+0.1*rng.Float64()), width*0.65, depth+1)
		}
	}
	// A long trunk makes the tree tall rather than wide.
	branch(0, 0, (rng.Float64()-0.5)*0.1, 1.7, 0.16, 0)

	// Scale the unit tree into the margin.
	minX, maxX, maxY := 0.0, 0.0, 0.0
	for _, tp := range t.Tips {
		minX, maxX = min(minX, tp.X-tp.R), max(maxX, tp.X+tp.R)
		maxY = max(maxY, tp.Y+tp.R)
	}
	// Fit the width; stretch upward (to at most maxStretch) to fill the
	// height a narrow margin leaves unused. Leaf clusters stay round.
	const maxStretch = 1.8
	width := min(x1-x0-4, maxTreeCols*2)
	tall := min(maxH*0.92, maxH*maxTreeH)
	kx := min(width/(maxX-minX), tall/maxY)
	ky := min(tall/maxY, kx*maxStretch)
	t.BaseX = (x0+x1)/2 - (minX+maxX)/2*kx
	t.Height = maxY * ky
	for i := range t.Limbs {
		l := &t.Limbs[i]
		l.X0, l.Y0, l.X1, l.Y1 = l.X0*kx, l.Y0*ky, l.X1*kx, l.Y1*ky
		l.Width = max(1, l.Width*kx)
	}
	for i := range t.Tips {
		tp := &t.Tips[i]
		tp.X, tp.Y, tp.R = tp.X*kx, tp.Y*ky, max(2, tp.R*kx)
	}
	return t
}

// wind is the sideways push of the current gust, in dots per second.
func (s *Sim) wind() float64 {
	if s.gustT < 0 {
		return 0
	}
	return gustPush * math.Sin(math.Pi*s.gustT/gustLen)
}

// Placer maps a point of tree t (dots from its foot, y up) to the screen,
// swaying with the wind: more the higher it is, more in a gust.
func (s *Sim) Placer(t Tree) func(x, y float64) (float64, float64) {
	ground := s.Ground()
	wind := s.wind()
	sway := (0.8 + 1.5*math.Abs(wind)/gustPush) * math.Sin(s.t*1.1+t.Phase)
	sway += 2 * wind / gustPush
	return func(x, y float64) (float64, float64) {
		u := y / t.Height
		return t.BaseX + x + sway*u*u, ground - y
	}
}

// Step advances the simulation by dt.
func (s *Sim) Step(dt time.Duration) {
	sec := max(dt, 0).Seconds()
	s.t += sec
	if s.gustT >= 0 {
		if s.gustT += sec; s.gustT >= gustLen {
			s.gustT = -1
			s.gustIn = gustMin + s.rng.Float64()*gustVar
		}
	} else if s.gustIn -= sec; s.gustIn <= 0 {
		s.gustT = 0
	}

	s.stepBird(sec)
	s.stepSnow(sec)
	s.stepFireworks(dt)

	lk := s.look()
	wind := s.wind()
	for i := range s.trees {
		// Gusts shake more loose.
		if s.rng.Float64() < lk.rate*sec*(1+3*math.Abs(wind)/gustPush) {
			s.drop(&s.trees[i], lk)
		}
	}

	ground := float64(s.h*4 - 2)
	kept := s.leaves[:0]
	for _, l := range s.leaves {
		if l.Rest >= 0 {
			if l.Rest += sec; l.Rest >= RestTime+FadeTime {
				continue
			}
			kept = append(kept, l)
			continue
		}
		l.Phase += 1.6 * sec
		l.x0 += wind * sec
		l.Y += fallSpeed * sec
		l.X = l.x0 + swayAmp*math.Sin(l.Phase)
		if l.Y >= ground {
			l.Y, l.Rest = ground, 0
		}
		if l.X < -2 || l.X > float64(s.w*2)+2 {
			continue
		}
		kept = append(kept, l)
	}
	s.leaves = kept
}

// drop lets one leaf (or petal, or clump of snow) go from a random twig.
func (s *Sim) drop(t *Tree, lk look) {
	tp := t.Tips[s.rng.IntN(len(t.Tips))]
	a := s.rng.Float64() * 2 * math.Pi
	rr := tp.R * math.Sqrt(s.rng.Float64())
	x := t.BaseX + tp.X + rr*math.Cos(a)
	s.leaves = append(s.leaves, Leaf{
		X: x, x0: x,
		Y:     float64(s.h*4-2) - (tp.Y + rr*math.Sin(a)),
		Phase: s.rng.Float64() * 2 * math.Pi,
		Col:   lk.fall[s.rng.IntN(len(lk.fall))],
		Rest:  -1,
	})
}
