package scenetest

import (
	"testing"
	"time"

	"github.com/v4run/tcal/internal/scene"
)

type fake struct{}

func (fake) Resize(w, h int)         {}
func (fake) Tick()                   {}
func (fake) Interval() time.Duration { return time.Second }
func (fake) Glyph(x, y int, b scene.Box) rune {
	if x == 1 && y == 0 {
		return 'a'
	}
	return 0
}
func (fake) RGB(x, y int, b scene.Box) scene.RGB { return scene.RGB{R: 1, G: 2, B: 3} }

func TestDump(t *testing.T) {
	got := Dump(fake{}, 2, 2, scene.Box{Y0: -1, Y1: -1})
	if want := ". a#010203\n. .\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
