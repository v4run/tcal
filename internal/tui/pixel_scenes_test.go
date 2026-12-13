package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/pixels"
)

// pixelScenes lists the backgrounds that have a pixel version beyond seasons,
// trees and the holidays. Each pixel task appends its name.
var pixelScenes = []string{"rain", "starfield", "sky", "flow", "lava", "hourglass", "aquarium", "harbor", "train", "container", "coast"}

func TestNewScene_PixelScenes(t *testing.T) {
	for _, name := range pixelScenes {
		t.Run(name, func(t *testing.T) {
			sc := newScene(name, 80, 24, BackgroundOptions{Style: StylePixel}, localDay(time.April, 1))
			if _, ok := sc.(pixels.Scene); !ok {
				t.Fatalf("got %T, want a pixels.Scene", sc)
			}
		})
	}
}

// cell15x38 is the cell size of a terminal whose cells are not 1:2, so the
// image's cell height is not a whole number of pixels.
func cell15x38() (w, h float64) { return 15, 38 }

func TestPixel_ScenesClearOfBox(t *testing.T) {
	const w, h = 80, 24
	cells := []struct {
		name string
		size func() (w, h float64)
		ppc  int
	}{
		{"8x16", cell8x16, 4},
		{"15x38", cell15x38, 4},
		{"15x38-ppc8", cell15x38, 8},
	}
	for _, cs := range cells {
		for _, name := range pixelScenes {
			t.Run(cs.name+"/"+name, func(t *testing.T) {
				m, rec := pixelModelOf(name, w, h, localDay(time.April, 1), BackgroundOptions{}, PixelOptions{PPC: cs.ppc, CellSize: cs.size})
				m = tickN(m, 90)
				im := decodeFrame(t, rec.last())
				b := calendarBox(strings.Split(m.calendarFrame(), "\n"), w)
				for cy := range h {
					for cx := range w {
						in := cy >= b.Y0 && cy <= b.Y1 && cx >= b.X0 && cx < b.X1
						if a := cellAlpha(im, w, h, cx, cy); in && a != 0 {
							t.Fatalf("box cell (%d,%d) has alpha %d", cx, cy, a)
						}
					}
				}
			})
		}
	}
}

func TestPixel_ScenesFrameCost(t *testing.T) {
	frameCost(t, cell8x16)
}

// TestPixel_ScenesFrameCostTallCells is TestPixel_ScenesFrameCost on 15×38
// cells, where the image is taller for the same pixels per cell.
func TestPixel_ScenesFrameCostTallCells(t *testing.T) {
	frameCost(t, cell15x38)
}

// frameCost checks every pixel scene paints a 200×60 frame at 8 pixels per
// cell, on cells of the given size, in under 25ms on average.
func frameCost(t *testing.T, cell func() (w, h float64)) {
	if testing.Short() {
		t.Skip("timing test")
	}
	if raceEnabled {
		t.Skip("timing budget does not hold under the race detector")
	}
	const frames = 30
	for _, name := range pixelScenes {
		t.Run(name, func(t *testing.T) {
			m, rec := pixelModelOf(name, 200, 60, localDay(time.April, 1), BackgroundOptions{}, PixelOptions{PPC: 8, CellSize: cell})
			m = tickN(m, 1) // size the canvas and mask
			start := time.Now()
			tickN(m, frames)
			avg := time.Since(start) / frames
			t.Logf("%v per frame, %d bytes in the last", avg, len(rec.last()))
			if avg > 25*time.Millisecond {
				t.Errorf("%v per frame, want < 25ms", avg)
			}
		})
	}
}
