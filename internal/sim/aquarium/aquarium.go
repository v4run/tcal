// Package aquarium is the fish tank simulation: fish glide left and right
// with a gentle bob and turn now and then; bubbles rise at sub-cell speed
// and pop at the surface; seaweed is planted along the floor and sways. It
// knows nothing of how it is drawn; internal/smooth/aquarium and
// internal/pixel/aquarium are its renderers, which keep the fish sprites
// and colours. The sim does need each fish shape's size, which is why it
// keeps ShapeWidth and ShapeHeight.
//
// Units are the ones the smooth renderer already uses. A fish's X and Base,
// a bubble's X, X0 and Y and a weed's X are in cells (fractional for fish
// and bubbles); a fish's speed is columns per second and a bubble's rows per
// second. Shape sizes are in dots, 2 per column and 4 per row. Times are in
// seconds, and phases in radians.
package aquarium

import (
	"math"
	"math/rand/v2"
	"time"
)

// Step is the interval between ticks.
const Step = 33 * time.Millisecond

// Fish, from classic's 100 ms ticks: 0.1-0.4 columns per tick, and a
// 0.3% chance per tick of turning.
const (
	cellsPerFish = 700 // screen cells per fish; higher is an emptier tank
	maxFish      = 8
	minSpeed     = 1.0  // columns per second
	speedSpread  = 3.0  // extra random columns per second
	turnRate     = 0.03 // turns per fish per second
	// BobAmp is how many rows a fish bobs either side of its depth.
	BobAmp    = 0.3
	minBob    = 3.0 // fastest bob, seconds per cycle
	bobSpread = 3.0 // extra random seconds per cycle
)

// Bubbles, from classic: 0.04 per tick per 100 columns, rising 0.15-0.35
// rows per tick.
const (
	bubbleRate   = 0.4 // new bubbles per second per 100 columns
	bubbleMin    = 1.5 // rows per second
	bubbleSpread = 2.0
	wobbleAmp    = 0.25 // columns either side
	// PopLife is how many seconds a burst shows.
	PopLife = 0.15
)

// Seaweed, from classic: a strand per 22 columns, up to 5 rows tall.
const (
	colsPerWeed  = 22
	weedMaxH     = 5
	minTankWidth = 10
	// SwayPeriod is the seconds per sway.
	SwayPeriod = 3.2
	// SwayAmp is the sway, in columns at the tip.
	SwayAmp = 0.8
)

// Hues is the number of fish colours a Fish's Hue indexes. The renderer owns
// the palette.
const Hues = 3

// shapeSizes are the sizes in dots of the renderer's fish sprites, by shape,
// as {width, height}. Small fish are twice as common: the first two shapes
// are the same size.
var shapeSizes = [...][2]int{{9, 4}, {9, 4}, {13, 5}, {17, 7}}

// Shapes is the number of fish shapes a Fish's Shape indexes.
const Shapes = len(shapeSizes)

// ShapeWidth is the width in dots of fish shape i.
func ShapeWidth(i int) int { return shapeSizes[i][0] }

// ShapeHeight is the height in dots of fish shape i.
func ShapeHeight(i int) int { return shapeSizes[i][1] }

// Fish is one fish.
type Fish struct {
	X      float64 // column of the left edge
	Base   float64 // row of the top edge, before bobbing
	Dir    int     // +1 swims right, -1 left
	Speed  float64 // columns per second
	Shape  int     // which of Shapes shapes
	Hue    int     // which of Hues colours
	Period float64 // seconds per bob
	Phase  float64
}

// Turn reverses the fish in place; it is drawn mirrored from then on.
func (f *Fish) Turn() { f.Dir = -f.Dir }

// Width is the fish's width in columns.
func (f *Fish) Width() float64 { return float64(ShapeWidth(f.Shape)) / 2 }

// Bubble is one bubble.
type Bubble struct {
	X, X0  float64 // drawn column and the column it wobbles about
	Y      float64
	Speed  float64 // rows per second
	Age    float64
	Popped float64 // seconds since bursting, 0 while rising
}

// Weed is one seaweed strand: its column, height in rows and sway phase.
type Weed struct {
	X, H  int
	Phase float64
}

// Sim is a tank over a w×h screen.
type Sim struct {
	rng        *rand.Rand
	w, h       int
	t          float64
	fish       []Fish
	bubbles    []Bubble
	weeds      []Weed
	turns      int     // turns so far
	turnRate   float64 // per fish per second
	bubbleRate float64 // per second per 100 columns
	spawned    int
}

// New returns a w×h tank that draws randomness from rng.
func New(w, h int, rng *rand.Rand) *Sim {
	s := &Sim{rng: rng, turnRate: turnRate, bubbleRate: bubbleRate}
	s.Resize(w, h)
	return s
}

// Size is the screen size in cells.
func (s *Sim) Size() (w, h int) { return s.w, s.h }

// T is the simulation clock in seconds, which drives the bobbing and
// swaying.
func (s *Sim) T() float64 { return s.t }

// Fish returns the fish. The slice is the sim's own: do not modify it.
func (s *Sim) Fish() []Fish { return s.fish }

// Bubbles returns the bubbles. The slice is the sim's own: do not modify it.
func (s *Sim) Bubbles() []Bubble { return s.bubbles }

// Weeds returns the seaweed. The slice is the sim's own: do not modify it.
func (s *Sim) Weeds() []Weed { return s.weeds }

// Turns is how many times a fish has turned so far.
func (s *Sim) Turns() int { return s.turns }

// Target is how many fish the screen holds.
func (s *Sim) Target() int {
	if s.w == 0 || s.h == 0 {
		return 0
	}
	return min(maxFish, max(1, s.w*s.h/cellsPerFish))
}

// Hold replaces the fish and bubbles and stops new bubbles and turns, for
// tests that want a quiet tank. The seaweed stays.
func (s *Sim) Hold(fish []Fish, bubbles []Bubble) {
	s.fish, s.bubbles = fish, bubbles
	s.bubbleRate, s.turnRate = 0, 0
}

// ClearWeeds uproots the seaweed until the next Resize, for tests.
func (s *Sim) ClearWeeds() { s.weeds = nil }

// SetTurnRate sets the turns per fish per second, for tests.
func (s *Sim) SetTurnRate(r float64) { s.turnRate = r }

// Resize changes the screen size: fish that still fit keep swimming, the
// population follows the new area, stray bubbles go and seaweed is
// replanted.
func (s *Sim) Resize(w, h int) {
	s.w, s.h = max(w, 0), max(h, 0)
	want := s.Target()
	if len(s.fish) > want {
		s.fish = s.fish[:want]
	}
	for i := range s.fish {
		f := &s.fish[i]
		f.Base = min(f.Base, s.maxBase(f.Shape))
		if f.X >= float64(s.w) {
			*f = s.spawn(false)
		}
	}
	for len(s.fish) < want {
		s.fish = append(s.fish, s.spawn(true))
	}
	kept := s.bubbles[:0]
	for _, b := range s.bubbles {
		if b.X < float64(s.w) && b.Y < float64(s.h) {
			kept = append(kept, b)
		}
	}
	s.bubbles = kept
	s.plant()
}

// Step moves fish and bubbles and sways the seaweed by dt.
func (s *Sim) Step(dt time.Duration) {
	sec := max(dt, 0).Seconds()
	s.t += sec
	if s.w == 0 || s.h == 0 {
		return
	}
	pTurn := 1 - math.Exp(-s.turnRate*sec)
	for i := range s.fish {
		f := &s.fish[i]
		f.X += float64(f.Dir) * f.Speed * sec
		if s.rng.Float64() < pTurn {
			f.Turn()
			s.turns++
		}
		if f.X+f.Width() < 0 || f.X >= float64(s.w) {
			*f = s.spawn(false)
		}
	}

	kept := s.bubbles[:0]
	for _, b := range s.bubbles {
		if b.Popped > 0 {
			if b.Popped += sec; b.Popped < PopLife {
				kept = append(kept, b)
			}
			continue
		}
		b.Age += sec
		b.Y -= b.Speed * sec
		b.X = b.X0 + wobbleAmp*math.Sin(b.Age*5)
		if b.Y < 0.25 {
			b.Y, b.Popped = 0, 1e-9
		}
		kept = append(kept, b)
	}
	s.bubbles = kept
	if s.rng.Float64() < s.bubbleRate*float64(s.w)/100*sec {
		s.bubbles = append(s.bubbles, s.newBubble())
	}
}

// maxBase is the deepest a fish of the given shape swims, clear of the
// floor where it can be.
func (s *Sim) maxBase(shape int) float64 {
	return max(0, float64(s.h)-1-float64(ShapeHeight(shape))/4-BobAmp)
}

// spawn returns a new fish: anywhere on screen when scattered, otherwise
// just off the edge it swims in from.
func (s *Sim) spawn(scattered bool) Fish {
	s.spawned++
	f := Fish{
		Dir:    1,
		Speed:  minSpeed + s.rng.Float64()*speedSpread,
		Shape:  s.rng.IntN(Shapes),
		Hue:    s.spawned % Hues,
		Period: minBob + s.rng.Float64()*bobSpread,
		Phase:  s.rng.Float64() * 2 * math.Pi,
	}
	lo := min(BobAmp, s.maxBase(f.Shape))
	f.Base = lo + s.rng.Float64()*(s.maxBase(f.Shape)-lo)
	if s.rng.IntN(2) == 0 {
		f.Dir = -1
	}
	switch {
	case scattered:
		f.X = s.rng.Float64() * float64(s.w)
	case f.Dir > 0:
		f.X = -f.Width() + 0.5
	default:
		f.X = float64(s.w) - 0.5
	}
	return f
}

// newBubble starts a bubble on the floor, often from a seaweed tip.
func (s *Sim) newBubble() Bubble {
	b := Bubble{X: s.rng.Float64() * float64(s.w), Y: float64(s.h) - 0.25, Speed: bubbleMin + s.rng.Float64()*bubbleSpread}
	if len(s.weeds) > 0 && s.rng.IntN(2) == 0 {
		wd := s.weeds[s.rng.IntN(len(s.weeds))]
		b.X, b.Y = float64(wd.X)+0.5, float64(s.h-wd.H)
	}
	b.X0 = b.X
	return b
}

// plant spreads seaweed strands evenly-ish across the floor.
func (s *Sim) plant() {
	s.weeds = s.weeds[:0]
	if s.w < minTankWidth || s.h < 6 {
		return
	}
	n := max(1, s.w/colsPerWeed)
	span := s.w / n
	for i := range n {
		s.weeds = append(s.weeds, Weed{
			X:     i*span + s.rng.IntN(span),
			H:     2 + s.rng.IntN(min(weedMaxH, s.h/3)-1),
			Phase: s.rng.Float64() * 2 * math.Pi,
		})
	}
}
