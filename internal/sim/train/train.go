// Package train is the railway simulation: a freight train that rolls along
// the bottom strip of the screen every few minutes, trailing smoke. It knows
// nothing of how the train is drawn; internal/smooth/train is its renderer,
// which keeps the car art, the rail and the colours.
//
// Units are the ones the smooth renderer already uses. The train's X is the
// screen column of its left edge (a float, in columns), and its W, ChimX and
// a Car's X are in dots, 2 per column. A puff's X and Y are strip-local
// columns and rows (the strip is Height rows tall, Y 0 is its top). Times are
// in seconds. The train's make-up (which cars, in which order, and their
// container paints) is decided here, with the random draws the stepping
// makes; the renderer turns it into pixels, so the car widths the stepping
// needs come from this package's size table (KindWidth).
//
// The strip is hidden when the calendar box would touch it, or the screen is
// narrower than MinWidth. That is a drawing decision only, so the sim has no
// SetBox.
package train

import (
	"math"
	"math/rand/v2"
	"time"
)

// Height is the number of rows the strip occupies at the bottom of the
// screen, the same as classic: the rail, three rows of car and the smoke.
const Height = 5

// MinWidth is the narrowest screen the scene will draw on.
const MinWidth = 40

// Classic timing, converted from its 100 ms ticks.
const (
	// Step is the interval between ticks.
	Step      = 33 * time.Millisecond
	classicTk = 100 * time.Millisecond
	// FirstWait is the longest wait before the first train.
	FirstWait = 30 * classicTk
	// MinWait is the shortest wait between trains.
	MinWait = 600 * classicTk
	// WaitSpread is the extra random wait between trains.
	WaitSpread = 1800 * classicTk
	minCars    = 3 // fewest cars behind the locomotive
	carSpread  = 6 // cars are minCars..minCars+carSpread-1
	bigEvery   = 8 // about one car in this many is the big container
)

// Speed is the train's speed in columns per second: classic moves one
// column per tick.
const Speed = 1 / 0.1

// BodyTop is the strip dot row where car bodies start (smoke is above it).
const BodyTop = 4

// Coupler is the number of dots between cars.
const Coupler = 2

// Smoke: puffs leave the chimney every puffEvery seconds, rise riseSpeed
// rows per second, drift back driftSpeed columns per second and fade over
// PuffLife seconds.
const (
	puffEvery  = 0.09
	riseSpeed  = 1.3
	driftSpeed = 1.5
	// PuffLife is how long a puff lives, in seconds.
	PuffLife = 0.7
)

// Car kinds, the Kind of a Car. Loco is the locomotive; the rest are the
// rolling stock, of which Big is the rarest.
const (
	Box = iota
	Tanker
	Hopper
	FlatSmall // flatcar with a small container, painted: see Car.Paint
	Big       // flatcar with the big container
	Loco
	numKinds
)

// Paints is the number of container paints, the range of Car.Paint.
const Paints = 6

// NoPaint is the Paint of a car that takes no container paint.
const NoPaint = -1

// chimney is the dot column of the loco's chimney within the loco.
const chimney = 18

// widths are the dot widths of the car kinds, indexed by Kind.
var widths = [numKinds]int{Box: 16, Tanker: 18, Hopper: 16, FlatSmall: 16, Big: 29, Loco: 26}

// KindWidth is the width in dots of a car of the given kind.
func KindWidth(kind int) int { return widths[kind] }

// Car is one vehicle of a train, in the train's right-facing layout.
type Car struct {
	Kind  int // Box .. Loco
	Paint int // container paint, 0..Paints-1, for FlatSmall; NoPaint otherwise
	X     int // dot offset of the car's left edge from the train's left edge
}

// Width is the car's width in dots.
func (c Car) Width() int { return widths[c.Kind] }

// Train is a train: its cars in right-facing layout (the locomotive last),
// whichever way it travels. It is replaced, not changed, when a new train
// departs, so a renderer can cache art per *Train.
type Train struct {
	Cars  []Car
	W     int // width in dots
	Dir   int // +1 rolls right, -1 left
	ChimX int // dot column of the chimney within the train, as it faces Dir
}

// Puff is a smoke puff in strip-local cells, drifting VX columns per second.
type Puff struct{ X, Y, VX, Age float64 }

// Sim is the railway.
type Sim struct {
	rng       *rand.Rand
	w, h      int
	wait      float64 // seconds until the next train while the track is empty
	train     *Train  // nil when no train
	x         float64 // screen column of the train's left edge
	puffs     []*Puff
	puffClock float64
	puffEvery float64
}

// New returns a w×h sim that draws randomness from rng. The first train
// arrives within a few seconds.
func New(w, h int, rng *rand.Rand) *Sim {
	s := &Sim{rng: rng, puffEvery: puffEvery}
	s.wait = rng.Float64() * FirstWait.Seconds()
	s.Resize(w, h)
	return s
}

// Size is the screen size in cells.
func (s *Sim) Size() (w, h int) { return s.w, s.h }

// Passing reports whether a train is on the screen or entering it.
func (s *Sim) Passing() bool { return s.train != nil }

// Train is the train now passing, or nil.
func (s *Sim) Train() *Train { return s.train }

// X is the screen column of the passing train's left edge.
func (s *Sim) X() float64 { return s.x }

// Puffs are the live smoke puffs.
func (s *Sim) Puffs() []*Puff { return s.puffs }

// Wait is the seconds left until the next train while the track is empty.
func (s *Sim) Wait() float64 { return s.wait }

// Resize changes the screen size. A train in progress keeps rolling.
func (s *Sim) Resize(w, h int) {
	s.w, s.h = max(w, 0), max(h, 0)
	s.cull()
}

// Step advances the train and its smoke by dt, or counts down to the next.
func (s *Sim) Step(dt time.Duration) {
	sec := max(dt, 0).Seconds()
	s.smoke(sec)
	switch {
	case s.train != nil:
		s.x += float64(s.train.Dir) * Speed * sec
		s.cull()
	default:
		if s.wait -= sec; s.wait <= 0 {
			dir := 1
			if s.rng.IntN(2) == 0 {
				dir = -1
			}
			s.Depart(dir)
			s.wait = MinWait.Seconds() + s.rng.Float64()*WaitSpread.Seconds()
		}
	}
}

// Depart assembles a random train just off the edge it enters from.
func (s *Sim) Depart(dir int) {
	t := &Train{}
	x := 0
	paint := s.painter()
	for range minCars + s.rng.IntN(carSpread) {
		i := s.rng.IntN(numKinds - 2) // Box..FlatSmall
		if s.rng.IntN(bigEvery) == 0 {
			i = Big
		}
		c := Car{Kind: i, Paint: NoPaint, X: x}
		if i == FlatSmall {
			c.Paint = paint()
		}
		t.Cars = append(t.Cars, c)
		x += c.Width() + Coupler
	}
	t.ChimX = x + chimney
	t.Cars = append(t.Cars, Car{Kind: Loco, Paint: NoPaint, X: x})
	x += widths[Loco]
	t.W = x

	t.Dir = dir
	if dir < 0 {
		t.ChimX = t.W - 1 - t.ChimX
		s.x = float64(s.w)
	} else {
		s.x = -float64(t.W) / 2
	}
	s.train = t
	s.puffClock = 0
}

// SetX moves the passing train's left edge to column x.
func (s *Sim) SetX(x float64) { s.x = x }

// HoldTrains stops any further train from departing, for tests.
func (s *Sim) HoldTrains() { s.wait = math.Inf(1) }

// cull clears the train once it has fully left the screen.
func (s *Sim) cull() {
	if s.train == nil {
		return
	}
	w := float64(s.train.W) / 2
	if (s.train.Dir > 0 && s.x >= float64(s.w)) || (s.train.Dir < 0 && s.x+w <= 0) {
		s.train = nil
	}
}

// painter returns a source of container paints in which neighbours differ.
func (s *Sim) painter() func() int {
	prev := -1
	return func() int {
		i := s.rng.IntN(Paints)
		if i == prev {
			i = (i + 1) % Paints
		}
		prev = i
		return i
	}
}

// smoke ages, lifts and drops puffs, and puffs new ones from the chimney
// while a train runs.
func (s *Sim) smoke(sec float64) {
	kept := s.puffs[:0]
	for _, p := range s.puffs {
		p.Age += sec
		p.Y -= riseSpeed * sec
		p.X += p.VX * sec
		if p.Age < PuffLife && p.Y >= 0 {
			kept = append(kept, p)
		}
	}
	s.puffs = kept
	if s.train == nil {
		return
	}
	for s.puffClock += sec; s.puffClock >= s.puffEvery; s.puffClock -= s.puffEvery {
		s.puffs = append(s.puffs, &Puff{
			X:  s.x + float64(s.train.ChimX)/2 + (s.rng.Float64()-0.5)*0.5,
			Y:  float64(BodyTop-1) / 4,
			VX: -float64(s.train.Dir) * driftSpeed,
		})
	}
}
