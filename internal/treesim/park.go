package treesim

import (
	"math"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/scene"
)

// The bench and lamp post, in dots.
const (
	BenchW  = 28 // the bench's width
	BenchH  = 12 // and height
	lampH   = 30 // the lamp's full height
	lampMin = 20 // shortest the lamp shrinks to before it is left out
	lampGap = 12 // dots between the bench and the lamp post
)

var (
	glowCol   = scene.RGB{R: 235, G: 205, B: 130}
	warmGlow  = scene.RGB{R: 255, G: 180, B: 90}
	eerieGlow = scene.RGB{R: 170, G: 225, B: 140}
)

// Park is where the bench and lamp post stand, centred on the ground below
// the calendar: the bench's top-left dot, the lamp's pole column and the
// row of its cap, and whether each fits below the calendar.
type Park struct {
	BenchX, BenchY float64
	Bench          bool
	LampX, LampTop float64
	Lamp           bool
}

// freeBelow is the number of dot rows between the calendar box and the
// ground; the whole screen when no box is known.
func (s *Sim) freeBelow() float64 {
	ground := float64(s.h*4 - 2)
	if !s.boxSet || s.box.Y0 == -1 {
		return ground
	}
	return ground - float64((s.box.Y1+1)*4)
}

// Park is where the bench and lamp post stand.
func (s *Sim) Park() Park {
	ground := float64(s.h*4 - 2)
	free := s.freeBelow()
	cx := float64(s.w)
	if s.boxSet && s.box.Y0 != -1 {
		cx = float64(s.box.X0 + s.box.X1)
	}
	bx, by := cx-BenchW/2, ground-BenchH+1
	// The lamp shrinks to the room below the calendar.
	lh := min(lampH, free-2)
	// Put the cap on the first dot row of a cell, so a bird on it sits in
	// the cell above and never greys the glow.
	ltop := math.Ceil((ground-lh+1)/4) * 4
	lh = ground - ltop + 1
	lx := bx + BenchW + lampGap
	return Park{BenchX: bx, BenchY: by, Bench: free >= BenchH+2, LampX: lx, LampTop: ltop, Lamp: lh >= lampMin}
}

// Flicker is the lamp's brightness, 0 to 1: a slow drift between about
// 0.88 and 1, and now and then (about one 1/8 s slot in 80) a brief dip.
func (s *Sim) Flicker() float64 {
	k := 0.94 + 0.04*math.Sin(s.t*2.3) + 0.02*math.Sin(s.t*7.1)
	if Hash(int(s.t*8), 3, 9) < 1.0/80 {
		k *= 0.6
	}
	return k
}

// Glow is the lamp's colour at full brightness: warmer at Diwali, eerie
// green at Halloween.
func (s *Sim) Glow() scene.RGB {
	switch {
	case s.Celebrating(events.Diwali):
		return warmGlow
	case s.Celebrating(events.Halloween):
		return eerieGlow
	}
	return glowCol
}
