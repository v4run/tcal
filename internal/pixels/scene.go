package pixels

import "github.com/v4run/tcal/internal/scene"

// Scene is a background that paints pixels instead of (or before) glyphs.
type Scene interface {
	scene.Scene // Glyph returns 0 while Painting
	// Paint draws the current frame onto c. b is the calendar's box in cells.
	Paint(c *Canvas, b scene.Box)
	// Painting reports whether the scene is drawing pixels; false while it
	// hands off to glyphs.
	Painting() bool
}
