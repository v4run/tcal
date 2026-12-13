package aquarium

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

func TestGolden_Smooth(t *testing.T) {
	box := scene.Box{X0: 35, X1: 65, Y0: 4, Y1: 20}
	for _, tc := range []struct {
		name string
		w, h int
		box  scene.Box
	}{
		// By t=300 two of this tank's four fish have turned from their start.
		{"aquarium_100x30_box", 100, 30, box},
		{"aquarium_80x24_empty", 80, 24, scene.Box{Y0: -1, Y1: -1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := New(tc.w, tc.h, rand.New(rand.NewPCG(1, 2)))
			var got strings.Builder
			blank := true
			steps := 0
			for _, at := range []int{30, 300, 900} {
				for ; steps < at; steps++ {
					s.Step(33 * time.Millisecond)
				}
				f := scenetest.Dump(s, tc.w, tc.h, tc.box)
				if strings.Trim(f, ".\n ") != "" {
					blank = false
				}
				got.WriteString("--- t=" + strconv.Itoa(at) + " ---\n" + f)
			}
			if blank {
				t.Fatal("every frame is empty")
			}
			golden.Assert(t, "testdata/"+tc.name+".golden", got.String())
		})
	}
}
