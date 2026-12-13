package eventart

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/pixel/art"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	smootheventart "github.com/v4run/tcal/internal/smooth/eventart"
)

// Lamp and flower sizes, timings and colours, copied from
// internal/smooth/eventart's vishu.go so the pixel scene sits where the
// braille one does and its flowers fall at the same pace.
const (
	lampW      = 7 // cells
	lampH      = 6 // a flame row above the 5-row lamp
	lampFlames = 3

	konnaN      = 5
	konnaFall   = 0.9 // slowest rows per second; each cluster adds up to konnaFallX more
	konnaFallX  = 0.5
	konnaSway   = 0.6 // columns a cluster drifts either side as it falls
	konnaDrift  = 3.5 // seconds per drift
	konnaBlooms = 3   // blossoms in a cluster

	vishuColW = 14
	vishuMinH = 10
	vishuMaxH = 22
)

var (
	konnaCol = scene.RGB{R: 235, G: 190, B: 60} // golden shower
	lampCol  = scene.RGB{R: 195, G: 155, B: 80} // brass

	konnaHeart = scene.RGB{R: 200, G: 120, B: 40}  // the deeper gold at a blossom's heart
	konnaStalk = scene.RGB{R: 150, G: 150, B: 70}  // the stalk a cluster hangs on
	brassLit   = scene.RGB{R: 245, G: 215, B: 140} // brass catching the flames
)

type cluster struct {
	x, y  float64 // home column and top row, in region cells
	speed float64 // rows per second
	phase float64
	seed  uint32
}

// vishu is a lit nilavilakku in the bottom-right corner, with golden konna
// flowers drifting down the column above it in light clusters.
type vishu struct {
	w, h    int
	t       float64 // seconds
	rng     *rand.Rand
	shape   [lampFlames]int
	glow    [lampFlames]float64
	flowers [konnaN]cluster
	pts     [][2]float64 // scratch for polygons
}

func init() {
	arts[events.Vishu] = func(rng *rand.Rand) Art {
		v := &vishu{rng: rng}
		for i := range v.shape {
			v.shape[i] = rng.IntN(len(flameShapes))
			v.glow[i] = rng.Float64() * 2 * math.Pi
		}
		return v
	}
}

func (v *vishu) Resize(w, h int) {
	v.w, v.h = max(w, 0), max(h, 0)
	// Spread the clusters over the fall so they show at once.
	r := v.Bounds()
	for i := range v.flowers {
		v.drop(&v.flowers[i])
		v.flowers[i].y = float64(i * r.H / konnaN)
	}
}

// drop restarts a cluster just above the top of the column.
func (v *vishu) drop(c *cluster) {
	*c = cluster{
		x:     konnaSway + v.rng.Float64()*max(float64(v.Bounds().W)-2-2*konnaSway, 0),
		y:     -1,
		speed: konnaFall + konnaFallX*v.rng.Float64(),
		phase: v.rng.Float64() * 2 * math.Pi,
		seed:  v.rng.Uint32(),
	}
}

func (v *vishu) Step(dt time.Duration) {
	dt = max(dt, 0)
	v.t += dt.Seconds()
	p := chance(diyaFlicker, dt)
	for i := range v.shape {
		if v.rng.Float64() < p {
			v.shape[i] = (v.shape[i] + 1 + v.rng.IntN(len(flameShapes)-1)) % len(flameShapes)
		}
	}
	h := float64(v.Bounds().H)
	for i := range v.flowers {
		c := &v.flowers[i]
		if c.y += c.speed * dt.Seconds(); c.y >= h {
			v.drop(c)
		}
	}
}

func (v *vishu) SetTime(time.Time, events.Occurrence) {}

// Bounds is a column up the right side, down to the bottom corner.
func (v *vishu) Bounds() smootheventart.Region {
	return edgeRegion(v.w, v.h, vishuColW, columnHeight(v.h, vishuMinH, vishuMaxH), true, true)
}

func (v *vishu) Paint(c *pixels.Canvas, b scene.Box) {
	r := v.Bounds()
	if r.W == 0 || r.Touches(b) {
		return
	}
	cw, ch := c.Cell()
	// The lamp's flame row and body, in region cells.
	lx, ly := float64(r.W-lampW), float64(r.H-lampH)
	for _, fl := range v.flowers {
		v.cluster(c, r, fl, lx, ly, cw, ch)
	}

	var kSum float64
	var k [lampFlames]float64
	for i := range lampFlames {
		k[i] = 0.5 + 0.5*math.Sin(diyaGlow*v.t+v.glow[i])
		kSum += k[i]
	}
	km := kSum / lampFlames
	ox, oy := (float64(r.X0)+lx)*cw, (float64(r.Y0)+ly)*ch // the lamp's top-left
	// One shared light round the three flames, inside the column.
	gx, gy := ox+3.5*cw, oy+0.45*ch
	rx, ry := clampGlow(gx, gy, 3.4*cw, 1.2*ch, float64(r.X0)*cw, float64(r.Y0)*ch, float64(r.X0+r.W)*cw, float64(r.Y0+r.H)*ch)
	c.Glow(gx, gy, rx, ry, lerp(flameTip, flameCol, 0.7), 0.24+0.1*km)
	v.lamp(c, ox, oy+ch, cw, ch, km)
	for i := range lampFlames {
		col := lerp(flameTip, flameCol, 0.4+0.6*k[i])
		x, y := ox+(1.5+2*float64(i))*cw, oy+ch+0.06*ch
		s := flameShapes[v.shape[i]]
		h := s.H * ch
		c.Glow(x, y-0.45*h, min(0.9*cw, float64(r.X0+r.W)*cw-x), 0.6*ch, col, 0.18+0.1*k[i])
		v.pts = art.Teardrop(v.pts, x, y, 0.36*cw, h, s.Lean*cw)
		c.Polygon(v.pts, col, 0.95)
		v.pts = art.Teardrop(v.pts, x, y-0.05*ch, 0.17*cw, 0.5*h, 0.5*s.Lean*cw)
		c.Polygon(v.pts, lerp(flameCol, flameCore, 0.5+0.4*k[i]), 0.9)
	}
}

// cluster draws one hanging cluster of konna blossoms on a thin stalk,
// fading in at the top of the region and out at its bottom, and hiding
// blossoms behind the lamp whose flame row starts at region cell (lx, ly).
func (v *vishu) cluster(c *pixels.Canvas, r smootheventart.Region, fl cluster, lx, ly, cw, ch float64) {
	top, bot := float64(r.Y0)*ch, float64(r.Y0+r.H)*ch
	left, right := float64(r.X0)*cw, float64(r.X0+r.W)*cw
	pr := 0.7 * cw // a blossom's reach from its heart, in pixels
	x := fl.x + konnaSway*math.Sin(2*math.Pi*v.t/konnaDrift+fl.phase)
	var prev [2]float64
	for b := range konnaBlooms {
		// Each blossom at its own offset in the cluster, as smooth's are;
		// a blossom's heart is the middle of smooth's 3×3-dot cross.
		bx := x + 2*unit(hash(fl.seed, b, 0)) + 0.75
		by := fl.y + 0.4*float64(b) + 0.3*unit(hash(fl.seed, b, 1)) + 0.375
		if bx >= lx && by >= ly {
			prev = [2]float64{}
			continue // behind the lamp
		}
		px := min(max(float64(r.X0)*cw+bx*cw, left+pr+1), right-pr-1)
		py := top + by*ch
		a := min(py-top-pr-1, bot-py-pr-1) / (0.5 * ch)
		if a <= 0 {
			prev = [2]float64{}
			continue
		}
		a = min(a, 1)
		// The stalk from the blossom above, or a short stem into the first.
		if prev != ([2]float64{}) {
			c.Line(prev[0], prev[1], px, py, 0.5, konnaStalk, 0.45*a)
		}
		prev = [2]float64{px, py}
		v.bloom(c, px, py, pr, 2*math.Pi*unit(hash(fl.seed, b, 2)), 0.9+0.1*unit(hash(fl.seed, b, 3)), a)
	}
}

// bloom draws a five-petalled konna blossom centred at (x, y), reaching
// pr pixels, turned by rot, lit by lit (0..1) and at opacity a.
func (v *vishu) bloom(c *pixels.Canvas, x, y, pr, rot, lit, a float64) {
	petal := scale(konnaCol, lit)
	pd, prr := 0.52*pr, 0.46*pr
	for j := range 5 {
		s, co := math.Sincos(rot + 2*math.Pi*float64(j)/5)
		c.Ellipse(x+co*pd, y+s*pd, prr, 0.75*prr, rot+2*math.Pi*float64(j)/5, petal, 0.92*a)
	}
	c.Disc(x, y, 0.14*pr, konnaHeart, 0.8*a)
}

// lamp draws the brass nilavilakku whose 7×5-cell body has its top-left at
// pixel (x, y): a wide dish with pointed lips, a stem with three knops and
// a stepped foot, shaded dark to light and lit from above by flames at
// brightness k (0..1). Points are in smooth's sprite dots, 14 by 20.
func (v *vishu) lamp(c *pixels.Canvas, x, y, cw, ch, k float64) {
	dw, dh := cw/2, ch/4
	at := func(u, w float64) [2]float64 { return [2]float64{x + u*dw, y + w*dh} }
	shade, mid := scale(lampCol, 0.55), scale(lampCol, 0.85)
	lit := lerp(lampCol, brassLit, 0.35+0.35*k)

	// The stem: shaded, a lit body off-centre, then a bright highlight.
	sx := x + 7*dw
	c.Polygon([][2]float64{at(6.1, 3.5), at(7.9, 3.5), at(7.9, 17.2), at(6.1, 17.2)}, shade, 0.92)
	c.Polygon([][2]float64{at(6.2, 3.5), at(7.4, 3.5), at(7.4, 17.2), at(6.2, 17.2)}, mid, 0.92)
	c.Line(sx-0.25*dw, y+4*dh, sx-0.25*dw, y+16.8*dh, max(0.5, 0.1*dw), lit, 0.7)
	// The knops: flattened beads, lit on their upper left.
	for _, kr := range [...]float64{10.5, 13.5, 16.5} {
		c.Ellipse(sx, y+kr*dh, 2.1*dw, 0.6*dh, 0, shade, 0.92)
		c.Ellipse(sx-0.3*dw, y+(kr-0.15)*dh, 1.6*dw, 0.38*dh, 0, mid, 0.92)
		c.Ellipse(sx-0.7*dw, y+(kr-0.3)*dh, 0.7*dw, 0.18*dh, 0, lit, 0.8)
	}
	// The foot: three widening steps, each lit along its top.
	for i, st := range [...]struct{ hw, w0, w1 float64 }{{4.3, 17, 18.1}, {5.3, 18, 19.1}, {6.3, 19, 20}} {
		c.Polygon([][2]float64{at(7-st.hw+0.3, st.w0), at(7+st.hw-0.3, st.w0), at(7+st.hw, st.w1), at(7-st.hw, st.w1)},
			scale(lampCol, 0.5+0.12*float64(i)), 0.92)
		c.Line(x+(7-st.hw+0.6)*dw, y+(st.w0+0.25)*dh, x+(7+st.hw-0.6)*dw, y+(st.w0+0.25)*dh, max(0.5, 0.06*ch), lit, 0.6)
	}
	c.Ellipse(sx-1.8*dw, y+19.4*dh, 2*dw, 0.25*dh, 0, lit, 0.4)

	// The dish: a shaded bowl with upswept pointed lips, its upper body
	// lighter, the dark oil inside it and a bright rim.
	bowl := func(in float64) [][2]float64 {
		p := v.pts[:0]
		p = append(p, at(0.1+in, -0.35+in), at(1.8, 0.85), at(12.2, 0.85), at(13.9-in, -0.35+in))
		p = append(p, at(13.1-in, 1.6), at(11.2-in, 2.9), at(9.4-in, 3.9), at(4.6+in, 3.9), at(2.8+in, 2.9), at(0.9+in, 1.6))
		v.pts = p
		return p
	}
	c.Polygon(bowl(0), shade, 0.92)
	c.Polygon(bowl(0.45), mid, 0.92)
	c.Ellipse(x+7*dw, y+1.5*dh, 4.6*dw, 0.55*dh, 0, lerp(mid, brassLit, 0.4*k), 0.55)
	c.Ellipse(x+7*dw, y+0.9*dh, 5.2*dw, 0.32*dh, 0, scale(lampCol, 0.35), 0.9)
	r := max(0.6, 0.05*ch)
	c.Line(x+0.3*dw, y-0.2*dh, x+1.9*dw, y+0.85*dh, r, lit, 0.85)
	c.Line(x+1.9*dw, y+0.85*dh, x+12.1*dw, y+0.85*dh, r, lit, 0.85)
	c.Line(x+12.1*dw, y+0.85*dh, x+13.7*dw, y-0.2*dh, r, lit, 0.85)
}
