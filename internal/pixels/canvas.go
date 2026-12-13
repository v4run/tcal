// Package pixels is a premultiplied-RGBA canvas that pixel backgrounds paint
// into. The result is exported as straight-alpha bytes for the terminal's
// graphics protocol. All coordinates are in pixels, with pixel (x, y) centred
// at (x+0.5, y+0.5).
package pixels

import (
	"math"

	"github.com/v4run/tcal/internal/scene"
)

// MaxAlpha is the opacity a fully covered pixel has once exported, so the
// terminal's own background always shows through.
const MaxAlpha = 0.75

// Canvas is a premultiplied float32 RGBA image.
type Canvas struct {
	w, h   int
	cw, ch float64
	pix    []float32 // r, g, b, a per pixel, premultiplied
}

// Mask is a per-cell opacity multiplier, row-major. A nil A means 1 everywhere.
type Mask struct {
	Cols, Rows int
	A          []float32
}

// Reset resizes the canvas to cols×rows cells of cellW×cellH pixels and
// clears it. Negative sizes clamp to 0.
func (c *Canvas) Reset(cols, rows int, cellW, cellH float64) {
	c.cw, c.ch = math.Max(cellW, 0), math.Max(cellH, 0)
	c.w = int(math.Round(float64(max(cols, 0)) * c.cw))
	c.h = int(math.Round(float64(max(rows, 0)) * c.ch))
	n := c.w * c.h * 4
	if cap(c.pix) < n {
		c.pix = make([]float32, n)
	} else {
		c.pix = c.pix[:n]
	}
	c.Clear()
}

// Size returns the canvas size in pixels.
func (c *Canvas) Size() (w, h int) { return c.w, c.h }

// Cell returns the size of one cell in pixels.
func (c *Canvas) Cell() (cw, ch float64) { return c.cw, c.ch }

// Clear makes every pixel transparent.
func (c *Canvas) Clear() { clear(c.pix) }

func clamp01(v float64) float64 { return math.Min(math.Max(v, 0), 1) }

// over composites col at opacity a over pixel i.
func (c *Canvas) over(i int, col scene.RGB, a float64) {
	if a <= 0 {
		return
	}
	p, k := c.pix[i:i+4:i+4], float32(a)
	inv := 1 - k
	p[0] = float32(col.R)/255*k + p[0]*inv
	p[1] = float32(col.G)/255*k + p[1]*inv
	p[2] = float32(col.B)/255*k + p[2]*inv
	p[3] = k + p[3]*inv
}

// bounds clamps the box [x0,x1]×[y0,y1] to pixel indices.
func (c *Canvas) bounds(x0, y0, x1, y1 float64) (ix0, iy0, ix1, iy1 int) {
	ix0 = max(int(math.Floor(x0)), 0)
	iy0 = max(int(math.Floor(y0)), 0)
	ix1 = min(int(math.Ceil(x1)), c.w)
	iy1 = min(int(math.Ceil(y1)), c.h)
	return
}

// fill calls cov for every pixel centre in the box and composites col over
// the pixel with opacity a*cov.
func (c *Canvas) fill(x0, y0, x1, y1 float64, col scene.RGB, a float64, cov func(px, py float64) float64) {
	ix0, iy0, ix1, iy1 := c.bounds(x0, y0, x1, y1)
	for y := iy0; y < iy1; y++ {
		for x := ix0; x < ix1; x++ {
			if k := cov(float64(x)+0.5, float64(y)+0.5); k > 0 {
				c.over((y*c.w+x)*4, col, a*k)
			}
		}
	}
}

// Disc draws a filled circle of radius r.
func (c *Canvas) Disc(x, y, r float64, col scene.RGB, a float64) {
	c.Line(x, y, x, y, r, col, a)
}

// Line draws a round-capped segment of radius r.
func (c *Canvas) Line(x0, y0, x1, y1, r float64, col scene.RGB, a float64) {
	m := r + 1
	c.fill(math.Min(x0, x1)-m, math.Min(y0, y1)-m, math.Max(x0, x1)+m, math.Max(y0, y1)+m, col, a,
		func(px, py float64) float64 {
			return clamp01(r + 0.5 - segDist(px, py, x0, y0, x1, y1))
		})
}

func segDist(px, py, x0, y0, x1, y1 float64) float64 {
	dx, dy := x1-x0, y1-y0
	t := 0.0
	if l2 := dx*dx + dy*dy; l2 > 0 {
		t = clamp01(((px-x0)*dx + (py-y0)*dy) / l2)
	}
	return math.Hypot(px-x0-t*dx, py-y0-t*dy)
}

// ellipseNorm returns the normalised radius (1 on the edge) of (px, py) in an
// ellipse centred at (x, y) rotated by angle, and the gradient of that
// radius in pixels, used to turn it into an approximate signed distance.
func ellipseNorm(px, py, x, y, rx, ry, sin, cos float64) (d, grad float64) {
	dx, dy := px-x, py-y
	u, v := dx*cos+dy*sin, -dx*sin+dy*cos
	u, v = u/rx, v/ry
	d = math.Hypot(u, v)
	if d == 0 {
		return 0, 1 / math.Min(rx, ry)
	}
	return d, math.Hypot(u/rx, v/ry) / d
}

// Ellipse draws a filled ellipse with radii rx, ry rotated by angle radians.
func (c *Canvas) Ellipse(x, y, rx, ry, angle float64, col scene.RGB, a float64) {
	if rx <= 0 || ry <= 0 {
		return
	}
	sin, cos := math.Sincos(angle)
	m := math.Max(rx, ry) + 1
	c.fill(x-m, y-m, x+m, y+m, col, a, func(px, py float64) float64 {
		d, g := ellipseNorm(px, py, x, y, rx, ry, sin, cos)
		return clamp01((1-d)/g + 0.5)
	})
}

// Polygon draws a filled polygon, anti-aliased by the signed distance to its
// nearest edge.
func (c *Canvas) Polygon(pts [][2]float64, col scene.RGB, a float64) {
	if len(pts) < 3 {
		return
	}
	x0, y0, x1, y1 := pts[0][0], pts[0][1], pts[0][0], pts[0][1]
	for _, p := range pts[1:] {
		x0, x1 = math.Min(x0, p[0]), math.Max(x1, p[0])
		y0, y1 = math.Min(y0, p[1]), math.Max(y1, p[1])
	}
	c.fill(x0-1, y0-1, x1+1, y1+1, col, a, func(px, py float64) float64 {
		dist, inside := math.Inf(1), false
		for i, p := range pts {
			q := pts[(i+1)%len(pts)]
			dist = math.Min(dist, segDist(px, py, p[0], p[1], q[0], q[1]))
			if (p[1] > py) != (q[1] > py) && px < p[0]+(py-p[1])*(q[0]-p[0])/(q[1]-p[1]) {
				inside = !inside
			}
		}
		if !inside {
			dist = -dist
		}
		return clamp01(dist + 0.5)
	})
}

// Glow adds a soft elliptical light with a (1-d)² falloff, d being the
// normalised distance from the centre. Unlike the shapes it is additive, so
// overlapping glows brighten.
func (c *Canvas) Glow(x, y, rx, ry float64, col scene.RGB, a float64) {
	if rx <= 0 || ry <= 0 {
		return
	}
	ix0, iy0, ix1, iy1 := c.bounds(x-rx, y-ry, x+rx, y+ry)
	for py := iy0; py < iy1; py++ {
		for px := ix0; px < ix1; px++ {
			d := math.Hypot((float64(px)+0.5-x)/rx, (float64(py)+0.5-y)/ry)
			if d >= 1 {
				continue
			}
			w := a * (1 - d) * (1 - d)
			p := c.pix[(py*c.w+px)*4:][:4:4]
			k := float32(w)
			p[0] += float32(col.R) / 255 * k
			p[1] += float32(col.G) / 255 * k
			p[2] += float32(col.B) / 255 * k
			p[3] += k * (1 - p[3])
		}
	}
}

// Export writes the canvas as straight-alpha RGBA into dst (reusing its
// capacity) and returns it. Each pixel's alpha is scaled by MaxAlpha and by
// the mask value of the cell it lies in.
func (c *Canvas) Export(dst []byte, m Mask) []byte {
	n := c.w * c.h * 4
	if cap(dst) < n {
		dst = make([]byte, n)
	}
	dst = dst[:n]
	for y := 0; y < c.h; y++ {
		cy := int(float64(y) / c.ch)
		for x := 0; x < c.w; x++ {
			i := (y*c.w + x) * 4
			p, o := c.pix[i:i+4:i+4], dst[i:i+4:i+4]
			al := p[3]
			if al <= 0 {
				o[0], o[1], o[2], o[3] = 0, 0, 0, 0
				continue
			}
			mk := float32(1)
			if m.A != nil {
				cx := int(float64(x) / c.cw)
				if cx < m.Cols && cy < m.Rows {
					mk = m.A[cy*m.Cols+cx]
				} else {
					mk = 0
				}
			}
			for k := 0; k < 3; k++ {
				o[k] = toByte(p[k] / al)
			}
			o[3] = toByte(min(al, 1) * MaxAlpha * mk)
		}
	}
	return dst
}

func toByte(v float32) byte {
	return byte(math.Round(float64(min(max(v, 0), 1)) * 255))
}
