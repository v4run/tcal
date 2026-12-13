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

// Fallbacker is a Scene that can hand back a smooth scene continuing its own
// state, for when its frames cannot be sent.
type Fallbacker interface {
	Smooth() scene.Scene
}
