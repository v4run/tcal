package trees

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/golden"
	"github.com/v4run/tcal/internal/scene"
)

// frameDump renders the canvas one line per row: each cell is its glyph and
// #rrggbb, or "." when empty.
func frameDump(s *Scene) string {
	w, h := s.canvas.Size()
	var b strings.Builder
	for y := range h {
		for x := range w {
			if x > 0 {
				b.WriteByte(' ')
			}
			g := s.canvas.Glyph(x, y)
			if g == 0 {
				b.WriteByte('.')
				continue
			}
			c := s.canvas.RGB(x, y)
			fmt.Fprintf(&b, "%c#%02x%02x%02x", g, c.R, c.G, c.B)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func TestGolden_Smooth(t *testing.T) {
	bday := &events.MonthDay{Month: time.June, Day: 1}
	date := func(m time.Month, d int) time.Time {
		return time.Date(2026, m, d, 12, 0, 0, 0, time.Local)
	}
	big := scene.Box{X0: 35, X1: 65, Y0: 4, Y1: 20}
	empty := scene.Box{Y0: -1, Y1: -1}
	for _, tc := range []struct {
		name    string
		w, h    int
		box     scene.Box
		now     time.Time
		holiday bool
	}{
		{"smooth_100x30_winter", 100, 30, big, date(time.January, 15), false},
		{"smooth_100x30_spring", 100, 30, big, date(time.April, 15), false},
		{"smooth_100x30_summer", 100, 30, big, date(time.July, 15), false},
		{"smooth_100x30_autumn", 100, 30, big, date(time.October, 15), false},
		{"smooth_100x30_christmas", 100, 30, big, during(t, events.Christmas, bday), true},
		{"smooth_100x30_newyear", 100, 30, big, during(t, events.NewYear, bday), true},
		{"smooth_100x30_diwali", 100, 30, big, during(t, events.Diwali, bday), true},
		{"smooth_100x30_onam", 100, 30, big, during(t, events.Onam, bday), true},
		{"smooth_100x30_halloween", 100, 30, big, during(t, events.Halloween, bday), true},
		{"smooth_100x30_birthday", 100, 30, big, time.Date(2026, time.June, 1, 12, 0, 0, 0, time.Local), true},
		{"smooth_80x24_winter", 80, 24, empty, date(time.January, 15), false},
		{"smooth_80x24_autumn", 80, 24, empty, date(time.October, 15), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := New(tc.w, tc.h, rand.New(rand.NewPCG(1, 2)))
			if tc.holiday {
				s.EnableEvents(bday)
			}
			s.SetTime(tc.now, tc.now)
			s.Glyph(0, 0, tc.box)
			stepN := func(n int) {
				for range n {
					s.Step(33 * time.Millisecond)
				}
				s.Glyph(0, 0, tc.box)
			}
			stepN(150)
			mid := frameDump(s)
			stepN(150)
			end := frameDump(s)
			for _, f := range []string{mid, end} {
				if strings.Trim(f, ".\n ") == "" {
					t.Fatal("frame is empty")
				}
			}
			got := "--- t=150 ---\n" + mid + "--- t=300 ---\n" + end
			golden.Assert(t, "testdata/"+tc.name+".golden", got)
		})
	}
}
