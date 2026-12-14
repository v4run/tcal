package starfield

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

// 1200 is mid-comet (the first comet flies at steps ~900-1500).
func TestGolden_Smooth(t *testing.T) {
	for _, tc := range []struct {
		name string
		w, h int
		box  scene.Box
	}{
		{"starfield_100x30_box", 100, 30, scene.Box{X0: 35, X1: 65, Y0: 4, Y1: 20}},
		{"starfield_80x24_empty", 80, 24, scene.Box{Y0: -1, Y1: -1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := New(tc.w, tc.h, rand.New(rand.NewPCG(1, 2)))
			var got strings.Builder
			blank := true
			steps := 0
			for _, at := range []int{30, 300, 1200, 1800} {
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
