package tui

import (
	"bytes"
	"errors"
	"math/rand/v2"
	"strings"

	"github.com/v4run/tcal/internal/kitty"
	pxaquarium "github.com/v4run/tcal/internal/pixel/aquarium"
	pxcoast "github.com/v4run/tcal/internal/pixel/coast"
	pxcontainer "github.com/v4run/tcal/internal/pixel/container"
	pxflow "github.com/v4run/tcal/internal/pixel/flow"
	pxharbor "github.com/v4run/tcal/internal/pixel/harbor"
	pxhourglass "github.com/v4run/tcal/internal/pixel/hourglass"
	pxlava "github.com/v4run/tcal/internal/pixel/lava"
	pxrain "github.com/v4run/tcal/internal/pixel/rain"
	pxseasons "github.com/v4run/tcal/internal/pixel/seasons"
	pxsky "github.com/v4run/tcal/internal/pixel/sky"
	pxstarfield "github.com/v4run/tcal/internal/pixel/starfield"
	pxtrain "github.com/v4run/tcal/internal/pixel/train"
	pxtrees "github.com/v4run/tcal/internal/pixel/trees"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
)

// pixelBackgrounds holds the pixel style's constructors. A name missing here
// falls back to its smooth constructor, then to its classic one.
var pixelBackgrounds = map[string]func(w, h int, rng *rand.Rand, o BackgroundOptions) scene.Scene{
	"aquarium": func(w, h int, rng *rand.Rand, _ BackgroundOptions) scene.Scene {
		return pxaquarium.New(w, h, rng)
	},
	"coast": func(w, h int, rng *rand.Rand, o BackgroundOptions) scene.Scene {
		s := pxcoast.New(w, h, rng)
		if o.Events {
			s.EnableEvents(o.Birthday)
		}
		return s
	},
	"container": func(w, h int, rng *rand.Rand, _ BackgroundOptions) scene.Scene {
		return pxcontainer.New(w, h, rng)
	},
	"flow": func(w, h int, rng *rand.Rand, _ BackgroundOptions) scene.Scene {
		return pxflow.New(w, h, rng)
	},
	"harbor": func(w, h int, rng *rand.Rand, _ BackgroundOptions) scene.Scene {
		return pxharbor.New(w, h, rng)
	},
	"hourglass": func(w, h int, rng *rand.Rand, _ BackgroundOptions) scene.Scene {
		return pxhourglass.New(w, h, rng)
	},
	"lava": func(w, h int, rng *rand.Rand, _ BackgroundOptions) scene.Scene {
		return pxlava.New(w, h, rng)
	},
	"rain": func(w, h int, rng *rand.Rand, _ BackgroundOptions) scene.Scene {
		return pxrain.New(w, h, rng)
	},
	"seasons": func(w, h int, rng *rand.Rand, o BackgroundOptions) scene.Scene {
		s := pxseasons.New(w, h, rng)
		if o.Events {
			s.EnableEvents(o.Birthday)
		}
		return s
	},
	"sky": func(w, h int, rng *rand.Rand, _ BackgroundOptions) scene.Scene {
		return pxsky.New(w, h, rng)
	},
	"starfield": func(w, h int, rng *rand.Rand, _ BackgroundOptions) scene.Scene {
		return pxstarfield.New(w, h, rng)
	},
	"train": func(w, h int, rng *rand.Rand, _ BackgroundOptions) scene.Scene {
		return pxtrain.New(w, h, rng)
	},
	"trees": func(w, h int, rng *rand.Rand, o BackgroundOptions) scene.Scene {
		s := pxtrees.New(w, h, rng)
		if o.Events {
			s.EnableEvents(o.Birthday)
		}
		return s
	},
}

// PixelOptions configures how pixel backgrounds reach the terminal.
type PixelOptions struct {
	// PPC is the image's resolution in pixels per cell column.
	PPC int
	// Tmux sends frames as tmux passthrough, placed by Unicode placeholder
	// cells in the view.
	Tmux bool
	// CellSize returns the terminal cell size in pixels; (0, 0) means
	// unknown, and cells are taken to be twice as tall as wide.
	CellSize func() (w, h float64)
}

// frameFn is kitty.Frame; tests replace it to simulate oversized frames.
var frameFn = kitty.Frame

// maxSkips is how many frames in a row may be too large for tmux before the
// background falls back to the smooth style.
const maxSkips = 30

// pixelState is the pixel pipeline's state. Models copied from one another
// share it, like frameCache.
type pixelState struct {
	out  GraphicsWriter
	opts PixelOptions

	canvas pixels.Canvas
	pix    []byte       // exported RGBA, reused
	cmds   bytes.Buffer // kitty commands, reused

	cols, rows int     // the canvas's size in cells
	cw, ch     float64 // and of a cell in pixels

	// The box and mask are recomputed only when key changes; fits says the
	// frame was w×h, so overlay draws a background over it.
	key  maskKey
	fits bool
	box  scene.Box
	mask pixels.Mask

	sent  bool // an image is on screen
	skips int  // consecutive frames too large to send
}

// maskKey is everything the mask is computed from.
type maskKey struct {
	frame        string
	w, h, behind int
}

// WithPixel sends the background as kitty graphics frames written to w,
// when it is a pixel scene; otherwise it does nothing. Call it after
// WithBackground.
func (m Model) WithPixel(w GraphicsWriter, o PixelOptions) Model {
	if _, ok := m.bg.(pixels.Scene); ok && w != nil {
		m.px = &pixelState{out: w, opts: o}
	}
	return m
}

// placeholders reports whether the view draws tmux placeholder cells for
// the image instead of background glyphs.
func (m Model) placeholders() bool {
	if m.px == nil || !m.px.opts.Tmux {
		return false
	}
	ps, ok := m.bg.(pixels.Scene)
	return ok && ps.Painting()
}

// deleteImage removes the image from the screen, if one is there.
func (px *pixelState) deleteImage() {
	if px.sent {
		px.writeDelete()
	}
}

func (px *pixelState) writeDelete() {
	px.cmds.Reset()
	kitty.Delete(&px.cmds)
	if f, err := frameFn(px.cmds.Bytes(), px.opts.Tmux); err == nil {
		_ = px.out.WriteGraphics(f)
	}
	px.sent = false
}

// cellSize is the size of one image cell in pixels: PPC wide, and as tall as
// the terminal's cells are in proportion.
func (px *pixelState) cellSize() (cw, ch float64) {
	tw, th := 1.0, 2.0
	if px.opts.CellSize != nil {
		if w, h := px.opts.CellSize(); w > 0 && h > 0 {
			tw, th = w, h
		}
	}
	cw = float64(max(px.opts.PPC, 1))
	return cw, cw * th / tw
}

// pixelFrame paints the background and sends it to the terminal as one
// graphics frame. It runs after every background step.
func (m Model) pixelFrame() Model {
	px := m.px
	if px == nil {
		return m
	}
	ps, ok := m.bg.(pixels.Scene)
	w, h := m.state.Width, m.state.Height
	if !ok || w <= 0 || h <= 0 {
		return m
	}
	if !ps.Painting() {
		px.deleteImage()
		return m
	}

	if !px.updateMask(m.calendarFrame(), w, h, m.bgBehind) {
		// overlay draws no background over such a frame either.
		px.deleteImage()
		return m
	}
	if cw, ch := px.cellSize(); w != px.cols || h != px.rows || cw != px.cw || ch != px.ch {
		px.canvas.Reset(w, h, cw, ch)
		px.cols, px.rows, px.cw, px.ch = w, h, cw, ch
	}
	px.canvas.Clear()
	ps.Paint(&px.canvas, px.box)
	px.pix = px.canvas.Export(px.pix, px.mask)

	px.cmds.Reset()
	iw, ih := px.canvas.Size()
	kitty.Transmit(&px.cmds, px.pix, iw, ih, kitty.Placement{Cols: w, Rows: h, Virtual: px.opts.Tmux})
	f, err := frameFn(px.cmds.Bytes(), px.opts.Tmux)
	if errors.Is(err, kitty.ErrTooLarge) {
		if px.skips++; px.skips >= maxSkips {
			return m.pixelFallback()
		}
		return m
	}
	px.skips = 0
	_ = px.out.WriteGraphics(f)
	px.sent = true
	return m
}

// pixelFallback replaces a background whose frames are too large to send
// with its smooth form and stops sending frames. A scene that can continue
// itself does; otherwise the smooth style of the same background starts.
func (m Model) pixelFallback() Model {
	m.px.writeDelete()
	m.px = nil
	if f, ok := m.bg.(pixels.Fallbacker); ok {
		m.bg = f.Smooth()
	} else {
		o := m.bgOpts
		o.Style = StyleSmooth
		m.bg = newScene(m.bgName, m.state.Width, m.state.Height, o, m.state.Now.Add(m.bgOffset))
	}
	m.syncClock()
	return m
}

// updateMask recomputes the box and the mask when the calendar frame, the
// size or the opacity behind it has changed, and reports whether the frame
// is w×h. The mask hides the image inside the box, except that outside
// tmux, with behind set, blank cells show it at that opacity.
func (px *pixelState) updateMask(frame string, w, h, behind int) bool {
	k := maskKey{frame: frame, w: w, h: h, behind: behind}
	if px.mask.A != nil && px.key == k {
		return px.fits
	}
	px.key = k
	lines, fits := fitLines(frame, w, h)
	px.fits = fits
	if !fits {
		return false
	}
	px.box = calendarBox(lines, w)
	b := px.box
	n := w * h
	if cap(px.mask.A) < n {
		px.mask.A = make([]float32, n)
	}
	a := px.mask.A[:n]
	for i := range a {
		a[i] = 1
	}
	px.mask = pixels.Mask{Cols: w, Rows: h, A: a}
	open := float32(0)
	if !px.opts.Tmux {
		open = float32(behind) / 100
	}
	for y := max(b.Y0, 0); y <= min(b.Y1, h-1); y++ {
		row := a[y*w : (y+1)*w]
		for x := b.X0; x < b.X1; x++ {
			row[x] = 0
		}
		if open == 0 {
			continue
		}
		ln := lines[y]
		for i, blank := range blankCells(ln[b.X0 : len(ln)-(w-b.X1)]) {
			if blank && b.X0+i < b.X1 {
				row[b.X0+i] = open
			}
		}
	}
	return true
}

// placeholderCells writes the tmux placeholder cells for row y, columns
// [from, to) of the image. It has cells' signature so overlay can use
// either.
func placeholderCells(_ scene.Scene, y, from, to int, _ scene.Box, _ bgPaint) string {
	if from >= to {
		return ""
	}
	var sb strings.Builder
	kitty.Placeholders(&sb, y, from, to-from)
	return sb.String()
}
