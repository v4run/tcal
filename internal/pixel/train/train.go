// Package train is the pixel railway: the railway simulation
// (internal/sim/train) drawn into a pixels.Canvas. The freight train is real
// shapes at the sim's sizes and positions, mirrored for a train rolling
// left: a steam locomotive with a cab, a banded boiler, a steam dome and a
// flared chimney; boxcars with doors, round-ended tankers, coal hoppers,
// and flatcars carrying ribbed containers in the sim's paints; iron frames,
// spoked wheels that turn as the train rolls, and couplings between the
// cars. The track is a fine steel rail over sleepers on a faint ballast
// bed. Smoke puffs are soft discs that grow and fade as they rise, and a
// soft headlight beam lights the track ahead of the locomotive.
//
// The braille renderer of the same simulation is internal/smooth/train; it
// takes over, continuing the same train, when pixels cannot be shown.
package train

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/pixel/art"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	trainsim "github.com/v4run/tcal/internal/sim/train"
	smoothtrain "github.com/v4run/tcal/internal/smooth/train"
)

var (
	_ pixels.Scene      = (*Scene)(nil)
	_ pixels.Fallbacker = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
)

// Scene is the railway painted in pixels. It owns its simulation and steps
// it once per Step.
type Scene struct {
	sim *trainsim.Sim
	pts [][2]float64 // a scratch outline, reused per shape
}

// New returns a w×h scene that draws randomness from rng, exactly as smooth
// train's New would.
func New(w, h int, rng *rand.Rand) *Scene {
	return &Scene{sim: trainsim.New(w, h, rng)}
}

// Sim returns the simulation the scene paints.
func (s *Scene) Sim() *trainsim.Sim { return s.sim }

// Interval is the delay between Ticks.
func (s *Scene) Interval() time.Duration { return trainsim.Step }

// Tick advances one interval.
func (s *Scene) Tick() { s.Step(trainsim.Step) }

// Step advances the train and its smoke by dt, or counts down to the next.
func (s *Scene) Step(dt time.Duration) { s.sim.Step(dt) }

// Resize changes the screen size. A train in progress keeps rolling.
func (s *Scene) Resize(w, h int) { s.sim.Resize(w, h) }

// Painting reports that the scene always paints pixels.
func (s *Scene) Painting() bool { return true }

// Smooth returns a braille renderer that owns the simulation from here on,
// so the same train keeps rolling. This scene must not be stepped again.
func (s *Scene) Smooth() scene.Scene {
	sm := smoothtrain.NewFrom(s.sim)
	sm.Own()
	return sm
}

// Glyph returns 0: the scene paints instead.
func (s *Scene) Glyph(int, int, scene.Box) rune { return 0 }

// RGB returns zero: the scene paints instead.
func (s *Scene) RGB(int, int, scene.Box) scene.RGB { return scene.RGB{} }

// The palette. locoCol, ironCol, railCol, bigCol, the smoke colours, the
// car colours and boxCols are smooth train's (unexported there); the rest
// shade them.
var (
	locoCol  = scene.RGB{R: 185, G: 155, B: 85}
	ironCol  = scene.RGB{R: 105, G: 105, B: 110}
	railCol  = scene.RGB{R: 130, G: 125, B: 115}
	bigCol   = scene.RGB{R: 175, G: 80, B: 65}
	smokeNew = scene.RGB{R: 200, G: 200, B: 195}
	smokeOld = scene.RGB{R: 105, G: 105, B: 105}
	boxCol   = scene.RGB{R: 155, G: 85, B: 70}
	tankCol  = scene.RGB{R: 175, G: 175, B: 170}
	hopCol   = scene.RGB{R: 125, G: 110, B: 95}
	boxCols  = [trainsim.Paints]scene.RGB{
		{R: 170, G: 85, B: 70},
		{R: 190, G: 150, B: 80},
		{R: 90, G: 125, B: 160},
		{R: 105, G: 145, B: 100},
		{R: 110, G: 150, B: 150},
		{R: 145, G: 105, B: 135},
	}

	white      = scene.RGB{R: 255, G: 255, B: 255}
	sootCol    = scene.RGB{R: 40, G: 40, B: 44}    // chimney, cab roof, smokebox
	coalCol    = scene.RGB{R: 48, G: 45, B: 43}    // a hopper's load
	cabGlow    = scene.RGB{R: 235, G: 196, B: 120} // the cab window, firelit
	deckCol    = scene.RGB{R: 120, G: 95, B: 70}   // a flatcar's planks
	sleeperCol = scene.RGB{R: 92, G: 76, B: 62}
	ballastCol = scene.RGB{R: 112, G: 106, B: 98}
	beamCol    = scene.RGB{R: 255, G: 236, B: 182} // the headlight
)

// The strip, in dots (2 per column, 4 per row) from its top: smoke above
// BodyTop, car bodies to frameRow, the frame and wheels below it, the rail
// at railRow and the sleepers under it, as smooth's.
const (
	bodyTop  = trainsim.BodyTop
	frameRow = 12
	railRow  = 16
	tieEvery = 8    // dots between sleepers, smooth's
	wheelY   = 14.5 // a wheel's centre
	wheelR   = 1.55 // and its radius
	lampX    = 25.0 // the headlamp, on the locomotive's nose
	lampY    = 7.4
	beamLen  = 7.0 // columns the beam reaches ahead
)

// wheels are the dot columns of each wheel's left edge, by car kind (Box ..
// Loco), smooth's; a wheel is 4 dots wide.
var wheels = [...][]int{
	trainsim.Box:       {2, 10},
	trainsim.Tanker:    {2, 12},
	trainsim.Hopper:    {1, 11},
	trainsim.FlatSmall: {2, 10},
	trainsim.Big:       {3, 22},
	trainsim.Loco:      {2, 9, 16, 21},
}

// Paint draws the frame onto c. It only draws: the caller clears c first.
// Like smooth's Glyph, it hides the whole strip on a screen narrower than
// MinWidth or when the calendar box b reaches the strip.
func (s *Scene) Paint(c *pixels.Canvas, b scene.Box) {
	w, h := s.sim.Size()
	pw, ph := c.Size()
	if w < trainsim.MinWidth || b.Y1 >= h-trainsim.Height || pw == 0 || ph == 0 {
		return
	}
	cw, ch := c.Cell()
	top := float64(h-trainsim.Height) * ch

	s.paintTrack(c, w, top, cw, ch)
	t := s.sim.Train()
	var p pen
	if t != nil {
		p = pen{x0: s.sim.X() * cw, top: top, cw: cw, ch: ch, w: float64(t.W), dir: t.Dir}
		s.paintTrain(c, t, p)
	}
	s.paintSmoke(c, top, cw, ch)
	if t != nil {
		s.paintHeadlight(c, p, t)
	}
}

// pen maps a train's dots, right-facing, to pixels, mirrored for a train
// rolling left.
type pen struct {
	x0, top, cw, ch, w float64
	dir                int
}

func (p pen) at(x, y float64) [2]float64 {
	if p.dir < 0 {
		x = p.w - x
	}
	return [2]float64{p.x0 + x*p.cw/2, p.top + y*p.ch/4}
}

// poly fills the polygon through the dot points, offset by ox dots.
func (s *Scene) poly(c *pixels.Canvas, p pen, ox float64, col scene.RGB, a float64, xy ...[2]float64) {
	s.pts = s.pts[:0]
	for _, q := range xy {
		s.pts = append(s.pts, p.at(ox+q[0], q[1]))
	}
	c.Polygon(s.pts, col, a)
}

// rect fills the dot rectangle [x0, x1]×[y0, y1], offset by ox dots.
func (s *Scene) rect(c *pixels.Canvas, p pen, ox, x0, y0, x1, y1 float64, col scene.RGB, a float64) {
	s.poly(c, p, ox, col, a, [2]float64{x0, y0}, [2]float64{x1, y0}, [2]float64{x1, y1}, [2]float64{x0, y1})
}

// line draws a line between two dot points, offset by ox dots.
func line(c *pixels.Canvas, p pen, ox, x0, y0, x1, y1, r float64, col scene.RGB, a float64) {
	u, v := p.at(ox+x0, y0), p.at(ox+x1, y1)
	c.Line(u[0], u[1], v[0], v[1], r, col, a)
}

// paintTrack draws the ballast bed, the sleepers at smooth's ties and the
// rail across the screen.
func (s *Scene) paintTrack(c *pixels.Canvas, w int, top, cw, ch float64) {
	x1 := float64(w) * cw
	y := func(d float64) float64 { return top + d*ch/4 }
	s.pts = append(s.pts[:0], [2]float64{0, y(17.2)}, [2]float64{x1, y(17.2)}, [2]float64{x1, y(19.4)}, [2]float64{0, y(19.4)})
	c.Polygon(s.pts, ballastCol, 0.22)
	for dx := tieEvery - 2; dx < w*2; dx += tieEvery {
		x := float64(dx) * cw / 2
		s.pts = append(s.pts[:0], [2]float64{x - 0.15*cw, y(16.7)}, [2]float64{x + 1.15*cw, y(16.7)}, [2]float64{x + 1.25*cw, y(18.6)}, [2]float64{x - 0.25*cw, y(18.6)})
		c.Polygon(s.pts, sleeperCol, 0.95)
		c.Line(x-0.1*cw, y(16.85), x+1.1*cw, y(16.85), max(0.4, ch/48), art.Lerp(sleeperCol, white, 0.2), 0.8)
	}
	c.Line(0, y(railRow+0.95), x1, y(railRow+0.95), max(0.5, ch/36), art.Scale(railCol, 0.6), 1)
	c.Line(0, y(railRow+0.4), x1, y(railRow+0.4), max(0.6, ch/26), railCol, 1)
	c.Line(0, y(railRow+0.2), x1, y(railRow+0.2), max(0.4, ch/56), art.Lerp(railCol, white, 0.45), 0.9)
}

// paintTrain draws t's cars, their frames, couplings and wheels.
func (s *Scene) paintTrain(c *pixels.Canvas, t *trainsim.Train, p pen) {
	thin := max(0.5, 0.06*p.cw)
	for _, car := range t.Cars {
		ox, cw := float64(car.X), float64(car.Width())
		if car.Kind != trainsim.Loco {
			// The coupling to the next car: a drawbar with a knuckle each end.
			x := ox + cw
			s.rect(c, p, x-0.6, 0, 12.75, trainsim.Coupler+1.2, 13.35, art.Scale(ironCol, 0.7), 1)
			s.rect(c, p, x-0.4, 0, 12.4, 0.9, 13.7, art.Scale(ironCol, 0.55), 1)
			s.rect(c, p, x+trainsim.Coupler-0.5, 0, 12.4, 0.9, 13.7, art.Scale(ironCol, 0.55), 1)
		}
		switch car.Kind {
		case trainsim.Box:
			s.paintBox(c, p, ox, thin)
		case trainsim.Tanker:
			s.paintTanker(c, p, ox, thin)
		case trainsim.Hopper:
			s.paintHopper(c, p, ox, thin)
		case trainsim.FlatSmall:
			s.rect(c, p, ox, 0.3, 11.1, cw-0.3, 12.1, deckCol, 1)
			s.paintContainer(c, p, ox, 1.1, 8.0, 14.0, 11.15, boxCols[car.Paint], thin)
		case trainsim.Big:
			s.rect(c, p, ox, 0.2, 11.2, cw-0.2, 12.1, deckCol, 1)
			s.paintContainer(c, p, ox, 0.3, 4.1, cw-0.3, 11.25, bigCol, thin)
		case trainsim.Loco:
			s.paintLoco(c, p, ox, thin)
		}
		// The frame, with a lit top edge.
		s.rect(c, p, ox, 0.8, frameRow-0.1, cw-0.8, frameRow+1.0, ironCol, 1)
		line(c, p, ox, 0.9, frameRow, cw-0.9, frameRow, thin, art.Lerp(ironCol, white, 0.3), 0.8)
		for _, wx := range wheels[car.Kind] {
			paintWheel(c, p, ox+float64(wx)+2, thin)
		}
	}
}

// paintWheel draws a spoked wheel centred on dot column x, turned by how
// far the train has rolled.
func paintWheel(c *pixels.Canvas, p pen, x, thin float64) {
	o := p.at(x, wheelY)
	r := wheelR * min(p.cw/2, p.ch/4)
	c.Disc(o[0], o[1], r, art.Scale(ironCol, 0.55), 1)
	c.Disc(o[0], o[1], r*0.78, art.Scale(ironCol, 0.8), 1)
	turn := p.x0 / r // rolling without slipping
	for k := range 3 {
		a := turn + float64(k)*2*math.Pi/3
		dx, dy := math.Cos(a)*r*0.74, math.Sin(a)*r*0.74
		c.Line(o[0]-dx, o[1]-dy, o[0]+dx, o[1]+dy, thin, art.Scale(ironCol, 0.5), 0.9)
	}
	c.Disc(o[0], o[1], r*0.28, art.Lerp(ironCol, white, 0.35), 1)
}

// paintBox draws a boxcar: planked sides with ribs, a sliding door and an
// overhanging roof.
func (s *Scene) paintBox(c *pixels.Canvas, p pen, ox, thin float64) {
	s.rect(c, p, ox, 0, 4.4, 16, 12, boxCol, 1)
	s.rect(c, p, ox, 0, 10.9, 16, 12, art.Scale(boxCol, 0.75), 1)
	for x := 1.5; x < 15; x += 2 {
		if x > 4 && x < 12 {
			continue
		}
		line(c, p, ox, x, 4.9, x, 11.6, thin, art.Scale(boxCol, 0.8), 0.85)
	}
	s.rect(c, p, ox, 4.3, 5.7, 11.7, 11.4, art.Scale(boxCol, 0.88), 1)
	line(c, p, ox, 4.3, 5.7, 11.7, 5.7, thin*1.3, art.Scale(ironCol, 0.6), 1)
	for _, x := range []float64{4.3, 11.7} {
		line(c, p, ox, x, 5.7, x, 11.4, thin*1.3, art.Scale(boxCol, 0.6), 1)
	}
	line(c, p, ox, 8, 6.4, 8, 10.6, thin, art.Scale(boxCol, 0.65), 0.9)
	line(c, p, ox, 9.8, 8.2, 9.8, 9.6, thin*1.4, ironCol, 1)
	s.rect(c, p, ox, -0.25, 3.9, 16.25, 4.75, art.Lerp(boxCol, white, 0.28), 1)
}

// paintTanker draws a tanker: a round-ended barrel with a dome, lit along
// its top and shaded below, on two saddles.
func (s *Scene) paintTanker(c *pixels.Canvas, p pen, ox, thin float64) {
	for _, x := range []float64{2, 14} {
		s.rect(c, p, ox, x, 10, x+2, 12, art.Scale(ironCol, 0.75), 1)
	}
	s.rect(c, p, ox, 7, 4.0, 11, 5.6, tankCol, 1)
	s.rect(c, p, ox, 6.6, 3.8, 11.4, 4.3, art.Lerp(tankCol, white, 0.35), 1)
	const cy, ey, ex = 8.0, 3.0, 1.8 // the barrel's centre row and end radii
	s.pts = s.pts[:0]
	for i := 0; i <= 8; i++ { // the right end, top to bottom
		a := -math.Pi/2 + math.Pi*float64(i)/8
		s.pts = append(s.pts, p.at(ox+18-ex+ex*math.Cos(a), cy+ey*math.Sin(a)))
	}
	for i := 0; i <= 8; i++ { // the left end, bottom to top
		a := math.Pi/2 + math.Pi*float64(i)/8
		s.pts = append(s.pts, p.at(ox+ex+ex*math.Cos(a), cy+ey*math.Sin(a)))
	}
	c.Polygon(s.pts, tankCol, 1)
	s.rect(c, p, ox, 1.6, 5.6, 16.4, 6.5, art.Lerp(tankCol, white, 0.4), 0.85)
	s.rect(c, p, ox, 1.4, 9.4, 16.6, 10.6, art.Scale(tankCol, 0.7), 0.8)
	for _, x := range []float64{5.5, 12.5} {
		line(c, p, ox, x, 5.2, x, 10.8, thin, art.Scale(tankCol, 0.72), 0.85)
	}
}

// paintHopper draws a coal hopper: a heaped load in a body that tapers to
// its chutes.
func (s *Scene) paintHopper(c *pixels.Canvas, p pen, ox, thin float64) {
	o := p.at(ox+8, 4.4)
	c.Ellipse(o[0], o[1], 6.8*p.cw/2, 1.0*p.ch/4, 0, coalCol, 1)
	for _, x := range []float64{5, 9} {
		s.rect(c, p, ox, x, 10.8, x+2, 12, art.Scale(ironCol, 0.7), 1)
	}
	s.poly(c, p, ox, hopCol, 1, [2]float64{0, 4.2}, [2]float64{16, 4.2}, [2]float64{16, 7.2}, [2]float64{12.2, 11}, [2]float64{3.8, 11}, [2]float64{0, 7.2})
	s.poly(c, p, ox, art.Scale(hopCol, 0.78), 1, [2]float64{0, 7.2}, [2]float64{16, 7.2}, [2]float64{12.2, 11}, [2]float64{3.8, 11})
	s.rect(c, p, ox, -0.1, 4.0, 16.1, 4.9, art.Lerp(hopCol, white, 0.25), 1)
	for _, x := range []float64{2, 6, 10, 14} {
		line(c, p, ox, x, 5.0, x, 7.0, thin, art.Scale(hopCol, 0.7), 0.9)
	}
}

// paintContainer draws a container on a flatcar: its paint with a lit top,
// a shaded foot, corrugation ribs and door frames at its ends.
func (s *Scene) paintContainer(c *pixels.Canvas, p pen, ox, x0, y0, x1, y1 float64, col scene.RGB, thin float64) {
	s.rect(c, p, ox, x0, y0, x1, y1, col, 1)
	s.rect(c, p, ox, x0, y0, x1, y0+0.55, art.Lerp(col, white, 0.3), 1)
	s.rect(c, p, ox, x0, y1-0.6, x1, y1, art.Scale(col, 0.72), 1)
	rib := art.Scale(col, 0.75)
	for x := x0 + 1.5; x < x1-1; x += 2 {
		line(c, p, ox, x, y0+0.6, x, y1-0.6, thin, rib, 0.85)
	}
	frame := art.Scale(col, 0.6)
	for _, x := range []float64{x0 + 0.35, x1 - 0.35} {
		line(c, p, ox, x, y0+0.3, x, y1-0.1, thin*1.4, frame, 1)
	}
}

// paintLoco draws the locomotive: the cab at the rear with a firelit
// window, the boiler with its dome, bands and chimney, the smokebox at the
// nose with the headlamp, and a pilot under it.
func (s *Scene) paintLoco(c *pixels.Canvas, p pen, ox, thin float64) {
	// The chimney, flared at the top, and the steam dome, behind the boiler.
	s.poly(c, p, ox, sootCol, 1, [2]float64{17.7, 4.9}, [2]float64{19.9, 4.9}, [2]float64{19.6, 7.4}, [2]float64{18.0, 7.4})
	s.poly(c, p, ox, art.Scale(sootCol, 0.8), 1, [2]float64{17.0, 3.8}, [2]float64{20.6, 3.8}, [2]float64{20.0, 5.0}, [2]float64{17.6, 5.0})
	d := p.at(ox+13.5, 7.1)
	c.Ellipse(d[0], d[1], 1.4*p.cw/2, 1.1*p.ch/4, 0, art.Lerp(locoCol, white, 0.15), 1)

	// The boiler: rounded at the nose, lit along its top, shaded below.
	s.poly(c, p, ox, locoCol, 1, [2]float64{8.8, 7.0}, [2]float64{22.6, 7.0}, [2]float64{24.4, 7.9}, [2]float64{25.5, 9.6}, [2]float64{26, 12}, [2]float64{8.8, 12})
	s.poly(c, p, ox, art.Lerp(locoCol, white, 0.3), 1, [2]float64{8.8, 7.0}, [2]float64{22.6, 7.0}, [2]float64{23.6, 7.5}, [2]float64{8.8, 7.8})
	s.rect(c, p, ox, 8.8, 10.6, 25.8, 12, art.Scale(locoCol, 0.72), 1)
	for _, x := range []float64{12, 16.5, 21} {
		line(c, p, ox, x, 7.3, x, 11.6, thin*1.2, art.Scale(locoCol, 0.62), 0.9)
	}
	// The smokebox at the nose.
	s.poly(c, p, ox, sootCol, 0.92, [2]float64{23.4, 7.3}, [2]float64{24.4, 7.9}, [2]float64{25.5, 9.6}, [2]float64{26, 12}, [2]float64{23.4, 12})

	// The cab: walls, a firelit window and an overhanging roof.
	s.rect(c, p, ox, 0.3, 5.4, 9.0, 12, art.Scale(locoCol, 0.9), 1)
	s.rect(c, p, ox, 0.3, 10.8, 9.0, 12, art.Scale(locoCol, 0.7), 1)
	s.rect(c, p, ox, 2.2, 6.3, 6.6, 8.7, cabGlow, 0.92)
	line(c, p, ox, 4.4, 6.3, 4.4, 8.7, thin, art.Scale(locoCol, 0.6), 0.9)
	s.rect(c, p, ox, -0.4, 4.6, 9.6, 5.5, sootCol, 1)

	// The pilot under the nose.
	s.poly(c, p, ox, art.Scale(ironCol, 0.6), 1, [2]float64{24.6, 12.2}, [2]float64{25.6, 12.2}, [2]float64{26.0, 15.5}, [2]float64{24.8, 15.5})

	// The headlamp: a housing and its lens.
	s.rect(c, p, ox, lampX-1.2, lampY-0.8, lampX+0.2, lampY+0.8, sootCol, 1)
	l := p.at(ox+lampX, lampY)
	c.Disc(l[0], l[1], 0.6*min(p.cw/2, p.ch/4), beamCol, 1)
}

// paintHeadlight draws the headlamp's light: a bright bloom at the lamp, a
// soft beam that widens and fades ahead of the locomotive, and a pool of
// light on the rails.
func (s *Scene) paintHeadlight(c *pixels.Canvas, p pen, t *trainsim.Train) {
	loco := float64(t.Cars[len(t.Cars)-1].X)
	l := p.at(loco+lampX, lampY)
	dir := float64(t.Dir)
	// The cone: nested layers, each in slices that fade with distance, so
	// the beam is softest at its edges and its far end.
	half := func(d, k float64) float64 { return (0.08 + 0.11*d) * k * p.ch } // d in columns
	dip := func(d float64) float64 { return l[1] + 0.06*d*p.ch }             // aimed a little down
	const slices = 10
	for _, k := range []float64{1, 0.65, 0.35} {
		for i := range slices {
			d0, d1 := beamLen*float64(i)/slices, beamLen*float64(i+1)/slices
			x0, x1 := l[0]+dir*d0*p.cw, l[0]+dir*d1*p.cw
			s.pts = append(s.pts[:0],
				[2]float64{x0, dip(d0) - half(d0, k)}, [2]float64{x1, dip(d1) - half(d1, k)},
				[2]float64{x1, dip(d1) + half(d1, k)}, [2]float64{x0, dip(d0) + half(d0, k)})
			c.Polygon(s.pts, beamCol, 0.11*(1-(float64(i)+0.5)/slices))
		}
	}
	c.Glow(l[0], l[1], 1.2*p.cw, 0.5*p.ch, beamCol, 0.7)
	c.Glow(l[0]+dir*1.5*p.cw, dip(1.5), 2.2*p.cw, 0.45*p.ch, beamCol, 0.18)
	rail := p.at(loco+26, railRow+0.3)
	c.Glow(rail[0]+dir*0.45*beamLen*p.cw, rail[1], 0.5*beamLen*p.cw, 0.35*p.ch, beamCol, 0.45)
}

// paintSmoke draws the puffs as soft discs that grow, grey and fade over
// their life: a billow of overlapping lobes around a denser core.
func (s *Scene) paintSmoke(c *pixels.Canvas, top, cw, ch float64) {
	for _, pf := range s.sim.Puffs() {
		f := min(max(pf.Age/trainsim.PuffLife, 0), 1)
		col := art.Lerp(smokeNew, smokeOld, f)
		x, y := (pf.X+0.25)*cw, top+(pf.Y+0.125)*ch
		r := (0.2 + 0.4*f) * ch
		a := 0.7 * math.Pow(1-f, 1.1)
		c.Disc(x, y, r*1.25, col, a*0.3)
		c.Disc(x-0.45*r, y+0.15*r, r*0.7, col, a*0.45)
		c.Disc(x+0.45*r, y+0.1*r, r*0.65, col, a*0.45)
		c.Disc(x, y-0.25*r, r*0.6, art.Lerp(col, white, 0.2), a*0.55)
	}
}
