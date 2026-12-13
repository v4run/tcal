package eventart

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	smootheventart "github.com/v4run/tcal/internal/smooth/eventart"
)

// Burst sizes, timings, layout and colours, copied from
// internal/smooth/eventart's holi.go so the pixel clouds puff where the
// braille ones do and at the same pace.
const (
	holiMaxR   = 3.0                     // largest burst radius, in rows
	holiBloom  = 600 * time.Millisecond  // a burst puffs out for this long
	holiHold   = 900 * time.Millisecond  // then hangs in the air
	holiFade   = 1400 * time.Millisecond // then settles away
	holiSpread = 0.25                    // extra radius gained while it hangs and fades
	holiMinGap = 500 * time.Millisecond  // launches come every 0.5–1.5 s
	holiMaxGap = 1500 * time.Millisecond
	holiLive   = 4 // most bursts at once; the oldest makes way
	holiColW   = 20
	holiMinH   = 10
	holiMaxH   = 26

	holiLobes  = 4  // soft puffs billowing round a cloud's middle
	holiGrains = 14 // specks of powder catching the light
)

var holiCols = []scene.RGB{
	{R: 220, G: 95, B: 170},  // pink
	{R: 230, G: 200, B: 85},  // yellow
	{R: 105, G: 190, B: 115}, // green
	{R: 90, G: 160, B: 225},  // blue
	{R: 235, G: 140, B: 65},  // orange
	{R: 160, G: 110, B: 215}, // violet
}

var powderLight = scene.RGB{R: 250, G: 245, B: 235} // the pale edge of a dense puff

type powder struct {
	x, y, r float64 // centre in cells, full radius in rows
	age     time.Duration
	seed    uint32
	col     scene.RGB
}

// holi is soft clouds of coloured powder that puff out, hang and fade in
// a column on the right, a new one every second or so.
type holi struct {
	w, h   int
	rng    *rand.Rand
	next   time.Duration // until the next launch
	bursts []powder
}

func init() {
	arts[events.Holi] = func(rng *rand.Rand) Art { return &holi{rng: rng} }
}

func (o *holi) Resize(w, h int) {
	o.w, o.h = max(w, 0), max(h, 0)
	o.bursts, o.next = o.bursts[:0], 0 // open with a burst so the art shows at once
}

func (o *holi) Step(dt time.Duration) {
	dt = max(dt, 0)
	live := o.bursts[:0]
	for _, p := range o.bursts {
		if p.age += dt; p.age < holiBloom+holiHold+holiFade {
			live = append(live, p)
		}
	}
	o.bursts = live
	if o.next -= dt; o.next <= 0 && o.launch() {
		o.next = holiMinGap + time.Duration(o.rng.Float64()*float64(holiMaxGap-holiMinGap))
	}
}

// launch puffs a new burst somewhere it fits whole, or nothing on a tiny
// region. Copied from internal/smooth/eventart.
func (o *holi) launch() bool {
	reg := o.Bounds()
	w, h := float64(reg.W), float64(reg.H)
	r := min(holiMaxR, (h-1)/2, (w-1)/4) / (1 + holiSpread)
	if r < 1 {
		return false
	}
	r *= 0.7 + 0.3*o.rng.Float64()
	R := r * (1 + holiSpread)
	if len(o.bursts) >= holiLive {
		o.bursts = append(o.bursts[:0], o.bursts[1:]...)
	}
	o.bursts = append(o.bursts, powder{
		x:    2*R + o.rng.Float64()*(w-4*R),
		y:    R + o.rng.Float64()*(h-2*R),
		r:    r,
		seed: o.rng.Uint32(),
		col:  holiCols[o.rng.IntN(len(holiCols))],
	})
	return true
}

func (o *holi) SetTime(time.Time, events.Occurrence) {}

// Bounds is a column down the right side, from near the top.
func (o *holi) Bounds() smootheventart.Region {
	return edgeRegion(o.w, o.h, holiColW, columnHeight(o.h, holiMinH, holiMaxH), true, false)
}

func (o *holi) Paint(c *pixels.Canvas, b scene.Box) {
	r := o.Bounds()
	if r.W == 0 || r.Touches(b) {
		return
	}
	cw, ch := c.Cell()
	ox, oy := float64(r.X0)*cw, float64(r.Y0)*ch
	for _, p := range o.bursts {
		o.cloud(c, p, ox+p.x*cw, oy+p.y*ch, cw, ch)
	}
}

// cloud draws one burst centred at pixel (x, y): a broad soft haze, a
// denser middle and a few puffs billowing round it, with specks of
// powder that settle one by one as it fades. Every puff stays inside the
// burst's full radius, which smooth keeps inside the column.
func (o *holi) cloud(c *pixels.Canvas, p powder, x, y, cw, ch float64) {
	// Size and fade as smooth's: puff out easing, then spread and settle.
	k := 1.0
	if p.age < holiBloom {
		e := 1 - float64(p.age)/float64(holiBloom)
		k = 1 - e*e
	}
	after := float64(max(p.age-holiBloom, 0)) / float64(holiHold+holiFade)
	R := p.r * (k + holiSpread*after)
	fade := float64(max(p.age-holiBloom-holiHold, 0)) / float64(holiFade)
	// Dense while it is small, thinning as it spreads and settles.
	a := (1 - fade) * (1 - fade*0.3) * (1 + 0.5*(1-k))
	rx, ry := 2*R*cw, R*ch // a circle in pixels: 2R columns, R rows

	c.Glow(x, y, rx, ry, p.col, 0.9*a)
	for j := range holiLobes {
		// Each puff off the middle at its own angle, turning slowly as the
		// cloud hangs, and sized to stay within the burst.
		ang := 2*math.Pi*unit(hash(p.seed, j, 3)) + 0.6*after*(unit(hash(p.seed, j, 4))-0.5)
		d := 0.35 + 0.25*unit(hash(p.seed, j, 5))
		s, co := math.Sincos(ang)
		lc := lerp(p.col, powderLight, 0.12*unit(hash(p.seed, j, 6)))
		c.Glow(x+co*d*rx, y+s*d*ry, (1-d)*rx, (1-d)*ry, lc, 0.45*a)
	}
	c.Glow(x, y, 0.5*rx, 0.5*ry, lerp(p.col, powderLight, 0.15), 0.3*a)

	pr := max(0.6, 0.07*ch)
	for i := range holiGrains {
		if fade >= unit(hash(p.seed, i, 1)) {
			continue // this speck has settled
		}
		ang := 2 * math.Pi * unit(hash(p.seed, i, 0))
		rf := 0.85 * unit(hash(p.seed, i, 2))
		s, co := math.Sincos(ang)
		gx, gy := x+rx*rf*co, y+ry*rf*s
		// Keep the speck's anti-aliased rim inside the burst's circle.
		c.Disc(gx, gy, min(pr, max((1-rf)*min(rx, ry)-1, 0)), lerp(p.col, powderLight, 0.25), 0.55*(1-fade))
	}
}
