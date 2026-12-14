// Package container is the side-scroller simulation: a shipping container
// slides along the bottom strip of the screen and hops over bushes on a
// parabola. It knows nothing of how things are drawn;
// internal/smooth/container is its renderer, and keeps the bush pixels, the
// ground and the colours.
//
// Units are the ones the smooth renderer already uses. Everything is in
// dots, 2 per column and 4 per row: the world offset, a bush's X (a world
// dot column), and the strip geometry, whose rows are counted from the top
// of the Height-row strip. Times are in seconds. The widths the stepping
// needs (a bush's width) come from this package's size table, which the
// renderer's art must match.
//
// The strip is hidden when the calendar box would touch it. That is a
// drawing decision only, so the sim has no SetBox.
package container

import (
	"math"
	"math/rand/v2"
	"time"
)

// Height is the number of rows the strip occupies at the bottom of the
// screen, the same as classic: the ground plus the container at peak jump.
const Height = 6

// MinWidth is the narrowest screen the scene will draw on.
const MinWidth = 40

// Step is the interval between ticks.
const Step = 33 * time.Millisecond

// DotSpeed is the scroll speed in dots per second: classic moves one
// column (two dots) every 40 ms.
const DotSpeed = 2 / 0.04

// Gaps between bushes, in columns, as classic.
const (
	MinGap    = 40
	GapSpread = 50
)

// Strip geometry in dots (Height*4 = 24 rows). The container rests with its
// top on RestTop and its bottom just above the ground on GroundRow.
const (
	SpriteX   = 8  // dot column of the container's left edge (classic: 4 columns)
	SpriteW   = 25 // odd, so both end walls carry a rib
	SpriteH   = 10
	GroundRow = 20
	RestTop   = GroundRow - SpriteH
)

// The jump: JumpH dots high at its peak, JumpDur seconds long (classic:
// 0.88 s). Bushes are at most 5 dots tall and 10 wide, so the container is
// above every bush for 0.71*JumpDur = 0.71 s, longer than the 0.68 s the
// widest bush takes to pass under it.
const (
	JumpH   = RestTop // the peak touches the strip's top
	JumpDur = 1.0
)

// bushWidths are the dot widths of the bush shapes, indexed by Bush.Shape.
// The renderer's art has the same widths (its tests pin that).
var bushWidths = [...]int{6, 8, 10, 8}

// Shapes is the number of bush shapes.
const Shapes = len(bushWidths)

// BushWidth is the width in dots of a bush of the given shape.
func BushWidth(shape int) int { return bushWidths[shape] }

// Bush is a bush in the world.
type Bush struct {
	X     int // world dot column of the left edge
	Shape int // index into the renderer's shapes, below Shapes
}

// Sim is the scrolling world.
type Sim struct {
	rng    *rand.Rand
	w, h   int
	offset float64 // world dot column shown at screen dot 0
	bushes []Bush  // sorted by X
	nextX  int     // world dot column of the next bush to spawn
	jumpT  float64 // seconds into the current jump, or -1 on the ground
	jumped int     // X of the last bush jumped
}

// New returns a w×h sim that draws randomness from rng.
func New(w, h int, rng *rand.Rand) *Sim {
	s := &Sim{rng: rng, jumpT: -1, jumped: math.MinInt}
	s.Resize(w, h)
	s.nextX = s.w * 2 // the first bush scrolls in from the right edge
	return s
}

// Size is the screen size in columns and rows.
func (s *Sim) Size() (w, h int) { return s.w, s.h }

// Offset is the world dot column shown at screen dot 0.
func (s *Sim) Offset() float64 { return s.offset }

// Bushes are the bushes now in the world, sorted by X. The slice is the
// sim's own: read it, don't change it.
func (s *Sim) Bushes() []Bush { return s.bushes }

// Jumping reports whether the container is in the air.
func (s *Sim) Jumping() bool { return s.jumpT >= 0 }

// JumpT is the seconds into the current jump, or -1 on the ground.
func (s *Sim) JumpT() float64 { return s.jumpT }

// Resize changes the screen size without resetting the world.
func (s *Sim) Resize(w, h int) { s.w, s.h = max(w, 0), max(h, 0) }

// Step scrolls the world by dt and flies or lands the container.
func (s *Sim) Step(dt time.Duration) {
	sec := max(dt, 0).Seconds()
	s.offset += DotSpeed * sec

	for len(s.bushes) > 0 && float64(s.bushes[0].X+BushWidth(s.bushes[0].Shape)) <= s.offset {
		s.bushes = s.bushes[1:]
	}
	for float64(s.nextX) < s.offset+float64(s.w*2) {
		s.bushes = append(s.bushes, Bush{X: s.nextX, Shape: s.rng.IntN(Shapes)})
		s.nextX += 2 * (MinGap + s.rng.IntN(GapSpread))
	}

	if s.jumpT >= 0 {
		if s.jumpT += sec; s.jumpT >= JumpDur {
			s.jumpT = -1
		}
	}
	if s.jumpT < 0 {
		s.takeoff()
	}
}

// Script replaces the world's bushes with bs and stops random spawning, for
// tests and scripted scenes. bs must be sorted by X.
func (s *Sim) Script(bs []Bush) {
	s.bushes = bs
	s.nextX = math.MaxInt / 2
}

// Hop starts a jump t seconds in, for tests and scripted scenes.
func (s *Sim) Hop(t float64) { s.jumpT = t }

// takeoff starts a jump when the next bush is Lead(shape) dots ahead of the
// container's front. A frame that lands past that point starts the jump as
// far along as the overshoot, so the arc stays centred on the bush.
func (s *Sim) takeoff() {
	front := float64(SpriteX + SpriteW)
	for _, b := range s.bushes {
		if b.X <= s.jumped {
			continue
		}
		dist := float64(b.X) - s.offset - front
		l := Lead(b.Shape)
		if dist > l {
			return
		}
		s.jumped = b.X
		if late := (l - dist) / DotSpeed; late < JumpDur {
			s.jumpT = late
			return
		}
	}
}

// Lead is how far ahead of the container's front a bush's left edge is at
// takeoff, in dots: the apex then falls with the container centred over
// the bush.
func Lead(shape int) float64 {
	return DotSpeed*JumpDur/2 - float64(SpriteW+BushWidth(shape))/2
}

// Lift is the container's height above its resting place, in dots.
func (s *Sim) Lift() float64 {
	if s.jumpT < 0 {
		return 0
	}
	tau := s.jumpT / JumpDur
	return 4 * JumpH * tau * (1 - tau)
}

// Top is the strip dot row of the container's top.
func (s *Sim) Top() int { return int(math.Floor(RestTop - s.Lift())) }
