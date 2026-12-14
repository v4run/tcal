package tui

import (
	"math/rand/v2"
	"testing"
	"time"
)

// pixelTickCase is one scene the pixel tick benchmark runs: a background on
// a date, chosen for its paint cost.
type pixelTickCase struct {
	name, bg string
	now      time.Time
}

var pixelTickCases = []pixelTickCase{
	{"trees/autumn", "trees", localDay(time.October, 10)},
	{"trees/summer", "trees", localDay(time.July, 10)},
	{"trees/onam", "trees", localDay(time.August, 26)},
	{"trees/diwali", "trees", localDay(time.November, 8)},
	{"trees/newyear", "trees", time.Date(2026, time.January, 1, 0, 30, 0, 0, time.Local)},
	{"trees/christmas", "trees", localDay(time.December, 25)},
	{"seasons/onam", "seasons", localDay(time.August, 26)},
	{"lava", "lava", localDay(time.March, 14)},
	{"starfield", "starfield", localDay(time.March, 14)},
	{"flow", "flow", localDay(time.March, 14)},
	{"coast/newyear", "coast", time.Date(2026, time.January, 1, 0, 30, 0, 0, time.Local)},
}

// seededPixelModel is pixelModelOf with the background built from a fixed
// seed, so its frames are reproducible. Events are on.
func seededPixelModel(bg string, now time.Time, seed uint64) (Model, *recorder) {
	bo := BackgroundOptions{Events: true}
	m, rec := pixelModelOf(bg, 200, 60, now, bo, PixelOptions{PPC: 8})
	bo.Style = StylePixel
	m.bg = pixelBackgrounds[bg](200, 60, rand.New(rand.NewPCG(seed, seed>>32)), bo)
	m.syncClock()
	return m, rec
}

// BenchmarkPixelTick measures one pixel background tick at 200×60, PPC 8,
// 8×16 cells: step, clear, paint, mask, export, encode and frame.
func BenchmarkPixelTick(b *testing.B) {
	for _, c := range pixelTickCases {
		b.Run(c.name, func(b *testing.B) {
			m, _ := seededPixelModel(c.bg, c.now, 1)
			m = tickN(m, 1) // size the canvas and mask
			at := m.state.Now
			b.ResetTimer()
			for range b.N {
				m, at = stepModel(m, at, 1)
			}
		})
	}
}
