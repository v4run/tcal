package train

import (
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/golden"
	"github.com/v4run/tcal/internal/scene"
	"github.com/v4run/tcal/internal/scenetest"
)

// passStep is the first step at which, with seed (1, 2) on a 100x30 screen,
// a train is Passing (just off the right edge); passLater is 150 steps on,
// when the train is on screen with smoke.
const (
	passStep  = 62
	passLater = passStep + 150
)

func TestGolden_Smooth(t *testing.T) {
	for _, tc := range []struct {
		name  string
		w, h  int
		box   scene.Box
		steps []int
		empty bool // the box leaves no room, so the scene hides whole
	}{
		{"train_100x30_low", 100, 30, scene.Box{X0: 35, X1: 65, Y0: 4, Y1: 20}, []int{passStep, passLater}, false},
		{"train_100x30_high", 100, 30, scene.Box{X0: 35, X1: 65, Y0: 4, Y1: 26}, []int{passStep, passLater}, true},
		{"train_80x24_empty", 80, 24, scene.Box{Y0: -1, Y1: -1}, []int{30, 300}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := New(tc.w, tc.h, rand.New(rand.NewPCG(1, 2)))
			var got strings.Builder
			blank := true
			n := 0
			for _, at := range tc.steps {
				for ; n < at; n++ {
					s.Step(33 * time.Millisecond)
				}
				f := scenetest.Dump(s, tc.w, tc.h, tc.box)
				if strings.Trim(f, ".\n ") != "" {
					blank = false
				}
				got.WriteString("--- t=" + strconv.Itoa(at) + " ---\n" + f)
			}
			if tc.empty != blank {
				t.Fatalf("every frame empty = %v, want %v", blank, tc.empty)
			}
			golden.Assert(t, "testdata/"+tc.name+".golden", got.String())
		})
	}
}
