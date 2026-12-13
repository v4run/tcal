package treesim

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/scene"
	"github.com/v4run/tcal/internal/smooth/eventart"
)

// Celebrates reports whether the trees have a way to mark the event.
func Celebrates(k events.Kind) bool {
	switch k {
	case events.Diwali, events.Onam, events.Christmas, events.Birthday, events.NewYear, events.Halloween:
		return true
	}
	return false
}

// EnableEvents turns on holiday events, including the birthday if non-nil.
func (s *Sim) EnableEvents(birthday *events.MonthDay) {
	s.events, s.birthday = true, birthday
}

// Event returns the active holiday event the trees are celebrating, if any.
func (s *Sim) Event() (events.Kind, bool) { return s.event, s.hasEvent }

// Celebrating reports whether k is the event being celebrated.
func (s *Sim) Celebrating(k events.Kind) bool { return s.hasEvent && s.event == k }

// petals fall and lie on the ground at Onam.
var petals = []scene.RGB{{R: 235, G: 200, B: 70}, {R: 235, G: 140, B: 50}, {R: 235, G: 230, B: 220}}

// look is the season's look with the event's changes: at Onam, petals fall
// and lie on the ground instead of leaves.
func (s *Sim) look() look {
	lk := looks[s.season]
	if s.Celebrating(events.Onam) {
		lk.fall, lk.carpetCol = petals, petals
		lk.carpet = max(lk.carpet, 0.6)
		lk.rate = max(lk.rate, 0.4)
	}
	return lk
}

// Twinkle is how bright light i is now, 0 or 0.5 to 1: each light swells
// and fades on its own slow beat, and a few are off at any moment.
func (s *Sim) Twinkle(i int) float64 {
	k := 0.75 + 0.25*math.Sin(s.t*(1.3+Hash(i, 1, 5))+Hash(i, 2, 5)*6.3)
	if Hash(i, int(s.t*1.5), 6) < 0.12 {
		return 0
	}
	return k
}

// strandCount light strands hang from the crown's lowest twigs.
const strandCount = 7

// Strand is where a strand of lights hangs: from Twig, the lowest twig in
// the Slice-th of the slices across the crown.
type Strand struct {
	Slice int
	Twig  Tip
}

// Strands are where t's strands of Christmas and New Year lights hang, left
// to right; slices of the crown without a twig have none.
func (s *Sim) Strands(t Tree) []Strand {
	minX, maxX := 0.0, 0.0
	for _, tp := range t.Tips {
		minX, maxX = min(minX, tp.X), max(maxX, tp.X)
	}
	var out []Strand
	for k := range strandCount {
		lo, hi := minX+(maxX-minX)*float64(k)/strandCount, minX+(maxX-minX)*float64(k+1)/strandCount
		var best *Tip
		for i := range t.Tips {
			tp := &t.Tips[i]
			if tp.X >= lo && tp.X <= hi && (best == nil || tp.Y < best.Y) {
				best = tp
			}
		}
		if best == nil {
			continue
		}
		out = append(out, Strand{Slice: k, Twig: *best})
	}
	return out
}

// Star is t's highest twig, which the Christmas star crowns.
func (s *Sim) Star(t Tree) Tip {
	top := t.Tips[0]
	for _, tp := range t.Tips {
		if tp.Y > top.Y {
			top = tp
		}
	}
	return top
}

// Spiders: how many hang from each tree (left, right), how far below
// their twig they hang on average and how far they climb and drop.
var spidersPerTree = []int{2, 1}

const (
	spiderDrop  = 14.0 // dots below the twig, on average
	spiderReach = 8.0  // dots up and down from there
)

// Spider is a Halloween spider hanging on silk from (X, Y), in screen
// dots, its body Drop dots below that and Swing dots to the side. Twitch
// is 1 while its legs lift as it climbs, else 0.
type Spider struct {
	X, Y, Swing, Drop, Twitch float64
}

// Spiders are the spiders hanging from t's lowest twigs, t being the i-th
// tree; each slowly lets itself down and climbs back on its own beat,
// swinging a little with the wind.
func (s *Sim) Spiders(i int, t Tree) []Spider {
	if i >= len(spidersPerTree) {
		return nil
	}
	at := s.Placer(t)
	n := spidersPerTree[i]
	minX, maxX := 0.0, 0.0
	for _, tp := range t.Tips {
		minX, maxX = min(minX, tp.X), max(maxX, tp.X)
	}
	wind := s.wind() / gustPush
	var out []Spider
	for k := range n {
		// The lowest twig in the k-th slice across the crown.
		lo := minX + (maxX-minX)*float64(k)/float64(n)
		hi := minX + (maxX-minX)*float64(k+1)/float64(n)
		var twig *Tip
		for j := range t.Tips {
			tp := &t.Tips[j]
			if tp.X >= lo && tp.X <= hi && (twig == nil || tp.Y < twig.Y) {
				twig = tp
			}
		}
		if twig == nil {
			continue
		}
		seed := t.Seed + k*7
		period := 8 + 4*Hash(seed, 1, 9)
		phase := Hash(seed, 2, 9) * 2 * math.Pi
		drop := spiderDrop + spiderReach*math.Sin(2*math.Pi*s.t/period+phase)
		ax, ay := at(twig.X, twig.Y-twig.R*0.5)
		swing := 1.5*math.Sin(s.t*0.9+phase) + 3*wind
		twitch := 0.0
		if math.Cos(2*math.Pi*s.t/period+phase) > 0 && math.Sin(s.t*12) > 0 {
			twitch = 1
		}
		out = append(out, Spider{X: ax, Y: ay, Swing: swing, Drop: drop, Twitch: twitch})
	}
	return out
}

// Pumpkin is where the Halloween jack-o'-lantern sits on the ground: left
// of the bench, or beside the first tree without one. light is the candle
// inside, 0.5 to 1. ok is false when there is nowhere for it.
func (s *Sim) Pumpkin() (x, light float64, ok bool) {
	if pk := s.Park(); pk.Bench {
		x = pk.BenchX - 12
	} else if len(s.trees) > 0 {
		x = s.trees[0].BaseX + 12
	} else {
		return 0, 0, false
	}
	return x, 0.75 + 0.25*math.Sin(s.t*7)*math.Sin(s.t*3.1+1), true
}

// Diya is a Diwali clay lamp standing on dot row Y, centred on X; Tip is
// whether its flame's tip shows now.
type Diya struct {
	X, Y float64
	Tip  bool
}

// Diyas are the Diwali lamps: a line along the ground, then three on the
// bench seat if there is a bench.
func (s *Sim) Diyas() []Diya {
	ground := float64(s.h*4 - 2)
	var out []Diya
	add := func(x, y float64, i int) {
		tip := math.Sin(s.t*9+float64(i)*1.7)+0.3*math.Sin(s.t*23+float64(i)) > -0.2
		out = append(out, Diya{X: x, Y: y, Tip: tip})
	}
	const gap = 16 // dots between lamps
	for i, x := 0, 6.0; x < float64(s.w*2)-4; i, x = i+1, x+gap {
		add(x, ground, i)
	}
	if pk := s.Park(); pk.Bench {
		for i := range 3 {
			add(pk.BenchX+5+float64(i)*8, pk.BenchY+5, 100+i)
		}
	}
	return out
}

// Pookalam is the centre column of Onam's flower carpet: beside the bench,
// or below the calendar without one.
func (s *Sim) Pookalam() float64 {
	const half = 18 // dots from the carpet's edge to its centre
	cx := float64(s.w)
	if s.boxSet && s.box.Y0 != -1 {
		cx = float64(s.box.X0 + s.box.X1)
	}
	if pk := s.Park(); pk.Bench {
		cx = pk.BenchX - half - 6
	}
	return cx
}

// balloons is how many birthday balloons there are.
const balloons = 3

// Birthday is the birthday's balloons, tied to the bench (or the first
// tree's trunk without one), and the cake on the bench seat.
type Birthday struct {
	KnotX, KnotY float64      // where the strings are tied
	Balloons     [][2]float64 // each balloon's centre, swaying
	Cake         bool         // whether there is a cake: only on a bench
	CakeX, Seat  float64      // the cake's centre column and the seat's row
	Flame        bool         // whether its candle's flame shows now
}

// Birthday is where the birthday things are, or false when there is
// nowhere for them.
func (s *Sim) Birthday() (Birthday, bool) {
	ground := float64(s.h*4 - 2)
	pk := s.Park()
	ax, ay := pk.BenchX+1, pk.BenchY // where the strings are tied
	room := s.freeBelow() - BenchH
	if !pk.Bench || room < 14 {
		if len(s.trees) == 0 {
			return Birthday{}, false
		}
		ax, ay, room = s.trees[0].BaseX+2, ground-8, 30
	}
	b := Birthday{KnotX: ax, KnotY: ay}
	lift := min(room-4, 20.0) // how far above the knot the balloons float
	for i := range balloons {
		sw := 1.5 * math.Sin(s.t*0.8+float64(i)*2.1)
		b.Balloons = append(b.Balloons, [2]float64{ax + float64(i-1)*5 + sw, ay - lift + float64(i%2)*3})
	}
	if !pk.Bench {
		return b, true
	}
	// The cake sits on the seat, just right of the middle.
	b.Cake = true
	b.CakeX, b.Seat = pk.BenchX+BenchW/2+2, pk.BenchY+5
	b.Flame = math.Sin(s.t*8) > -0.4
	return b, true
}

// Festoon is where a string of lights hangs across the park below the
// calendar at Christmas and New Year: from the left tree's trunk to the
// lamp post, if there is one, to the right tree's, sagging between these
// anchors. It is nil when there are not two trees or too little room under
// the calendar.
func (s *Sim) Festoon() [][2]float64 {
	if len(s.trees) < 2 {
		return nil
	}
	ground := float64(s.h*4 - 2)
	top := 0.0 // highest dot row it may use
	if s.boxSet && s.box.Y0 != -1 {
		top = float64((s.box.Y1+1)*4) + 3
	}
	y := max(top, ground-26)
	if ground-y < 10 {
		return nil // too little room under the calendar
	}
	anchors := [][2]float64{{s.trees[0].BaseX + 2, y}}
	if pk := s.Park(); pk.Lamp && pk.LampTop >= y {
		anchors = append(anchors, [2]float64{pk.LampX, pk.LampTop + 1})
	}
	return append(anchors, [2]float64{s.trees[1].BaseX - 2, y})
}

// SkyFire is a patch of sky where New Year fireworks go off: its top-left
// cell and the bursts in it.
type SkyFire struct {
	X0, Y0 int
	FW     *eventart.Fireworks
}

// Sky is the New Year fireworks, while they go off. The slice is the
// simulation's own, and it steps the fireworks: renderers only draw them.
func (s *Sim) Sky() []SkyFire { return s.sky }

// placeFireworks finds sky for New Year fireworks: a band across the top
// when the calendar leaves room above it, else the space above each tree.
func (s *Sim) placeFireworks() {
	s.sky = nil
	if !s.Celebrating(events.NewYear) || s.w == 0 {
		return
	}
	add := func(x0, y0, w, h int) {
		if w < 8 || h < 3 {
			return
		}
		fw := eventart.NewFireworks(rand.New(rand.NewPCG(s.seeds[0]+uint64(x0), s.seeds[1]+uint64(y0))), min(2, float64(h)/2-0.5))
		fw.Resize(w, h)
		s.sky = append(s.sky, SkyFire{x0, y0, fw})
	}
	if !s.boxSet || s.box.Y0 == -1 {
		add(1, 0, s.w-2, min(6, s.h/4))
		return
	}
	if above := s.box.Y0; above >= 4 {
		add(1, 0, s.w-2, min(6, above-1))
		return
	}
	for _, t := range s.trees {
		top := int((float64(s.h*4-2)-t.Height)/4) - 1
		half := int(math.Min(float64(maxTreeCols), t.Height/2)) / 2
		x0 := int(t.BaseX/2) - half
		add(max(x0, 0), 0, half*2, min(6, top))
	}
}

// stepFireworks ages and launches the New Year bursts.
func (s *Sim) stepFireworks(dt time.Duration) {
	for _, f := range s.sky {
		f.FW.Step(dt, s.fwRate)
	}
}
