package hourglass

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
		second       int
		checkpoints  []int
		box          scene.Box
	}{
		{"hourglass_100x30_early", 100, 30, 14, 5, 0, []int{30, 300}, box},
		// 600 steps is 19.8 s, so this runs from 14:59:50 past 15:00:00.
		{"hourglass_100x30_late", 100, 30, 14, 59, 50, []int{30, 600}, box},
		{"hourglass_80x24_empty", 80, 24, 14, 30, 0, []int{30, 300}, scene.Box{Y0: -1, Y1: -1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := New(tc.w, tc.h, rand.New(rand.NewPCG(1, 2)))
			start := time.Date(2026, 4, 23, tc.hour, tc.minute, tc.second, 0, time.Local)
			s.SetTime(start, time.Time{})
			var got strings.Builder
			blank := true
			steps := 0
			for _, at := range tc.checkpoints {
				for ; steps < at; steps++ {
					s.Step(33 * time.Millisecond)
					// The clock advances with the animation, so the late
					// case crosses the hour and the pile empties.
					s.SetTime(start.Add(time.Duration(steps+1)*33*time.Millisecond), time.Time{})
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
