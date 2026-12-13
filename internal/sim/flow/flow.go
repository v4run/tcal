// Package flow is the flow-field simulation: particles glide along a smoothly
// varying, slowly changing vector field, each remembering a short trail of
// past positions. It knows nothing of how it is drawn; internal/smooth/flow
// is its renderer.
//
// Coordinates are in cells, fractional: a particle's X is a column and its Y
// a row (multiply by 2 and 4 for the dots package's dots). The field's time
// is an abstract phase that advances at FieldRate per second.
package flow

import (
	"math"
	"math/rand/v2"
	"time"
)

const (
	// Step is the interval between ticks.
	Step = 33 * time.Millisecond
	// cellsPerParticle sets particle density; the count is clamped to
	// [minParticles, maxParticles].
	cellsPerParticle           = 300
	minParticles, maxParticles = 6, 48
	// Speed is how far a particle moves per second, in columns
	// (0.6 columns per 80 ms).
	Speed = 0.6 / 0.08
	// Aspect is the height of a terminal cell relative to its width.
	Aspect = 2.0
	// fieldRate is how fast the field's time advances per second
	// (0.008 per 80 ms).
	fieldRate = 0.008 / 0.08
	// Particle lifetimes in seconds (60-180 ticks of 80 ms).
	minLife, maxLife = 60 * 0.08, 180 * 0.08
	// TrailLen is the number of trail points remembered behind a head,
	// sampled every TrailGap. At Speed (7.5 columns/s) 160 ms puts
	// consecutive points 1.2 columns apart.
	TrailLen = 3
	TrailGap = 160 * time.Millisecond
	// Hues is the number of hues particles alternate between by slot.
	Hues = 2
)

// Particle is one particle and its trail.
type Particle struct {
	X, Y  float64 // head position, in cells
	Life  float64 // seconds left
	Hue   int     // 0 or 1 (see Hues), fixed for the particle slot
	Trail [TrailLen][2]float64
	N     int           // trail points recorded; Trail[0] is the newest
	since time.Duration // time since the last trail point
}

// Sim is the flow-field simulation.
type Sim struct {
	rng   *rand.Rand
	w, h  int
	t     float64 // field time
	ps    []Particle
	gap   time.Duration
	field func(x, y float64) float64 // field direction override
}

// New returns a w×h simulation that draws randomness from rng.
func New(w, h int, rng *rand.Rand) *Sim {
	s := &Sim{rng: rng, t: rng.Float64() * 100, gap: TrailGap}
	s.Resize(w, h)
	return s
}

// Size is the simulated area in cells.
func (s *Sim) Size() (w, h int) { return s.w, s.h }

// Particles are the particles, for reading only; the slice is valid until the
// next Resize.
func (s *Sim) Particles() []Particle { return s.ps }

// SetField overrides the field direction (radians at x, y) with f, or
// restores the built-in field when f is nil. Intended for tests.
func (s *Sim) SetField(f func(x, y float64) float64) { s.field = f }

// SetParticles replaces the particles with ps. Intended for tests.
func (s *Sim) SetParticles(ps []Particle) { s.ps = ps }

// Resize respawns the particles for a w×h screen. Hues alternate by slot, so
// colour never consumes randomness.
func (s *Sim) Resize(w, h int) {
	s.w, s.h = max(w, 0), max(h, 0)
	s.ps = s.ps[:0]
	if s.w == 0 || s.h == 0 {
		return
	}
	n := min(max(s.w*s.h/cellsPerParticle, minParticles), maxParticles)
	for i := range n {
		p := Particle{Hue: i % Hues}
		s.spawn(&p)
		p.Life = 1 + s.rng.Float64()*(maxLife-1) // stagger respawns
		s.ps = append(s.ps, p)
	}
}

func (s *Sim) spawn(p *Particle) {
	p.X = s.rng.Float64() * float64(s.w)
	p.Y = s.rng.Float64() * float64(s.h)
	p.Life = minLife + s.rng.Float64()*(maxLife-minLife)
	p.N, p.since = 0, 0
}

// Angle returns the field direction at (x, y), in radians. x is scaled by
// Aspect so the field's features are round on screen.
func (s *Sim) Angle(x, y float64) float64 {
	if s.field != nil {
		return s.field(x, y)
	}
	x /= Aspect
	t := s.t
	v := math.Sin(x*0.09+t) + math.Cos(y*0.11-0.8*t) + 0.5*math.Sin((x-y)*0.05+0.5*t)
	return v * math.Pi / 1.25
}

// Step advances the simulation by dt.
func (s *Sim) Step(dt time.Duration) {
	dt = max(dt, 0)
	sec := dt.Seconds()
	s.t += fieldRate * sec
	for i := range s.ps {
		p := &s.ps[i]
		if p.since += dt; p.since >= s.gap {
			p.since -= s.gap
			copy(p.Trail[1:], p.Trail[:TrailLen-1])
			p.Trail[0] = [2]float64{p.X, p.Y}
			p.N = min(p.N+1, TrailLen)
		}
		a := s.Angle(p.X, p.Y)
		p.X += math.Cos(a) * Speed * sec
		p.Y += math.Sin(a) * Speed * sec / Aspect
		p.Life -= sec
		if p.Life <= 0 || p.X < 0 || p.Y < 0 || p.X >= float64(s.w) || p.Y >= float64(s.h) {
			s.spawn(p)
		}
	}
}
