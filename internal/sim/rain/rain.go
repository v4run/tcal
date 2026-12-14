// Package rain is the rain simulation: drops falling at a gusting slant, and
// the splashes they leave on a ground line. It knows nothing of how it is
// drawn; internal/smooth/rain and internal/pixel/rain are its renderers.
//
// Coordinates are in dots: a drop's X is a fractional column and its Y a
// fractional row, so one cell is 2 dots wide and 4 dots tall by the dots
// package's convention (X*2, Y*4).
package rain

import (
	"math"
	"math/rand/v2"
	"time"
)

const (
	// Step is the interval between ticks.
	Step         = 33 * time.Millisecond
	cellsPerDrop = 70
	// Fall speed in rows per second (0.6-1.05 rows per 70 ms).
	minSpeed    = 0.6 / 0.07
	speedSpread = 0.45 / 0.07
	// MinSpeed and MaxSpeed bound a drop's fall speed, in rows per second.
	MinSpeed = minSpeed
	MaxSpeed = minSpeed + speedSpread
	// MaxWind is the strongest slant, in columns per row fallen.
	MaxWind  = 1.2
	easeRate = 0.02
	// SplashLife is how long a splash lasts.
	SplashLife = 240 * time.Millisecond
	// StreakGap is the distance in rows between a drop's two dots.
	StreakGap = 0.25
)

// Drop is one falling drop.
type Drop struct {
	FX, Y float64 // column (fractional) and row of the leading dot
	Speed float64 // rows per second
}

// Splash is a drop that has hit the ground.
type Splash struct {
	X   float64 // column (fractional)
	Age time.Duration
}

// Sim is the rain simulation.
type Sim struct {
	rng      *rand.Rand
	w, h     int
	drops    []Drop
	splashes []Splash
	wind     float64
	windGoal float64
	windLeft time.Duration
}

// New returns a w×h simulation that draws randomness from rng.
func New(w, h int, rng *rand.Rand) *Sim {
	s := &Sim{rng: rng}
	s.Resize(w, h)
	return s
}

// Size returns the screen size in cells.
func (s *Sim) Size() (w, h int) { return s.w, s.h }

// Ground is the row of the ground line.
func (s *Sim) Ground() int { return s.h - 1 }

// Drops returns the drops. The slice is the simulation's own: read it, don't
// keep it past the next Step or Resize.
func (s *Sim) Drops() []Drop { return s.drops }

// Splashes returns the live splashes, under the same rules as Drops.
func (s *Sim) Splashes() []Splash { return s.splashes }

// Wind is the current slant in columns per row fallen.
func (s *Sim) Wind() float64 { return s.wind }

// WindGoal is the slant the wind is easing toward.
func (s *Sim) WindGoal() float64 { return s.windGoal }

// Calm pins the wind at zero for good, so drops fall straight. For tests and
// scripted scenes.
func (s *Sim) Calm() {
	s.wind, s.windGoal, s.windLeft = 0, 0, time.Hour
}

// Place replaces the drops with ds. For tests and scripted scenes; the next
// Resize restores the usual density.
func (s *Sim) Place(ds ...Drop) { s.drops = ds }

// Resize changes the screen size, keeping the drop density constant.
func (s *Sim) Resize(w, h int) {
	s.w, s.h = max(w, 0), max(h, 0)
	want := s.target()
	if len(s.drops) > want {
		s.drops = s.drops[:want]
	}
	for i := range s.drops {
		if s.drops[i].FX >= float64(s.w) || s.drops[i].Y >= float64(s.Ground()) {
			s.drops[i] = s.spawn(true)
		}
	}
	for len(s.drops) < want {
		s.drops = append(s.drops, s.spawn(true))
	}
	s.splashes = s.splashes[:0]
}

// Step advances the simulation by dt.
func (s *Sim) Step(dt time.Duration) {
	if dt < 0 {
		dt = 0
	}
	sec := dt.Seconds()

	kept := s.splashes[:0]
	for _, sp := range s.splashes {
		if sp.Age += dt; sp.Age < SplashLife {
			kept = append(kept, sp)
		}
	}
	s.splashes = kept

	s.gust(dt)
	ground := float64(s.Ground())
	w := float64(s.w)
	for i := range s.drops {
		d := &s.drops[i]
		dy := d.Speed * sec
		d.Y += dy
		d.FX = Wrap(d.FX+s.wind*dy, w)
		if d.Y >= ground {
			s.splashes = append(s.splashes, Splash{X: d.FX})
			*d = s.spawn(false)
		}
	}
}

func (s *Sim) target() int {
	if s.w == 0 || s.h < 2 {
		return 0
	}
	return max(1, s.w*(s.h-1)/cellsPerDrop)
}

// spawn returns a new drop. Scattered drops start anywhere on screen; others
// start above the top edge so arrivals are staggered.
func (s *Sim) spawn(scattered bool) Drop {
	d := Drop{
		FX:    s.rng.Float64() * float64(s.w),
		Speed: minSpeed + s.rng.Float64()*speedSpread,
	}
	if scattered {
		d.Y = s.rng.Float64() * float64(s.Ground())
	} else {
		d.Y = -s.rng.Float64() * float64(s.h)
	}
	return d
}

// gust eases the wind toward a goal that changes every 2-7 s.
func (s *Sim) gust(dt time.Duration) {
	if s.windLeft -= dt; s.windLeft <= 0 {
		s.windLeft = 2*time.Second + time.Duration(s.rng.Float64()*float64(5*time.Second))
		if s.rng.Float64() < 0.3 {
			s.windGoal = 0
		} else {
			s.windGoal = (s.rng.Float64()*2 - 1) * MaxWind
		}
	}
	k := 1 - math.Pow(1-easeRate, float64(dt)/float64(Step))
	s.wind += (s.windGoal - s.wind) * k
}

// Wrap folds x into [0, w), or returns 0 when w is not positive.
func Wrap(x, w float64) float64 {
	if w <= 0 {
		return 0
	}
	x = math.Mod(x, w)
	if x < 0 {
		x += w
	}
	return x
}
