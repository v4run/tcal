package eventart

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/scene"
)

// Bursts reflects Step: a burst appears after launch, expands to its full
// radius, then fades and is removed.
func TestBursts_Lifecycle(t *testing.T) {
	col := scene.RGB{R: 200, G: 100, B: 50}
	f := NewFireworksColors(rand.New(rand.NewPCG(3, 4)), 2, col)
	f.Resize(40, 8)
	const dt = 20 * time.Millisecond
	for range 100 {
		if len(f.Bursts()) > 0 {
			break
		}
		f.Step(dt, 1000)
	}
	bs := f.Bursts()
	if len(bs) != 1 {
		t.Fatalf("bursts after launching = %d, want 1", len(bs))
	}
	b := bs[0]
	if b.Col != col || b.R <= 0 || b.R > 2 || b.Grow != 0 || b.Fade != 0 || !b.Flash {
		t.Fatalf("new burst = %+v, want colour %v, radius in (0, 2], no growth or fade, flashing", b, col)
	}
	if b.Sparks != 12 && b.Sparks != 16 {
		t.Errorf("sparks = %d, want 12 or 16", b.Sparks)
	}
	// Step with no launches from here on and follow the first burst.
	prevGrow, prevFade, prevDroop := b.Grow, b.Fade, b.Droop
	grown, faded := false, false
	for range 200 {
		f.Step(dt, 0)
		bs = f.Bursts()
		if len(bs) == 0 {
			break
		}
		b = bs[0]
		if b.Grow < prevGrow || b.Fade < prevFade || b.Droop < prevDroop {
			t.Fatalf("burst went backwards: %+v after grow %v fade %v droop %v", b, prevGrow, prevFade, prevDroop)
		}
		if b.Fade > 0 && b.Grow != 1 {
			t.Fatalf("burst fading before fully grown: %+v", b)
		}
		if b.Grow > 1 || b.Fade > 1 {
			t.Fatalf("phase out of range: %+v", b)
		}
		grown = grown || b.Grow == 1
		faded = faded || b.Fade > 0.9
		prevGrow, prevFade, prevDroop = b.Grow, b.Fade, b.Droop
	}
	if len(f.Bursts()) != 0 {
		t.Fatalf("burst never removed: %+v", f.Bursts())
	}
	if !grown || !faded {
		t.Errorf("grown %v, faded %v; want both before removal", grown, faded)
	}
}

// The view carries what draw reads: radius fraction, droop and flash agree
// with the simulation's own ease, droop and flash timing.
func TestBursts_MatchesDraw(t *testing.T) {
	f := NewFireworksColors(rand.New(rand.NewPCG(1, 2)), 2, scene.RGB{R: 1})
	f.Resize(40, 8)
	fw := f.fw
	fw.bursts = []burst{{x: 20, y: 3, r: 1.8, spin: 0.7, col: fw.cols[0]}}
	for _, age := range []time.Duration{0, 50 * time.Millisecond, 200 * time.Millisecond, fw.grow, fw.grow + fw.fade/2} {
		fw.bursts[0].age = age
		b := f.Bursts()[0]
		want := Burst{X: 20, Y: 3, R: 1.8, Spin: 0.7, Col: fw.cols[0], Grow: fw.ease(age), Droop: fw.droop(age), Sparks: 16, Flash: age < fwFlash}
		if age > fw.grow {
			want.Fade = float64(age-fw.grow) / float64(fw.fade)
		}
		if b != want {
			t.Errorf("age %v: burst %+v, want %+v", age, b, want)
		}
	}
}

// The exported palettes are the smooth arts' own colours, as copies.
func TestFireworks_Palettes(t *testing.T) {
	if len(NewYearCols) != len(nyCols) || len(DiwaliCols) != len(diwaliCols) {
		t.Fatal("palette lengths differ")
	}
	for i := range nyCols {
		if NewYearCols[i] != nyCols[i] {
			t.Errorf("NewYearCols[%d] = %v, want %v", i, NewYearCols[i], nyCols[i])
		}
	}
	for i := range diwaliCols {
		if DiwaliCols[i] != diwaliCols[i] {
			t.Errorf("DiwaliCols[%d] = %v, want %v", i, DiwaliCols[i], diwaliCols[i])
		}
	}
	if &NewYearCols[0] == &nyCols[0] || &DiwaliCols[0] == &diwaliCols[0] {
		t.Error("exported palettes share the smooth arts' backing arrays")
	}
}
