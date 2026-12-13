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

// Heart counts, sizes, motion and colours, copied from
// internal/smooth/eventart's valentines.go so the pixel hearts rise where
// the braille ones do and at the same pace.
const (
	heartMin   = 3
	heartMax   = 6
	heartRise  = 0.7 // slowest rows per second; each heart adds up to heartRiseX more
	heartRiseX = 0.5
	heartSway  = 0.5 // columns a heart drifts either side as it rises
	heartDrift = 3.0 // seconds per drift
	valColW    = 14
	valMinH    = 10
	valMaxH    = 24

	heartTilt   = 0.1  // radians a heart leans into its drift
	heartFill   = 0.9  // the heart's share of its sprite box, leaving room to lean
	heartAspect = 1.15 // a heart's width over its height, narrower than the sprite's
	heartPts    = 22   // points round a heart's outline
)

var (
	heartRed  = scene.RGB{R: 200, G: 70, B: 85}
	heartPink = scene.RGB{R: 215, G: 125, B: 170}

	heartLight = scene.RGB{R: 250, G: 225, B: 230} // a soft sheen

	// heartSizes are smooth's heart sprites' sizes in dots, small and large.
	heartSizes = [...][2]int{{7, 5}, {9, 7}}

	// heartShape is a heart's outline in a [-1, 1] box, its lobes at the
	// top and its point at the bottom.
	heartShape = func() (p [heartPts][2]float64) {
		minY, maxY := math.Inf(1), math.Inf(-1)
		for i := range p {
			t := 2 * math.Pi * float64(i) / heartPts
			s := math.Sin(t)
			y := -(13*math.Cos(t) - 5*math.Cos(2*t) - 2*math.Cos(3*t) - math.Cos(4*t))
			p[i] = [2]float64{s * s * s, y}
			minY, maxY = min(minY, y), max(maxY, y)
		}
		for i := range p {
			p[i][1] = 2*(p[i][1]-minY)/(maxY-minY) - 1
		}
		return p
	}()
)

type heart struct {
	x, y  float64 // home column and top row, in region cells
	speed float64 // rows per second
	phase float64
	size  int
	seed  uint32
}

// valentines is a few soft hearts rising slowly up a column on the right,
// red low down, turning pink and fading away near the top.
type valentines struct {
	w, h   int
	t      float64 // seconds
	rng    *rand.Rand
	hearts []heart
	pts    [][2]float64 // scratch for polygons
}

func init() {
	arts[events.Valentines] = func(rng *rand.Rand) Art {
		return &valentines{rng: rng, hearts: make([]heart, heartMin+rng.IntN(heartMax-heartMin+1))}
	}
}

func (v *valentines) Resize(w, h int) {
	v.w, v.h = max(w, 0), max(h, 0)
	// Spread the hearts over the column so they show at once.
	r := v.Bounds()
	n := len(v.hearts)
	for i := range v.hearts {
		v.launch(&v.hearts[i])
		v.hearts[i].y = float64((i+1)*max(r.H-2, 0)) / float64(n)
	}
}

// launch starts a heart at the bottom of the column. Copied from
// internal/smooth/eventart.
func (v *valentines) launch(p *heart) {
	r := v.Bounds()
	size := v.rng.IntN(len(heartSizes))
	dw, dh := heartSizes[size][0], heartSizes[size][1]
	room := float64(r.W) - float64(dw)/2 - 2*heartSway
	*p = heart{
		x:     heartSway + v.rng.Float64()*max(room, 0),
		y:     float64(r.H) - float64(dh)/4,
		speed: heartRise + heartRiseX*v.rng.Float64(),
		phase: v.rng.Float64() * 2 * math.Pi,
		size:  size,
		seed:  v.rng.Uint32(),
	}
}

func (v *valentines) Step(dt time.Duration) {
	dt = max(dt, 0)
	v.t += dt.Seconds()
	for i := range v.hearts {
		p := &v.hearts[i]
		if p.y -= p.speed * dt.Seconds(); p.y <= 0 {
			v.launch(p)
		}
	}
}

func (v *valentines) SetTime(time.Time, events.Occurrence) {}

// Bounds is a column up the right side, from near the top.
func (v *valentines) Bounds() smootheventart.Region {
	return edgeRegion(v.w, v.h, valColW, columnHeight(v.h, valMinH, valMaxH), true, false)
}

func (v *valentines) Paint(c *pixels.Canvas, b scene.Box) {
	r := v.Bounds()
	if r.W == 0 || r.Touches(b) {
		return
	}
	cw, ch := c.Cell()
	ox, oy := float64(r.X0)*cw, float64(r.Y0)*ch
	x0, y0, x1, y1 := ox, oy, ox+float64(r.W)*cw, oy+float64(r.H)*ch
	h := float64(r.H)
	for _, p := range v.hearts {
		// Red low down, pinker above halfway, and fading out over the top
		// fifth, where smooth's heart thins dot by dot.
		col := heartRed
		if p.y < h/2 {
			col = lerp(heartRed, heartPink, (h/2-p.y)/(h/2))
		}
		a := min(p.y/(h/5), 1)
		if a <= 0 {
			continue
		}
		dw, dh := heartSizes[p.size][0], heartSizes[p.size][1]
		bw, bh := float64(dw)/2*cw, float64(dh)/4*ch // the sprite box, in pixels
		ang := 2*math.Pi*v.t/heartDrift + p.phase
		x := ox + (p.x+heartSway*math.Sin(ang))*cw + bw/2
		y := oy + p.y*ch + bh/2
		ps := newPose(x, y, -heartTilt*math.Cos(ang))
		hw, hh := heartFill*min(bw, heartAspect*bh)/2, heartFill*bh/2

		gx, gy := clampGlow(x, y, 1.8*hw, 1.8*hh, x0, y0, x1, y1)
		c.Glow(x, y, gx, gy, col, 0.1*a)
		v.outline(ps, 0, 0, hw, hh)
		c.Polygon(v.pts, scale(col, 0.78), 0.9*a)
		v.outline(ps, -0.06*hw, -0.08*hh, 0.8*hw, 0.8*hh)
		c.Polygon(v.pts, col, 0.85*a)
		ps.ellipse(c, -0.45*hw, -0.45*hh, 0.2*hw, 0.12*hh, lerp(col, heartLight, 0.6), 0.55*a)
	}
}

// outline puts in v.pts the heart's outline at local offset (u, v),
// half-width hw and half-height hh, placed by p.
func (v *valentines) outline(p pose, u, w, hw, hh float64) {
	v.pts = v.pts[:0]
	for _, q := range heartShape {
		v.pts = append(v.pts, p.at(u+q[0]*hw, w+q[1]*hh))
	}
}
