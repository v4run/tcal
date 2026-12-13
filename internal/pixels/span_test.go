package pixels

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/v4run/tcal/internal/scene"
)

// The reference shapes test every pixel of the bounding box, as Line and
// Polygon did before they learnt to skip the uncovered parts of each row.

func refLine(c *Canvas, x0, y0, x1, y1, r float64, col scene.RGB, a float64) {
	m := r + 1
	c.fill(math.Min(x0, x1)-m, math.Min(y0, y1)-m, math.Max(x0, x1)+m, math.Max(y0, y1)+m, col, a,
		func(px, py float64) float64 {
			return clamp01(r + 0.5 - segDist(px, py, x0, y0, x1, y1))
		})
}

func refPolygon(c *Canvas, pts [][2]float64, col scene.RGB, a float64) {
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

func TestCanvas_LineMatchesReference(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	got, want := newCanvas(), newCanvas()
	for i := range 2000 {
		x0, y0 := rng.Float64()*100-10, rng.Float64()*100-10
		x1, y1 := x0, y0
		switch i % 4 {
		case 1: // horizontal
			x1 = rng.Float64()*100 - 10
		case 2: // vertical
			y1 = rng.Float64()*100 - 10
		case 3:
			x1, y1 = rng.Float64()*100-10, rng.Float64()*100-10
		}
		r := rng.Float64() * 6
		if i%7 == 0 {
			r = 0
		}
		got.Line(x0, y0, x1, y1, r, white, 0.3)
		refLine(want, x0, y0, x1, y1, r, white, 0.3)
	}
	if !slices.Equal(got.pix, want.pix) {
		t.Fatal("Line differs from the bounding-box reference")
	}
}

func TestCanvas_PolygonMatchesReference(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	got, want := newCanvas(), newCanvas()
	for i := range 1000 {
		n := 3 + rng.IntN(6)
		pts := make([][2]float64, n)
		cx, cy := rng.Float64()*100-10, rng.Float64()*100-10
		for j := range pts {
			pts[j] = [2]float64{cx + rng.Float64()*40 - 20, cy + rng.Float64()*40 - 20}
			if i%5 == 0 && j == 1 { // a flat edge
				pts[j][1] = pts[j-1][1]
			}
		}
		got.Polygon(pts, white, 0.3)
		refPolygon(want, pts, white, 0.3)
	}
	if !slices.Equal(got.pix, want.pix) {
		t.Fatal("Polygon differs from the bounding-box reference")
	}
}

// TestCanvas_PolygonSlabsMatchReference is the reference check on the
// shapes the strips' scenes fill most: slabs with sides on whole pixels,
// some only a pixel wide, whose pixels mostly lie half a pixel or more from
// every edge.
func TestCanvas_PolygonSlabsMatchReference(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 8))
	got, want := newCanvas(), newCanvas()
	for range 2000 {
		x0 := float64(rng.IntN(90) - 5)
		x1 := x0 + float64(1+rng.IntN(8))
		t0, t1 := rng.Float64()*100-10, rng.Float64()*100-10
		h := rng.Float64() * 25
		pts := [][2]float64{{x0, t0}, {x1, t1}, {x1, t1 + h}, {x0, t0 + h}}
		got.Polygon(pts, white, 0.3)
		refPolygon(want, pts, white, 0.3)
	}
	if !slices.Equal(got.pix, want.pix) {
		t.Fatal("Polygon differs from the bounding-box reference on slabs")
	}
}

func BenchmarkCanvas_PolygonSlab(b *testing.B) {
	c := newCanvas()
	pts := [][2]float64{{20, 10.3}, {24, 11.7}, {24, 40.2}, {20, 38.9}}
	for b.Loop() {
		c.Polygon(pts, white, 0.5)
	}
}

func TestCanvas_ClearAfterDrawing(t *testing.T) {
	c := newCanvas()
	c.Line(-5, 10, 90, 70, 3, white, 1)
	c.Polygon([][2]float64{{10, 10}, {60, 20}, {30, 75}}, white, 1)
	c.Ellipse(40, 40, 30, 10, 0.5, white, 1)
	c.Glow(70, 70, 20, 20, white, 1)
	c.Clear()
	if i := slices.IndexFunc(c.pix, func(v float32) bool { return v != 0 }); i >= 0 {
		t.Fatalf("value %v left at %d after Clear", c.pix[i], i)
	}
	if buf := c.Export(nil, Mask{}); slices.ContainsFunc(buf, func(b byte) bool { return b != 0 }) {
		t.Fatal("cleared canvas exports non-zero bytes")
	}
}

func TestCanvas_DiscMatchesReference(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 6))
	got, want := newCanvas(), newCanvas()
	for i := range 3000 {
		x, y := rng.Float64()*100-10, rng.Float64()*100-10
		r := rng.Float64() * 8
		switch i % 5 {
		case 0:
			r = 0
		case 1: // centred on a pixel centre, radius a whole number
			x, y, r = math.Floor(x)+0.5, math.Floor(y)+0.5, math.Floor(r)
		}
		got.Disc(x, y, r, white, 0.2)
		refLine(want, x, y, x, y, r, white, 0.2)
	}
	if !slices.Equal(got.pix, want.pix) {
		t.Fatal("Disc differs from the bounding-box reference")
	}
}
