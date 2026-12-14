// Package harbor is the harbour simulation: container ships that glide
// across the bottom strip of the screen, now and then, one at a time or with
// a companion following. It knows nothing of how they are drawn;
// internal/smooth/harbor and internal/pixel/harbor are its renderers, which
// keep the art, the water and the colours.
//
// Units are the ones the smooth renderer already uses. A ship's X, Speed and
// Width are in columns (Speed per second); its W, and a Container's
// position and size, are in dots, 2 per column and 4 per row, with a
// container's Y counted from the top of the Height-row strip. Times are in
// seconds. A ship's cargo is decided here, with the random draws the
// stepping makes; the renderer turns it into pixels, so the widths the
// stepping needs (W) come from this package's size table.
//
// The strip is hidden when the calendar box would touch it. That is a
// drawing decision only, so the sim has no SetBox.
package harbor

import (
	"math"
	"math/rand/v2"
	"time"
)

// Height is the number of rows the strip occupies at the bottom of the
// screen, the same as classic: the water line plus the tallest ship.
const Height = 6

// MinWidth is the narrowest screen the scene will draw on.
const MinWidth = 40

// Classic timing, converted from its 50 ms ticks.
const (
	// Step is the interval between ticks.
	Step       = 33 * time.Millisecond
	classicTk  = 50 * time.Millisecond
	firstWait  = 45 * classicTk   // max wait before the first ship
	minWait    = 450 * classicTk  // minimum empty sea between ships
	waitSpread = 1350 * classicTk // extra random empty sea
	minPeriod  = 2                // fastest ship: classic ticks per column
	periodSpan = 3                // periods are minPeriod..minPeriod+periodSpan-1
	minGap     = 12               // minimum columns between a ship and its companion
	gapSpread  = 30               // extra random columns between companions
)

// Dot rows and columns of the strip (Height*4 = 24) that fix a ship's size.
const (
	// DeckRow is the dot row where the hull starts and the cargo stands.
	DeckRow   = 12
	cargoTop  = 4
	boxH      = 4  // dot rows in a small container
	cargoX    = 13 // dot column where cargo starts
	cargoGap  = 2  // dots between containers
	bowDeck   = 10 // dots of deck ahead of the cargo
	bigW      = 29 // dot width of the big container
	numColors = 6  // container paints, see Container.Col
)

// BigCol is the Col of the big container, which has a paint of its own.
const BigCol = -1

// Paints is the number of container paints a small container's Col indexes.
const Paints = numColors

// smallW are the dot widths of small containers (classic: 4 or 5 columns).
// Odd widths put a rib on both end walls.
var smallW = [2]int{9, 11}

// SmallWidths are the dot widths a small container can have.
func SmallWidths() []int { return smallW[:] }

// BigWidth is the dot width of the big container.
const BigWidth = bigW

// Container is one stack of cargo on a ship's deck, facing right (the
// renderer mirrors it for a ship sailing left). X is the dot column of its
// left edge and Y the dot row of its top, both counted from the ship's top
// left. Col indexes the renderer's container paints, or is BigCol.
type Container struct {
	X, Y, W, H int
	Col        int
}

// Ship is one ship. The sim moves X; everything else is fixed at launch.
type Ship struct {
	Cargo []Container // in draw order: lower containers before the ones stacked on them
	W     int         // width in dots
	X     float64     // screen column of the left edge
	Dir   int         // +1 sails right, -1 sails left
	Speed float64     // columns per second
}

// Width is the ship's width in columns.
func (sh *Ship) Width() float64 { return float64(sh.W) / 2 }

// Sim is the harbour.
type Sim struct {
	rng   *rand.Rand
	w, h  int
	t     float64 // seconds elapsed, for the water
	ships []*Ship
	wait  float64 // seconds until the next ship on an empty sea
	// pending is a companion waiting for room behind ships[0].
	pending    *Ship
	pendingGap float64
}

// New returns a w×h sim that draws randomness from rng.
func New(w, h int, rng *rand.Rand) *Sim {
	s := &Sim{rng: rng}
	s.wait = rng.Float64() * firstWait.Seconds()
	s.Resize(w, h)
	return s
}

// Size is the screen size in columns and rows.
func (s *Sim) Size() (w, h int) { return s.w, s.h }

// T is the seconds elapsed, which drives the water.
func (s *Sim) T() float64 { return s.t }

// Ships are the ships on screen, the leader first. Read only.
func (s *Sim) Ships() []*Ship { return s.ships }

// Resize changes the screen size, dropping ships now off screen.
func (s *Sim) Resize(w, h int) {
	s.w, s.h = max(w, 0), max(h, 0)
	s.cull()
}

// Step advances the ships and the water by dt.
func (s *Sim) Step(dt time.Duration) {
	sec := max(dt, 0).Seconds()
	s.t += sec
	for _, sh := range s.ships {
		sh.X += float64(sh.Dir) * sh.Speed * sec
	}
	s.cull()
	if s.pending != nil && (len(s.ships) == 0 || s.roomBehind(s.ships[0]) >= s.pendingGap) {
		s.ships = append(s.ships, s.pending)
		s.pending = nil
	}
	if len(s.ships) == 0 && s.pending == nil {
		if s.wait -= sec; s.wait <= 0 {
			s.launch()
			s.wait = minWait.Seconds() + s.rng.Float64()*waitSpread.Seconds()
		}
	}
}

// Sail replaces the ships with one new ship at column x, sailing dir at
// speed columns per second, and keeps the sea empty after it. It is for
// scripted scenes and tests; the sim launches its own ships.
func (s *Sim) Sail(dir int, speed, x float64) *Ship {
	sh := s.newShip(dir, speed)
	sh.X = x
	s.ships, s.pending = []*Ship{sh}, nil
	s.wait = math.Inf(1)
	return sh
}

// speed converts a classic period (ticks per column) to columns per second.
func speed(period int) float64 { return 1 / (float64(period) * classicTk.Seconds()) }

// launch sends a ship onto the empty sea and, sometimes, queues a companion
// no faster than it to follow in the same direction.
func (s *Sim) launch() {
	dir := 1
	if s.rng.IntN(2) == 0 {
		dir = -1
	}
	period := minPeriod + s.rng.IntN(periodSpan)
	s.ships = append(s.ships, s.newShip(dir, speed(period)))
	if s.rng.IntN(4) == 0 {
		s.pending = s.newShip(dir, speed(period+s.rng.IntN(2)))
		s.pendingGap = float64(minGap + s.rng.IntN(gapSpread))
	}
}

// newShip builds a ship just off the edge it enters from.
func (s *Sim) newShip(dir int, v float64) *Ship {
	cargo, w := s.loadCargo()
	sh := &Ship{Cargo: cargo, W: w, Dir: dir, Speed: v}
	if dir > 0 {
		sh.X = -sh.Width()
	} else {
		sh.X = float64(s.w)
	}
	return sh
}

// loadCargo picks a ship's cargo, one big container or one to three small
// ones, some stacked two high, and returns it with the ship's width in dots.
func (s *Sim) loadCargo() ([]Container, int) {
	var cargo []Container
	x := cargoX
	paint := s.painter()
	if s.rng.IntN(4) == 0 {
		cargo = append(cargo, Container{x, cargoTop, bigW, DeckRow - cargoTop, BigCol})
		x += bigW + cargoGap
	} else {
		for n := 1 + s.rng.IntN(3); n > 0; {
			w := smallW[s.rng.IntN(2)]
			cargo = append(cargo, Container{x, DeckRow - boxH, w, boxH, paint()})
			n--
			if n > 0 && s.rng.IntN(2) == 0 {
				cargo = append(cargo, Container{x, DeckRow - 2*boxH, w, boxH, paint()})
				n--
			}
			x += w + cargoGap
		}
	}
	return cargo, x - cargoGap + bowDeck
}

// painter returns a source of container paints in which neighbours differ.
func (s *Sim) painter() func() int {
	prev := -1
	return func() int {
		i := s.rng.IntN(numColors)
		if i == prev {
			i = (i + 1) % numColors
		}
		prev = i
		return i
	}
}

// roomBehind is the number of clear columns between the edge sh entered
// from and its stern.
func (s *Sim) roomBehind(sh *Ship) float64 {
	if sh.Dir > 0 {
		return sh.X
	}
	return float64(s.w) - (sh.X + sh.Width())
}

// cull drops ships that have sailed fully off screen.
func (s *Sim) cull() {
	kept := s.ships[:0]
	for _, sh := range s.ships {
		if !((sh.Dir > 0 && sh.X >= float64(s.w)) || (sh.Dir < 0 && sh.X+sh.Width() <= 0)) {
			kept = append(kept, sh)
		}
	}
	s.ships = kept
}
