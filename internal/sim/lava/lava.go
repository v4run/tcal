// Package lava is the lava-lamp simulation: metaballs drift slowly around
// the screen, bouncing off its edges, and merge and split as they pass each
// other. It knows nothing of how it is drawn; internal/smooth/lava and the
// pixel renderer are its renderers.
//
// Units: a blob's X and VX are in columns, its Y, R and VY in rows (R is the
// radius in rows; it spans R*Aspect columns). Velocities are per second.
// Field is sampled at positions in dots: x in [0, 2w) and y in [0, 4h), one
// cell being 2 dots wide and 4 tall, and the centre of dot (i, j) being
// (i+0.5, j+0.5). Positions are fractional, so a renderer may sample at any
// point, not just dot centres.
package lava

import (
	"math"
	"math/rand/v2"
	"time"
)

const (
	// Step is the interval between ticks.
	Step = 33 * time.Millisecond
	// MinBlobs and MaxBlobs bound the number of metaballs.
	MinBlobs, MaxBlobs = 3, 6
	// Aspect is the height of a terminal cell relative to its width; x
	// distances are divided by it so blobs look round.
	Aspect = 2.0
	// Threshold is the field level of the blob edge. A lone blob of radius r
	// reaches it at distance r.
	Threshold = 1.0
	// Reach is how far, in radii, a blob contributes to the field. Beyond it
	// a blob adds under 1/Reach² and is ignored.
	Reach = 2.0
	// minSpeed and maxSpeed bound blob speed, in rows per second
	// (0.04-0.09 rows per 100 ms).
	minSpeed, maxSpeed = 0.4, 0.9
)

// Blob is one metaball. X is in columns, Y and R in rows; velocities are per
// second.
type Blob struct {
	X, Y, VX, VY, R float64
}

// Sim is a lava lamp filling the whole screen.
type Sim struct {
	rng   *rand.Rand
	w, h  int
	blobs []Blob
}

// New returns a w×h lava lamp that draws randomness from rng.
func New(w, h int, rng *rand.Rand) *Sim {
	s := &Sim{rng: rng}
	s.Resize(w, h)
	return s
}

// Size is the screen size in cells.
func (s *Sim) Size() (w, h int) { return s.w, s.h }

// Blobs returns the metaballs. The slice is the sim's own: read it, do not
// write it.
func (s *Sim) Blobs() []Blob { return s.blobs }

// SetBlobs replaces the metaballs. It is for tests and for scenes that
// script a lamp; the sim's own randomness is not touched.
func (s *Sim) SetBlobs(b []Blob) { s.blobs = append(s.blobs[:0], b...) }

// Resize scatters a fresh set of blobs over a w×h screen.
func (s *Sim) Resize(w, h int) {
	s.w, s.h = max(w, 0), max(h, 0)
	s.blobs = s.blobs[:0]
	if s.w > 0 && s.h > 0 {
		// Keep blobs modest: roughly a ninth of the screen height.
		base := min(max(float64(s.h)/9, 1.5), 5)
		for range MinBlobs + s.rng.IntN(MaxBlobs-MinBlobs+1) {
			a := s.rng.Float64() * 2 * math.Pi
			v := minSpeed + s.rng.Float64()*(maxSpeed-minSpeed)
			s.blobs = append(s.blobs, Blob{
				X:  s.rng.Float64() * float64(s.w),
				Y:  s.rng.Float64() * float64(s.h),
				VX: math.Cos(a) * v * Aspect,
				VY: math.Sin(a) * v,
				R:  base * (0.7 + 0.6*s.rng.Float64()),
			})
		}
	}
}

// Step moves every blob by dt, bouncing off the screen edges.
func (s *Sim) Step(dt time.Duration) {
	sec := max(dt, 0).Seconds()
	for i := range s.blobs {
		b := &s.blobs[i]
		b.X, b.VX = bounce(b.X+b.VX*sec, b.VX, float64(s.w))
		b.Y, b.VY = bounce(b.Y+b.VY*sec, b.VY, float64(s.h))
	}
}

// bounce reflects position p (moving at v) back into [0, limit].
func bounce(p, v, limit float64) (float64, float64) {
	switch {
	case p < 0:
		return min(-p, limit), math.Abs(v)
	case p > limit:
		return max(2*limit-p, 0), -math.Abs(v)
	}
	return p, v
}

// Field is the summed metaball field, Σ r²/d² over every blob within Reach
// radii, at the point (xDots, yDots) in dots. It is at least Threshold inside
// the lamp's blobs.
func (s *Sim) Field(xDots, yDots float64) float32 {
	var f float32
	for _, b := range s.blobs {
		f += contribution(b, xDots, yDots)
	}
	return f
}

// contribution is blob b's share of the field at (xDots, yDots), or 0 beyond
// its reach.
func contribution(b Blob, xDots, yDots float64) float32 {
	dx := (xDots/2 - b.X) / Aspect
	dy := yDots/4 - b.Y
	cut := (b.R * Reach) * (b.R * Reach)
	if d2 := dx*dx + dy*dy; d2 < cut {
		return float32(b.R * b.R / (d2 + 1e-6))
	}
	return 0
}

// AddField adds blob b's field to dst, a row-major grid of dw×dh dots,
// sampling at dot centres and only inside the blob's bounding box. It is
// Field's bulk form: summing every blob into a zeroed grid gives the same
// values as Field at each dot centre.
func AddField(dst []float32, dw, dh int, b Blob) {
	rx, ry := b.R*Reach*Aspect, b.R*Reach // bounding box half-extent, cells
	x0 := max(int(math.Floor((b.X-rx)*2)), 0)
	x1 := min(int(math.Ceil((b.X+rx)*2)), dw-1)
	y0 := max(int(math.Floor((b.Y-ry)*4)), 0)
	y1 := min(int(math.Ceil((b.Y+ry)*4)), dh-1)
	for y := y0; y <= y1; y++ {
		row := dst[y*dw : (y+1)*dw]
		for x := x0; x <= x1; x++ {
			row[x] += contribution(b, float64(x)+0.5, float64(y)+0.5)
		}
	}
}
