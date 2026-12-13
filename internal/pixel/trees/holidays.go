package trees

import (
	"math"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/pixel/art"
	"github.com/v4run/tcal/internal/pixel/fx"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	"github.com/v4run/tcal/internal/treesim"
)

// Holiday colours the shared art has none of, copied from
// internal/smooth/trees's events.go so both styles celebrate alike.
var (
	silkCol     = scene.RGB{R: 120, G: 120, B: 130}
	spiderCol   = scene.RGB{R: 135, G: 120, B: 150}
	lanternCol  = scene.RGB{R: 255, G: 190, B: 80}
	balloonCols = []scene.RGB{{R: 225, G: 85, B: 85}, {R: 95, G: 150, B: 225}, {R: 235, G: 200, B: 80}}
	stringCol   = scene.RGB{R: 150, G: 150, B: 155}
	candleCol   = scene.RGB{R: 120, G: 170, B: 230}
	sheenCol    = scene.RGB{R: 255, G: 255, B: 255}
)

// Sizes, in dots, of the things smooth trees draws, so the pixel shapes
// cover the same cells.
const (
	pookalamHalf = 18.5 // half the flower carpet's width
	pookalamRY   = 2.2  // half its depth as it lies on the ground
	pumpkinRX    = 5.8
	pumpkinRY    = 5.0
	pumpkinLitRX = 11 // how far its light spills along the ground
	pumpkinLitA  = 0.45
	balloonRX    = 3.0
	balloonRY    = 3.6
)

// flame is the shape of the i-th flame at sim time t: tall while smooth
// shows the flame's tip, short while it doesn't, leaning on its own slow
// beat.
func flame(tall bool, t float64, i int) art.FlameShape {
	lean := math.Sin(t*2.7 + float64(i)*1.9)
	if tall {
		return art.FlameShape{Lean: 0.28 * lean, H: 0.82}
	}
	return art.FlameShape{Lean: 0.2 * lean, H: 0.62}
}

// paintSky draws the New Year fireworks in their patches of sky.
func (s *Scene) paintSky(c *pixels.Canvas) {
	for _, f := range s.sim.Sky() {
		fx.Fireworks(c, f.FW.Bursts(), float64(f.X0), float64(f.Y0))
	}
}

// paintEvent draws the holiday's things on and around the bench and the
// ground, as smooth's drawEvent does.
func (s *Scene) paintEvent(p painter) {
	switch {
	case s.sim.Celebrating(events.Diwali):
		s.paintDiyas(p)
	case s.sim.Celebrating(events.Onam):
		s.paintPookalam(p)
	case s.sim.Celebrating(events.Birthday):
		s.paintBirthday(p)
	case s.sim.Celebrating(events.Halloween):
		s.paintPumpkin(p)
	}
}

// paintDiyas draws the Diwali lamps along the ground and on the bench
// seat: clay bowls over smooth's four dots by two, their flames standing
// a dot or two above, tall while smooth shows the flame's tip.
func (s *Scene) paintDiyas(p painter) {
	t := s.sim.Time()
	// The bowl's three cells span four dots; it fills 0.8 of its cell's
	// height, here two dots.
	cw, ch := 4*p.kx/3, 2/0.8*p.ky
	for i, d := range s.sim.Diyas() {
		x0, y0 := (math.Floor(d.X)-1)*p.kx, (d.Y-1)*p.ky-0.1*ch
		s.pen.Diya(p.c, x0, y0, cw, ch)
		k := 0.5 + 0.5*math.Sin(9*t+float64(i)*1.7)
		s.pen.DiyaFlame(p.c, x0+1.5*cw, y0+0.1*ch, cw, ch, 0, flame(d.Tip, t, i), k)
	}
}

// paintPookalam lays Onam's flower carpet on the ground where smooth's
// lies, its rings seen at a low angle.
func (s *Scene) paintPookalam(p painter) {
	cx := (math.Floor(s.sim.Pookalam()) + 0.5) * p.kx
	cy := s.sim.Ground() * p.ky
	rad := pookalamHalf * p.kx
	s.pen.Pookalam(p.c, cx, cy, rad, pookalamRY*p.ky/rad, art.PookalamRings, s.sim.Time())
}

// paintPumpkin sets the jack-o'-lantern on the ground, its candlelight
// spilling on the ground either side.
func (s *Scene) paintPumpkin(p painter) {
	x, k, ok := s.sim.Pumpkin()
	if !ok {
		return
	}
	g := s.sim.Ground()
	cx := (x + 0.5) * p.kx
	f := (k - 0.5) * 2 // the sim's 0.5..1 as 0..1
	col := art.Lerp(art.FaceDim, art.FaceBright, f)
	p.c.Glow(cx, (g+1.3)*p.ky, pumpkinLitRX*p.kx, 1.5*p.ky, lanternCol, pumpkinLitA*k)
	s.pen.Pumpkin(p.c, cx, (g-4)*p.ky, pumpkinRX*p.kx, pumpkinRY*p.ky, col, f)
}

// paintSpiders draws the spiders hanging on silk from the i-th tree t:
// a thread from the twig, a round body under a smaller head, and four
// bent legs a side, alternate ones lifting as it climbs.
func (s *Scene) paintSpiders(p painter, i int, t treesim.Tree) {
	u := p.u
	for _, sp := range s.sim.Spiders(i, t) {
		sx, sy := sp.X+sp.Swing, sp.Y+sp.Drop
		ax, ay := p.at(sp.X, sp.Y)
		bx, by := p.at(sx, sy)
		silk, sa := s.lit(silkCol, 0.6, bx, by, 1)
		p.c.Line(ax, ay, bx, by, 0.12*u, silk, sa)
		bx += 0.5 * p.kx
		col, a := s.lit(spiderCol, 0.95, bx, by, 1)
		for _, side := range []float64{-1, 1} {
			for leg := range 4 {
				reach := 1.5 + float64(leg%2)
				ly := sy - 0.5 + float64(leg)*0.8
				if leg%2 == 1 {
					ly -= sp.Twitch
				}
				// From the body out and up to a knee, then down to the
				// foot in the dot where smooth puts the leg.
				fx, fy := p.at(sx+side*reach, ly)
				hx, hy := bx, by+(1+0.3*float64(leg))*p.ky
				kx, ky := (hx+fx)/2, math.Min(hy, fy)-0.8*p.ky
				p.c.Line(hx, hy, kx, ky, 0.2*u, col, a)
				p.c.Line(kx, ky, fx, fy, 0.18*u, col, a)
			}
		}
		p.c.Ellipse(bx, by+1.9*p.ky, 1.0*u, 1.2*u, 0, col, a)
		p.c.Disc(bx, by+0.6*p.ky, 0.65*u, scale(col, 0.85), a)
	}
}

// paintBirthday draws three balloons on strings and, on the bench, a cake
// with a candle.
func (s *Scene) paintBirthday(p painter) {
	b, ok := s.sim.Birthday()
	if !ok {
		return
	}
	kx, ky, u := p.kx, p.ky, p.u
	knx, kny := p.at(b.KnotX, b.KnotY)
	for i, col := range balloonCols {
		x, y := b.Balloons[i][0], b.Balloons[i][1]
		// The string runs to the balloon's tie, as smooth's does.
		tx, ty := p.at(x, y+4)
		p.c.Line(knx, kny, tx, ty, 0.14*u, stringCol, 0.8)
		bx, by := (x+0.5)*kx, (y+0.5)*ky
		col, a := s.lit(col, 0.92, bx, by, 1)
		p.c.Polygon([][2]float64{{bx - 0.5*u, by + 4*ky}, {bx + 0.5*u, by + 4*ky}, {bx, by + 3.2*ky}}, scale(col, 0.8), a)
		p.c.Ellipse(bx, by, balloonRX*kx, balloonRY*ky, 0, scale(col, 0.78), a)
		p.c.Ellipse(bx-0.25*kx, by-0.3*ky, (balloonRX-0.45)*kx, (balloonRY-0.6)*ky, 0, col, a)
		p.c.Ellipse(bx-1.0*kx, by-1.5*ky, 0.45*kx, 0.95*ky, 0.35, mix(col, sheenCol, 0.6), 0.6)
	}
	if !b.Cake {
		return
	}
	s.paintCake(p, b)
}

// paintCake draws the birthday cake on the bench seat, over smooth's seven
// dots by two, with a candle a dot tall and its flame above.
func (s *Scene) paintCake(p painter, b treesim.Birthday) {
	kx, ky := p.kx, p.ky
	cx := math.Floor(b.CakeX)
	left, top := (cx-3)*kx, (b.Seat-1)*ky
	// The seasons cake's bottom tier spans cake-local columns 0.25..12.75
	// and rows 4..6.72; here it fills seven dots by two.
	sx, sy := 7*kx/12.5, 2*ky/2.72
	at := func(u, v float64) [2]float64 { return [2]float64{left + (u-0.25)*sx, top + (v-4)*sy} }
	c := p.c
	c.Ellipse(left+3.5*kx, top+2*ky, 4*kx, 0.35*ky, 0, scale(art.FrostingCol, 0.7), 0.85) // the plate
	s.pen.CakeTier(c, at, 0.25, 12.75, 4, 6.72, 5.4, 4)
	// The candle stands from the icing up one dot, its flame above it.
	mx := (cx + 0.5) * kx
	cat := func(u, v float64) [2]float64 { return [2]float64{mx + (u-6.5)*1.6*kx, top + (v-2.02)*ky/0.94} }
	s.pen.Candle(c, cat, 6.5, candleCol)
	t := s.sim.Time()
	f := cat(6.5, 1.06)
	s.pen.CandleFlame(c, f[0], f[1], 1.6*kx, 1.9*ky, 0, flame(b.Flame, t, 0), 0.5+0.5*math.Sin(9*t))
}

// batBody is the pixel centre of the bat's body: where smooth's batDots
// put its middle dot in flight, a dot and a half below its feet hanging.
func (s *Scene) batBody(p painter, b treesim.Bird) (float64, float64) {
	if b.Flying {
		return p.at(b.X+0.5, b.Y-0.5+1.5*math.Sin(b.Flap*9))
	}
	return p.at(b.X+0.5, b.Y+1.3)
}

// paintBat draws the bird as a bat, following smooth's batDots poses: in
// flight, wings beating fast as it flutters up and down; perched, hanging
// upside down from its feet, wings folded.
func (s *Scene) paintBat(p painter, b treesim.Bird) {
	x, y := s.batBody(p, b)
	col, _ := s.tint(s.sim.BirdColor(), 1, s.lightAt(x, y))
	if b.Flying {
		// Smooth's wings flip between up and down; these sweep, lingering
		// at each end.
		lift := math.Tanh(3*math.Sin(b.Flap*22)) / math.Tanh(3)
		beat := 2 * math.Acos(lift) / math.Pi
		art.Bat(p.c, x, y, 2.4*p.kx, 3.6*p.ky, beat, col)
		return
	}
	u := p.u
	fx, fy := p.at(b.X+0.5, b.Y)
	wing, body := scale(col, 0.85), scale(col, 0.65)
	p.c.Line(fx-0.3*u, fy, fx-0.3*u, fy+0.6*u, 0.16*u, body, 0.9) // feet
	p.c.Line(fx+0.3*u, fy, fx+0.3*u, fy+0.6*u, 0.16*u, body, 0.9)
	// Folded wings wrapped round it, narrow at the feet, scalloped below.
	p.c.Polygon([][2]float64{
		{x - 0.5*u, fy + 0.4*u}, {x + 0.5*u, fy + 0.4*u},
		{x + 1.6*u, y - 0.1*u}, {x + 1.3*u, y + 0.9*u}, {x + 0.6*u, y + 0.6*u},
		{x, y + 1.2*u}, {x - 0.6*u, y + 0.6*u}, {x - 1.3*u, y + 0.9*u}, {x - 1.6*u, y - 0.1*u},
	}, wing, 0.92)
	p.c.Ellipse(x, y, 0.7*u, 1.0*u, 0, body, 1)
	// The head hangs lowest, its ears pointing down.
	hy := y + 1.3*u
	p.c.Disc(x, hy, 0.6*u, body, 1)
	for _, side := range []float64{-1, 1} {
		p.c.Polygon([][2]float64{{x + side*0.1*u, hy + 0.3*u}, {x + side*0.55*u, hy + 0.3*u}, {x + side*0.45*u, hy + 1.0*u}}, body, 0.9)
	}
}
