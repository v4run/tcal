// Package hourglass is the hourglass simulation: a mound of sand whose
// volume is the elapsed fraction of the current hour, and a thin stream of
// grains falling onto it. It knows nothing of how it is drawn;
// internal/smooth/hourglass is its renderer.
//
// Coordinates are in dots, as the dots package has them: a grain's X is a dot
// column (2 per cell) and its Y a fractional row in cells (multiply by 4 for
// dot rows); the pile is a height in dot rows per dot column.
package hourglass

import (
	"math"
	"math/rand/v2"
	"time"
)

const (
	// Step is the interval between ticks.
	Step        = 33 * time.Millisecond
	maxPileRows = 2    // tallest the mound gets, at the end of the hour
	pileRowsDiv = 6    // the mound is at most 1/pileRowsDiv of the screen
	grainCols   = 30   // screen columns per falling grain
	maxGrains   = 4    // grains in flight on even the widest screen
	grainSpeed  = 6.0  // rows per second (0.6 rows per 100 ms)
	moundFloor  = 0.25 // pile height at the edges relative to the peak
	streamWidth = 0.15 // grains fall within this fraction of the width of centre
)

// GrainSpeed is how fast a grain falls, in rows per second.
const GrainSpeed = grainSpeed

// Grain is one falling sand grain: X is a dot column, Y a position in rows.
type Grain struct {
	X int
	Y float64
}

// Sim is the sand over a w×h screen.
type Sim struct {
	rng     *rand.Rand
	w, h    int
	frac    float64 // elapsed fraction of the hour, [0, 1)
	hasTime bool
	heights []int // pile height per dot column, in dot rows
	grains  []Grain
}

// New returns a w×h simulation that draws randomness from rng. The pile is
// empty until the first SetTime.
func New(w, h int, rng *rand.Rand) *Sim {
	s := &Sim{rng: rng}
	s.Resize(w, h)
	return s
}

// Size is the screen size in cells.
func (s *Sim) Size() (w, h int) { return s.w, s.h }

// HasTime reports whether SetTime has been called.
func (s *Sim) HasTime() bool { return s.hasTime }

// Heights is the pile height per dot column, in dot rows. Callers must not
// modify it.
func (s *Sim) Heights() []int { return s.heights }

// Grains are the falling grains. Callers must not modify the elements.
func (s *Sim) Grains() []Grain { return s.grains }

// SetGrains replaces the falling grains. It exists for tests that need a
// grain in a known place.
func (s *Sim) SetGrains(g []Grain) { s.grains = g }

// Resize changes the screen size and restarts the falling grains.
func (s *Sim) Resize(w, h int) {
	s.w, s.h = max(w, 0), max(h, 0)
	s.heights = make([]int, s.w*2)
	s.grains = s.grains[:0]
	if s.h > 0 {
		for range min(max(s.w/grainCols, 1), maxGrains) {
			s.grains = append(s.grains, s.spawn(s.rng.Float64()*float64(s.h)))
		}
	}
	s.pile()
}

// SetTime sizes the pile for the minute and second of now. shown is ignored.
func (s *Sim) SetTime(now, _ time.Time) {
	s.frac = HourFraction(now)
	s.hasTime = true
	s.pile()
}

// Step drops the grains by dt.
func (s *Sim) Step(dt time.Duration) {
	fall := grainSpeed * max(dt, 0).Seconds()
	for i := range s.grains {
		g := &s.grains[i]
		g.Y += fall
		if int(g.Y*4) >= s.Surface(g.X) {
			*g = s.spawn(0)
		}
	}
}

// HourFraction is the elapsed fraction of t's hour, in [0, 1).
func HourFraction(t time.Time) float64 {
	d := time.Duration(t.Minute())*time.Minute +
		time.Duration(t.Second())*time.Second +
		time.Duration(t.Nanosecond())
	return float64(d) / float64(time.Hour)
}

// MaxRows is the mound's peak height, in cell rows, when the hour is up.
func (s *Sim) MaxRows() int {
	return min(max(s.h/pileRowsDiv, 1), maxPileRows)
}

// Profile is the mound's shape at dot column x, from moundFloor at the edges
// to 1 in the middle.
func (s *Sim) Profile(x int) float64 {
	n := s.w * 2
	if n <= 1 {
		return 1
	}
	u := 2*(float64(x)+0.5)/float64(n) - 1
	return moundFloor + (1-moundFloor)*(1-u*u)
}

// Capacity is the pile's volume, in dots, when the hour is up.
func (s *Sim) Capacity() float64 {
	sum := 0.0
	for x := range s.heights {
		sum += s.Profile(x)
	}
	return sum * float64(s.MaxRows()*4)
}

// Volume is the pile's current volume, in dots.
func (s *Sim) Volume() int {
	n := 0
	for _, h := range s.heights {
		n += h
	}
	return n
}

// pile recomputes the column heights so the mound holds frac of Capacity.
func (s *Sim) pile() {
	scale := 0.0
	if s.hasTime {
		scale = s.frac * float64(s.MaxRows()*4)
	}
	for x := range s.heights {
		s.heights[x] = int(math.Round(scale * s.Profile(x)))
	}
}

// Surface is the dot row of the top of the pile in dot column x; a grain
// whose dot row reaches it has landed.
func (s *Sim) Surface(x int) int {
	if x < 0 || x >= len(s.heights) {
		return s.h * 4
	}
	return s.h*4 - s.heights[x]
}

// spawn returns a grain at row y, near the middle of the screen.
func (s *Sim) spawn(y float64) Grain {
	n := s.w * 2
	spread := max(int(float64(n)*streamWidth), 1)
	x := n/2 - spread/2 + s.rng.IntN(spread)
	return Grain{X: min(max(x, 0), max(n-1, 0)), Y: y}
}
