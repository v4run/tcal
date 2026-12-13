package container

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

// hopStep is a step at which, with seed (1, 2) on a 100x30 screen, the
// container is mid-hop (Lift() > 0); hopLater is 92 steps on.
const (
	hopStep  = 108
	hopLater = hopStep + 92
)

func TestGolden_Smooth(t *testing.T) {
	for _, tc := range []struct {
		name  string
		w, h  int
		box   scene.Box
		steps []int
		empty bool // the box leaves no room, so the scene hides whole
	}{
		{"container_100x30_low", 100, 30, scene.Box{X0: 20, X1: 60, Y0: 1, Y1: 23}, []int{hopStep, hopLater}, false},
		{"container_100x30_high", 100, 30, scene.Box{X0: 20, X1: 60, Y0: 1, Y1: 26}, []int{hopStep, hopLater}, true},
		{"container_80x24_empty", 80, 24, scene.Box{Y0: -1, Y1: -1}, []int{30, 300}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := New(tc.w, tc.h, rand.New(rand.NewPCG(1, 2)))
			var got strings.Builder
			blank := true
			n := 0
			for i, at := range tc.steps {
				for ; n < at; n++ {
					s.Step(33 * time.Millisecond)
				}
				if i == 0 && tc.w == 100 && s.Sim().Lift() <= 0 {
					t.Fatalf("not mid-hop at step %d", at)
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
