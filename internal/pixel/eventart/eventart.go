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
