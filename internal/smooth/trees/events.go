package trees

import (
	"math"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/scene"
	"github.com/v4run/tcal/internal/treesim"
)

var (
	// Diwali: clay lamps with flames.
	clayCol  = scene.RGB{R: 175, G: 100, B: 60}
	flameCol = scene.RGB{R: 255, G: 195, B: 90}
	tipCol   = scene.RGB{R: 255, G: 235, B: 160}
	// Onam: the pookalam's rings, outermost first.
	pookalam = []scene.RGB{
		{R: 90, G: 150, B: 70},   // leaves
		{R: 235, G: 200, B: 70},  // yellow
		{R: 235, G: 140, B: 50},  // orange
		{R: 210, G: 70, B: 60},   // red
		{R: 235, G: 230, B: 220}, // white
		{R: 160, G: 90, B: 170},  // purple
	}
	// Christmas: fairy lights and the star.
	fairyCols = []scene.RGB{
		{R: 230, G: 80, B: 70},
		{R: 110, G: 200, B: 110},
		{R: 240, G: 200, B: 90},
		{R: 110, G: 160, B: 235},
	}
	starCol = scene.RGB{R: 250, G: 220, B: 120}
	// Halloween: the pumpkin, its stem, the light inside, and the spiders
	// (the colour of the bat).
	pumpkinCol = scene.RGB{R: 215, G: 120, B: 40}
	stemCol    = scene.RGB{R: 95, G: 125, B: 60}
	lanternCol = scene.RGB{R: 255, G: 190, B: 80}
	spiderCol  = scene.RGB{R: 135, G: 120, B: 150}
	// Birthday: balloons, string and cake.
	balloonCols = []scene.RGB{{R: 225, G: 85, B: 85}, {R: 95, G: 150, B: 225}, {R: 235, G: 200, B: 80}}
	stringCol   = scene.RGB{R: 150, G: 150, B: 155}
	spongeCol   = scene.RGB{R: 225, G: 170, B: 190}
	icingCol    = scene.RGB{R: 240, G: 235, B: 230}
	candleCol   = scene.RGB{R: 120, G: 170, B: 230}
)

// Light strands are strandLen dots long with a bulb every bulbGap dots.
const (
	strandLen = 12
	bulbGap   = 3
)

var wireCol = scene.RGB{R: 95, G: 100, B: 95}

// bulb draws light i at (x, y) as two stacked dots, so its colour fills
// the cell, or nothing while it is off.
func (s *Scene) bulb(x, y float64, i int) {
	if k := s.sim.Twinkle(i); k > 0 {
		col := scale(fairyCols[i%len(fairyCols)], k)
		s.dot(x, y, col)
		s.dot(x, y+1, col)
	}
}

// drawLights hangs strands of twinkling lights from t's lowest twigs at
// Christmas and New Year, with a star on top at Christmas.
func (s *Scene) drawLights(t treesim.Tree, at func(x, y float64) (float64, float64)) {
	if !s.sim.Celebrating(events.Christmas) && !s.sim.Celebrating(events.NewYear) {
		return
	}
	for _, st := range s.sim.Strands(t) {
		for d := 0.0; d <= strandLen; d++ {
			x, y := at(st.Twig.X, st.Twig.Y-d)
			switch {
			case int(d)%bulbGap == bulbGap-1:
				s.bulb(x, y, t.Seed*100+st.Slice*10+int(d))
			case int(d)%2 == 0:
				s.dot(x, y, wireCol)
			}
		}
	}
	if !s.sim.Celebrating(events.Christmas) {
		return
	}
	// The star crowns the highest twig.
	top := s.sim.Star(t)
	x, y := at(top.X, top.Y+2)
	for _, d := range [][2]float64{{0, 0}, {-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
		s.dot(x+d[0], y+d[1], starCol)
	}
}

// drawTreeEvent decorates the i-th tree t for the event: lights at
// Christmas and New Year, dangling spiders at Halloween.
func (s *Scene) drawTreeEvent(i int, t treesim.Tree, at func(x, y float64) (float64, float64)) {
	s.drawLights(t, at)
	if s.sim.Celebrating(events.Halloween) {
		s.drawSpiders(i, t)
	}
}

var silkCol = scene.RGB{R: 120, G: 120, B: 130}

// drawSpiders draws the spiders hanging on silk from the i-th tree t.
func (s *Scene) drawSpiders(i int, t treesim.Tree) {
	for _, sp := range s.sim.Spiders(i, t) {
		ax, ay, swing, drop := sp.X, sp.Y, sp.Swing, sp.Drop
		sx, sy := ax+swing, ay+drop
		for d := 0.0; d < drop; d++ {
			u := d / drop
			s.dot(ax+swing*u, ay+d, silkCol)
		}
		// The body, and four legs a side that twitch as it climbs.
		for _, p := range [][2]float64{{0, 0}, {1, 0}, {0, 1}, {1, 1}, {0, 2}, {1, 2}} {
			s.dot(sx+p[0]-0.5, sy+p[1], spiderCol)
		}
		// Legs splay out from the body's sides, alternate ones reaching
		// further and lifting as it climbs.
		for _, side := range []float64{-1, 1} {
			for leg := range 4 {
				reach := 1.5 + float64(leg%2)
				ly := sy - 0.5 + float64(leg)*0.8
				if leg%2 == 1 {
					ly -= sp.Twitch
				}
				s.dot(sx+side*reach, ly, spiderCol)
			}
		}
	}
}

// drawPumpkin sets a jack-o'-lantern on the ground: a round, ribbed orange
// body with a stem, its face carved as gaps, and candlelight flickering on
// the ground around it.
func (s *Scene) drawPumpkin(ground float64) {
	x, k, ok := s.sim.Pumpkin()
	if !ok {
		return
	}
	solid := s.solid
	s.solid = true // the bat may land in its cells, not hide it
	defer func() { s.solid = solid }()
	// Light spilling on the ground either side.
	for dx := -10.0; dx <= 10; dx++ {
		s.dot(x+dx, ground+1, scale(lanternCol, k*(1-math.Abs(dx)/11)*0.8))
	}
	// A round body 11 dots wide and 9 tall, sitting on the ground.
	const rx, ry = 5.5, 4.5
	cy := ground - ry
	face := map[[2]int]bool{
		// triangle eyes
		{-3, -2}: true, {-2, -2}: true, {-2, -3}: true,
		{2, -2}: true, {3, -2}: true, {2, -3}: true,
		// a jagged grin
		{-3, 1}: true, {-2, 2}: true, {-1, 1}: true, {0, 2}: true, {1, 1}: true, {2, 2}: true, {3, 1}: true,
		{-2, 1}: true, {0, 1}: true, {2, 1}: true,
	}
	dark := scale(pumpkinCol, 0.7)
	for dy := -ry; dy <= ry; dy++ {
		for dx := -rx; dx <= rx; dx++ {
			if (dx*dx)/(rx*rx)+(dy*dy)/(ry*ry) > 1 {
				continue
			}
			if face[[2]int{int(math.Round(dx)), int(math.Round(dy))}] {
				continue
			}
			col := scale(pumpkinCol, 0.85+0.15*k)
			if int(math.Abs(math.Round(dx)))%3 == 2 {
				col = dark // the ribs
			}
			s.dot(x+dx, cy+dy, col)
		}
	}
	s.dot(x, cy-ry-1, stemCol)
	s.dot(x+1, cy-ry-2, stemCol)
}

// drawFestoon strings lights between the festoon's anchors, sagging
// between them.
func (s *Scene) drawFestoon(ground float64) {
	anchors := s.sim.Festoon()
	n := 0
	for i := 0; i+1 < len(anchors); i++ {
		a, b := anchors[i], anchors[i+1]
		span := b[0] - a[0]
		sag := min(span*0.1, ground-4-max(a[1], b[1]))
		for d := 0.0; d <= span; d++ {
			u := d / span
			x, yy := a[0]+d, a[1]+(b[1]-a[1])*u+sag*4*u*(1-u)
			switch {
			case int(d)%5 == 2:
				s.bulb(x, yy, 7000+n)
				n++
			case int(d)%2 == 0:
				s.dot(x, yy, wireCol)
			}
		}
	}
}

// drawFireworks paints the New Year bursts in their patches of sky.
func (s *Scene) drawFireworks() {
	for _, f := range s.sim.Sky() {
		f.FW.Draw(&s.canvas, float64(f.X0), float64(f.Y0))
	}
}

// drawEvent draws the event's things on and around the bench and ground.
func (s *Scene) drawEvent(ground float64) {
	switch {
	case s.sim.Celebrating(events.Diwali):
		s.drawDiyas()
	case s.sim.Celebrating(events.Onam):
		s.drawPookalam(ground)
	case s.sim.Celebrating(events.Birthday):
		s.drawBirthday()
	case s.sim.Celebrating(events.Halloween):
		s.drawPumpkin(ground)
	case s.sim.Celebrating(events.NewYear):
		s.drawFireworks()
		s.drawFestoon(ground)
	case s.sim.Celebrating(events.Christmas):
		s.drawFestoon(ground)
	}
}

// diya draws a clay lamp standing on dot row y, centred on x, with its
// flame, and the flame's tip if it shows.
func (s *Scene) diya(d treesim.Diya) {
	x, y := d.X, d.Y
	s.dot(x-1, y, clayCol)
	s.dot(x, y, clayCol)
	s.dot(x+1, y, clayCol)
	s.dot(x+2, y, clayCol)
	s.dot(x, y-1, clayCol)
	s.dot(x+1, y-1, clayCol)
	s.dot(x+0.5, y-2, flameCol)
	if d.Tip {
		s.dot(x+0.5, y-3, tipCol) // the flame's tip comes and goes
	}
}

// drawDiyas draws the Diwali lamps along the ground and on the bench seat.
func (s *Scene) drawDiyas() {
	solid := s.solid
	s.solid = true // the lamps sit with the bird, not under it
	defer func() { s.solid = solid }()
	for _, d := range s.sim.Diyas() {
		s.diya(d)
	}
}

// drawPookalam lays a flower carpet on the ground, seen from the side:
// bands of colour from the outer ring to the centre and back.
func (s *Scene) drawPookalam(ground float64) {
	const half = 18 // dots from the edge to the centre
	cx := s.sim.Pookalam()
	for dx := -half; dx <= half; dx++ {
		ring := min(len(pookalam)-1, (half-abs(dx))*len(pookalam)/(half+1))
		col := pookalam[ring]
		s.dot(cx+float64(dx), ground, col)
		// The middle rings are heaped a little higher.
		if ring >= 2 {
			s.dot(cx+float64(dx), ground-1, col)
		}
	}
}

// drawBirthday draws three balloons on strings and, on the bench, a cake
// with a candle.
func (s *Scene) drawBirthday() {
	b, ok := s.sim.Birthday()
	if !ok {
		return
	}
	ax, ay := b.KnotX, b.KnotY
	for i, col := range balloonCols {
		x, y := b.Balloons[i][0], b.Balloons[i][1]
		s.line(ax, ay, x, y+4, 1, stringCol)
		for dy := -3.0; dy <= 3; dy++ {
			w := 2.0
			if math.Abs(dy) == 3 {
				w = 1
			}
			for dx := -w; dx <= w; dx++ {
				s.dot(x+dx, y+dy, col)
			}
		}
	}
	if !b.Cake {
		return
	}
	cx, seat := b.CakeX, b.Seat
	for dx := -3.0; dx <= 3; dx++ {
		s.dot(cx+dx, seat, spongeCol)
		s.dot(cx+dx, seat-1, icingCol)
	}
	s.dot(cx, seat-2, candleCol)
	if b.Flame {
		s.dot(cx, seat-3, flameCol)
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
