package trees

import (
	"math"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/treesim"
)

type pt struct{ x, y float64 }

// birdDots returns the dots of the bird: perched (pecking on the ground
// now and then) or flying with its wings beating.
func (s *Scene) birdDots() []pt {
	b, ok := s.sim.Bird()
	if !ok {
		return nil
	}
	d := b.Dir
	if s.sim.Celebrating(events.Halloween) {
		return batDots(b)
	}
	if b.Flying {
		wing := -1.0
		if math.Sin(b.Flap*14) < 0 {
			wing = 1
		}
		return []pt{
			{b.X, b.Y - 1},
			{b.X - 1, b.Y - 1 + wing}, {b.X + 1, b.Y - 1 + wing},
			{b.X - 2, b.Y - 1 + wing*0.5}, {b.X + 2, b.Y - 1 + wing*0.5},
		}
	}
	// Feet at (x, y): legs, a body row, the head up front and the tail
	// behind; pecking puts the head down.
	head := pt{b.X + d, b.Y - 2}
	if b.Peck > 0 {
		head = pt{b.X + 2*d, b.Y}
	}
	return []pt{
		{b.X, b.Y},
		{b.X - d, b.Y - 1}, {b.X, b.Y - 1}, {b.X + d, b.Y - 1},
		{b.X - 2*d, b.Y - 2},
		head,
	}
}

// batDots is the bird as a bat: in flight, jagged wings beating fast with
// a flutter up and down; at rest, hanging upside down from (x, y).
func batDots(b treesim.Bird) []pt {
	if b.Flying {
		y := b.Y - 1 + 1.5*math.Sin(b.Flap*9)
		up := -1.0
		if math.Sin(b.Flap*22) < 0 {
			up = 1
		}
		return []pt{
			{b.X, y},
			{b.X - 1, y + up}, {b.X + 1, y + up},
			{b.X - 2, y}, {b.X + 2, y},
			{b.X - 3, y + up}, {b.X + 3, y + up},
		}
	}
	return []pt{
		{b.X, b.Y},
		{b.X - 1, b.Y + 1}, {b.X, b.Y + 1}, {b.X + 1, b.Y + 1},
		{b.X, b.Y + 2},
	}
}

// cellOf is the screen cell holding dot p.
func cellOf(p pt) [2]int {
	return [2]int{int(math.Floor(p.x / 2)), int(math.Floor(p.y / 4))}
}
