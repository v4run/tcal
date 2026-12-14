// Package harbor is the smooth harbour scene: container ships drawn in
// braille dots glide across a shimmering water line along the bottom of the
// screen, now and then.
package harbor

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/dots"
	"github.com/v4run/tcal/internal/scene"
	harborsim "github.com/v4run/tcal/internal/sim/harbor"
)

// Height is the number of rows the strip occupies at the bottom of the
// screen, the same as classic: the water line plus the tallest ship.
const Height = harborsim.Height

// MinWidth is the narrowest screen the scene will draw on.
const MinWidth = harborsim.MinWidth

const (
	step      = harborsim.Step
	classicTk = 50 * time.Millisecond
)

// waterSpeed is the drift of the water pattern in columns per second
// (classic: one column every 15 ticks).
var waterSpeed = 1 / (15 * classicTk.Seconds())

// Dot rows of the strip (Height*4 = 24): the bridge stands on rows 0-11,
// cargo on rows 4-11, the hull fills rows 12-19 and the water rows 20-23.
// The ship's size and cargo layout come from the sim.
const (
	deckRow   = harborsim.DeckRow
	hullBot   = 19
	bridgeX   = 4  // dot column of the bridge's left wall
	bridgeW   = 6  // dot width of the bridge
	waterLine = 21 // dot row of the ripple's crest
)

var (
	hullCol  = scene.RGB{R: 150, G: 110, B: 80}
	sailCol  = scene.RGB{R: 220, G: 220, B: 215}
	waterCol = scene.RGB{R: 80, G: 120, B: 170}
	bigCol   = scene.RGB{R: 175, G: 80, B: 65} // the container scene's container
	// boxCols are muted container paints, indexed by a Container's Col.
	boxCols = [harborsim.Paints]scene.RGB{
		{R: 170, G: 85, B: 70},
		{R: 190, G: 150, B: 80},
		{R: 90, G: 125, B: 160},
		{R: 105, G: 145, B: 100},
		{R: 110, G: 150, B: 150},
		{R: 145, G: 105, B: 135},
	}
)

var (
	_ scene.Scene       = (*Scene)(nil)
	_ scene.Stepper     = (*Scene)(nil)
	_ scene.TrueColored = (*Scene)(nil)
)

// pix is one dot of a sprite, offset from its top-left corner.
type pix struct {
	dx, dy int
	col    scene.RGB
}

// Scene is the harbour.
type Scene struct {
	sim    *harborsim.Sim
	own    bool                      // whether the scene steps and resizes its sim
	art    map[*harborsim.Ship][]pix // each ship's art, built once
	canvas dots.Canvas               // the strip, Height rows
}

// New returns a w×h scene that draws randomness from rng.
func New(w, h int, rng *rand.Rand) *Scene {
	s := &Scene{sim: harborsim.New(w, h, rng), own: true, art: map[*harborsim.Ship][]pix{}}
	s.Render()
	return s
}

// NewFrom returns a scene that draws sim. It does not step or resize sim:
// whoever owns sim does, and calls Render after.
func NewFrom(sim *harborsim.Sim) *Scene {
	s := &Scene{sim: sim, art: map[*harborsim.Ship][]pix{}}
	s.Render()
	return s
}

// Sim is the simulation the scene draws.
func (s *Scene) Sim() *harborsim.Sim { return s.sim }

// Own makes a scene from NewFrom the owner of its sim: from then on its
// Step and Resize drive the sim too, as a scene from New does. Whoever
// owned the sim before must stop driving it.
func (s *Scene) Own() {
	s.own = true
	s.Render()
}

// Interval is the delay between Ticks.
func (s *Scene) Interval() time.Duration { return step }

// Tick advances one interval.
func (s *Scene) Tick() { s.Step(step) }

// Resize changes the screen size, dropping ships now off screen. A scene
// from NewFrom leaves resizing to the sim's owner and only redraws.
func (s *Scene) Resize(w, h int) {
	if s.own {
		s.sim.Resize(w, h)
	}
	s.Render()
}

// Step advances the ships and the water by dt. A scene from NewFrom leaves
// stepping to the sim's owner and only redraws.
func (s *Scene) Step(dt time.Duration) {
	if s.own {
		s.sim.Step(dt)
	}
	s.Render()
}

// Glyph returns the rune at screen (x, y), or 0 for empty. The scene hides
// whole when its strip would touch the calendar box b.
func (s *Scene) Glyph(x, y int, b scene.Box) rune {
	w, h := s.sim.Size()
	if w < MinWidth || b.Y1 >= h-Height {
		return 0
	}
	return s.canvas.Glyph(x, y-(h-Height))
}

// RGB returns the colour of the glyph at (x, y).
func (s *Scene) RGB(x, y int, _ scene.Box) scene.RGB {
	_, h := s.sim.Size()
	return s.canvas.RGB(x, y-(h-Height))
}

// shipArt returns sh's art, building it the first time it is drawn.
func (s *Scene) shipArt(sh *harborsim.Ship) []pix {
	art, ok := s.art[sh]
	if !ok {
		art = buildArt(sh)
		s.art[sh] = art
	}
	return art
}

// buildArt draws a ship, right-facing and mirrored for Dir < 0: a white
// bridge at the stern, the sim's containers on deck and a hull with a raked
// bow. Neighbouring parts are at least one dot apart, so no cell mixes
// colours.
func buildArt(sh *harborsim.Ship) []pix {
	var art []pix
	put := func(x, y int, c scene.RGB) { art = append(art, pix{x, y, c}) }

	// Bridge: a roof, a row of windows and a solid tower down to the deck.
	for x := bridgeX - 1; x <= bridgeX+bridgeW; x++ {
		put(x, 0, sailCol)
	}
	for y := 1; y < deckRow; y++ {
		for x := bridgeX; x < bridgeX+bridgeW; x++ {
			if (y == 2 || y == 3) && (x-bridgeX)%2 == 1 {
				continue
			}
			put(x, y, sailCol)
		}
	}

	for _, c := range sh.Cargo {
		col := bigCol
		if c.Col != harborsim.BigCol {
			col = boxCols[c.Col]
		}
		for y := c.Y; y < c.Y+c.H; y++ {
			for x := c.X; x < c.X+c.W; x++ {
				edge := y == c.Y || y == c.Y+c.H-1 || x == c.X || x == c.X+c.W-1
				if edge || (x-c.X)%2 == 0 {
					put(x, y, col)
				}
			}
		}
	}
	width := sh.W

	// Hull in outline: a two-dot gunwale, the stern wall, a raked bow and
	// a two-dot keel.
	for y := deckRow; y <= hullBot; y++ {
		i := y - deckRow
		left := max(0, i-5)
		right := width - 1 - i*3/2
		for x := left; x <= right; x++ {
			if i < 2 || y > hullBot-2 || x < left+2 || x > right-2 {
				put(x, y, hullCol)
			}
		}
	}

	if sh.Dir < 0 {
		for i := range art {
			art[i].dx = width - 1 - art[i].dx
		}
	}
	return art
}

// Render redraws the strip from the sim as it is now: water first, ships
// over it.
func (s *Scene) Render() {
	w, _ := s.sim.Size()
	if cw, ch := s.canvas.Size(); cw != w || ch != Height {
		s.canvas.Reset(w, Height)
	}
	s.canvas.Clear()
	if w == 0 {
		return
	}
	s.water(w)
	ships := s.sim.Ships()
	for _, sh := range ships {
		for _, p := range s.shipArt(sh) {
			s.canvas.Dot(sh.X+float64(p.dx)/2, float64(p.dy)/4, p.col)
		}
	}
	if len(s.art) > len(ships) {
		for sh := range s.art {
			if !contains(ships, sh) {
				delete(s.art, sh)
			}
		}
	}
}

func contains(ships []*harborsim.Ship, sh *harborsim.Ship) bool {
	for _, o := range ships {
		if o == sh {
			return true
		}
	}
	return false
}

// water draws a rippling line that drifts as a whole, with foam glints that
// come and go.
func (s *Scene) water(w int) {
	t := s.sim.T()
	shift := int(math.Floor(t * waterSpeed * 2))
	glint := int(t / 0.4)
	for dx := range w * 2 {
		wx := dx + shift
		y := waterLine
		if (wx/3)%2 != 0 {
			y++
		}
		s.canvas.Dot(float64(dx)/2, float64(y)/4, waterCol)
		h := hash(wx, glint)
		switch {
		case h%23 == 0:
			s.canvas.Dot(float64(dx)/2, float64(waterLine-1)/4, waterCol)
		case h%31 == 0:
			s.canvas.Dot(float64(dx)/2, float64(waterLine+2)/4, waterCol)
		}
	}
}

// hash mixes two integers into a pseudo-random value.
func hash(a, b int) uint32 {
	k := uint32(a)*0x9E3779B1 ^ uint32(b)*0x85EBCA77
	k ^= k >> 15
	k *= 0x2C1B3C6D
	k ^= k >> 12
	return k
}
