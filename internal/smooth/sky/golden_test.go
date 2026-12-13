package sky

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
		name         string
		w, h         int
		hour, minute int
		box          scene.Box
	}{
		{"sky_100x30_sunrise", 100, 30, 6, 30, box},
		{"sky_100x30_noon", 100, 30, 12, 0, box},
		{"sky_100x30_dusk", 100, 30, 18, 30, box},
		{"sky_100x30_night", 100, 30, 23, 0, box},
		{"sky_40x10_empty", 40, 10, 12, 0, scene.Box{Y0: -1, Y1: -1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := New(tc.w, tc.h, rand.New(rand.NewPCG(1, 2)))
			s.SetTime(time.Date(2026, 4, 23, tc.hour, tc.minute, 0, 0, time.Local), time.Time{})
			var got strings.Builder
			blank := true
			steps := 0
			for _, at := range []int{30, 300} {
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
