package starfield

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/scene"
	starfieldsim "github.com/v4run/tcal/internal/sim/starfield"
)

const dt = 33 * time.Millisecond

var noBox = scene.Box{Y0: -1, Y1: -1}

func newScene(w, h int) *Scene { return New(w, h, rand.New(rand.NewPCG(1, 2))) }

// quiet removes all stars and postpones the shooting star.
func quiet(s *Scene) {
	s.sim.Quiet()
}

// dotPos returns the (column, row) in dots of the first plotted dot.
func dotPos(s *Scene) (int, int) {
	w, h := s.canvas.Size()
	rows := [4][2]int{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}
	for cy := range h {
		for cx := range w {
			g := s.canvas.Glyph(cx, cy)
			if g < 0x2800 || g > 0x28ff {
				continue
			}
			m := int(g - 0x2800)
			for r := range 4 {
				for c := range 2 {
					if m&rows[r][c] != 0 {
						return cx*2 + c, cy*4 + r
					}
				}
			}
		}
	}
	return -1, -1
}

func lum(c scene.RGB) float64 {
	return 0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)
}

func TestStarfield_Glides(t *testing.T) {
	for l := range starfieldsim.Layers {
		v := starfieldsim.Layers[l].Speed
		s := newScene(100, 40)
		quiet(s)
		const x0 = 90.0
		s.sim.Place(starfieldsim.Star{X: x0, Y: 10, Layer: l})
		s.Step(0)
		prev, _ := dotPos(s)
		for i := 1; i <= 100; i++ {
			s.Step(dt)
			want := (x0 - v*float64(i)*dt.Seconds()) * 2
			got, _ := dotPos(s)
			if math.Abs(float64(got)-want) > 1.5 {
				t.Fatalf("layer %d step %d: dot %d, ideal %.2f", l, i, got, want)
			}
			if got > prev {
				t.Fatalf("layer %d step %d: moved right %d -> %d", l, i, prev, got)
			}
			prev = got
		}
	}
}

func TestStarfield_Parallax(t *testing.T) {
	s := newScene(200, 40)
	quiet(s)
	for l := range starfieldsim.Layers {
		s.sim.Place(append(s.sim.Stars(), starfieldsim.Star{X: 150, Y: float64(5 + l*10), Layer: l})...)
	}
	for range 90 {
		s.Step(dt)
	}
	var moved []float64
	for _, st := range s.sim.Stars() {
		moved = append(moved, 150-st.X)
	}
	if !(moved[0] < moved[1] && moved[1] < moved[2]) {
		t.Fatalf("displacements not increasing with layer: %v", moved)
	}
	if !(lum(layerCol[0]) < lum(layerCol[1]) && lum(layerCol[1]) < lum(layerCol[2])) {
		t.Fatal("near layers not brighter")
	}
	for l, st := range s.sim.Stars() {
		got := s.canvas.RGB(int(st.X), int(st.Y))
		if got != layerCol[l] {
			t.Errorf("layer %d drawn %v, want %v", l, got, layerCol[l])
		}
	}
}

func TestStarfield_Wraps(t *testing.T) {
	s := newScene(40, 20)
	quiet(s)
	s.sim.Place(starfieldsim.Star{X: 0.1, Y: 3, Layer: 2})
	s.Step(time.Second)
	st := s.sim.Stars()[0]
	w, h := s.sim.Size()
	if st.X < float64(w)-1.5 || st.X >= float64(w) {
		t.Fatalf("x = %v, want near right edge", st.X)
	}
	if st.Y < 0 || st.Y >= float64(h) {
		t.Fatalf("y = %v off screen", st.Y)
	}
	if x, _ := dotPos(s); x < (w-2)*2 {
		t.Fatalf("not drawn at right edge: dot %d", x)
	}
}

func TestStarfield_Interface(t *testing.T) {
	s := newScene(20, 10)
	if s.Interval() != dt {
		t.Fatal("interval")
	}
	s.Tick()
	_ = s.RGB(0, 0, noBox)
	_ = s.Glyph(0, 0, noBox)
}

func hasDot(s *Scene, dx, dy int) bool {
	rows := [4][2]int{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}
	g := s.canvas.Glyph(dx>>1, dy>>2)
	if dx < 0 || dy < 0 || g < 0x2800 || g > 0x28ff {
		return false
	}
	return int(g-0x2800)&rows[dy&3][dx&1] != 0
}

func TestStarfield_CometGlides(t *testing.T) {
	s := newScene(120, 40)
	quiet(s)
	const x0, y0, vx, vy = 5.0, 6.0, 15.0, 1.8
	s.sim.PlaceComet(starfieldsim.Comet{X: x0, Y: y0, VX: vx, VY: vy, Seed: 7})
	s.Step(0)
	for i := 1; i <= 100; i++ {
		s.Step(dt)
		ts := float64(i) * dt.Seconds()
		ix, iy := int(math.Floor((x0+vx*ts)*2)), int(math.Floor((y0+vy*ts)*4))
		if s.canvas.RGB(ix>>1, iy>>2) != coreCol {
			t.Fatalf("step %d: head cell not core coloured", i)
		}
		ok := false
		for d := -1; d <= 1; d++ {
			ok = ok || hasDot(s, ix+d, iy)
		}
		if !ok {
			t.Fatalf("step %d: no head dot within 1 of (%d,%d)", i, ix, iy)
		}
	}
}

func TestStarfield_CometTailWidensAndFades(t *testing.T) {
	s := newScene(200, 60)
	quiet(s)
	const hx, hy, vx, vy = 100.0, 20.0, 15.0, 1.8
	s.sim.PlaceComet(starfieldsim.Comet{X: hx, Y: hy, VX: vx, VY: vy, Seed: 3})
	s.Step(0)
	hx2, hy4 := int(hx*2), int(hy*4)
	slope := vy / vx
	_, h := s.sim.Size()
	type bin struct{ lo, hi int }
	spread := func(b bin) int {
		lo, hi := math.MaxInt, math.MinInt
		for dd := b.lo; dd <= b.hi; dd++ {
			for dy := range h * 4 {
				if hasDot(s, hx2-dd, dy) {
					r := dy - (hy4 - int(2*slope*float64(dd)))
					lo, hi = min(lo, r), max(hi, r)
				}
			}
		}
		if hi < lo {
			t.Fatalf("no tail dots in %v", b)
		}
		return hi - lo + 1
	}
	meanLum := func(b bin) float64 {
		sum, n := 0.0, 0
		for dd := b.lo; dd <= b.hi; dd++ {
			for dy := range h * 4 {
				if hasDot(s, hx2-dd, dy) {
					sum += lum(s.canvas.RGB((hx2-dd)>>1, dy>>2))
					n++
				}
			}
		}
		if n == 0 {
			t.Fatalf("no tail dots in %v", b)
		}
		return sum / float64(n)
	}
	near, mid, far := bin{6, 10}, bin{18, 26}, bin{32, 38}
	if sn, sf := spread(near), spread(far); sf < sn+1 {
		t.Fatalf("tail spread near %d, far %d: not widening", sn, sf)
	}
	ln, lm, lf := meanLum(near), meanLum(mid), meanLum(far)
	if !(ln > lm && lm > lf) {
		t.Fatalf("tail luminance not falling: %v %v %v", ln, lm, lf)
	}
	if ln >= lum(coreCol) {
		t.Fatal("tail not dimmer than head")
	}
}
