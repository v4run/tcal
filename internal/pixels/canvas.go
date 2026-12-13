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
	rows   int
	cw, ch float64
	pix    []float32 // r, g, b, a per pixel, premultiplied

	// Every pixel outside [lo[y], hi[y]) in row y is transparent, so Clear
	// and Export skip it.
	lo, hi []int
	// Pixel column x overlaps cell columns cellX0[x] to cellX1[x]; they
	// differ only when a cell boundary falls inside the pixel.
	cellX0, cellX1 []int
	// mrow is Export's scratch row for pixel rows that straddle two cell
	// rows.
	mrow []float32
	// near and cross are Polygon's scratch lists, for one row, of the
	// ranges of pixels within half a pixel of an edge and of the x where
	// the row crosses each edge.
	near  []nearRange
	cross []float64
}

// Mask is a per-cell opacity multiplier, row-major. A nil A means 1 everywhere.
type Mask struct {
	Cols, Rows int
	A          []float32
}

// Reset resizes the canvas to cols×rows cells of cellW×cellH pixels and
// clears it. Negative sizes clamp to 0. The image size is rounded to whole
// pixels, and since the terminal stretches the image over exactly cols×rows
// cells, the cell size Cell reports is the image size over the cell count,
// which may differ slightly from cellW×cellH.
func (c *Canvas) Reset(cols, rows int, cellW, cellH float64) {
	cols, rows = max(cols, 0), max(rows, 0)
	c.cw, c.ch = math.Max(cellW, 0), math.Max(cellH, 0)
	c.w = int(math.Round(float64(cols) * c.cw))
	c.h = int(math.Round(float64(rows) * c.ch))
	if cols > 0 {
		c.cw = float64(c.w) / float64(cols)
	}
	if rows > 0 {
		c.ch = float64(c.h) / float64(rows)
	}
	c.rows = rows
	n := c.w * c.h * 4
	if cap(c.pix) < n {
		c.pix = make([]float32, n)
	} else {
		c.pix = c.pix[:n]
	}
	clear(c.pix)
	c.lo, c.hi = resize(c.lo, c.h), resize(c.hi, c.h)
	for y := range c.lo {
		c.lo[y], c.hi[y] = c.w, 0
	}
	c.cellX0, c.cellX1 = resize(c.cellX0, c.w), resize(c.cellX1, c.w)
	for x := range c.cellX0 {
		c.cellX0[x], c.cellX1[x] = overlap(x, cols, c.w)
	}
}

// overlap returns the first and last of n cells, spread evenly over size
// pixels, that pixel i overlaps. This is how the terminal places the image:
// stretched over exactly n cells.
func overlap(i, n, size int) (first, last int) {
	return i * n / size, ((i+1)*n - 1) / size
}

// resize returns s with length n, reusing its capacity.
func resize(s []int, n int) []int {
	if cap(s) < n {
		return make([]int, n)
	}
	return s[:n]
}

// mark records that row y may be drawn on in columns [x0, x1).
func (c *Canvas) mark(y, x0, x1 int) {
	if x0 >= x1 {
		return
	}
	if x0 < c.lo[y] {
		c.lo[y] = x0
	}
	if x1 > c.hi[y] {
		c.hi[y] = x1
	}
}

// Size returns the canvas size in pixels.
func (c *Canvas) Size() (w, h int) { return c.w, c.h }

// Cell returns the size of one cell in pixels.
func (c *Canvas) Cell() (cw, ch float64) { return c.cw, c.ch }

// Clear makes every pixel transparent.
func (c *Canvas) Clear() {
	for y, lo := range c.lo {
		if hi := c.hi[y]; lo < hi {
			clear(c.pix[(y*c.w+lo)*4 : (y*c.w+hi)*4])
			c.lo[y], c.hi[y] = c.w, 0
		}
	}
}

// Draw composites src over c, as if src's shapes had been painted onto c
// directly. A scene keeps layers that seldom change in a canvas of its own
// and draws it each frame. src must be the same size as c; otherwise Draw
// does nothing.
func (c *Canvas) Draw(src *Canvas) {
	if src.w != c.w || src.h != c.h {
		return
	}
	for y, lo := range src.lo {
		hi := src.hi[y]
		if lo >= hi {
			continue
		}
		c.mark(y, lo, hi)
		s := src.pix[(y*c.w+lo)*4 : (y*c.w+hi)*4]
		d := c.pix[(y*c.w+lo)*4 : (y*c.w+hi)*4]
		for i := 0; i < len(s); i += 4 {
			sp, dp := s[i:i+4:i+4], d[i:i+4:i+4]
			if sp[3] <= 0 {
				continue
			}
			inv := 1 - sp[3]
			dp[0] = sp[0] + dp[0]*inv
			dp[1] = sp[1] + dp[1]*inv
			dp[2] = sp[2] + dp[2]*inv
			dp[3] = sp[3] + dp[3]*inv
		}
	}
}

// clamp01 clamps v to [0, 1]; NaN stays NaN.
func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// ink is a colour's channels as fractions of 255, worked out once per
// shape rather than per pixel.
type ink struct{ r, g, b float32 }

func inkOf(col scene.RGB) ink {
	return ink{float32(col.R) / 255, float32(col.G) / 255, float32(col.B) / 255}
}

// over composites col at opacity a over pixel i.
func (c *Canvas) over(i int, col ink, a float64) {
	if a <= 0 {
		return
	}
	p, k := c.pix[i:i+4:i+4], float32(a)
	inv := 1 - k
	p[0] = col.r*k + p[0]*inv
	p[1] = col.g*k + p[1]*inv
	p[2] = col.b*k + p[2]*inv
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
	in := inkOf(col)
	for y := iy0; y < iy1; y++ {
		c.mark(y, ix0, ix1)
		for x := ix0; x < ix1; x++ {
			if k := cov(float64(x)+0.5, float64(y)+0.5); k > 0 {
				c.over((y*c.w+x)*4, in, a*k)
			}
		}
	}
}

// Disc draws a filled circle of radius r. It is Line from (x, y) to
// itself, with the distance to the segment worked out directly.
func (c *Canvas) Disc(x, y, r float64, col scene.RGB, a float64) {
	m := r + 1
	ix0, iy0, ix1, iy1 := c.bounds(x-m, y-m, x+m, y+m)
	R := r + 0.5
	in := inkOf(col)
	// Centres nearer than R-1 are covered fully and those beyond R not at
	// all, with a margin for rounding; only the ring between needs the
	// exact distance.
	full := math.Max(R-1, 0)
	full2, out2 := full*full*(1-1e-9), R*R*(1+1e-9)
	for py := iy0; py < iy1; py++ {
		dy := float64(py) + 0.5 - y
		lo, hi := math.Inf(1), math.Inf(-1)
		if dy*dy < R*R {
			h := math.Sqrt(R*R - dy*dy)
			lo, hi = x-h, x+h
		}
		xs, xe := rowSpan(lo, hi, ix0, ix1)
		c.mark(py, xs, xe)
		for px := xs; px < xe; px++ {
			dx := float64(px) + 0.5 - x
			d2 := dx*dx + dy*dy
			switch {
			case d2 < full2:
				c.over((py*c.w+px)*4, in, a)
			case d2 < out2:
				if k := R - math.Hypot(dx, dy); k > 0 {
					c.over((py*c.w+px)*4, in, a*min(k, 1))
				}
			}
		}
	}
}

// Line draws a round-capped segment of radius r.
func (c *Canvas) Line(x0, y0, x1, y1, r float64, col scene.RGB, a float64) {
	m := r + 1
	ix0, iy0, ix1, iy1 := c.bounds(math.Min(x0, x1)-m, math.Min(y0, y1)-m, math.Max(x0, x1)+m, math.Max(y0, y1)+m)
	// A pixel is covered where its centre is nearer the segment than R.
	R := r + 0.5
	in := inkOf(col)
	for y := iy0; y < iy1; y++ {
		py := float64(y) + 0.5
		lo, hi := capsuleRow(py, x0, y0, x1, y1, R)
		// The row's span, one pixel wider each side than rounding needs.
		xs, xe := rowSpan(lo, hi, ix0, ix1)
		c.mark(y, xs, xe)
		for x := xs; x < xe; x++ {
			if k := R - segDist(float64(x)+0.5, py, x0, y0, x1, y1); k > 0 {
				c.over((y*c.w+x)*4, in, a*min(k, 1))
			}
		}
	}
}

// rowSpan turns a row's covered x interval (lo, hi) into pixel columns
// [xs, xe), whose centres cover it with a pixel to spare each side, within
// [ix0, ix1). An empty interval (lo > hi) gives an empty span.
func rowSpan(lo, hi float64, ix0, ix1 int) (xs, xe int) {
	if !(lo <= hi) {
		return ix0, ix0
	}
	xs = max(int(math.Floor(lo-0.5))-1, ix0)
	xe = min(int(math.Ceil(hi-0.5))+2, ix1)
	return xs, max(xe, xs)
}

// capsuleRow returns the x interval of the line y = py within distance R of
// the segment (x0, y0)–(x1, y1), or lo > hi if none of it is.
func capsuleRow(py, x0, y0, x1, y1, R float64) (lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	R2 := R * R
	for _, e := range [2][2]float64{{x0, y0}, {x1, y1}} {
		if d := py - e[1]; d*d < R2 {
			h := math.Sqrt(R2 - d*d)
			lo, hi = math.Min(lo, e[0]-h), math.Max(hi, e[0]+h)
		}
	}
	dx, dy := x1-x0, y1-y0
	l2 := dx*dx + dy*dy
	if l2 == 0 {
		return lo, hi
	}
	// The band beside the segment: projection in [0, l2] and cross product
	// within ±R·|d|, both linear in x.
	ry := py - y0
	a0, a1 := linRange(dx, ry*dy-x0*dx, 0, l2)
	rl := R * math.Sqrt(l2)
	b0, b1 := linRange(dy, -x0*dy-ry*dx, -rl, rl)
	if s0, s1 := math.Max(a0, b0), math.Min(a1, b1); s0 <= s1 {
		lo, hi = math.Min(lo, s0), math.Max(hi, s1)
	}
	return lo, hi
}

// linRange returns the x for which lo <= k*x + m <= hi: all of them, or
// none (an empty range), when k is 0.
func linRange(k, m, lo, hi float64) (x0, x1 float64) {
	switch {
	case k > 0:
		return (lo - m) / k, (hi - m) / k
	case k < 0:
		return (hi - m) / k, (lo - m) / k
	case lo <= m && m <= hi:
		return math.Inf(-1), math.Inf(1)
	}
	return math.Inf(1), math.Inf(-1)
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
	ix0, iy0, ix1, iy1 := c.bounds(x0-1, y0-1, x1+1, y1+1)
	in := inkOf(col)
	n := len(pts)
	for y := iy0; y < iy1; y++ {
		py := float64(y) + 0.5
		// Only pixels within half a pixel of the polygon are covered, so
		// within half a pixel of its edges' parts in the band around py.
		lo, hi := math.Inf(1), math.Inf(-1)
		for i, p := range pts {
			if s0, s1, ok := bandX(p, pts[(i+1)%n], py-1.5, py+1.5); ok {
				lo, hi = math.Min(lo, s0-1), math.Max(hi, s1+1)
			}
		}
		xs, xe := rowSpan(lo, hi, ix0, ix1)
		c.mark(y, xs, xe)
		// A pixel whose centre is half a pixel or more from every edge is
		// covered wholly or not at all, so only those nearer need their
		// distance measured: within an edge's part in the band around py,
		// widened by half a pixel and a little to spare, or, for a vertical
		// edge, less than half a pixel from it, measured as segDist does.
		// Where the row crosses each edge is worked out once, by the same
		// sum the per-pixel test made.
		const spare = 0.5 + 1e-6
		c.near, c.cross = c.near[:0], c.cross[:0]
		for i, p := range pts {
			q := pts[(i+1)%n]
			if s0, s1, ok := bandX(p, q, py-spare, py+spare); ok {
				if p[0] == q[0] {
					c.near = append(c.near, nearRange{x: p[0], vertical: true})
				} else {
					c.near = append(c.near, nearRange{lo: s0 - spare, hi: s1 + spare})
				}
			}
			if (p[1] > py) != (q[1] > py) {
				c.cross = append(c.cross, p[0]+(py-p[1])*(q[0]-p[0])/(q[1]-p[1]))
			}
		}
		for x := xs; x < xe; x++ {
			px := float64(x) + 0.5
			inside := false
			for _, xc := range c.cross {
				if px < xc {
					inside = !inside
				}
			}
			dist := math.Inf(1)
			if c.isNear(px) {
				for i, p := range pts {
					q := pts[(i+1)%n]
					if d := segDist(px, py, p[0], p[1], q[0], q[1]); d < dist {
						dist = d
					}
				}
			}
			if !inside {
				dist = -dist
			}
			if k := dist + 0.5; k > 0 {
				c.over((y*c.w+x)*4, in, a*min(k, 1))
			}
		}
	}
}

// nearRange is where, in a row, pixel centres may lie within half a pixel
// of one of a polygon's edges: (lo, hi), or for a vertical edge at x, less
// than half a pixel from x.
type nearRange struct {
	lo, hi, x float64
	vertical  bool
}

// isNear reports whether a pixel centre px in the current row lies in any
// of Polygon's near ranges.
func (c *Canvas) isNear(px float64) bool {
	for _, r := range c.near {
		if r.vertical {
			if math.Abs(px-r.x) < 0.5 {
				return true
			}
		} else if px > r.lo && px < r.hi {
			return true
		}
	}
	return false
}

// bandX returns the x range of the segment p–q's part with y in [y0, y1],
// if it has one.
func bandX(p, q [2]float64, y0, y1 float64) (lo, hi float64, ok bool) {
	if p[1] > q[1] {
		p, q = q, p
	}
	if q[1] < y0 || p[1] > y1 {
		return 0, 0, false
	}
	if q[1] == p[1] {
		return math.Min(p[0], q[0]), math.Max(p[0], q[0]), true
	}
	at := func(y float64) float64 {
		t := clamp01((y - p[1]) / (q[1] - p[1]))
		return p[0] + t*(q[0]-p[0])
	}
	a, b := at(y0), at(y1)
	return math.Min(a, b), math.Max(a, b), true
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
		c.mark(py, ix0, ix1)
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
		row := dst[y*c.w*4 : (y+1)*c.w*4]
		lo, hi := c.lo[y], c.hi[y]
		if lo >= hi {
			clear(row)
			continue
		}
		clear(row[:lo*4])
		clear(row[hi*4:])
		// The mask's row for this pixel row; nil past the mask, where it
		// hides everything. A pixel row that straddles two cell rows takes
		// the lower of their values, so no part of a hidden cell shows.
		var mrow []float32
		if m.A != nil {
			if cy0, cy1 := overlap(y, c.rows, c.h); cy1 < m.Rows {
				mrow = m.A[cy0*m.Cols : (cy0+1)*m.Cols]
				if cy1 != cy0 {
					next := m.A[cy1*m.Cols : (cy1+1)*m.Cols]
					c.mrow = append(c.mrow[:0], mrow...)
					for i, v := range next {
						c.mrow[i] = min(c.mrow[i], v)
					}
					mrow = c.mrow
				}
			}
		}
		src := c.pix[y*c.w*4 : (y+1)*c.w*4]
		for x := lo; x < hi; x++ {
			p, o := src[x*4:x*4+4:x*4+4], row[x*4:x*4+4:x*4+4]
			al := p[3]
			if al <= 0 {
				o[0], o[1], o[2], o[3] = 0, 0, 0, 0
				continue
			}
			mk := float32(1)
			if m.A != nil {
				mk = 0
				if cx := c.cellX1[x]; cx < len(mrow) {
					mk = min(mrow[c.cellX0[x]], mrow[cx])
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
