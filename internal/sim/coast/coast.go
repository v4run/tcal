// Package coast is the coast simulation: seen from the side along the bottom
// of the screen, a sandy beach on the left, the sea on the right with rocks
// standing in it. Swells roll in from the right, burst into spray against the
// rocks and wash up the sand. At New Year, fireworks go off over the sea. The
// sim knows nothing of how any of it is drawn; internal/smooth/coast is its
// renderer, which keeps the colours and the box rule.
//
// Units are the ones the smooth renderer already uses. Positions along the
// strip (a rock's Cx and R, a swell's X, a drop's X, the run-up front, the
// shore) are dot columns, 2 per screen column, and heights (a drop's Y, the
// sea and sand rows, a rock's tops) are dot rows from the strip's top, 4 per
// row, the strip being Height rows tall. Speeds are dots per second and times
// are seconds. The firework area is in cells: Width columns by SkyRows rows at
// the strip's top.
//
// The strip is hidden when the calendar box would touch it, or the screen is
// narrower than MinWidth. That is a drawing decision only, so the sim has no
// SetBox.
package coast

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/scene"
	"github.com/v4run/tcal/internal/smooth/eventart"
)

// Height is the number of rows the strip occupies at the bottom of the
// screen.
const Height = 8

// MinWidth is the narrowest screen the scene will draw on.
const MinWidth = 40

// Step is the interval between ticks.
const Step = 33 * time.Millisecond

// Dot geometry of the strip (Height*4 = 32 dot rows).
const (
	SeaRow   = 22.0 // dot row of the calm sea surface
	SandTop  = 14.0 // dot row of the sand at the screen's left edge
	BeachEnd = 0.32 // fraction of the width where the sand meets the sea
)

// Swell timing and shape.
const (
	waveMin    = 4.0  // seconds between swells, at least
	waveSpread = 3.5  // extra random seconds
	waveSpeed  = 22.0 // dots per second, leftwards
	waveAmp    = 3.2  // peak height in dot rows
	WaveSigma  = 9.0  // half-width of the swell in dots
	rockDamp   = 0.55 // fraction of a swell left after a rock
)

// SprayCol is the colour of a spray drop.
var SprayCol = scene.RGB{R: 225, G: 235, B: 245}

// SkyRows is the band at the top of the strip, above the sea, where New Year
// fireworks go off; fwMaxR is their largest radius in rows.
const (
	SkyRows = 4
	fwMaxR  = 1.4
)

// Rock is a rounded outcrop standing on the sea floor.
type Rock struct {
	Cx, R  float64   // centre and half-width, in dots
	Height float64   // dots above the sea surface at its peak
	Tops   []float64 // dot row of the top at each column from Cx-R
}

// Swell is one wave travelling leftwards.
type Swell struct {
	X    float64 // dot column of its crest
	Amp  float64
	hits map[int]bool // rocks it has already hit
}

// Drop is a spray particle.
type Drop struct {
	X, Y, VX, VY float64 // dots and dots per second
	Age, Life    float64 // seconds
	Col          scene.RGB
}

// Sim is the coast.
type Sim struct {
	rng    *rand.Rand
	w, h   int
	t      float64 // seconds since start
	rocks  []Rock
	swells []*Swell
	drops  []Drop
	wait   float64 // seconds until the next swell
	// The wash up the beach: the front's dot column, its speed, and how
	// wet each sand column is (0 dry, 1 just washed).
	runup    float64
	runupV   float64
	running  bool
	wet      []float64
	shoreCol float64 // dot column where the sand meets the calm sea

	// Holiday events: whether they are on, the birthday, and the New Year
	// fireworks over the sea while they go off.
	events   bool
	birthday *events.MonthDay
	fw       *eventart.Fireworks
	fwRate   float64 // launches per second
}

// New returns a w×h sim that draws randomness from rng.
func New(w, h int, rng *rand.Rand) *Sim {
	s := &Sim{rng: rng, wait: 1 + rng.Float64()*2}
	s.Resize(w, h)
	return s
}

// Size is the screen size the sim was laid out for.
func (s *Sim) Size() (w, h int) { return s.w, s.h }

// T is the seconds since the start.
func (s *Sim) T() float64 { return s.t }

// Rocks are the outcrops standing in the sea.
func (s *Sim) Rocks() []Rock { return s.rocks }

// Swells are the waves travelling in, in the order they were launched.
func (s *Sim) Swells() []*Swell { return s.swells }

// Drops are the spray particles in the air.
func (s *Sim) Drops() []Drop { return s.drops }

// Wet is how wet each sand dot column is, 0 dry to 1 just washed.
func (s *Sim) Wet() []float64 { return s.wet }

// Running reports whether a wash is climbing the beach, and Runup is the dot
// column of its front.
func (s *Sim) Running() bool  { return s.running }
func (s *Sim) Runup() float64 { return s.runup }

// ShoreCol is the dot column where the sand meets the calm sea.
func (s *Sim) ShoreCol() float64 { return s.shoreCol }

// Fireworks are the New Year fireworks over the sea, or nil when none are on.
// Their area is the screen width by SkyRows rows at the strip's top.
func (s *Sim) Fireworks() *eventart.Fireworks { return s.fw }

// Resize lays the coast out afresh for the new width.
func (s *Sim) Resize(w, h int) {
	s.w, s.h = max(w, 0), max(h, 0)
	W := float64(s.w * 2)
	s.shoreCol = W * BeachEnd
	s.wet = make([]float64, s.w*2)
	s.swells, s.drops, s.running = nil, nil, false
	s.rocks = s.rocks[:0]
	if s.w >= MinWidth {
		// A low rock in mid-sea and a tall one near the right edge.
		s.rocks = append(s.rocks,
			s.newRock(W*0.58, W*0.035+4, 7),
			s.newRock(W*0.86, W*0.05+6, 15),
		)
		if s.w >= 100 {
			s.rocks = append(s.rocks, s.newRock(W*0.72, W*0.02+3, 4))
		}
	}
	if s.fw != nil {
		s.fw.Resize(s.w, SkyRows)
	}
}

func (s *Sim) newRock(cx, r, height float64) Rock {
	rk := Rock{Cx: cx, R: r, Height: height}
	n := int(2*r) + 1
	phase := s.rng.Float64() * 10
	for i := range n {
		u := (float64(i) - r) / r
		shape := math.Pow(max(0, 1-u*u), 0.6)
		bump := 0.12*math.Sin(float64(i)*0.9+phase) + 0.08*math.Sin(float64(i)*2.3+phase*2)
		rk.Tops = append(rk.Tops, SeaRow-height*shape*(1+bump)+1.5)
	}
	return rk
}

// Step advances the animation by dt.
func (s *Sim) Step(dt time.Duration) {
	sec := max(dt, 0).Seconds()
	s.t += sec
	if s.w < MinWidth {
		return
	}
	if s.fw != nil {
		s.fw.Step(dt, s.fwRate)
	}
	W := float64(s.w * 2)

	if s.wait -= sec; s.wait <= 0 {
		s.swells = append(s.swells, &Swell{X: W + 3*WaveSigma, Amp: waveAmp * (0.75 + 0.5*s.rng.Float64()), hits: map[int]bool{}})
		s.wait = waveMin + s.rng.Float64()*waveSpread
	}

	live := s.swells[:0]
	for _, sw := range s.swells {
		sw.X -= waveSpeed * sec
		for i, rk := range s.rocks {
			face := rk.Cx + rk.R*0.6
			if !sw.hits[i] && sw.X <= face {
				sw.hits[i] = true
				s.splash(rk, sw.Amp)
				sw.Amp *= rockDamp
			}
		}
		if sw.X <= s.shoreCol+WaveSigma {
			s.startRunup(sw.Amp)
			continue
		}
		live = append(live, sw)
	}
	s.swells = live

	if s.running {
		// The front climbs the beach, slows, then slides back.
		s.runupV += 18 * sec // decelerates the leftward climb
		s.runup += s.runupV * sec
		lo := int(max(s.runup, 0))
		for x := lo; x < int(s.shoreCol) && x < len(s.wet); x++ {
			s.wet[x] = 1
		}
		if s.runup >= s.shoreCol {
			s.running = false
		}
	}
	for x := range s.wet {
		s.wet[x] = max(0, s.wet[x]-sec/4)
	}

	alive := s.drops[:0]
	for _, d := range s.drops {
		d.Age += sec
		if d.Age >= d.Life {
			continue
		}
		d.VY += 40 * sec // gravity, dots per second squared
		d.X += d.VX * sec
		d.Y += d.VY * sec
		if d.Y > SeaRow+1 {
			continue
		}
		alive = append(alive, d)
	}
	s.drops = alive
}

// splash throws spray up the seaward face of rk, more for a bigger swell.
func (s *Sim) splash(rk Rock, amp float64) {
	n := int(18 * amp)
	face := rk.Cx + rk.R*0.5
	for range n {
		up := 14 + s.rng.Float64()*10*amp/waveAmp + rk.Height*0.6
		s.drops = append(s.drops, Drop{
			X:    face + s.rng.Float64()*rk.R*0.6,
			Y:    SeaRow - 1 - s.rng.Float64()*3,
			VX:   (s.rng.Float64() - 0.3) * 14,
			VY:   -up,
			Life: 0.9 + s.rng.Float64()*0.8,
			Col:  SprayCol,
		})
	}
}

// startRunup sends a sheet of water up the sand.
func (s *Sim) startRunup(amp float64) {
	s.running = true
	s.runup = s.shoreCol
	s.runupV = -(10 + 8*amp/waveAmp) // leftwards, dots per second
}

// SandRow is the dot row of the beach surface at column x.
func (s *Sim) SandRow(x float64) float64 {
	return SandTop + (SeaRow+3-SandTop)*x/s.shoreCol
}

// Surface is the dot row of the sea surface at column x.
func (s *Sim) Surface(x float64) float64 {
	y := SeaRow + 0.6*math.Sin(x*0.21-s.t*1.7) + 0.4*math.Sin(x*0.08+s.t*0.9)
	for _, sw := range s.swells {
		d := (x - sw.X) / WaveSigma
		y -= sw.Amp * math.Exp(-d*d)
	}
	return y
}

// Celebrates reports whether the scene has a way to mark the event.
func Celebrates(k events.Kind) bool { return k == events.NewYear }

// EnableEvents turns on holiday events, including the birthday if non-nil.
func (s *Sim) EnableEvents(birthday *events.MonthDay) {
	s.events, s.birthday = true, birthday
}

// SetTime starts New Year fireworks over the sea while New Year is the
// active event at now, busiest around midnight, and stops them after.
func (s *Sim) SetTime(now, _ time.Time) {
	occ, ok := events.Active(now, s.birthday)
	if !s.events || !ok || !Celebrates(occ.Kind) {
		s.fw = nil
		return
	}
	if s.fw == nil {
		s.fw = eventart.NewFireworks(rand.New(rand.NewPCG(s.rng.Uint64(), s.rng.Uint64())), fwMaxR)
		s.fw.Resize(s.w, SkyRows)
	}
	s.fwRate = eventart.NewYearRate(now)
}
