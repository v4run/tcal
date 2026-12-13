// Package eventart draws small dim holiday scenes for the pixel seasons
// background, painted into a pixels.Canvas. Each art sits in one region of
// the screen margin, the same region as its smooth (braille) counterpart,
// and hides entirely when that region would touch the calendar box.
package eventart

import (
	"math"
	"math/rand/v2"
	"sort"
	"time"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	smootheventart "github.com/v4run/tcal/internal/smooth/eventart"
)

// Art paints one event's scene within Bounds, hiding entirely when Bounds
// touches the calendar box.
type Art interface {
	Resize(w, h int) // cells
	Step(dt time.Duration)
	SetTime(now time.Time, occ events.Occurrence)
	Bounds() smootheventart.Region // cells; the full area the art may ever paint in
	// Paint draws the current frame onto c, or nothing when Bounds is empty
	// or touches the calendar box b.
	Paint(c *pixels.Canvas, b scene.Box)
}

var arts = map[events.Kind]func(*rand.Rand) Art{}

// New returns the pixel art for k, or nil if k has none.
func New(k events.Kind, rng *rand.Rand) Art {
	f, ok := arts[k]
	if !ok {
		return nil
	}
	return f(rng)
}

// Kinds returns the kinds that have pixel art, sorted.
func Kinds() []events.Kind {
	ks := make([]events.Kind, 0, len(arts))
	for k := range arts {
		ks = append(ks, k)
	}
	sort.Slice(ks, func(i, j int) bool { return ks[i] < ks[j] })
	return ks
}

// scale multiplies a colour's channels by k (0..1). Copied from
// internal/smooth/eventart.
func scale(c scene.RGB, k float64) scene.RGB {
	k = min(max(k, 0), 1)
	f := func(v uint8) uint8 { return uint8(math.Round(float64(v) * k)) }
	return scene.RGB{R: f(c.R), G: f(c.G), B: f(c.B)}
}

// lerp blends a toward b by t (0..1). Copied from internal/smooth/eventart.
func lerp(a, b scene.RGB, t float64) scene.RGB {
	t = min(max(t, 0), 1)
	f := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	return scene.RGB{R: f(a.R, b.R), G: f(a.G, b.G), B: f(a.B, b.B)}
}

// chance is the probability of at least one event in dt at rate per
// second. Copied from internal/smooth/eventart.
func chance(rate float64, dt time.Duration) float64 {
	return 1 - math.Exp(-rate*dt.Seconds())
}

// edgeMargin is the columns kept clear between a side region and the
// screen's left or right edge. Copied from internal/smooth/eventart.
const edgeMargin = 2

// edgeRegion is an rw×rh region against the left or right side of the
// screen, edgeMargin columns in and one row clear of the top or bottom
// edge, or empty when the screen cannot hold it. Copied from
// internal/smooth/eventart.
func edgeRegion(w, h, rw, rh int, right, bottom bool) smootheventart.Region {
	if rw <= 0 || rh <= 0 || w < rw+2*edgeMargin || h < rh+2 {
		return smootheventart.Region{}
	}
	r := smootheventart.Region{X0: edgeMargin, Y0: 1, W: rw, H: rh}
	if right {
		r.X0 = w - edgeMargin - rw
	}
	if bottom {
		r.Y0 = h - 1 - rh
	}
	return r
}

// columnHeight is the height of a side column on an h-row screen: as tall
// as the screen allows up to maxH, or 0 when that is under minH. Copied
// from internal/smooth/eventart.
func columnHeight(h, minH, maxH int) int {
	ch := min(h-2, maxH)
	if ch < minH {
		return 0
	}
	return ch
}

// teardrop appends to p[:0] a flame outline with its round bottom at
// (x, y), half-width hw, height h and its tip pushed sideways by lean, all
// in pixels, and returns it.
func teardrop(p [][2]float64, x, y, hw, h, lean float64) [][2]float64 {
	const steps = 18
	p = p[:0]
	for i := range steps {
		u := 2 * math.Pi * float64(i) / steps
		// X peaks near 0.77 at u≈2.2; normalise to hw. Y runs -1 (tip) to 1.
		X := math.Sin(u) * math.Pow(math.Sin(u/2), 1.4) / 0.77
		Y := -math.Cos(u)
		up := (1 - Y) / 2 // 0 at the bottom, 1 at the tip
		p = append(p, [2]float64{x + hw*X + lean*up*up, y - h*up})
	}
	return p
}

// Sway: a hanging thing swings swayAmp columns either side of its anchor,
// once every swayPeriod seconds. Copied from internal/smooth/eventart.
const (
	swayAmp    = 0.8
	swayPeriod = 4.0
)

// sway is the sideways offset in cells, at t seconds, of a hanging thing
// with the given phase in radians. Copied from internal/smooth/eventart.
func sway(t, phase float64) float64 {
	return swayAmp * math.Sin(2*math.Pi*t/swayPeriod+phase)
}

// hash mixes a seed with two small integers. Copied from
// internal/smooth/eventart.
func hash(seed uint32, a, b int) uint32 {
	k := seed ^ uint32(a+64)*0x9E3779B1 ^ uint32(b+64)*0x85EBCA77
	k ^= k >> 15
	k *= 0x2C1B3C6D
	k ^= k >> 12
	k *= 0x297A2D39
	k ^= k >> 15
	return k
}

// unit maps a hash to [0, 1). Copied from internal/smooth/eventart.
func unit(h uint32) float64 { return float64(h) / (1 << 32) }

// hangTilt is how far a lantern hanging from a string tilts, the string
// running from (ax, ay) to the lantern's hook at (x, y), all in pixels.
// The lantern leans with the string, by a little less than its angle, as
// if it lagged the swing; the angle is in radians, for pose.
func hangTilt(ax, ay, x, y float64) float64 {
	return -0.6 * math.Atan2(x-ax, max(y-ay, 1))
}

// pose places a shape drawn in local pixel offsets (u right, v down) at
// an origin, turned by an angle.
type pose struct{ x, y, sin, cos, angle float64 }

func newPose(x, y, angle float64) pose {
	s, c := math.Sincos(angle)
	return pose{x: x, y: y, sin: s, cos: c, angle: angle}
}

// at is the canvas point at local offset (u, v).
func (p pose) at(u, v float64) [2]float64 {
	return [2]float64{p.x + u*p.cos - v*p.sin, p.y + u*p.sin + v*p.cos}
}

// poly appends to dst[:0] the local points pts placed by p, and returns it.
func (p pose) poly(dst [][2]float64, pts ...[2]float64) [][2]float64 {
	dst = dst[:0]
	for _, q := range pts {
		dst = append(dst, p.at(q[0], q[1]))
	}
	return dst
}

// ellipse draws an ellipse centred at local (u, v), turned with the pose.
func (p pose) ellipse(c *pixels.Canvas, u, v, rx, ry float64, col scene.RGB, a float64) {
	q := p.at(u, v)
	c.Ellipse(q[0], q[1], rx, ry, p.angle, col, a)
}

// line draws a round-capped line between local points.
func (p pose) line(c *pixels.Canvas, u0, v0, u1, v1, r float64, col scene.RGB, a float64) {
	q0, q1 := p.at(u0, v0), p.at(u1, v1)
	c.Line(q0[0], q0[1], q1[0], q1[1], r, col, a)
}

// clampGlow is a glow's radii shrunk so it stays inside the pixel box
// [x0, x1]×[y0, y1].
func clampGlow(x, y, rx, ry, x0, y0, x1, y1 float64) (float64, float64) {
	return max(min(rx, x-x0, x1-x), 0), max(min(ry, y-y0, y1-y), 0)
}
