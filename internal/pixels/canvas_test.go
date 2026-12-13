package pixels

import (
	"math"
	"testing"

	"github.com/v4run/tcal/internal/scene"
)

var white = scene.RGB{R: 255, G: 255, B: 255}

// newCanvas returns an 80x80 canvas of 10x5 cells (8x16 px each).
func newCanvas() *Canvas {
	c := &Canvas{}
	c.Reset(10, 5, 8, 16)
	return c
}

func alphaAt(buf []byte, w, x, y int) int { return int(buf[(y*w+x)*4+3]) }

func maxA() int { return int(math.Round(255 * MaxAlpha)) }

func TestCanvas_ResetSizes(t *testing.T) {
	var c Canvas
	c.Reset(10, 5, 8, 16)
	if w, h := c.Size(); w != 80 || h != 80 {
		t.Fatalf("size %d×%d", w, h)
	}
	if cw, ch := c.Cell(); cw != 8 || ch != 16 {
		t.Fatalf("cell %v×%v", cw, ch)
	}
	c.Reset(-1, 3, 8, 16)
	if w, _ := c.Size(); w != 0 {
		t.Fatalf("negative cols: w=%d", w)
	}
}

func TestCanvas_DiscCoversCentreNotFar(t *testing.T) {
	c := newCanvas()
	c.Disc(40, 40, 6, white, 1)
	buf := c.Export(nil, Mask{})
	if a := alphaAt(buf, 80, 40, 40); a < maxA()-1 || a > maxA()+1 {
		t.Fatalf("centre alpha %d", a)
	}
	if a := alphaAt(buf, 80, 60, 40); a != 0 {
		t.Fatalf("far alpha %d", a)
	}
}

func TestCanvas_ExportCapsAlpha(t *testing.T) {
	c := newCanvas()
	for i := 0; i < 3; i++ {
		c.Disc(40, 40, 6, white, 1)
	}
	buf := c.Export(nil, Mask{})
	for i := 3; i < len(buf); i += 4 {
		if buf[i] > 192 {
			t.Fatalf("alpha %d exceeds cap", buf[i])
		}
	}
	if buf[(40*80+40)*4] != 255 {
		t.Fatalf("straight-alpha red = %d, want 255", buf[(40*80+40)*4])
	}
}

func TestCanvas_ExportMaskClearsCells(t *testing.T) {
	c := newCanvas()
	c.Disc(8, 8, 30, white, 1) // covers cells (0,0) and (1,0)
	m := Mask{Cols: 10, Rows: 5, A: make([]float32, 50)}
	for i := range m.A {
		m.A[i] = 1
	}
	m.A[1] = 0
	buf := c.Export(nil, m)
	for y := 0; y < 16; y++ {
		for x := 8; x < 16; x++ {
			if a := alphaAt(buf, 80, x, y); a != 0 {
				t.Fatalf("masked pixel (%d,%d) alpha %d", x, y, a)
			}
		}
	}
	if a := alphaAt(buf, 80, 4, 8); a == 0 {
		t.Fatal("unmasked cell lost its alpha")
	}
}

func TestCanvas_ExportMaskScales(t *testing.T) {
	c := newCanvas()
	c.Disc(8, 8, 30, white, 1)
	m := Mask{Cols: 10, Rows: 5, A: make([]float32, 50)}
	for i := range m.A {
		m.A[i] = 1
	}
	m.A[0] = 0.5
	buf := c.Export(nil, m)
	want := int(math.Round(255 * MaxAlpha * 0.5))
	if a := alphaAt(buf, 80, 4, 8); a < want-1 || a > want+1 {
		t.Fatalf("alpha %d, want %d", a, want)
	}
}

func TestCanvas_GlowAdds(t *testing.T) {
	one, two := newCanvas(), newCanvas()
	one.Glow(40, 40, 20, 20, white, 0.3)
	two.Glow(40, 40, 20, 20, white, 0.3)
	two.Glow(40, 40, 20, 20, white, 0.3)
	a1 := alphaAt(one.Export(nil, Mask{}), 80, 40, 40)
	a2 := alphaAt(two.Export(nil, Mask{}), 80, 40, 40)
	if a1 == 0 || a2 <= a1 {
		t.Fatalf("glow alpha one=%d two=%d", a1, a2)
	}
}

func TestCanvas_LineAntiAliased(t *testing.T) {
	c := newCanvas()
	c.Line(10, 40, 70, 40, 0.5, white, 1)
	buf := c.Export(nil, Mask{})
	// Pixel centres at y=39.5 and 40.5 are 0.5 from the line: coverage 0.5.
	a := alphaAt(buf, 80, 40, 40)
	if a <= 0 || a >= maxA() {
		t.Fatalf("edge alpha %d, want strictly between 0 and %d", a, maxA())
	}
	if a := alphaAt(buf, 80, 40, 30); a != 0 {
		t.Fatalf("far alpha %d", a)
	}
}

func TestCanvas_PolygonFillsInside(t *testing.T) {
	c := newCanvas()
	c.Polygon([][2]float64{{10, 10}, {70, 10}, {40, 70}}, white, 1)
	buf := c.Export(nil, Mask{})
	if a := alphaAt(buf, 80, 40, 30); a < maxA()-1 {
		t.Fatalf("centroid alpha %d", a)
	}
	if a := alphaAt(buf, 80, 5, 70); a != 0 {
		t.Fatalf("outside alpha %d", a)
	}
}

func TestCanvas_EllipseRotated(t *testing.T) {
	c := newCanvas()
	c.Ellipse(40, 40, 20, 4, math.Pi/2, white, 1) // vertical after rotation
	buf := c.Export(nil, Mask{})
	if a := alphaAt(buf, 80, 40, 55); a == 0 {
		t.Fatal("rotated ellipse missing along y")
	}
	if a := alphaAt(buf, 80, 55, 40); a != 0 {
		t.Fatalf("rotated ellipse leaks along x: %d", a)
	}
}

func TestCanvas_OffCanvasIgnored(t *testing.T) {
	c := newCanvas()
	c.Disc(-100, -100, 6, white, 1)
	c.Line(-50, -50, -10, -10, 3, white, 1)
	c.Glow(500, 500, 10, 10, white, 1)
	for _, b := range c.Export(nil, Mask{}) {
		if b != 0 {
			t.Fatal("off-canvas drawing leaked")
		}
	}
	var e Canvas
	e.Reset(0, 0, 8, 16)
	e.Disc(0, 0, 5, white, 1)
	e.Polygon([][2]float64{{0, 0}, {5, 0}, {0, 5}}, white, 1)
	if got := e.Export(nil, Mask{}); len(got) != 0 {
		t.Fatalf("empty export len %d", len(got))
	}
}
