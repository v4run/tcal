package trees

import (
	"math"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
	smoothtrees "github.com/v4run/tcal/internal/smooth/trees"
	"github.com/v4run/tcal/internal/treesim"
)

// bday is the birthday the holiday tests celebrate.
var bday = events.MonthDay{Month: time.June, Day: 1}

// holidays are the holidays the trees celebrate.
var holidays = []events.Kind{events.NewYear, events.Diwali, events.Onam, events.Halloween, events.Birthday, events.Christmas}

// holidayAt returns a time inside k's 2026 occurrence, the birthday being
// bday.
func holidayAt(t *testing.T, k events.Kind) time.Time {
	t.Helper()
	for _, o := range events.Occurrences(2026, &bday) {
		if o.Kind == k {
			return o.Start.Add(time.Hour)
		}
	}
	t.Fatalf("no %v in 2026", k)
	return time.Time{}
}

// holidayScene returns a scene celebrating k, fitted to box and painted
// once onto c.
func holidayScene(t *testing.T, k events.Kind) (*Scene, *pixels.Canvas) {
	t.Helper()
	s := New(cols, rows, seed())
	s.EnableEvents(&bday)
	now := holidayAt(t, k)
	s.SetTime(now, now)
	c := canvas()
	s.Paint(c, box)
	if !s.sim.Celebrating(k) {
		t.Fatalf("not celebrating %v", k)
	}
	return s, c
}

// frame steps s by n frames and repaints c.
func frame(s *Scene, c *pixels.Canvas, n int) []byte {
	for range n {
		s.Step(dt)
	}
	c.Clear()
	s.Paint(c, box)
	return c.Export(nil, pixels.Mask{})
}

// cellLit reports whether any pixel of cell (x, y) has alpha.
func cellLit(img []byte, x, y int) bool {
	for py := y * cellH; py < (y+1)*cellH; py++ {
		for px := x * cellW; px < (x+1)*cellW; px++ {
			if img[(py*cols*cellW+px)*4+3] > 0 {
				return true
			}
		}
	}
	return false
}

// countIn counts the pixels in the pixel rectangle [x0,x1)×[y0,y1) whose
// colour passes ok.
func countIn(img []byte, x0, y0, x1, y1 float64, ok func(r, g, b, a byte) bool) int {
	n := 0
	for py := max(0, int(y0)); py < min(rows*cellH, int(math.Ceil(y1))); py++ {
		for px := max(0, int(x0)); px < min(cols*cellW, int(math.Ceil(x1))); px++ {
			i := (py*cols*cellW + px) * 4
			if ok(img[i], img[i+1], img[i+2], img[i+3]) {
				n++
			}
		}
	}
	return n
}

func TestPixelTrees_EveryHolidayPaints(t *testing.T) {
	for _, k := range holidays {
		s, c := holidayScene(t, k)
		img := frame(s, c, 40)
		if !s.Painting() {
			t.Errorf("%v: Painting() = false", k)
		}
		if n := lit(img, 0, cols*cellW); n == 0 {
			t.Errorf("%v: nothing painted", k)
		}
	}
}

// sscale is smooth trees' scale, to name the colours it draws.
func sscale(c scene.RGB, k float64) scene.RGB {
	f := func(x uint8) uint8 { return uint8(float64(x)*k + 0.5) }
	return scene.RGB{R: f(c.R), G: f(c.G), B: f(c.B)}
}

// shadeOf reports whether c is base scaled by some k in (0, 1], each
// channel to within tol, as twinkling bulbs are.
func shadeOf(c, base scene.RGB, tol float64) bool {
	ch := func(x scene.RGB) [3]float64 { return [3]float64{float64(x.R), float64(x.G), float64(x.B)} }
	cv, bv := ch(c), ch(base)
	k := (cv[0]*bv[0] + cv[1]*bv[1] + cv[2]*bv[2]) / (bv[0]*bv[0] + bv[1]*bv[1] + bv[2]*bv[2])
	if k <= 0 || k > 1.01 {
		return false
	}
	for i := range cv {
		if math.Abs(cv[i]-k*bv[i]) > tol {
			return false
		}
	}
	return true
}

// Colours smooth trees draws the holidays in, copied from its events.go.
var (
	smClay    = scene.RGB{R: 175, G: 100, B: 60}
	smFlame   = scene.RGB{R: 255, G: 195, B: 90}
	smTip     = scene.RGB{R: 255, G: 235, B: 160}
	smPookalm = []scene.RGB{
		{R: 90, G: 150, B: 70}, {R: 235, G: 200, B: 70}, {R: 235, G: 140, B: 50},
		{R: 210, G: 70, B: 60}, {R: 235, G: 230, B: 220}, {R: 160, G: 90, B: 170},
	}
	smFairy    = []scene.RGB{{R: 230, G: 80, B: 70}, {R: 110, G: 200, B: 110}, {R: 240, G: 200, B: 90}, {R: 110, G: 160, B: 235}}
	smStar     = scene.RGB{R: 250, G: 220, B: 120}
	smWire     = scene.RGB{R: 95, G: 100, B: 95}
	smPumpkin  = scene.RGB{R: 215, G: 120, B: 40}
	smStem     = scene.RGB{R: 95, G: 125, B: 60}
	smSpider   = scene.RGB{R: 135, G: 120, B: 150}
	smBalloons = []scene.RGB{{R: 225, G: 85, B: 85}, {R: 95, G: 150, B: 225}, {R: 235, G: 200, B: 80}}
	smString   = scene.RGB{R: 150, G: 150, B: 155}
	smSponge   = scene.RGB{R: 225, G: 170, B: 190}
	smIcing    = scene.RGB{R: 240, G: 235, B: 230}
	smCandle   = scene.RGB{R: 120, G: 170, B: 230}
	smFlake    = scene.RGB{R: 205, G: 210, B: 222}
)

// special reports whether smooth trees draws cell (x, y) in colour col for
// holiday k: its diyas, pookalam, pumpkin, spiders, bat, balloons and cake,
// lights, or anything but snow in the sky the New Year fireworks go off
// in.
func special(k events.Kind, sim *treesim.Sim, col scene.RGB, x, y int) bool {
	in := func(cs ...scene.RGB) bool {
		for _, c := range cs {
			if col == c {
				return true
			}
		}
		return false
	}
	lights := func() bool {
		for _, f := range smFairy {
			if shadeOf(col, f, 1.5) {
				return true
			}
		}
		return in(smWire)
	}
	switch k {
	case events.Diwali:
		return in(smClay, smFlame, smTip)
	case events.Onam:
		// The pookalam on the ground, not the petals falling around it.
		return in(smPookalm...) && y == rows-1 && math.Abs(float64(x)-sim.Pookalam()/2) <= 10
	case events.Halloween:
		_, light, _ := sim.Pumpkin()
		return in(sscale(smPumpkin, 0.7), sscale(smPumpkin, 0.85+0.15*light), smStem, smSpider, sim.BirdColor())
	case events.Birthday:
		return in(smBalloons...) || in(smString, smSponge, smIcing, smCandle, smFlame)
	case events.NewYear:
		return (y < box.Y0 && col != smFlake) || lights()
	case events.Christmas:
		return lights() || in(smStar)
	}
	return false
}

func TestPixelTrees_HolidayMatchesSmoothCells(t *testing.T) {
	for _, k := range holidays {
		s, c := holidayScene(t, k)
		br := smoothtrees.NewFrom(s.sim)
		checked := 0
		for f := range 12 {
			img := frame(s, c, 17)
			br.Render()
			for y := range rows {
				for x := range cols {
					if br.Glyph(x, y, box) == 0 || !special(k, s.sim, br.RGB(x, y, box), x, y) {
						continue
					}
					checked++
					if !cellLit(img, x, y) {
						t.Errorf("%v frame %d: smooth draws %v in cell %d,%d; pixel paints nothing there", k, f, br.RGB(x, y, box), x, y)
					}
				}
			}
		}
		if checked == 0 {
			t.Errorf("%v: smooth drew none of the holiday's colours", k)
		}
	}
}

func TestPixelTrees_HalloweenBat(t *testing.T) {
	s, c := holidayScene(t, events.Halloween)
	want := s.sim.BirdColor()
	checked, flying, hanging := 0, 0, 0
	for range 300 {
		img := frame(s, c, 3)
		b, ok := s.sim.Bird()
		if !ok {
			continue
		}
		x, y := s.batBody(s.painter(c), b)
		if s.lightAt(x, y) > 0 {
			continue // the lamp tints it
		}
		i := (int(y)*cols*cellW + int(x)) * 4
		got := scene.RGB{R: img[i], G: img[i+1], B: img[i+2]}
		if img[i+3] == 0 || !shadeOf(got, want, 8) {
			t.Fatalf("bat body at %v,%v (bird %+v) is %v alpha %d, want a shade of %v", x, y, b, got, img[i+3], want)
		}
		checked++
		if b.Flying {
			flying++
		} else {
			hanging++
		}
	}
	if flying == 0 || hanging == 0 {
		t.Fatalf("checked %d frames: %d flying, %d hanging; want both", checked, flying, hanging)
	}
}

// flameCore reports whether a pixel is the pale gold heart of a diya
// flame.
func flameCore(r, g, b, a byte) bool { return a > 60 && r > 240 && g > 205 && b > 130 }

// orange reports whether a pixel is the pumpkin's orange.
func orange(r, g, b, a byte) bool {
	return a > 60 && r > 150 && g > 90 && g < 160 && b < 90 && int(r)-int(b) > 100
}

func TestPixelTrees_HolidaySwitchClears(t *testing.T) {
	s, c := holidayScene(t, events.Diwali)
	img := frame(s, c, 20)
	diyas := s.sim.Diyas()
	if len(diyas) == 0 {
		t.Fatal("no diyas")
	}
	kx, ky := float64(cellW)/2, float64(cellH)/4
	flames := func(img []byte) int {
		n := 0
		for _, d := range diyas {
			fx := (math.Floor(d.X) + 1) * kx
			n += countIn(img, fx-2*kx, (d.Y-4)*ky, fx+2*kx, (d.Y+1)*ky, flameCore)
		}
		return n
	}
	if flames(img) == 0 {
		t.Fatal("no diya flames at Diwali")
	}

	now := holidayAt(t, events.Halloween)
	s.SetTime(now, now)
	img = frame(s, c, 20)
	if !s.sim.Celebrating(events.Halloween) {
		t.Fatal("not celebrating Halloween")
	}
	if n := flames(img); n != 0 {
		t.Errorf("%d diya flame pixels after leaving Diwali", n)
	}
	px, _, ok := s.sim.Pumpkin()
	if !ok {
		t.Fatal("no pumpkin")
	}
	g := s.sim.Ground()
	pumpkin := func(img []byte) int {
		return countIn(img, (px-4)*kx, (g-8)*ky, (px+5)*kx, (g+1)*ky, orange)
	}
	if n := pumpkin(img); n < 50 {
		t.Fatalf("%d pumpkin pixels at Halloween, want many", n)
	}

	now = holidayAt(t, events.Christmas)
	s.SetTime(now, now)
	img = frame(s, c, 20)
	if n := pumpkin(img); n > 5 {
		t.Errorf("%d pumpkin pixels after leaving Halloween", n)
	}
}
