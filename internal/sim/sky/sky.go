// Package sky is the sky simulation: the time of day, the arc a sun (by day)
// or moon (by night) travels, the moon's phase, drifting clouds, and
// twinkling stars with the sun's shimmer clock. It knows nothing of how it is
// drawn; internal/smooth/sky and internal/pixel/sky are its renderers, which
// keep the sprites and colours.
//
// Units are the ones the smooth renderer already uses. Screen positions on
// the arc (ArcPos) and a cloud's X are in cells; a star's position, SunCentre,
// MoonOrigin, a cloud's Y and CloudDot are in dots, 2 per column and 4 per
// row. Times are in seconds or hours as named.
package sky

import (
	"math"
	"math/rand/v2"
	"time"
)

const (
	// Step is the interval between ticks.
	Step     = 33 * time.Millisecond
	dawnHour = 6  // start of day; the sun rises at the left edge
	duskHour = 18 // start of night; the moon rises at the left edge
	// ArcTop is the screen row of the arc's peak (noon / midnight).
	ArcTop = 1
	// MaxArcRows is the lowest row the arc reaches, at most.
	MaxArcRows = 7
	starCells  = 30 // sky cells per star
	cloudCols  = 45 // screen columns per cloud
	maxClouds  = 3  // clouds on even the widest screen

	// SunDrop is how many dots below the arc point the sun disc's centre
	// sits, so the top ray is still on screen at noon.
	SunDrop = 4
	// RayReach is how far, in dots, the sun's rays extend below its centre.
	RayReach = 8
	// MoonDots is the moon's diameter in dots: 4 cells wide, 2 rows tall.
	MoonDots = 8
	// CloudMaxH is the height in dots of the tallest cloud sprite.
	CloudMaxH = 7

	// WarmHours is how near the horizon, in hours, the sun is still warm.
	WarmHours = 1.0

	minStarPeriod = 8.0  // seconds between a star's twinkles, at least
	maxStarPeriod = 24.0 // and at most
	// TwinkleSecs is how long a twinkle lasts.
	TwinkleSecs = 0.4

	minCloudSpeed = 0.2 // cells per second
	maxCloudSpeed = 0.4
)

// ShimmerPeriod is how long the sun's rays hold each of their two frames.
const ShimmerPeriod = 1600 * time.Millisecond

// cloudWidths are the widths in dots of the renderer's cloud sprites, by
// shape. A cloud wraps once it has drifted off the right edge.
var cloudWidths = [...]int{14, 17, 8}

// CloudShapes is the number of cloud shapes a Cloud's Shape indexes.
const CloudShapes = len(cloudWidths)

// CloudWidth is the width in dots of cloud shape i.
func CloudWidth(i int) int { return cloudWidths[i] }

// synodicMonth is the mean length of a lunar cycle, in days.
const synodicMonth = 29.530588853

// refNewMoon is a known new moon used as the phase origin.
var refNewMoon = time.Date(2000, time.January, 6, 18, 14, 0, 0, time.UTC)

// Star is one star. X and Y are dot positions.
type Star struct {
	X, Y   int
	Period float64 // seconds between twinkles
	Offset float64 // phase within Period, in seconds
}

// Cloud is one cloud.
type Cloud struct {
	X     float64 // left edge, in cells
	Y     int     // top edge, in dot rows
	Speed float64 // cells per second
	Shape int     // which of CloudShapes shapes
}

// Sim is a sky over a w×h screen.
type Sim struct {
	rng     *rand.Rand
	w, h    int
	now     time.Time
	hasTime bool
	t       float64 // seconds stepped, for shimmer and twinkle
	stars   []Star
	clouds  []Cloud
}

// New returns a w×h sky that draws randomness from rng. It has no time until
// the first SetTime.
func New(w, h int, rng *rand.Rand) *Sim {
	s := &Sim{rng: rng}
	s.Resize(w, h)
	return s
}

// Resize changes the screen size and rescatters stars and clouds.
func (s *Sim) Resize(w, h int) {
	s.w, s.h = max(w, 0), max(h, 0)
	s.scatter()
}

// SetTime positions the sun or moon for now. The shown month is ignored.
func (s *Sim) SetTime(now, _ time.Time) {
	s.now, s.hasTime = now, true
}

// Step drifts the clouds and advances the shimmer and twinkle clock by dt.
func (s *Sim) Step(dt time.Duration) {
	sec := max(dt, 0).Seconds()
	s.t += sec
	for i := range s.clouds {
		c := &s.clouds[i]
		c.X += c.Speed * sec
		if c.X > float64(s.w) {
			c.X = -float64(cloudWidths[c.Shape]) / 2
			c.Y = s.cloudRow()
		}
	}
}

// Size is the screen size in cells.
func (s *Sim) Size() (w, h int) { return s.w, s.h }

// HasTime reports whether SetTime has been called.
func (s *Sim) HasTime() bool { return s.hasTime }

// Now is the time given to SetTime.
func (s *Sim) Now() time.Time { return s.now }

// Seconds is the time stepped so far, in seconds.
func (s *Sim) Seconds() float64 { return s.t }

// Stars are the stars. The slice belongs to the sim: do not modify it.
func (s *Sim) Stars() []Star { return s.stars }

// Clouds are the clouds. The slice belongs to the sim: do not modify it.
func (s *Sim) Clouds() []Cloud { return s.clouds }

// ClearClouds removes every cloud until the next Resize.
func (s *Sim) ClearClouds() { s.clouds = nil }

// ShimmerFrame is which of the sun's two ray frames shows now.
func (s *Sim) ShimmerFrame() int { return int(s.t/ShimmerPeriod.Seconds()) % 2 }

// Twinkling reports whether st is mid-twinkle now.
func (s *Sim) Twinkling(st Star) bool {
	return math.Mod(s.t+st.Offset, st.Period) < TwinkleSecs
}

// IsDay reports whether t falls in the sun's half of the day.
func IsDay(t time.Time) bool {
	h := t.Hour()
	return h >= dawnHour && h < duskHour
}

// hours is t's time of day in hours.
func hours(t time.Time) float64 {
	return float64(t.Hour()) + float64(t.Minute())/60 +
		(float64(t.Second())+float64(t.Nanosecond())/1e9)/3600
}

// ArcFraction is how far across the sky the sun (by day) or moon (by night)
// has travelled at t, in [0, 1).
func ArcFraction(t time.Time) float64 {
	start := float64(dawnHour)
	if !IsDay(t) {
		start = duskHour
	}
	return math.Mod(hours(t)-start+24, 24) / (duskHour - dawnHour)
}

// ArcBottom is the row where the sun or moon rises and sets.
func (s *Sim) ArcBottom() int {
	return max(ArcTop, min(s.h/3, MaxArcRows))
}

// ArcPos is the point, in cells, on the arc at fraction f. It is not rounded
// to a cell, so the sun and moon glide.
func (s *Sim) ArcPos(f float64) (x, y float64) {
	bottom := float64(s.ArcBottom())
	x = f * float64(max(s.w-1, 0))
	y = bottom - (bottom-ArcTop)*math.Sin(math.Pi*f)
	return x, y
}

// SunCentre is the dot corner at the middle of the sun's disc.
func (s *Sim) SunCentre() (dx, dy int) {
	x, y := s.ArcPos(ArcFraction(s.now))
	// Keep the disc and rays whole above the limit on short screens.
	return int(math.Round(x * 2)), min(int(math.Round(y*4))+SunDrop, s.Limit()-RayReach-1)
}

// MoonOrigin is the dot at the top left of the moon's bounding square.
func (s *Sim) MoonOrigin() (dx, dy int) {
	x, y := s.ArcPos(ArcFraction(s.now))
	return int(math.Round(x*2)) - MoonDots/2, min(int(math.Round(y*4))-MoonDots/2, s.Limit()-MoonDots)
}

// CloudDot is cloud i's left edge in dot columns, as plotted.
func (s *Sim) CloudDot(i int) int { return int(math.Floor(s.clouds[i].X * 2)) }

// Warmth is how warm the sun's tint is at t: 0 at the horizon up to 1 an
// hour (WarmHours) above it, clamped to [0, 1].
func Warmth(t time.Time) float64 {
	h := hours(t)
	d := min(h-dawnHour, duskHour-h) / WarmHours
	if d >= 1 {
		return 1
	}
	return max(d, 0)
}

// MoonPhase returns the lunar phase at t in [0, 1): 0 is new, 0.25 first
// quarter, 0.5 full and 0.75 last quarter.
func MoonPhase(t time.Time) float64 {
	days := t.Sub(refNewMoon).Hours() / 24
	p := math.Mod(days/synodicMonth, 1)
	if p < 0 {
		p++
	}
	return p
}

// MoonLit reports whether the point (u, v) of the unit disc is sunlit at
// phase p, as seen from the northern hemisphere (waxing lit on the right).
func MoonLit(p, u, v float64) bool {
	if u*u+v*v > 1 {
		return false
	}
	t := math.Cos(2*math.Pi*p) * math.Sqrt(1-v*v)
	if p < 0.5 {
		return u > t
	}
	return u < -t
}

func (s *Sim) cloudRow() int {
	row := ArcTop*4 + s.rng.IntN(max((s.ArcBottom()-ArcTop)*4, 1))
	// Cap the row so even the tallest cloud fits above the limit.
	return max(min(row, s.Limit()-CloudMaxH), 0)
}

func (s *Sim) scatter() {
	rows := s.ArcBottom() + 2
	s.stars = s.stars[:0]
	for range s.w * rows / starCells {
		period := minStarPeriod + (maxStarPeriod-minStarPeriod)*s.rng.Float64()
		s.stars = append(s.stars, Star{
			X: s.rng.IntN(s.w * 2), Y: s.rng.IntN(rows * 4),
			Period: period, Offset: period * s.rng.Float64(),
		})
	}
	s.clouds = s.clouds[:0]
	for range min(s.w/cloudCols, maxClouds) {
		s.clouds = append(s.clouds, Cloud{
			X:     float64(s.rng.IntN(max(s.w, 1))),
			Y:     s.cloudRow(),
			Speed: minCloudSpeed + (maxCloudSpeed-minCloudSpeed)*s.rng.Float64(),
			Shape: s.rng.IntN(CloudShapes),
		})
	}
}

// Limit is the first dot row below the upper third, which nothing reaches.
func (s *Sim) Limit() int { return s.h / 3 * 4 }
