// Package scenetest holds helpers shared by scene tests.
package scenetest

import (
	"fmt"
	"strings"

	"github.com/v4run/tcal/internal/scene"
)

// Dump renders every cell of sc through Glyph (and RGB when sc is
// scene.TrueColored) as one line per row. An empty cell is ".", any other is
// "<glyph>#rrggbb" ("#000000" when the scene has no RGB). Cells are separated
// by spaces.
func Dump(sc scene.Scene, w, h int, b scene.Box) string {
	tc, _ := sc.(scene.TrueColored)
	var sb strings.Builder
	for y := range h {
		for x := range w {
			if x > 0 {
				sb.WriteByte(' ')
			}
			g := sc.Glyph(x, y, b)
			if g == 0 {
				sb.WriteByte('.')
				continue
			}
			var c scene.RGB
			if tc != nil {
				c = tc.RGB(x, y, b)
			}
			fmt.Fprintf(&sb, "%c#%02x%02x%02x", g, c.R, c.G, c.B)
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}
