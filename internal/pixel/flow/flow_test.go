package flow

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	flowsim "github.com/v4run/tcal/internal/sim/flow"
	smoothflow "github.com/v4run/tcal/internal/smooth/flow"
)

const (
	cols, rows   = 80, 24
	cellW, cellH = 8, 16
	dt           = 33 * time.Millisecond
)

var emptyBox = scene.Box{Y0: -1, Y1: -1}

func seed() *rand.Rand { return rand.New(rand.NewPCG(1, 2)) }

// paint paints s onto a fresh w×h-cell canvas and exports it unmasked.
func paint(s *Scene, w, h int) []byte {
	var c pixels.Canvas
	c.Reset(w, h, cellW, cellH)
	s.Paint(&c, emptyBox)
	return c.Export(nil, pixels.Mask{})
}

// lit counts the pixels with any alpha.
func lit(img []byte) int {
	n := 0
	for i := 3; i < len(img); i += 4 {
		if img[i] > 0 {
			n++
		}
	}
	return n
}

func steps(s *Scene, total time.Duration) {
	for t := time.Duration(0); t < total; t += dt {
		s.Step(dt)
	}
}

func TestPixelFlow_Paints(t *testing.T) {
	for _, sz := range [][2]int{{cols, rows}, {200, 60}} {
		s := New(sz[0], sz[1], seed())
		steps(s, 3*time.Second)
		if !s.Painting() {
			t.Fatalf("%v: Painting() = false", sz)
		}
		if n := lit(paint(s, sz[0], sz[1])); n < 50 {
			t.Errorf("%v: %d lit pixels, want >= 50", sz, n)
		}
	}
}

func TestPixelFlow_ZeroAndTiny(t *testing.T) {
	for _, sz := range [][2]int{{0, 0}, {1, 1}, {3, 2}} {
		s := New(cols, rows, seed())
		s.Resize(sz[0], sz[1])
		s.Step(time.Second)
		img := paint(s, sz[0], sz[1])
		// Smooth flow draws nothing only when the screen has no cells: any
		// cell at all gets the minimum number of particles.
		if sz[0] == 0 || sz[1] == 0 {
			if n := lit(img); n != 0 {
				t.Errorf("%v: %d lit pixels, want none", sz, n)
			}
		}
	}
}

func TestPixelFlow_LongStep(t *testing.T) {
	s := New(cols, rows, seed())
	s.Step(time.Minute)
	if n := lit(paint(s, cols, rows)); n < 50 {
		t.Errorf("%d lit pixels after a minute's step, want >= 50", n)
	}
}

func TestPixelFlow_SmoothContinues(t *testing.T) {
	s := New(cols, rows, seed())
	steps(s, time.Second)
	sm, ok := s.Smooth().(*smoothflow.Scene)
	if !ok {
		t.Fatalf("Smooth() is %T, want *smoothflow.Scene", s.Smooth())
	}
	if sm.Sim() != s.Sim() {
		t.Fatal("Smooth() draws a different sim")
	}
	before := slices.Clone(s.Sim().Particles())
	for range 10 {
		sm.Step(dt)
	}
	if slices.Equal(before, s.Sim().Particles()) {
		t.Fatal("stepping Smooth() did not advance the sim")
	}
	ref := smoothflow.NewFrom(s.Sim())
	for y := range rows {
		for x := range cols {
			if g, w := sm.Glyph(x, y, emptyBox), ref.Glyph(x, y, emptyBox); g != w {
				t.Fatalf("cell %d,%d is %q, want %q", x, y, g, w)
			}
		}
	}
}

func TestPixelFlow_TrailFades(t *testing.T) {
	s := New(cols, rows, seed())
	// One particle heading left, its trail stretching right behind it,
	// the points 1.2 columns apart as the sim spaces them.
	p := flowsim.Particle{X: 30, Y: 12, Life: 5, N: flowsim.TrailLen}
	for i := range flowsim.TrailLen {
		p.Trail[i] = [2]float64{30 + 1.2*float64(i+1), 12}
	}
	s.Sim().SetParticles([]flowsim.Particle{p})
	img := paint(s, cols, rows)
	alpha := func(x, y float64) int {
		px, py := int(x*cellW), int(y*cellH)
		return int(img[(py*cols*cellW+px)*4+3])
	}
	newest, oldest := p.Trail[0], p.Trail[flowsim.TrailLen-1]
	head, near, tail := alpha(p.X, p.Y), alpha(newest[0], newest[1]), alpha(oldest[0], oldest[1])
	if tail == 0 {
		t.Fatalf("the oldest trail point is unpainted; want a faint trail")
	}
	if head <= tail {
		t.Errorf("alpha %d at the head, %d at the oldest trail point; want the trail fading", head, tail)
	}
	// Beyond the head's own dot and the line's rounded end too: the line
	// itself fades along its length.
	late := alpha(oldest[0]-0.3, oldest[1])
	if near <= late {
		t.Errorf("alpha %d at the newest trail point, %d near the oldest; want the line fading along its length", near, late)
	}
}
