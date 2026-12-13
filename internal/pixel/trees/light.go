package trees

import (
	"math"

	"github.com/v4run/tcal/internal/scene"
)

// The lamp's light: how far it reaches, in cells across, how strongly it
// tints what it falls on, and its glow and pool on the ground.
const (
	lightReach = 12  // cells
	lightTint  = 0.7 // blend toward the glow at full light
	glassGlowR = 2.5 // cells
	glassGlowA = 0.5
	airR       = 0.8 // of the reach: the faint light in the air around it
	airA       = 0.1
	poolRX     = 6   // cells
	poolRY     = 0.6 // cells
	poolA      = 0.6
)

// lamp is the light source for the frame being painted: the glass's centre
// in pixels, the light's reach in pixels and its brightness now.
type lamp struct {
	on      bool
	x, y, r float64
	k       float64
	col     scene.RGB
	gx, gy  float64 // the pool's centre on the ground
	cw, ch  float64 // a cell's size
}

// setLight places the lamp's light for this frame, or turns it off when
// the lamp doesn't fit.
func (s *Scene) setLight(p painter) {
	pk := s.sim.Park()
	if !pk.Lamp {
		s.light = lamp{}
		return
	}
	cx, _ := p.mid(pk.LampX, 0)
	_, g0 := p.at(0, pk.LampTop+0.8)
	_, g1 := p.at(0, pk.LampTop+4)
	_, gy := p.at(0, s.sim.Ground()+0.7)
	cw, ch := 2*p.kx, 4*p.ky
	s.light = lamp{
		on: true, x: cx, y: (g0 + g1) / 2, r: lightReach * cw,
		k: s.sim.Flicker(), col: s.sim.Glow(),
		gx: cx, gy: gy, cw: cw, ch: ch,
	}
}

// lightAt is the lamp's light at pixel (x, y), 0 to 1: the flicker,
// falling off quadratically to nothing lightReach cells from the glass.
func (s *Scene) lightAt(x, y float64) float64 {
	l := &s.light
	if !l.on {
		return 0
	}
	d := math.Hypot(x-l.x, y-l.y)
	if d >= l.r {
		return 0
	}
	f := 1 - d/l.r
	return l.k * f * f
}

// lit returns col and opacity a as the lamp's light leaves them at pixel
// (x, y), with k the share of the light the thing takes (1, or 0.5 for
// limbs and the bench): blended toward the glow and a little more opaque.
func (s *Scene) lit(col scene.RGB, a, x, y, k float64) (scene.RGB, float64) {
	return s.tint(col, a, s.lightAt(x, y)*k)
}

// tint returns col and opacity a under light l, 0 to 1.
func (s *Scene) tint(col scene.RGB, a, l float64) (scene.RGB, float64) {
	if l == 0 {
		return col, a
	}
	return mix(col, s.light.col, l*lightTint), math.Min(1, a*(1+l))
}

// paintLight draws the glow around the glass and the pool of light on the
// ground beneath it. It goes under everything the lamp lights, so it reads
// as light falling on them rather than a haze over them.
func (s *Scene) paintLight(p painter) {
	l := &s.light
	if !l.on {
		return
	}
	col := scale(l.col, l.k)
	p.c.Glow(l.x, l.y, airR*l.r, airR*l.r, col, airA*l.k)
	p.c.Glow(l.gx, l.gy, poolRX*l.cw, poolRY*l.ch, col, poolA*l.k)
	r := glassGlowR * l.cw
	p.c.Glow(l.x, l.y, r, r, col, glassGlowA*l.k)
}

// mix blends a toward b by k, 0 to 1.
func mix(a, b scene.RGB, k float64) scene.RGB {
	f := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*k + 0.5) }
	return scene.RGB{R: f(a.R, b.R), G: f(a.G, b.G), B: f(a.B, b.B)}
}
