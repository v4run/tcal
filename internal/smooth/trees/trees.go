// Package trees is the smooth trees scene: a large tree in each margin
// beside the calendar that follows the season of the month on screen.
// Blossoms drift off them in spring, a leaf now and then in summer, many in
// autumn, and snow slips off bare branches in winter. Fallen leaves rest on
// the ground for a while, then fade.
package trees

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/dots"
	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/palette"
	"github.com/v4run/tcal/internal/scene"
	"github.com/v4run/tcal/internal/smooth/eventart"
	"github.com/v4run/tcal/internal/smooth/seasons"
)

const step = 33 * time.Millisecond

// minMargin is the narrowest margin, in columns, that gets a tree.
const minMargin = 12

// A tree is at most maxTreeCols columns wide and maxTreeH of the screen
// tall, however wide its margin.
const (
	maxTreeCols = 36
	maxTreeH    = 0.75
)

const (
	fallSpeed = 6.0  // dots per second, downwards
	swayAmp   = 3.0  // dots
	restTime  = 8.0  // seconds a fallen leaf rests before fading
	fadeTime  = 3.0  // seconds it takes to fade
	gustMin   = 8.0  // seconds between gusts, at least
	gustVar   = 10.0 // extra random seconds
	gustLen   = 2.5  // seconds a gust lasts
	gustPush  = 10.0 // dots per second of sideways push at a gust's peak
	maxDepth  = 5    // branchings from trunk to twig
)

var (
	_ scene.Scene       = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
	_ scene.Clocked     = (*Scene)(nil)
	_ scene.Colored     = (*Scene)(nil)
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

var (
	trunkCol = scene.RGB{R: 115, G: 85, B: 60}
	snowCol  = scene.RGB{R: 220, G: 225, B: 235}
	woodCol  = scene.RGB{R: 150, G: 108, B: 70}
	ironCol  = scene.RGB{R: 110, G: 110, B: 118}
	glowCol  = scene.RGB{R: 235, G: 205, B: 130}
	birdCol  = scene.RGB{R: 165, G: 165, B: 178}
)

// The bench and lamp post, in dots.
const (
	benchW  = 28
	benchH  = 12
	lampH   = 30 // the lamp's full height
	lampMin = 20 // shortest the lamp shrinks to before it is left out
	lampGap = 12 // dots between the bench and the lamp post
)

// benchArt is the bench seen from the front; '#' is wood, '|' iron.
var benchArt = []string{
	"############################",
	"..|......................|..",
	"############################",
	"..|......................|..",
	"..|......................|..",
	"..|......................|..",
	"############################",
	"############################",
	".|........................|.",
	".|........................|.",
	".|........................|.",
	".|........................|.",
}

// limb is one branch segment, in dots relative to the tree's foot, y up.
type limb struct {
	x0, y0, x1, y1 float64
	width          float64 // dots
}

// tip is a leaf cluster at the end of a twig.
type tip struct{ x, y, r float64 }

type tree struct {
	baseX  float64 // dot column of the trunk's foot
	height float64 // dots from foot to the top of the crown
	limbs  []limb
	tips   []tip
	phase  float64
	seed   int
}

// leaf is something falling from a tree, or resting on the ground.
type leaf struct {
	x, y, x0 float64
	phase    float64
	col      scene.RGB
	rest     float64 // seconds on the ground; -1 while falling
}

// Scene is the pair of trees.
type Scene struct {
	rng    *rand.Rand
	w, h   int
	t      float64
	season seasons.Season
	box    scene.Box // the calendar box the trees are fitted around
	boxSet bool
	seeds  [2]uint64 // tree shapes, fixed per side across re-layouts
	trees  []tree
	leaves []leaf
	carpet []leaf // leaves already on the ground; they stay
	flakes []leaf // falling snow, in winter; rest holds each flake's speed
	// birdCells are the cells the bird is in while a frame is drawn;
	// nothing else draws there, so leaves never hide it.
	birdCells map[[2]int]bool
	solid     bool    // drawing the bench or lamp, which the bird may share cells with
	gustIn    float64 // seconds until the next gust
	gustT     float64 // seconds into the current gust, or -1
	bird      *bird   // nil until there is somewhere to perch
	canvas    dots.Canvas

	// Holiday events: whether they are on, the birthday, and the active
	// event that this scene celebrates, if any.
	events   bool
	birthday *events.MonthDay
	event    events.Kind
	hasEvent bool
	sky      []skyFire // New Year fireworks, while they go off
	fwRate   float64   // their launches per second
}

// New returns a w×h scene that draws randomness from rng.
func New(w, h int, rng *rand.Rand) *Scene {
	s := &Scene{rng: rng, season: seasons.SeasonOf(time.Now().Month()), gustT: -1}
	s.seeds = [2]uint64{rng.Uint64(), rng.Uint64()}
	s.gustIn = gustMin + rng.Float64()*gustVar
	s.Resize(w, h)
	return s
}

// SetTime switches to the season of the shown month and, with events
// enabled, to the holiday active at now.
func (s *Scene) SetTime(now, shown time.Time) {
	changed := false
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
		s.render()
	}
}

// Interval is the delay between Ticks.
func (s *Scene) Interval() time.Duration { return step }

// Tick advances one interval.
func (s *Scene) Tick() { s.Step(step) }

// Resize changes the screen size and refits the trees.
func (s *Scene) Resize(w, h int) {
	s.w, s.h = max(w, 0), max(h, 0)
	s.canvas.Reset(s.w, s.h)
	s.layout()
	s.render()
}

// layout fits a tree into each margin beside the calendar box, or into the
// outer thirds of an empty screen.
func (s *Scene) layout() {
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

var flakeCol = scene.RGB{R: 205, G: 210, B: 222}

// stepSnow keeps the winter snowfall going: flakes fall and sway, drift in
// gusts, and start again at the top once they reach the ground.
func (s *Scene) stepSnow(sec float64) {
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
		s.flakes = append(s.flakes, leaf{x: x, x0: x, y: y,
			phase: s.rng.Float64() * 2 * math.Pi,
			rest:  flakeSpeed * (0.7 + 0.6*s.rng.Float64())})
	}
	wind := s.wind()
	for i := range s.flakes {
		f := &s.flakes[i]
		f.phase += 0.9 * sec
		f.y += f.rest * sec
		f.x0 += wind * 0.8 * sec
		f.x = f.x0 + 1.5*math.Sin(f.phase)
		if f.y >= ground || f.x < -3 || f.x > W+3 {
			f.x0 = s.rng.Float64() * W
			f.x, f.y = f.x0, -s.rng.Float64()*4
		}
	}
}

// spread scatters the season's fallen leaves on the ground: piled around
// each trunk, thinning out between the trees. The same layout and season
// always give the same carpet.
func (s *Scene) spread() {
	s.carpet = nil
	lk := s.look()
	if lk.carpet == 0 {
		return
	}
	rng := rand.New(rand.NewPCG(s.seeds[0]^s.seeds[1], uint64(s.season)))
	ground := float64(s.h*4 - 2)
	add := func(x, y float64) {
		if x >= 0 && x < float64(s.w*2-1) {
			s.carpet = append(s.carpet, leaf{x: x, y: y, col: lk.carpetCol[rng.IntN(len(lk.carpetCol))]})
		}
	}
	for _, t := range s.trees {
		spread := 0.0
		for _, tp := range t.tips {
			spread = max(spread, math.Abs(tp.x)+tp.r)
		}
		for range int(lk.carpet * spread * 0.8) {
			dx := rng.NormFloat64() * spread * 0.5
			y := ground
			if math.Abs(dx) < spread*0.25 && rng.Float64() < 0.35 {
				y-- // a little pile near the trunk
			}
			add(t.baseX+dx, y)
		}
	}
	for range int(lk.carpet * float64(s.w) * 0.12) {
		add(rng.Float64()*float64(s.w*2), ground)
	}
}

// grow builds a branching tree that fits between dot columns x0 and x1 and
// is at most maxH dots tall, its foot on the ground.
func grow(rng *rand.Rand, x0, x1, maxH float64) tree {
	t := tree{phase: rng.Float64() * 2 * math.Pi, seed: rng.IntN(1 << 20)}
	var branch func(x, y, angle, length, width float64, depth int)
	branch = func(x, y, angle, length, width float64, depth int) {
		ex, ey := x+length*math.Sin(angle), y+length*math.Cos(angle)
		t.limbs = append(t.limbs, limb{x, y, ex, ey, width})
		if depth == maxDepth {
			t.tips = append(t.tips, tip{ex, ey, length * 0.9})
			return
		}
		if depth >= maxDepth-1 {
			t.tips = append(t.tips, tip{ex, ey, length * 0.7})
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
	for _, tp := range t.tips {
		minX, maxX = min(minX, tp.x-tp.r), max(maxX, tp.x+tp.r)
		maxY = max(maxY, tp.y+tp.r)
	}
	// Fit the width; stretch upward (to at most maxStretch) to fill the
	// height a narrow margin leaves unused. Leaf clusters stay round.
	const maxStretch = 1.8
	width := min(x1-x0-4, maxTreeCols*2)
	tall := min(maxH*0.92, maxH*maxTreeH)
	kx := min(width/(maxX-minX), tall/maxY)
	ky := min(tall/maxY, kx*maxStretch)
	t.baseX = (x0+x1)/2 - (minX+maxX)/2*kx
	t.height = maxY * ky
	for i := range t.limbs {
		l := &t.limbs[i]
		l.x0, l.y0, l.x1, l.y1 = l.x0*kx, l.y0*ky, l.x1*kx, l.y1*ky
		l.width = max(1, l.width*kx)
	}
	for i := range t.tips {
		tp := &t.tips[i]
		tp.x, tp.y, tp.r = tp.x*kx, tp.y*ky, max(2, tp.r*kx)
	}
	return t
}

// wind is the sideways push of the current gust, in dots per second.
func (s *Scene) wind() float64 {
	if s.gustT < 0 {
		return 0
	}
	return gustPush * math.Sin(math.Pi*s.gustT/gustLen)
}

// Step advances the animation by dt.
func (s *Scene) Step(dt time.Duration) {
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
		if l.rest >= 0 {
			if l.rest += sec; l.rest >= restTime+fadeTime {
				continue
			}
			kept = append(kept, l)
			continue
		}
		l.phase += 1.6 * sec
		l.x0 += wind * sec
		l.y += fallSpeed * sec
		l.x = l.x0 + swayAmp*math.Sin(l.phase)
		if l.y >= ground {
			l.y, l.rest = ground, 0
		}
		if l.x < -2 || l.x > float64(s.w*2)+2 {
			continue
		}
		kept = append(kept, l)
	}
	s.leaves = kept
	s.render()
}

// drop lets one leaf (or petal, or clump of snow) go from a random twig.
func (s *Scene) drop(t *tree, lk look) {
	tp := t.tips[s.rng.IntN(len(t.tips))]
	a := s.rng.Float64() * 2 * math.Pi
	rr := tp.r * math.Sqrt(s.rng.Float64())
	x := t.baseX + tp.x + rr*math.Cos(a)
	s.leaves = append(s.leaves, leaf{
		x: x, x0: x,
		y:     float64(s.h*4-2) - (tp.y + rr*math.Sin(a)),
		phase: s.rng.Float64() * 2 * math.Pi,
		col:   lk.fall[s.rng.IntN(len(lk.fall))],
		rest:  -1,
	})
}

// Glyph returns the rune at screen (x, y), or 0 for empty. When it sees a
// new calendar box it refits the trees around it.
func (s *Scene) Glyph(x, y int, b scene.Box) rune {
	// An empty box also comes from cells drawn behind the calendar, so it
	// only counts before any real box has been seen.
	if b != s.box && (b.Y0 != -1 || !s.boxSet) {
		s.box, s.boxSet = b, true
		s.layout()
		s.render()
	}
	return s.canvas.Glyph(x, y)
}

// RGB returns the colour of the glyph at (x, y).
func (s *Scene) RGB(x, y int, _ scene.Box) scene.RGB { return s.canvas.RGB(x, y) }

// Color returns the palette colour nearest the glyph's, for the classic
// style.
func (s *Scene) Color(x, y int, b scene.Box) scene.Color { return palette.Nearest(s.RGB(x, y, b)) }

// freeBelow is the number of dot rows between the calendar box and the
// ground; the whole screen when no box is known.
func (s *Scene) freeBelow() float64 {
	ground := float64(s.h*4 - 2)
	if !s.boxSet || s.box.Y0 == -1 {
		return ground
	}
	return ground - float64((s.box.Y1+1)*4)
}

// park is where the bench and lamp post stand: the bench's top-left dot,
// the lamp's pole column and the row of its cap, and whether each fits
// below the calendar.
func (s *Scene) park() (bx, by float64, bench bool, lx, ltop float64, lamp bool) {
	ground := float64(s.h*4 - 2)
	free := s.freeBelow()
	cx := float64(s.w)
	if s.boxSet && s.box.Y0 != -1 {
		cx = float64(s.box.X0 + s.box.X1)
	}
	bx, by = cx-benchW/2, ground-benchH+1
	// The lamp shrinks to the room below the calendar.
	lh := min(lampH, free-2)
	// Put the cap on the first dot row of a cell, so a bird on it sits in
	// the cell above and never greys the glow.
	ltop = math.Ceil((ground-lh+1)/4) * 4
	lh = ground - ltop + 1
	lx = bx + benchW + lampGap
	return bx, by, free >= benchH+2, lx, ltop, lh >= lampMin
}

// drawPark draws the bench, the lamp post beside it when there is room,
// and snow on both in winter, centred on the ground below the calendar.
func (s *Scene) drawPark(lk look, ground float64) {
	bx, by, bench, lx, top, lamp := s.park()
	if !bench {
		return
	}
	s.solid = true
	defer func() { s.solid = false }()
	for dy, row := range benchArt {
		for dx, ch := range row {
			switch ch {
			case '#':
				s.dot(bx+float64(dx), by+float64(dy), woodCol)
			case '|':
				s.dot(bx+float64(dx), by+float64(dy), ironCol)
			}
		}
	}
	if lk.bare {
		for dx := range benchW {
			s.dot(bx+float64(dx), by-1, snowCol)
		}
	}
	if !lamp {
		return
	}
	s.line(lx, ground, lx, top+4, 1, ironCol)
	s.line(lx+1, ground, lx+1, ground-2, 1, ironCol)
	s.line(lx-1, ground, lx-1, ground-2, 1, ironCol)
	// The lantern: an iron cap over a warm glass.
	s.line(lx-2, top, lx+2, top, 1, ironCol)
	for y := top + 1; y <= top+3; y++ {
		s.line(lx-1, y, lx+1, y, 1, scale(s.glow(), s.flicker()))
	}
	if lk.bare {
		s.line(lx-2, top-1, lx+2, top-1, 1, snowCol)
	}
}

// flicker is the lamp's brightness, 0 to 1: a slow drift between about
// 0.88 and 1, and now and then (about one 1/8 s slot in 80) a brief dip.
func (s *Scene) flicker() float64 {
	k := 0.94 + 0.04*math.Sin(s.t*2.3) + 0.02*math.Sin(s.t*7.1)
	if hash(int(s.t*8), 3, 9) < 1.0/80 {
		k *= 0.6
	}
	return k
}

func (s *Scene) dot(x, y float64, col scene.RGB) {
	if y < 0 || x < 0 {
		return
	}
	if !s.solid && s.birdCells[cellOf(pt{x, y})] {
		return // the bird's cells hold only the bird and solid things
	}
	s.canvas.Dot(x/2, y/4, col)
}

// line plots a line of dots from (x0, y0) to (x1, y1), width dots wide.
func (s *Scene) line(x0, y0, x1, y1, width float64, col scene.RGB) {
	n := int(math.Max(math.Abs(x1-x0), math.Abs(y1-y0))) + 1
	for i := 0; i <= n; i++ {
		u := float64(i) / float64(n)
		x, y := x0+(x1-x0)*u, y0+(y1-y0)*u
		for d := 0.0; d < width; d++ {
			s.dot(x+d-(width-1)/2, y, col)
		}
	}
}

func scale(c scene.RGB, k float64) scene.RGB {
	f := func(x uint8) uint8 { return uint8(float64(x)*k + 0.5) }
	return scene.RGB{R: f(c.R), G: f(c.G), B: f(c.B)}
}

// hash maps (a, b, c) to a stable value in [0, 1).
func hash(a, b, c int) float64 {
	z := uint64(a)*0x9e3779b97f4a7c15 ^ uint64(b)*0xbf58476d1ce4e5b9 ^ uint64(c)*0x94d049bb133111eb
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	z ^= z >> 31
	return float64(z>>11) / (1 << 53)
}

func (s *Scene) render() {
	s.canvas.Clear()
	bird := s.birdDots()
	s.birdCells = map[[2]int]bool{}
	for _, p := range bird {
		s.birdCells[cellOf(p)] = true
	}
	defer func() {
		s.birdCells = nil
		for _, p := range bird {
			s.dot(p.x, p.y, s.birdColor())
		}
	}()
	if s.w == 0 || s.h == 0 {
		return
	}
	lk := s.look()
	ground := float64(s.h*4 - 2)

	for x := range s.w * 2 {
		// Straight to the canvas: the ground runs under the bird's feet.
		s.canvas.Dot(float64(x)/2, (ground+1)/4, scale(lk.ground, 0.8))
	}

	for i, t := range s.trees {
		at := s.placer(t, ground)

		for _, l := range t.limbs {
			ax, ay := at(l.x0, l.y0)
			bx, by := at(l.x1, l.y1)
			s.line(ax, ay, bx, by, l.width, trunkCol)
			if lk.bare && l.width < 3 {
				// Snow lies along the upper side of the thinner branches.
				s.line(ax, ay-1, bx, by-1, 1, snowCol)
			}
		}
		if lk.bare {
			s.drawTreeEvent(i, t, at)
			continue
		}
		for _, tp := range t.tips {
			cx, cy := at(tp.x, tp.y)
			for y := int(cy - tp.r); y <= int(cy+tp.r); y++ {
				for x := int(cx - tp.r); x <= int(cx+tp.r); x++ {
					dx, dy := float64(x)-cx, float64(y)-cy
					if dx*dx+dy*dy > tp.r*tp.r {
						continue
					}
					// Dots come in vertical pairs within a cell, fixed to
					// the tree, so no cell holds a lone dot.
					hx := x - int(math.Floor(cx-tp.x-t.baseX))
					h := hash(t.seed, hx, y/2)
					if h >= lk.fill {
						continue
					}
					col := lk.crown[int(h*1000)%len(lk.crown)]
					if lk.accentP > 0 && h < lk.fill*lk.accentP {
						col = lk.accent
					}
					s.dot(float64(x), float64(y), col)
				}
			}
		}
		// Lights go over the leaves.
		s.drawTreeEvent(i, t, at)
	}

	for _, f := range s.flakes {
		s.dot(f.x, f.y, flakeCol)
	}
	for _, l := range s.carpet {
		s.dot(l.x, l.y, l.col)
		s.dot(l.x+1, l.y, l.col)
	}
	s.drawPark(lk, ground)
	s.drawEvent(ground)

	for _, l := range s.leaves {
		col := l.col
		if l.rest > restTime {
			col = scale(col, 1-(l.rest-restTime)/fadeTime)
		}
		s.dot(l.x, l.y, col)
		if l.rest < 0 && math.Sin(l.phase*2) <= 0 {
			// A falling leaf turns: two dots, side by side or stacked.
			s.dot(l.x, l.y+1, col)
		} else {
			s.dot(l.x+1, l.y, col)
		}
	}
}
