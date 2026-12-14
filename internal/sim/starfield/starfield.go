// Package starfield is the starfield simulation: stars in three depth layers
// gliding sideways with parallax, and a slow comet that crosses the sky now
// and then. It knows nothing of how it is drawn; internal/smooth/starfield and
// internal/pixel/starfield are its renderers.
//
// Coordinates are in columns and rows (fractional); a renderer that works in
// dots multiplies X by 2 and Y by 4.
package starfield

import (
	"math"
	"math/rand/v2"
	"time"
)

const (
	// Step is the interval between ticks.
	Step         = 33 * time.Millisecond
	cellsPerStar = 70

	firstMin  = 30 * time.Second
	firstVar  = 20 * time.Second
	repeatMin = 30 * time.Second
	repeatVar = 20 * time.Second
	// A comet takes crossMin..crossMin+crossVar seconds to cross the width.
	crossMin = 6.0
	crossVar = 4.0
	// cometSlope is the rows fallen per column travelled.
	cometSlope = 0.12
	// TailCols is the tail length in columns; the tail is sampled every
	// half column (one dot).
	TailCols = 20.0
)

// Layer is one depth layer of stars.
type Layer struct {
	Speed float64 // columns per second, leftwards
	Share float64 // fraction of all stars in this layer
}

// Layers run from far (dim, slow, common) to near (bright, fast, rare).
var Layers = []Layer{
	{Speed: 0.02 / 0.1, Share: 0.55},
	{Speed: 0.05 / 0.1, Share: 0.30},
	{Speed: 0.10 / 0.1, Share: 0.15},
}

// Star is one star.
type Star struct {
	X, Y  float64
	Layer int // index into Layers
}

// Comet is a glowing head dragging a tail behind it.
type Comet struct {
	X, Y   float64 // head position
	VX, VY float64 // columns and rows per second; VY > 0 is down
	Seed   uint64  // fixes which tail dots are drawn
	Age    time.Duration
}

// Sim is the starfield simulation.
type Sim struct {
	rng   *rand.Rand
	w, h  int
	stars []Star
	crng  *rand.Rand // comet randomness, kept apart from the stars'
	comet *Comet     // nil when none is in flight
	wait  time.Duration
}

// New returns a w×h simulation that draws randomness from rng.
func New(w, h int, rng *rand.Rand) *Sim {
	s := &Sim{rng: rng, crng: rand.New(rand.NewPCG(rng.Uint64(), rng.Uint64()))}
	s.wait = firstMin + time.Duration(s.crng.Float64()*float64(firstVar))
	s.Resize(w, h)
	return s
}

// Size is the screen size in columns and rows.
func (s *Sim) Size() (w, h int) { return s.w, s.h }

// Stars are the stars. The slice is the sim's own; do not modify it.
func (s *Sim) Stars() []Star { return s.stars }

// Comet is the comet in flight, or nil. Do not modify it.
func (s *Sim) Comet() *Comet { return s.comet }

// Quiet removes all stars and any comet, and postpones the next one by an
// hour. It is for tests.
func (s *Sim) Quiet() {
	s.stars = nil
	s.wait = time.Hour
	s.comet = nil
}

// Place replaces the stars. It is for tests.
func (s *Sim) Place(stars ...Star) { s.stars = stars }

// PlaceComet puts c in flight. It is for tests.
func (s *Sim) PlaceComet(c Comet) { s.comet = &c }

// Resize changes the screen size, keeping the star density constant.
func (s *Sim) Resize(w, h int) {
	s.w, s.h = max(w, 0), max(h, 0)
	want := 0
	if s.w > 0 && s.h > 0 {
		want = max(1, s.w*s.h/cellsPerStar)
	}
	if len(s.stars) > want {
		s.stars = s.stars[:want]
	}
	for i := range s.stars {
		if s.stars[i].X >= float64(s.w) || s.stars[i].Y >= float64(s.h) {
			s.stars[i] = s.spawn()
		}
	}
	for len(s.stars) < want {
		s.stars = append(s.stars, s.spawn())
	}
	s.comet = nil
}

// Step advances the animation by dt.
func (s *Sim) Step(dt time.Duration) {
	dt = max(dt, 0)
	sec := dt.Seconds()
	for i := range s.stars {
		st := &s.stars[i]
		if st.X -= Layers[st.Layer].Speed * sec; st.X < 0 {
			st.X += float64(s.w)
			st.Y = s.rng.Float64() * float64(s.h)
			if st.X >= float64(s.w) { // dt longer than a full screen crossing
				st.X = s.rng.Float64() * float64(s.w)
			}
		}
	}
	if c := s.comet; c != nil {
		c.Age += dt
		c.X += c.VX * sec
		c.Y += c.VY * sec
		// Done once the tail has left the far side too.
		var past float64 // columns beyond the finishing line
		if c.VX > 0 {
			past = c.X - (float64(s.w) + TailCols + 2)
		} else {
			past = -TailCols - 2 - c.X
		}
		if past > 0 {
			s.comet = nil
			// Time already elapsed since the finish counts toward the wait.
			s.wait = repeatMin + time.Duration(s.crng.Float64()*float64(repeatVar)) -
				time.Duration(past/math.Abs(c.VX)*float64(time.Second))
		}
	} else if s.wait -= dt; s.wait <= 0 {
		if s.launch() {
			over := -s.wait.Seconds()
			s.comet.Age = -s.wait // carry over the overshoot
			s.comet.X += s.comet.VX * over
			s.comet.Y += s.comet.VY * over
		} else {
			s.wait = repeatMin
		}
	}
}

// spawn returns a star anywhere on the screen.
func (s *Sim) spawn() Star {
	r, l := s.rng.Float64(), 0
	for l < len(Layers)-1 && r >= Layers[l].Share {
		r -= Layers[l].Share
		l++
	}
	return Star{
		X:     s.rng.Float64() * float64(s.w),
		Y:     s.rng.Float64() * float64(s.h),
		Layer: l,
	}
}

// launch sends a comet in from just off one side, in the upper half of the
// sky, on a gentle downward slant. It reports whether one was started.
func (s *Sim) launch() bool {
	if s.w < 20 || s.h < 6 {
		return false
	}
	speed := float64(s.w) / (crossMin + s.crng.Float64()*crossVar)
	c := &Comet{
		Y:    s.crng.Float64() * float64(s.h) / 2,
		VX:   speed,
		VY:   speed * cometSlope,
		Seed: s.crng.Uint64(),
	}
	if s.crng.IntN(2) == 0 {
		c.VX = -speed
		c.X = float64(s.w) + 1
	} else {
		c.X = -1
	}
	s.comet = c
	return true
}

// Hash maps (seed, i, j) to a stable value in [0, 1).
func Hash(seed uint64, i, j int) float64 {
	z := seed + uint64(i)*0x9e3779b97f4a7c15 + uint64(j+16)*0xbf58476d1ce4e5b9
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	z ^= z >> 31
	return float64(z>>11) / (1 << 53)
}
